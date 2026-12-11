# Garuda Dashboard Walkthrough

> **Scope:** the documented dashboard UI, as served from `/dashboard`. This guide explains the visible controls, panels, their purpose, and when to use them. The dashboard is a workspace view over Garuda's index, evidence, policy, and Talon services; it is not a replacement for the CLI or MCP interface.

![Platform and evidence boundaries](../assets/garuda-platform-dec11.svg)

Current development measurements are documented separately in the [December engineering update](benchmarks/DECEMBER_2026_UPDATE.md). Existing screenshots illustrate the documented interface; actual surfaces and release availability may differ. Treat partial evidence as a reason for review, not a clean result.

## 1. Before you begin

Start Garuda and sign in:

```bash
garuda dev
# Open the dashboard URL that setup prints (http://localhost:8080 by default)
```

Choose the workspace you want to inspect from the sidebar selector. Dashboard reads are scoped to that workspace and the current authenticated session.

**Live data vs. sample data:** the main Overview, Symbol Search, Architecture Map, Docs & Rules, Talon, Change Review, Evidence, Agents, and Decision Lineage flows use live workspace responses by default. Empty or failed requests stay empty/unavailable instead of being filled with unrelated example records. Data & Logic Audit has no built-in scenarios either: it shows only what was measured in your code or entered by a person. A pass is never shown for something that was not checked; those places read **NOT CHECKED** or **—**.

## 2. Global navigation and controls

| Control | What it does | Why / when to use it |
|---|---|---|
| Workspace selector | Switches the active workspace using the session-protected workspace list. | Choose it before inspecting a different product, service family, or test environment. |
| Overview | Returns to the workspace summary. | Establish the current index and policy posture before drilling into a subsystem. |
| Explore → Symbol search | Opens the searchable symbol index. | Find a function, type, package, or file without navigating the graph first. |
| Explore → Architecture map | Opens the graph explorer. | Inspect dependency direction and start a blast-radius investigation. |
| Enforce → Docs & rules | Opens document-to-code lineage. | Compare ADR/spec requirements with indexed implementation. |
| Enforce → Talon & risk | Opens Talon status, hooks, risk hubs, and guard results. | Check agent enforcement or investigate high-impact symbols. |
| Enforce → Change review | Opens the change-review workbench. | Evaluate a proposed change against architecture and policy constraints. |
| Verify → Evidence & ledger | Opens evidence records and provenance views. | Inspect what Garuda observed and what has been anchored. |
| Verify → Agents & sessions | Opens MCP session activity. | Confirm coding clients are reaching Garuda. |
| Verify → Data & logic audit | Opens formula/criticality and financial discrepancy panels. | Investigate competing business logic or numeric outputs. |
| Verify → Decision lineage | Opens architectural decisions and supersession history. | Find the decision behind a constraint or trace how it changed. |
| Global search | Searches the current workspace; press `/` to focus it. | Quickly locate a symbol or package. |
| Command palette (`⌘K` / `Ctrl+K`) | Opens the command/search palette. Arrow keys navigate, Enter selects, Escape closes. | Jump to a destination or search without browsing the sidebar. |
| Add document | Opens the document-ingestion dialog. | Add an ADR, specification, invariant, or policy rule to the connected document/code view. |
| Refresh | Re-fetches workspace data. | Use after analysis, sync, ingestion, a Talon run, or policy evaluation. |
| Theme switch | Toggles graphite dark and warm light themes; the choice is saved locally. | Choose the most comfortable reading environment. |
| API Spec | Opens the API description modal. | Check an endpoint contract when integrating a client. |
| Talon Contract | Opens the compiled workspace contract. | Inspect guardrails supplied to agents. |
| Sign out | Ends the dashboard session. | Use on shared or untrusted machines. |
| Mobile navigation | Opens or closes the sidebar on narrow screens. | Reach other surfaces when the full sidebar is collapsed. |

The sidebar groups destinations by workflow rather than presenting ten equal-weight menu items: **Explore** for understanding structure, **Enforce** for rules and change control, and **Verify** for evidence and operational state.

## 3. Overview — the workspace briefing

The Overview is a summary, not a second copy of every other surface.

### Workspace overview

The headline summarises what is indexed and what has been checked. The decision chip shows the latest policy result only when at least one policy evaluation is recorded; otherwise it says **NOT CHECKED**. The ledger chip shows an anchor only when one exists. The summary sentence says plainly when no design docs or runtime data have been added, instead of implying they were checked.

**Review changes** opens Change Review.

### Indexed Topology

Shows repository, entity, package, relationship, and cross-repository counts, plus language distribution. Select the card to open Architecture Map. Use it to check whether a repository sync has populated the workspace.

### Epistemic & Policy Gate

Shows supported, unverified, and contradicted claim counts, plus active policy totals. Interpret the distribution in the context of the latest index and verification run. Select the card to open Docs & Rules.

### RFC 6962 Provenance Ledger

Shows the latest known ledger anchor and safeguarded transaction count. Select the card to open Evidence & Ledger. An absent anchor is shown as absent; it is not treated as a verified genesis block.

### Progressive-disclosure panels

- **Needs Attention, Policy Evaluations & Documentation Drift** expands recent policy evaluations, attention items, and document/code drift. Select an evaluation to open its review context.
- **Highest-Centrality Architectural Hubs & Indexed Repositories** expands high-fan-in symbols and indexed repository summaries. Select a hub to focus Architecture Map; use repository actions to inspect package topology or search its symbols.

Keep these panels collapsed during routine use. Expand them when investigating a signal or comparing repositories.

## 4. Explore — symbols and architecture

### Symbol search

Enter a symbol, package, path, or entity kind. Use entity-kind filters to narrow results. Select a result to inspect its source identity and open its architectural context. An empty result means the query returned no match; it is not filled with sample symbols unless demo mode is enabled.

### Architecture map

The graph is a focused exploration tool, not a requirement to display every entity in a large workspace at once.

| Control / panel | What it does | When to use it |
|---|---|---|
| Entity / Package / Repository / Full | Changes the graph aggregation level. | Start broad at Repository or Package; move to Entity after choosing a target. |
| Docs | Switches to the document/code graph. | Inspect normative documents and their code relationships together. |
| Edge filters | Show all edges or narrow to calls, imports/dependencies, document governance, or contradictions. | Focus on one relationship type while tracing a path. |
| Focus/search | Loads a neighborhood around a symbol or package. | Investigate one-hop/two-hop impact instead of rendering a workspace-wide hairball. |
| Zoom / Fit | Adjusts graph scale and recenters the current map. | Use Fit after changing focus or window size. |
| Fullscreen | Expands the graph canvas. | Use for presentations or detailed dependency inspection. |
| Entity inspector | Shows selected-node identity and available relationship/evidence context. | Select a node when you need source identity and reasons behind its graph position. |

Treat the graph as navigation and inspection. Interpret visible edges alongside their evidence/provenance and epistemic state; graph presence alone does not prove runtime behavior.

## 5. Enforce — documents, Talon, and change review

### Docs & Rules

The document-to-code view connects ingested documents, extracted normative components, active rules, and matching code symbols.

- **Document-type filters** narrow the list/graph to ADRs, specs, invariants, policies, or supported document types.
- **Document cards / graph nodes** select a document or component and update the lineage inspector.
- **Component matrix** lists extracted requirements and their linked code symbols.
- **Add document** opens the ingestion dialog.

The dialog accepts a title, type, repository-relative path, and Markdown content. Use normative language and backtick code identifiers where appropriate. Review extracted components after ingestion; storing a document does not by itself mean every statement has been verified against implementation.

### Talon & Risk

This surface is the operational view of the Garuda Talon contract and the risk profile of the indexed workspace.

- **Hooks** are checked in the workspace's own repository folder: a folder you indexed from the dashboard (cloned under `~/.garuda/repos`), a local folder you analysed, or the server's own checkout when its Git remote matches. Each hook shows **INSTALLED**, **NOT INSTALLED**, or **UNKNOWN** when that folder is not on this machine. It is a file-presence check, not proof that an agent is connected.
- **Risk hubs** rank code by measured direct callers and callees only. The score is not a policy verdict, and no rules are guessed from symbol or package names.
- **Last check** is the most recent `garuda check --diff <base> --save` for the workspace. With no saved check the verdict reads **NOT CHECKED** and every count is zero; the dashboard never shows ALLOW for a change nobody checked.
- **Run diff check, Install hooks and the build matrix** act on the workspace's repository folder. When that folder is not on this machine they return an error with the command to run in the repository instead. A failed check shows an error, never a substitute verdict.
- **Example BLOCK / Example drift** show a made-up blocked change so you can see what one looks like. They are labelled as examples and are not findings on your code.
- **Pre-edit brief** is shown for the listed risk hubs. For other code, the panel tells you to run `garuda talon brief <symbol>` or the MCP tool.

Use this surface to check agent readiness and investigate high-impact components. For actual enforcement, keep the CI/Talon command and MCP configuration authoritative.

### Change Review

The workbench focuses a proposed change:

1. Choose the target symbol or change context.
2. Review affected callers/dependencies and governing policies.
3. Inspect the decision, explanation, and evidence returned by the evaluator.
4. Resolve blocks or review-required findings before merging.

A green visual badge is not a replacement for the recorded evaluation and its cryptographic verification.

Until you select a policy evaluation, the workbench says so and shows no file, rule or ledger record. It never fills those fields with example values, and the **Verify** button appears only when there is an evaluation to verify.

**Latest diff check.** Below the workbench, this card shows the most recent `garuda check --diff <base> --save` for the selected workspace:

- the verdict (allow, warn, review or block);
- the evidence coverage verdict (`COMPLETE`, `PARTIAL` or `INCONCLUSIVE`) and how many changed files were analysed;
- the files that were not analysed, and why;
- the most severe affected code, with file paths.

If no check has been saved for this workspace yet, the card says so and tells you which command to run. A clean verdict with partial coverage is shown as partial, never as safe.

**Garuda Teams.** The card beside it describes Garuda Teams, which posts a change brief on every pull request and tells the teams whose code a change can affect. It is marked as not part of the free engine; everything else on the page is.

## 6. Verify — evidence, agents, audits, and decisions

### Evidence & Ledger

The evidence list records available analysis, policy, and runtime evidence. The ledger view provides record/anchor context and verification controls. Filter by result class, then open an entry for the underlying decision/evidence details.

A Merkle proof verifies record integrity and inclusion relative to an anchored root. It does **not** prove the semantic truth of a source claim; interpret it alongside the evidence type and epistemic state.

### Agents & Sessions

The active panel shows current MCP sessions; the recent panel shows recent sessions where available. Use it after configuring Garuda MCP/Talon in a coding client to confirm that the server is receiving sessions and tool calls. An empty list is a legitimate state; a failed request is not evidence that no agent connected.

A card at the end of this section mentions Garuda Harness, for running AI coding agents under the same rules. It is in development and is not part of the free engine.

### Data & Logic Audit

Everything on this page comes from your indexed code or from what a person entered. There are no built-in examples.

- **Competing formulas** lists candidate implementations once someone has asked Garuda to look for them, with `garuda audit logic "<calculation>"` or the `garuda.disambiguate_logic` MCP tool. Until then the tab says no formulas have been checked.
- **Team** (Ops, Marketing, Management) sets whose point of view the weights are calculated from.
- **Number checks**: **Compare two numbers** takes a metric and two teams' figures and shows how far apart they are. The result says these are the numbers you entered and that Garuda has not traced which code produced them; the CLI also compares supplied figures, not automatically extracted outputs. Manual dashboard checks are not saved.
- **Criticality tiers** list the workspace's most depended-on code, classified by direct callers: 25 or more is HIGH_SEVERE (have a person approve automated edits), 5 or more is MEDIUM (review callers first), fewer is LOW.
- **Base rulebook** (on the Docs & Rules page) is drafted from the HIGH_SEVERE and MEDIUM tiers. Each rule names the code and caller count it is based on. Nothing is approved until a person approves it; the approval records the signed-in user unless you type another approver, and the page shows a rulebook as approved only after the server saves it.

Use this surface when reviewing competing definitions or high-impact logic changes. Verify actual formulas, team ownership and source evidence independently. It is not a substitute for source-system reconciliation or a formal financial audit.

### Decision Lineage

Lists architectural decision records and their revision/supersession chains. Select a decision to inspect metadata, status, revisions, and ledger details. **Ingest New ADR** opens the document-ingestion flow.

## 7. Indexing a repository

Click **Index Repo URL** in the top bar. Paste a Git URL or a folder path on the machine running the dashboard, choose the workspace, and optionally a branch or tag.

- A URL is cloned (shallow) into `~/.garuda/repos/<owner>-<repo>`, or updated if it was cloned before. A folder path is analysed in place.
- Indexing only reads the repository. It does not install hooks or rewrite `AGENTS.md`/`CLAUDE.md`; use **Install hooks** on the Talon page when you want them in that folder.
- The dialog shows how long indexing has taken. The server does not report step-by-step progress, so there is no percentage.
- When it finishes, the dialog shows how many functions, types and packages were indexed, with a button to open the workspace. If cloning or indexing fails, it shows the error and nothing is marked as indexed.

From the command line, the same result comes from:

```bash
garuda analyze <path> --workspace <name> --save
```

Re-indexing the same module (for example re-running `./setup.sh`, or analysing a fresh clone) updates the existing repository record instead of failing.

## 8. Suggested first-time workflow

1. Create/select a workspace and add one repository with the CLI.
2. Run workspace sync and confirm repository/entity/package counts in Overview.
3. Ingest the ADRs/specifications/policies relevant to that codebase.
4. Inspect Docs & Rules to check whether important requirements map to code symbols.
5. Use Explore and Architecture Map to locate a high-centrality symbol.
6. Run a Talon pre-edit briefing or guard check before changing it.
7. Review the proposed change and inspect evaluation evidence.
8. Confirm the resulting decision/anchor in Evidence & Ledger.
9. Configure a coding client with Garuda MCP/Talon and confirm its session appears in Agents & Sessions.

## 9. Motion, accessibility, and interaction notes

The dashboard uses short transitions for navigation, hover and disclosure changes; it avoids perpetual motion and respects `prefers-reduced-motion`. Keyboard focus is visible. On narrow screens, the sidebar becomes off-canvas navigation with a scrim. The light theme remains available for users who prefer a brighter work surface.
