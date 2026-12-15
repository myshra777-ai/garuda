// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

// testevidence runs in CI to execute the tests a change's Go test files define
// and record a receipt bound to the commit and file contents (#208 phase 1b).
//
//	go run ./scripts/ci/testevidence plan -base <ref> -out plan.json
//	go run ./scripts/ci/testevidence run  -plan plan.json -results results.json -out receipt.json
//
// run executes `go test -json -count=1` for exactly the planned tests, so the
// receipt records the real argv, times and exit code. It exits 1 when planned
// tests exist and the run does not qualify as evidence. Write the plan, results and receipt outside
// the checkout, or the clean-tree check fails.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/myshra777-ai/garuda/internal/analyzer"
	"github.com/myshra777-ai/garuda/internal/talon"
)

func main() {
	if len(os.Args) < 2 {
		fail("usage: testevidence plan|run [flags]")
	}
	switch os.Args[1] {
	case "plan":
		plan(os.Args[2:])
	case "run":
		os.Exit(runTests(os.Args[2:]))
	default:
		fail("unknown mode " + os.Args[1])
	}
}

func plan(args []string) {
	fs := flag.NewFlagSet("plan", flag.ExitOnError)
	base := fs.String("base", "", "base revision of the change (required)")
	tags := fs.String("tags", "", "comma-separated build tags")
	out := fs.String("out", "", "plan output file (required)")
	_ = fs.Parse(args)
	if *base == "" || *out == "" {
		fail("plan needs -base and -out")
	}
	ev := collect(*base, *tags)
	importPaths := map[string]string{}
	if ev != nil {
		for _, f := range ev.Files {
			if f.Status != talon.TestFileHasTests {
				continue
			}
			dir := filepath.ToSlash(filepath.Dir(f.File))
			if _, ok := importPaths[dir]; !ok {
				importPaths[dir] = run("go", "list", "-f", "{{.ImportPath}}", "./"+dir)
			}
		}
	}
	p, err := talon.NewTestPlan(run("git", "rev-parse", "HEAD"), run("git", "rev-parse", *base), ev, importPaths)
	if err != nil {
		fail(err.Error())
	}
	writeJSON(*out, p)
	fmt.Printf("planned %d expected test(s) in %d package(s)\n", len(p.Expected), len(p.Packages))
}

func runTests(args []string) int {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	planPath := fs.String("plan", "", "plan file from `plan` (required)")
	results := fs.String("results", "", "where to write the go test -json output (required)")
	tags := fs.String("tags", "", "comma-separated build tags for the run")
	out := fs.String("out", "", "receipt output file (required)")
	_ = fs.Parse(args)
	if *planPath == "" || *results == "" || *out == "" {
		fail("run needs -plan, -results and -out")
	}
	var p talon.TestPlan
	raw, err := os.ReadFile(*planPath)
	if err != nil {
		fail(err.Error())
	}
	if err := json.Unmarshal(raw, &p); err != nil || p.Schema != talon.TestPlanSchema {
		fail(fmt.Sprintf("%s is not a %s plan", *planPath, talon.TestPlanSchema))
	}
	argv := []string{"go", "test", "-p", "1", "-json", "-count=1"}
	if *tags != "" {
		argv = append(argv, "-tags", *tags)
	}
	argv = append(argv, "-run", p.Pattern)
	argv = append(argv, p.Packages...)
	exitCode, started, finished := 0, "", ""
	if len(p.Packages) > 0 {
		exitCode, started, finished = execGoTest(argv, *results)
	} else if err := os.WriteFile(*results, nil, 0o644); err != nil {
		fail(err.Error())
	}

	rf, err := os.Open(*results)
	if err != nil {
		fail(err.Error())
	}
	terminal, cached, rawSHA, err := talon.ReadGoTestEvents(rf)
	rf.Close()
	if err != nil {
		fail(err.Error())
	}

	after := collect(p.Base, *tags)
	bc := buildContext(*tags)
	rec := &talon.TestRunReceipt{
		Commit:          run("git", "rev-parse", "HEAD"),
		Base:            p.Base,
		TreeClean:       run("git", "status", "--porcelain") == "",
		BuildContext:    describe(bc),
		GoVersion:       run("go", "env", "GOVERSION"),
		Runner:          runnerFromEnv(),
		Argv:            argv,
		StartedAt:       started,
		FinishedAt:      finished,
		ExitCode:        exitCode,
		RawOutputSHA256: rawSHA,
		Cached:          cached,
		Files:           talon.ReceiptFilesFromEvidence(p.Evidence, after),
	}
	if err := talon.FinalizeReceipt(rec, &p, terminal); err != nil {
		fail(err.Error())
	}
	writeJSON(*out, rec)
	for _, r := range rec.Results {
		fmt.Printf("%s %s.%s\n", strings.ToUpper(r.State), r.Package, r.Name)
	}
	for _, prob := range rec.Problems {
		fmt.Println("PROBLEM", prob)
	}
	fmt.Printf("expected=%d qualifying=%v receipt_sha256=%s\n", len(rec.Results), rec.Qualifying, rec.ReceiptSHA256)
	// A change without runnable tests has nothing to prove: the receipt
	// records that and never qualifies, but the job does not fail for it.
	if !rec.Qualifying && len(p.Expected) > 0 {
		return 1
	}
	return 0
}

// execGoTest runs argv with stdout written to resultsPath and stderr passed
// through, returning the exit code and RFC3339 start and finish times.
func execGoTest(argv []string, resultsPath string) (int, string, string) {
	f, err := os.Create(resultsPath)
	if err != nil {
		fail(err.Error())
	}
	defer f.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = f, os.Stderr
	started := time.Now().UTC().Format(time.RFC3339)
	err = cmd.Run()
	finished := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), started, finished
		}
		fail(err.Error())
	}
	return 0, started, finished
}

// collect gathers static evidence for the test files changed since base,
// including deletions so they are reported.
func collect(base, tags string) *talon.TestEvidence {
	root := run("git", "rev-parse", "--show-toplevel")
	diff := run("git", "diff", "--name-only", "--no-renames", "--diff-filter=AMD", base+"...HEAD", "--", "*_test.go")
	var changed []string
	if diff != "" {
		changed = strings.Split(diff, "\n")
	}
	return talon.CollectTestEvidence(root, changed, buildContext(tags))
}

func buildContext(tags string) *analyzer.BuildContext {
	bc := &analyzer.BuildContext{
		TargetOS:   run("go", "env", "GOOS"),
		TargetArch: run("go", "env", "GOARCH"),
		CGOEnabled: run("go", "env", "CGO_ENABLED") == "1",
	}
	if tags != "" {
		bc.BuildTags = strings.Split(tags, ",")
	}
	return bc
}

func describe(bc *analyzer.BuildContext) string {
	cgo := "off"
	if bc.CGOEnabled {
		cgo = "on"
	}
	t := "none"
	if len(bc.BuildTags) > 0 {
		t = strings.Join(bc.BuildTags, ",")
	}
	return fmt.Sprintf("%s/%s cgo=%s tags=%s", bc.TargetOS, bc.TargetArch, cgo, t)
}

func runnerFromEnv() talon.TestRunner {
	kind := "local"
	if strings.EqualFold(os.Getenv("GITHUB_ACTIONS"), "true") {
		kind = "github-actions"
	}
	return talon.TestRunner{
		Kind:        kind,
		Repository:  os.Getenv("GITHUB_REPOSITORY"),
		WorkflowRef: os.Getenv("GITHUB_WORKFLOW_REF"),
		RunID:       os.Getenv("GITHUB_RUN_ID"),
		RunAttempt:  os.Getenv("GITHUB_RUN_ATTEMPT"),
		Job:         os.Getenv("GITHUB_JOB"),
		OS:          os.Getenv("RUNNER_OS"),
		Arch:        os.Getenv("RUNNER_ARCH"),
	}
}

func run(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		fail(fmt.Sprintf("%s %s: %v", name, strings.Join(args, " "), err))
	}
	return strings.TrimSpace(string(out))
}

func writeJSON(path string, v any) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fail(err.Error())
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "testevidence:", msg)
	os.Exit(2)
}
