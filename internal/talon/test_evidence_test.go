// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/myshra777-ai/garuda/internal/analyzer"
)

func writeEvidenceFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func evidenceByFile(ev *TestEvidence) map[string]TestFileEvidence {
	out := map[string]TestFileEvidence{}
	for _, f := range ev.Files {
		out[f.File] = f
	}
	return out
}

var linuxNoCgo = &analyzer.BuildContext{TargetOS: "linux", TargetArch: "amd64", CGOEnabled: false}

func TestCollectTestEvidence_IdentitiesFollowGoTestRules(t *testing.T) {
	root := t.TempDir()
	writeEvidenceFiles(t, root, map[string]string{"pkg/a_test.go": `package pkg

import "testing"

func TestMain(m *testing.M)          {}
func TestAlpha(t *testing.T)         {}
func Test_beta(t *testing.T)         {}
func Test1(t *testing.T)             {}
func Testlower(t *testing.T)         {}
func TestWrongParam(b *testing.B)    {}
func BenchmarkGamma(b *testing.B)    {}
func FuzzDelta(f *testing.F)         {}
func ExampleEpsilon()                {}
func helper(t *testing.T)            {}
`})
	ev := CollectTestEvidence(root, []string{"pkg/a_test.go"}, linuxNoCgo)
	if ev == nil || ev.Mode != TestEvidenceStatic {
		t.Fatalf("expected static evidence, got %+v", ev)
	}
	f := evidenceByFile(ev)["pkg/a_test.go"]
	if f.Status != TestFileHasTests || f.Package != "pkg" || len(f.SHA256) != 64 {
		t.Fatalf("unexpected file evidence: %+v", f)
	}
	if want := []string{"TestAlpha", "Test_beta", "Test1"}; !reflect.DeepEqual(f.Tests, want) {
		t.Errorf("tests = %v, want %v (TestMain, Testlower and wrong parameter types are not tests)", f.Tests, want)
	}
	if !reflect.DeepEqual(f.Benchmarks, []string{"BenchmarkGamma"}) || !reflect.DeepEqual(f.Fuzz, []string{"FuzzDelta"}) || !reflect.DeepEqual(f.Examples, []string{"ExampleEpsilon"}) {
		t.Errorf("benchmarks/fuzz/examples = %v/%v/%v", f.Benchmarks, f.Fuzz, f.Examples)
	}
	if ev.TestCount != 3 {
		t.Errorf("test_count = %d, want 3", ev.TestCount)
	}
}

func TestCollectTestEvidence_ReportsEveryStatusHonestly(t *testing.T) {
	root := t.TempDir()
	writeEvidenceFiles(t, root, map[string]string{
		"p/helper_test.go":    "package p\n\nimport \"testing\"\n\nfunc newFixture(t *testing.T) {}\n",
		"p/win_test.go":       "//go:build windows\n\npackage p\n\nimport \"testing\"\n\nfunc TestWin(t *testing.T) {}\n",
		"p/x_windows_test.go": "package p\n\nimport \"testing\"\n\nfunc TestSuffix(t *testing.T) {}\n",
		"p/cgo_test.go":       "//go:build cgo\n\npackage p\n\nimport \"testing\"\n\nfunc TestCgo(t *testing.T) {}\n",
		"p/broken_test.go":    "package p\n\nfunc TestBroken(t *testing.T {\n",
		"p/code.go":           "package p\n",
	})
	changed := []string{"p/helper_test.go", "p/win_test.go", "p/x_windows_test.go", "p/cgo_test.go", "p/broken_test.go", "p/gone_test.go", "p/code.go", "../escape_test.go"}
	ev := CollectTestEvidence(root, changed, linuxNoCgo)
	got := map[string]string{}
	for _, f := range ev.Files {
		got[f.File] = f.Status
	}
	want := map[string]string{
		"p/helper_test.go":    TestFileHelperOnly,
		"p/win_test.go":       TestFileBuildExcluded,
		"p/x_windows_test.go": TestFileBuildExcluded,
		"p/cgo_test.go":       TestFileBuildExcluded,
		"p/broken_test.go":    TestFileParseError,
		"p/gone_test.go":      TestFileDeleted,
		"../escape_test.go":   TestFileUnreadable,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v\nwant %v", got, want)
	}
	if ev.TestCount != 0 {
		t.Errorf("no test is compiled for linux/amd64 cgo=off, test_count = %d", ev.TestCount)
	}

	// The same cgo-constrained file is included when cgo is on.
	on := CollectTestEvidence(root, []string{"p/cgo_test.go"}, &analyzer.BuildContext{TargetOS: "linux", TargetArch: "amd64", CGOEnabled: true})
	if f := on.Files[0]; f.Status != TestFileHasTests || !reflect.DeepEqual(f.Tests, []string{"TestCgo"}) {
		t.Errorf("cgo=on: %+v", f)
	}
}

func TestCollectTestEvidence_SymlinkOutsideCheckoutIsNotFollowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs privileges on Windows")
	}
	outside := t.TempDir()
	writeEvidenceFiles(t, outside, map[string]string{"real_test.go": "package q\n\nimport \"testing\"\n\nfunc TestOutside(t *testing.T) {}\n"})
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(outside, "real_test.go"), filepath.Join(root, "link_test.go")); err != nil {
		t.Fatal(err)
	}
	ev := CollectTestEvidence(root, []string{"link_test.go"}, linuxNoCgo)
	if f := ev.Files[0]; f.Status != TestFileUnreadable || len(f.Tests) != 0 || f.SHA256 != "" {
		t.Fatalf("a symlinked test file must not be read: %+v", f)
	}
}

func TestCollectTestEvidence_NoTestFilesMeansNoField(t *testing.T) {
	if ev := CollectTestEvidence(t.TempDir(), []string{"main.go", "README.md"}, linuxNoCgo); ev != nil {
		t.Fatalf("expected nil without test files, got %+v", ev)
	}
	b, err := json.Marshal(&EvidenceCoverage{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "test_evidence") {
		t.Fatalf("test_evidence must be omitted when absent: %s", b)
	}
}

// Phase 1 must not change any decision: the test file stays an unresolved
// gap and the gated outcome is the one computed without test evidence.
func TestCollectTestEvidence_DoesNotChangeCoverageOrGate(t *testing.T) {
	root := t.TempDir()
	writeEvidenceFiles(t, root, map[string]string{
		"p/code.go":   "package p\n\nfunc F() int { return 1 }\n",
		"p/f_test.go": "package p\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {}\n",
	})
	in := CoverageInputs{
		ChangedFiles:    []string{"p/code.go", "p/f_test.go"},
		ResolvedFiles:   []string{"p/code.go"},
		GraphAvailable:  true,
		PolicyDecisions: []string{"ALLOW"},
	}
	plain := ComputeEvidenceCoverage(in)
	withEvidence := ComputeEvidenceCoverage(in)
	withEvidence.TestEvidence = CollectTestEvidence(root, in.ChangedFiles, linuxNoCgo)
	if withEvidence.TestEvidence == nil || withEvidence.TestEvidence.TestCount != 1 {
		t.Fatalf("expected evidence for one test, got %+v", withEvidence.TestEvidence)
	}
	if plain.Verdict != withEvidence.Verdict || !reflect.DeepEqual(plain.UnresolvedFiles, withEvidence.UnresolvedFiles) {
		t.Fatalf("coverage changed: %s %v vs %s %v", plain.Verdict, plain.UnresolvedFiles, withEvidence.Verdict, withEvidence.UnresolvedFiles)
	}
	for _, mode := range []string{CoverageGateStrict, CoverageGateStandard, CoverageGateReport} {
		a, ga := ApplyCoverageGate("ALLOW", plain, CoverageGateMode(mode))
		b, gb := ApplyCoverageGate("ALLOW", withEvidence, CoverageGateMode(mode))
		if a != b || ga.Raised != gb.Raised {
			t.Fatalf("%s gate changed: %s/%v vs %s/%v", mode, a, ga.Raised, b, gb.Raised)
		}
	}
}
