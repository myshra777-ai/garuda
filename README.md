<p align="center">
  <img src="assets/garuda-logo.png" width="212" alt="Garuda">
</p>

<h1 align="center">Know what your change could break.</h1>

<p align="center">
  Garuda shows who calls the code you changed, which team rules it breaks,<br>
  and what your reviewer still needs to check.
</p>

<p align="center">
  <a href="https://github.com/myshra777-ai/garuda/blob/61117ca05532ef1ac14c28ecc539314697ab3d83/assets/garuda-checkout.mp4"><strong>▶ Watch the 25-second story</strong></a> &nbsp; · &nbsp;
  <a href="https://getgaruda.in/demo.html"><strong>Try the product lab</strong></a> &nbsp; · &nbsp;
  <a href="#quick-start">Check your code</a> &nbsp; · &nbsp;
  <a href="docs/README.md">Docs</a>
</p>

<p align="center">
  <a href="https://github.com/myshra777-ai/garuda/blob/61117ca05532ef1ac14c28ecc539314697ab3d83/assets/garuda-checkout.mp4"><img src="assets/garuda-checkout.gif" width="900" alt="Checkout bypasses PaymentRepository. The sample blocks the direct write and passes the repaired call. Watch the full story for the evidence check and handoff."></a>
</p>
<p align="center"><sub>Animated sample · <a href="https://raw.githubusercontent.com/myshra777-ai/garuda/61117ca05532ef1ac14c28ecc539314697ab3d83/assets/garuda-checkout.mp4">Download MP4</a> · <a href="https://getgaruda.in/#walkthrough">Watch the dashboard tour</a></sub></p>

## Start here

**Your AI just changed checkout. The tests pass. Would you merge?**

A customer taps Pay twice. Your team wants every charge to go through `PaymentRepository`, where you can review how retries are handled. The proposed edit writes straight to the database.

```diff
- h.rawDB.ExecContext(ctx, query, args...)
+ h.repo.RecordChargeTx(ctx, req)
```

| What happened | What the reviewer learned |
| --- | --- |
| **🔴 BLOCK** · Original edit | The call in `internal/payment/checkout.go` bypassed the repository. |
| **🟢 PASS** · Repaired edit | The replacement follows the required path. |
| **🟠 Still open** · Retry test | Could the same request create a second charge? The routing rule alone can’t answer that. |

**That last question travels with the fix.** In the [guided exercise](QUICKSTART.md#try-the-payment-demo), change the first decision and watch verification fail. Restore it, save a checkpoint and resume as the reviewer. The next test is waiting for you.

<details>
<summary>What does the animation demonstrate?</summary>

The film illustrates the [offline sample](packaging/npm/lib/demo.html). It compares two preset calls and links two records with local hashes. The exercise uses a simulated reviewer. Its PASS label applies only to the sample rule. The Engine reports ALLOW, WARN, REVIEW or BLOCK. A real saved receipt covers the evidence recorded by a supported check.

</details>

## Quick start

**Try the story locally** with Node.js 18+. The tour opens in your browser from a local file. No clone, database, model or API key is needed.

```bash
npx garuda-guard demo --offline
```

In a non-interactive shell it prints the file URL instead of opening it. From a source checkout, run `node packaging/npm/bin/garuda.js demo --offline`.

**Check your own change** with the free [Apache 2.0](LICENSE) Engine. [Install Garuda and PostgreSQL](INSTALL.md), then run the wizard in your Git repository.

```bash
garuda init . --wizard
```

Review the generated policies and integrations. Edit a tracked file and check it before committing.

```bash
garuda check . --diff HEAD
```

Look for new violations and any files the check skipped. Run your tests before merging.

[Download the Engine](https://github.com/myshra777-ai/garuda/releases/latest) · [Set up rules](QUICKSTART.md#set-up-your-first-rules) · [Open the dashboard](docs/DASHBOARD_WALKTHROUGH.md) · [CLI guide](docs/CLI_DECISION_GUIDE.md)

## How it works

### Find the callers before you edit

Changing a shared function? Follow its callers back to the requests that may depend on it. Add optional OpenTelemetry traces to see which paths ran. Share the relevant code and rules with your assistant.

<p align="center">
  <img src="assets/garuda-intelligence-flow.gif" width="780" alt="Code dependencies and optional runtime traces feed a brief for your assistant and a dashboard for review.">
</p>

### Give reviewers a place to start

[See a real Garuda PR brief](https://github.com/myshra777-ai/garuda/pull/219#issuecomment-7704221838). It connects a changed symbol to a service, an entrypoint and an owner. Configure `services.yaml` and `CODEOWNERS` to map those relationships in your project.

[Architecture](docs/ARCHITECTURE.md) · [Talon checks](docs/TALON.md) · [Data and logic audits](docs/DATA_AND_LOGIC_AUDIT_GUIDE.md) · [Use cases](docs/USE_CASES_AND_EDGE_CASES.md)

## Connect your AI assistant

Ask a connected assistant to pick up the review.

> Find the callers of checkout. Show me where we handle duplicate payments, which tests cover retries and what you couldn’t verify.

<details>
<summary><strong>Set up Claude Code, Codex, Cursor or another MCP client</strong></summary>

After installation, configure your local Model Context Protocol client to run `garuda-mcp` over stdio, or `npx -y -p garuda-guard garuda-mcp` to fetch the matching release binary on first run. Use `garuda-mcp --toolset core` (or `GARUDA_MCP_TOOLSET=core`) for a smaller set of 13 coding tools. The default server advertises **60 tools**. Garuda also includes **6 skills**.

[Claude Code](.claude-plugin/plugin.json) · [Codex](.codex-plugin/plugin.json) · [MCP setup by URL](docs/MCP_HTTP.md) · [Prompt guide](docs/PROMPT_GUIDE.md) · [Editor integration](docs/IDE_INTEGRATION.md)

</details>

<a id="cross-agent-continuity-the-context-is-bound-to-the-graph-not-to-the-model"></a>

### Change your model. Keep your knowledge.

Save a task checkpoint in Garuda. Another authorized assistant can resume it in the same workspace. The checkpoint carries recorded task context. Recheck the code and policies if they have changed.

<p align="center">
  <img src="assets/garuda-handoff.gif" width="560" alt="Illustrated handoff from Claude Code to Codex through a saved Garuda checkpoint.">
</p>

Connected assistants may send repository context to their providers. Review permissions and client settings before connecting sensitive code. [MCP API](docs/API.md)

## Benchmarks and evidence

### What changed on a real codebase?

On Graphify at `10e7522`, an earlier parser silently skipped Python definitions. The [v2.1.1 release evaluation](RELEASE_NOTES.md) checked the same source against Python’s own parser.

| What Garuda found | Before | v2.1.1 |
| --- | ---: | ---: |
| Python functions at the correct file and line | 2,720 / 3,020 | **3,020 / 3,020** |
| Production callers of `extractors.base._make_id` | 181 / 222 | **222 / 222** |

That’s 41 more callers a reviewer can inspect on this revision. Results vary by codebase.

> **What if the check finds nothing?** On Garuda’s own release diff, the strict check found zero new violations across six targets. Only 18 of 68 files were analysed per target. The policy result was `ALLOW`, and the overall verdict was `REVIEW` because coverage was partial.

[Reproduce the research](docs/benchmarks/RESEARCH_RECORD.md) · [Benchmark report](BENCHMARKS.md) · [Open-source audit](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md)

## Guides and limits

<details>
<summary><strong>Require a check before merge</strong></summary>

## Gate pull requests

For a committed branch based on `main`, run `garuda pr-brief --diff main...HEAD` to prepare a review summary. Substitute your base branch as needed.

The [GitHub Action](action.yml) fails on `BLOCK` by default. Set `fail-on-review: true` to stop on `REVIEW` too. Use `coverage-gate: strict` to flag any coverage gap for review. Make the check required in GitHub to enforce it before merge.

[Example workflow](.github/workflows/garuda-gate.yml) · [Real PR brief](https://github.com/myshra777-ai/garuda/pull/219#issuecomment-7704221838)

</details>

<details>
<summary><strong>Supported languages and coverage gaps</strong></summary>

## Languages and limits

Garuda analyses Go, Python, JavaScript and TypeScript in one repository per workspace. Java support is in beta. Go uses compiler type information. Other languages have different levels of structural analysis.

Reflection, dependency injection and framework hooks can hide calls from the graph. An unresolved path may still run in production. [Known limitations](docs/LIMITATIONS.md)

## What's new

**[Engine v2.1.1](RELEASE_NOTES.md) · 24 December 2026** fixes missed Python definitions, incorrect attribution of Go calls and a JavaScript cache issue. Graph fingerprints now stay consistent across checkout paths. MCP tools reject undeclared arguments. Also on npm as [`garuda-guard` 2.1.1](https://www.npmjs.com/package/garuda-guard).

Upgrading from the previous release? Install the new binaries and run `garuda analyze --save` in each workspace to refresh stored fingerprints. [Release history](docs/RELEASE_HISTORY.md)

</details>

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
  <img src="assets/garuda-logo.png" width="155" alt="Garuda logo">
</p>

In Hindu tradition, Garuda carries Vishnu, the preserver. For us, the name is a reminder to show what changed, what we checked and what remains uncertain.

<p align="center">
  <strong>सत्यमेव जयते</strong><br>
  <em>Satyamev Jayate · Truth alone triumphs.</em>
</p>
