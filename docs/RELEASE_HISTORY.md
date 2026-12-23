# Garuda Release History

Each Garuda release records user-visible capability boundaries, changes, verification scope and release status. Sensitive security investigation details are handled through [responsible disclosure](../SECURITY.md); historical published entries are retained. Future releases follow [`docs/RELEASE_TEMPLATE.md`](RELEASE_TEMPLATE.md).

---

## v2.1.1 — 2026-12-24 (Python and JavaScript accuracy, reproducible fingerprints, stricter MCP arguments)

The full notes are in [RELEASE_NOTES.md](../RELEASE_NOTES.md); the changes are listed in the [changelog](../CHANGELOG.md).

### 1. What was broken
- **Silent Python code loss.** Five parser defects dropped every definition after a construct the line scanner mis-read, with no diagnostic. On Graphify @ `10e7522`, v2.1.0 found 2,720 of 3,020 functions.
- **Misattributed Go calls.** Calls in package-level initializers were dropped or credited to the wrong function.
- **Unreproducible evidence.** Fingerprints depended on the checkout path, and a shared TS/JS parse cache could serve a module produced by the other parser.
- **Silent MCP arguments.** Unknown arguments were ignored, turning a lookup into an unfiltered dump.

### 2. What changed
- Python parser fixes (#254, #257, #260); Go call attribution (#242); location-independent fingerprints (#240); parser-backend cache keys (#261); unknown-argument rejection (#241).

### 3. What new capability was introduced
- Opt-in MCP core toolset with a schema budget gate (#243).
- Agent handoff script (#256, #258).
- Offline guided tour in the npm launcher (#249).

### 4. Verification and release status
- Graphify @ `10e7522`, compared with CPython's `ast`: 3,020/3,020 functions; production callers of `extractors.base._make_id` 222/222 (v2.1.0: 181).
- A 6,896-file stdlib and site-packages differential run for #257/#260 showed no regressed file.
- The 20-fixture truth suite is unchanged (entity P/R 100/100, relationship P/R 94.6/100).
- The release check runs in CI on the release pull request.

## v2.1.0 — 2026-12-16 (every language in a repository, Talon beyond Go, test-file evidence, release check in CI)

The full notes are in [RELEASE_NOTES.md](../RELEASE_NOTES.md); the changes are listed in the [changelog](../CHANGELOG.md).

### 1. What was broken
- **One language per repository.** v2.0.0 analysed only the first language detected at the repository root, so a Go repository's TypeScript and Python files were coverage gaps.
- **Talon on repositories without Go.** Talon could not publish a graph for TypeScript, Python or Java repositories, so every guard there returned BLOCK.
- **Inconsistent language values.** Go entity rows were written with an empty language on full saves.

### 2. What changed
- Multi-language detection and merging (#223).
- A language-neutral source digest (#224).
- One rule for the stored entity language (#231).

### 3. What new capability was introduced
- Static test-file evidence in guard, check and the PR brief (#226, #233).
- CI test-evidence receipts (#227).
- The release check in CI (#230).

### 4. Verification and release status
- The release check ran in CI on the release pull request.
- **Frozen-corpus A/B** (12 repositories, v2.0.0 vs main):
  - fingerprints are identical wherever no language was added;
  - main is deterministic, 3/3 runs;
  - no entity or distinct relationship was lost.

## v2.0.0 — 2026-12-14 (GitHub publication) (JavaScript support, incremental analysis, integrity repairs, repository knowledge)

The signed/tagged distribution retains its declared release metadata date of 2026-12-15; GitHub published the release on 2026-12-14 at 16:25 UTC. This is the first stable Engine release since v1.9.16. It replaces the [v2.0.0-rc.1](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0-rc.1) prerelease. The full notes are in [RELEASE_NOTES.md](../RELEASE_NOTES.md), and the changes are listed in the [changelog](../CHANGELOG.md#v200---2026-12-14--javascript-support-incremental-analysis-integrity-repairs-repository-knowledge).

### 1. What was broken
- **Stale ALLOW.** A policy or graph change made during a write-mode evaluation could produce a stale ALLOW and seal a ledger entry for an invalid decision. This was found by the G2 boundary fixtures.
- **Ledger genesis conflict.** Two concurrent first appends to a new Merkle ledger could collide on the genesis root.
- **Ungated store tests.** Four legacy store tests were never run by CI.
- **Unverified release parser.** The static (no-cgo) release parser had no evidence for type-only TypeScript imports.

### 2. What changed
- **Evaluation and publication.** Write-mode evaluation pins the selected policy and rechecks sources and evidence before staging and before commit. It seals the registry, the root, the leaves and the evaluation rows in one transaction (#215).
- **Genesis root.** It is written with `ON CONFLICT DO NOTHING` and re-read `FOR UPDATE` (#215).
- **Store tests.** The legacy store tests run against disposable databases, and a native Windows and macOS acceptance workflow was added (#216).
- **Analysis and tooling.**
  - Type-only imports are handled in the no-cgo parser (#217).
  - Offline Go dependency resolution (#194).
  - Policy scope and fixture-path corrections (#188, #193).
  - Test-database safety (#202, #205, #207).

### 3. New capability
- JavaScript analysis (#190).
- Repository documentation knowledge with token-bounded retrieval (#197).
- Incremental analysis and caching (#198, #200).
- Continuity Envelope validation (#199).
- Portable MCP tool naming (#186).
- Per-workspace policy registry.

### 4. Verification and release status
- **Strict release evaluation, `v1.9.16...d1efaaa`.**
  - Run on six targets, in the shipped `CGO_ENABLED=0` configuration.
  - Every target returned REVIEW, with 0 net-new violations and 13 of 13 policies ALLOW.
  - Coverage was PARTIAL: 126 of 379 changed files analysed.
- **Expected-test check.** 212 of 212 tests passed.
- **Upgrade from the v1.9.16 schema.** Clean, and a second run was clean too.
- **Limits.** Talon does not index test files (#208). SQL and shell files are not analysed. Engine workspaces hold one repository; cross-repository analysis is a Garuda Teams capability.

## v1.9.16 — 2026-12-04 (P5 Contract Intelligence, P7 Runtime OTel Reconciliation, 60 MCP Tools & Truth Sync)

### 1. What Was Broken (and How It Was Found)
- **Stale MCP tool counts across docs and tests:** A full repository audit caught `README.md` listing `45 read-only` instead of `47`, while `SECURITY.md`, `docs/API.md`, `docs/POSITIONING.md`, `capabilities.json`, and `behavioral_tools_test.go` retained legacy `54`-tool copy after the catalog reached `60`.
- **Release-to-`main` lag:** `v1.9.15` binaries were tagged before P5 (`#120`) and P7 (`#121`) merged to `main`.
- **Concatenated URL false-positive ghost dependencies:** Caught by `TestAnalyzeRepositoryDetectsRealMismatches` when `fetch("/api/v1/charges/" + id)` normalized to `/api/v1/charges` instead of matching `/api/v1/charges/{param}`.
- **Verbose uncollapsed PR graph comments:** PR #114 printed 50+ uncollapsed `Relationship Graph Changes` lines, and an initial collapse edit left a stray `});` caught by `actions/github-script@v9` on PR #118.
- **Static Teams/Harness dashboard views & ungated paid controls:** Unlocked Teams and Harness tabs showed static cards while paid `P11`/`P12` controls remained open on free tabs.

### 2. What Changed (and How It Was Fixed)
- Synchronized all 7 flagged files, regenerated `docs/API.md`, and bumped all manifests/packaging via `scripts/sync_docs_from_manifest.py --set v1.9.16`.
- Added trailing-slash prefix-parameter matching in `internal/contract/intelligence.go` so concatenated JS/Go/Python client calls match parameterized server routes cleanly.
- Wrapped `Entity Changes` and `Relationship Graph Changes` in collapsed `<details>` blocks in `.github/workflows/garuda-ci.yml`.
- Added permanent [`docs/LIMITATIONS.md`](LIMITATIONS.md) (*What Garuda Can and Cannot Guarantee*) and refined [`docs/USE_CASES_AND_EDGE_CASES.md`](USE_CASES_AND_EDGE_CASES.md).
- Gated paid `P11`/`P12`/PR-brief controls behind `#upgrade-gate-modal` when locked, and wired unlocked Teams & Harness studios.

### 3. What New Capability Was Introduced
- **P5 Contract Intelligence (`garuda contract scan|diff|export-ts`, `garuda.contract_audit`):** Parses OpenAPI/Swagger, Protobuf (`.proto`), and GraphQL specs alongside Go/JS/TS/Python routes and client calls to flag Contractual Holes, Undocumented Endpoints, Ghost Dependencies, and breaking OpenAPI diffs.
- **P7 Live Runtime OTel Reconciliation (`garuda runtime reconcile`, `garuda.runtime_reconcile`):** Parses OpenTelemetry OTLP/JSON traces and classifies static symbols as `SUPPORTED`, `UNVERIFIED`, `CONTRADICTED`, or `UNMAPPED`.
- **Optional P5 & P7 PR Gates (`action.yml`):** Added `contract-scan`, `fail-on-contract-mismatch`, `otel-trace`, and `fail-on-runtime-contradiction` inputs.
- **60 Deterministic MCP Tools (`47` read-only, `13` mutating).**

### 4. How It Was Verified
- `python3 scripts/sync_docs_from_manifest.py --check` (`v1.9.16 | 60 MCP tools (47 read-only, 13 mutating)`).
- `CGO_ENABLED=0 go build ./cmd/garuda ./cmd/garuda-mcp ./cmd/garuda-api`.
- `go test -race ./internal/contract ./internal/runtime ./internal/api ./cmd/garuda-mcp` (60/60 behavioral & whitelist tests green).
- Live `./bin/garuda contract scan .` (88 Go routes, 34 internal client calls, zero false positives) and `./setup.sh` (63/63 checks).

---

## v1.9.15 — 2026-12-04 (PR Change Brief, P11 Change History, P12 Reports & Briefs, MCP OAuth 2.1 & Offline Access Keys)

### 1. What Was Broken (and How It Was Found)
- **Foreign-language example policies causing noisy `INCONCLUSIVE` warnings:** `internal/policy/parser.go` walked `policies/examples/` during Go PR checks, producing 5 irrelevant `INCONCLUSIVE` warnings.
- **CodeQL command-injection alert in git history scanning:** Flagged raw git flag interpolation in `internal/history/history.go`.
- **Missing migration lint registration:** `tools/lint` (`TestTablesMatchMigrations`) caught two new P11 tables missing from `tools/lint/tables.go`.

### 2. What Changed (and How It Was Fixed)
- Updated `ParseDirectory` to skip `examples/` alongside `templates/` (18/18 green Go checks with 0 noisy `INCONCLUSIVE` policies).
- Hardened `internal/history/history.go` using bounded `strconv.Itoa` and strict hex SHA reconstruction (`sanitizeHexSHA`).
- Registered `workspace_history_cursors` and `rule_violation_history` in `tools/lint/tables.go`.

### 3. What New Capability Was Introduced
- **PR Change Brief & Reverse-AST Service Tracer (`P0.1`–`P0.4`):** `services.yaml` + `CODEOWNERS` discovery, cycle-safe reverse-AST entrypoint tracing (`garuda pr-brief`, `garuda.pr_brief`, Change Review workbench card, idempotent PR comment upserts, optional branded `garuda[bot]` App token).
- **Change History (`P11`) & Reports/Briefs (`P12`):** `garuda history`, `garuda brief`, `garuda adr draft`, stdlib PDF document ingest, and downloadable PDF workspace audit reports (`GET /api/v1/dashboard/report.pdf`).
- **MCP OAuth 2.1 + Workspace Keys & Offline Ed25519 Access Keys (`glk1.`):** PKCE S256 OAuth 2.1 on `garuda-mcp --http`, single-workspace HMAC keys, and offline license verification (`garuda license status|activate|remove`).

### 4. How It Was Verified
- `go test -race ./internal/impact ./internal/history ./internal/briefing ./internal/api ./tools/lint`.
- End-to-end PR #111–#114 CI gate runs with `COMPLETE` evidence coverage and 0 CodeQL findings.

---

## v1.9.14 — 2026-11-30 (Evidence-Driven Verdicts, Deterministic Multi-Language Graphs & MCP over HTTP)

### 1. What Was Broken (and How It Was Found)
- **Unanalyzed changes could still pass `ALLOW`:** External review found that evidence coverage was computed but did not elevate `ALLOW` to `REVIEW`/`BLOCK` when changed code could not be analyzed.
- **Non-deterministic Python/TypeScript indexing & stale graph accumulation:** Repeated runs on large OSS repos (`dlt-hub/dlt`, `medusajs/medusa`) shifted edge counts due to map-order re-export resolution, and re-indexing upserted without pruning deleted symbols.
- **Over-broad Go interface matching & test/mock pollution:** Name-only matching paired unrelated structs with 1-method interfaces (e.g., `Validate() error`), and test/mock files inflated production hub counts and rule checks.
- **HTTP MCP path traversal edge case:** CodeQL and external review flagged symlink traversal through non-existent parent directories when MCP became network-accessible.

### 2. What Changed (and How It Was Fixed)
- Made evidence coverage decide the effective outcome (`standard`, `strict`, `report` via `--coverage-gate`).
- Deterministic sorted re-export resolution, longest-prefix `tsconfig` / `exports` matching, receiver-qualified Go method IDs, production-only filters (excluding tests/mocks/generated SDKs), and batched stale-symbol pruning (`migrations/104_entity_fk_indexes.sql`).
- Added ancestor-resolving symlink confinement across all MCP file arguments and soft memory limits (`GOMEMLIMIT`) + 120s statement timeouts for 8 GB laptops.

### 3. What New Capability Was Introduced
- **MCP over Streamable HTTP (`garuda-mcp --http`):** Protocol `2025-06-18` with bearer tokens, TLS, and tenant/workspace pinning (`GARUDA_MCP_HTTP_TENANT_ID`, `GARUDA_MCP_HTTP_WORKSPACES`).
- **Measured 3-hop blast radius & `IncludeInferred` epistemic edge labeling (`OBSERVATION` vs. `INFERENCE`).**

### 4. How It Was Verified
- Audited across 11 production open-source repositories (**12.76M lines**, **351,242 symbols**, **938,926 relationships** in 11m 32s on an 8 GB laptop) with repeatable identical graphs across 10 consecutive runs on `medusajs/medusa` and `dlt-hub/dlt`.
