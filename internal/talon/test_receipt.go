// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Schemas of the CI test-evidence artifacts (#208 phase 1b). A receipt is
// produced by a trusted CI runner; no gate consumes it until phase 2.
const (
	TestPlanSchema    = "garuda.test-plan/v1"
	TestReceiptSchema = "garuda.test-run-receipt/v1"
)

// Terminal states of one expected test in a receipt.
const (
	TestStatePass    = "pass"
	TestStateFail    = "fail"
	TestStateSkip    = "skip"
	TestStateMissing = "missing" // no terminal event: never compiled, filtered out, or the run was interrupted
)

// ExpectedTest is one top-level test a changed test file defines.
type ExpectedTest struct {
	Package string `json:"package"` // import path, as go test -json reports it
	Name    string `json:"name"`
	File    string `json:"file"`
}

// TestPlan lists the tests a CI run must execute for a change.
type TestPlan struct {
	Schema   string         `json:"schema"`
	Commit   string         `json:"commit"`
	Base     string         `json:"base"`
	Evidence *TestEvidence  `json:"evidence"`
	Expected []ExpectedTest `json:"expected"`
	Packages []string       `json:"packages"`
	Pattern  string         `json:"pattern"`
}

// NewTestPlan builds the plan from static evidence. importPaths maps each
// test file's directory (slash-separated, repository-relative) to its Go
// import path.
func NewTestPlan(commit, base string, ev *TestEvidence, importPaths map[string]string) (*TestPlan, error) {
	plan := &TestPlan{Schema: TestPlanSchema, Commit: commit, Base: base, Evidence: ev, Expected: []ExpectedTest{}, Packages: []string{}}
	dirs := map[string]bool{}
	names := map[string]bool{}
	if ev != nil {
		for _, f := range ev.Files {
			if f.Status != TestFileHasTests || len(f.Tests) == 0 {
				continue
			}
			dir := testFileDir(f.File)
			pkg, ok := importPaths[dir]
			if !ok || pkg == "" {
				return nil, fmt.Errorf("no import path for %s", dir)
			}
			dirs[dir] = true
			for _, n := range f.Tests {
				plan.Expected = append(plan.Expected, ExpectedTest{Package: pkg, Name: n, File: f.File})
				names[n] = true
			}
		}
	}
	for d := range dirs {
		plan.Packages = append(plan.Packages, "./"+d)
	}
	sort.Strings(plan.Packages)
	sort.Slice(plan.Expected, func(i, j int) bool {
		a, b := plan.Expected[i], plan.Expected[j]
		if a.Package != b.Package {
			return a.Package < b.Package
		}
		return a.Name < b.Name
	})
	plan.Pattern = runPattern(names)
	return plan, nil
}

func testFileDir(file string) string {
	if i := strings.LastIndex(file, "/"); i >= 0 {
		return file[:i]
	}
	return "."
}

// runPattern anchors every expected name. With nothing expected it matches
// nothing, so an empty plan can never run the whole suite.
func runPattern(names map[string]bool) string {
	if len(names) == 0 {
		return "^$"
	}
	list := make([]string, 0, len(names))
	for n := range names {
		list = append(list, n)
	}
	sort.Strings(list)
	return "^(" + strings.Join(list, "|") + ")$"
}

// TestRunner identifies the CI job that executed the tests.
type TestRunner struct {
	Kind        string `json:"kind"`
	Repository  string `json:"repository"`
	WorkflowRef string `json:"workflow_ref"`
	RunID       string `json:"run_id"`
	RunAttempt  string `json:"run_attempt"`
	Job         string `json:"job"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
}

// TestResult is the terminal state of one expected test.
type TestResult struct {
	ExpectedTest
	State string `json:"state"`
}

// ReceiptFile binds one changed test file's content before and after the run.
type ReceiptFile struct {
	File         string `json:"file"`
	Status       string `json:"status"`
	SHA256Before string `json:"sha256_before,omitempty"`
	SHA256After  string `json:"sha256_after,omitempty"`
}

// TestRunReceipt is the versioned record of one CI test run. ReceiptSHA256 is
// the SHA-256 of the receipt's JSON encoding with ReceiptSHA256 empty; it is a
// content hash, not a signature or attestation.
type TestRunReceipt struct {
	Schema          string        `json:"schema"`
	Commit          string        `json:"commit"`
	Base            string        `json:"base"`
	TreeClean       bool          `json:"tree_clean"`
	BuildContext    string        `json:"build_context"`
	GoVersion       string        `json:"go_version"`
	Runner          TestRunner    `json:"runner"`
	Argv            []string      `json:"argv"`
	StartedAt       string        `json:"started_at"`
	FinishedAt      string        `json:"finished_at"`
	ExitCode        int           `json:"exit_code"`
	RawOutputSHA256 string        `json:"raw_output_sha256"`
	Cached          bool          `json:"cached"`
	Files           []ReceiptFile `json:"files"`
	Results         []TestResult  `json:"results"`
	Qualifying      bool          `json:"qualifying"`
	Problems        []string      `json:"problems"`
	ReceiptSHA256   string        `json:"receipt_sha256"`
}

type goTestEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
}

// ReadGoTestEvents reads `go test -json` output and returns each top-level
// test's last terminal action, whether any package result came from the test
// cache, and the SHA-256 of the raw bytes. Subtests and non-JSON lines (build
// output) are ignored.
func ReadGoTestEvents(r io.Reader) (terminal map[string]string, cached bool, rawSHA256 string, err error) {
	terminal = map[string]string{}
	h := sha256.New()
	sc := bufio.NewScanner(io.TeeReader(r, h))
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		var ev goTestEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if ev.Test == "" && ev.Action == "output" && strings.Contains(ev.Output, "(cached)") {
			cached = true
		}
		if ev.Test == "" || strings.Contains(ev.Test, "/") {
			continue
		}
		switch ev.Action {
		case TestStatePass, TestStateFail, TestStateSkip:
			terminal[ev.Package+"\x00"+ev.Test] = ev.Action
		}
	}
	if err = sc.Err(); err != nil {
		return nil, false, "", err
	}
	return terminal, cached, fmt.Sprintf("%x", h.Sum(nil)), nil
}

// FinalizeReceipt fills Results from the plan and terminal events, decides
// whether the run qualifies as evidence, and seals ReceiptSHA256. A receipt
// qualifies only when every expected test passed, nothing came from the cache,
// the tree was clean, every changed test file is byte-identical before and
// after the run, and the run exited 0. Zero expected tests never qualify.
func FinalizeReceipt(rec *TestRunReceipt, plan *TestPlan, terminal map[string]string) error {
	rec.Schema = TestReceiptSchema
	rec.Results = make([]TestResult, 0, len(plan.Expected))
	rec.Problems = []string{}
	for _, e := range plan.Expected {
		state, ok := terminal[e.Package+"\x00"+e.Name]
		if !ok {
			state = TestStateMissing
		}
		rec.Results = append(rec.Results, TestResult{ExpectedTest: e, State: state})
		if state != TestStatePass {
			rec.Problems = append(rec.Problems, fmt.Sprintf("%s %s.%s (%s)", strings.ToUpper(state), e.Package, e.Name, e.File))
		}
	}
	if len(plan.Expected) == 0 {
		rec.Problems = append(rec.Problems, "no expected tests: nothing was proven")
	}
	if rec.Cached {
		rec.Problems = append(rec.Problems, "a package result came from the test cache")
	}
	if !rec.TreeClean {
		rec.Problems = append(rec.Problems, "the working tree was not clean")
	}
	if rec.Commit == "" || rec.Commit != plan.Commit {
		rec.Problems = append(rec.Problems, fmt.Sprintf("commit %q does not match the plan's %q", rec.Commit, plan.Commit))
	}
	if rec.ExitCode != 0 {
		rec.Problems = append(rec.Problems, fmt.Sprintf("go test exited %d", rec.ExitCode))
	}
	for _, f := range rec.Files {
		if f.SHA256Before != f.SHA256After {
			rec.Problems = append(rec.Problems, fmt.Sprintf("%s changed during the run", f.File))
		}
	}
	rec.Qualifying = len(rec.Problems) == 0
	rec.ReceiptSHA256 = ""
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	rec.ReceiptSHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
	return nil
}

// ReceiptFilesFromEvidence pairs each changed test file's digest before the
// run with its digest after.
func ReceiptFilesFromEvidence(before, after *TestEvidence) []ReceiptFile {
	afterByFile := map[string]TestFileEvidence{}
	if after != nil {
		for _, f := range after.Files {
			afterByFile[f.File] = f
		}
	}
	var out []ReceiptFile
	if before == nil {
		return out
	}
	for _, f := range before.Files {
		out = append(out, ReceiptFile{File: f.File, Status: f.Status, SHA256Before: f.SHA256, SHA256After: afterByFile[f.File].SHA256})
	}
	return out
}
