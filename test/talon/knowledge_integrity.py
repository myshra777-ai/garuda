"""Check repository-bound knowledge using an owned, disposable PostgreSQL fixture."""
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import parse_qs, urlsplit

base, out = map(Path, sys.argv[1:])
url = os.environ["DATABASE_URL"]
db = urlsplit(url)
assert re.fullmatch(r"garuda_validation_[0-9]{8}T[0-9]{6}Z_[0-9]+", db.path[1:])
assert parse_qs(db.query)["host"] == [str(out / "socket")]


def sql(stmt):
    return subprocess.check_output(
        ["psql", "-X", "-v", "ON_ERROR_STOP=1", "-At", url, "-c", stmt],
        text=True, stderr=subprocess.PIPE, timeout=20,
    ).strip()


assert sql("SELECT run_id FROM _garuda_validation_marker "
           "WHERE created_by='garuda-validation-tooling'") == db.path[1:]
repo = out / "owner"
(repo / "docs").mkdir(parents=True)
policies = out / "policies"
policies.mkdir()
workspace = "g12-acceptance"
env = {
    **os.environ, "GARUDA_WORKSPACE": workspace, "GARUDA_REPO_ROOT": str(repo),
    "GARUDA_POLICY_DIR": str(policies), "GARUDA_MCP_ALLOWED_ROOTS": str(out),
    "GARUDA_MCP_READ_ONLY": "true", "GARUDA_CACHE_DIR": str(out / "cache"),
    "GARUDA_DISABLE_CACHE": "0", "GARUDA_COVERAGE_GATE": "strict",
}


def run(label, command, extra=None, wire=None):
    p = subprocess.run(command, cwd=repo, env=env | (extra or {}), input=wire,
                       text=True, capture_output=True, timeout=40)
    for name, contents in (("stdout", p.stdout), ("stderr", p.stderr), ("exit", str(p.returncode) + "\n")):
        (out / f"{label}.{name}").write_text(contents)
    return p


def cli(label, *args, extra=None):
    return run(label, [base / "garuda", *args], extra)


def git(path, *args):
    subprocess.run(["git", "-C", path, "-c", "user.name=Fixture",
                    "-c", "user.email=fixture@example.invalid", *args],
                   capture_output=True, check=True)


def mcp(label, name, args, *, method="tools/call", extra=None):
    request = {"name": f"garuda.{name}", "arguments": {"workspace": workspace, **args}}
    if method == "resources/read":
        request = {"workspace": workspace, **args}
    wire = "".join(json.dumps(msg) + "\n" for msg in [
        {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
            "protocolVersion": "2025-06-18", "clientInfo": {"name": "g12", "version": "1"},
            "capabilities": {},
        }},
        {"jsonrpc": "2.0", "method": "notifications/initialized"},
        {"jsonrpc": "2.0", "id": 2, "method": method, "params": request},
    ])
    (out / f"{label}.requests.jsonl").write_text(wire)
    p = run(label, [base / "garuda-mcp"], extra, wire)
    answer = next(row for row in map(json.loads, p.stdout.splitlines()) if row.get("id") == 2)
    if "error" in answer:
        return {"error": answer["error"]}
    field = "contents" if method == "resources/read" else "content"
    return json.loads(answer["result"][field][0]["text"])


def ingest(label, path):
    return cli(label, "docs", "ingest", str(path), "--json")


def guard(label, target="sample.go"):
    return mcp(label, "talon_verify_edit", {"repo_dir": str(repo), "files": target, "save_to_ledger": False})


def successful(p):
    assert p.returncode == 0, (p.args, p.stderr)
    return json.loads(p.stdout)


def outcome(result, expected, coverage):
    assert result["outcome"] == expected, result
    assert result["agent_should_proceed"] == (expected == "ALLOW"), result
    assert result["evidence_coverage"]["verdict"] == coverage, result


report = []


def passed(case):
    report.append({"case": case, "oracle_passed": True})


(repo / ".gitignore").write_text("docs/\n")
(repo / "go.mod").write_text("module example.com/g12accept\n\ngo 1.26\n")
source = repo / "sample.go"
source.write_text("package sample\nfunc KnownTarget() int { return Forbidden() }\nfunc Forbidden() int { return 1 }\n")
git(repo, "init", "-q")
git(repo, "add", ".")
git(repo, "commit", "-qm", "owner")
p = cli("index", "analyze", str(repo), "--save", "--no-cache")
assert p.returncode == 0, p.stderr

empty_cli = successful(cli("empty-cli", "docs", "graph", "--json"))
empty_mcp = mcp("empty-mcp", "docs_graph", {})
assert empty_cli == empty_mcp
assert empty_cli["status"] == "EMPTY" and empty_cli["components"] == [] and empty_cli["edge_count"] is None
passed("an empty workspace corpus has no synthetic supported specifications")
unavailable = url.replace(str(out / "socket"), str(out / "absent"))
assert cli("unavailable-cli", "docs", "graph", "--json", extra={"DATABASE_URL": unavailable}).returncode != 0
assert "error" in mcp("unavailable-mcp", "docs_graph", {}, extra={"DATABASE_URL": unavailable})
passed("unavailable documentation database is an explicit error")

doc = repo / "docs" / "control.md"
narrative = "# ADR 950: Owner\n\n## Context\n\nThis is a descriptive record.\n"
binding = "# ADR 950: Owner\n\n## Decision\n\nNever edit `sample.go` directly.\n"
doc.write_text(narrative)
assert successful(ingest("descriptive", doc))["claims_extracted"] == 0
outcome(guard("descriptive-allow"), "ALLOW", "COMPLETE")
warm = guard("descriptive-cache-hit")
outcome(warm, "ALLOW", "COMPLETE")
assert warm["cache_status"] == "hit"
doc.write_text(binding)
stale = guard("ignored-document-mutated")
outcome(stale, "BLOCK", "INCONCLUSIVE")
assert stale["cache_status"] != "hit" and any("stale" in x for x in stale["evidence_failures"])
p = cli("independent-check-stale", "check", ".", "--files", "sample.go", "--json", "--fail-on-review", "--auto-index=false")
assert p.returncode == 2 and json.loads(p.stdout)["governance_outcome"] == "BLOCK", p.stderr
passed("ignored document mutation invalidates shared and standalone authorization")

assert successful(ingest("owned-binding", doc))["claims_extracted"] == 1
owned = guard("owned-block")
outcome(owned, "BLOCK", "COMPLETE")
assert owned["protected_path_violations"][0]["document_path"] == "docs/control.md"
passed("legitimate owned rule establishes a block")

alien = out / "alien"
(alien / "docs").mkdir(parents=True)
other = alien / "docs" / doc.name
other.write_text(narrative)
git(alien, "init", "-q")
p = ingest("foreign-cli", other)
assert p.returncode != 0 and json.loads(p.stdout)["status"] == "FAILED"
rejected = mcp("foreign-mcp", "docs_ingest", {"path": str(other)}, extra={"GARUDA_MCP_READ_ONLY": "false"})
assert rejected["status"] == "FAILED", rejected
outcome(guard("block-after-foreign"), "BLOCK", "COMPLETE")
passed("foreign same-path ingestion cannot retire or replace owned protection")
assert cli("wrong-tenant", "docs", "ingest", str(doc), "--json",
           extra={"GARUDA_TENANT_ID": "00000000-0000-0000-0000-000000000002"}).returncode != 0
passed("document ingestion is tenant-scoped")

sql("ALTER TABLE document_claims RENAME TO fixture_document_claims")
try:
    failed = ingest("failed-storage-cli", doc)
    assert failed.returncode != 0 and json.loads(failed.stdout)["status"] == "FAILED"
    failed = mcp("failed-storage-mcp", "docs_ingest", {"path": str(doc)},
                 extra={"GARUDA_MCP_READ_ONLY": "false"})
    assert failed["status"] == "FAILED" and failed["claims_extracted"] == 0
    assert "error" in mcp("failed-graph-mcp", "docs_graph", {})
    assert cli("failed-query-cli", "docs", "query", "--json").returncode != 0
finally:
    sql("ALTER TABLE fixture_document_claims RENAME TO document_claims")
outcome(guard("block-after-storage-fault"), "BLOCK", "COMPLETE")
passed("failed persistence is explicit and preserves the preceding binding evidence")

broken = repo / "docs" / "bad.json"
broken.write_text('{"bad":\n')
bad = ingest("malformed-cli", broken)
assert bad.returncode != 0 and json.loads(bad.stdout)["status"] == "FAILED"
assert mcp("malformed-mcp", "docs_ingest", {"path": str(broken)},
           extra={"GARUDA_MCP_READ_ONLY": "false"})["status"] == "FAILED"
broken.unlink()
passed("invalid structured input is not empty successful ingestion")

with ThreadPoolExecutor(max_workers=2) as pool:
    futures = [pool.submit(ingest, f"concurrent-{i}", doc) for i in range(2)]
    for future in futures:
        assert successful(future.result())["claims_extracted"] == 1
assert sql("SELECT count(*) FROM governance_document_versions WHERE document_path='docs/control.md' AND superseded_at IS NULL") == "1"
assert sql("SELECT count(*) FROM document_claims WHERE document_path='docs/control.md'") == "1"
assert int(sql("SELECT count(*) FROM governance_document_versions WHERE document_path='docs/control.md' AND archived_claims IS NOT NULL")) >= 2
passed("concurrent duplicate ingestion leaves one current version and archived claims")

pop = successful(cli("populated-cli", "docs", "graph", "--json"))
assert pop == mcp("populated-mcp", "docs_graph", {})
component = next(c for c in pop["components"] if c["path"] == "docs/control.md")
assert component["provenance"] == "REPOSITORY_BOUND" and component["content_sha256"] and component["repository_id"]
assert component["line_start"] == 5 and component["status"] == "UNVERIFIED"
passed("populated CLI and MCP expose the same inspectable provenance without verified lineage")

doc.unlink()
deleted = guard("deleted-document")
outcome(deleted, "BLOCK", "INCONCLUSIVE")
assert deleted["protected_path_violations"]
doc.write_text(narrative)
successful(ingest("retire-by-reingest", doc))
outcome(guard("retirement-positive"), "ALLOW", "COMPLETE")
passed("deletion keeps the prior block until attributable re-ingestion retires it")

negated = repo / "docs" / "negated.md"
negated.write_text("# ADR 951: Advisory\n\n## Decision\n\nKnownTarget SHOULD NOT call Forbidden.\n")
successful(ingest("negated-modality", negated))
assert sql("SELECT modality FROM document_claims WHERE document_path='docs/negated.md'") == "SHOULD_NOT"
passed("SHOULD NOT is preserved")

verified_doc = repo / "docs" / "verified.md"
verified_doc.write_text("# ADR 952: Verified\n\n## Decision\n\n`KnownTarget` MUST call `Forbidden`.\n")
successful(ingest("verified-rule-ingest", verified_doc))
verification = successful(cli("verified-rule-check", "docs", "verify", "--json"))
assert verification["stats"]["supported"] >= 1, verification
verified_graph = successful(cli("verified-graph", "docs", "graph", "--json"))
supported = next(c for c in verified_graph["components"] if c["path"] == "docs/verified.md")
assert supported["status"] == "SUPPORTED" and supported["verification_graph_revision"]
passed("verified owned rule retains its status under the applicable graph")

fresh = successful(cli("current-contract-cli", "talon", "contract", "--json"))
uri = {"uri": "garuda://workspace/adr-guardrails"}
fresh_mcp = mcp("current-contract-mcp", "", uri, method="resources/read")
assert fresh["freshness"] == fresh_mcp["freshness"] == "CURRENT" and fresh["evidence_identity"] == fresh_mcp["evidence_identity"]
source.write_text(source.read_text() + "\nfunc Changed() {}\n")
stale_cli = successful(cli("stale-contract-cli", "talon", "contract", "--json"))
stale_mcp = mcp("stale-contract-mcp", "", uri, method="resources/read")
assert stale_cli["freshness"] == stale_mcp["freshness"] == "INAPPLICABLE"
stale_report = successful(cli("stale-verified-graph", "docs", "graph", "--json"))
stale_supported = next(c for c in stale_report["components"] if c["path"] == "docs/verified.md")
assert stale_supported["status"] == "UNVERIFIED" and stale_supported["recorded_status"] == "SUPPORTED"
assert not stale_cli.get("evidence_identity") and "ACTIVE (FAIL-CLOSED)" not in stale_cli["markdown"]
git(repo, "checkout", "--", "sample.go")
passed("draft freshness is equal across CLI and MCP and detects stale source")

sql("""INSERT INTO document_claims
(workspace_id,tenant_id,document_path,document_title,line_start,line_end,raw_statement,subject,modality,predicate,object,status)
SELECT id,tenant_id,'history.md','Unknown origin',1,1,'Legacy claim','KnownTarget','MUST','CALLS','Forbidden','SUPPORTED'
FROM workspaces WHERE name='g12-acceptance'""")
history = successful(cli("historical-graph-cli", "docs", "graph", "--json"))
legacy = next(c for c in history["components"] if c["path"] == "history.md")
assert legacy["provenance"] == "UNRESOLVED" and legacy["status"] == "UNVERIFIED"
assert legacy["recorded_status"] == "SUPPORTED"
outcome(guard("unresolved-history"), "BLOCK", "INCONCLUSIVE")
passed("legacy evidence is preserved and cannot confer authorization")

print(json.dumps(report, indent=2))
