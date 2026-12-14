<p align="center">
  <img src="assets/garuda-logo.png" width="120" alt="Garuda logo">
</p>

<h1 align="center">Garuda</h1>

<p align="center">
  <strong>Institutional Software Intelligence, Knowledge &amp; Governance</strong><br>
  <em>Garuda connects software, business logic, infrastructure and engineering knowledge so organizations understand what changes affect and govern humans and AI agents independently of model providers.</em><br>
  <strong>Understand</strong> the full graph &middot; <strong>Anticipate</strong> what changes affect &middot; <strong>Build</strong> with deterministic, zero-token verification and RFC 6962 Merkle receipts.
</p>

<p align="center">
  <a href="https://getgaruda.in"><strong>Website</strong></a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#start">Get started</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#talk">Book a demo</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#faq">FAQ</a> &nbsp;|&nbsp;
  <a href="docs/README.md"><strong>Documentation</strong></a> &nbsp;|&nbsp;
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

## Start here

**Garuda is an institutional software intelligence, knowledge and governance platform.** It maps supported code relationships, finds checkable engineering rules, shows affected code and owners, and verifies proposed changes against evidence. It reports uncertainty rather than pretending to understand every dependency.

- [Download the latest stable Engine](https://github.com/myshra777-ai/garuda/releases/latest) — free and open source.
- [Release history](https://github.com/myshra777-ai/garuda/releases) — all stable releases and earlier prereleases. Read the [v2.0.0 release notes](RELEASE_NOTES.md) for what changed since v1.9.16.
- [Documentation hub](docs/README.md) · [Architecture](docs/ARCHITECTURE.md) · [Quick start](QUICKSTART.md) · [Capabilities by edition](docs/EDITIONS.md) · [Known limitations](docs/LIMITATIONS.md).
- [Research record](docs/benchmarks/RESEARCH_RECORD.md) · [Growth charts](docs/benchmarks/GROWTH.md) · [Garuda progress over time](GARUDA_PROGRESS.md) · [Competitor register](docs/benchmarks/COMPETITOR_REGISTER.md).

## Vision: software that remembers why

Your software. Your rules. Any compatible AI agent. Garuda is building model-independent, code-verified institutional memory, connecting historical decisions to current software evidence. The Knowledge Base is planned, not a released connector product.

[Vision](VISION.md) · [Public roadmap](ROADMAP.md) · [Knowledge Base design](docs/KNOWLEDGE_BASE.md)

## What Garuda does for you

- **Maps supported code relationships.** Across the expanded 30-repository specialist baseline, Garuda recorded 781,355 entities and 1,309,223 relationships, with 90/90 matching normalized graph fingerprints. It reports incomplete analysis where coverage is limited. See the [December engineering update](docs/benchmarks/DECEMBER_2026_UPDATE.md).
- **Shows what a change may affect.** For any symbol: who calls it, everything within three steps, and how risky it is to touch. The riskiest code in the repository is ranked for you.
- **Turns your team's docs into checks.** Garuda reads AGENTS.md, CLAUDE.md, Cursor rules, ADRs and agent skills, pulls out the rules that can be checked against code, and lists detected violations, with file and line.
- **Briefs your AI agent before it edits.** Claude Code, Codex, Cursor and any MCP client get the dependents, blast radius and applicable rules for the code they are about to change, with a targeted brief; historical source-size estimates are not measured live token savings.
- **Checks the change after it is made.** Each edit gets an **ALLOW, WARN, REVIEW or BLOCK** decision. New problems are separated from existing ones, so the agent fixes what it introduced and nothing else.
- **Reports what it could not verify.** Review evidence coverage and the effective verdict under the selected gate mode. Incomplete evidence must not be interpreted as proof of safety.
- **Keeps a record you can trust.** Supported checks record tamper-evident evidence; coverage and provenance describe what was checked.
- **Posts a PR Change Brief with service & owner impact.** Traces modified symbols backwards to HTTP/CLI/service entrypoints via `services.yaml` and `CODEOWNERS`, posts one idempotent PR comment (with optional branded `garuda[bot]` App support), and can fail on BLOCK or REVIEW.
- **Verifies API contracts & live OTel runtime (`P5` & `P7`).** Runs `garuda contract scan|diff` across OpenAPI, Protobuf, and GraphQL specs to catch contractual holes, undocumented endpoints, and ghost dependencies, and `garuda runtime reconcile` to reconcile indexed symbols against supplied OpenTelemetry trace exports.
- **Supports business-logic review.** Compare supplied cross-team metric figures, inspect candidate implementation symbols and contextual weights, surface graph-visible criticality and record human reconciliation. [Data & Logic Audit](docs/DATA_AND_LOGIC_AUDIT_GUIDE.md) explains what is and is not automatically inferred.
- **Preserves decision and execution context.** Local change history, document intelligence and scoped decision contradiction checks underpin the planned self-maintaining Knowledge Base. Teams and Harness commercial controls remain candidates.

## The Garuda Platform: Engine · Teams · Harness · Knowledge Base

![Garuda platform boundaries](assets/garuda-platform-dec11.svg)

| Edition | Availability | What it is for |
|---|---|---|
| **Engine — free, Apache-2.0** | Stable v2.0.0 (15 December 2026) | Local AST graph, blast radius, 60 MCP tools (47 read-only, 13 mutating), Talon, rulebook, contracts, supplied runtime trace reconciliation, local dashboard and receipts, local PR briefs and CI gates |
| **Teams — paid** | Design-partner track; commercial acceptance pending | Organization-level ownership, GitHub App checks, approval and evidence management; AWS Cloud Intelligence in development/early access |
| **Harness — paid** | Development candidate; commercial acceptance pending | Bounded agent execution, role and budget controls, manifests, recovery and Teams coordination |
| **Knowledge Base — separate commercial subscription** | Planned; foundations implemented in Engine, Teams and Harness | Permission-aware, event-driven institutional memory linked to current software evidence; approval-based access |
| **Enterprise — custom, planned** | Not generally available | Scoped organizational access, SSO/SAML, SCIM, RBAC, self-hosted control plane, retention and operational assurance |

Commercial features in a dashboard preview or repository do not imply production readiness. Teams and Harness have recorded laboratory acceptance of selected controls; operational, live-provider and commercial acceptance remain separate. Free Engine features are not moved behind a paid tier.

[Full editions and capabilities](docs/PAID_TIERS_AND_CAPABILITIES.md) · [Contact for design partnerships](https://getgaruda.in/#talk)

## Engineering evidence — December 2026

![Measured engineering progress](assets/garuda-evidence-dec11.svg)

**30 repositories. Eight competing tools. Four comparative languages.** The expanded programme includes 29 external repositories and Garuda itself. These figures were measured on development candidates before v2.0.0. They are regression and research results, not measurements of the v2.0.0 artifact.

| Evidence | Recorded result |
|---|---|
| Research scope | 30 evaluated repositories; eight external tools; 36 selected including six reserved |
| Frozen graph scale | 781,355 entities; 1,309,223 relationships across 30 repository scorecard rows |
| Specialist execution and repeatability | 567 local AGY-5.1 trials; 90/90 matching normalized graph fingerprints |
| Architecture regression | 64/64 known fixtures; F1 83.64% → 100% |
| Standalone knowledge retrieval | 11/35 → 35/35 known gold facts |
| Incremental edit sweep | 30/30 completed; 23/30 below 10 seconds |
| Warm responsiveness | Cached check p95 142.62 ms; Talon pre-edit p95 41.12 ms |
| Cross-client tools | 60/60 MCP tools in each naming profile |

The earlier 12-repository timing and LOC measurements remain in the detailed historical record, not the current headline. The expanded graph totals are sums of one frozen-baseline scorecard row per repository, with 20/30 complete analysis flags. These are scoped maintainer-led results, not universal accuracy or a release guarantee. Historical competitors are not freshly rerun against the repaired candidate. Final matched rematch, unseen corpus and stable artifact acceptance remain planned.

[Full December update and charts](docs/benchmarks/DECEMBER_2026_UPDATE.md) · [Engineering growth](GARUDA_PROGRESS.md) · [Comparative register](docs/benchmarks/COMPETITOR_REGISTER.md) · [Reproduction corpus](docs/benchmarks/phase-eight-engine/README.md) · [Current limitations](docs/LIMITATIONS.md)

<details>
<summary>Earlier 11-repository audit and historical measurements</summary>

### Historical proof: 11 open-source codebases, one laptop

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

</details>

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

Antigravity CLI 1.5.25 was tested on development builds using the opt-in portable naming profile (`GARUDA_MCP_TOOL_NAMING=portable`); the default canonical dotted names remain unchanged. See [progress](GARUDA_PROGRESS.md) for evidence scope.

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

This works directly for clients that run on your computer: Claude Code, Cursor, Windsurf, VS Code, Codex CLI and Gemini CLI. Remote clients require a reachable HTTPS endpoint and suitable authentication. The HTTP/OAuth implementation is not evidence of live compatibility with every provider or public multi-user deployment readiness. Use an isolated, scoped test deployment; do not expose a personal development database. Setup for each client: [`docs/MCP_HTTP.md`](docs/MCP_HTTP.md).

Your assistant gets **60 tools** (47 read-only) and **6 skills**: [`pre-edit-governance`](skills/pre-edit-governance/SKILL.md), [`change-impact`](skills/change-impact/SKILL.md), [`post-edit-verification`](skills/post-edit-verification/SKILL.md), [`violation-repair`](skills/violation-repair/SKILL.md), [`architecture-review`](skills/architecture-review/SKILL.md) and [`evidence-verification`](skills/evidence-verification/SKILL.md). Plugins and the URL connection need Garuda installed first.

## Cross-agent continuity: the context is bound to the graph, not to the model

Claude Code can make an edit on Monday. Codex can review it on Tuesday. Cursor can address a BLOCK on Wednesday. Gemini or Antigravity can inspect the next change. Each authorized client can retrieve the same graph-derived facts, applicable rules and recorded evidence for an equivalent repository revision, workspace, policy and build configuration — without importing another model's conversation.

```mermaid
flowchart TD
    A[Claude Code: edit] --> G[Garuda: shared graph and rules]
    B[Codex: review] --> G
    C[Cursor: repair] --> G
    D[Gemini / Antigravity: verify] --> G
    G --> E[Evidence and persisted checkpoints]
    E --> H[Harness: portable run manifests]
    H -. authorized resume .-> B
    H -. authorized resume .-> D
```

The free Engine exposes persisted task/checkpoint operations through `garuda.create_task`, `garuda.handoff` and `garuda.resume` (write authorization required). A handoff transfers task ownership and creates a resumable checkpoint; resume consumes that checkpoint. Harness extends this with portable run manifests and supported CLI adapters. See [MCP API](docs/API.md) and [product editions](docs/EDITIONS.md).

This is model-independent engineering context, not a transfer of hidden model state, chat transcripts or model weights. Context must be refreshed when code or policies change. An agent's reasoning and generated changes can still differ. Cross-provider production recovery and authorization remain acceptance gates; the weekday scenario illustrates the intended workflow, not a completed four-client benchmark.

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

Pure/mixed JavaScript coverage (.js/.mjs/.cjs/.jsx, CommonJS and statically resolvable dynamic imports) was expanded on main in [#190](https://github.com/myshra777-ai/garuda/pull/190); this is not a claim about the older stable binary. Build-context and dynamic-language coverage boundaries are documented in [limitations](docs/LIMITATIONS.md).

- **Go** is analysed with the compiler's own type checker; **Python** and **TypeScript** (including monorepos with workspace packages and path aliases) are supported; **Java** is in beta.
- Calls made through dependency injection, reflection or framework hooks may not appear in a static graph, so some counts are a floor. Runtime traces can be added to close the gap.
- Local hooks advise and can be switched off; the pull-request check is the enforceable gate.
- A receipt proves the recorded evidence was not altered, not that the analysis is complete. Coverage tells you how complete it was.

What was measured, on what and when: [`EVIDENCE.md`](EVIDENCE.md).

## For teams and enterprises

Engine remains free forever under Apache-2.0. Paid Teams and Harness extend it with organization-level coordination and governed execution. Enterprise identity federation, granular access, deployment and support options are planned, not currently contracted capabilities.

Paid pilots are subject to commercial security and recovery acceptance. An offline key unlocking a dashboard does not establish readiness.

[Editions](docs/EDITIONS.md) · [Detailed free / paid / enterprise matrix](docs/PAID_TIERS_AND_CAPABILITIES.md) · [Contact](https://getgaruda.in/#talk)

## What's new

**Merged development updates (11 December):** stronger extraction and graph identity, local document retrieval, incremental indexing, portable MCP integration, governance checks and CI reporting. See the [dated research update](docs/benchmarks/DECEMBER_2026_UPDATE.md) before treating candidate observations as released behavior.

- **Coverage decides**: coverage-aware gates are designed to distinguish incomplete evidence from clean supported checks; review the selected gate mode (`--coverage-gate standard|strict|report`).
- **Connect by URL**: `garuda-mcp --http` serves every tool at `http://127.0.0.1:8096/mcp`, local-only by default and token-protected on any other address.
- **Repeatable results**: matched builds and inputs produced repeatable graphs in the recorded corpus, in Go, Python and TypeScript.
- **PR Change Brief & Reverse AST Service Tracer (`P0.1`–`P0.4`)**: `services.yaml` + `CODEOWNERS` owner mapping, `garuda pr-brief`, `garuda.pr_brief` MCP tool, Change Review service-impact panel, idempotent PR comments in `action.yml`, and optional branded `garuda[bot]` GitHub App token support.
- **Change History (`P11`) & Reports/Briefs (`P12`)**: `garuda history` (`garuda.change_history`) with `git blame` finding attribution, `garuda brief` (`garuda.onboarding_brief`), human-approved `garuda adr draft` (`garuda.draft_adr`), PDF document ingest, and downloadable workspace PDF reports (`GET /api/v1/dashboard/report.pdf`).
- **Garuda Teams & Harness Access Keys**: Offline Ed25519 keys (`garuda license status|activate|remove`) and sidebar Upgrade pages (`docs/ACCESS_KEYS.md`).

Details: [`RELEASE_NOTES.md`](RELEASE_NOTES.md) and [`CHANGELOG.md`](CHANGELOG.md).

## Talk to us

- **Questions and demos:** [getgaruda.in](https://getgaruda.in) or [contact@getgaruda.in](mailto:contact@getgaruda.in)
- **Help using Garuda:** [support@getgaruda.in](mailto:support@getgaruda.in), or [open an issue](https://github.com/myshra777-ai/garuda/issues)
- **Security reports:** see [`SECURITY.md`](SECURITY.md). Please do not open a public issue.

## Learn more

Start at the [documentation hub](docs/README.md) for an overview of the complete public guide.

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
