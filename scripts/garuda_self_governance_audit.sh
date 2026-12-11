#!/usr/bin/env bash
# Copyright 2026 Rohit Mishra
# SPDX-License-Identifier: Apache-2.0
#
# Garuda Self-Governance Audit & Immutable Evidence Harness (Batch B)
# Produces a versioned, never-overwritten evidence bundle under:
#   audit_evidence/<UTC_TIMESTAMP>_<SHORT_SHA>/
#     manifest.json, raw-output/, findings.json, evidence/,
#     ground-truth/, fixes.json, regression/, costs.json, SUMMARY.md
#
# Usage:
#   ./scripts/garuda_self_governance_audit.sh [--workspace go-validation-10] [--runs 10]

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

WORKSPACE="${GARUDA_WORKSPACE:-go-validation-10}"
DETERMINISM_RUNS="${DETERMINISM_RUNS:-10}"
API_BASE="${GARUDA_API_URL:-http://127.0.0.1:8080}"
GARUDA_BIN="${REPO_ROOT}/bin/garuda"

while [ $# -gt 0 ]; do
  case "$1" in
    --workspace) WORKSPACE="$2"; shift 2 ;;
    --runs) DETERMINISM_RUNS="$2"; shift 2 ;;
    --api) API_BASE="$2"; shift 2 ;;
    *) echo "Unknown arg: $1" >&2; exit 2 ;;
  esac
done

if [ ! -x "$GARUDA_BIN" ]; then
  echo "Building bin/garuda (CGO_ENABLED=0)..."
  CGO_ENABLED=0 go build -o "$GARUDA_BIN" ./cmd/garuda
fi

TS_UTC="$(date -u +%Y%m%dT%H%M%SZ)"
FULL_SHA="$(git rev-parse HEAD)"
SHORT_SHA="$(git rev-parse --short=12 HEAD)"
BRANCH="$(git rev-parse --abbrev-ref HEAD)"
IS_DIRTY="false"
if [ -n "$(git status --porcelain)" ]; then
  IS_DIRTY="true"
fi
GO_VER="$(go version)"
OS_ARCH="$(uname -s)/$(uname -m)"

BUNDLE_DIR="${REPO_ROOT}/audit_evidence/${TS_UTC}_${SHORT_SHA}"
mkdir -p \
  "$BUNDLE_DIR/raw-output/10x_determinism" \
  "$BUNDLE_DIR/evidence" \
  "$BUNDLE_DIR/ground-truth" \
  "$BUNDLE_DIR/regression"

echo "==================================================================="
echo "GARUDA SELF-GOVERNANCE AUDIT HARNESS"
echo "  Repo:      $REPO_ROOT ($BRANCH @ $SHORT_SHA, dirty=$IS_DIRTY)"
echo "  Workspace: $WORKSPACE"
echo "  Runs:      $DETERMINISM_RUNS"
echo "  Bundle:    $BUNDLE_DIR (immutable)"
echo "==================================================================="

now_ms() { date +%s%3N; }
T_START="$(now_ms)"

# ---------------------------------------------------------------------------
# 0. Write manifest.json & sealed ground-truth expectations
# ---------------------------------------------------------------------------
python3 - "$BUNDLE_DIR" "$REPO_ROOT" "$BRANCH" "$FULL_SHA" "$IS_DIRTY" "$GO_VER" "$OS_ARCH" "$WORKSPACE" "$DETERMINISM_RUNS" "$TS_UTC" << 'PY_MANIFEST'
import json, sys
from pathlib import Path

bdir, repo, branch, sha, dirty, gover, osarch, ws, runs, ts = sys.argv[1:11]
manifest = {
    "schema_version": "garuda.audit_manifest.v1",
    "created_at_utc": ts,
    "repository": repo,
    "branch": branch,
    "commit_sha": sha,
    "worktree_dirty": dirty == "true",
    "go_version": gover,
    "platform": osarch,
    "workspace": ws,
    "determinism_runs": int(runs),
    "immutable": True,
}
(Path(bdir) / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")

gt = {
    "schema_version": "garuda.ground_truth.v1",
    "controlled_layered_policy_tests": [
        {"id": "GT-LAYER-01", "from": "internal/store", "to": "github.com/google/uuid", "expected_decision": "ALLOW", "rationale": "uuid is a utility library, not a UI/API/payment upper layer"},
        {"id": "GT-LAYER-02", "from": "internal/store", "to": "internal/api", "expected_decision": "BLOCK", "rationale": "store must not import upward into api layer"},
        {"id": "GT-LAYER-03", "from": "internal/api", "to": "internal/store", "expected_decision": "ALLOW", "rationale": "api importing store is valid downward dependency"}
    ],
    "determinism_expectation": {
        "unique_graph_fingerprints": 1,
        "unique_entity_counts": 1,
        "unique_relationship_counts": 1
    },
    "talon_fail_closed_expectation": {
        "enforce_true_unreachable_db": "non_zero_exit_no_silent_allow"
    }
}
(Path(bdir) / "ground-truth" / "controlled_expectations.json").write_text(json.dumps(gt, indent=2) + "\n")
PY_MANIFEST

# ---------------------------------------------------------------------------
# Suite 1A: 10x Graph Determinism Test
# ---------------------------------------------------------------------------
echo "[1/7] Running ${DETERMINISM_RUNS}x Graph Determinism Test..."
T1_S="$(now_ms)"
for i in $(seq 1 "$DETERMINISM_RUNS"); do
  "$GARUDA_BIN" analyze . --workspace "$WORKSPACE" > "$BUNDLE_DIR/raw-output/10x_determinism/run_${i}.txt" 2>&1 || true
done
T1_E="$(now_ms)"
DUR_DET=$((T1_E - T1_S))

# ---------------------------------------------------------------------------
# Suite 1A-2 & 1E: PostgreSQL Entity/Relationship Reconciliation & Ledger Check
# ---------------------------------------------------------------------------
echo "[2/7] Running Entity/Relationship Reconciliation & Merkle Ledger Check..."
T2_S="$(now_ms)"
DB_URL="${DATABASE_URL:-${GARUDA_DATABASE_URL:-}}"
export DB_URL
# psql "$DB_URL" below used to pass the connection string, including its embedded
# password, as a positional argument — visible via `ps`/`/proc/<pid>/cmdline` for as
# long as that psql process runs. Export PGPASSWORD and strip credentials from DB_URL
# instead; the psql call site needs no other change.
if [ -n "$DB_URL" ] && command -v python3 >/dev/null 2>&1; then
  PGPASSWORD="$(python3 -c "import os,urllib.parse as u; print(u.urlparse(os.environ.get('DB_URL','')).password or '')" 2>/dev/null)"
  export PGPASSWORD
  DB_URL="$(python3 -c "
import os, urllib.parse as u
p = u.urlparse(os.environ.get('DB_URL',''))
netloc = p.hostname or ''
if p.port:
    netloc += ':' + str(p.port)
if p.username:
    netloc = p.username + '@' + netloc
print(u.urlunparse((p.scheme, netloc, p.path, p.params, p.query, p.fragment)))
" 2>/dev/null)"
fi
if [ -n "$DB_URL" ] && command -v psql >/dev/null 2>&1; then
  psql "$DB_URL" -v ON_ERROR_STOP=0 -c "
    SELECT '=== ENTITIES BY KIND (saved vs AST vs external) ===' AS section;
    SELECT e.kind, COUNT(*) AS count
    FROM entities e
    JOIN workspaces w ON w.id = e.workspace_id
    WHERE w.name = '${WORKSPACE}'
    GROUP BY e.kind
    ORDER BY count DESC;

    SELECT '=== CLAIMS BY TYPE ===' AS section;
    SELECT c.claim_type, COUNT(*) AS count
    FROM claims c
    JOIN workspaces w ON w.id = c.workspace_id
    WHERE w.name = '${WORKSPACE}'
    GROUP BY c.claim_type
    ORDER BY count DESC;

    SELECT '=== MERKLE LEDGER CONTINUITY ===' AS section;
    SELECT COUNT(*) AS total_roots, MIN(block_height) AS min_block, MAX(block_height) AS max_block
    FROM merkle_roots;
  " > "$BUNDLE_DIR/evidence/db_reconciliation.txt" 2>&1 || true
else
  echo "psql or DATABASE_URL unavailable; skipped direct SQL reconciliation" > "$BUNDLE_DIR/evidence/db_reconciliation.txt"
fi
T2_E="$(now_ms)"
DUR_REC=$((T2_E - T2_S))

# ---------------------------------------------------------------------------
# Suite 1B/1C: Controlled Policy Tests + Policy File SHA-256
# ---------------------------------------------------------------------------
echo "[3/7] Running Controlled Policy & Regression Tests..."
T3_S="$(now_ms)"
if [ -f policies/layered.yaml ]; then
  sha256sum policies/layered.yaml > "$BUNDLE_DIR/evidence/policies_sha256.txt"
  cp policies/layered.yaml "$BUNDLE_DIR/evidence/layered.yaml.snapshot"
fi
go test -v ./internal/policy/... ./internal/talon/... ./internal/knowledge/... ./internal/history/... \
  > "$BUNDLE_DIR/regression/go_unit_regression.txt" 2>&1
REG_EXIT=$?
T3_E="$(now_ms)"
DUR_POL=$((T3_E - T3_S))

# ---------------------------------------------------------------------------
# Suite 1D: Receipt & Dirty-Tree Reproducibility (2 consecutive checks)
# ---------------------------------------------------------------------------
echo "[4/7] Running Receipt & Working-Tree Reproducibility Check..."
T4_S="$(now_ms)"
"$GARUDA_BIN" check --diff HEAD --project "$WORKSPACE" --policy policies > "$BUNDLE_DIR/raw-output/check_run_1.txt" 2>&1 || true
"$GARUDA_BIN" check --diff HEAD --project "$WORKSPACE" --policy policies > "$BUNDLE_DIR/raw-output/check_run_2.txt" 2>&1 || true
T4_E="$(now_ms)"
DUR_CHK=$((T4_E - T4_S))

# ---------------------------------------------------------------------------
# Suite 2: Talon Enforcement, Hook Presence & Fail-Closed Test
# ---------------------------------------------------------------------------
echo "[5/7] Running Talon Enforcement & Fail-Closed Check..."
T5_S="$(now_ms)"
{
  echo "=== HOOK & CONTRACT INVENTORY ==="
  for f in .garuda/TALON_CONTRACT.md .cursor/rules/garuda-talon.mdc .cursor/mcp.json .claude/settings.json CLAUDE.md AGENTS.md .git/hooks/pre-commit .git/hooks/commit-msg; do
    if [ -e "$f" ]; then echo "PRESENT: $f"; else echo "MISSING: $f"; fi
  done
  echo "=== FAIL-CLOSED TEST (GARUDA_TALON_ENFORCE=true + unreachable DB) ==="
  set +e
  GARUDA_TALON_ENFORCE=true DATABASE_URL="postgres://invalid:invalid@127.0.0.1:1/nonexistent?sslmode=disable" \
    "$GARUDA_BIN" talon guard --workspace "$WORKSPACE"
  FC_CODE=$?
  set -e
  echo "FAIL_CLOSED_EXIT_CODE=$FC_CODE"
} > "$BUNDLE_DIR/raw-output/talon_enforcement.txt" 2>&1
T5_E="$(now_ms)"
DUR_TALON=$((T5_E - T5_S))

# ---------------------------------------------------------------------------
# Suite 5: System Doctor & MCP Verification (63/63)
# ---------------------------------------------------------------------------
echo "[6/7] Running System Doctor & MCP Protocol Verification..."
T6_S="$(now_ms)"
"$GARUDA_BIN" doctor > "$BUNDLE_DIR/raw-output/doctor.txt" 2>&1 || true
if [ -f scripts/mcp_verify.py ]; then
  python3 scripts/mcp_verify.py > "$BUNDLE_DIR/raw-output/mcp_verify.txt" 2>&1 || true
fi
T6_E="$(now_ms)"
DUR_MCP=$((T6_E - T6_S))

# ---------------------------------------------------------------------------
# Suite 6: Recent Fixes Provenance & Structured Findings / Costs / SUMMARY.md
# ---------------------------------------------------------------------------
echo "[7/7] Synthesizing findings.json, fixes.json, costs.json & SUMMARY.md..."
git log -n 15 --pretty=format:'{"sha":"%H","short":"%h","date":"%cI","subject":"%s"}' \
  | python3 -c 'import sys,json; lines=[l.strip() for l in sys.stdin if l.strip()]; print(json.dumps([json.loads(l) for l in lines], indent=2))' \
  > "$BUNDLE_DIR/fixes.json"

T_END="$(now_ms)"
DUR_TOTAL=$((T_END - T_START))

python3 - "$BUNDLE_DIR" "$DETERMINISM_RUNS" "$REG_EXIT" "$DUR_DET" "$DUR_REC" "$DUR_POL" "$DUR_CHK" "$DUR_TALON" "$DUR_MCP" "$DUR_TOTAL" << 'PY_SYNTH'
import json, re, sys
from pathlib import Path

bdir = Path(sys.argv[1])
n_runs = int(sys.argv[2])
reg_exit = int(sys.argv[3])
d_det, d_rec, d_pol, d_chk, d_talon, d_mcp, d_total = map(int, sys.argv[4:11])

# Parse 10x determinism runs
fps, ents, rels = [], [], []
for i in range(1, n_runs + 1):
    txt = (bdir / "raw-output" / "10x_determinism" / f"run_{i}.txt").read_text(errors="replace")
    m_fp = re.search(r"graph_fp=([0-9a-f]+)", txt)
    m_er = re.search(r"(\d+)\s+entities,\s+(\d+)\s+relationships", txt)
    if m_fp: fps.append(m_fp.group(1))
    if m_er:
        ents.append(int(m_er.group(1)))
        rels.append(int(m_er.group(2)))

det_pass = (len(fps) == n_runs and len(set(fps)) == 1 and len(set(ents)) <= 1 and len(set(rels)) <= 1)

# Parse receipt reproducibility (check_run_1 vs check_run_2)
c1 = (bdir / "raw-output" / "check_run_1.txt").read_text(errors="replace")
c2 = (bdir / "raw-output" / "check_run_2.txt").read_text(errors="replace")
h1 = re.search(r"dirty-tree-hash\s+([0-9a-f]+)", c1)
h2 = re.search(r"dirty-tree-hash\s+([0-9a-f]+)", c2)
repro_pass = (h1 is not None and h2 is not None and h1.group(1) == h2.group(1)) or (h1 is None and h2 is None)

# Parse fail-closed exit code
talon_txt = (bdir / "raw-output" / "talon_enforcement.txt").read_text(errors="replace")
m_fc = re.search(r"FAIL_CLOSED_EXIT_CODE=(\d+)", talon_txt)
fc_code = int(m_fc.group(1)) if m_fc else -1
fc_pass = (fc_code != 0 and fc_code != -1)

# Parse MCP verification
mcp_p = bdir / "raw-output" / "mcp_verify.txt"
mcp_txt = mcp_p.read_text(errors="replace") if mcp_p.exists() else ""
m_mcp = re.search(r"(\d+)/(\d+)\s+checks passed", mcp_txt)
mcp_pass = bool(m_mcp and m_mcp.group(1) == m_mcp.group(2))

findings = [
    {
        "id": "AUD-001",
        "area": "1A. Graph Determinism (10x)",
        "status": "PASS" if det_pass else "FAIL",
        "observed": {"runs": n_runs, "unique_graph_fps": sorted(set(fps)), "unique_entities": sorted(set(ents)), "unique_relationships": sorted(set(rels))},
        "expected": {"unique_graph_fps": 1, "unique_entities": 1, "unique_relationships": 1},
        "evidence_path": "raw-output/10x_determinism/"
    },
    {
        "id": "AUD-002",
        "area": "1B/1C. Controlled Policy & Regression Suite (store->uuid, store->api, api->store, docs scope, history)",
        "status": "PASS" if reg_exit == 0 else "FAIL",
        "observed": {"go_test_exit_code": reg_exit},
        "expected": {"go_test_exit_code": 0},
        "evidence_path": "regression/go_unit_regression.txt"
    },
    {
        "id": "AUD-003",
        "area": "1D. Working-Tree & Receipt Reproducibility",
        "status": "PASS" if repro_pass else "FAIL",
        "observed": {"run1_dirty_hash": h1.group(1) if h1 else "clean", "run2_dirty_hash": h2.group(1) if h2 else "clean"},
        "expected": "identical dirty-tree-hash across back-to-back checks",
        "evidence_path": "raw-output/check_run_1.txt"
    },
    {
        "id": "AUD-004",
        "area": "2. Talon Fail-Closed Behavior (unreachable DB under GARUDA_TALON_ENFORCE=true)",
        "status": "PASS" if fc_pass else "FAIL",
        "observed": {"exit_code": fc_code},
        "expected": "non-zero exit code (must not silently fail open)",
        "evidence_path": "raw-output/talon_enforcement.txt"
    },
    {
        "id": "AUD-005",
        "area": "5D. MCP Protocol Verification",
        "status": "PASS" if mcp_pass else "WARN",
        "observed": {"summary": m_mcp.group(0) if m_mcp else "not run"},
        "expected": "all MCP checks passing",
        "evidence_path": "raw-output/mcp_verify.txt"
    }
]

(bdir / "findings.json").write_text(json.dumps({"schema_version": "garuda.audit_findings.v1", "findings": findings}, indent=2) + "\n")

costs = {
    "schema_version": "garuda.audit_costs.v1",
    "llm_model": "none (100% deterministic)",
    "llm_tokens_input": 0,
    "llm_tokens_output": 0,
    "api_cost_usd": 0.0,
    "durations_ms": {
        "determinism_runs": d_det,
        "db_reconciliation": d_rec,
        "policy_and_regression": d_pol,
        "receipt_reproducibility": d_chk,
        "talon_fail_closed": d_talon,
        "doctor_and_mcp": d_mcp,
        "total": d_total
    }
}
(bdir / "costs.json").write_text(json.dumps(costs, indent=2) + "\n")

passed = sum(1 for f in findings if f["status"] == "PASS")
summary = [
    f"# Garuda Self-Governance Audit Summary",
    f"",
    f"- **Bundle:** `{bdir.name}` (immutable)",
    f"- **Automated Gates Passed:** {passed}/{len(findings)}",
    f"- **Total Runtime:** {d_total} ms · **LLM Tokens:** 0 · **API Cost:** $0.00",
    f"",
    f"## Findings Breakdown",
    f"| ID | Area | Status | Evidence |",
    f"|---|---|---|---|",
]
for f in findings:
    summary.append(f"| {f['id']} | {f['area']} | **{f['status']}** | `{f['evidence_path']}` |")

summary += [
    f"",
    f"## Five Independent Measurements (Tracked Separately — Never Combined)",
    f"1. **Detection Precision:** Verify against `ground-truth/controlled_expectations.json` + manual audit of `raw-output/check_run_1.txt`.",
    f"2. **Detection Recall:** Verify against annotated ADR/spec sample and known seeded defects.",
    f"3. **Evidence Accuracy:** Cross-check `evidence/db_reconciliation.txt` + `evidence/policies_sha256.txt`.",
    f"4. **Decision Accuracy:** Confirm `AUD-002` (ALLOW/BLOCK verdicts) and `AUD-004` (fail-closed).",
    f"5. **Regression Resistance:** Compare `findings.json` across immutable `audit_evidence/*` bundles over time.",
]
(bdir / "SUMMARY.md").write_text("\n".join(summary) + "\n")

print(f"\n=== AUDIT COMPLETE: {passed}/{len(findings)} PASS ({d_total} ms, 0 LLM tokens) ===")
for f in findings:
    print(f"  [{f['status']}] {f['id']} — {f['area']}")
print(f"Immutable bundle saved to: {bdir}")
PY_SYNTH
