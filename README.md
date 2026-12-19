<p align="center">
  <img src="assets/garuda-logo.png" width="120" alt="Garuda logo">
</p>

<h1 align="center">Garuda</h1>

<p align="center">
  <strong>Don’t guess. Verify the code you and your AI write.</strong><br>
  See what might break. Check the change against your rules. Show your reviewer the evidence.<br>
  <strong>Deterministic checks. A tamper-evident audit trail.</strong>
</p>

<p align="center">
  <strong>Change your model. Keep your knowledge.</strong><br><br>
  <img src="assets/garuda-vision.gif" width="290" alt="Garuda’s vision is a continuous loop. Build, verify, remember what worked and resume with the model you choose.">
</p>

<p align="center">
  <a href="https://getgaruda.in"><strong>Website</strong></a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#start">Get started</a> &nbsp;|&nbsp;
  <a href="https://getgaruda.in/#talk">Book a demo</a> &nbsp;|&nbsp;
  <a href="#custom-software">Request custom software</a> &nbsp;|&nbsp;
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

## Software intelligence you can use before you merge

![Code → Cloud → LLM → Your dashboard. Find dependencies, add runtime traces, brief your AI and review the evidence.](assets/garuda-intelligence-flow.gif)

**You changed one function. Which requests could it affect?** Trace the callers in your code, add traces from your cloud environment to see which paths actually ran, then ask your AI to explain the impact. Open [your dashboard](docs/DASHBOARD_WALKTHROUGH.md) to review the evidence and see what still needs a test.

Cloud traces and AI are optional. You can check code locally without either.

## Start here

**Your AI says the refactor is safe. What can you verify?** Suppose it changed a payment handler to write directly to the database. If your team has enabled a rule against that shortcut, Garuda can point to the offending line. Fix it, rerun the check and see whether the violation is gone.

| Ask Garuda | What you get |
|---|---|
| What calls this function? | A list of callers Garuda found, so you know where to look for side effects. |
| Did this change break a rule? | New violations separated from existing ones, with source locations and gaps in coverage. |
| Can another assistant pick this up? | A compatible assistant can retrieve saved context and recorded decisions from the same workspace. |
| What can I show a reviewer? | A change brief and, for supported saved checks, a cryptographic receipt that lets reviewers detect changes to the recorded evidence. |

With the same Engine version, inputs, rules and configuration, deterministic checks give the same verdict. A receipt covers what Garuda recorded. Keep running your tests and review anything Garuda couldn't check.

[Try the sample](#quick-start) · [Check your own project](QUICKSTART.md) · [Explore use cases](docs/USE_CASES_AND_EDGE_CASES.md)

## Quick start

> [!TIP]
> **Would you merge an AI edit that bypasses the payment repository?** [Download the standalone walkthrough](https://raw.githubusercontent.com/myshra777-ai/garuda/main/packaging/npm/lib/demo.html) and open the saved HTML in a browser. Compare routes, repair the sample and hand it off to a simulated reviewer. No API key or database required.

**From a source checkout** (Node 18+):

```bash
node packaging/npm/bin/garuda.js demo --offline
```

The npm launcher in this branch opens the tour with `npx garuda-guard demo` once published. Version 2.1.0 still shows the terminal example. [See demo modes and what each check proves](QUICKSTART.md#try-the-payment-demo).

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

<p align="center">
  <img src="assets/screenshots/about-garuda.png" alt="The Garuda dashboard: a map of your system, with the guard switched on" width="900">
</p>

---

## Vision: software that remembers why

**Change your model. Keep your knowledge.**

Imagine closing one assistant on Friday and opening another on Monday. Its first question is *“Did the retry fix pass the test that failed on Friday?”* You skip the recap and get back to work.

**Today**, compatible assistants can use [saved context and recorded evidence](#cross-agent-continuity-the-context-is-bound-to-the-graph-not-to-the-model) in the same workspace.

**Our goal** is for any LLM you choose to pick up exactly where the last one stopped. Reuse a scan while its inputs are still valid. Recheck what changed. Remember which fixes failed and why, so the next assistant can avoid the same mistake.

Your team earned that knowledge. It should belong to you, wherever you take your work. The broader Knowledge Base is planned.

[Vision](VISION.md) · [Public roadmap](ROADMAP.md) · [Knowledge Base design](docs/KNOWLEDGE_BASE.md)

## What Garuda does for you

- **Maps supported code relationships.** Explore symbols, dependencies, callers and architectural relationships with source-backed evidence and explicit coverage.
- **Shows what a change may affect.** For indexed symbols: graph-visible callers, dependencies, transitive impact and criticality. The riskiest code in the repository is ranked for you.
- **Turns your team's docs into checks.** Garuda reads AGENTS.md, CLAUDE.md, Cursor rules, ADRs and agent skills, pulls out the rules that can be checked against code, and lists detected violations, with file and line.
- **Briefs your AI agent before it edits.** Claude Code, Codex, Cursor and any MCP client get the dependents, blast radius and applicable rules for the code they are about to change, with a targeted brief; the Engine's deterministic checks do not require model tokens.
- **Checks the change after it is made.** Supported verification workflows return an **ALLOW, WARN, REVIEW or BLOCK** decision. New problems are separated from existing ones, so the agent fixes what it introduced and nothing else.
- **Reports what it could not verify.** Review evidence coverage and the effective verdict under the selected gate mode. Incomplete evidence must not be interpreted as proof of safety.
- **Keeps a record you can trust.** Supported checks record tamper-evident evidence; coverage and provenance describe what was checked.
- **Posts a PR Change Brief with service & owner impact.** Traces modified symbols backwards to HTTP/CLI/service entrypoints via `services.yaml` and `CODEOWNERS`, posts one idempotent PR comment (with optional branded `garuda[bot]` App support), and can fail on BLOCK or REVIEW.
- **Verifies API contracts & live OTel runtime (`P5` & `P7`).** Runs `garuda contract scan|diff` across OpenAPI, Protobuf, and GraphQL specs to catch contractual holes, undocumented endpoints, and ghost dependencies, and `garuda runtime reconcile` to reconcile indexed symbols against supplied OpenTelemetry trace exports.
- **Supports business-logic review.** Compare supplied cross-team metric figures, inspect candidate implementation symbols and contextual weights, surface graph-visible criticality and record human reconciliation. [Data & Logic Audit](docs/DATA_AND_LOGIC_AUDIT_GUIDE.md) explains what is and is not automatically inferred.
- **Preserves decision and execution context.** Local change history, document intelligence and scoped decision contradiction checks underpin the planned self-maintaining Knowledge Base. Teams and Harness commercial controls remain candidates.

## When to use Garuda

| Situation | What to do |
|---|---|
| Joining an unfamiliar project | Explore architecture, major components and critical paths |
| Before changing shared code | Inspect callers, blast radius and applicable rules |
| Reviewing an AI-generated diff | Verify net-new violations and evidence coverage |
| Reconciling business metrics | Trace supplied figures to candidate implementation logic and decisions |
| Revisiting engineering decisions | Retrieve relevant ADR claims and check current evidence |
| Preparing a pull request | Generate a change brief, affected services and ownership |

## The Garuda Platform: Engine · Teams · Harness · Knowledge Base

![The open-source Engine checks changes. Teams handles approvals, Harness guides agents and the planned Knowledge Base preserves decisions.](assets/garuda-platform.gif)

| Edition | Availability | What it is for |
|---|---|---|
| **Engine — free, Apache-2.0** | Stable v2.1.0 (16 December 2026) | Local AST graph, blast radius, 60 MCP tools (47 read-only, 13 mutating), Talon, rulebook, contracts, supplied runtime trace reconciliation, local dashboard and receipts, local PR briefs and CI gates |
| **Teams — paid** | Design-partner track; commercial acceptance pending | Organization-level ownership, GitHub App checks, approval and evidence management; AWS Cloud Intelligence in development/early access |
| **Harness — paid** | Development candidate; commercial acceptance pending | Bounded agent execution, role and budget controls, manifests, recovery and Teams coordination |
| **Knowledge Base — separate commercial subscription** | Planned; foundations implemented in Engine, Teams and Harness | Permission-aware, event-driven institutional memory linked to current software evidence; approval-based access |
| **Enterprise — custom, planned** | Not generally available | Scoped organizational access, SSO/SAML, SCIM, RBAC, self-hosted control plane, retention and operational assurance |

Commercial features in a dashboard preview or repository do not imply production readiness. Teams and Harness have recorded laboratory acceptance of selected controls; operational, live-provider and commercial acceptance remain separate. Free Engine features are not moved behind a paid tier.

[Full editions and capabilities](docs/PAID_TIERS_AND_CAPABILITIES.md) · [Contact for design partnerships](https://getgaruda.in/#talk)

## Benchmarks and evidence

**30 repositories evaluated · 8 external tools · 1.30 million recorded graph relationships**

| Metric | Recorded result |
|---|---:|
| Architecture correctness | **100% F1** on 64 known fixtures |
| Standalone knowledge retrieval | **35/35** known gold facts |
| Graph repeatability | **90/90** matching normalized fingerprints |
| Research execution | **567** local deterministic trials |
| Graph scale | **781,355 entities · 1,309,223 relationships** |
| Incremental edits | **30/30** completed; 23 below 10 seconds |
| Warm Talon pre-edit latency (p95) | **41.12 ms** |
| Warm cached check (p95) | **142.62 ms** |
| Model token requirement for supported deterministic checks | **0** |

Comparative research includes Graphify, Semgrep CE, CodeQL, dependency-cruiser, Import Linter, Wingbox, Graph-It-Live and ArchRadar. These are scoped December research measurements, not a fresh head-to-head leaderboard, unseen-corpus results or measurements of the published binary. Complete configurations, denominators, coverage, earlier results and available reproduction artifacts are in the [comparative register](docs/benchmarks/COMPETITOR_REGISTER.md) and [benchmark report](BENCHMARKS.md).

**Engine v2.1.0 release verification:** run in CI by the release check on the release pull request: strict evaluation on six targets in the shipped no-cgo configuration, expected tests for every changed test file, schema upgrade from the previous release, and nine G2 boundary cases. [Results and limits](RELEASE_NOTES.md).

> [!TIP]
> Reproduce the supported experiments rather than relying on a headline score. See the [research protocol](docs/benchmarks/RESEARCH_RECORD.md), [selected metrics and methodology](docs/benchmarks/DECEMBER_2026_UPDATE.md) and [public reproduction corpus](docs/benchmarks/phase-eight-engine/README.md).

## Connect your AI assistant

Antigravity CLI 1.5.25 was tested on development builds using the opt-in portable naming profile (`GARUDA_MCP_TOOL_NAMING=portable`); the default canonical dotted names remain unchanged. See [progress](GARUDA_PROGRESS.md) for evidence scope.

Add Garuda as a plugin, as a local command, or by URL.

For coding agents, `GARUDA_MCP_TOOLSET=core` (or `--toolset core`) advertises 13 tools instead of 60: code-graph lookups, impact, Talon pre/post-edit checks and task handoff. Their schemas are about 2.3k tokens instead of 9.1k. The default stays `full`. `garuda-mcp --schema-costs` lists each tool's schema size.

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

## Ready-to-use prompts

Paste any of these into a connected MCP-capable assistant. Garuda works with compatible models and agents; no specific model is required for deterministic checks.

| Task | Prompt |
|---|---|
| Explore a repository | Use Garuda to explain the architecture, key dependencies, critical symbols and evidence gaps. |
| Plan a change | Identify the target, affected callers and services, applicable policies and ADRs before editing. |
| Verify a change | Review the current diff using Garuda. Separate net-new findings from existing issues and report the effective verdict and coverage. |
| Investigate logic | Trace the supplied metric definitions and figures to implementation candidates; distinguish verified evidence from hypotheses. |
| Prepare a PR | Generate a change brief with impacted services, entrypoints, owners and remaining uncertainty. |
| Continue another agent's task | Recover the authorized checkpoint and verify the current repository, policy and graph context before proceeding. |

> [!TIP]
> You do not need to memorize the tool catalog. Give your assistant the [complete Garuda Prompt Guide](docs/PROMPT_GUIDE.md) to choose and combine workflows. It includes prerequisites, relevant tools, expected outputs and interpretation.

## Cross-agent continuity: the context is bound to the graph, not to the model

Claude Code edits a payment handler. You save a checkpoint in Garuda. Codex can then resume the task and review the change using the same workspace, rules and recorded evidence.

<p align="center">
  <img src="assets/garuda-handoff.gif" width="640" alt="Claude Code edits the code. Garuda saves a checkpoint. An authorized Codex session resumes the task in the shared workspace.">
</p>

The free Engine exposes persisted task/checkpoint operations through `garuda.create_task`, `garuda.handoff` and `garuda.resume` (write authorization required). A handoff transfers task ownership and creates a resumable checkpoint; resume consumes that checkpoint. Harness extends this with portable run manifests and supported CLI adapters. See [MCP API](docs/API.md) and [product editions](docs/EDITIONS.md).

This is model-independent engineering context, not a transfer of hidden model state, chat transcripts or model weights. Context must be refreshed when code or policies change. An agent's reasoning and generated changes can still differ. Cross-provider production recovery and authorization remain acceptance gates; the weekday scenario illustrates the intended workflow, not a completed four-client benchmark.

## How it works

<p align="center">
  <img src="assets/garuda-sketch.gif" width="840" alt="Garuda checks an edit against your code and rules. Trace affected callers, find rule violations and inspect the receipt for a saved check.">
</p>

1. **Understand.** Garuda indexes the code, ranks the riskiest symbols, and reads the team's documents to find the rules that apply.
2. **Brief.** Before an edit, the agent asks Garuda what the code it is about to change affects and which rules govern it.
3. **Check.** After the edit, Garuda checks only what changed against your rules and the existing baseline and returns ALLOW, WARN, REVIEW or BLOCK, with what to fix. Coverage gaps are reported and can raise the effective verdict under the configured gate.
4. **Record and gate.** Local hooks and the pull-request check enforce the decision, and supported persisted checks can leave a receipt.

## Engineering intelligence in your editor

Garuda's native VS Code integration includes Go-symbol hover with caller and dependency context, recorded contradiction diagnostics, Problems-panel navigation, ledger and contradiction views, workspace reanalysis, graph access and status refresh. It uses the same local Engine rather than requiring a model to infer these facts.

[Editor integration guide](docs/IDE_INTEGRATION.md) · [Extension source](vscode-extension/) · [Recorded integration evidence](EVIDENCE.md#vs-code-integration-evidence)

> [!NOTE]
> Native extension packaging and current editor compatibility still need release-specific verification. MCP integration is a separate route for compatible editors.

The [local dashboard](docs/DASHBOARD_WALKTHROUGH.md) provides visual architecture, governance, business logic and evidence exploration. Use whichever interface fits the task: editor, CLI, MCP, dashboard or CI.

## Gate pull requests

Add the [GitHub Action](action.yml), or copy [`.github/workflows/garuda-gate.yml`](.github/workflows/garuda-gate.yml). With `fail-on-block` (on by default), a pull request that introduces a BLOCK violation fails the check; add `fail-on-review: true` to also stop changes that need review, and `coverage-gate: strict` to block a change Garuda could not evaluate. Make it a **required status check** to block the merge. `garuda check --diff <base>...HEAD --json` gives the same verdict, [evidence coverage](docs/CLI_DECISION_GUIDE.md#evidence-coverage-diff-mode) and affected code for any other CI.

### Real pull request evidence

Garuda checks its own development changes. See the [actual Garuda Teams PR Change Brief](https://github.com/myshra777-ai/garuda/pull/219#issuecomment-7704221838) and [CI Quality & Governance Report](https://github.com/myshra777-ai/garuda/pull/219#issuecomment-7704297083) on the release documentation PR.

| Signal from the change brief | Result |
|---|---|
| Verdict | ALLOW |
| Impact | 1 impacted entity, 1 service, 1 reached entrypoint |
| Evidence coverage | COMPLETE |
| Ownership | Mapped owner |
| Merkle anchor | RFC 6962 block #15 |

This is one scoped real PR example, not a guarantee for every change. A partial-coverage check can instead return REVIEW; inspect its gaps rather than assuming ALLOW.

## Common commands

| Command | Purpose |
|---|---|
| `garuda --version` | Confirm installed version |
| `garuda doctor` | Diagnose setup |
| `garuda init . --wizard` | Initialize a workspace |
| `garuda rulebook generate` | Draft a rulebook for review |
| `garuda talon brief PaymentService` | Inspect pre-edit context |
| `garuda check . --diff HEAD` | Evaluate a working-tree diff |
| `garuda pr-brief --diff main...HEAD` | Produce a PR change brief |
| `garuda history` | Explore change history |
| `garuda brief` | Create an onboarding brief |
| `garuda templates list` | Find starter policies |

[CLI decision guide](docs/CLI_DECISION_GUIDE.md) · [Prompt Guide](docs/PROMPT_GUIDE.md)

## Privacy and model independence

The Engine can index and evaluate supported code locally without LLM inference. Connected assistants may receive scoped repository context through MCP and may send that context to their own provider according to their settings. Review client configuration, authorization, tool permissions and hosted service boundaries before connecting sensitive repositories. Garuda receipts attest recorded evidence integrity, not completeness.

## Where Garuda fits

Garuda works alongside architecture tests, linters, static analysers and AI code review, and connects what they leave apart: the code's real dependencies, the rules the team wrote down, and the moment an agent makes a change.

| You already have | Garuda adds |
| :--- | :--- |
| Architecture tests | Rules taken from the docs you already have, checked at the moment of each change |
| Static analysis | Only what a change introduces, kept apart from the existing backlog |
| AI code review | A deterministic, repeatable decision with a receipt, next to the model's opinion |
| Dependency graphs | The graph delivered to the AI agent before it edits, not only to a person afterwards |

## Languages and limits

Engine v2.1.0 supports pure and mixed JavaScript (.js/.mjs/.cjs/.jsx, CommonJS and statically resolvable dynamic imports), Go, Python and TypeScript, and analyses every supported language present in a repository; Java remains beta. See [limitations](docs/LIMITATIONS.md).

- **Go** uses the compiler's type checker; structural analysis varies by language. A workspace covers one repository; unsupported or unresolved inputs are reported as coverage gaps.
- Calls made through dependency injection, reflection or framework hooks may not appear in a static graph, so some counts are a floor. Runtime traces can be added to close the gap.
- Local hooks advise and can be switched off; the pull-request check is the enforceable gate.
- A receipt proves the recorded evidence was not altered, not that the analysis is complete. Coverage tells you how complete it was.

What was measured, on what and when: [`EVIDENCE.md`](EVIDENCE.md).

## For teams and enterprises

Engine remains free forever under Apache-2.0. Paid Teams and Harness extend it with organization-level coordination and governed execution. Enterprise identity federation, granular access, deployment and support options are planned, not currently contracted capabilities.

Paid pilots are subject to commercial security and recovery acceptance. An offline key unlocking a dashboard does not establish readiness.

[Editions](docs/EDITIONS.md) · [Detailed free / paid / enterprise matrix](docs/PAID_TIERS_AND_CAPABILITIES.md) · [Contact](https://getgaruda.in/#talk)

## What's new

**Engine v2.1.0 is published:** every supported language in a repository is analysed into one graph, Talon guards repositories without Go, changed Go test files are reported with their tests, and the release check runs in CI. [Download the stable release](https://github.com/myshra777-ai/garuda/releases/tag/v2.1.0).

- **Coverage decides**: coverage-aware gates are designed to distinguish incomplete evidence from clean supported checks; review the selected gate mode (`--coverage-gate standard|strict|report`).
- **Connect by URL**: `garuda-mcp --http` serves every tool at `http://127.0.0.1:8096/mcp`, local-only by default and token-protected on any other address.
- **Repeatable results**: matched builds and inputs produced repeatable graphs in the recorded corpus, in Go, Python and TypeScript.
- **PR Change Brief & Reverse AST Service Tracer (`P0.1`–`P0.4`)**: `services.yaml` + `CODEOWNERS` owner mapping, `garuda pr-brief`, `garuda.pr_brief` MCP tool, Change Review service-impact panel, idempotent PR comments in `action.yml`, and optional branded `garuda[bot]` GitHub App token support.
- **Change History (`P11`) & Reports/Briefs (`P12`)**: `garuda history` (`garuda.change_history`) with `git blame` finding attribution, `garuda brief` (`garuda.onboarding_brief`), human-approved `garuda adr draft` (`garuda.draft_adr`), PDF document ingest, and downloadable workspace PDF reports (`GET /api/v1/dashboard/report.pdf`).
- **Garuda Teams & Harness Access Keys**: Offline Ed25519 keys (`garuda license status|activate|remove`) and sidebar Upgrade pages (`docs/ACCESS_KEYS.md`).

Details: [`RELEASE_NOTES.md`](RELEASE_NOTES.md) and [`CHANGELOG.md`](CHANGELOG.md).

## Custom software

**What do you still have to check by hand on every pull request?**

Tell us about the workflow you want to automate. We can scope a custom integration, a dashboard designed for your team or software built around your requirements.

[**Request custom software**](mailto:contact@getgaruda.in?subject=Custom%20software%20request&body=What%20we%20need%20to%20build%3A%0A%0AHow%20we%20do%20it%20today%3A%0A%0ATools%20and%20integrations%3A%0A%0AWhat%20success%20looks%20like%3A%0A) · [contact@getgaruda.in](mailto:contact@getgaruda.in)

## Talk to us

- **Questions and demos:** [getgaruda.in](https://getgaruda.in) or [contact@getgaruda.in](mailto:contact@getgaruda.in)
- **Help using Garuda:** [support@getgaruda.in](mailto:support@getgaruda.in), or [open an issue](https://github.com/myshra777-ai/garuda/issues)
- **Security reports:** see [`SECURITY.md`](SECURITY.md). Please do not open a public issue.

## Learn more

- [Download the latest stable Engine](https://github.com/myshra777-ai/garuda/releases/latest) — free and open source.
- [Release history](https://github.com/myshra777-ai/garuda/releases) — all stable releases and earlier prereleases. Read the [v2.1.0 release notes](RELEASE_NOTES.md) for the published release scope.
- [Documentation hub](docs/README.md) · [Architecture](docs/ARCHITECTURE.md) · [Quick start](QUICKSTART.md) · [Prompt Guide](docs/PROMPT_GUIDE.md) · [Capabilities by edition](docs/EDITIONS.md) · [Known limitations](docs/LIMITATIONS.md).
- [Research record](docs/benchmarks/RESEARCH_RECORD.md) · [Growth charts](docs/benchmarks/GROWTH.md) · [Garuda progress over time](GARUDA_PROGRESS.md) · [Competitor register](docs/benchmarks/COMPETITOR_REGISTER.md).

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

---

## Why Garuda?

<p align="center">
  <img src="assets/garuda-logo.png" width="120" alt="Garuda logo">
</p>

In Hindu tradition, Garuda is the divine eagle who carries Vishnu, the preserver. For us, the name stands for strength, precision and the responsibility to act with integrity.

That responsibility belongs to everyone who ships code. When an AI says “fixed,” you should be able to ask **what changed, what was checked and what remains uncertain**. Garuda exists to put those answers in your hands.

<p align="center">
  <strong>सत्यमेव जयते</strong><br>
  <em>Satyamev Jayate · Truth alone triumphs.</em>
</p>

<p align="center">Released under the <a href="LICENSE">Apache 2.0 License</a>.</p>
