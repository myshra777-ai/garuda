# Garuda Editions: Engine · Teams · Harness

Garuda is a **Software Change Control & Agent Orchestration** platform—*the control plane for AI-driven software change*.

The **Garuda Engine** in this repository is free and open source under **Apache-2.0**, and it stays that way: local AST analysis, 60 MCP tools, Talon guardrails, `garuda contract`, `garuda runtime reconcile`, and local RFC 6962 Merkle verification always work without an account or subscription.

| | Garuda Engine | Garuda Teams | Garuda Harness | Garuda Enterprise |
| :--- | :--- | :--- | :--- | :--- |
| **Status** | **Available Today** (Free, Apache-2.0) | **Early Access** (Invitation) | **In Development** (Invitation) | **Planned** |
| **Role** | Understand every system & govern every change | Coordinate teams, ownership & approvals | Orchestrate parallel AI agents under rules | Org-wide compliance & self-hosted governance |
| **Runs** | On your machine & in your CI | Metadata-only GitHub App + OIDC | Your CI runners + control plane | Hosted or air-gapped self-hosted |
| **Source code** | Never leaves your machine | Never leaves your CI (signed metadata only) | Never leaves your runners | Never leaves your environment |

## 1. Garuda Engine (Available Today — Apache-2.0)

- **Deterministic AST & Blast Radius:** Maps Go, Python, and TypeScript/JavaScript symbols, callers, and 3-tier risk hubs.
- **60 Deterministic MCP Tools (47 read-only, 13 mutating):** Native integration with Claude Code, Cursor, Codex, Windsurf, and any MCP client over stdio or Streamable HTTP + OAuth 2.1 (`garuda-mcp --http`).
- **Active Talon Guard & Policy Engine:** Turns `AGENTS.md`, `CLAUDE.md`, Cursor rules, ADRs, and YAML policies into fail-closed `ALLOW / WARN / REVIEW / BLOCK` verdicts with exact file:line self-repair prompts.
- **PR Change Brief (`P0`), Contract Intelligence (`P5`), & OTel Reconciliation (`P7`):** Reverse-AST `services.yaml` entrypoint tracing (`garuda pr-brief`), OpenAPI/Protobuf/GraphQL mismatch & breaking-change detection (`garuda contract`), and static-vs-runtime OpenTelemetry trace verification (`garuda runtime reconcile`).
- **Cryptographic Proof:** Every saved check is sealed in a tamper-evident RFC 6962 Merkle ledger with reproducible build receipts.

Start with [`QUICKSTART.md`](../QUICKSTART.md).

## 2. Garuda Teams (Early Access — Private Repository)

Built on top of released versions of the open-source engine without forking it:

- **Available in Early Access:** GitHub App Check Runs & cross-team PR Change Briefs, OIDC metadata-only ingestion (zero source code leaves CI), `CODEOWNERS` + `services.yaml` routing, `P11` Change History & Rule Trends, `P12` AI Onboarding Briefs / Draft ADRs / PDF Reports, and offline Ed25519 access keys (`glk1.`, see [`docs/ACCESS_KEYS.md`](ACCESS_KEYS.md)).
- **In Development:** Org-wide multi-repo dependency rollups (`P4`), automated **Slack, Microsoft Teams & Outlook** manager alert routing, persistent PR comment history feed, and hosted Connect-by-URL OAuth 2.1 MCP gateways.

## 3. Garuda Harness (In Development — Private Repository)

- **Available in Early Access / Preview:** Change Passports, receipt-bound human approvals, no-code `.github/garuda-harness.yml` role & budget configuration, and the Live Agent Orchestration Studio.
- **In Development:** Parallel Coder / Tester / Reviewer agent execution with live Pause / Redirect / Stop controls and hard dollar, token, and file-scope budget enforcement.

## 4. Garuda Enterprise (Planned)

- Company-wide policy inheritance across hundreds of repositories, SSO/SAML, RBAC, data-retention controls, and auditor compliance exports.

## Questions

- **Will the free engine lose features?** No. Local checks, 60 MCP tools, policies, `garuda contract`, `garuda runtime reconcile`, and local Merkle evidence stay free under Apache-2.0.
- **Where are Teams and Harness developed?** In private repositories that consume released versions of the open-source engine.
- **How do I join early access?** Visit [getgaruda.in](https://getgaruda.in/#talk) or write to `contact@getgaruda.in`.
