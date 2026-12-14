# Garuda Prompt Guide — Engine v2.0.0

A model-independent operational handbook for humans and compatible coding assistants. Use this with an installed, indexed Garuda Engine and an authorized MCP connection. For setup see [Quickstart](../QUICKSTART.md), [MCP HTTP](MCP_HTTP.md), [CLI decision guide](CLI_DECISION_GUIDE.md) and [editor integration](IDE_INTEGRATION.md).

## 1. Universal operating contract

Give your assistant this instruction at the start of a Garuda-assisted session:

> Use Garuda for repository-grounded engineering intelligence. Confirm the active tenant, workspace, repository revision, build configuration, permissions and index freshness. Discover the tools actually exposed by the connected MCP server; use the canonical or portable names advertised by that client. Start with read-only discovery. Resolve ambiguous entities before interpreting their impact. Separate source-backed relationships, document claims, runtime observations, policy verdicts and model hypotheses. If a change is authorized, obtain applicable pre-edit context, implement within the requested scope, run appropriate tests and verify the actual diff. Report coverage, unsupported inputs, unresolved claims, net-new findings and evidence references. Never interpret REVIEW, BLOCK, missing evidence or an unavailable tool as approval. Do not change policies, approve rulebooks, write records or transfer task ownership without appropriate authorization.

Use the server's current input schemas, not guessed arguments. An empty or stale graph is not evidence that no dependencies exist. A receipt proves the recorded material's integrity, not semantic correctness. Consult [Talon](TALON.md), [limitations](LIMITATIONS.md) and [API reference](API.md).

## 2. Choosing the interface

| Need | Use |
|---|---|
| Quick Go-symbol exploration | Native VS Code hover, if configured |
| Visual system exploration | Dashboard |
| A single scripted operation | CLI |
| Multi-step reasoning | MCP-capable assistant |
| Pre/post-edit governance | Talon |
| Repeatable merge control | GitHub Action / required CI status |
| Organization approval and supervised execution | Teams/Harness design-partner workflows, subject to availability |

## 3. Workflow library

Each row is a ready-to-use prompt. Tool names below are canonical Engine names; use the live tool list and advertised schemas. Read-only inspection precedes any explicitly authorized write.

| When / objective | Prompt to give the assistant | Relevant tools in suggested order | Expected output / caveat |
|---|---|---|---|
| First session or unfamiliar repo | Explain the current repository's architecture, top hubs, major packages and gaps. Cite source locations and distinguish observed structure from inference. | garuda.briefing → garuda.summary → garuda.entities → garuda.inspect | Scoped architecture summary; do not assume complete indexing. |
| Locate a symbol | Find the exact implementation of the requested symbol, show its declaration and relevant connections. Resolve ambiguity before proceeding. | garuda.find_entity → garuda.inspect → garuda.snippet → garuda.neighbors | Entity identity, file/line and relationships. |
| Trace dependencies | Explain how component A relates to B using supported edges; distinguish direct from transitive relationships. | garuda.find_entity → garuda.neighbors → garuda.blast_radius → garuda.explain_claim | Graph-visible impact; missing dynamic edges remain possible. |
| Interface or inheritance investigation | Identify known implementations or subclasses of this type, and inspect their source evidence. | garuda.find_entity → garuda.implementers / garuda.subclasses → garuda.inspect | Supported type relationships, subject to language resolution. |
| Plan a feature or refactor | Before editing, identify the precise target, callers, risk, related ADR claims and policies. Propose a bounded plan with tests. | garuda.preflight_bundle → garuda.talon_pre_edit → garuda.blast_radius → garuda.query_claims | Pre-edit brief; no edit authorization implied. |
| Review working-tree diff | Evaluate this authorized diff. Separate existing issues from new findings; report coverage and the effective verdict. | garuda.diff_impact → garuda.policy.evaluate → garuda.talon_verify_edit (authorized write) | Scoped findings, verdict and evidence; tests still required. |
| Architecture review | Inspect layering, cycles, dependencies and rule applicability. Identify rules with missing evidence. | garuda.policy.list → garuda.policy.evaluate → garuda.docs_graph → garuda.hygiene_report | Findings with explicit scope; policy.evaluate is a dry run. |
| Documentation drift | Compare this ADR or requirement with current implementation. Distinguish supported, contradicted and unverified claims. | garuda.query_claims → garuda.docs_graph → garuda.check_drift → garuda.verify_claim | Claim-specific evidence; no unsupported inference. |
| Draft a rulebook | Review existing engineering documents and software structure; propose candidate rules for human review. Do not approve them. | garuda.briefing → garuda.docs_graph → garuda.synthesize_rulebook (authorized write) | Draft rulebook; approval is separate and human-controlled. |
| Add documentation | Inspect the requested document and scope, then ingest it only if authorized. Show the resulting claims and links. | garuda.docs_ingest (authorized write) → garuda.query_claims → garuda.docs_graph | Scoped extracted claims and provenance. |
| Data & Logic Audit | Compare the supplied metric definitions, units, figures and periods; find candidate implementation symbols and explain discrepancies requiring review. | garuda.disambiguate_logic → garuda.audit_data_discrepancy → garuda.inspect | Candidate logic and discrepancy context, not an automatic accounting verdict. |
| API contract change | Compare relevant supported API specification versions and inspect affected implementation symbols; flag missing evidence. | garuda.contract_audit → garuda.find_entity → garuda.diff_impact | Contract findings; external/runtime behavior needs independent validation. |
| Runtime reconciliation | Reconcile supplied authorized trace observations with indexed relationships. Report contradictions and unknown coverage. | garuda.runtime_reconcile → garuda.detect_contradictions → garuda.explain_claim | Trace-backed observations, not live monitoring of all traffic. |
| Build-context differences | Compare relevant build targets and report graph or policy differences. Distinguish native execution from static target analysis. | garuda.build_matrix_check → garuda.diff_snapshots | Build-scoped differences; not proof of runtime behavior. |
| Test evidence | Identify reported tests or coverage associated with affected symbols and propose independent regression tests. | garuda.symbol_test_coverage → garuda.test_coverage → garuda.diff_impact | Coverage indicators; run real tests, since Talon does not index Go test files. |
| Pull request preparation | Generate a change brief with touched symbols, affected services, entrypoints, ownership and coverage. | garuda.diff_impact → garuda.pr_brief → garuda.owners | PR evidence and ownership mapping where configured. |
| Decision history | Explain why this design was adopted, its documented lineage and current applicability; flag unresolved origin. | garuda.change_history → garuda.get_lineage → garuda.query_claims → garuda.get_impact | Recorded history, not invented motives. |
| Draft architectural decision | Draft an ADR using observed constraints, alternatives, trade-offs and verification plan; leave approval to humans. | garuda.query_claims → garuda.get_impact → garuda.draft_adr | Draft recommendation, not approved policy. |
| Evidence verification | Verify the supplied receipt, claim or persisted evaluation in the correct workspace and revision. | garuda.verify_receipt / garuda.verify_evidence / garuda.verify_policy_evaluation | Proof result with scope; does not establish complete analysis. |
| Continue another agent's work | Recover the authorized checkpoint, confirm revision and policy freshness, then restate remaining work. | garuda.briefing → garuda.resume (authorized, consumes checkpoint) → garuda.preflight_bundle | Persisted context; reject stale or unauthorized state. |
| Diagnose connection | Diagnose missing or inconsistent workspace data without modifying configuration. | garuda.doctor_diagnose → garuda.governance.status → garuda.briefing | Diagnosis; explicitly authorize repairs separately. |

## 4. Compound workflows

### Feature implementation / refactoring

**When:** an authorized engineering change. **Prerequisites:** indexed workspace, current revision, selected target, write authorization, test environment.

> Understand the requested behavior and existing implementation. Resolve the target using Garuda, inspect affected symbols and dependencies, retrieve relevant ADRs and policies, produce a small implementation plan and test strategy. Make only the authorized change, run the appropriate tests, verify the actual diff with Talon and report the final verdict, evidence coverage, impacted services and remaining risks. Do not mark completion when the gate requires review or the test evidence is missing.

Sequence: briefing → find/inspect → preflight → relevant claims and policies → authorized edit → tests → verify edit → PR brief → evidence reference. Skip tools that cannot contribute; rerun context checks after code or policy changes. A pre-edit ALLOW does not authorize arbitrary subsequent edits.

### Technical due diligence / onboarding

> Build a source-backed overview of this repository: architecture, critical hubs, subsystem relationships, active rules, known contradictions, analysis coverage and important unknowns. Identify concrete next investigation steps. Do not edit or approve anything.

Sequence: briefing → summary → entities/neighbors → criticality → docs graph → policy dry run → onboarding brief. Use the output for prioritization, not certification.

### Business logic investigation

> Compare the provided definitions and figures for [metric], using the same period, currency and unit. Locate candidate implementations, trace dependencies and document claims, explain plausible causes of discrepancies, and identify what a domain reviewer must confirm. Do not reconcile or choose an authoritative formula without approval.

Sequence: disambiguate logic → audit supplied figures → inspect symbols → query claims → report evidence and uncertainties. The tool cannot infer missing source figures or decide a business definition.

### Agent handoff

> Summarize the authorized task, exact repository revision, relevant decisions, completed work, test results, remaining risks and next actions. Transfer only permitted task context using Garuda's supported handoff contract. The receiving agent must validate current state before continuing.

Sequence: briefing → authorized create_task if needed → authorized handoff → receiving agent validates identity and resumes once → preflight. Checkpoint consumption is a mutation; no conversation transcripts or secrets should be transferred.

### Release readiness

> Review the exact candidate revision and supplied test/CI records. Verify representative policy results, coverage and change impact, inspect receipt provenance, and identify unresolved gates. Separate source acceptance, artifact acceptance and commercial readiness. Do not tag, publish or deploy without authorization.

Sequence: diff impact → policy dry run → build matrix → independent tests and CI evidence → PR brief → receipt verification. A static target evaluation does not prove native installation.

## 5. Complete tool discovery reference

All 60 MCP tools are documented in the [generated API catalog](API.md). The categorized index below is for selection, not an alternative schema. Where a tool is mutating, review its actual permission and effect before invoking it.

### Orientation and discovery

- `garuda.briefing` — Read-only
- `garuda.query` — Read-only
- `garuda.summary` — Read-only
- `garuda.entities` — Read-only
- `garuda.find_entity` — Read-only
- `garuda.inspect` — Read-only
- `garuda.snippet` — Read-only
- `garuda.onboarding_brief` — Read-only

### Topology and change impact

- `garuda.neighbors` — Read-only
- `garuda.blast_radius` — Read-only
- `garuda.implementers` — Read-only
- `garuda.subclasses` — Read-only
- `garuda.get_impact` — Read-only
- `garuda.get_lineage` — Read-only
- `garuda.diff_impact` — Read-only
- `garuda.diff_snapshots` — Read-only
- `garuda.owners` — Read-only
- `garuda.pr_brief` — Read-only
- `garuda.criticality_tiers` — Read-only
- `garuda.change_history` — Read-only
- `garuda.snapshot` — Read-only

### Policies and change verification

- `garuda.policy.list` — Read-only
- `garuda.policy.evaluate` — Read-only
- `garuda.governance.status` — Read-only
- `garuda.talon_pre_edit` — Read-only
- `garuda.talon_verify_edit` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.preflight_bundle` — Read-only
- `garuda.hygiene_report` — Read-only
- `garuda.build_matrix_check` — Read-only
- `garuda.synthesize_rulebook` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.approve_base_rulebook` — Mutating (`GARUDA_MCP_READ_ONLY` gated)

### Knowledge and decision records

- `garuda.docs_graph` — Read-only
- `garuda.docs_ingest` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.query_claims` — Read-only
- `garuda.check_drift` — Read-only
- `garuda.detect_contradictions` — Read-only
- `garuda.explain_claim` — Read-only
- `garuda.verify_claim` — Read-only
- `garuda.draft_adr` — Read-only
- `garuda.propose_decision` — Mutating (`GARUDA_MCP_READ_ONLY` gated)

### Business logic and audits

- `garuda.disambiguate_logic` — Read-only
- `garuda.audit_data_discrepancy` — Read-only
- `garuda.audit_financial_discrepancy` — Read-only
- `garuda.decide_logic_variant` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.reconcile_data_audit` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.reconcile_financial_audit` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.reset_audit_state` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.audit_export` — Read-only

### Contracts, runtime and testing

- `garuda.contract_audit` — Read-only
- `garuda.runtime_reconcile` — Read-only
- `garuda.symbol_test_coverage` — Read-only
- `garuda.test_coverage` — Read-only

### Evidence, workspace and continuity

- `garuda.verify_policy_evaluation` — Read-only
- `garuda.verify_evidence` — Read-only
- `garuda.verify_receipt` — Read-only
- `garuda.create_workspace` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.doctor_diagnose` — Read-only
- `garuda.create_task` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.handoff` — Mutating (`GARUDA_MCP_READ_ONLY` gated)
- `garuda.resume` — Mutating (`GARUDA_MCP_READ_ONLY` gated)

## 6. Evidence interpretation and troubleshooting

| Result | Action |
|---|---|
| ALLOW | Confirm scope and coverage; run required tests and use configured CI. |
| WARN | Inspect warnings and decide according to policy; do not conceal them. |
| REVIEW / INCONCLUSIVE | Identify missing coverage or policy evidence; reindex if appropriate, obtain human review or narrow the claim. |
| BLOCK | Stop the affected change and resolve the finding or request an authorized policy decision. |
| Offline / ambiguous / not found | Check connection, revision, index and identity; do not invent a result. |
| Valid receipt | Record verified integrity and scope, not a blanket safety claim. |

Use [limitations](LIMITATIONS.md) for language/build coverage, one-repository workspaces and unsupported analysis. Use [Talon](TALON.md) for enforcement boundaries, [editions](EDITIONS.md) for commercial availability and [release notes](../RELEASE_NOTES.md) for current verification. Do not assume a commercial preview, planned Knowledge Base or different editor integration is available simply because it is described here.

## 7. Model and client independence

Claude Code, Codex, Cursor and other compatible MCP clients can use the same evidence-oriented workflow. Client capabilities, permissions, tool naming and hooks vary. Use the tools advertised by the connected server, avoid assumptions about undocumented tools, and refresh context after switching models or revisions. The guide does not transfer hidden model state or guarantee identical model decisions.
