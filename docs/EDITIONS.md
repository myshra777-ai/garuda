# Garuda Editions: Engine · Teams · Cloud Intelligence · Harness

> **Availability note (8 December 2026):** Engine is open source; Teams and its AWS Cloud Intelligence module are early access, Harness is under development, and Enterprise capabilities are planned unless explicitly confirmed for a released build. Inclusion in a commercial tier describes intended packaging, not independent acceptance or general availability. See [December benchmark evidence](benchmarks/DECEMBER_2026.md) for current reported testing boundaries. Configured external AI providers have their own source-data handling policies.

Garuda is a **Software Change Control & Agent Orchestration** platform—*the control plane for AI-driven software change*.

The **Garuda Engine** in this repository is free and open source under **Apache-2.0**, and it stays that way: single-repo AST analysis, 60 MCP tools (47 read-only, 13 mutating), Talon guardrails, `garuda contract`, `garuda overview`, `garuda runtime reconcile`, local RFC 6962 Merkle verification, and the Detailed Summary PDF always work locally without an account or subscription.

For the full feature-by-feature breakdown, dashboard export tiers, and commercial licensing details, see **[`docs/PAID_TIERS_AND_CAPABILITIES.md`](PAID_TIERS_AND_CAPABILITIES.md)**.

| | Garuda Engine | Garuda Teams | Garuda Cloud Intelligence | Garuda Harness |
| :--- | :--- | :--- | :--- | :--- |
| **Status** | **Available Today** (Free, Apache-2.0) | **Early Access** (Paid / Design Partners) | **Paid AWS MVP** (Inside Teams) | **In Development / Beta** (Paid, `v0.4.0` (historical; development source reported v0.4.1)) |
| **Role** | Understand every system & govern single-repo changes | Coordinate teams, multi-repo org graph, approvals & alerts | Code-to-Cloud blast radius, Code-to-IAM & 3-way drift | Orchestrate bounded AI agents under strict rules |
| **Runs** | On your machine & in your CI | Metadata-only GitHub App + OIDC | Customer CI / local IaC + read-only cloud connectors | Customer CI runners & isolated local worktrees |
| **Source code** | Never leaves your machine | Never leaves your CI (allowlisted metadata only) | Never leaves your environment; zero secrets/payloads | Garuda runs on customer runners; external model providers may receive context; zero auto-merge by design |

## 1. Garuda Engine (Available Today — Free, Apache-2.0)

- **Deterministic AST & Blast Radius:** Maps Go, Python, and TypeScript/JavaScript symbols, callers, and 3-tier risk hubs at 100% 3× repeatability and 0 LLM tokens.
- **60 Deterministic MCP Tools (47 read-only, 13 mutating):** Native integration with Claude Code, Cursor, Codex, Windsurf, and any MCP client over stdio or Streamable HTTP + OAuth 2.1 (`garuda-mcp --http`).
- **Active Talon Guard & Policy Engine:** Turns `AGENTS.md`, `CLAUDE.md`, Cursor rules, ADRs, and YAML policies into fail-closed `ALLOW / WARN / REVIEW / BLOCK` verdicts with exact `file:line` self-repair prompts.
- **PR Change Brief (`P0`), Contract Intelligence (`P5`), Company Brain (`P6`), & OTel Reconciliation (`P7`):** Reverse-AST `services.yaml` entrypoint tracing (`garuda pr-brief`), OpenAPI/TSOA/FastAPI/Next.js contract drift (`garuda contract`), executive repo briefings (`garuda overview`), and static-vs-runtime OpenTelemetry verification (`garuda runtime reconcile`).
- **Local Dashboard & Detailed Summary PDF:** Full 10-surface local dashboard with 1-click Detailed Summary PDF export.

Start with [`QUICKSTART.md`](../QUICKSTART.md).

## 2. Garuda Teams (Early Access — Private Commercial Repository)

- **PR Change Briefs & Ownership Routing:** Idempotent GitHub App Check Runs, `CODEOWNERS` + `services.yaml` owner routing, and OIDC metadata-only ingestion.
- **Paid Multi-Repo Org Graph (`P4`):** Cycle-safe transitive downstream repository impact analysis across Go modules, npm packages, and Python libraries.
- **Manager Alerts & Compliance Exports (`P9`):** Automated Slack, Microsoft Teams, and Outlook/SMTP alerts plus SHA-256 signed JSON/CSV compliance exports.
- **Commit-History Rule Attribution (`P11`) & Granular Exports:** Tracks introducing commit SHAs and unlocks fine-grained dashboard exports (Commit History, Evidence & Receipts, per-panel downloads) filtered by Date Range, Author/Co-Author, Reviewer, Service, and Function.

## 3. Garuda Cloud Intelligence (Paid Tier — Inside `garuda-teams`)

- **Mode A Zero-Credential IaC Graph:** Parses Terraform `.tf`, CloudFormation/SAM, and Serverless Framework v3 (`serverless.yml`, Step Functions, Glue, Lambda, S3, IAM) alongside application source code.
- **Code-to-IAM & Serverless Policy Pack:** Cross-checks AST AWS SDK calls against IAM policies, flags wildcard `Resource: "*"` grants, catches missing Lambda handler files, detects empty IaC stubs, and checks `SQS VisibilityTimeout < 6× Lambda Timeout` and missing DLQs.
- **Bounded Impact & 3-Way Drift:** Traces multi-hop code-to-cloud blast radius, compares Intended IaC vs. Observed Cloud vs. Approved Receipts, and honors `STALE` / `INCOMPLETE_COVERAGE` safety downgrades.

## 4. Garuda Harness (Paid Tier — Private Commercial Repository, `v0.4.0` (historical; development source reported v0.4.1))

- **Bounded Execution & 4-Role Pipeline:** `ExecutionLease` (`auto_merge: false` invariant), fail-closed 4-role `ToolBroker` (`planner`, `implementer`, `tester`, `reviewer`), and 4 headless CLI adapters (`claude-cli`, `codex-cli`, `gemini-cli`, `cursor-cli`).
- **Monotonic Repair & Two-Lane Epistemic Firewall:** Bounded self-healing loops that halt immediately if violations stop decreasing (`STALLED`), plus `CorrectionRecord`s requiring explicit human `ratified_by` sign-off while keeping raw Engine verdicts immutable.
- **Cross-Agent Continuity:** Portable atomic `RunManifest v1` handoffs with zero chat transcript leakage.

## Questions

- **Will the free engine lose features?** No. Single-repo AST checks, 60 MCP tools, policies, `garuda contract`, `garuda overview`, `garuda runtime reconcile`, local Merkle receipts, and Detailed Summary PDF stay free under Apache-2.0.
- **How are paid features unlocked?** Via offline Ed25519 signed access keys (`glk1.`, see [`docs/ACCESS_KEYS.md`](ACCESS_KEYS.md)) or hosted Garuda Teams subscriptions.
- **How do I join early access?** Visit [getgaruda.in](https://getgaruda.in/#talk) or write to `contact@getgaruda.in`.

## Planned: Garuda Knowledge Base

Code-verified institutional memory is a planned commercial capability across Teams (authorized event ingestion, decision graph and permission-aware retrieval) and Harness (bounded Build vs. Revive workflow). Engine supplies supported deterministic checks locally. No existing open-source capability is moved behind a paid tier. See [design direction](KNOWLEDGE_BASE.md), [vision](../VISION.md) and [roadmap](../ROADMAP.md). External connectors and feature lifecycle classification are not currently available as a released KB product.
