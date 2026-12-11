# Garuda Engine — development update (12 December 2026)

The cumulative [Engine source update #195](https://github.com/myshra777-ai/garuda/pull/195) is merged. It improves supported extraction, local document retrieval, incremental analysis, policy and MCP workflows and CI reporting. Four PR workflows passed. This is not an announcement of a stable 2.0.0 artifact. See [current development evidence](docs/benchmarks/DECEMBER_2026_UPDATE.md), [limitations](docs/LIMITATIONS.md), and [published releases](https://github.com/myshra777-ai/garuda/releases). Back up existing workspaces and validate upgrade behavior before adopting a candidate.

On 12 December, [#202](https://github.com/myshra777-ai/garuda/pull/202) and [#203](https://github.com/myshra777-ai/garuda/pull/203) were merged, covering test/database safety and build provenance respectively. Merged source does not establish deployed or stable-artifact acceptance. The published stable release at this audit was 1.9.16; the current source version metadata names 2.0.0. Treat GitHub release status and artifact identity separately from source version metadata. No new stable release is announced here.

# Garuda v1.9.16

**Release date:** 2026-12-04 · **License:** Apache-2.0 · [Full changelog](CHANGELOG.md) · [Install guide](INSTALL.md) · [Limitations](docs/LIMITATIONS.md)

**Understand every system. Govern every change. Orchestrate every agent.** — *The control plane for AI-driven software change.*

v1.9.16 ships **P5 Contract Intelligence**, **P7 Live Runtime OTel Reconciliation**, **60 deterministic MCP tools (47 read-only, 13 mutating)**, optional P5/P7 PR gates in `action.yml`, and the upgraded **Garuda Teams & Garuda Harness Dashboard Studios** with paid-feature gating and interactive 4-step diagrams.

## Highlights

- **P5 Contract Intelligence (`garuda contract scan|diff|export-ts`, `garuda.contract_audit`):** Parses OpenAPI/Swagger, Protobuf (`.proto`), and GraphQL specifications alongside Go, JS/TS, and Python routes and client calls to detect Contractual Holes, Undocumented Endpoints, Ghost Dependencies, and breaking OpenAPI changes with `file:line` evidence.
- **P7 Live Runtime OTel Reconciliation (`garuda runtime reconcile`, `garuda.runtime_reconcile`):** Parses OpenTelemetry OTLP/JSON traces (`resourceSpans`) and reconciles live spans against indexed static symbols (`SUPPORTED`, `UNVERIFIED`, `CONTRADICTED`, `UNMAPPED`).
- **60 Deterministic MCP Tools (`47` read-only, `13` mutating):** Full argument whitelisting, path confinement, behavioral test coverage, and zero-drift documentation synchronization.
- **Optional P5 & P7 CI Gates (`action.yml`):** Enable `contract-scan: true` / `fail-on-contract-mismatch: true` and `otel-trace: <file>` / `fail-on-runtime-contradiction: true` directly in GitHub Actions.
- **Dashboard Studios & Honest Documentation (`docs/LIMITATIONS.md`, `docs/USE_CASES_AND_EDGE_CASES.md`):** Added paid-feature gating with plan comparison modal, animated 4-step workflow diagrams, unlocked Teams Control Center and Harness Orchestration Studio, and a permanent **What Garuda Can and Cannot Guarantee** reference.
