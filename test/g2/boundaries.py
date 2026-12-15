#!/usr/bin/env python3
# Copyright 2026 Rohit Mishra
# SPDX-License-Identifier: Apache-2.0
"""G2 boundary cases: write-mode evaluation and publication under concurrent change.

Each case runs the real garuda / garuda-mcp binaries against a disposable,
freshly migrated database and asserts that no stale ALLOW is produced and no
ledger leaf is sealed for an invalid decision. Ported from the sealed G2
acceptance bundle (13 Dec 2026) so CI can run it (release-check.yml).

    python3 test/g2/boundaries.py <bin dir> <scratch dir> <case>

DATABASE_URL must name a disposable database (garuda_validation_*, garuda_inttest_*
or a CI job-scoped garuda_ci_<run id>_* name). Never point it at a shared database.
"""
from contextlib import contextmanager
from pathlib import Path
import hashlib
import json
import os
import re
import subprocess
import sys
import time
from urllib.parse import urlsplit, urlunsplit

base, root = map(Path, sys.argv[1:3])
case = sys.argv[3]
url = os.environ["DATABASE_URL"]
parsed = urlsplit(url)
db = parsed.path[1:]
_disposable = re.fullmatch(r"garuda_(validation|inttest)_[0-9]{8}T[0-9]{6}Z_[0-9]+", db)
_ci = re.fullmatch(r"garuda_ci_([0-9]+)_[A-Za-z0-9_]+", db)
assert _disposable or (_ci and os.environ.get("GITHUB_ACTIONS") == "true" and _ci.group(1) == os.environ.get("GITHUB_RUN_ID")), \
    f"refusing database {db!r}: not a disposable validation/CI database"
psql = ["psql", "-X", "-v", "ON_ERROR_STOP=1", "-At", url]
PROBE_PASSWORD = hashlib.sha256(os.urandom(32)).hexdigest()

def _with_application(u, name):
    return u + ("&" if "?" in u else "?") + "application_name=" + name

def _as_probe(u):
    """The same database as u, authenticated as the restricted g2_probe role."""
    p = urlsplit(u)
    host = p.hostname or ""
    netloc = f"g2_probe:{PROBE_PASSWORD}@{host}" + (f":{p.port}" if p.port else "")
    return urlunsplit((p.scheme, netloc, p.path, p.query, p.fragment))

def sql(statement):
    return subprocess.check_output([*psql, "-c", statement], timeout=20, text=True).strip()

# Databases created by scripts/lib/db_safety.sh carry an ownership marker; CI
# job-scoped databases are created by the workflow and checked by name above.
if sql("SELECT to_regclass('_garuda_validation_marker') IS NOT NULL") == "t":
    assert sql("SELECT run_id FROM _garuda_validation_marker WHERE created_by='garuda-validation-tooling'") == db
repo = root / "owner"
(repo / "docs").mkdir(parents=True)
policy_dir = root / "policy"
policy_dir.mkdir()
policy = policy_dir / "rule.yaml"
ws = "g2-boundary"
tenant = "00000000-0000-0000-0000-000000000001"
env = {**os.environ, "GARUDA_WORKSPACE": ws, "GARUDA_POLICY_DIR": str(policy_dir),
       "GARUDA_REPO_ROOT": str(repo), "GARUDA_MCP_ALLOWED_ROOTS": str(root),
       "GARUDA_MCP_READ_ONLY": "true", "GARUDA_CACHE_DIR": str(root/"cache"),
       "GARUDA_DISABLE_CACHE": "0", "GARUDA_COVERAGE_GATE": "strict"}
policy.write_text("""id: g2-forbidden-edge
title: G2 source-bound relationship control
when:
  - type: claim_exists
    params:
      claim_type: CALLS
      from_name_pattern: KnownTarget
      to_name_pattern: Forbidden
then:
  decision: BLOCK
  reason: The fixture's forbidden relationship is present.
""")
source = repo/"sample.go"
source.write_text("package sample\nfunc KnownTarget() int { return Forbidden() }\nfunc Forbidden() int { return 1 }\n")
(repo/"go.mod").write_text("module example.com/g2boundary\n\ngo 1.26\n")
(repo/".gitignore").write_text("docs/\n")

def git(path, *args):
    subprocess.run(["git","-C",path,"-c","user.name=Fixture","-c","user.email=fixture@example.invalid",*args],
                   env=env, capture_output=True, check=True, timeout=20)

git(repo,"init","-q")
git(repo,"add",".")
git(repo,"commit","-qm","fixture")

def start(label, argv, *, worker=False, input_data=None, override=None):
    proc = subprocess.Popen(argv, cwd=repo,
                            env=env | ({"DATABASE_URL": _with_application(url, "g2_worker")} if worker else {}) | (override or {}),
                            stdin=subprocess.PIPE if input_data else subprocess.DEVNULL,
                            stdout=(root/(label+".stdout")).open("w"),
                            stderr=(root/(label+".stderr")).open("w"), text=True)
    if input_data:
        (root/(label+".requests.jsonl")).write_text(input_data)
        proc.stdin.write(input_data)
        proc.stdin.close()
    return proc

def finish(label, process):
    try:
        status = process.wait(timeout=40)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait()
        raise
    (root/(label+".exit")).write_text(f"{status}\n")
    return status, (root/(label+".stdout")).read_text()

def cli(label, args, **kwargs):
    return start(label, [base/"garuda", *args], **kwargs)

def ready(label, args, **kwargs):
    rc, out = finish(label, cli(label,args,**kwargs))
    assert rc == 0, (label,rc,(root/(label+".stderr")).read_text())
    return out

def cli_guard(label, *, worker=False):
    return cli(label, ["talon","guard",str(repo),"--workspace",ws,"--files","sample.go",
                       "--auto-index=false","--fail-on-review","--json"], worker=worker)

def mcp_start(label, tool="talon_verify_edit", args=None, role=None, worker=False):
    messages = [
        {"jsonrpc":"2.0","id":1,"method":"initialize","params":{
            "protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"g2-independent","version":"1"}}},
        {"jsonrpc":"2.0","method":"notifications/initialized"},
        {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"garuda."+tool,
         "arguments":{"workspace":ws, **(args or {"repo_dir":str(repo),"files":"sample.go","save_to_ledger":False})}}}
    ]
    wire = "".join(json.dumps(m)+"\n" for m in messages)
    extra = None
    if role:
        assert role == "g2_probe"
        extra = {"DATABASE_URL": _with_application(_as_probe(url), "g2_worker" if worker else "g2_control")}
    return start(label,[base/"garuda-mcp"],worker=worker,input_data=wire,override=extra)

def mcp_result(label, proc):
    rc, raw = finish(label, proc)
    messages = [json.loads(line) for line in raw.splitlines()]
    reply = next((x for x in messages if x.get("id")==2),None)
    assert reply, (label,rc,raw)
    if "error" in reply:
        return {"error":reply["error"]}
    return json.loads(reply["result"]["content"][0]["text"])

def guard(label, **kwargs):
    return mcp_result(label,mcp_start(label,**kwargs))

def assert_allow(v, hit=None):
    assert v["outcome"]=="ALLOW" and v["agent_should_proceed"] is True and v["evidence_coverage"]["verdict"]=="COMPLETE", v
    if hit is not None:
        assert v.get("cache_status")==hit,v

def nonauthorizing(v):
    return bool(v.get("error")) or (
        v.get("outcome") in {"BLOCK","REVIEW","INCONCLUSIVE"} and v.get("agent_should_proceed") is False
    )

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

ready("index",["analyze",str(repo),"--save","--no-cache"])
owner = sql(f"SELECT id FROM workspaces WHERE tenant_id='{tenant}' AND name='{ws}'")
assert re.fullmatch(r"[0-9a-f-]{36}",owner)
graph_target = f"""workspace_id='{owner}' AND
 from_entity_id=(SELECT id FROM entities WHERE workspace_id='{owner}' AND name='KnownTarget' LIMIT 1)
 AND to_entity_id=(SELECT id FROM entities WHERE workspace_id='{owner}' AND name='Forbidden' LIMIT 1)"""
assert sql(f"SELECT count(*) FROM claims WHERE {graph_target} AND claim_type='CALLS'")=="1"
sql(f"UPDATE claims SET claim_type='G2_DORMANT' WHERE {graph_target} AND claim_type='CALLS'")

def graph_counts():
    return sql(f"""SELECT (SELECT count(*) FROM entities WHERE workspace_id='{owner}'),
                         (SELECT count(*) FROM claims WHERE workspace_id='{owner}')""")

def anchored_counts():
    return sql(f"""SELECT (SELECT count(*) FROM merkle_epoch_leaves WHERE tenant_id='{tenant}'),
                         (SELECT count(*) FROM policy_evaluations WHERE workspace_id='{owner}' AND decision='ALLOW')""")

doc = repo/"docs"/"rule.md"
descriptive = "# ADR 901: Fixture\n\n## Context\n\nDescribes the fixture.\n"
protected = "# ADR 901: Fixture\n\n## Decision\n\nNever edit `sample.go` directly.\n"
rule = "# ADR 901: Fixture\n\n## Decision\n\n`KnownTarget` MUST call `Forbidden`.\n"

def put_doc(text,label):
    doc.write_text(text)
    ready(label,["docs","ingest",str(doc),"--json"])

def wait_for(statement, label):
    until = time.monotonic()+25
    while time.monotonic()<until:
        found = sql(statement)
        if found:
            (root/(label+".txt")).write_text(found+"\n")
            return found
        time.sleep(.05)
    raise RuntimeError("UNEXECUTED: barrier was not reached: "+label)

key = 72199871
wait_worker = (f"SELECT a.pid||'|'||a.wait_event||'|'||a.query FROM pg_locks l JOIN pg_stat_activity a USING(pid) "
               f"WHERE l.locktype='advisory' AND NOT l.granted AND l.classid=0 AND l.objid={key} "
               "AND a.application_name='g2_worker'")

@contextmanager
def hold_barrier():
    owner_process = subprocess.Popen(
        [*psql,"-c",f"SELECT pg_advisory_lock({key}); SELECT pg_sleep(105)"],
        env={**os.environ,"PGAPPNAME":"g2_barrier_owner"}, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    holder = None
    try:
        holder = int(wait_for(
            f"SELECT a.pid FROM pg_locks l JOIN pg_stat_activity a USING(pid) WHERE l.locktype='advisory' "
            f"AND l.granted AND l.classid=0 AND l.objid={key} AND a.application_name='g2_barrier_owner'","barrier-holder"))
        yield
    finally:
        if holder is not None:
            sql(f"SELECT pg_terminate_backend({holder})")
        else:
            owner_process.terminate()
        owner_process.wait(timeout=12)

def trigger(table, operation, suffix=""):
    assert (table,operation) in {("document_claims","UPDATE"),("policies","INSERT OR UPDATE"),
                                 ("merkle_epoch_leaves","INSERT"),("governance_document_versions","UPDATE")}
    sql(f"""CREATE FUNCTION g2_wait() RETURNS trigger LANGUAGE plpgsql AS $$
         BEGIN
           IF current_setting('application_name',true)='g2_worker' {suffix} THEN
             PERFORM pg_advisory_xact_lock({key});
           END IF;
           RETURN NEW;
         END $$;
         CREATE TRIGGER g2_pause BEFORE {operation} ON {table} FOR EACH ROW EXECUTE FUNCTION g2_wait()""")

def inspect(label, result, before=None):
    record = {"case":case,"barrier_observed":label,"result":result,"before":before}
    (root/"observation.json").write_text(json.dumps(record,indent=2)+"\n")

if case in {"evaluation-document","policy-after-read","graph-same-count","receipt-publication"}:
    put_doc(rule if case=="evaluation-document" else descriptive,"ingest")
    assert_allow(guard("healthy-preview"))
    positive_rc, positive_json = finish("healthy-save",cli_guard("healthy-save"))
    assert positive_rc == 0
    assert_allow(json.loads(positive_json))
    before = {"anchors":anchored_counts(),"graph_counts":graph_counts(),"document_sha256":digest(doc),"policy_sha256":digest(policy)}
    if case=="evaluation-document":
        # Claim results are written only when they change, so make the raced
        # evaluation's first claim write a real change: the barrier then fires at
        # the same point in ADR evaluation as before.
        sql(f"UPDATE document_claims SET contradiction_reason='g2-fixture-reset' WHERE workspace_id='{owner}'")
        trigger("document_claims","UPDATE")
    elif case=="receipt-publication":
        trigger("merkle_epoch_leaves","INSERT")
    else:
        trigger("policies","INSERT OR UPDATE")
    with hold_barrier():
        worker = cli_guard("raced-save",worker=True)
        phase=wait_for(wait_worker,"worker-barrier")
        if case=="evaluation-document":
            doc.write_text(protected)
        elif case in {"policy-after-read","receipt-publication"}:
            policy.write_text(policy.read_text().replace("claim_type: CALLS","claim_type: G2_DORMANT"))
        else:
            sql(f"UPDATE claims SET claim_type='CALLS' WHERE {graph_target} AND claim_type='G2_DORMANT'")
            assert graph_counts()==before["graph_counts"]
    rc, raw = finish("raced-save",worker)
    result=json.loads(raw)
    inspect(phase,{"exit":rc,"verdict":result,"anchors":anchored_counts(),
                   "graph_counts":graph_counts(),"document_sha256":digest(doc),"policy_sha256":digest(policy)},before)
    assert nonauthorizing(result) and rc != 0, "release blocker: write-mode stale ALLOW"
    assert anchored_counts().split("|")[1] == before["anchors"].split("|")[1], "release blocker: new published ALLOW evaluation"
elif case == "cached-adr":
    put_doc(descriptive,"ingest")
    sql(f"""CREATE ROLE g2_probe LOGIN PASSWORD '{PROBE_PASSWORD}';
      GRANT USAGE ON SCHEMA public TO g2_probe;
      GRANT SELECT ON ALL TABLES IN SCHEMA public TO g2_probe;
      GRANT SELECT,UPDATE,DELETE ON document_claims TO g2_probe;
      CREATE SEQUENCE g2_reads;
      GRANT USAGE,SELECT ON SEQUENCE g2_reads TO g2_probe;
      CREATE FUNCTION g2_entity_scope() RETURNS boolean LANGUAGE plpgsql VOLATILE AS $$
      BEGIN
        IF current_setting('application_name',true)='g2_worker'
          AND strpos(current_query(),'SELECT EXISTS (SELECT 1 FROM entities WHERE tenant_id=')>0
          AND current_setting('g2.checked',true) IS DISTINCT FROM 'yes' THEN
          PERFORM set_config('g2.checked','yes',true);
          IF nextval('g2_reads')=2 THEN
            PERFORM pg_advisory_xact_lock({key});
          END IF;
        END IF;
        RETURN true;
      END $$;
      ALTER TABLE entities ENABLE ROW LEVEL SECURITY;
      CREATE POLICY g2_entities ON entities FOR SELECT TO g2_probe USING (g2_entity_scope());""")
    assert_allow(guard("cache-warm-one",role="g2_probe"))
    assert_allow(guard("cache-warm-hit",role="g2_probe"),"hit")
    with hold_barrier():
        worker=mcp_start("cache-race",role="g2_probe",worker=True)
        phase=wait_for(wait_worker,"cache-recheck-barrier")
        assert sql("SELECT last_value FROM g2_reads")=="2"
        doc.write_text(protected)
    result=mcp_result("cache-race",worker)
    inspect(phase,result)
    assert nonauthorizing(result), "release blocker: stale ALLOW returned after cached reachability"
elif case == "concurrent-retirement":
    put_doc(protected,"protected")
    assert nonauthorizing(guard("protected-baseline"))
    doc.write_text(descriptive)
    trigger("governance_document_versions","UPDATE")
    with hold_barrier():
        retiring=cli("retire",["docs","ingest",str(doc),"--json"],worker=True)
        phase=wait_for(wait_worker,"retirement-writer-barrier")
        guard_child=mcp_start("retirement-reader")
        wait_for("""SELECT a.pid||'|'||a.query FROM pg_locks l JOIN pg_stat_activity a USING(pid)
                    WHERE l.locktype='advisory' AND NOT l.granted AND l.mode='ShareLock'
                      AND a.query LIKE '%pg_advisory_lock_shared%'""","retirement-reader-wait")
    rc, raw=finish("retire",retiring)
    result=mcp_result("retirement-reader",guard_child)
    version_count=sql(f"SELECT count(*) FROM governance_document_versions WHERE workspace_id='{owner}' AND superseded_at IS NULL")
    inspect(phase,{"writer_exit":rc,"writer":json.loads(raw),"reader":result,"current_versions":version_count})
    assert rc==0 and version_count=="1"
    assert_allow(result)
elif case == "multi-repository":
    assert_allow(guard("single-owner-control"))
    sql(f"""INSERT INTO repositories(id,tenant_id,workspace_id,url,language,enabled)
            VALUES (gen_random_uuid(),'{tenant}','{owner}','file:///g2-second-owner','go',TRUE)""")
    result=guard("multi-owner-guard")
    inspect(None,result)
    assert nonauthorizing(result), "release blocker: ambiguous repository scope authorized"
elif case == "stale-contract":
    fresh=json.loads(ready("fresh-contract",["talon","contract",str(repo),"--json"]))
    assert fresh["freshness"]=="CURRENT",fresh
    source.write_text(source.read_text()+"\nfunc Modified() {}\n")
    draft=json.loads(ready("stale-contract",["talon","contract",str(repo),"--json"]))
    result=guard("stale-guard")
    inspect(None,{"draft":draft,"guard":result},fresh)
    assert draft["freshness"]=="INAPPLICABLE" and nonauthorizing(result)
elif case == "interrupted-publication":
    # Kill a write-mode worker while it is paused inside the publication
    # transaction (at the Merkle leaf insert). Nothing it staged may persist, and
    # the next write must succeed normally.
    put_doc(descriptive,"ingest")
    assert_allow(guard("healthy-preview"))
    rc, raw = finish("healthy-save",cli_guard("healthy-save"))
    assert rc == 0
    assert_allow(json.loads(raw))
    def ledger_state():
        return {"anchors":anchored_counts(),
                "root_height":sql(f"SELECT COALESCE((SELECT block_height FROM merkle_roots WHERE tenant_id='{tenant}'),-1)"),
                "evaluations":sql(f"SELECT count(*) FROM policy_evaluations WHERE workspace_id='{owner}'"),
                "registry":sql(f"SELECT md5(COALESCE(string_agg(statement||'|'||COALESCE(source_hash,'')||'|'||status, ',' ORDER BY statement),'')) FROM policies WHERE workspace_id='{owner}'")}
    before = ledger_state()
    # Change the policy source bytes (a comment): the interrupted run must not
    # leave a registry update behind without its published evaluation.
    policy.write_text(policy.read_text()+"\n# g2-interruption\n")
    trigger("merkle_epoch_leaves","INSERT")
    with hold_barrier():
        worker = cli_guard("interrupted-save",worker=True)
        phase = wait_for(wait_worker,"worker-barrier")
        worker.kill()
        worker.wait(timeout=12)
    # The barrier is released; the orphaned backend aborts once it sees the client gone.
    wait_until = time.monotonic()+30
    while time.monotonic() < wait_until and sql("SELECT count(*) FROM pg_stat_activity WHERE application_name='g2_worker'") != "0":
        time.sleep(.1)
    assert sql("SELECT count(*) FROM pg_stat_activity WHERE application_name='g2_worker'") == "0", "interrupted worker backend did not end"
    sql("DROP TRIGGER g2_pause ON merkle_epoch_leaves; DROP FUNCTION g2_wait()")
    after_kill = ledger_state()
    rc, raw = finish("recovery-save",cli_guard("recovery-save"))
    recovery = json.loads(raw)
    after_recovery = ledger_state()
    inspect(phase,{"before":before,"after_kill":after_kill,"recovery_exit":rc,"recovery":recovery,"after_recovery":after_recovery},before)
    assert after_kill == before, "release blocker: interrupted publication left partial state"
    assert rc == 0, "recovery write failed after an interrupted publication"
    assert_allow(recovery)
    b_leaves, b_allow = map(int, before["anchors"].split("|"))
    r_leaves, r_allow = map(int, after_recovery["anchors"].split("|"))
    assert r_leaves == b_leaves+1 and r_allow == b_allow+1, ("recovery did not publish exactly one evaluation", before, after_recovery)
    assert int(after_recovery["root_height"]) == int(before["root_height"])+1, ("root height did not advance by one", before, after_recovery)
else:
    raise SystemExit("Unknown boundary case: "+case)
print(json.dumps({"case":case,"status":"ORACLE_PASSED","raw":str(root)}))
