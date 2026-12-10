# 🧠 Garuda Capabilities & Verification Matrix

> Grounded in the Garuda multi-language compiler/AST engine (`go/types`, Python AST, and dual Tree-sitter / Pure-Go `CGO_ENABLED=0` TypeScript AST), Garuda Talon active agent execution harness, diff-scoped graph policy evaluator, 3-state runtime verifier, RFC 6962 Merkle ledger, and one-command cross-OS installer.

---

## Current source versus released capability

![Garuda capability boundaries](../assets/garuda-platform-dec11.svg)

The cumulative December 11 Engine source is merged. Older matrices below document historical supported behavior and verification tiers; a GA or 100% fixture label does not extend beyond that recorded scope. Consult the [published stable release](https://github.com/myshra777-ai/garuda/releases/latest) and [current development evidence](benchmarks/DECEMBER_2026_UPDATE.md) separately.

| Merged development capability | Verified research scope |
|---|---|
| Go, Python, JavaScript and TypeScript extraction and architecture rules | 64 known labeled fixtures; 27 positive and 37 negative |
| Local repository document retrieval and structured inspection | 35/35 known facts, not open-ended retrieval accuracy |
| Incremental graph indexing | 30/30 measured edits completed; 6/6 targeted clean Go equivalence scenarios |
| Canonical and portable MCP naming | 60 tools per profile |
| Talon and policy checks | Warm-operation measurements and scoped controls; verify actual gate configuration |
| Local continuity primitives | Separate from commercial orchestration and planned external knowledge connectors |

[Practical limitations](LIMITATIONS.md) · [API reference](API.md) · [Product editions](EDITIONS.md)

## 1. Plane 01 — Multi-Language AST, Incremental Sync & Call-Graph Extraction

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Go Struct, Interface & Field Extraction** | 🟢 **Production (GA)** | `100% Benchmark (24/24 Strict Suite)` | Struct tags (`json`, `db`, `validate`), line spans, pointer/slice flags, method sets | `ACGM Resolution Invariant` |
| **Go Method & Receiver Disambiguation** | 🟢 **Production (GA)** | `100% Benchmark (002-method-identity)` | Pointer and value receivers (`ReceiverType`), exported/unexported methods | `Canonical UUIDv5` |
| **Go Cross-Package, Intra-Package & `go.work` `CALLS`** | 🟢 **Production (GA)** | `go/types` + `go.work` + `vendor/` (`1.0` confidence) | Direct intra-package calls, cross-package calls, and multi-module `go.work` workspace calls | `AST_EXACT Provenance` |
| **Go Interface Satisfaction (`IMPLEMENTS`)** | 🟢 **Production (GA)** | `100% Benchmark (003, 009, 010, 024)` | Type-checked `types.Implements` + cross-module `go.work` structural satisfaction at `1.0` confidence | `Full Recall Gate` |
| **Go Struct & Interface Embedding (`EMBEDS`)** | 🟢 **Production (GA)** | `100% Benchmark (006-embedding)` | Anonymous struct fields and embedded interfaces | `Composition Invariant` |
| **Sub-Second Incremental Working-Tree Sync** | 🟢 **Production (GA)** | `garuda analyze --incremental --files` | Shared in-memory package cache + targeted file re-indexing for dirty working-tree edits | `Deterministic Graph Parity` |
| **Python AST, Alias & Instance Call Graph** | 🟢 **Production (GA)** | `Multi-Repo Corpus + Alias/Receiver Tests` | Modules, classes, methods, functions, `import X as Y`, `from X import Y as Z`, and `self.attr.method()` / instance calls (`0.95` confidence) | `Deterministic SHA-1 UUID` |
| **TypeScript Tree-Sitter & Pure-Go (`!cgo`) AST Graph** | 🟢 **Production (GA)** | `Tree-sitter (cgo) + Pure-Go Lexical/Scope (!cgo)` | Interfaces, classes, functions, named/namespace import aliases (`import { X as Y }`, `import * as NS`), `new Class()` instance calls (`0.95` confidence, zero C compiler needed) | `Deterministic SHA-1 UUID` |
| **Java Pure-Go AST, Spring/Jakarta DI & Call Graph** | 🟢 **Beta** | `internal/ast/java + Maven/Gradle Tests` | Classes, interfaces, methods, annotations (`@Autowired`, `@Service`, `@Repository`), `JAVA_IMPORT` / `JVM_IMPORT` resolution, interface implementation, and constructor/field DI calls (`0.95` confidence, `CGO_ENABLED=0`) | `Deterministic SHA-1 UUID` |
| **Cross-Repository Dependency Resolution** | 🟢 **Production (GA)** | `Postgres Workspace Symbol Cache` | Multi-repository module path and symbol bridge mapping within a workspace | `Workspace Isolation` |

---

## 2. Plane 02 — Epistemic Evidence & Edge-Level Runtime Drift Verification

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **3-State Epistemic Classification** | 🟢 **Production (GA)** | `Database Constraint + Verifier` | Every claim is classified as `SUPPORTED`, `UNVERIFIED`, or `CONTRADICTED` | `Honest Defaults (Never Upgrade Unverified)` |
| **Edge-Level `SUPPORTED` Promotion** | 🟢 **Production (GA)** | `internal/runtime/verifier.go` | Static claim (`from -> to`) is promoted to `SUPPORTED` only when runtime spans confirm **both** caller and callee in correlated traces | `Strict Edge Corroboration` |
| **OpenTelemetry Runtime Span Ingestion** | 🟢 **Production (GA)** | `POST /api/v1/telemetry/spans` | Correlates live service spans (`caller_symbol`, `target_endpoint`) against static workspace entities | `Tenant & Workspace Scoped` |
| **Bidirectional Runtime Contradiction Detection** | 🟢 **Production (GA)** | `10/10 Controlled Contradiction Suite` | Flags both explicit unapproved endpoints AND shadow runtime edges missing from static `claims` as `CONTRADICTED` | `Automatic Quarantine` |
| **Normative Documentation & ADR Claim Verification** | 🟢 **Production (GA)** | `garuda docs ingest` & `garuda docs verify` | Extracts `MUST` / `MUST_NOT` architectural claims from Markdown ADRs and verifies them against static & runtime edges | `Evidence-Backed Drift Detection` |

---

## 3. Plane 03 — Deterministic Graph-Native Policy Engine & Diff Scoping

| Predicate / Capability | Status | Query Mechanism | Purpose & Parameters |
| :--- | :--- | :--- | :--- |
| **`layer_violation`** | 🟢 **Production (GA)** | SQL Regex Join on `claims` + `entities` | Blocks direct `CALLS` or `IMPORTS` from `from_layer` package regex to `to_layer` package regex |
| **`transitive_claim_exists`** | 🟢 **Production (GA)** | Recursive CTE (`WITH RECURSIVE call_path`) | Detects multi-hop backdoor dependency chains (`from_name_pattern` -> ... -> `to_name_pattern` up to `max_depth`) |
| **`cycle_exists`** | 🟢 **Production (GA)** | Recursive CTE (`WITH RECURSIVE cycle_search`) | Detects circular package dependencies (`A -> B -> C -> A`) up to `max_depth` packages |
| **`blast_radius_exceeds`** | 🟢 **Production (GA)** | Inbound Caller Aggregation (`HAVING COUNT > N`) | Escalates changes to high-fan-in hubs when inbound callers exceed `max_callers` |
| **`claim_exists`** | 🟢 **Production (GA)** | Scoped `claims` Join (`scope.package`, `scope.pattern`) | Matches specific `claim_type`, `from_name_pattern`, `to_name_pattern`, and `min_confidence` |
| **`entity_exists`** | 🟢 **Production (GA)** | Scoped `entities` Filter (`scope.package`, `scope.pattern`) | Matches entities by `kind`, `name_pattern`, and `exported` status |
| **`contradiction_exists`** | 🟢 **Production (GA)** | `contradictions` + `claim_verifications` | Blocks or flags workspaces containing unresolved `CONTRADICTED` runtime or decision rows |
| **`verification_missing`** | 🟢 **Production (GA)** | Left-Join Anti-Match on `claim_verifications` | Warns when exported functions/methods lack `SUPPORTED` runtime verification |
| **`language_matches`** | 🟢 **Production (GA)** | Repository / Entity `language` Filter | Scopes policy rules to `go`, `python`, or `typescript` targets |
| **Net-New vs. Baseline Diff Scoping (`DiffScopeFilter`)** | 🟢 **Production (GA)** | `internal/diff` + `Evaluator.EvaluateWithScope` | Maps `git diff --unified=0` hunks to AST line spans (`[line_start, line_end]`) and isolates `net_new_violations` from `baseline_violations` |

---

## 4. Plane 04 — Unified Change-Control & RFC 6962 Merkle Ledger

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Diff-Scoped Change-Control CLI (`garuda check`)** | 🟢 **Production (GA)** | `--diff`, `--staged`, `--files`, `--target` | Combines Git-Diff AST Targeting + Union Blast Radius + 3-State Evidence + Net-New Policy Evaluation + Merkle Block Seal | `Deterministic Verdict` |
| **Evidence Coverage (`evidence_coverage`)** | 🟢 **Production (GA)** | `check --json`, `talon guard --json` | Changed files analysed vs. total, unresolved and unsupported files, policy decisions, plain-language gaps, `COMPLETE` / `PARTIAL` / `INCONCLUSIVE` verdict | `Nothing Found Is Not Safe` |
| **Impacted Entities (`impacted_entities`)** | 🟢 **Production (GA)** | `check --json` | Deduplicated affected entities with repository-relative files, severity, depth and confidence, capped at 200 | `Ownership-Ready Output` |
| **RFC 6962 Merkle Tree & Inclusion Proofs** | 🟢 **Production (GA)** | `Golden Vectors (internal/merkle)` | Domain-separated leaf hashing (`0x00` leaf, `0x01` internal node), odd-leaf duplication guard, tamper detection | `Cryptographic Tamper-Evidence` |
| **Cryptographic Decision & Policy Verification** | 🟢 **Production (GA)** | `VerifyDecisionCryptographic` & `VerifyEvaluation` | Recomputes canonical v1 byte encoding (`CanonicalDecision`, `CanonicalEvaluation`) and verifies `V1Proof` path to epoch root | `Zero Trust Verification` |
| **Dual-Tier Epoch Snapshots** | 🟢 **Production (GA)** | `merkle_snapshots` + `merkle_epoch_leaves` | Anchors both static analysis leaves and runtime verification leaves into periodic tenant epochs | `Bitemporal Auditability` |

---

## 5. Plane 05 — Garuda Talon Active Agent Harness & 60-Tool MCP Surface

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Active Contract Compilation (`garuda talon init`)** | 🟢 **Production (GA)** | `internal/talon/talon.go` | Synthesizes live ADRs (`document_claims`), YAML policies, and top hubs into `.garuda/TALON_CONTRACT.md`, `.cursor/rules/garuda-talon.mdc`, `CLAUDE.md`, `AGENTS.md`, and `.windsurfrules` | `Always-On Agent Context` |
| **Active MCP Session Enforcement (`GARUDA_TALON_ENFORCE=true`)** | 🟢 **Production (GA)** | `63/63 checks in scripts/mcp_verify.py` | 60 MCP tools + `prompts/list` (`garuda.architectural_contract`) + `resources/list` (`garuda://workspace/contract`) + automatic first-call guardrail injection | `Fail-Closed Agent Orientation` |
| **Pre-Edit & Post-Edit Guard (`garuda.talon_pre_edit` / `verify_edit`)** | 🟢 **Production (GA)** | `internal/talon` + `cmd/garuda-mcp` | Pre-flight blast radius & ADR check before edits; incremental AST sync + diff-scoped policy check + deterministic Self-Repair Prompt after edits | `Zero Blind Agent Edits` |
| **Claude Code & Git Hook Enforcement** | 🟢 **Production (GA)** | `.claude/settings.json` + `.git/hooks/` | `PostToolUse` hook (`garuda talon guard --hook` exiting `2` on `BLOCK`) and Git `pre-commit` / `commit-msg` Merkle provenance trailers | `Pre-Commit & Edit-Time Gate` |
| **Autonomous Supervisor Loop (`garuda talon run`)** | 🟢 **Production (GA)** | `talon.RunHarnessLoop` | Wraps any CLI coding agent, intercepts dirty edits, evaluates `talon guard`, and loops the agent with self-repair prompts until `ALLOW` | `Automated Self-Repair Convergence` |
| **10-Surface Software Intelligence Instrument (`/dashboard` PWA)** | 🟢 **Production (GA)** | `cmd/garuda-api` & `garuda dev` | `Briefing`, `Architecture Map` (1-hop/2-hop), `Change Review Workbench`, `Policies`, `Contradictions & Evidence`, `Governance & Audit Ledger` + `⌘K` palette + `/manifest.json` & `/sw.js` PWA | `Ed25519 JWT & Session Isolation` |

---

## 6. Plane 06 — One-Command Runtime & Cross-OS Diagnostics

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Windows PowerShell 5.1 & 7 Installer (`install.ps1` / `setup.ps1`)** | 🟡 **Beta** | PowerShell 7 parse check + `windows-installer-smoke` contract checks; full Windows run via the `installer-e2e` workflow | Pure 7-bit ASCII scripts (`CP1252`-safe), native `curl.exe`/`tar.exe` acceleration, stderr-safe `Invoke-QuietCmd`, Portable PostgreSQL 16.4 (`$HOME\.garuda\runtime\postgres`), and a portable Go matching `go.mod` (`$HOME\.garuda\toolchain\go`) without Admin or GCC | `1-Command Windows Onboarding` |
| **macOS / Linux / ChromeOS / Android (Termux) Installer (`install.sh` / `setup.sh`)** | 🟡 **Beta** | Linux exercised end to end; macOS, ChromeOS and Termux pending an `installer-e2e` / device run (see INSTALL.md) | Shallow clone (`--depth 1`), pre-built portable PostgreSQL `16.4` (`~18 MB`, avoiding slow Homebrew source builds), portable Go downloaded only when the installed Go is missing or too old (version taken from `go.mod`), and 1-pass `CGO_ENABLED=0` build with `bin/.build_stamp` caching | `1-Command Universal Onboarding` |
| **Explicit IPv4 `127.0.0.1:5433` & Socket Isolation (`env.go` & `init_cmd.go`)** | 🟢 **Production (GA)** | `macOS IPv6 [::1] Bypass + ~/.garuda/data/run` | Normalizes `@localhost:` to `@127.0.0.1:`, initializes clusters with `LC_ALL=C --no-locale -E UTF8`, and isolates Unix sockets in `~/.garuda/data/run` (`chmod 700`) | `Zero Connection-Refused Boot` |
| **Canonical Schema Hardening (`migrations/095_data_logic_audit_ledger_and_hygiene*.sql`)** | 🟢 **Production (GA)** | `Idempotent PostgreSQL Migration` | Aligns `workspaces`, `repositories`, `entities` (`canonical_name`, `file_path`), `relationships`, and `cross_repo_edges` across fresh and upgraded databases | `100% Schema Parity` |
| **Self-Diagnosis & Auto-Repair CLI (`garuda doctor`)** | 🟢 **Production (GA)** | `cmd/garuda/doctor_cmd.go` (`--fix`, `--json`) | Auto-starts stopped user-space PostgreSQL clusters (`~/.garuda/data/pg`) or Docker, applies migrations, rebuilds missing binaries, and repairs `.env` & Talon hooks | `Self-Healing Local Runtime` |


---

## 7. Plane 07 — Deterministic `BuildContext` Provenance, Conditional Build-Tag AST & Docs-to-Code Lineage 

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Polyglot `BuildContext` Provenance Receipts** | 🟢 **Production (GA)** | `internal/analyzer/build_context_test.go` | Captures Git SHA/dirty hash, `GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`, `go.mod` hash, Python lock hash, `tsconfig.json` hash, and 1-line `reproduce_command` | `Canonical Merkle Leaf Binding` |
| **`go/build.Context` Conditional Build-Tag & OS Filtering** | 🟢 **Production (GA)** | `TestTwoBuildsExposeDifferentEdges` | Evaluates `//go:build`, `// +build`, `_linux.go`, `_darwin.go`, `_windows.go`, and `cgo` constraints via `go/build.Context.MatchFile` | `Platform-Accurate Edge Graph` |
| **CI-vs-Editor Environment Drift Detector** | 🟢 **Production (GA)** | `TestDetectEnvironmentDrift` | Detects `TARGET_PLATFORM_MISMATCH`, `CGO_MISMATCH`, `BUILD_TAGS_MISMATCH`, `COMMIT_DRIFT`, `WORKTREE_DIRTY_DRIFT`, and `LANG_CONFIG_DRIFT` | `Zero Silent False-ALLOW` |
| **4-Profile Cross-Platform Build Matrix Gate (`--matrix`)** | 🟢 **Production (GA)** | `TestEvaluateBuildMatrix` | Evaluates `linux/amd64 (cgo=0)`, `linux/amd64 (cgo=1, tags=cgo)`, `darwin/arm64 (cgo=1)`, and `windows/amd64 (cgo=0)` in one pass | `Pre-Push Cross-OS Parity` |
| **Relative-Path Package Cache Determinism** | 🟢 **Production (GA)** | `TestDoubleRunDeterminism (24/24)` | Hashes repository-relative paths (`filepath.Rel`) + file sizes + SHA-256 digests so cache fingerprints are checkout-path invariant | `100% Deterministic Fingerprints` |
| **4-Tier Docs, Specs & Guardrails Lineage Graph** | 🟢 **Production (GA)** | `GET /api/v1/dashboard/docs-graph` & `garuda docs graph` | Connects Documents (ADRs/Specs/Policies) → Extracted Rules (`MUST`/`MUST_NOT`) → Active Guardrails → Governed AST Symbols | `Traceable Normative Lineage` |
| **Architectural Risk Hub & Blast-Radius Leaderboard** | 🟢 **Production (GA)** | `GET /api/v1/dashboard/talon-hub` | Ranks symbols `0–100` (`CRITICAL`/`HIGH`/`MEDIUM`/`LOW`) by caller fan-in, transitive blast radius, and ADR sensitivity | `Pre-Edit Risk Visibility` |


---

## 8. Plane 08 — Human-in-the-Loop Formula Disambiguation, Surface Criticality Tiers, Financial Data Audit & Auto-Rulebook

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Multi-Team Formula Disambiguation (`0.0–1.0` Weights)** | 🟢 **Production (GA)** | `garuda audit logic` & `garuda.disambiguate_logic` | Computes `0.00–1.00` team weights (`0.70` active team vs `0.10`/`0.10`), ranks variants by Least Architectural Harm, and persists human decisions in `logic_variants_registry` | `Human-in-the-Loop Mandate (Zero Silent AI Overwrites)` |
| **3-Tier Surface Criticality Classification** | 🟢 **Production (GA)** | `garuda audit criticality` & `garuda.criticality_tiers` | Classifies surfaces into `HIGH_SEVERE` (`HUMAN_FREEZE_DO_NOT_TOUCH`), `MEDIUM` (`HUMAN_TRADE_OFF_REVIEW`), and `LOW` (`ALLOW_WITH_INFO`) | `Core Search & Settlement Freeze` |
| **Continuous Financial & Business Data Lineage Audit** | 🟢 **Production (GA)** | `garuda audit data-logic` & `garuda.audit_financial_discrepancy` | Traces AST & SQL aggregation formulas across teams to catch 10x unit-scaling discrepancies (`48.00 Cr` vs `4.80 Cr`) and omitted cessions pre-audit | `Pre-Audit Crore Normalization (SYNTH-AUDIT-005)` |
| **Auto-Synthesized Base Rulebook Studio** | 🟢 **Production (GA)** | `garuda rulebook generate/approve` & `garuda.approve_base_rulebook` | Synthesizes unorganized repo rules into `.garuda/DRAFT_BASE_RULEBOOK.md` and seals human-approved baseline into `.garuda/APPROVED_BASE_RULEBOOK.md` | `RFC 6962 SHA-256 Rulebook Seal` |
| **60-Tool Extended MCP Server (`bin/garuda-mcp`)** | 🟢 **Production (GA)** | `63/63 checks in scripts/mcp_verify.py` + `TestToolArgWhitelistCoversAllTools` | Exposes all 60 tools over stdio JSON-RPC 2.0 with strict argument whitelisting and first-call active contract injection | `100% CLI-to-MCP Parity` |


---

## 9. Plane 09 — PR Change Brief, Change History (`P11`), Reports & Briefs (`P12`), MCP HTTP/OAuth & Offline Access Keys

| Capability | Status | Verification Tier | Supported Semantics | Enforced Invariant |
| :--- | :--- | :--- | :--- | :--- |
| **Service Catalog (`services.yaml`) & Reverse AST Tracer** | 🟢 **Production (GA)** | `internal/impact/services_test.go` + `service_trace_test.go` | Maps touched symbols backwards via cycle-safe BFS up to HTTP routes, CLI commands, and `services.yaml` entrypoints with `CODEOWNERS` owner resolution | `Deterministic Reverse Call Paths` |
| **PR Change Brief (`garuda pr-brief` / `garuda.pr_brief` / Dashboard)** | 🟢 **Production (GA)** | `pr_brief_test.go` + `pr_brief_cmd_test.go` + `GET /api/v1/dashboard/pr-brief` | Renders verdict, coverage gaps, impacted services/tiers/owners, collapsible reverse call paths, and idempotent `<!-- garuda-pr-brief -->` GitHub PR comments (with optional `garuda[bot]` App token) | `Zero Comment Spam & Honest Coverage` |
| **Coverage-Gated Outcomes (`--coverage-gate`)** | 🟢 **Production (GA)** | `internal/talon/coverage_gate_test.go` | Raises `ALLOW`/`WARN` to `REVIEW` (or `BLOCK` in `strict` mode) when changed code is unanalyzed or policies are `INCONCLUSIVE` | `Never Pass Unanalyzed Code` |
| **MCP over Streamable HTTP & OAuth 2.1 (`garuda-mcp --http`)** | 🟢 **Production (GA)** | `cmd/garuda-mcp/http_transport_test.go` + `oauth_test.go` | Serves all 60 MCP tools over HTTP (`2025-06-18`) with PKCE S256 OAuth 2.1, HMAC-signed workspace keys (`garuda-mcp keys create`), tenant/workspace pinning, and nested-symlink path confinement | `Local-Only Default & Scoped Credentials` |
| **Change History & Rule Trends (`P11` — `garuda history`)** | 🟢 **Production (GA)** | `internal/history/history_test.go` + `migrations/105_change_history_and_rule_trends.sql` | Bounded incremental git window, `git blame` finding attribution, written-rule first-broken trends, and commit-message decisions (authors off by default) | `Strict Hex SHA & Path Sanitization` |
| **Onboarding Brief, Draft ADRs, PDF Ingest & PDF Reports (`P12`)** | 🟢 **Production (GA)** | `internal/briefing/` + `internal/report/` + `internal/knowledge/pdftext.go` | First-connect agent onboarding brief (`garuda.onboarding_brief`), human-approved draft ADRs (`garuda.draft_adr`), stdlib PDF text extraction, and downloadable workspace PDF reports (`GET /api/v1/dashboard/report.pdf`) | `Human Approval Required (Never Auto-Apply)` |
| **Offline Ed25519 Access Keys (`garuda license`)** | 🟢 **Production (GA)** | `internal/license/license_test.go` + `docs/ACCESS_KEYS.md` | Verifies `glk1.` keys offline against embedded Ed25519 public keys for Garuda Teams and Garuda Harness (`~/.garuda/license.key` or `GARUDA_LICENSE`) | `Zero Phone-Home License Verification` |
