# What Garuda Can and Cannot Guarantee

> Release-specific caveat: [stable Engine](https://github.com/myshra777-ai/garuda/releases/latest) and [RC1](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0-rc.1) are distinct builds. RC1 includes policy lifecycle and installer corrections. Commercial security/recovery acceptance is incomplete; see [research record](benchmarks/RESEARCH_RECORD.md).

Garuda is built around epistemic honesty: every check separates what was deterministically observed from what was inferred or could not be verified. This page documents the current technical boundaries of the open-source Garuda Engine (`v1.9.16`), **Garuda Teams**, and **Garuda Harness**.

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

## Development candidate boundaries (AGY-2)

Main includes expanded JavaScript support and absent-scope policy corrections. Final merged acceptance is pending. Offline Go module dependencies may leave `analysis_complete=false`. A dynamic-import diagnostic can match string-literal text, and fixture filtering can match an outer directory name. These remain closure items; do not hide incomplete analysis. See [progress timeline](../GARUDA_PROGRESS.md).

## Institutional memory (planned)

Historical text is not proof of current behavior. No indexed callers does not establish dead code; live production status requires deployment/runtime evidence. Semantic retrieval can omit relevant records and infer incorrect links. Future connectors must preserve source permissions through derived records, retrieval, exports and agent handoff, including revocation and deletion. Knowledge Base capabilities are planned; see [design direction](KNOWLEDGE_BASE.md). Deterministic results require equivalent inputs, build settings, policies and relevant persisted state; graph repeatability is not universal governance verdict parity.
