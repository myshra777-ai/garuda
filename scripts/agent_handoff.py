#!/usr/bin/env python3
# Copyright 2026 Rohit Mishra
# SPDX-License-Identifier: Apache-2.0
"""Publish, discover and verify agent handoffs through Garuda's existing MCP tools.

    agent_handoff.py publish --task T --from claude --to codex --narrative notes.json [--repo DIR]
    agent_handoff.py latest  --task T --agent codex [--json]
    agent_handoff.py verify  --task T --agent codex [--repo DIR]

publish fills the repository facts itself (branch, worktree, commit, changed files,
graph fingerprint, policy digest), merges the agent's narrative, and stores a
garuda.continuity/v1 envelope with garuda.create_task + garuda.handoff. latest reads
the newest active checkpoint for the task alias with garuda.resume (inspect_only).
verify re-derives the facts from the receiver's view of the repository and checks
each code claim against Garuda's deterministic graph of the stated commit.
"""
import argparse, hashlib, json, os, re, subprocess, sys, tempfile, time, uuid

GARUDA = os.environ.get("GARUDA_BIN", "garuda")
GARUDA_MCP = os.environ.get("GARUDA_MCP_BIN", os.path.join(os.path.dirname(GARUDA), "garuda-mcp") if os.path.dirname(GARUDA) else "garuda-mcp")
MCP_CWD = os.environ.get("GARUDA_HANDOFF_MCP_CWD")  # directory whose .env configures garuda-mcp; default: --repo
REPO_FOR_MCP = "."
NARRATIVE_FIELDS = ["current_task", "assigned_scope", "completed_work", "pending_work", "acceptance_criteria",
                    "tests_executed", "failed_experiments", "known_defects", "blockers", "decisions",
                    "evidence", "dependencies", "next_actions", "code_claims"]


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], capture_output=True, text=True, check=True).stdout.strip()


class Unavailable(Exception):
    """The handoff store (garuda-mcp and its database) could not answer."""


def mcp(calls):
    """Run tool calls against one garuda-mcp process; returns parsed tool results."""
    msgs = [{"jsonrpc": "2.0", "id": 0, "method": "initialize",
             "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "agent_handoff", "version": "1"}}},
            {"jsonrpc": "2.0", "method": "notifications/initialized"}]
    for i, (name, args) in enumerate(calls, 1):
        msgs.append({"jsonrpc": "2.0", "id": i, "method": "tools/call", "params": {"name": name, "arguments": args}})
    try:
        proc = subprocess.run([GARUDA_MCP], input="\n".join(json.dumps(m) for m in msgs) + "\n",
                              capture_output=True, text=True, cwd=MCP_CWD or REPO_FOR_MCP, timeout=120)
    except (OSError, subprocess.TimeoutExpired) as e:
        raise Unavailable(f"{GARUDA_MCP}: {e}")
    out = proc.stdout
    res = {}
    for line in out.splitlines():
        try:
            d = json.loads(line)
        except ValueError:
            continue
        if d.get("id", 0) >= 1:
            if "error" in d:
                res[d["id"]] = {"error": d["error"].get("message")}
            else:
                res[d["id"]] = json.loads(d["result"]["content"][0]["text"])
    if not res:
        raise Unavailable(f"{GARUDA_MCP} exited {proc.returncode} without answering: {proc.stderr.strip()[-300:] or 'no output'}")
    return [res.get(i, {"error": "no response"}) for i in range(1, len(calls) + 1)]


def envelope(r, task):
    """The handoff envelope inside a resume reply, or None. A server without a
    database answers resume with status 'restored' and a placeholder state;
    that is not a handoff."""
    state = r.get("state") or {}
    if state.get("schema_version") != "garuda.continuity/v1" or not state.get("repo_revision"):
        return None
    return state


def analysis(repo):
    with tempfile.TemporaryDirectory() as td:
        out = os.path.join(td, "a.json")
        # --no-cache: a stale parse cache once dropped a JS function from one
        # checkout's graph, so the fingerprints of identical trees differed.
        subprocess.run([GARUDA, "analyze", repo, "--no-cache", "-o", out], capture_output=True, text=True, cwd=repo, timeout=600)
        return json.load(open(out))


def policy_digest(repo):
    h = hashlib.sha256()
    pol = os.path.join(repo, "policies")
    for root, _, files in sorted(os.walk(pol)):
        for f in sorted(files):
            if f.endswith((".yaml", ".yml")):
                p = os.path.join(root, f)
                h.update(os.path.relpath(p, repo).encode() + b"\0" + hashlib.sha256(open(p, "rb").read()).digest())
    return h.hexdigest()


def repo_facts(repo):
    a = analysis(repo)
    status = git(repo, "status", "--porcelain", "--untracked-files=no")
    return {
        "repository": git(repo, "config", "--get", "remote.origin.url"),
        "branch": git(repo, "rev-parse", "--abbrev-ref", "HEAD"),
        "worktree": os.path.abspath(repo),
        "repo_revision": git(repo, "rev-parse", "HEAD"),
        "base_revision": git(repo, "merge-base", "HEAD", "origin/main"),
        "worktree_dirty": bool(status),
        "files_modified": sorted({l[3:] for l in status.splitlines()} |
                                 set(filter(None, git(repo, "diff", "--name-only", "origin/main...HEAD").splitlines()))),
        "graph_fingerprint": a["fingerprint"],
        "policy_digest": policy_digest(repo),
    }


def publish(a):
    narrative = json.load(open(a.narrative))
    missing = [f for f in ("current_task", "completed_work", "pending_work", "acceptance_criteria") if not narrative.get(f)]
    if missing:
        sys.exit(f"narrative is missing {', '.join(missing)}")
    started = time.time()
    env = {"schema_version": "garuda.continuity/v1", "envelope_id": str(uuid.uuid4()), "task_id": a.task,
           "tenant_id": os.environ.get("GARUDA_TENANT_ID", "00000000-0000-0000-0000-000000000001"),
           "workspace": a.workspace, "owner_agent_id": a.source, "target_agent_id": a.target,
           "agent": {"id": a.source, "session_id": a.session or os.environ.get("CLAUDE_SESSION_ID") or os.environ.get("CODEX_SESSION_ID") or "unknown"},
           "published_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
           **repo_facts(a.repo), **{k: narrative.get(k, []) for k in NARRATIVE_FIELDS}}
    env["summary_markdown"] = render(env)
    created, handed = mcp([("garuda.create_task", {"task_id": a.task, "title": narrative["current_task"][:200],
                                                    "owner_agent_id": a.source}),
                           ("garuda.handoff", {"task_id": a.task, "source_agent_id": a.source, "target_agent_id": a.target,
                                               "reason": f"handoff {a.source} -> {a.target}", "checkpoint_data": env})])
    result = {"create_task": created, "handoff": handed, "publish_seconds": round(time.time() - started, 1),
              "envelope_bytes": len(json.dumps(env))}
    print(json.dumps(result, indent=2))
    if "error" in handed or handed.get("status") in ("rejected", "error"):
        sys.exit(1)


def latest(a):
    r = mcp([("garuda.resume", {"agent_id": a.agent, "checkpoint_id": a.task, "inspect_only": True})])[0]
    state = envelope(r, a.task)
    if state is None:
        sys.exit(f"no handoff envelope for {a.task}: {json.dumps(r)[:300]}")
    if a.json:
        print(json.dumps(r, indent=2))
    else:
        print(state.get("summary_markdown") or json.dumps(state, indent=2))
    return r


def verify(a):
    r = mcp([("garuda.resume", {"agent_id": a.agent, "checkpoint_id": a.task, "inspect_only": True})])[0]
    env = envelope(r, a.task)
    if env is None:
        sys.exit(f"no handoff envelope for {a.task}: {json.dumps(r)[:300]}")
    repo, sha, checks = a.repo, env["repo_revision"], []

    def check(name, ok, detail=""):
        checks.append({"check": name, "ok": bool(ok), "detail": detail})

    try:
        git(repo, "fetch", "-q", "origin")
    except subprocess.CalledProcessError:
        pass
    try:
        git(repo, "cat-file", "-e", sha + "^{commit}")
        check("commit exists", True, sha)
    except subprocess.CalledProcessError:
        check("commit exists", False, sha)
    branch_tip = ""
    try:
        branch_tip = git(repo, "rev-parse", "origin/" + env["branch"])
    except subprocess.CalledProcessError:
        pass
    check("sender work committed", not env.get("worktree_dirty"),
          "uncommitted changes in the sender's worktree are invisible to other checkouts" if env.get("worktree_dirty") else "")
    check("pushed branch at stated commit", branch_tip == sha, f"origin/{env['branch']}={branch_tip or 'missing'}")
    here = repo_facts(repo)
    same_tree = here["repo_revision"] == sha and here["worktree_dirty"] == env.get("worktree_dirty")
    check("graph fingerprint reproduced", (not same_tree) or here["graph_fingerprint"] == env["graph_fingerprint"],
          "compared" if same_tree else "skipped: receiver checkout differs from the sender's state")
    check("policy digest unchanged", here["policy_digest"] == env["policy_digest"])
    entities = {}
    for e in analysis(repo)["entities"]:
        entities.setdefault(e["name"], set()).add(os.path.relpath(e.get("file", ""), os.path.abspath(repo)) if os.path.isabs(e.get("file", "")) else e.get("file", ""))
    for c in env.get("code_claims", []):
        sym, f = c.get("symbol", ""), c.get("file", "")
        if f.endswith(("_test.go", ".test.ts", ".spec.ts", ".test.js")) or os.path.basename(f).startswith("test_"):
            # Test files are not in Garuda's graph; confirm the declaration in the stated commit instead.
            found = subprocess.run(["git", "-C", repo, "grep", "-qwF", sym, sha, "--", f]).returncode == 0
            check(f"claim {sym} in {f}", found, "git grep at stated commit (test files are not indexed)")
            continue
        files = entities.get(sym, set())
        check(f"claim {sym} in {f}", f in files, ", ".join(sorted(files)[:3]) or "symbol not in graph")
    conflicts = scope_conflicts(env)
    check("scope consistent with pending work", not conflicts, "; ".join(conflicts))
    for item in env.get("evidence", []):
        path = item if isinstance(item, str) else ""
        if path.startswith("/"):
            check(f"evidence exists: {path}", os.path.exists(path.split()[0]))
    out = {"task": a.task, "from": env.get("owner_agent_id"), "commit": sha,
           "passed": sum(c["ok"] for c in checks), "total": len(checks), "checks": checks}
    print(json.dumps(out, indent=2))
    sys.exit(0 if out["passed"] == out["total"] else 3)


FORBID = re.compile(r"(?:do not|don't|must not|never|NOT)\s+(?:modify|edit|change|touch)\s+([\w./-]+\.\w+|[\w./-]+/)", re.I)


def scope_conflicts(env):
    """Paths the scope forbids that the pending work or next actions still need."""
    scope = " ".join(map(str, env.get("assigned_scope", [])))
    work = " ".join(map(str, env.get("pending_work", []) + env.get("next_actions", [])))
    return [f"scope forbids {p} but pending work mentions it" for p in FORBID.findall(scope) if p in work]


def render(e):
    def section(title, items):
        if not items:
            return ""
        lines = [f"- {json.dumps(i) if isinstance(i, (dict, list)) else i}" for i in (items if isinstance(items, list) else [items])]
        return f"\n### {title}\n" + "\n".join(lines) + "\n"
    head = (f"## Handoff: {e['task_id']} ({e['owner_agent_id']} -> {e['target_agent_id']})\n"
            f"`{e['branch']}` @ `{e['repo_revision'][:12]}`{' (dirty)' if e['worktree_dirty'] else ''} in `{e['worktree']}`\n"
            f"graph `{e['graph_fingerprint'][:12]}` · policies `{e['policy_digest'][:12]}` · {e['published_at']}\n")
    return head + "".join(section(t, e.get(k)) for t, k in [
        ("Task", "current_task"), ("Scope", "assigned_scope"), ("Done", "completed_work"), ("Not done", "pending_work"),
        ("Acceptance", "acceptance_criteria"), ("Tests run", "tests_executed"), ("Rejected approaches", "failed_experiments"),
        ("Known defects", "known_defects"), ("Blockers", "blockers"), ("Decisions", "decisions"), ("Evidence", "evidence"),
        ("Depends on", "dependencies"), ("Next", "next_actions"), ("Files", "files_modified")])


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = p.add_subparsers(dest="cmd", required=True)
    pb = sub.add_parser("publish")
    pb.add_argument("--task", required=True); pb.add_argument("--from", dest="source", required=True)
    pb.add_argument("--to", dest="target", required=True); pb.add_argument("--narrative", required=True)
    pb.add_argument("--repo", default="."); pb.add_argument("--workspace", default=os.environ.get("GARUDA_HANDOFF_WORKSPACE", "go-validation-10"))
    pb.add_argument("--session")
    for name in ("latest", "verify"):
        sp = sub.add_parser(name)
        sp.add_argument("--task", required=True); sp.add_argument("--agent", required=True)
        sp.add_argument("--repo", default="."); sp.add_argument("--json", action="store_true")
    a = p.parse_args()
    global REPO_FOR_MCP
    REPO_FOR_MCP = os.path.abspath(a.repo)
    try:
        {"publish": publish, "latest": latest, "verify": verify}[a.cmd](a)
    except Unavailable as e:
        print(f"handoff store unavailable: {e}", file=sys.stderr)
        sys.exit(2)


if __name__ == "__main__":
    main()
