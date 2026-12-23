#!/usr/bin/env python3
# Copyright 2026 Rohit Mishra
# SPDX-License-Identifier: Apache-2.0
"""Acceptance scenarios for scripts/agent_handoff.py, hermetic: a throwaway git
repository with a bare remote, and stub garuda / garuda-mcp from
scripts/testdata/handoff. Run: python3 scripts/agent_handoff_test.py"""
import json, os, subprocess, sys, tempfile, unittest

HERE = os.path.dirname(os.path.abspath(__file__))
SCRIPT = os.path.join(HERE, "agent_handoff.py")
STUBS = os.path.join(HERE, "testdata", "handoff")


def sh(cwd, *cmd):
    return subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, check=True).stdout.strip()


class HandoffScenarios(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        t = self.tmp.name
        self.remote, self.repo = os.path.join(t, "remote.git"), os.path.join(t, "work")
        sh(t, "git", "init", "-q", "--bare", "-b", "main", self.remote)
        sh(t, "git", "clone", "-q", self.remote, self.repo)
        for k, v in (("user.email", "t@example.invalid"), ("user.name", "t")):
            sh(self.repo, "git", "config", k, v)
        os.makedirs(os.path.join(self.repo, "pkg"))
        self.write("pkg/a.go", "package pkg\n\nfunc Real() {}\n")
        self.commit("base")
        sh(self.repo, "git", "push", "-q", "-u", "origin", "main")
        sh(self.repo, "git", "checkout", "-q", "-b", "feature")
        self.write("pkg/b.go", "package pkg\n\nfunc Added() {}\n")
        self.commit("work")
        sh(self.repo, "git", "push", "-q", "-u", "origin", "feature")
        self.env = dict(os.environ, GARUDA_BIN=os.path.join(STUBS, "garuda"),
                        GARUDA_MCP_BIN=os.path.join(STUBS, "garuda-mcp"),
                        HANDOFF_STUB_STATE=os.path.join(t, "store.json"), HANDOFF_STUB_MODE="")
        self.narrative = {"current_task": "t", "completed_work": ["added Added"], "pending_work": ["more"],
                          "acceptance_criteria": ["tests pass"],
                          "code_claims": [{"symbol": "Added", "file": "pkg/b.go"}]}

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, rel, text):
        with open(os.path.join(self.repo, rel), "w") as f:
            f.write(text)

    def commit(self, msg):
        sh(self.repo, "git", "add", "-A")
        sh(self.repo, "git", "commit", "-q", "-m", msg)

    def run_cmd(self, *args, mode=""):
        env = dict(self.env, HANDOFF_STUB_MODE=mode)
        return subprocess.run([sys.executable, SCRIPT, *args, "--repo", self.repo], cwd=self.repo,
                              env=env, capture_output=True, text=True)

    def publish(self, **overrides):
        path = os.path.join(self.tmp.name, "narrative.json")
        with open(path, "w") as f:
            json.dump({**self.narrative, **overrides}, f)
        r = self.run_cmd("publish", "--task", "t1", "--from", "claude", "--to", "codex", "--narrative", path)
        self.assertEqual(r.returncode, 0, r.stderr)

    def verify(self):
        r = self.run_cmd("verify", "--task", "t1", "--agent", "codex")
        out = json.loads(r.stdout) if r.stdout.startswith("{") else {}
        return r.returncode, {c["check"]: c["ok"] for c in out.get("checks", [])}, r

    def test_clean_handoff_verifies(self):
        self.publish()
        code, checks, r = self.verify()
        self.assertEqual(code, 0, r.stdout)
        self.assertTrue(all(checks.values()), checks)

    def test_store_outage_is_reported_not_a_traceback(self):
        path = os.path.join(self.tmp.name, "n.json")
        with open(path, "w") as f:
            json.dump(self.narrative, f)
        r = self.run_cmd("publish", "--task", "t1", "--from", "claude", "--to", "codex", "--narrative", path, mode="down")
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("handoff store unavailable", r.stderr)
        self.assertNotIn("Traceback", r.stderr)

    def test_server_without_database_is_not_mistaken_for_a_handoff(self):
        self.publish()
        r = self.run_cmd("latest", "--task", "t1", "--agent", "codex", mode="nodb")
        self.assertNotEqual(r.returncode, 0)
        self.assertIn("no handoff envelope", r.stderr)

    def test_stale_checkpoint_after_branch_moved(self):
        self.publish()
        self.write("pkg/c.go", "package pkg\n\nfunc Later() {}\n")
        self.commit("later")
        sh(self.repo, "git", "push", "-q")
        code, checks, _ = self.verify()
        self.assertEqual(code, 3)
        self.assertFalse(checks["pushed branch at stated commit"])

    def test_conflicting_scope_instructions(self):
        self.publish(assigned_scope=["do NOT modify pkg/a.go"], pending_work=["fix the bug in pkg/a.go"])
        code, checks, _ = self.verify()
        self.assertEqual(code, 3)
        self.assertFalse(checks["scope consistent with pending work"])

    def test_incorrect_evidence_and_claims(self):
        self.publish(code_claims=[{"symbol": "Added", "file": "pkg/b.go"}, {"symbol": "Invented", "file": "pkg/b.go"}],
                     evidence=["/nonexistent/garuda/evidence.json"])
        code, checks, _ = self.verify()
        self.assertEqual(code, 3)
        self.assertTrue(checks["claim Added in pkg/b.go"])
        self.assertFalse(checks["claim Invented in pkg/b.go"])
        self.assertFalse(checks["evidence exists: /nonexistent/garuda/evidence.json"])

    def test_uncommitted_sender_work_is_flagged(self):
        self.write("pkg/b.go", "package pkg\n\nfunc Added() {}\n\nfunc Draft() {}\n")
        self.publish()
        code, checks, _ = self.verify()
        self.assertEqual(code, 3)
        self.assertFalse(checks["sender work committed"])


if __name__ == "__main__":
    unittest.main()
