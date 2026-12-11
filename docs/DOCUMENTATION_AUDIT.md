# Documentation audit and source-of-truth map

This file explains how the Garuda documentation suite is organized and how public capability claims should be checked against the current implementation. It is a maintenance guide, not a separate feature specification.

## Product contract

Garuda is an institutional software intelligence, knowledge and governance platform connecting supported code, business-logic review, infrastructure, architectural decisions, knowledge, governed execution and evidence. The Engine is the free foundation; Teams and Harness are commercial candidates; the complete Knowledge Base is planned.

Garuda Talon is the active agent-workflow layer. It compiles a workspace contract, provides pre-edit context, checks changed code through configured hooks/CLI, returns repair guidance, and can supervise a compatible CLI coding-agent command for a bounded number of attempts. Its hooks and instructions are not a universal sandbox or an unbypassable barrier.

## Capability-to-implementation map

| Capability | Implementation / verification source | Public documentation | Claim boundary |
|---|---|---|---|
| Source analysis and workspace graph | `cmd/garuda/analyze.go`, supported analyzers, `internal/impact` | [Capabilities](CAPABILITIES.md), [language coverage](MULTI_LANGUAGE_ROADMAP.md) | State exact language and relationship coverage. Go has compiler/type-aware paths for supported constructs; Python and TypeScript use structural AST parsing plus selected cross-file patterns. |
| Git-diff scope and change-control gate | `cmd/garuda/check_cmd.go`, `internal/diff`, `internal/policy` | [Quick start](QUICKSTART.md), [API/CLI](API.md), [Operations playbook](../PLAYBOOK.md) | `--fail-on-block` makes a `BLOCK` decision exit with code 2. CI can prevent merges only when its job is required by repository branch protection/rulesets. Confirm the workspace/index represents the candidate revision. |
| Talon pre-edit and post-edit workflow | `cmd/garuda/talon_cmd.go`, `internal/talon/talon.go`, generated integration files | [Talon guide](TALON.md), [Walkthrough](WALKTHROUGH.md) | Hooks vary by client. Repair is bounded; final outcome may remain `BLOCK`. Do not claim every agent action is intercepted or every change is repaired to `ALLOW`. |
| YAML architecture policies | `policies/*.yaml`, `internal/policy` | [API/CLI](API.md), [Capabilities](CAPABILITIES.md) | Nine supported predicate types are implemented. A successful evaluation checks only the configured policy bundle, indexed state, supported semantics and evaluated scope. |
| MCP tools and agent continuity | `cmd/garuda-mcp/main.go`, `cmd/garuda-mcp/session_tracking.go`, `scripts/mcp_verify.py` | [Talon guide](TALON.md), [Walkthrough](WALKTHROUGH.md) | Current public server exposes 60 tools plus a contract prompt/resources. The verifier result (see EVIDENCE.md) covers reference protocol/integration checks, not the semantic correctness of every answer. |
| Documentation claims and runtime evidence | Documentation ingest/verify CLI, runtime span routes, verification state in the current server | [Capabilities](CAPABILITIES.md), [API/CLI](API.md), [Evidence](../EVIDENCE.md) | Runtime evidence means spans captured, ingested and mapped. Static/document/runtime states are `SUPPORTED`, `UNVERIFIED`, or `CONTRADICTED`; they are scoped evidence labels, not universal truth certificates. |
| Merkle governance records | `internal/merkle`, decision/evaluation persistence, `GET /api/v1/evidence/verify/{id}` | [Specifications](SPECS.md), [Evidence](../EVIDENCE.md) | Inclusion/integrity proofs apply to recorded data and the applicable root/proof. They do not prove graph completeness, semantic correctness, policy wisdom, or total compliance. |
| Dashboard and ADR Decision Lineage | `internal/api/templates/dashboard.html`, `internal/api/static/dashboard.js` | [Walkthrough](WALKTHROUGH.md) | Six core engineering surfaces are complemented by a separate Decision Lineage view. The review UI presents workspace context/saved evaluations; use the CLI/Talon guard for a fresh change-specific evaluation. |
| Owner Control Plane and operations metrics | `internal/api/control_plane*.go`, `cmd/garuda-mcp/session_tracking.go`, migrations 088/089/092 | [Control Plane design](specs/control-plane.md), [metrics](specs/control-plane-metrics.md), [MCP sessions](specs/mcp-sessions.md) | Separate surface under `/_/control`. Requires `GARUDA_CONTROL_TOKEN` and `CONTROL_DATABASE_URL` with its read-only role. MCP session tracking is best-effort; process-local request-error and query-latency metrics reset on restart. |
| Hygiene, semantic snapshot and plan utilities | `cmd/garuda/ponytail.go`, `cmd/garuda/ci.go`, `cmd/garuda/analyze.go`, `cmd/garuda/plan_cli.go`, `cmd/garuda/self_describe.go` | [API/CLI](API.md), [Capabilities](CAPABILITIES.md) | Hygiene findings are advisory candidates, not proof that code is dead. Baseline CI and before/after snapshot diff are distinct from the YAML policy gate. Plan requires the configured API service. |

## Current evidence and what it means

Historical evidence is preserved in [EVIDENCE.md](../EVIDENCE.md); the [December update](benchmarks/DECEMBER_2026_UPDATE.md) is the current scoped candidate summary:

- **24/24** strict compiler/AST benchmark cases passed.
- **25/25** self-hosted dynamic and **63/63** multi-repository reference MCP/Talon verifier checks passed.
- **10/10** injected contradictions were detected in the controlled runtime test.
- The **14-repository Go-only corpus** is separate from the **9-repository blended Go/Python/TypeScript workspace**. The latter snapshot records 14,333 entities and 40,956 relationships.

Those results apply to their named benchmark cases, verifier checks, controlled injection test or measured workspace snapshot. They do not establish universal recall, real-production drift-detection rates, or a complete semantic graph.

The GAP-20 token result belongs to a separate task-specific grounding benchmark. The platform readiness report contains local-environment observations such as latency/cadence. Treat both as scoped/historical measurements, not product-wide SLAs.

## Documentation hierarchy

- [README](../README.md): short user-facing problem, workflow and product contract.
- [Installation](../INSTALL.md): installers for Windows, macOS, Linux, ChromeOS and Android, settings, troubleshooting, and what has and has not been tested.
- [Quick start](QUICKSTART.md): first setup, Talon context/guard and CLI/CI path.
- [Talon guide](TALON.md): generated contract, hooks, bounded supervisor and enforcement limits.
- [Capabilities](CAPABILITIES.md): implemented feature matrix and boundaries.
- [Positioning](POSITIONING.md): consistent product language and claim discipline.
- [API / CLI](API.md): command details and the current HTTP router inventory.
- [Walkthrough](WALKTHROUGH.md): what the dashboard and integrations actually show.
- [Specifications](SPECS.md): architecture, contracts, schema and limitations.
- [Evidence](../EVIDENCE.md): current validation summary and scope.
- [Operational playbook](../PLAYBOOK.md): deployment and CI runbook.
- [Listing guide](LISTING_GUIDE.md): the MCP Registry, plugin marketplaces and directories.
- [Contributing](../CONTRIBUTING.md) and [Security policy](../SECURITY.md).
- [Source metadata](source/product.yaml), [capability metadata](source/capabilities.yaml), [roadmap metadata](source/roadmap.yaml): structured inputs for generated drafts.

## Mechanical checks

`capabilities.json` is the synchronization source for version metadata and headline counts, not independent proof of published release availability or current runtime acceptance. These scripts keep the documents honest, and CI runs them (`ci-hygiene.yml`, `release.yml`):

| Check | What it catches |
| :--- | :--- |
| `python3 scripts/sync_docs_from_manifest.py --check` | Version or count drift between `capabilities.json`, the Go sources, manifests, packaging, skills and living docs. Without `--check` it rewrites the mechanical ones; `--set vX.Y.Z --date YYYY-MM-DD` starts a release. |
| `python3 scripts/check_doc_links.py` | Relative Markdown links and images that point at files that do not exist. |
| `python3 scripts/check_marketplace_manifests.py` | Plugin, MCP-registry and skill files that are ignored by git, untracked, or at a different version. |
| `python3 scripts/check_data_files.py` | JSON and YAML files that do not parse. |

Layout rules: the canonical OpenAPI file is `internal/api/openapi.yaml` (do not keep copies); superseded reports live in `docs/history/`; generated files go under `docs/generated/`; build outputs and scratch files are covered by the specific rules in `.gitignore` (there is deliberately no global `*.json`, `*.html` or `*.txt` rule).

## Historical and intentionally incomplete documents

- [Multi-language history](history/EVIDENCE_MULTI_LANG.md) is a historical validation snapshot; use the current [multi-language roadmap](MULTI_LANGUAGE_ROADMAP.md) for the current analyzer contract.
- [v1.0 benchmark report](history/BENCHMARKS_AND_VERIFICATION_v1.0.0.md) is historical; use the current [EVIDENCE.md](../EVIDENCE.md) for current-release verification evidence.
- [Workspace snapshot ADR](adr/0003-workspace-state-snapshots.md) remains proposed where the v1 content-addressed snapshot membership-proof path is not implemented.
- [Invariants](invariants.md) intentionally distinguishes fully enforced invariants from partial database-level protections. Do not remove those caveats simply to make the product sound stronger.

## Change-control rules for documentation

1. Public feature claims must identify the implementation path and the supporting test/evidence where one exists.
2. Distinguish implemented behavior, benchmark results, reference-workspace snapshots, roadmap items, and hypotheses about customer/business fit.
3. Never conflate a non-zero CLI exit code with repository branch protection, or a recorded Merkle proof with semantic correctness.
4. Do not describe the dashboard workbench or policy catalog as a live simulator unless a server-side implementation and current route exist.
5. Generated documentation and AI-written README drafts are artifacts for review; they must not silently overwrite canonical docs or push directly to `main`.
6. When a feature changes, update the code, test/evidence, relevant canonical docs and structured metadata together. Keep historical reports labelled as historical rather than rewriting their original results.


## 12 December documentation reconciliation

Audit baseline: [e3a761f](https://github.com/myshra777-ai/garuda/commit/e3a761f6bb994d4a5161d06164adba53634df121). The latest published stable artifact and the current source version metadata are not the same. The core product narrative is institutional software intelligence, knowledge and governance, with an open-source Engine and separate commercial Teams/Harness candidates; the self-maintaining institutional Knowledge Base is planned.

| Area | Audit disposition |
| --- | --- |
| README, vision, roadmap, editions, architecture | Platform boundaries, availability, institutional memory and business-logic scope updated |
| Capability, business audit, finance, CLI/API and persona guides | Corrected supplied-value comparison vs inferred formulas, weight presets, approval and evidence boundaries; preserved generated MCP table |
| Dashboard and operational guides | Reconciled wording with candidate-symbol and supplied-value workflows |
| Language, release and benchmark references | Distinguished historical, candidate, merged and stable evidence; recorded expanded cohort and checksum discrepancy |
| Source YAML and metadata | Selective capability catalog and roadmap comments updated; release synchronization is a separate engineering decision |
| ADRs, approved rulebooks, generated agent contracts, test fixtures and archived evidence | Preserved as versioned or operational artifacts; not rewritten as current product claims |

Implementation sources reviewed include `cmd/garuda/audit_cmd.go`, `cmd/garuda-mcp/tools_audit.go`, `internal/api/dashboard_audit_rulebook.go`, `internal/engine/contradiction.go`, `action.yml`, capability and release metadata, and the current commercial repository and recorded research boundaries. Static inspection is not an execution or certification claim.

### Findings requiring separate engineering follow-up

- Business logic CLI heuristics may fall back to general workspace hubs and assign candidate team roles/ranks; do not call these proven formula semantics or ownership. The supplied-value CLI requires both amount flags, and reconciliation scope needs explicit verification before use. Review equivalent MCP behavior and ensure missing inputs cannot be mistaken for real values.
- The illustrative active-contradiction demo prints sample output rather than running live checks.
- The Phase Eight README and corpus metadata specify different SHA-256 values. Preserve both; reconcile exact archive/executable identities before treating either as authoritative.
- The current source release metadata labels 2.0.0 stable, but GitHub latest published stable is 1.9.16. Fix this through the release pipeline and acceptance process, not by silently bumping or downgrading runtime metadata in a documentation PR.
- PR #202's CI safety behavior and actual database identity/permission guarantees require separate engineering review. Do not interpret CI green as proof of database isolation.
- Generated API tool descriptions and selective YAML-derived reports may lag implementation; reconcile through canonical generators and tests, rather than hand-editing generated tables. Commercial acceptance, unseen-corpus validation and matched comparator rematch remain open.

No live service, database, release, policy, historical benchmark data or approved rulebook was modified by this documentation reconciliation.

## Evidence-source precedence for future documentation changes

Lead current summaries with the latest reconciled research scope, not the original 12-repository subset. Cross-check the engineering research repository's frozen corpus manifests, per-repository scorecard, consolidated competitive scorecard, remediation reports and current CI artifacts/logs before editing public numbers. Use the [expanded evidence register](benchmarks/EXPANDED_RESEARCH_SCOPE.md) for the current reconciled denominators. Keep private raw outputs and security details private; publish only reviewed aggregate evidence. Record artifact identity, incomplete/skipped runs and the measured revision separately from current source. New source or artifacts supersede older claims only when equivalent scope and provenance are established.
