#!/usr/bin/env bash
# Copyright 2026 Rohit Mishra
# SPDX-License-Identifier: Apache-2.0
#
# Release-candidate checks, run by .github/workflows/release-check.yml and
# runnable locally. Each mode needs DATABASE_URL pointing at a fresh,
# disposable, empty database, and a bin directory with garuda and migrate built
# CGO_ENABLED=0, the configuration scripts/build_release_matrix.sh ships.
#
#   release_check.sh strict  <base ref> <bin dir> <out dir>
#       Strict evaluation of <base>...HEAD on all six release targets, each from a
#       fresh index. Fails on BLOCK, any net-new violation, or INCONCLUSIVE coverage.
#       REVIEW from PARTIAL coverage is reported, not failed (founder decision,
#       v2.0.0 release record).
#
#   release_check.sh upgrade <base ref> <bin dir> <out dir>
#       Migrates with the <base> release's migrator, adds a fixture row, upgrades
#       with the current migrator, reruns it, and checks the fixture survived.
set -euo pipefail

mode=${1:?usage: release_check.sh strict|upgrade <base ref> <bin dir> <out dir>}
base=${2:?missing base ref}
bin=$(cd -- "${3:?missing bin dir}" && pwd)
out=${4:?missing out dir}
mkdir -p "$out"
out=$(cd -- "$out" && pwd)
: "${DATABASE_URL:?DATABASE_URL must point at a disposable database}"
export GARUDA_TENANT_ID=${GARUDA_TENANT_ID:-00000000-0000-0000-0000-000000000001}
root=$(git rev-parse --show-toplevel)
cd "$root"

TARGETS=(linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64)

strict() {
  "$bin/migrate" >"$out/migrate.log" 2>&1
  local failed=0
  printf '| Target | Outcome | Policy | Coverage | Analysed | Net-new |\n|---|---|---|---|---|---|\n' >"$out/summary.md"
  for t in "${TARGETS[@]}"; do
    local f=${t/\//-} ws="rc-${t/\//-}"
    "$bin/garuda" analyze . --save --workspace "$ws" --target "$t" --cgo=false --no-cache >"$out/analyze-$f.log" 2>&1
    "$bin/garuda" check . --workspace "$ws" --diff "$base...HEAD" --coverage-gate strict \
      --target "$t" --cgo=false --policy policies --json >"$out/check-$f.json" 2>"$out/check-$f.err" || true
    if ! python3 - "$out/check-$f.json" "$t" >>"$out/summary.md" <<'EOF'; then
import json, sys
path, target = sys.argv[1:3]
text = open(path).read()
start = text.find("{")
if start < 0:
    print(f"| {target} | NO RESULT | | | | |")
    sys.exit(1)
d = json.loads(text[start:])
c = d.get("evidence_coverage") or {}
b = d.get("build_context") or {}
nn = d.get("net_new_violations")
nn = len(nn) if isinstance(nn, list) else int(nn or 0)
outcome, policy, verdict = d.get("governance_outcome"), d.get("policy_outcome"), c.get("verdict")
print(f"| {target} | {outcome} | {policy} | {verdict} | {c.get('changed_files_analyzed')}/{c.get('changed_files_total')} | {nn} |")
problems = []
if b.get("cgo_enabled"):
    problems.append("evaluated with cgo on; the release ships CGO_ENABLED=0")
if outcome == "BLOCK" or policy == "BLOCK":
    problems.append("BLOCK")
if nn > 0:
    problems.append(f"{nn} net-new violation(s)")
if verdict == "INCONCLUSIVE":
    problems.append("INCONCLUSIVE coverage")
for p in problems:
    print(f"{target}: {p}", file=sys.stderr)
sys.exit(1 if problems else 0)
EOF
      failed=1
    fi
  done
  cat "$out/summary.md"
  return $failed
}

upgrade() {
  local wt="$out/base-src"
  git worktree add -q --detach "$wt" "$base"
  trap 'git worktree remove --force "$wt" >/dev/null 2>&1 || true' RETURN
  (cd "$wt" && CGO_ENABLED=0 go build -o "$out/migrate-base" ./cmd/migrate)
  (cd "$wt" && "$out/migrate-base") >"$out/upgrade-1-base.log" 2>&1
  psql -X -v ON_ERROR_STOP=1 -At "$DATABASE_URL" \
    -c "INSERT INTO workspaces (tenant_id, name) VALUES ('$GARUDA_TENANT_ID', 'upgrade-fixture')" >"$out/fixture.log"
  "$bin/migrate" >"$out/upgrade-2-current.log" 2>&1
  "$bin/migrate" >"$out/upgrade-3-rerun.log" 2>&1
  local kept
  kept=$(psql -X -At "$DATABASE_URL" -c "SELECT count(*) FROM workspaces WHERE name = 'upgrade-fixture'")
  local applied
  applied=$(psql -X -At "$DATABASE_URL" -c "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'")
  printf 'base=%s upgrade=ok rerun=ok fixture_rows=%s public_tables=%s\n' "$(git rev-parse --short "$base^{commit}")" "$kept" "$applied" | tee "$out/summary.md"
  [ "$kept" = 1 ]
}

case "$mode" in
  strict) strict ;;
  upgrade) upgrade ;;
  *) echo "unknown mode: $mode" >&2; exit 2 ;;
esac
