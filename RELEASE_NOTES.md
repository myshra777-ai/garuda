# Garuda Engine v2.0.0-rc.1

This Engine candidate uses the Garuda 2.0 platform name and retains the garuda CLI, MCP identities, and stable installer endpoints. The scoped policy lifecycle conservatively rejects legacy policy records until rebound to trusted source definitions. Back up the database before upgrading. A prerelease requires explicit selection. Teams and Harness are independently versioned.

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
