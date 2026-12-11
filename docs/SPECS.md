# Garuda Specifications

**Version:** 1.9.15+ (including PRs #105, #106, #108, P11, P12)  
**Document status:** Current-state reference draft

**Updated:** 2026-12-03
**Scope:** Verified repository capabilities, validation boundaries, and explicitly marked future work.

> This document describes Garuda as implemented and verified in the current repository state. A capability is not considered current merely because it appears in a roadmap, design document, dashboard label, or generated artifact.

## Status legend

| Status | Meaning |
|---|---|
| Current | Implemented and verified by code, tests, or reproducible commands |
| Beta | Implemented, but constrained by scope, language, scale, or deployment maturity |
| Experimental | Available with confidence or coverage limitations |
| Planned | Designed or queued; not a current capability |
| Historical | Retained for context and not a current product contract |

## Contents

1. [Product boundary](#1-product-boundary)
2. [System architecture](#2-system-architecture)
3. [Semantic model](#3-semantic-model)
4. [Analyzer capabilities](#4-analyzer-capabilities)
5. [Workspace intelligence](#5-workspace-intelligence)
6. [Documentation and claims](#6-documentation-and-claims)
7. [Runtime verification](#7-runtime-verification)
8. [Policy engine](#8-policy-engine)
9. [Trust and Merkle layer](#9-trust-and-merkle-layer)
10. [MCP surface](#10-mcp-surface)
11. [Agent coordination](#11-agent-coordination)
12. [Workspace Console](#12-workspace-console)
13. [VS Code integration](#13-vs-code-integration)
14. [Tenant and workspace isolation](#14-tenant-and-workspace-isolation)
15. [CLI and HTTP interfaces](#15-cli-and-http-interfaces)
16. [CI/CD integration](#16-cicd-integration)
17. [Observability](#17-observability)
18. [Data and persistence](#18-data-and-persistence)
19. [Security and invariants](#19-security-and-invariants)
20. [Hygiene](#20-hygiene)
21. [Validation and evidence](#21-validation-and-evidence)
22. [Known boundaries](#22-known-boundaries)
23. [Roadmap](#23-roadmap)
24. [Versioning](#24-versioning)
25. [Glossary](#25-glossary)

---

## 1. Product boundary

Garuda is a PostgreSQL-backed semantic software-intelligence and governance system. It analyzes supported source repositories, stores scoped semantic state, correlates documentation and runtime evidence, evaluates policies, exposes query and coordination surfaces, and provides cryptographic verification for persisted governance records.

Garuda is not an autonomous coding agent, model provider, general-purpose agent framework, or compliance certification. Garuda includes **Garuda Talon** (since v1.9.9) (`internal/talon`, `garuda talon`, `bin/garuda-talon`), an active pre-edit and post-edit execution harness that compiles live ADR and YAML policy contracts into coding agent rules, incrementally re-indexes dirty working-tree files, evaluates diff-scoped net-new violations, and runs a supervisor self-repair loop until `ALLOW` is achieved.

### Current product questions

Garuda is designed to answer questions such as:

- What entities and relationships exist in a scoped workspace?
- Which entities call, implement, inherit from, embed, or depend on another entity?
- What documentation claims apply to a workspace?
- What policy outcomes apply to the current state?
- What runtime evidence supports or contradicts a static claim?
- What graph-visible entities are affected by changing a symbol?
- What decisions and revisions exist, and can a persisted decision be independently verified?

### Artifact categories

| Artifact | Current meaning | Examples |
|---|---|---|
| Intent | Statements of what should be true | Policies, ADRs, documented requirements |
| Code | Analyzed implementation state | Packages, types, functions, methods, imports, calls |
| Runtime | Observed execution evidence | Spans, runtime observations, contradictions |
| Governance | Decisions and policy outcomes | Evaluations, decisions, revisions, Merkle records |

### Verification states

| State | Meaning |
|---|---|
| `SUPPORTED` | Available evidence supports the claim within the verified scope |
| `UNVERIFIED` | Evidence is insufficient; this is not proof of failure |
| `CONTRADICTED` | Available evidence conflicts with the claim |

---

## 2. System architecture

```text
Source repositories ── analyze ──> Semantic graph ── query ──> CLI / MCP / HTTP / Console
        │                              │
        └──── documentation claims ────┤
                                       │
Runtime observations ── correlate ────┤
                                       ↓
                                Policy evaluation
                                       ↓
                         Optional committed governance record
                                       ↓
                                Merkle verification
```

| Layer | Responsibility | Current status |
|---|---|---|
| Analyzer | Extract entities and relationships | Current for supported Go, Python, and TypeScript paths |
| Store | Persist tenant, workspace, repository, graph, policy, runtime, and governance state | Current |
| Knowledge layer | Ingest and verify documentation claims | Current within documented formats |
| Runtime layer | Correlate observations and record contradictions | Current with controlled and synthetic evidence boundaries |
| Policy layer | Evaluate declarative policy outcomes | Current |
| Trust layer | Anchor and verify committed records | Current |
| Integration layer | CLI, MCP, HTTP, dashboard, CI, and VS Code surfaces | Mixed; see individual sections |
| Execution harness (`Garuda Talon`) | Active contract compiler, IDE/Git hook installer, diff-scoped guard, and self-repair supervisor loop | Current |

Garuda’s persistent source of truth is PostgreSQL. The pure Hygiene analyzer is deliberately side-effect free and operates on typed in-memory semantic data.

---

## 3. Semantic model

### Entities

Entities represent semantic objects such as packages, files, structs, interfaces, functions, methods, fields, repositories, and workspaces. Entity records include identifiers and source metadata where available, including kind, name, package, file, language, line range, repository, tenant, and workspace.

### Relationships

Relationships are typed graph claims. Current relationship families include:

| Relationship | Meaning |
|---|---|
| `CALLS` | A function or method invokes another function or method |
| `IMPORTS` | A package or module imports another package or module |
| `IMPLEMENTS` | A concrete type satisfies an interface |
| `INHERITS` | A supported inheritance or derivation relationship |
| `EMBEDS` | A struct embeds another type |
| `REFERENCES` | A semantic reference between entities |
| Cross-repository bridge | A supported dependency crossing repository boundaries |

Relationships may carry confidence, resolution status, resolution method, source file, line range, evidence hash, tenant, workspace, and repository metadata.

### Claims and evidence

A documentation claim is a normalized statement extracted from an eligible source. A relationship is evidence about code structure. A runtime observation is evidence from execution. A policy evaluation combines applicable predicates and produces an outcome with evidence references.

Evidence authority is operation-specific. Compiler-backed resolution is stronger than name-only or structural heuristics, and heuristic results must remain identifiable as such.

### Identity and scope

Queries and persisted records use semantic identifiers and explicit tenant/workspace scope. The exact identifier format is an implementation contract of the analyzer and store layers; callers must not substitute display names for scoped identity when an ID is available.

---

## 4. Analyzer capabilities

### Go

Go analysis is compiler-backed within the supported scope. Current analyzer and benchmark coverage includes entities, signatures, receiver identity, type information, interfaces, embedding, generic forms, aliases, variadic signatures, closures, source locations, and call relationships.

Go call relationships can be resolved through `go/types` and carry resolution metadata. Unresolved or heuristic paths must not be presented as equivalent to authoritative compiler resolution.

### Python

Python support (`internal/ast/python`) extracts modules, classes, functions, methods, `IMPORTS`, `INHERITS`, cross-file import aliases (`import X as Y`, `from X import Y as Z`), and class instance method calls (`self.repo.fetch()`, `local_repo.fetch()`) at `0.95` static confidence. Dynamic dispatch and `eval`/`importlib` runtime imports remain outside the authority of static AST analysis and are covered by runtime OpenTelemetry correlation.

### TypeScript

TypeScript support (`internal/ast/typescript`) uses Tree-sitter AST parsing to extract modules, classes, interfaces, functions, arrow functions, methods, `IMPORTS`, `INHERITS`, `IMPLEMENTS`, named/namespace import aliases (`import { X as Y }`, `import * as NS`), `new Class()` instantiations, and cross-file instance method calls at `0.95` static confidence.

### Language status

| Language | Status |
|---|---|
| Go | Current; compiler-backed within supported scope |
| Python | Current; structural + cross-file alias & instance call resolution (`0.95` confidence) |
| TypeScript | Current; Tree-sitter + cross-file alias & instance call resolution (`0.95` confidence) |
| Rust | Planned |
| Java | Beta; Pure-Go AST + Spring/Jakarta DI & Maven/Gradle package import resolution (`0.95` confidence) |
| Elixir | Planned |

### Analysis persistence

The existing `garuda analyze` CLI can analyze repositories and, with the applicable save options, persist semantic results. The current Hygiene command does not trigger analysis or refresh the graph; it reads the already indexed workspace state.

---

## 5. Workspace intelligence

A workspace is a tenant-scoped logical grouping of repositories and semantic state. Workspace queries include repositories, packages, entities, relationships, documentation claims, policies, runtime evidence, decisions, and graph-visible impact.

Current workspace surfaces include:

- Workspace and repository summaries.
- Entity and relationship inspection.
- Search and graph exploration.
- Architectural hubs and centrality summaries.
- Cross-repository bridge summaries.
- Briefing and governance status.
- Impact and blast-radius queries.
- Documentation drift and contradiction views.

### Cross-repository capability

Cross-repository Go dependency resolution is implemented through the workspace model and has been exercised against multi-repository validation data. It remains subject to repository configuration, analyzer coverage, workspace-boundary validation, and scale limits. It is not a universal cross-language dependency guarantee.

### Blast radius versus decision impact

- `garuda.blast_radius` asks what graph-visible entities may be affected if a symbol changes.
- `garuda.get_impact` asks what decision-lineage entities may be affected if a governance decision changes.

These are different evidence sources and must not be treated as interchangeable.

---

## 6. Documentation and claims

Garuda can ingest supported Markdown, ADR, and plain-text documentation. The document parser extracts eligible normative statements according to the contract in [docs/DOCUMENT_FORMATS.md](DOCUMENT_FORMATS.md).

The claim lifecycle is:

```text
discover → extract → normalize → correlate → verify
```

Claims can become `SUPPORTED`, `UNVERIFIED`, or `CONTRADICTED` depending on available evidence. Missing documentation does not automatically prove that implementation is invalid, and missing runtime evidence does not automatically prove that a path is absent.

Documentation-to-code and code-to-documentation drift are distinct queries. Runtime contradictions are a separate evidence class from static drift.

---

## 7. Runtime verification

The repository contains runtime observation and correlation paths for controlled and synthetic evidence. These paths can associate observations with semantic entities, record verification changes, and create contradiction records.

Runtime verification can support:

- Trace and span ingestion.
- Entity correlation.
- Runtime observation storage.
- Contradiction registration.
- Verification-state updates.
- Governance and dashboard reporting.

The current evidence does not justify claiming universal production coverage, continuous autonomous correlation, or complete dynamic behavior discovery. `SUPPORTED` means supported within the applicable workspace, source, and verification scope.

---

## 8. Policy engine

Policies express organizational intent as declarative rules over a tenant and workspace.

### Predicate families

Current policy predicates include all 9 deterministic SQL and recursive CTE evaluators (with `scope.package` and `scope.pattern` filtering enforced):

- `entity_exists` — entity kind, name regex, and export filter.
- `claim_exists` — direct relationship filter (`CALLS`, `IMPORTS`, `IMPLEMENTS`, `INHERITS`, `EMBEDS`).
- `transitive_claim_exists` — multi-hop recursive CTE (`WITH RECURSIVE call_path`) up to `max_depth` hops.
- `layer_violation` — architectural boundary enforcement between `from_layer` and `to_layer` package regexes.
- `cycle_exists` — circular package dependency detection (`WITH RECURSIVE cycle_search`).
- `blast_radius_exceeds` — inbound caller fan-in threshold gate (`max_callers`).
- `contradiction_exists` — unresolved runtime or decision contradiction gate.
- `verification_missing` — flags exported functions/methods lacking `SUPPORTED` runtime evidence.
- `language_matches` — scopes rules to `go`, `python`, or `typescript`.

### Outcomes

| Outcome | Meaning |
|---|---|
| `ALLOW` | No applicable blocking condition was found |
| `WARN` | A non-blocking concern was found |
| `REVIEW` | Additional review is required |
| `BLOCK` | The evaluated policy requires the governed action to stop or be rejected |

### Preview and committed evaluation

CLI policy evaluation is preview by default. Add `--save` to persist and anchor the evaluation. `--reconcile` retires active policy rows whose YAML source is absent and requires `--save`.

The MCP `garuda.policy.evaluate` tool is preview-only by design and does not persist or anchor a decision.

### CLI examples

```bash
garuda policy validate ./policies
garuda policy evaluate ./policies
garuda policy evaluate ./policies --save
garuda policy evaluate ./policies --fail-on-block
```

Policy evaluation is not itself a merge engine. An `ALLOW` result does not authorize arbitrary automatic merging unless a separate integration explicitly defines and enforces that behavior.

---

## 9. Trust and Merkle layer

The Merkle layer anchors persisted governance records and supports independent verification of their inclusion and integrity.

It can establish that a recorded payload was included in a particular ledger state and that the proof recomputes under the applicable canonical encoding and verification rules.

It does not establish that:

- The semantic graph is complete.
- The analyzer is correct for every language.
- The policy is substantively correct.
- The source code is safe.
- Runtime observations cover every production path.

Useful commands include:

```bash
garuda policy verify <evaluation-id>
garuda verify
```

The canonical trust and invariant contracts are documented in the ADRs and [docs/invariants.md](invariants.md).

---

## 10. MCP surface

### Transport and initialization

Garuda exposes MCP over line-delimited JSON-RPC on standard input and output. The current verified initialization response uses protocol version `2025-06-18`.

### Current tools

The current catalog contains **60 tools** (plus `prompts/list` -> `garuda.architectural_contract` and `resources/list` -> `garuda://workspace/contract`, `garuda://workspace/adr-guardrails`) across Active Talon enforcement, session, graph, governance, and coordination groups.

| Group | Tools |
|---|---|
| Active Talon harness | `garuda.talon_pre_edit`, `garuda.talon_verify_edit` |
| Session context | `garuda.briefing` |
| Graph exploration | `garuda.entities`, `garuda.find_entity`, `garuda.inspect`, `garuda.neighbors`, `garuda.subclasses`, `garuda.implementers`, `garuda.blast_radius`, `garuda.query_claims`, `garuda.query` |
| Governance | `garuda.policy.list`, `garuda.policy.evaluate`, `garuda.verify_policy_evaluation`, `garuda.governance.status`, `garuda.check_drift`, `garuda.get_lineage`, `garuda.get_impact`, `garuda.detect_contradictions`, `garuda.propose_decision` |
| Coordination | `garuda.handoff`, `garuda.resume` |

The precise JSON schemas are defined by the server’s tool registry and should be discovered with `tools/list`; clients should not assume that a prose document is the schema authority.

### Mutation boundary

The current mutating tools are:

- `garuda.propose_decision`.
- `garuda.handoff`.
- `garuda.resume`.

`garuda.policy.evaluate` is a preview operation. Hygiene is not currently an MCP tool.

### Verification

The dependency-free reference verifier currently reports:

```text
63/63 checks passed
```

The verification suite covers initialization, tool discovery, protocol behavior, representative graph queries, negative paths, handoff/resume responses, unknown-tool behavior, and clean shutdown. It is not a complete proof of every tool’s semantic correctness.

Verified client categories include Cursor, Claude Desktop, Codex CLI, and the in-repository reference implementation.

---

## 11. Agent coordination

Garuda supports task and checkpoint coordination through transactional handoff and resume paths. It does not provide model inference, agent planning, sandbox execution, or autonomous code merging.

`garuda.handoff` transfers task ownership and creates a checkpoint under the applicable store transaction. `garuda.resume` restores and consumes a checkpoint; replaying a consumed checkpoint returns a structured failure rather than restoring it twice.

The handoff path uses Serializable transaction semantics and has regression coverage for repeated handoffs and happy-path MCP invocation.

**Garuda Talon (`internal/talon`)** is part of the verified v1.9.9 product contract. It provides:
- `CompileContract`: synthesizes live workspace ADRs (`document_claims`), YAML policies (`policies/*.yaml`), and top high-blast-radius hubs into `.garuda/TALON_CONTRACT.md`.
- `InstallHooks`: configures `.cursor/rules/garuda-talon.mdc` (`alwaysApply: true`), `.cursor/mcp.json` (`GARUDA_TALON_ENFORCE=true`), `CLAUDE.md`, `.claude/settings.json` (`PostToolUse` hook running `garuda talon guard --hook`), `AGENTS.md`, `.windsurfrules`, and `.git/hooks/pre-commit` + `commit-msg`.
- `RunGuard` & `RunHarnessLoop`: runs incremental AST re-indexing on dirty files, maps git diff hunks (`internal/diff`) to affected AST entities, evaluates net-new vs. baseline policy violations (`DiffScopeFilter`), and emits a deterministic Self-Repair Prompt on `BLOCK`.

---

## 12. Workspace Console

The tenant-facing dashboard is served at `/dashboard` under session-cookie authentication in the current web application.

Current dashboard families include:

- Workspace statistics and repository state.
- Search and graph exploration.
- Governance and policy state.
- Evidence and verification state.
- Decision history and lineage.
- MCP session activity where the corresponding data is available.

The dashboard is a presentation surface over scoped API and store queries. A dashboard label is not, by itself, evidence that an underlying metric or workflow is fully instrumented.

---

## 13. VS Code integration

The repository contains a VS Code extension under `vscode-extension/` for Garuda workspace exploration and architecture-oriented diagnostics.

The extension includes commands and views for workspace refresh, graph visualization, ledger state, and contradiction or architecture diagnostics according to the current extension manifest and compiled surface.

The extension is not an autonomous code-writing agent. It depends on the configured Garuda CLI, daemon, database, or MCP/API path appropriate to the installed version.

Current documentation must distinguish shipped commands from planned diagnostic expansion. Do not describe every future Hygiene finding as an existing IDE diagnostic.

---

## 14. Tenant and workspace isolation

Tenant isolation is enforced at the server and store boundaries, not by environment variables alone.

The required pattern is:

```text
resolve tenant
    ↓
resolve workspace within tenant
    ↓
apply tenant/workspace predicates to every scoped query
    ↓
return only authorized scoped state
```

Workspace names are not authorization boundaries. Same-named workspaces in different tenants must remain distinct. Cross-tenant reads must not return another tenant’s workspace, entities, relationships, policies, decisions, or runtime evidence.

The current codebase includes tenant and workspace isolation tests across API, store, benchmark, MCP, and workspace-resolution paths. New surfaces must reuse the established scope-resolution contract.

---

## 15. CLI and HTTP interfaces

### CLI families

The CLI contains commands for:

- Workspace and repository management.
- Repository analysis and semantic persistence.
- Entity, graph, and inspection queries.
- Summary, briefing, impact, and semantic diff workflows.
- Documentation ingestion and verification.
- Policy validation, preview, persistence, and proof verification.
- CI checks and contradiction gates.
- Agent coordination.
- Dashboard or development operation.
- Report-only static Hygiene.

Use command help as the authoritative flag reference:

```bash
garuda <command> --help
```

### HTTP and OpenAPI

The HTTP surface contains authentication, dashboard, workspace, graph, decision, policy, runtime, checkpoint, handoff, resume, and operational routes according to the current server and `openapi.yaml`.

The exact route contract belongs to the generated or maintained OpenAPI and handler definitions. Do not infer route availability from dashboard navigation alone.

---

## 16. CI/CD integration

Current CI-oriented capabilities include semantic analysis, policy gating, contradiction checks, and impact-oriented reporting.

| Capability | Current interface |
|---|---|
| Unified change-control gate | `garuda check` with `--save --fail-on-block` (and `--json`) |
| Breaking-change gate | `garuda ci` with `--block-on-break` |
| Policy threshold gate | `garuda policy evaluate` with `--fail-on-block` |
| Contradiction gate | `garuda ci check` with `--fail-on-contradiction` |
| Impact reporting | CLI impact and graph reports; provider-specific PR annotations are not part of the verified current contract |

Example:

```bash
./bin/garuda ci check --fail-on-contradiction=true
./bin/garuda policy evaluate ./policies --fail-on-block
```

The current CLI contract does not include `--format github`. The verified policy gate is `--fail-on-block`; do not use provider-specific GitHub annotation flags unless a future release implements and verifies them.

---

## 17. Observability

Current observability spans product evidence, runtime records, agent coordination, and server diagnostics. The exact availability depends on the deployed path and migrations applied.

Supported or implemented observability areas include:

- Request IDs and structured logs where configured.
- Runtime observations and correlation metadata.
- Contradiction records.
- MCP session and tool-call data where the corresponding tables and write path are enabled.
- Dashboard evidence and governance state.
- Error and query instrumentation where present in the deployment.

The system should not be documented as collecting arbitrary agent prompts or free-form business context. Whitelisted argument summaries and scoped operational records are the safer contract.

---

## 18. Data and persistence

PostgreSQL stores the persistent truth substrate. Major domains include:

- Tenants, users, sessions, and memberships.
- Workspaces and repositories.
- Entities and claims.
- Cross-repository edges.
- Documents and document claims.
- Runtime observations and contradictions.
- Policies, evaluations, decisions, revisions, and lineage.
- Agent tasks, checkpoints, and handoffs.
- Merkle roots, blocks, evidence, and proofs.
- Budgets and operational records.

Migration order and idempotency matter. Existing migration naming must be reviewed where numeric prefixes are duplicated.

Hygiene findings are currently ephemeral CLI results. There is no current persisted Hygiene finding table, baseline store, suppression store, or observation lifecycle.

---

## 19. Security and invariants

The canonical invariant contract is [docs/invariants.md](invariants.md). This document records the practical boundaries relevant to current interfaces.

- Scope is enforced at server/store boundaries.
- Tenant and workspace IDs must remain attached to scoped records.
- Mutating handoff and resume paths must preserve transaction semantics.
- Merkle verification must fail rather than silently validate altered content.
- Heuristic relationships and findings must remain identifiable as heuristic or advisory.
- Preview policy evaluation must not persist or anchor.
- New integrations must not bypass the existing scope and authority model.
- Environment variables select context but do not replace authorization.
- A report-only command must not mutate the graph or source tree.

### No external dependency for core integrity

The Merkle and semantic core do not require an LLM provider. MCP clients and future harnesses are external integration layers, not part of the cryptographic integrity primitive.

### Autonomous harness boundary

No current release guarantee is made for sandbox escape prevention, automatic remediation, automatic merge, loop prevention, or LLM reasoning correctness. Those belong to a separate execution-harness design and validation arc.

---

## 20. Hygiene

Hygiene is the current report-only static-analysis capability described in [docs/hygiene.md](hygiene.md).

### Commands

```bash
garuda hygiene .
garuda hygiene . --json -o hygiene.json
garuda ponytail .
```

`garuda ponytail` is a deprecated compatibility alias. Both commands use the same pure `internal/hygiene` analyzer and produce equivalent reports.

### Findings

| Finding | Current meaning | Not proof of |
|---|---|---|
| Static unreferenced candidate | Non-package, non-file entity has no incoming relationship in the indexed graph | Dead code or safe removal |
| Duplicate symbol-name candidate | Non-empty symbol name appears in multiple packages | Duplicated implementation |
| Standard-library alternative | Name contains `Contains` or `Sort` and matches a naming heuristic | Replaceable implementation |

### JSON compatibility

The CLI preserves the existing top-level fields:

```text
dead_code
duplications
stdlib_alternatives
summary
total_entities
total_relationships
```

The internal category names are more precise than the legacy JSON field names. `dead_code` is retained as a compatibility field but contains advisory static unreferenced candidates.

### Scope and behavior

Hygiene reads the resolved tenant/workspace graph and performs pure in-memory classification. It does not refresh analysis, persist findings, write source files, create decisions, anchor records, suppress findings, create baselines, expose an MCP tool, or merge code.

Malformed untyped graph rows with missing, non-string, or empty `from`, `to`, or `type` fields are skipped by the CLI adapter. Findings are deterministically sorted. The analyzer does not mutate its input slices or external state.

### Reference measurement

A verified reference run against `go-validation-10` measured:

```text
Entities: 22905
Relationships: 40956
Static unreferenced candidates: 11919
Duplicate symbol-name candidates: 1480
Standard-library alternatives: 59
```

These are counts for one indexed snapshot, not defect counts or quality scores.

### Future Hygiene work

Planned or undecided work includes:

- Analysis freshness metadata.
- Read-only MCP exposure.
- Persisted observations.
- Suppression and baseline semantics.
- VS Code finding lifecycle.
- Higher-confidence unused-import and over-scoped-file analysis.

None of these should be inferred from the current CLI.

---

## 21. Validation and evidence

### Repository verification

The current Hygiene arc has been verified with:

```bash
gofmt -d ...
go test ./... -count=1
go build ./...
go vet ./...
```

The exact command list and current measured outputs should be recorded in `EVIDENCE.md` when the evidence corpus is updated.

### MCP verification

```bash
WORKSPACE=go-validation-10 python3 scripts/mcp_verify.py
```

The current recorded reference result is:

```text
63/63 checks passed
```

### Evidence discipline

A capability claim should identify:

- The code or command that provides it.
- The test or reproducible run that verifies it.
- The tenant, workspace, corpus, or fixture scope.
- Whether the claim is current, beta, experimental, planned, or historical.
- What the evidence does not establish.

---

## 22. Known boundaries

- A graph is not a complete runtime model.
- Missing incoming references are not proof of dead code.
- Repeated names are not proof of duplicated code.
- A naming heuristic is not a refactoring proof.
- `UNVERIFIED` is not false, dead, or broken.
- A policy `ALLOW` is not automatically a merge authorization.
- A Merkle proof does not prove semantic completeness.
- An MCP protocol pass does not prove every semantic result is correct.
- Tenant isolation must be enforced by the server and store, not configuration strings alone.
- A dashboard panel does not prove that every underlying metric is fully instrumented.
- The current system is not an autonomous execution harness.
- The current system does not provide universal language coverage or complete dynamic call-graph resolution.

---

## 23. Roadmap

The following are planned or require a separate design and verification arc:

1. Hygiene evidence and contract expansion.
2. Optional read-only Hygiene MCP exposure.
3. Analysis freshness and workspace reanalysis contract.
4. External read-only MCP execution harness.
5. Patch artifacts and disposable worktrees.
6. Sandboxed single-agent execution loop.
7. Durable harness state and replay.
8. Human review and explicit merge authorization.
9. Multi-agent orchestration after the single-agent path is reliable.
10. Suppression, baselines, and persisted Hygiene observations.
11. Expanded language analyzers and larger multi-repository benchmarks.

The execution harness must not bypass Garuda’s tenant, workspace, evidence, policy, and transaction boundaries.

---

## 24. Versioning

Garuda has independent compatibility surfaces:

| Surface | Compatibility concern |
|---|---|
| Semantic model | Entity, relationship, claim, and identity representation |
| Analyzer | Language resolution and evidence behavior |
| Database | Ordered migrations and persisted state |
| Merkle layer | Canonical encoding, roots, blocks, proofs, and verification |
| MCP | Protocol version, tool names, input schemas, and response shapes |
| CLI | Commands, flags, JSON fields, output, and exit codes |
| HTTP/OpenAPI | Routes, schemas, authentication, and response behavior |
| VS Code | Commands, settings, views, diagnostics, and daemon compatibility |
| Hygiene | Finding kinds, advisory semantics, report fields, and alias behavior |

Breaking changes should state which surface changed, how compatibility is handled, and how the change was verified.

---

## 25. Glossary

| Term | Definition |
|---|---|
| Entity | A typed semantic object such as a package, function, type, method, or field |
| Relationship | A typed graph connection between entities |
| Claim | A normalized statement extracted from intent or documentation |
| Evidence | Source, runtime, semantic, or cryptographic material supporting a claim or decision |
| Supported | Evidence supports a claim within a defined scope |
| Unverified | Evidence is insufficient to establish a claim |
| Contradicted | Evidence conflicts with a claim |
| Workspace | Tenant-scoped grouping of repositories and semantic state |
| Tenant | Isolation and ownership boundary for users, workspaces, policies, and evidence |
| Blast radius | Graph-visible impact of changing a symbol |
| Decision impact | Lineage-visible impact of changing a governance decision |
| Policy evaluation | Applying policies to a scoped workspace state |
| Merkle root | Cryptographic summary of a ledger state |
| Inclusion proof | Proof that a record belongs to a committed Merkle state |
| Runtime observation | Recorded execution or telemetry evidence |
| Hygiene candidate | Advisory static finding requiring human or downstream analysis |
| Checkpoint | Persisted state used to transfer or resume agent work |
| Handoff | Transactional transfer of task ownership |
| MCP | Model Context Protocol interface for AI clients |
| Control Plane | Operator-facing platform surface distinct from the tenant Workspace Console |

---

## Evidence index

- [`README.md`](../README.md) — product overview.
- [PLAYBOOK.md](../PLAYBOOK.md) — installation and operational workflows.
- [EVIDENCE.md](../EVIDENCE.md) — validation corpus and methodology.
- [docs/CAPABILITIES.md](CAPABILITIES.md) — capability matrix.
- [docs/hygiene.md](hygiene.md) — Hygiene command and report contract.
- [docs/DOCUMENT_FORMATS.md](DOCUMENT_FORMATS.md) — documentation ingestion contract.
- [docs/invariants.md](invariants.md) — invariant contract.
- [docs/adr/](adr) — architecture decision records.
- [scripts/mcp_verify.py](../scripts/mcp_verify.py) — MCP reference verifier.
- [openapi.yaml](../internal/api/openapi.yaml) — HTTP contract.
- [vscode-extension/](../vscode-extension) — VS Code integration.

---

<p align="center">
  <strong>Garuda</strong><br>
  Analyze · Verify · Govern
</p>

---

## 26. v1.9.9 Deterministic Build-Context Provenance, Docs-to-Code Lineage & Universal Provisioning Specification

### 26.1 Polyglot `BuildContext` Canonical Hashing (`internal/analyzer/build_context.go`)
Every static analysis graph and policy evaluation depends not only on source file contents, but on the compiler/interpreter build context that selects which files and conditional branches participate in compilation. Garuda `v1.8.1` formalizes this via `analyzer.BuildContext`:
1. **Go Build Context (`go/build.Context`)**: Evaluates `//go:build`, `// +build`, filename OS/Arch suffixes (`_linux.go`, `_darwin.go`, `_windows.go`, `_amd64.go`, `_arm64.go`), and `cgo` constraints before AST parsing.
2. **Checkout-Path-Invariant Package Cache Fingerprint (`computeFilesFingerprint`)**: Computes a deterministic SHA-256 digest over sorted repository-relative file paths (`filepath.Rel(repoRoot, filePath)`), file byte lengths, and content hashes—plus `GOOS`, `GOARCH`, `CGO_ENABLED`, and sorted `-tags`—ensuring `TestDoubleRunDeterminism` holds across any checkout directory or CI runner.
3. **RFC 6962 Merkle Leaf Binding (`internal/merkle/canonical.go`)**: When a governance evaluation is persisted (`--save`), the canonical Merkle leaf payload includes `Evidence.BuildContext` (`receipt_hash`, `graph_fingerprint`, `commit_sha`, `target_os`, `target_arch`, `cgo_enabled`, `build_tags`, `reproduce_command`) so cryptographic inclusion proofs attest to both the policy verdict and the exact build configuration under which it was evaluated.

### 26.2 4-Tier Docs, Specs & Guardrails Lineage Model (`internal/api/dashboard_docs_talon.go`)
Garuda connects prose documentation to executable AST enforcement across four explicit graph tiers:
- **Tier 1 (`doc`)**: Ingested Markdown ADRs, Design Specs, System Invariants, YAML Policy files, and `.garudarules`.
- **Tier 2 (`rule`)**: Normative clauses (`MUST`, `MUST_NOT`, `DENY`, `BLOCK`, `REVIEW`, `INVARIANT`) extracted with source document provenance and confidence scores.
- **Tier 3 (`guardrail`)**: Active policy engine predicates (`layer_violation`, `cycle_exists`, `blast_radius_exceeds`, `contradiction_exists`, etc.) enforcing those clauses.
- **Tier 4 (`symbol` / `package`)**: Concrete AST entities matched by package regex, symbol pattern, or explicit claim references.

### 26.4 One-Command Provisioning, IPv4 Database Resolution & Schema Hardening
1. **Windows PowerShell 5.1 Pure-ASCII Invariant (`install.ps1` & `setup.ps1`)**: Windows PowerShell 5.1 interprets scripts without a UTF-8 BOM using the legacy `CP1252` codepage, where multi-byte UTF-8 sequences containing `0x93`/`0x94` are tokenized as closing smart quotes. Both `install.ps1` and `setup.ps1` enforce a strict 7-bit ASCII invariant, wrap native binary invocations (`git`, `initdb`, `pg_ctl`, `docker`) in `cmd.exe /c` helpers so informational `stderr` output never triggers a terminating `NativeCommandError`, and use native `System32\curl.exe` and `System32\tar.exe` with `$ProgressPreference = "SilentlyContinue"`.
2. **Pre-Built Portable PostgreSQL 16 & Explicit IPv4 `127.0.0.1:5433` Binding (`setup.sh`, `cmd/garuda/init_cmd.go`, `internal/config/env.go`)**: When PostgreSQL is not running on `127.0.0.1:5433` and Docker is unavailable, `setup.sh` downloads pre-built Portable PostgreSQL `16.4.0` binaries (`darwin-arm64v8`, `darwin-amd64`, `linux-amd64`, `linux-arm64v8`) into `~/.garuda/runtime/postgres/bin`, initializes `~/.garuda/data/pg` with `LC_ALL=C LANG=C initdb --no-locale -E UTF8`, isolates Unix sockets in `~/.garuda/data/run` (`chmod 700`), and normalizes `@localhost:` to `@127.0.0.1:` in `config.ResolveDBURL()`.
3. **Portable Go Matching `go.mod`**: When no suitable Go is installed, `setup.sh` and `setup.ps1` download the Go version named by the `toolchain` (or `go`) line of `go.mod`, so the Go command never needs a second toolchain download during compilation. An installed Go 1.21 or newer is used as is and fetches the exact toolchain by itself.
4. **Canonical Schema Hardening (`migrations/095_data_logic_audit_ledger_and_hygiene*.sql`)**: Ensures idempotent schema alignment across `workspaces`, `repositories`, `entities`, `relationships`, and `cross_repo_edges`, while `cmd/garuda-mcp/tools_graph.go` provides case-insensitive/suffix entity resolution and `resolveTopClaimTarget` fallback for `garuda.implementers` and `garuda.subclasses`.


---

## 27. Human-in-the-Loop Weighted Logic, 3-Tier Surface Criticality, Financial Data Audit & Auto-Rulebook Specification

Business-logic audit boundaries: compare two explicitly supplied amounts; candidate symbols, team-context weights and fan-in require human validation. Do not infer arbitrary formula semantics, authoritative team ownership, root cause or financial correctness. Sample data is opt-in and not live evidence. See the Data & Logic Audit guide.

The schema supports recorded evidence and decisions; schema fields do not by themselves prove semantic inference or authorization.

### 27.1 Relational Schema (`migrations/093_human_in_the_loop_audit_rulebook.sql`)
Garuda adds four PostgreSQL tables supporting human-in-the-loop business logic and financial governance:
1. **`surface_criticality_tiers`**: Stores tenant- and workspace-scoped surface classifications (`HIGH_SEVERE`, `MEDIUM`, `LOW`), package/symbol regex patterns, caller counts, and policy actions (`HUMAN_FREEZE_DO_NOT_TOUCH`, `HUMAN_TRADE_OFF_REVIEW`, `ALLOW_WITH_INFO`).
2. **`logic_variants_registry`**: Stores competing multi-team formula implementations (`concept_name`, `team_scope`, `variant_id`, `symbol_name`, `file_path`, `formula_expression`), dynamic `0.00–1.00` weights (`calculated_weight`), `severity_tier`, `blast_radius_callers`, and human approval state (`AWAITING_HUMAN_DECISION`, `APPROVED_BY_HUMAN`, `FROZEN_SEVERE_DO_NOT_TOUCH`).
3. **`financial_audit_reconciliations`**: Records cross-team metric discrepancies (`metric_name`, `team_a_value_raw`, `team_b_value_raw`, `variance_ratio`, `discrepancy_type`, `root_cause_ast_trace`, `audit_status`, `reconciled_by`, `reconciled_at`).
4. **`synthesized_rulebooks`**: Persists auto-synthesized and human-approved Base Rulebooks (`version_tag`, `status`, `markdown_content`, `rules_json`, `approved_by`, `approved_at`, `merkle_hash`).

### 27.2 Extended MCP Surface (60 current tools) (`cmd/garuda-mcp`)
`bin/garuda-mcp` exposes 60 tools (47 read-only, 13 mutating) over stdio JSON-RPC 2.0 (`protocolVersion: "2025-06-18"`), adding 12 tools in `v1.9.9`: `garuda.disambiguate_logic`, `garuda.decide_logic_variant`, `garuda.audit_financial_discrepancy`, `garuda.reconcile_financial_audit`, `garuda.synthesize_rulebook`, `garuda.approve_base_rulebook`, `garuda.criticality_tiers`, `garuda.docs_graph`, `garuda.docs_ingest`, `garuda.doctor_diagnose`, `garuda.build_matrix_check`, and `garuda.hygiene_report`. Every tool is registered in `toolArgWhitelist` and verified by `TestToolArgWhitelistCoversAllTools` and `scripts/mcp_verify.py` (`63/63` checks).

## 28. Evidence coverage, impacted entities and embedded migrations (v1.9.12 to v1.9.13)

### 28.1 Evidence coverage (`internal/talon/coverage.go`)

In diff mode (`--diff`, `--staged`, `--files`), `garuda check --json` and `garuda talon guard --json` carry an `evidence_coverage` object:

| Field | Meaning |
| :--- | :--- |
| `changed_files_total`, `changed_files_analyzed` | Changed files, and those that matched indexed entities in an analysed language |
| `languages_analyzed` | Languages of the analysed changed files |
| `unresolved_files` | Changed source files not found in the indexed graph (new or moved since the last index) |
| `unsupported_code_files` | Changed code in languages Garuda does not analyse yet |
| `non_code_files` | Docs, config and data files: counted, never lowering coverage |
| `graph_available` | Whether the diff was resolved against the graph and the impact index loaded |
| `policies_evaluated`, `policy_decisions` | Policy count and decisions by outcome |
| `gaps` | One plain-language line per reason coverage is not complete |
| `verdict` | `COMPLETE`, `PARTIAL` or `INCONCLUSIVE` |

`COMPLETE`: every changed source file resolved and every policy decided (docs-only changes included). `PARTIAL`: some code unresolved or unanalysed, or some policies `INCONCLUSIVE`. `INCONCLUSIVE`: no changed code could be analysed, the diff could not be read, or every policy was `INCONCLUSIVE`. The computation is a pure function with unit tests; the JSON keys of both outputs are pinned by contract tests.

### 28.2 Impacted entities (`internal/impact/summary.go`)

`garuda check --json` lists `impacted_entities`: `name`, `package`, `kind`, repository-relative `file`, `severity`, `depth` and `confidence`, deduplicated across touched symbols (most severe, then shallowest, then most confident path wins), ordered by severity, depth and name, capped at 200 with `impacted_entities_truncated`. `affected_entities` keeps the full count. Impacted callers carry their file paths, and entity metadata from different edges is merged rather than overwritten.

### 28.3 Migrations

The SQL schema is embedded in every binary. `Migrate` always applies the embedded migrations; `GARUDA_MIGRATIONS_DIR` is the only way to apply files from disk. A `migrations/` folder in the working directory, which usually belongs to the repository being analysed, is never applied. Migration failures in `check`, `analyze` and `talon` are printed as warnings.

### 28.4 Determinism and document ingestion

The impact report's `evidence_root` is computed over sorted findings without the random report ID, so the same change always produces the same root. `garuda docs ingest` reads `.md`, `.markdown`, `.txt`, `.rst` `.docx` (headings, lists and text from `word/document.xml`) and `.pdf` (text in page order, with a standard-library extractor; scanned and encrypted PDFs are refused with a clear message).

---

## 29. MCP over HTTP, OAuth 2.1, Workspace Keys and Path Confinement (v1.9.15 & PRs #105–#106)

### 29.1 Streamable HTTP Transport (`garuda-mcp --http`, `cmd/garuda-mcp/http_transport.go`)
`garuda-mcp --http [addr]` serves all registered MCP tools over Streamable HTTP (protocol `2025-06-18`) at `http://127.0.0.1:8096/mcp` by default so AI clients can connect by URL instead of spawning a local stdio process.

- **Local-only default & TLS**: Listening on any non-loopback address (or accepting non-localhost `Host` headers through a tunnel/proxy) requires `GARUDA_MCP_HTTP_TOKEN`. Direct HTTPS is supported via `GARUDA_MCP_HTTP_TLS_CERT` and `GARUDA_MCP_HTTP_TLS_KEY`.
- **Session lifecycle**: Each HTTP session maintains independent orientation state and expires after 30 minutes of inactivity. Browser origins outside localhost are rejected unless listed in `GARUDA_MCP_HTTP_ALLOWED_ORIGINS`.
- **Tenant & workspace pinning (`cmd/garuda-mcp/http_scope.go`)**: `GARUDA_MCP_HTTP_TENANT_ID` and `GARUDA_MCP_HTTP_WORKSPACES` enforce server-wide scope boundaries, refusing tool calls that reference any other tenant or workspace.

### 29.2 OAuth 2.1 Sign-In & Scoped Workspace Keys (`cmd/garuda-mcp/http_oauth.go`, `http_credcmd.go`)
- **OAuth 2.1 for cloud web clients**: When `GARUDA_MCP_HTTP_TOKEN` is set, `garuda-mcp --http` exposes RFC 9728 protected-resource metadata, RFC 8414 authorization-server metadata, RFC 7591 dynamic client registration, authorization-code flow with PKCE (`S256`), and refresh tokens. During consent, the operator authenticates with the admin token and binds the granted token to a single workspace. Static client credentials can be provisioned via `garuda-mcp oauth-client create`.
- **Workspace keys**: `garuda-mcp keys create --workspace <name> [--days N]` issues HMAC-signed credentials scoped to a single workspace without exposing the admin token. All keys, OAuth clients, codes, and tokens are signed with `GARUDA_MCP_HTTP_SECRET` (or `~/.garuda/mcp-http-secret`), so rotating or deleting the secret revokes all issued credentials immediately without a database table.

### 29.3 Path Confinement (`cmd/garuda-mcp/pathguard.go`)
Because MCP-over-HTTP receives file and directory arguments over the network, every path-accepting MCP tool resolves paths through `confinePath` / `confineToAny` against allowed roots (the active workspace, the repository root, `~/.garuda/repos`, and `GARUDA_MCP_ALLOWED_ROOTS`). Symlinks are evaluated on the nearest existing ancestor before appending non-existent trailing segments, preventing symlink escape through directories that do not exist yet.

---

## 30. Coverage-Gated Outcomes, Folder/PDF Ingest, PDF Reports and CLI Contract (v1.9.15 & PR #106)

### 30.1 Coverage-Gated Verdicts (`internal/talon/coverage_gate.go`)
Evidence coverage (`COMPLETE`, `PARTIAL`, `INCONCLUSIVE`) now governs the effective verdict across `garuda check`, `garuda talon guard`, `garuda.talon_verify_edit`, and the GitHub Action (`action.yml`):

| Mode (`--coverage-gate` / `GARUDA_COVERAGE_GATE`) | Behaviour |
| :--- | :--- |
| `standard` *(default)* | Raises `ALLOW` or `WARN` to `REVIEW` when coverage is `INCONCLUSIVE`, or when `PARTIAL` is caused by unanalysed changed code. |
| `strict` | Raises any `PARTIAL` coverage to `REVIEW` and any `INCONCLUSIVE` coverage to `BLOCK`. |
| `report` | Records coverage fields without modifying `policy_outcome`. |

JSON outputs include `policy_outcome` (raw policy decision), `coverage_gate`, and `--fail-on-review` support.

### 30.2 Multi-Format Folder & PDF Ingestion (`internal/knowledge/pdftext.go`)
`garuda docs ingest` and `garuda.docs_ingest` support `.md`, `.markdown`, `.pdf`, `.docx`, `.txt`, and `.rst`. Setting `recursive: true` walks subfolders (capped at 500 files, skipping hidden directories, `node_modules`, and `vendor`) while staying confined inside the root folder and reporting skipped files with reasons. PDF text extraction uses only the Go standard library (page order, Flate/ASCII85 streams, object streams, and `ToUnicode` font maps); scanned or encrypted PDFs are skipped with an explicit reason.

### 30.3 Workspace PDF Reports & Agent CLI Contract (`internal/report/`, `.garuda/CLI_CONTRACT.md`)
- **PDF audit export**: `GET /api/v1/dashboard/report.pdf` (and the dashboard **Download report** action) renders a deterministic PDF workspace report summarizing scale, languages, highest-centrality risky code, extracted document rules and verdicts, and omitted documents.
- **CLI contract for terminal agents**: `garuda talon init` writes `.garuda/CLI_CONTRACT.md` documenting exact pre-edit and post-edit `garuda ... --json` commands and verdict semantics; `cmd/garuda/cli_contract_test.go` verifies every referenced command and flag exists.

---

## 31. Editions and Offline Ed25519 Access Keys (PR #108, `docs/EDITIONS.md`, `docs/ACCESS_KEYS.md`)

Garuda's local engine remains free and open source under Apache 2.0. Paid/early-access editions (**Garuda Teams** and **Garuda Harness**, with **Garuda Enterprise** planned) are surfaced in the dashboard **Upgrade** section alongside a **Compare plans** view and unlocked offline via Ed25519-signed access keys (`glk1.` prefix):

- **Zero-network verification (`internal/license/`)**: Keys are verified locally against Ed25519 public keys compiled into the release (`internal/license/trusted_keys.go`). Tampered, untrusted, or expired keys are refused with a plain reason; nothing is phoned home.
- **Storage & precedence**: Stored at `~/.garuda/license.key` (`0600`) or supplied via `GARUDA_LICENSE` (which takes precedence and makes dashboard `POST`/`DELETE` return `409`).
- **CLI & API**: `garuda license status | activate | remove` and `GET / POST / DELETE /api/v1/dashboard/license` (authenticated dashboard session required; responses never echo the raw key).

---

## 32. Phase P11 (Change History) and Phase P12 (Onboarding Briefs & Draft ADRs)

### 32.1 Phase P11 — Change History (`internal/history/`, `cmd/garuda/history_cmd.go`, `migrations/105_change_history_and_rule_trends.sql`)
- **Bounded incremental git window**: `history.ScanWindow` reads at most `MaxCommits` (default `200`, hard cap `2000`) or an incremental range `SinceCommit..HEAD`, storing per-workspace watermarks in `workspace_history_cursors`.
- **Git-blame finding attribution**: `history.AttributeFinding` runs `git blame --porcelain` on a finding's `file:line` to return the exact introducing commit SHA, RFC 3339 date, and summary (`verified_method: "git_blame"`).
- **Author privacy default**: Commit author names and emails are **omitted by default** across CLI (`garuda history`), Go API, and MCP (`garuda.change_history`) unless `include_authors=true` / `--include-authors` is explicitly requested.
- **Rule-violation trends & historical decisions**: `history.ComputeRuleTrends` tracks when each written rule in `rule_violation_history` was first broken and classifies its trend (`clean`, `worsening`, `improving`, `stable`, `resolved`); `ExtractDecisionsFromCommits` and `ExtractDecisionsFromDocs` link decisions recorded in commit messages and `docs/adr/` back to their exact source reference.

### 32.2 Phase P12 — Onboarding Briefs & Human-Approved Draft ADRs (`internal/briefing/`, `cmd/garuda/adr_cmd.go`, `cmd/garuda-mcp/tools_p11_p12.go`)
- **AI agent first-connect onboarding brief (`garuda.onboarding_brief`, `garuda brief --onboarding`)**: Returns a compact structured + Markdown brief covering workspace scale, top components, highest-centrality risky code (`CRITICAL`/`HIGH`/`MEDIUM`), active rules, recent decisions, and the mandatory pre-edit/post-edit workflow checklist.
- **Human-approved draft ADRs (`garuda.draft_adr`, `garuda adr draft`)**: Proposes a MADR-compatible Markdown ADR (`docs/adr/NNNN-<slug>.md`) and a companion declarative Garuda YAML policy (`policies/adr-NNNN-<slug>.yaml`) with `status: "PROPOSED_AWAITING_HUMAN_APPROVAL"` and `applied_automatically: false`. Drafts are **never** written to disk or activated automatically—a human maintainer must review, approve, and ingest them explicitly.


## 29. PR Change Brief, Service Catalog & Reverse AST Entrypoint Tracer (`P0.1`–`P0.4`)

- **Service & Ownership Catalog (`internal/impact/services.go`, `services.yaml`)**: Auto-discovers `services.yaml` or `.garuda/services.yaml` (mapping `id`, `name`, `tier`, `owners`, `paths`, and `entrypoints`) and falls back to `.github/CODEOWNERS` and package boundaries when unmapped.
- **Reverse AST Service Tracer (`internal/impact/service_trace.go`)**: Performs cycle-safe multi-hop reverse BFS from modified symbols up to HTTP routes, gRPC/CLI handlers, `main` entrypoints, and declared `services.yaml` entrypoints with `IncludeInferred` support.
- **Unified Surfaces**: Exposed identically via CLI (`garuda pr-brief`, `garuda check --pr-brief <path|->`), MCP (`garuda.pr_brief`, 58th tool), Dashboard API (`GET /api/v1/dashboard/pr-brief` rendered in `view-review`), and GitHub Actions (`action.yml` `services` / `post-pr-comment` inputs and idempotent `<!-- garuda-pr-brief -->` upsert with optional branded `garuda[bot]` GitHub App token).

## 30. MCP over HTTP + OAuth 2.1, Change History (`P11`), Reports & Briefs (`P12`) & Offline Access Keys

- **MCP over Streamable HTTP (`cmd/garuda-mcp/http_transport.go`, `oauth.go`)**: Serves all 60 tools over streamable HTTP (`2025-06-18`) with OAuth 2.1 (PKCE S256, dynamic client registration, refresh tokens), HMAC-signed workspace keys (`garuda-mcp keys create`), tenant/workspace pinning, and nested-symlink path confinement.
- **Change History (`internal/history/`, `migrations/105_change_history_and_rule_trends.sql`)**: Bounded incremental git history window, `git blame` finding attribution with strict hex SHA & relative path sanitization, written-rule violation trends, and commit-message decisions (author details omitted by default).
- **Reports & Briefs (`internal/briefing/`, `internal/report/`, `internal/knowledge/pdftext.go`)**: First-connect agent onboarding briefs (`garuda.onboarding_brief`, `GET /api/v1/dashboard/onboarding-brief`), human-approved draft ADRs + YAML policies (`garuda.draft_adr`), stdlib PDF text extraction, and workspace PDF report export (`GET /api/v1/dashboard/report.pdf`).
- **Offline Ed25519 Access Keys (`internal/license/`, `docs/ACCESS_KEYS.md`)**: Verifies `glk1.` keys locally against embedded Ed25519 public keys with zero network calls (`garuda license status|activate|remove`, `/api/v1/dashboard/license`).
