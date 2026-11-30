<p align="center">
  <img src="assets/garuda-logo.png" width="120" alt="Garuda logo">
</p>

<h1 align="center">Garuda</h1>

<p align="center">
  <strong>Architecture and change control for AI-assisted software.</strong><br>
  AI agents write the diff. Garuda helps your team understand what it affects, evaluate it against your architecture and engineering rules, and govern the change before it merges.
</p>

<p align="center">
  <a href="https://getgaruda.in"><strong>Website</strong></a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#start">Get started</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#talk">Book a demo</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#faq">FAQ</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue.svg" alt="License: Apache 2.0"></a>
  <a href="server.json"><img src="https://img.shields.io/badge/MCP-server-10b981.svg" alt="MCP server"></a>
  <a href=".claude-plugin/plugin.json"><img src="https://img.shields.io/badge/Claude_Code-plugin-d97757.svg" alt="Claude Code plugin"></a>
  <a href=".codex-plugin/plugin.json"><img src="https://img.shields.io/badge/Codex-plugin-4f46e5.svg" alt="Codex plugin"></a>
  <a href="action.yml"><img src="https://img.shields.io/badge/GitHub_Action-PR_gate-0f172a.svg" alt="GitHub Action"></a>
  <a href="https://www.npmjs.com/package/garuda-guard"><img src="https://img.shields.io/npm/v/garuda-guard.svg?label=npm" alt="npm: garuda-guard"></a>
</p>

<p align="center">
  <img src="assets/screenshots/about-garuda.png" alt="The Garuda dashboard: a map of your system, with the guard switched on" width="900">
</p>

---

## Tested across 11 open-source codebases

We ran Garuda across **11 production open-source codebases** in Go, Python and TypeScript on one **8 GB Intel i3 laptop**. The run measured static indexing, dependency mapping, document ingestion and rule evaluation—not production incident prediction or end-to-end merge prevention.

| | |
| :--- | :--- |
| Code indexed | **12.76 million lines**, 351,242 symbols, 938,917 relationships |
| Time | **11 minutes 32 seconds** for all 11 (peak memory about 1.8 GB) |
| Documents read | **486** engineering and agent instruction documents |
| Rules | **31 checkable rules extracted**; rule evaluation findings and follow-up review are described separately in the audit |
| Context reduction | **36× to 278× less** estimated context to read for selected high-impact symbols (methodology and limitations in the audit) |
| Manual-effort model | Approximately **6,531 engineer-hours** under the report's assumptions; an illustrative estimate, not measured savings |
| Recount | 36 of 42 figures exact; remaining six within 1% or explained |

Read the case study: [`docs/case-studies/OPEN_SOURCE_AUDIT_2026.md`](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md). Want the same report on your code? [contact@getgaruda.in](mailto:contact@getgaruda.in)

---

## Why Garuda

AI agents can make changes faster than teams can reliably reconstruct their consequences.

- **Dependencies are hard to see at edit time.** A small change can reach components, interfaces or services far beyond the file being edited.
- **Engineering constraints are scattered.** Architecture decisions, invariants and agent instructions often live across code, documentation and institutional knowledge.
- **Review needs evidence.** Teams need to distinguish new violations from existing baseline issues and understand what the analysis could not resolve.

## How it works

1. **Understand.** Garuda builds a code and dependency model, ingests engineering documentation and surfaces applicable constraints.
2. **Brief.** Before an edit, agent integrations can request dependency, impact and rule context for the code being changed.
3. **Evaluate.** After the edit, diff-scoped checks evaluate the proposed change against applicable policies and the existing baseline, and return an **ALLOW, WARN, REVIEW or BLOCK** outcome with guidance.
4. **Govern.** Local hooks and pull-request workflows can enforce configured decisions and preserve tamper-evident records of checks.

Evidence coverage is reported by the analysis. A decision should not be interpreted as proof of correctness or complete runtime behavior; static analysis has limits, and incomplete coverage matters.

## What's new

- **Evidence coverage.** `garuda check --json` reports how many changed files were analysed, which were not and why, and a `COMPLETE`, `PARTIAL` or `INCONCLUSIVE` verdict. The terminal shows it as a `Coverage:` line.
- **What a change can affect.** `garuda check --json` lists the affected code, most severe first, with file paths, so tools can tell which team owns it.
- **Safer installs.** The database schema ships inside the binary, and Garuda never runs a repository's own `migrations/` folder against its database.
- **Accuracy fixes.** Same change, same receipt every time; plain-text and DOCX documents read properly; fewer false rule matches.

Details: [`RELEASE_NOTES.md`](RELEASE_NOTES.md) and [`CHANGELOG.md`](CHANGELOG.md).

## Where Garuda fits

Garuda complements—not replaces—architecture tests, linters, static analyzers and AI code review. Its focus is connecting codebase context, documented constraints, diff-scoped evaluation, agent workflows and enforceable decisions.

| Existing approach | Garuda's focus |
| :--- | :--- |
| Architecture tests | Change-time context and evaluation against the codebase's relationships and documented constraints |
| Static analysis | Diff-scoped evaluation and separation of existing baseline findings from newly introduced issues, where supported |
| AI code review | Deterministic policy outcomes, coverage signals and enforcement hooks alongside model-based review |
| Dependency visualization | Context delivered into agent workflows and change governance |

Tools differ in their capabilities; this is a workflow distinction, not a claim that other tools cannot enforce rules or analyze dependencies.

## Quick start

**Try it in one minute, no database:**

```bash
npx garuda-guard demo        # needs Node 18 or newer
```

**Install** (starts a local database and the dashboard, then prints your login):

```bash
# macOS and Linux
curl -fsSL https://raw.githubusercontent.com/myshra777-ai/garuda/main/install.sh | bash

# Windows (PowerShell)
Set-ExecutionPolicy Bypass -Scope Process -Force; irm https://raw.githubusercontent.com/myshra777-ai/garuda/main/install.ps1 | iex
```

Prefer to read it first? `git clone` this repository and run `./setup.sh` (or `setup.ps1`). Want your assistant to do it? [Copy the setup prompt](docs/INSTALL_WITH_AI.md).

**Point it at your project:**

```bash
garuda init . --wizard          # five short questions; also connects Claude Code, Claude Desktop and Cursor
garuda rulebook generate        # drafts rules from your code and docs for you to approve
garuda check . --diff HEAD      # checks what you just changed
```

Then open the dashboard at **http://localhost:8080/login**. If anything looks off, run `garuda doctor`.

The full walkthrough, with the dashboard tour, ready-made rule templates and importing rules from ArchUnit or Dependency-Cruiser, is in [`QUICKSTART.md`](QUICKSTART.md).

## Use it with your AI assistant

| Tool | How |
| :--- | :--- |
| **Claude Code** | `/plugin marketplace add myshra777-ai/garuda` then `/plugin install garuda@garuda` |
| **OpenAI Codex** | `codex plugin marketplace add myshra777-ai/garuda` |
| **Cursor** | `garuda init` writes the MCP settings into your project |
| **Any MCP client** | Run `garuda-mcp` over stdio ([example config](.mcp.json)) |
| **Any client that adds a server by URL** | Run `garuda-mcp --http` and add `http://127.0.0.1:8096/mcp` ([guide](docs/MCP_HTTP.md)) |

Your assistant gets **54 tools** (41 read-only) and **6 skills**: [`pre-edit-governance`](skills/pre-edit-governance/SKILL.md), [`change-impact`](skills/change-impact/SKILL.md), [`post-edit-verification`](skills/post-edit-verification/SKILL.md), [`violation-repair`](skills/violation-repair/SKILL.md), [`architecture-review`](skills/architecture-review/SKILL.md) and [`evidence-verification`](skills/evidence-verification/SKILL.md). The plugins need the `garuda-mcp` program and the local database, so install first.

## Gate pull requests

Add the [GitHub Action](action.yml), or copy the ready-made workflow [`.github/workflows/garuda-gate.yml`](.github/workflows/garuda-gate.yml), to run Garuda against pull-request changes. Configured **BLOCK** decisions can fail the check; make the workflow a **required status check** in repository settings to make it part of merge protection.

For machine-readable coverage and impact output, `garuda check --diff <base>...HEAD --json` returns the verdict, [evidence coverage](docs/CLI_DECISION_GUIDE.md#evidence-coverage-diff-mode) and affected code. The composite Action's job summary and coverage-aware fail-closed behavior are areas to verify and improve; do not assume the PR gate treats every incomplete-coverage state as blocking unless configured and confirmed.

## Languages and limits

- **Go** is analysed with the compiler's own type checker. **Python and TypeScript** are supported, and **Java** is in beta: it is indexed and searchable, but Java changes are not yet counted as analysed in evidence coverage.
- **Local controls are bypassable.** An assistant can ignore advice and local hooks can be switched off. A required pull-request status check can add a repository-level merge gate, subject to the workflow and branch-protection configuration.
- **Static analysis has limits.** Dynamic runtime behavior, reflection and framework-driven relationships may not be fully represented.
- **A receipt proves integrity of the recorded evidence,** not that the analysis is complete or semantically correct.

See [`EVIDENCE.md`](EVIDENCE.md) for what was measured, on what, and when.

## For teams and enterprises

The engine in this repository is free and open source under Apache 2.0, and stays that way. Everything above runs on your machine and in your own CI.

| | Who it is for | What you get |
| :--- | :--- | :--- |
| **Garuda engine** (free) | Individual developers and teams starting out | Every feature in this repository: checks before and after each edit, your rules, coverage, receipts, the MCP tools, skills, the GitHub Action and the local dashboard |
| **Garuda Teams** (early access) | Engineering teams sharing code across repositories | A GitHub App that posts a change brief on every pull request, tells the teams whose code a change can break, and keeps a record of every check. Your code stays in your CI; only metadata is sent |
| **Garuda Enterprise** (planned) | Large or regulated organisations | Company-wide rules, approval records for audits, single sign-on and self-hosting |

**Garuda Harness**, for running AI coding agents under these same rules, is in development.

Early teams join Garuda Teams free as design partners: [become a design partner](https://getgaruda.in/#teams). More in [`docs/EDITIONS.md`](docs/EDITIONS.md) and [`docs/PRICING_PLAN.md`](docs/PRICING_PLAN.md).

## Talk to us

- **Questions and demos:** [getgaruda.in](https://getgaruda.in) or [contact@getgaruda.in](mailto:contact@getgaruda.in)
- **Help using Garuda:** [support@getgaruda.in](mailto:support@getgaruda.in), or [open an issue](https://github.com/myshra777-ai/garuda/issues)
- **Security reports:** see [`SECURITY.md`](SECURITY.md). Please do not open a public issue.

## Learn more

- [`QUICKSTART.md`](QUICKSTART.md): the full walkthrough
- [`docs/case-studies/OPEN_SOURCE_AUDIT_2026.md`](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md): 11 open-source codebases audited on one laptop
- [`docs/WHY_GARUDA.md`](docs/WHY_GARUDA.md): the business case in two minutes, for engineering leaders
- [`docs/EDITIONS.md`](docs/EDITIONS.md): the free engine, Garuda Teams and Enterprise, side by side
- [`docs/TALON.md`](docs/TALON.md): how the before-and-after check works
- [`docs/DASHBOARD_WALKTHROUGH.md`](docs/DASHBOARD_WALKTHROUGH.md): every dashboard page
- [`docs/DATA_AND_LOGIC_AUDIT_GUIDE.md`](docs/DATA_AND_LOGIC_AUDIT_GUIDE.md): checks for numbers that disagree
- [`INSTALL.md`](INSTALL.md) · [`docs/API.md`](docs/API.md) · [`SECURITY.md`](SECURITY.md) · [`CONTRIBUTING.md`](CONTRIBUTING.md) · [`docs/adr/`](docs/adr/)

<p align="center">Released under the <a href="LICENSE">Apache 2.0 License</a>.</p>
