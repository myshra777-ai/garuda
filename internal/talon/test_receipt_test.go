// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package talon

import (
	"strings"
	"testing"
)

func receiptPlan(t *testing.T) *TestPlan {
	t.Helper()
	ev := &TestEvidence{Mode: TestEvidenceStatic, Files: []TestFileEvidence{
		{File: "p/a_test.go", Status: TestFileHasTests, SHA256: "aa", Tests: []string{"TestA", "TestB"}},
		{File: "p/h_test.go", Status: TestFileHelperOnly, SHA256: "hh"},
		{File: "q/win_test.go", Status: TestFileBuildExcluded, SHA256: "ww", Tests: nil},
	}}
	plan, err := NewTestPlan("c0ffee", "base1", ev, map[string]string{"p": "example.com/m/p"})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestNewTestPlan_OnlyCompiledTestsAnchored(t *testing.T) {
	plan := receiptPlan(t)
	if plan.Pattern != "^(TestA|TestB)$" {
		t.Errorf("pattern = %q", plan.Pattern)
	}
	if len(plan.Packages) != 1 || plan.Packages[0] != "./p" {
		t.Errorf("packages = %v", plan.Packages)
	}
	if len(plan.Expected) != 2 || plan.Expected[0].Package != "example.com/m/p" {
		t.Errorf("expected = %+v", plan.Expected)
	}

	empty, err := NewTestPlan("c", "b", nil, nil)
	if err != nil || empty.Pattern != "^$" || len(empty.Packages) != 0 {
		t.Fatalf("an empty plan must run nothing: %+v %v", empty, err)
	}
	if _, err := NewTestPlan("c", "b", &TestEvidence{Files: []TestFileEvidence{{File: "x/y_test.go", Status: TestFileHasTests, Tests: []string{"TestY"}}}}, map[string]string{}); err == nil {
		t.Fatal("a test file without an import path must be an error, not silently dropped")
	}
}

const passingRun = `{"Action":"run","Package":"example.com/m/p","Test":"TestA"}
{"Action":"pass","Package":"example.com/m/p","Test":"TestA/sub"}
{"Action":"pass","Package":"example.com/m/p","Test":"TestA"}
build output that is not JSON
{"Action":"pass","Package":"example.com/m/p","Test":"TestB"}
{"Action":"output","Package":"example.com/m/p","Output":"ok  \texample.com/m/p\t0.01s\n"}
{"Action":"pass","Package":"example.com/m/p"}
`

func finalize(t *testing.T, plan *TestPlan, events string, mutate func(*TestRunReceipt)) *TestRunReceipt {
	t.Helper()
	terminal, cached, raw, err := ReadGoTestEvents(strings.NewReader(events))
	if err != nil {
		t.Fatal(err)
	}
	rec := &TestRunReceipt{Commit: plan.Commit, Base: plan.Base, TreeClean: true, Cached: cached, RawOutputSHA256: raw,
		Files: ReceiptFilesFromEvidence(plan.Evidence, plan.Evidence)}
	if mutate != nil {
		mutate(rec)
	}
	if err := FinalizeReceipt(rec, plan, terminal); err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestFinalizeReceipt_AllExpectedPassQualifies(t *testing.T) {
	rec := finalize(t, receiptPlan(t), passingRun, nil)
	if !rec.Qualifying || len(rec.Problems) != 0 {
		t.Fatalf("expected a qualifying receipt, problems: %v", rec.Problems)
	}
	if len(rec.ReceiptSHA256) != 64 || len(rec.RawOutputSHA256) != 64 {
		t.Fatalf("hashes missing: %q %q", rec.ReceiptSHA256, rec.RawOutputSHA256)
	}
	again := finalize(t, receiptPlan(t), passingRun, nil)
	if again.ReceiptSHA256 != rec.ReceiptSHA256 {
		t.Fatal("receipt hash is not deterministic")
	}
}

func TestFinalizeReceipt_EveryNonProofIsRejected(t *testing.T) {
	plan := receiptPlan(t)
	cases := []struct {
		name   string
		events string
		mutate func(*TestRunReceipt)
		want   string
	}{
		{"skip", strings.Replace(passingRun, `"pass","Package":"example.com/m/p","Test":"TestB"`, `"skip","Package":"example.com/m/p","Test":"TestB"`, 1), nil, "SKIP example.com/m/p.TestB"},
		{"fail", strings.Replace(passingRun, `"pass","Package":"example.com/m/p","Test":"TestB"`, `"fail","Package":"example.com/m/p","Test":"TestB"`, 1), nil, "FAIL example.com/m/p.TestB"},
		{"missing", strings.Replace(passingRun, `{"Action":"pass","Package":"example.com/m/p","Test":"TestB"}`+"\n", "", 1), nil, "MISSING example.com/m/p.TestB"},
		{"subtest pass is not the test's pass", `{"Action":"pass","Package":"example.com/m/p","Test":"TestA/sub"}` + "\n" + `{"Action":"pass","Package":"example.com/m/p","Test":"TestB"}` + "\n", nil, "MISSING example.com/m/p.TestA"},
		{"cached", passingRun + `{"Action":"output","Package":"example.com/m/p","Output":"ok  \texample.com/m/p\t(cached)\n"}` + "\n", nil, "test cache"},
		{"dirty tree", passingRun, func(r *TestRunReceipt) { r.TreeClean = false }, "not clean"},
		{"wrong commit", passingRun, func(r *TestRunReceipt) { r.Commit = "deadbeef" }, "does not match"},
		{"nonzero exit", passingRun, func(r *TestRunReceipt) { r.ExitCode = 1 }, "exited 1"},
		{"file changed during run", passingRun, func(r *TestRunReceipt) { r.Files[0].SHA256After = "bb" }, "p/a_test.go changed during the run"},
		{"file deleted during run", passingRun, func(r *TestRunReceipt) { r.Files[0].SHA256After = "" }, "p/a_test.go changed during the run"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := finalize(t, plan, tc.events, tc.mutate)
			if rec.Qualifying {
				t.Fatal("receipt must not qualify")
			}
			if !strings.Contains(strings.Join(rec.Problems, "\n"), tc.want) {
				t.Fatalf("problems %v do not mention %q", rec.Problems, tc.want)
			}
		})
	}
}

func TestFinalizeReceipt_ZeroExpectedTestsNeverQualify(t *testing.T) {
	plan, err := NewTestPlan("c", "b", &TestEvidence{Files: []TestFileEvidence{{File: "p/h_test.go", Status: TestFileHelperOnly, SHA256: "hh"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rec := finalize(t, plan, "", nil)
	if rec.Qualifying || !strings.Contains(strings.Join(rec.Problems, "\n"), "no expected tests") {
		t.Fatalf("a run that proves nothing must not qualify: %+v", rec)
	}
}
