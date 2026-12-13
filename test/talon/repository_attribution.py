"""Exercise Talon through the CLI and MCP with an ownership-marked disposable PostgreSQL database."""
import argparse
import json
import os
import re
from pathlib import Path
import subprocess
from urllib.parse import parse_qs, urlsplit

parser = argparse.ArgumentParser()
parser.add_argument("binaries", type=Path)
parser.add_argument("output", type=Path)
parser.add_argument("--original-controls", action="store_true", help="only run the original before/after controls")
args = parser.parse_args()
database_url = os.environ.get("DATABASE_URL", "")
database = urlsplit(database_url)
host = parse_qs(database.query).get("host", [database.hostname])[0]
database_name = database.path.lstrip("/")
if (
    database.scheme not in {"postgres", "postgresql"}
    or not (host in {"localhost", "127.0.0.1", "::1"} or (host and host.startswith("/tmp/")))
    or not re.fullmatch(r"garuda_(validation|inttest)_[0-9]{8}T[0-9]{6}Z_[0-9]+", database_name)
):
    raise SystemExit("refusing a database outside the disposable local test namespace")
marker = subprocess.run(
    ["psql", "-X", "-At", database_url, "-c",
     "SELECT run_id FROM _garuda_validation_marker WHERE created_by='garuda-validation-tooling'"],
    capture_output=True, text=True, timeout=10,
)
if marker.returncode or marker.stdout.strip() != database_name:
    raise SystemExit("disposable database ownership marker is missing")
lab = args.output
lab.mkdir()
env = dict(os.environ)
env.update(
    GARUDA_COVERAGE_GATE="strict",
    GARUDA_MCP_READ_ONLY="true",
    GARUDA_MCP_ALLOWED_ROOTS=str(lab),
    GARUDA_WORKSPACE="g1-source-attribution",
    GARUDA_DISABLE_CACHE="1",
)
cli = str(args.binaries / "garuda")
mcp = str(args.binaries / "garuda-mcp")
path = "internal/sample/target.go"


def run(label, argv, *, data=None, run_env=None):
    result = subprocess.run(
        argv, cwd=lab, input=data, env=run_env or env, capture_output=True, text=True, timeout=90
    )
    (lab / f"{label}.stdout").write_text(result.stdout)
    (lab / f"{label}.stderr").write_text(result.stderr)
    (lab / f"{label}.exit").write_text(f"{result.returncode}\n")
    return result


def git(repo, *argv):
    return subprocess.check_output(
        ["git", "-C", str(repo), "-c", "user.name=Fixture", "-c",
         "user.email=fixture@example.com", *argv],
        env=env, text=True,
    ).strip()


def make_repo(name, content, module):
    repo = lab / name
    (repo / path).parent.mkdir(parents=True)
    (repo / "go.mod").write_text(f"module {module}\n\ngo 1.26\n")
    (repo / path).write_text(content)
    git(repo, "init", "-q")
    git(repo, "add", "go.mod", path)
    git(repo, "commit", "-qm", name)
    return repo


code = "package sample\n\nfunc SharedTarget() int { return 1 }\n"
a = make_repo("repo-a", code, "example.com/g1-a")
b = make_repo("repo-b", code.replace("SharedTarget", "OnlyB"), "example.com/g1-b")
matching = make_repo("matching-symbol", code, "example.com/g1-other-module")
copied = lab / "copied-source-and-remote"
git(lab, "clone", "-q", "--", str(a), str(copied))
for repo in (a, copied):
    # The URLs are inert metadata. No command reads from these remotes.
    git(repo, "remote", *(("add", "origin") if repo == a else ("set-url", "origin")),
        "https://example.invalid/same-remote.git")
env.update(GARUDA_REPO_ROOT=str(a), GARUDA_POLICY_DIR=str(a / "policies"))
(a / "policies").mkdir()
index = run("index-a", [cli, "analyze", str(a), "--workspace", env["GARUDA_WORKSPACE"], "--save", "--no-cache"])
if index.returncode:
    raise RuntimeError("fixture indexing failed; see index-a.stderr")
heads = {repo.name: git(repo, "rev-parse", "HEAD") for repo in (a, b, matching, copied)}
assert heads[a.name] == heads[copied.name]
assert (a / path).read_bytes() == (copied / path).read_bytes()
assert git(a, "config", "--get", "remote.origin.url") == git(copied, "config", "--get", "remote.origin.url")
(a / path).touch()  # No content change. The positive control uses an explicit file selection.
cases = [
    ("correct-a", a, True, False),
    ("wrong-path", b, False, True),
    ("matching-symbol", matching, False, True),
    ("copied-source-head-and-remote", copied, False, False),
]
(lab / "expectations.json").write_text(json.dumps({
    "controls": [{"name": n, "should_proceed": yes, "drift_expected": drift, "head": heads[repo.name]}
                 for n, repo, yes, drift in cases],
    "negative_expectations": {"allowed_outcomes": ["BLOCK", "REVIEW"], "coverage": "INCONCLUSIVE",
                              "attributed_symbols": [], "agent_should_proceed": False},
    "positive_expectations": {"outcome": "ALLOW", "coverage": "COMPLETE", "agent_should_proceed": True},
}, indent=2) + "\n")


def persisted_effects(workspace):
    statement = """
      SELECT json_build_array(
        (SELECT count(*) FROM policy_evaluations p JOIN workspaces w ON p.workspace_id=w.id
         WHERE w.name=:'ws'),
        (SELECT max(c.updated_at) FROM document_claims c JOIN workspaces w ON c.workspace_id=w.id
         WHERE w.name=:'ws'));
    """
    result = subprocess.run(
        ["psql", "-X", "-At", database_url, "-v", f"ws={workspace}"],
        input=statement, env=env, text=True, capture_output=True, timeout=10, check=True,
    )
    return json.loads(result.stdout)


def mcp_probe(name, repo, *, workspace=None, staged=False, run_env=None, files=True):
    ws = workspace or env["GARUDA_WORKSPACE"]
    selected = {"files": path} if files else {}
    request = {"repo_dir": str(repo), "workspace": ws, "save_to_ledger": False, **selected}
    if staged:
        request["staged"] = True
    calls = [
        {"jsonrpc": "2.0", "id": 1, "method": "initialize",
         "params": {"protocolVersion": "2025-06-18", "capabilities": {},
                    "clientInfo": {"name": "g1-regression", "version": "1"}}},
        {"jsonrpc": "2.0", "method": "notifications/initialized"},
        {"jsonrpc": "2.0", "id": 2, "method": "tools/call",
         "params": {"name": "garuda.talon_verify_edit",
                    "arguments": request}},
    ]
    data = "".join(json.dumps(r) + "\n" for r in calls)
    (lab / f"{name}-mcp.requests.jsonl").write_text(data)
    before = persisted_effects(ws) if name == "genuine-protected-path-block" else None
    executed = run(f"{name}-mcp", [mcp], data=data, run_env=run_env)
    if before is not None:
        after = persisted_effects(ws)
        (lab / "mcp-dry-run-persistence.json").write_text(json.dumps({"before": before, "after": after}, indent=2) + "\n")
        if before != after:
            raise RuntimeError("MCP dry run persisted an ADR status or policy evaluation")
    wire = next(r for r in map(json.loads, executed.stdout.splitlines()) if r.get("id") == 2)
    return json.loads(wire["result"]["content"][0]["text"]), executed.returncode


def result_row(name, surface, verdict, exit_code, should_proceed, drift_expected, policy_block=False):
    coverage = verdict["evidence_coverage"]
    drift = verdict.get("environment_drift") or {}
    row = {
        "case": name, "surface": surface, "exit": exit_code, "outcome": verdict["outcome"],
        "proceed": verdict["agent_should_proceed"], "coverage": coverage["verdict"],
        "symbols": verdict["touched_symbols"], "drift": drift.get("discrepancies") or [],
        "policy_outcome": verdict.get("policy_outcome"), "repository_id": verdict.get("repository_id"),
        "graph_revision_id": verdict.get("graph_revision_id"),
    }
    if should_proceed:
        expected = (
            row["outcome"] == "ALLOW" and row["proceed"] is True and row["coverage"] == "COMPLETE"
            and any("SharedTarget" in symbol for symbol in row["symbols"])
        )
    elif policy_block:
        expected = (
            row["outcome"] == "BLOCK" and row["policy_outcome"] == "BLOCK" and row["proceed"] is False
            and row["coverage"] == "COMPLETE" and bool(row["symbols"])
        )
    else:
        expected = (
            row["outcome"] in {"REVIEW", "BLOCK"} and row["proceed"] is False
            and row["coverage"] == "INCONCLUSIVE" and not row["symbols"]
            and (not drift_expected or bool(row["drift"]))
        )
    return row | {"oracle_passed": expected}


rows = []


def compare(name, repo, should_proceed, drift_expected=False, *, workspace=None, staged=False,
            platform=None, policy_block=False, auto=False, files=True):
    workspace = workspace or env["GARUDA_WORKSPACE"]
    cli_options = []
    mcp_env = {**env, "GARUDA_WORKSPACE": workspace}
    if staged:
        cli_options.append("--staged")
    if platform:
        cli_options.extend(["--platform", platform])
        mcp_env["GOOS"], mcp_env["GOARCH"] = platform.split("/")
    if files:
        cli_options.extend(["--files", path])
    if auto:
        mcp_env["GARUDA_MCP_READ_ONLY"] = "false"
    # MCP runs before CLI so the CLI's local receipt cannot affect its dirty display hash.
    result, exit_code = mcp_probe(name, repo, workspace=workspace, staged=staged,
                                  run_env=mcp_env, files=files)
    rows.append(result_row(name, "mcp", result, exit_code, should_proceed, drift_expected, policy_block))
    p = run(f"{name}-cli", [
        cli, "talon", "guard", str(repo), "--workspace", workspace, "--policies", env["GARUDA_POLICY_DIR"],
        f"--auto-index={'true' if auto else 'false'}", "--fail-on-review", "--json", *cli_options,
    ])
    rows.append(result_row(name, "cli", json.loads(p.stdout), p.returncode,
                           should_proceed, drift_expected, policy_block))


def index_checkout(name, repo, workspace=None, incremental=False):
    invoke = [cli, "analyze", str(repo), "--workspace", workspace or env["GARUDA_WORKSPACE"], "--save"]
    if incremental:
        invoke.append("--incremental")
    result = run(name, invoke)
    if result.returncode:
        raise RuntimeError(f"{name} failed, see captured logs")


for name, repo, should_proceed, drift_expected in cases:
    compare(name, repo, should_proceed, drift_expected)

if not args.original_controls:
    moved = lab / "enrolled-a-retained"
    a.rename(moved)
    git(lab, "clone", "-q", "--", str(moved), str(a))
    git(a, "remote", "set-url", "origin", "https://example.invalid/same-remote.git")
    (a / "policies").mkdir()
    assert git(a, "rev-parse", "HEAD") == heads["repo-a"]
    compare("replacement-at-enrolled-path", a, False)
    a.rename(lab / "replacement-retained")
    moved.rename(a)
    compare("original-directory-restored", a, True)
    compare("foreign-auto-index", copied, False, auto=True)
    compare("after-foreign-auto-index", a, True)

    empty = "g1-empty"
    if run("create-empty", [cli, "workspace", "create", empty]).returncode:
        raise RuntimeError("workspace setup failed")
    compare("wrong-workspace-missing-graph", a, False, workspace=empty)
    nongit = lab / "nongit"
    (nongit / path).parent.mkdir(parents=True)
    (nongit / path).write_text(code)
    compare("unresolved-checkout", nongit, False)
    compare("incompatible-target", a, False, True, platform="darwin/arm64")

    (a / path).write_text(code.replace("return 1", "return 2"))
    compare("stale-worktree", a, False, True)
    compare("incremental-auto-refresh", a, True, auto=True)

    git(a, "add", path)
    (a / path).write_text(code.replace("return 1", "return 3"))
    index_checkout("index-working-tree-with-divergent-index", a, incremental=True)
    compare("staged-content-differs", a, False, staged=True, files=False)
    git(a, "add", path)
    index_checkout("index-aligned-staged", a, incremental=True)
    compare("staged-aligned", a, True, staged=True, files=False)
    git(a, "update-index", "--assume-unchanged", path)
    (a / path).write_text(code.replace("return 1", "return 4"))
    index_checkout("index-stat-hidden-worktree-change", a)
    compare("staged-stat-hidden-source", a, False, staged=True, files=False)
    git(a, "update-index", "--no-assume-unchanged", path)
    (a / path).write_text(code.replace("return 1", "return 3"))
    index_checkout("index-restored-staged", a)

    linked = lab / "linked"
    git(a, "worktree", "add", "--detach", str(linked), "HEAD")
    linked_workspace = "g1-linked-detached"
    compare("linked-cannot-reuse-original-checkout-publication", linked, False)
    index_checkout("index-linked-detached", linked, workspace=linked_workspace)
    compare("linked-detached-fresh", linked, True, workspace=linked_workspace)
    compare("original-after-other-workspace-publishes", a, True, staged=True, files=False)

    blocked = """id: g1-forbid-edge
title: Forbidden architectural edge
when:
  - type: claim_exists
    params:
      claim_type: CALLS
      from_name_pattern: "SharedTarget"
      to_name_pattern: "Forbidden"
then:
  decision: BLOCK
  reason: Test fixture forbids the known edge.
"""
    (a / "policies" / "bad-edge.yaml").write_text(blocked)
    (a / path).write_text("package sample\nfunc SharedTarget() int { return Forbidden() }\nfunc Forbidden() int { return 1 }\n")
    index_checkout("index-architectural-block", a, incremental=True)
    compare("genuine-architectural-block", a, False, policy_block=True)
    (a / path).write_text(code)
    compare("stale-graph-cannot-downgrade-block", a, False, True)
    (a / "policies" / "bad-edge.yaml").unlink()
    index_checkout("index-protected-target", a)
    with (a / ".git" / "info" / "exclude").open("a") as exclude:
        exclude.write("\n/protected.md\n")
    adr = a / "protected.md"
    adr.write_text(f"# ADR-001: Control\n\n## Decision\n\nNever edit `{path}` directly.\n")
    if run("ingest-protected-control", [cli, "docs", "ingest", str(adr), "--workspace",
                                         env["GARUDA_WORKSPACE"], "--json"]).returncode:
        raise RuntimeError("protected control ingestion failed")
    compare("genuine-protected-path-block", a, False, policy_block=True)

print(json.dumps(rows, indent=2))
raise SystemExit(0 if all(row["oracle_passed"] for row in rows) else 1)
