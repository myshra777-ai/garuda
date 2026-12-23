<p align="center">
  <img src="assets/garuda-logo.png" width="96" alt="Garuda logo">
</p>

<h1 align="center">Garuda</h1>

<p align="center">
  <strong>Don’t guess. Verify the code you and your AI write.</strong><br>
  Trace affected callers, check your team’s rules and see what still needs review.
</p>

<p align="center">
  <a href="https://getgaruda.in/demo.html"><strong>Try the interactive demo</strong></a> ·
  <a href="https://getgaruda.in/#walkthrough">Watch the 49-second tour</a> ·
  <a href="INSTALL.md">Install</a> ·
  <a href="docs/README.md">Docs</a> ·
  <a href="https://github.com/myshra777-ai/garuda/releases/latest">Download</a>
</p>

## Start here

A payment handler now writes directly to the database. The tests pass. Your team requires every payment to go through the repository layer. **Would you catch the shortcut in review?**

With that rule enabled, Garuda can flag the new call, show its file and line, and separate it from older violations. Route the write through the repository and rerun the check to see whether the finding clears.

The free [Apache 2.0](LICENSE) Engine runs locally. You can check code without an AI subscription or cloud traces.

## Quick start

**Try the sample.** [Open the product lab](https://getgaruda.in/demo.html) in your browser, or run this from a source checkout with Node.js 18 or newer.

```bash
node packaging/npm/bin/garuda.js demo --offline --web --no-open
```

Open the printed file URL. Compare the two payment paths, apply the repair and check again. This guided exercise uses preset data. It never scans your project or creates an Engine receipt. [More demo options](QUICKSTART.md#try-the-payment-demo)

**Check your own code.** [Install the Engine and PostgreSQL](INSTALL.md). With `garuda` on your PATH, run these commands from your Git repository.

```bash
garuda --version
garuda init . --wizard
```

Review the policies and local integrations created by the wizard. Make a small edit to a tracked file, then run the following before committing.

```bash
garuda check . --diff HEAD
```

Read the **verdict and coverage** together. Check the locations of new findings, then inspect any files Garuda skipped. Run your tests before merging.

> **Why can a passing policy check still need review?** In the [v2.1.1 release check](RELEASE_NOTES.md), Garuda found zero new violations on all six targets. It could analyse only 18 of 68 files on each target. The policy result was `ALLOW`, but the strict gate returned `REVIEW`.

[First rules](QUICKSTART.md#set-up-your-first-rules) · [Dashboard walkthrough](docs/DASHBOARD_WALKTHROUGH.md) · [CLI guide](docs/CLI_DECISION_GUIDE.md)

## How it works

<p align="center">
  <img src="assets/garuda-intelligence-flow.gif" width="760" alt="Garuda maps dependencies, adds optional runtime traces and shares evidence with your assistant and dashboard.">
</p>

| Question | Where to look |
| --- | --- |
| What calls this function? | The dependency graph shows callers Garuda could resolve. Supplied OpenTelemetry traces can show which paths ran. |
| Which rules apply? | Review candidate rules from documents such as `AGENTS.md` and architecture decisions. Choose which checks to enforce. |
| Did the change break a rule? | The diff check separates new violations from the existing baseline and reports gaps in analysis. |
| Who should review it? | A PR brief maps affected services and owners using `services.yaml` and `CODEOWNERS` when configured. |
| Can I verify the record later? | A tamper-evident receipt for a supported saved check lets you detect changes to the recorded evidence. Coverage tells you what the check included. |

[Architecture](docs/ARCHITECTURE.md) · [Talon checks](docs/TALON.md) · [Data and logic audits](docs/DATA_AND_LOGIC_AUDIT_GUIDE.md) · [Use cases](docs/USE_CASES_AND_EDGE_CASES.md)

## Connect your AI assistant

After installation, configure a local Model Context Protocol (MCP) client to run `garuda-mcp` over stdio. For a smaller set of coding tools, use `garuda-mcp --toolset core`. The full server advertises **60 tools** by default. Garuda also includes **6 skills**.

Try this prompt in a connected assistant.

> Before editing the payment handler, list its callers and the rules that apply. After the edit, show new violations, skipped files and the tests I should run.

[Claude Code](.claude-plugin/plugin.json) · [Codex](.codex-plugin/plugin.json) · [MCP setup by URL](docs/MCP_HTTP.md) · [Prompt guide](docs/PROMPT_GUIDE.md) · [Editor integration](docs/IDE_INTEGRATION.md)

<a id="cross-agent-continuity-the-context-is-bound-to-the-graph-not-to-the-model"></a>

### Change your model. Keep your knowledge.

Save a task checkpoint in Garuda. Another authorized assistant can resume it in the same workspace. The checkpoint carries recorded task context. Recheck the code and policies if they have changed.

<p align="center">
  <img src="assets/garuda-handoff.gif" width="560" alt="Illustrated handoff from Claude Code to Codex through a saved Garuda checkpoint.">
</p>

Connected assistants may send repository context to their providers. Review permissions and client settings before connecting sensitive code. [MCP API](docs/API.md)

## Gate pull requests

For a committed branch based on `main`, run `garuda pr-brief --diff main...HEAD` to prepare a review summary. Substitute your base branch as needed.

The [GitHub Action](action.yml) fails on `BLOCK` by default. Set `fail-on-review: true` to stop on `REVIEW` too. Use `coverage-gate: strict` to flag any coverage gap for review. Make the check required in GitHub to enforce it before merge.

[Example workflow](.github/workflows/garuda-gate.yml) · [Real PR brief](https://github.com/myshra777-ai/garuda/pull/219#issuecomment-7704221838)

## Languages and limits

Garuda analyses Go, Python, JavaScript and TypeScript in one repository per workspace. Java support is in beta. Go uses compiler type information. Other languages have different levels of structural analysis.

Reflection, dependency injection and framework hooks can hide calls from the graph. An unresolved path may still run in production. [Known limitations](docs/LIMITATIONS.md)

## What's new

**[Engine v2.1.1](RELEASE_NOTES.md) · 24 December 2026** fixes missed Python definitions, incorrect attribution of Go calls and a JavaScript cache issue. Graph fingerprints now stay consistent across checkout paths. MCP tools reject undeclared arguments.

Upgrading from the previous release? Install the new binaries and run `garuda analyze --save` in each workspace to refresh stored fingerprints. [Release history](docs/RELEASE_HISTORY.md)

## Benchmarks and evidence

In the [December research runs](docs/benchmarks/DECEMBER_2026_UPDATE.md), all **90 fingerprint comparisons** matched. Only **20 of 30 repositories** reported complete analysis. A graph can be repeatable and still miss code. These figures describe a frozen research build.

[Benchmark report](BENCHMARKS.md) · [Reproduction steps](docs/benchmarks/RESEARCH_RECORD.md) · [Open-source audit](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md)

## For teams and enterprises

The open-source Engine includes local checks, the dashboard and CI integration. **Teams** is in the design-partner stage for shared approvals. **Harness** is in development for supervised agent runs. The broader **Knowledge Base** is planned as a separate subscription.

[Compare editions](docs/EDITIONS.md) · [Roadmap](ROADMAP.md) · [Vision](VISION.md)

## Custom software

Which check do you still perform by hand on every PR? [Tell us about your workflow](mailto:contact@getgaruda.in) to discuss a custom integration or dashboard.

## Talk to us

[Website](https://getgaruda.in) · [Support](mailto:support@getgaruda.in) · [Open an issue](https://github.com/myshra777-ai/garuda/issues) · [Contribute](CONTRIBUTING.md)

For sensitive reports, follow the [private reporting instructions](SECURITY.md).

---

## Why Garuda?

<p align="center">
  <img src="assets/garuda-logo.png" width="88" alt="Garuda logo">
</p>

In Hindu tradition, Garuda carries Vishnu, the preserver. For us, the name is a reminder to show what changed, what we checked and what remains uncertain.

<p align="center">
  <strong>सत्यमेव जयते</strong><br>
  <em>Satyamev Jayate · Truth alone triumphs.</em>
</p>
