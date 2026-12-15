# What Garuda Can and Cannot Guarantee

> Release scope: this page describes [Engine v2.0.0](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0) (published 14 December 2026). It supersedes the [v2.0.0-rc.1](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0-rc.1) prerelease. Teams and Harness commercial acceptance is separate; see the [research record](benchmarks/RESEARCH_RECORD.md).

Garuda is built around epistemic honesty: every check separates what was deterministically observed from what was inferred or could not be verified. This page documents the technical boundaries of the open-source Garuda Engine (check your installed release), **Garuda Teams**, and **Garuda Harness**.

| Area | What Garuda Provides Today | Honest Limitation |
| :--- | :--- | :--- |
| **Code analysis** | Compiler-backed AST analysis for Go (`go/types`) plus static AST/import indexing for Python and TypeScript/JavaScript. | Language and framework coverage differs; Go currently has the deepest compiler-backed type and call-graph fidelity. |
| **Impact prediction** | Multi-hop reverse-AST blast-radius tracing across graph-visible callers, `services.yaml`, and `CODEOWNERS`. | Dynamic dispatch, reflection, message queues, and unindexed cross-repo dependencies may remain unresolved and are surfaced as coverage gaps rather than hidden. |
| **API contracts (`P5`)** | Pattern-based extraction of OpenAPI/Swagger, Protobuf (`.proto`), and GraphQL specs alongside recognizable Go/JS/TS/Python routes and client calls. | Does not yet resolve every dynamic HTTP client, custom router wrapper, or generated SDK integration. |
| **Runtime analysis (`P7`)** | Static-vs-runtime reconciliation (`SUPPORTED`, `UNVERIFIED`, `CONTRADICTED`, `UNMAPPED`) against supplied OpenTelemetry OTLP/JSON trace exports. | Reconciles supplied telemetry snapshots; it is not an always-running APM or production monitoring agent, and ambiguous symbol names or incomplete instrumentation can reduce matching accuracy. |
| **Data protection** | Detects configured destructive-operation patterns and architectural boundary violations via declarative YAML policies and ADRs. | Detection depends on recognizable code paths and explicit team policies; customer-level journeys and cohort behavior are not automatically reconstructed from source code alone. |
| **AI repairs & workarounds** | Supplies a grounded repair brief (affected symbols, rules, and violations) to your chosen LLM (Claude, Codex, Gemini, Cursor) and rechecks the resulting diff. | Garuda does not independently guarantee that an LLM-generated workaround preserves every business behavior; automated tests and human review remain required. |
| **Agent enforcement** | Pre-edit and post-edit Talon hooks for Cursor, Claude Code, Codex, and Git. | Local developer/agent hooks can always be bypassed; required GitHub CI status checks are the actual merge enforcement boundary. |
| **Cryptographic ledger** | Seals check receipts and revisions in a tamper-evident RFC 6962 Merkle tree. | Proves the integrity and reproducibility of recorded evidence—not the completeness or semantic perfection of the underlying analysis. |

## v2.0.0 release boundaries

- **Test files are not indexed by Talon.** Changes to `_test.go` files are reported as coverage gaps, not analysed. Test-aware evidence is tracked in [#208](https://github.com/myshra777-ai/garuda/issues/208). CI test runs remain the evidence for test code.
- **Some languages are not analysed.** SQL, shell, Ruby and PowerShell files are reported as languages Garuda does not analyse yet. Java remains beta.
- **Analysis covers one language per repository.** `garuda analyze` checks the repository root for a project marker, in this order: Go (`go.mod`), TypeScript or JavaScript, Python, Java. It analyses the first language it finds, so a Go repository's TypeScript or Python files are reported as unresolved coverage gaps. The one exception: a TypeScript or JavaScript project with Python files gets both analysed. This applies to v2.0.0. Analysis of every supported language in a repository is merged for the next release ([#223](https://github.com/myshra777-ai/garuda/pull/223)).
- **One repository per workspace.** Each Engine workspace analyses a single repository, and multiple enabled repositories fail closed. Cross-repository analysis and the organization-wide graph are part of [Garuda Teams](PAID_TIERS_AND_CAPABILITIES.md).
- **ADR-0004.** Two claims recovered from history have no established origin.
- **The strict gate can return REVIEW for partial coverage.** It did so on Garuda's own `v1.9.16...v2.0.0` diff, with 0 net-new violations: 126 of 379 changed files were analysed, and most of the rest were test files, scripts and unsupported languages. Treat REVIEW on your repositories the same way, and inspect the coverage gaps before merging.

## Business logic and decision boundaries

- Supplied-value comparison does not automatically derive business metrics or root cause. Candidate symbol matching, team weights and fan-in are heuristics, not semantic formula equivalence or proof of ownership.
- Scoped decision contradictions use specific rule/token checks; arbitrary natural-language contradictions are not established. Quarantine and configured policy gates must be distinguished from universal enforcement.
- Reconciliation records, receipts and graph evidence do not establish statutory compliance or financial correctness. Human domain review and tests remain required.
- `scripts/demo_active_contradiction.sh` is illustrative scripted output, not a live test. See [Data & Logic Audit](DATA_AND_LOGIC_AUDIT_GUIDE.md).

## Practical boundaries — December 2026

These are use cases where additional evidence, specialist tools or human review may be necessary. They are identified through adversarial testing and practical engineering use. Work to improve these boundaries is targeted for the next stable release and subsequent releases, subject to validation; no blanket accuracy guarantee is implied.

| If your team needs to… | What to expect | Recommended practice |
|---|---|---|
| Map a Go project without all required dependencies or build tags | The graph may be incomplete. | Supply the actual build context and dependencies; check coverage. |
| Trace reflection, dynamic imports, dependency injection or runtime routing | Static evidence may not resolve all targets. | Add tests and supplied telemetry; verify unresolved links manually. |
| Edit a central symbol in a large monorepo | Incremental analysis may take longer than a localized edit. | Plan a full verification pass for high-impact changes. |
| Prove that untrusted data cannot reach a sensitive operation | Architecture and policy checks are not general-purpose source-to-sink security analysis. | Run specialist SAST, threat modeling and security tests alongside Garuda. |
| Upgrade a long-lived workspace with imported and historical rules | Compatibility and effective rule semantics must be validated against the intended policy set. | Back up, rehearse the upgrade in isolation and check representative positive/negative decisions before enforcing in CI. |
| Approve a change when relevant evidence is missing | A policy result is scoped to evaluated evidence, not unconditional proof of safety. | Review coverage, gate settings and independent checks; do not merge an inconclusive critical change. |
| Resume an agent run across accounts, hosts or model providers | Local continuity contracts have laboratory evidence; live-provider and distributed behavior require further acceptance. | Preserve explicit provenance and human approval for consequential operations. |

[Measured progress and remaining acceptance gates](benchmarks/DECEMBER_2026_UPDATE.md). For suspected security vulnerabilities, use the [responsible disclosure process](../SECURITY.md) rather than posting sensitive details publicly.

## Institutional memory (planned)

Historical text is not proof of current behavior. No indexed callers does not establish dead code; live production status requires deployment/runtime evidence. Semantic retrieval can omit relevant records and infer incorrect links. Future connectors must preserve source permissions through derived records, retrieval, exports and agent handoff, including revocation and deletion. Knowledge Base capabilities are planned; see [design direction](KNOWLEDGE_BASE.md). Deterministic results require equivalent inputs, build settings, policies and relevant persisted state; graph repeatability is not universal governance verdict parity.
