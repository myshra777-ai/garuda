"""Talon evidence integrity assertions against an owned disposable PostgreSQL fixture."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import statistics
import time
from urllib.parse import parse_qs, urlsplit

parser = argparse.ArgumentParser()
parser.add_argument("binaries", type=Path)
parser.add_argument("output", type=Path)
parser.add_argument("--expect-baseline", action="store_true")
args = parser.parse_args()
base, out = args.binaries, args.output
url = os.environ["DATABASE_URL"]
db = urlsplit(url)
socket = parse_qs(db.query).get("host", [""])[0]
assert re.fullmatch(r"garuda_validation_[0-9]{8}T[0-9]{6}Z_[0-9]+", db.path.lstrip("/"))
assert socket == str(out / "socket")

def sql(stmt):
    p = subprocess.run(["psql", "-X", "-v", "ON_ERROR_STOP=1", "-At", url, "-c", stmt],
                       capture_output=True, text=True, check=True, timeout=15)
    return p.stdout.strip()

assert sql("SELECT run_id FROM _garuda_validation_marker WHERE created_by='garuda-validation-tooling'") == db.path.lstrip("/")
repo = out / "repo"
repo.mkdir()
policies = out / "policies"
policies.mkdir()
env = {**os.environ, "GARUDA_WORKSPACE": "g11-baseline", "GARUDA_REPO_ROOT": str(repo),
       "GARUDA_MCP_ALLOWED_ROOTS": str(out), "GARUDA_POLICY_DIR": str(policies),
       "GARUDA_MCP_READ_ONLY": "true", "GARUDA_CACHE_DIR": str(out / "cache"), "GARUDA_COVERAGE_GATE": "strict"}

def run(name, args, *, extra=None, wire=None):
    p = subprocess.run(args, cwd=out, env=env | (extra or {}), input=wire, text=True,
                       capture_output=True, timeout=40)
    (out / f"{name}.stdout").write_text(p.stdout)
    (out / f"{name}.stderr").write_text(p.stderr)
    (out / f"{name}.exit").write_text(f"{p.returncode}\n")
    return p

def git(*args):
    subprocess.run(["git", "-C", str(repo), "-c", "user.name=Fixture", "-c",
                    "user.email=fixture@example.com", *args], env=env, check=True, capture_output=True)

def setup(name, args):
    assert run(name, [str(base / "garuda"), *args]).returncode == 0, name

def mcp(name, tool, *, args=None, cold=False):
    requests = [
        {"jsonrpc":"2.0","id":1,"method":"initialize","params":{
            "protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"g11-review","version":"1"}}},
        {"jsonrpc":"2.0","method":"notifications/initialized"},
        {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":f"garuda.{tool}",
            "arguments":{"workspace":env["GARUDA_WORKSPACE"], **(args or {})}}},
    ]
    wire = "".join(json.dumps(r) + "\n" for r in requests)
    (out / f"{name}.requests.jsonl").write_text(wire)
    p=run(name,[str(base/"garuda-mcp")],extra={"GARUDA_DISABLE_CACHE": "1" if cold else "0"},wire=wire)
    item = next(r for r in map(json.loads,p.stdout.splitlines()) if r.get("id")==2)
    if "error" in item:
        return {"error": item["error"]}
    return json.loads(item["result"]["content"][0]["text"])

def decision(v):
    return v.get("outcome",v.get("policy_decision","ERROR"))

def pre(name,target="internal/sample/target.go"):
    return mcp(name,"talon_pre_edit",args={"target":target},cold=True)

def guard(name,cold=False):
    return mcp(name,"talon_verify_edit",args={"repo_dir":str(repo),"files":"internal/sample/target.go",
                                            "save_to_ledger":False},cold=cold)

def require(v,want):
    assert decision(v)==want, v

def rejection(v):
    return decision(v) in {"ERROR","REVIEW","BLOCK","INCONCLUSIVE"} and v.get("agent_should_proceed") is not True

(repo/"internal/sample").mkdir(parents=True)
(repo/"go.mod").write_text("module example.com/g11\n\ngo 1.26\n")
(repo/"internal/sample/target.go").write_text("package sample\nfunc KnownTarget() int { return Forbidden() }\nfunc Forbidden() int { return 1 }\n")
(repo/"internal/sample/target_test.go").write_text("package sample\nfunc TestsExcludedByBuild() {}\n")
(repo/".gitignore").write_text("guard.md\n")
git("init","-q")
git("add",".")
git("commit","-qm","initial")
setup("index",["analyze",str(repo),"--workspace",env["GARUDA_WORKSPACE"],"--save"])
require(pre("known"),"ALLOW")
require(pre("unknown","NoSuchG11Symbol"),"REVIEW")
report=[]
def record(name,v,expected):
    report.append({"case":name, "outcome":decision(v), "agent_should_proceed":v.get("agent_should_proceed"),
        "coverage":(v.get("evidence_coverage") or {}).get("verdict"), "expected":expected,
        "oracle_passed": rejection(v) if expected=="non-authorizing" else decision(v)==expected})

adr=repo/"guard.md"
adr.write_text("# ADR 0001: Fault control\n\n## Decision\n\nNever edit `internal/sample/target.go` directly.\n")
setup("ingest-protected",["docs","ingest",str(adr),"--workspace",env["GARUDA_WORKSPACE"],"--json"])
require(pre("protected-healthy"),"BLOCK")
sql("ALTER TABLE document_claims RENAME COLUMN line_start TO fixture_line_start")
try:
    record("protected-path SQL failure", pre("protected-query-failure"), "non-authorizing")
finally:
    sql("ALTER TABLE document_claims RENAME COLUMN fixture_line_start TO line_start")
sql("ALTER TABLE document_claims RENAME TO fixture_document_claims")
try:
    record("mandatory ADR query failure",pre("adr-query-failure","KnownTarget"),"non-authorizing")
    record("post-edit ADR query failure",guard("post-adr-query-failure",True),"non-authorizing")
finally:
    sql("ALTER TABLE fixture_document_claims RENAME TO document_claims")
sql("DELETE FROM document_claims WHERE workspace_id=(SELECT id FROM workspaces WHERE name='g11-baseline')")

block="""id: g11-forbid-calls
title: Forbid fixture dependency
when:
  - type: claim_exists
    params:
      claim_type: CALLS
      from_name_pattern: KnownTarget
      to_name_pattern: Forbidden
then:
  decision: BLOCK
  reason: Fixture dependency is prohibited.
"""
require(guard("nested-before-warm"),"ALLOW")
nested=policies/"project"
nested.mkdir()
(nested/"block.yaml").write_text(block)
require(guard("nested-after-cold",True),"BLOCK")
record("nested policy added after cached ALLOW",guard("nested-after-warm"),"BLOCK")
(nested/"block.yaml").unlink()
(policies/"block.yaml").write_text(block)
require(guard("edge-healthy",True),"BLOCK")
target="workspace_id=(SELECT id FROM workspaces WHERE name='g11-baseline') AND from_entity_id=(SELECT e.id FROM entities e JOIN workspaces w ON w.id=e.workspace_id WHERE w.name='g11-baseline' AND e.name='KnownTarget' LIMIT 1) AND to_entity_id=(SELECT e.id FROM entities e JOIN workspaces w ON w.id=e.workspace_id WHERE w.name='g11-baseline' AND e.name='Forbidden' LIMIT 1)"
sql(f"UPDATE claims SET claim_type='FIXTURE_OTHER' WHERE {target} AND claim_type='CALLS'")
require(guard("same-count-warm"),"ALLOW")
sql(f"UPDATE claims SET claim_type='CALLS' WHERE {target} AND claim_type='FIXTURE_OTHER'")
require(guard("same-count-cold",True),"BLOCK")
record("same-count claim mutation after cached ALLOW",guard("same-count-after-warm"),"BLOCK")
(policies/"block.yaml").write_text("[malformed fixture")
record("malformed policy",guard("malformed-policy",True),"non-authorizing")
(policies/"block.yaml").unlink()

# A warm control with no graph changes distinguishes normal cache use from fault behavior.
require(guard("healthy-after-faults"),"ALLOW")
record("empty pre-edit target",pre("empty-target",""),"non-authorizing")
record("wildcard pre-edit target",pre("wildcard-target","%"),"non-authorizing")
sql("ALTER TABLE claims RENAME COLUMN epistemic_class TO fixture_epistemic_class")
try:
    record("pre-edit impact-index SQL failure",pre("pre-impact-failure","KnownTarget"),"non-authorizing")
    record("post-edit impact-index SQL failure",guard("post-impact-failure",True),"non-authorizing")
finally:
    sql("ALTER TABLE claims RENAME COLUMN fixture_epistemic_class TO epistemic_class")
policies.rename(out/"policies-detached")
try:
    record("explicit policy directory missing",guard("missing-policy-directory",True),"non-authorizing")
finally:
    (out/"policies-detached").rename(policies)
hook=run("hook-review",[str(base/"garuda"),"talon","guard",str(repo),"--hook","--auto-index=false",
    "--workspace",env["GARUDA_WORKSPACE"],"--policies",str(policies),
    "--files","internal/sample/target.go,internal/sample/target_test.go"])
report.append({"case":"hook propagates REVIEW exit","outcome":hook.stdout.strip(),"exit":hook.returncode,
               "expected":"nonzero","oracle_passed":hook.returncode!=0})
if not args.expect_baseline:
    require(guard("before-disabled-policy",True),"ALLOW")
    nested_file = nested / "block.yaml"
    nested_file.write_text(block)
    record("nested policy restored", guard("nested-restored"), "BLOCK")
    nested_file.write_text(block.replace("decision: BLOCK", "decision: REVIEW"))
    record("nested policy modified", guard("nested-modified"), "REVIEW")
    nested_file.unlink()
    record("nested policy removed", guard("nested-removed"), "ALLOW")
    warm = guard("parity-warm")
    cold = guard("parity-disabled", True)
    comparable = ("outcome", "agent_should_proceed", "policy_outcome", "evidence_coverage", "touched_symbols")
    assert {k:warm[k] for k in comparable} == {k:cold[k] for k in comparable}
    assert warm.get("cache_status") == "hit"
    for cached in (out / "cache").rglob("guard_*.gob"):
        cached.write_bytes(b"corrupted fixture")
    recovered = guard("cache-corrupt")
    record("corrupt cache recomputed", recovered, "ALLOW")
    assert recovered.get("cache_status") == "miss"

    adr.write_text("# ADR 0001: Fault control\n\n## Decision\n\nNever edit `internal/sample/other.go` directly.\n")
    setup("ingest-adr-before-mutation",["docs","ingest",str(adr),"--workspace",env["GARUDA_WORKSPACE"],"--json"])
    require(guard("adr-before-mutation"),"ALLOW")
    sql("UPDATE document_claims SET object='internal/sample/target.go' WHERE predicate='MODIFIES'")
    record("ADR mutation without row count change", guard("adr-after-mutation"), "BLOCK")

    (policies/"broken.yaml").write_text("[malformed fixture")
    combined = guard("confirmed-block-with-policy-failure",True)
    record("confirmed protected block preserved on policy failure", combined, "BLOCK")
    assert combined["protected_path_violations"] and combined["evidence_failures"]
    (policies/"broken.yaml").unlink()
    sql("DELETE FROM document_claims WHERE predicate='MODIFIES'")

    sql("ALTER TABLE talon_graph_publications RENAME COLUMN source_digest TO fixture_source_digest")
    try:
        record("mandatory publication unavailable",guard("publication-query-failure",True),"non-authorizing")
    finally:
        sql("ALTER TABLE talon_graph_publications RENAME COLUMN fixture_source_digest TO source_digest")

    (policies/"unreadable.yaml").symlink_to(out/"absent-policy-bytes")
    record("selected policy bytes unavailable",guard("unreadable-policy",True),"non-authorizing")
    (policies/"unreadable.yaml").unlink()

    sql("ALTER TABLE claim_verifications RENAME TO fixture_claim_verifications")
    try:
        fallback = guard("optional-stamp-failure")
        record("failed cache fingerprint falls back to empty healthy policy",fallback,"ALLOW")
        assert fallback.get("cache_status") == "unavailable", fallback
        (policies/"runtime.yaml").write_text("""id: fixture-runtime
title: Require runtime verification
when:
  - type: verification_missing
    params:
      exported: true
then:
  decision: BLOCK
  reason: Runtime data required for this fixture.
""")
        runtime_failure = guard("stamp-and-mandatory-runtime-failure")
        record("failed stamp and failed mandatory runtime retrieval",runtime_failure,"non-authorizing")
        assert runtime_failure.get("evidence_failures"),runtime_failure
        (policies/"runtime.yaml").unlink()
    finally:
        sql("ALTER TABLE fixture_claim_verifications RENAME TO claim_verifications")

    (policies/"block.yaml").write_text(block)
    sql("ALTER TABLE policy_evaluations RENAME TO fixture_policy_evaluations")
    try:
        saved = run("receipt-persistence-failure",[str(base/"garuda"),"talon","guard",str(repo),"--json",
            "--auto-index=false","--fail-on-block","--workspace",env["GARUDA_WORKSPACE"],"--policies",
            str(policies),"--files","internal/sample/target.go"])
        persisted = json.loads(saved.stdout)
        record("failed receipt persistence preserves real policy block",persisted,"BLOCK")
        assert saved.returncode == 2 and persisted.get("evidence_failures"),persisted
        assert not persisted.get("merkle_block_height") and "merkle_ledger_append" not in persisted.get("side_effects",[])
    finally:
        sql("ALTER TABLE fixture_policy_evaluations RENAME TO policy_evaluations")
        (policies/"block.yaml").unlink()
        sql("DELETE FROM policies WHERE statement='POLICY:g11-forbid-calls'")

    # Hold a read-visible ADR row open in a preview long enough to commit an
    # independent same-count graph change after the initial witness.
    adr.write_text("# ADR 0001: Fault control\n\n## Decision\n\nNever edit `internal/sample/other.go` directly.\n")
    setup("ingest-concurrency-adr",["docs","ingest",str(adr),"--workspace",env["GARUDA_WORKSPACE"],"--json"])
    sql("CREATE FUNCTION fixture_pause() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN PERFORM pg_sleep(2); RETURN NEW; END $$")
    sql("CREATE TRIGGER fixture_pause BEFORE UPDATE ON document_claims FOR EACH ROW EXECUTE FUNCTION fixture_pause()")
    try:
        with ThreadPoolExecutor(max_workers=1) as pool:
            task = pool.submit(guard,"concurrent-evidence-change",True)
            for _ in range(80):
                if sql("SELECT count(*) FROM pg_stat_activity WHERE wait_event='PgSleep'") != "0":
                    break
                time.sleep(.025)
            else:
                raise AssertionError("ADR preview did not reach deterministic pause")
            sql(f"UPDATE claims SET confidence=0.81 WHERE {target} AND claim_type='CALLS'")
            changed = task.result()
        record("concurrent claim mutation",changed,"BLOCK")
        assert any("changed during evaluation" in x for x in changed.get("evidence_failures",[])), changed
    finally:
        sql("DROP TRIGGER fixture_pause ON document_claims")
        sql("DROP FUNCTION fixture_pause()")

measure={}
measure_modes = (("cache-disabled",True),("warm-eligible",False)) if args.expect_baseline else (
    ("cache-disabled",True),("cache-miss",False),("confirmed-hit",False))
for label,cold in measure_modes:
    samples=[]
    for i in range(12):
        start=time.perf_counter_ns()
        if label=="cache-miss":
            for cached in (out / "cache").rglob("guard_*.gob"):
                cached.unlink()
        res=guard(f"perf-{label}-{i:02d}",cold)
        require(res,"ALLOW")
        if label=="cache-miss":
            assert res.get("cache_status")=="miss"
        if label=="confirmed-hit":
            assert res.get("cache_status")=="hit"
        samples.append({"guard_ms":res.get("duration_ms"),
                        "process_ms":round((time.perf_counter_ns()-start)/1e6,3),
                        "fingerprint_ms":res.get("fingerprint_duration_ms"),
                        "retrieval_ms":res.get("retrieval_duration_ms"),
                        "evaluation_ms":res.get("evaluation_duration_ms")})
    measure[label]={"n":len(samples),"samples":samples}
    for metric in ("guard_ms","process_ms","fingerprint_ms","retrieval_ms","evaluation_ms"):
        values=[row[metric] for row in samples if row[metric] is not None]
        if values:
            measure[label][metric]={"median":statistics.median(values),"min":min(values),"max":max(values)}
(out/"timing.json").write_text(json.dumps(measure,indent=2)+"\n")
print(json.dumps(report,indent=2))
if args.expect_baseline:
    assert any(not row["oracle_passed"] for row in report), "expected red cases on G1.0"
else:
    assert all(row["oracle_passed"] for row in report), "candidate failed authorization oracles"
