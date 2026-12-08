<p align="center">
  <img src="assets/garuda-logo.png" width="120" alt="Garuda logo">
</p>

<h1 align="center">Garuda</h1>

<p align="center">
  <strong>Software Intelligence &amp; Change Control</strong><br>
  <em>Garuda connects code, cloud and engineering knowledge so teams and AI agents understand what changes affect and verify changes against approved rules.</em><br>
  <strong>Understand</strong> the full graph &middot; <strong>Anticipate</strong> what changes affect &middot; <strong>Build</strong> with deterministic, zero-token verification and RFC 6962 Merkle receipts.
</p>

<p align="center">
  <a href="https://getgaruda.in"><strong>Website</strong></a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#start">Get started</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#talk">Book a demo</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#faq">FAQ</a> &nbsp;|&nbsp;
  <a href="docs/USE_CASES_AND_EDGE_CASES.md">Use cases &amp; edge cases</a> &nbsp;|&nbsp;
  <a href="docs/LIMITATIONS.md">Limitations</a> &nbsp;|&nbsp;
  <a href="docs/RELEASE_HISTORY.md">Releases</a>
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

## Vision: software that remembers why

Garuda is building model-independent, code-verified institutional memory: connect historical requirements and decisions to current code, policies and runtime evidence, then help teams decide what to build, revive or retire. The planned Knowledge Base belongs in Teams and Harness; the open-source Engine remains the verification foundation. It is not a released connector product.

[Vision](VISION.md) · [Public roadmap](ROADMAP.md) · [Knowledge Base design](docs/KNOWLEDGE_BASE.md)

## What Garuda does for you

- **Maps the whole codebase in minutes.** Supported functions, types, classes and statically resolved calls and type uses across packages and services. In the reported December Run 4, 13.4 million lines across 12 production codebases were indexed in 4 min 10 s (36/36 normalized graph fingerprints repeated, six completed cross-machine comparisons matched, 0 LLM tokens for deterministic indexing).
- **Shows what a change breaks.** For any symbol: who calls it, everything within three steps, and how risky it is to touch. The riskiest code in the repository is ranked for you.
- **Turns your team's docs into checks.** Garuda reads AGENTS.md, CLAUDE.md, Cursor rules, ADRs and agent skills, pulls out the rules that can be checked against code, and lists every place the code breaks them, with file and line.
- **Briefs your AI agent before it edits.** Claude Code, Codex, Cursor and any MCP client get the dependents, blast radius and applicable rules for the code they are about to change, in about 2,500 tokens instead of hundreds of thousands.
- **Checks the change after it is made.** Each edit gets an **ALLOW, WARN, REVIEW or BLOCK** decision. New problems are separated from existing ones, so the agent fixes what it introduced and nothing else.
- **Reports what it could not verify.** Every check reports its evidence coverage. If changed code could not be analysed, an ALLOW becomes REVIEW, and strict mode blocks a change Garuda could not evaluate at all.
- **Keeps a record you can trust.** Every check produces a tamper-evident receipt, so a reviewer knows what was checked, by which build, and what was not.
- **Posts a PR Change Brief with service & owner impact.** Traces modified symbols backwards to HTTP/CLI/service entrypoints via `services.yaml` and `CODEOWNERS`, posts one idempotent PR comment (with optional branded `garuda[bot]` App support), and can fail on BLOCK or REVIEW.
- **Verifies API contracts & live OTel runtime (`P5` & `P7`).** Runs `garuda contract scan|diff` across OpenAPI, Protobuf, and GraphQL specs to catch contractual holes, undocumented endpoints, and ghost dependencies, and `garuda runtime reconcile` to verify exported handlers against live OpenTelemetry traces.

## The Garuda Platform: Engine · Teams · Harness

**Your software. Your rules. Any compatible AI agent.** Garuda provides software intelligence and change control independently of the model provider. Cloud Intelligence is an AWS-focused capability within Teams. Configured AI providers have their own data-handling boundaries.

Garuda is a **Deterministic Software Governance** platform spanning all three domains of software engineering—code-heavy repositories, cloud-heavy architectures, and agentic execution—built around one open-source engine and two commercial control-plane layers. We keep what is available today distinct from what is in early access or development:

| Product | Status | Responsibility | Where it runs |
| :--- | :--- | :--- | :--- |
| **Garuda Engine** (Apache-2.0, this repo) | **Available Today** | Understand every system & govern every change: AST graph, blast radius, **60 MCP tools** (47 read-only, 13 mutating), Talon active guard, `pr-brief` + `services.yaml`, `P5` Contract Intelligence (`garuda contract`), `P7` OTel Reconciliation (`garuda runtime reconcile`), `P11` Change History, `P12` Briefs/Draft ADRs/PDF reports, MCP HTTP + OAuth 2.1, RFC 6962 Merkle ledger. | Your machine & CI (Garuda Engine does not upload source) |
| **Garuda Teams** (Private) | **Early Access** | Coordinate teams, ownership & approvals: GitHub App Check Runs & cross-team PR briefs, OIDC metadata-only ingest, offline Ed25519 access keys (`glk1.`). *In development*: org-wide multi-repo rollups, Slack/MS Teams/Outlook manager alerts, hosted Connect-by-URL MCP gateway. | Metadata-only control plane (never clones your code) |
| **Garuda Harness** (Private) | **In Development** | Orchestrate every agent under your rules: Change Passports, receipt-bound human approvals, no-code `.github/garuda-harness.yml` role/budget setup, Live Orchestration Studio, and parallel agent execution with hard spend/scope caps. | Your CI runners / private control plane |

## December 2026 benchmark — 12 frozen production repositories

![December benchmark results, including unresolved governance parity](assets/december-2026-benchmark.svg)

**Reported results as of 8 December 2026:** 13.4M LOC, 1,014,304 graph edges (Run 4), 36/36 repeatable graph builds and 130/130 labeled violations in both Codex verification phases. Reconstructed architecture verdicts improved from 4/12 to 12/12 in corrected laboratory builds; historical broader governance parity remains unresolved (3/12). Corrected laboratory builds are not released. No overall competitor ranking is claimed.

**Frozen corpus:** OpenMeter, Medusa, dlt, Formance Ledger, BLNK, Polar, Lightdash, Hatchet, Saleor, Trigger.dev, Medplum and Garuda.

[Corpus commit prefixes, metrics, comparison scope and limitations](docs/benchmarks/DECEMBER_2026.md) · [CSV results](docs/benchmarks/december-2026-results.csv)

## Historical proof: 11 open-source codebases, one laptop

We pointed Garuda at 11 production open-source codebases in Go, Python and TypeScript, with no configuration and no help from the maintainers, on one Intel i3 laptop with 8 GB of RAM.

| | |
| :--- | :--- |
| Code mapped | **12.76 million lines**, **351,242** symbols, **938,926** calls and type uses |
| Time | **11 minutes 32 seconds** for all eleven, peak memory about 1.8 GB |
| Team documents read | **486** AGENTS.md, CLAUDE.md, ADR, Cursor-rule and agent-skill files |
| Written rules checked | **31** extracted; **4 broken** in production code, every one with file and line evidence |
| Risk ranked | **60 critical and 98 high-risk** hubs among each codebase's top 15 |
| Context for an AI agent | An estimated **36× to 278× less** source to read before editing a top hub (~2,500 tokens instead of up to ~694,000), measured as file size, not as live agent token use |
| Accuracy | 42 figures re-counted with independent tools: 36 exact, the rest within 1% or explained |

A historical manual-effort estimate was approximately 6,500 engineer-hours; this was not a measured labor comparison. Read the [case study](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md), or get the same report on your code: [contact@getgaruda.in](mailto:contact@getgaruda.in).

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

Then open the dashboard at **http://localhost:8080/login**. If anything looks off, run `garuda doctor`. The full walkthrough, with rule templates and importing rules from ArchUnit, Dependency-Cruiser or Import Linter, is in [`QUICKSTART.md`](QUICKSTART.md).

## Connect your AI assistant

Add Garuda as a plugin, as a local command, or by URL.

| Tool | How |
| :--- | :--- |
| **Claude Code** | `/plugin marketplace add myshra777-ai/garuda` then `/plugin install garuda@garuda` |
| **OpenAI Codex** | `codex plugin marketplace add myshra777-ai/garuda` |
| **Cursor** | `garuda init` writes the MCP settings into your project |
| **Any MCP client, by command** | Run `garuda-mcp` over stdio ([example config](.mcp.json)) |
| **Any MCP client, by URL** | Run `garuda-mcp --http` and add **`http://127.0.0.1:8096/mcp`** |

**Connect by URL.** Clients that add an MCP server by URL connect to `garuda-mcp --http`:

```bash
garuda-mcp --http                                    # local only, at http://127.0.0.1:8096/mcp
claude mcp add --transport http garuda http://127.0.0.1:8096/mcp
```

This works directly for clients that run on your computer: Claude Code, Cursor, Windsurf, VS Code, Codex CLI and Gemini CLI. Cloud services and web apps (Devin, claude.ai, ChatGPT, the Gemini app) connect through a tunnel: give Devin a workspace key (`garuda-mcp keys create`), and web apps sign in with Garuda's built-in OAuth, approving one workspace per app. Tools only read and write inside your workspace and the folders you allow. Setup for each client: [`docs/MCP_HTTP.md`](docs/MCP_HTTP.md).

Your assistant gets **60 tools** (47 read-only) and **6 skills**: [`pre-edit-governance`](skills/pre-edit-governance/SKILL.md), [`change-impact`](skills/change-impact/SKILL.md), [`post-edit-verification`](skills/post-edit-verification/SKILL.md), [`violation-repair`](skills/violation-repair/SKILL.md), [`architecture-review`](skills/architecture-review/SKILL.md) and [`evidence-verification`](skills/evidence-verification/SKILL.md). Plugins and the URL connection need Garuda installed first.

## How it works

1. **Understand.** Garuda indexes the code, ranks the riskiest symbols, and reads the team's documents to find the rules that apply.
2. **Brief.** Before an edit, the agent asks Garuda what the code it is about to change affects and which rules govern it.
3. **Check.** After the edit, Garuda checks only what changed against your rules and the existing baseline and returns ALLOW, WARN, REVIEW or BLOCK, with what to fix. Anything it could not analyse lowers the decision instead of passing silently.
4. **Record and gate.** Local hooks and the pull-request check enforce the decision, and every check leaves a receipt.

## The dashboard

A local web dashboard over the same data, at `http://localhost:8080`:

- **Overview**: size, languages, the riskiest code and anything that needs attention
- **Architecture map**: the dependency graph by symbol, package or repository, focused on what you pick
- **Docs & Rules**: every document read, the rules taken from it, and where the code holds or breaks each one
- **Talon & Risk**: the risk leaderboard and blast radius of every hub, and the state of agent guardrails
- **Change review**: a proposed change checked against architecture and rules, with impacted services, reverse call paths to entrypoints, and owners (`GET /api/v1/dashboard/pr-brief`)
- **Evidence, agents and decisions**: receipts, connected AI clients, and the history of decisions

A tour of every page: [`docs/DASHBOARD_WALKTHROUGH.md`](docs/DASHBOARD_WALKTHROUGH.md).

## Gate pull requests

Add the [GitHub Action](action.yml), or copy [`.github/workflows/garuda-gate.yml`](.github/workflows/garuda-gate.yml). With `fail-on-block` (on by default), a pull request that introduces a BLOCK violation fails the check; add `fail-on-review: true` to also stop changes that need review, and `coverage-gate: strict` to block a change Garuda could not evaluate. Make it a **required status check** to block the merge. `garuda check --diff <base>...HEAD --json` gives the same verdict, [evidence coverage](docs/CLI_DECISION_GUIDE.md#evidence-coverage-diff-mode) and affected code for any other CI.

## Where Garuda fits

Garuda works alongside architecture tests, linters, static analysers and AI code review, and connects what they leave apart: the code's real dependencies, the rules the team wrote down, and the moment an agent makes a change.

| You already have | Garuda adds |
| :--- | :--- |
| Architecture tests | Rules taken from the docs you already have, checked at the moment of each change |
| Static analysis | Only what a change introduces, kept apart from the existing backlog |
| AI code review | A deterministic, repeatable decision with a receipt, next to the model's opinion |
| Dependency graphs | The graph delivered to the AI agent before it edits, not only to a person afterwards |

## Languages and limits

- **Go** is analysed with the compiler's own type checker; **Python** and **TypeScript** (including monorepos with workspace packages and path aliases) are supported; **Java** is in beta.
- Calls made through dependency injection, reflection or framework hooks may not appear in a static graph, so some counts are a floor. Runtime traces can be added to close the gap.
- Local hooks advise and can be switched off; the pull-request check is the enforceable gate.
- A receipt proves the recorded evidence was not altered, not that the analysis is complete. Coverage tells you how complete it was.

What was measured, on what and when: [`EVIDENCE.md`](EVIDENCE.md).

## For teams and enterprises

The engine in this repository is free and open source under Apache 2.0, and stays that way. Everything above runs on your machine and in your own CI.

| | Who it is for | What you get |
| :--- | :--- | :--- |
| **Garuda engine** (free) | Individual developers and teams starting out | Everything in this repository: briefs and checks for every edit, your rules, coverage, receipts, the MCP tools and URL connection, skills, the GitHub Action and the dashboard |
| **Garuda Teams** (early access) | Engineering teams sharing code across repositories | A change brief on every pull request, the teams whose code a change can break, and a record of every check. Your code stays in your CI |
| **Garuda Enterprise** (planned) | Large or regulated organisations | Company-wide rules, approval records for audits, single sign-on and self-hosting |

**Garuda Harness**, for running AI coding agents and agent teams under the same rules, is in development.

Contact us for current design-partner and pilot terms: [become a design partner](https://getgaruda.in/#teams). More in [Editions](docs/EDITIONS.md) · [Paid Tiers & Capabilities](docs/PAID_TIERS_AND_CAPABILITIES.md).

## What's new

- **Coverage decides**: a change Garuda could not fully analyse is no longer passed as ALLOW, in the CLI, hooks, MCP and the GitHub Action alike (`--coverage-gate standard|strict|report`).
- **Connect by URL**: `garuda-mcp --http` serves every tool at `http://127.0.0.1:8096/mcp`, local-only by default and token-protected on any other address.
- **Repeatable results**: the same commit gives the same graph on every run, in Go, Python and TypeScript.
- **PR Change Brief & Reverse AST Service Tracer (`P0.1`–`P0.4`)**: `services.yaml` + `CODEOWNERS` owner mapping, `garuda pr-brief`, `garuda.pr_brief` MCP tool, Change Review service-impact panel, idempotent PR comments in `action.yml`, and optional branded `garuda[bot]` GitHub App token support.
- **Change History (`P11`) & Reports/Briefs (`P12`)**: `garuda history` (`garuda.change_history`) with `git blame` finding attribution, `garuda brief` (`garuda.onboarding_brief`), human-approved `garuda adr draft` (`garuda.draft_adr`), PDF document ingest, and downloadable workspace PDF reports (`GET /api/v1/dashboard/report.pdf`).
- **Garuda Teams & Harness Access Keys**: Offline Ed25519 keys (`garuda license status|activate|remove`) and sidebar Upgrade pages (`docs/ACCESS_KEYS.md`).

Details: [`RELEASE_NOTES.md`](RELEASE_NOTES.md) and [`CHANGELOG.md`](CHANGELOG.md).

## Talk to us

- **Questions and demos:** [getgaruda.in](https://getgaruda.in) or [contact@getgaruda.in](mailto:contact@getgaruda.in)
- **Help using Garuda:** [support@getgaruda.in](mailto:support@getgaruda.in), or [open an issue](https://github.com/myshra777-ai/garuda/issues)
- **Security reports:** see [`SECURITY.md`](SECURITY.md). Please do not open a public issue.

## Learn more

- [`QUICKSTART.md`](QUICKSTART.md): the full walkthrough
- [`docs/case-studies/OPEN_SOURCE_AUDIT_2026.md`](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md): 11 open-source codebases audited on one laptop
- [`docs/MCP_HTTP.md`](docs/MCP_HTTP.md): connect any AI client by URL
- [`docs/WHY_GARUDA.md`](docs/WHY_GARUDA.md): the business case in two minutes, for engineering leaders
- [`docs/EDITIONS.md`](docs/EDITIONS.md): the free engine, Garuda Teams and Enterprise, side by side
- [`docs/ACCESS_KEYS.md`](docs/ACCESS_KEYS.md): offline Ed25519 access keys for Garuda Teams and Harness
- [`docs/GITHUB_APP_SETUP.md`](docs/GITHUB_APP_SETUP.md): post PR Change Briefs as your branded `garuda[bot]` GitHub App
- [`docs/TALON.md`](docs/TALON.md): the before-and-after check
- [`docs/DASHBOARD_WALKTHROUGH.md`](docs/DASHBOARD_WALKTHROUGH.md): every dashboard page
- [`docs/DATA_AND_LOGIC_AUDIT_GUIDE.md`](docs/DATA_AND_LOGIC_AUDIT_GUIDE.md): checks for numbers that disagree
- [`INSTALL.md`](INSTALL.md) · [`docs/API.md`](docs/API.md) · [`SECURITY.md`](SECURITY.md) · [`CONTRIBUTING.md`](CONTRIBUTING.md) · [`docs/adr/`](docs/adr/)

<p align="center">Released under the <a href="LICENSE">Apache 2.0 License</a>.</p>
