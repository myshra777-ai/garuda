# Garuda public roadmap

> Current research and acceptance gates: [research record](docs/benchmarks/RESEARCH_RECORD.md) and [competitor register](docs/benchmarks/COMPETITOR_REGISTER.md). The cumulative Engine source update is merged; published artifacts and commercial acceptance are tracked separately.

This roadmap describes direction and acceptance gates, not contractual delivery dates. Work may change with engineering evidence, customer feedback, resources and security review. The open-source Engine remains free under Apache-2.0.

| Track | Status | Direction |
|---|---|---|
| Engine | Available | Strengthen graph fidelity, coverage-aware policy checks, reproducibility, contracts, runtime reconciliation, business-logic candidate review and local integrations |
| Teams | Early access | Ownership, cross-repository impact, approvals, tenant isolation and evidence governance |
| Cloud Intelligence | AWS MVP / early access | Validate IaC, IAM, bounded code-to-cloud impact and drift; expand providers only after evidence supports it |
| Harness | Development | Bounded execution, recovery, role separation, portable manifests and live-provider acceptance |
| Knowledge Base | Planned | Separate approval-based subscription: permission-aware, event-driven and self-maintaining institutional memory integrated with Teams and Harness |
| Enterprise | Planned | Identity federation, granular access, retention, deployment options and operational assurance |

## Engineering progress and publication gates

The current source includes the merged database-safety and build-provenance work (#202/#203). This does not close full release acceptance. Business-logic semantic verification, evidence-backed source attribution and scoped reconciliation require explicit acceptance before broader claims.

![Current engineering progress](assets/garuda-evidence-dec11.svg)

![Platform boundaries](assets/garuda-platform-dec11.svg)

[Progress timeline](GARUDA_PROGRESS.md) tracks six dimensions. AGY discovery and six remediation waves have recorded laboratory results, and the cumulative Engine PR #195 is merged. Engine v2.0.0 is published. Next research and commercial gates: matched competitive rematch, unseen validation and integrated acceptance. Evidence consolidation and claim review accompany these gates. [December update](docs/benchmarks/DECEMBER_2026_UPDATE.md). These are sequencing gates, not delivery dates.

## Horizon 1 — Trustworthy foundation

Complete reproducible regression and security acceptance across Engine, Teams and Harness. Publish frozen corpus manifests, exact build settings, sanitized evidence, benchmark methodology and limitations. Validate upgrades of historical and imported policies, scoped authorization, receipt trust and integrated recovery through representative use cases. Validate candidate patches before release. Do not equate isolated tests with deployed enterprise readiness.

## Horizon 2 — Governed execution and organizational context

Validate real agent workflows under equivalent tasks and budgets, including interruption, provider handoff, stale-context rejection and change approval. Strengthen multi-repository ownership and policy management. Introduce versioned, exportable decision and requirement records with provenance; connect them to stable code identities across revisions. Maintain the free Engine's independent usefulness.

## Horizon 3 — Knowledge Base v1 (planned)

Start with GitHub PRs/issues, Jira or Linear, and explicitly opted-in Slack channels. Sequence work by acceptance gates:

1. Connectors, normalized events, source permissions, revocation, deletion, deduplication and reconciliation.
2. Requirement and decision graph, semantic retrieval, code-link verification, contradiction tracking and lifecycle evidence.
3. Harness Build vs. Revive feasibility workflow, human decision, policy checks and structured evidence export.

Delivery depends on prerequisite security, infrastructure and permission acceptance. The Knowledge Base is a separate planned subscription, not included in Teams or Harness.

## Horizon 4 — Expanded institutional memory

Consider scoped Gmail/Outlook, CRM and support integrations after privacy, source ACLs, PII handling, retention and revocation are audited. Add additional cloud providers, deployment evidence and broader organizational workflows only when demand and coverage justify them. Avoid unrestricted ingestion or always-running model agents.

## Acceptance criteria

| Area | Evidence required |
|---|---|
| Engine | Frozen corpus, independent labels, repeatability, negative controls and performance distributions |
| Teams | Route and identity authorization matrix, cross-tenant/installation negative controls, approval binding |
| Harness | Integrated leases, role enforcement, interruption recovery, idempotence and live-provider tests |
| Knowledge Base | Permission-aware retrieval and derived-data isolation; provenance completeness; lifecycle evidence and unknown handling; stale-link/revocation tests |
| Business value | Controlled task completion, time, tokens and cost per accepted change; customer pilot outcomes when available |

Report failures, missing capabilities and corrected builds separately from released behavior. Use [benchmark evidence](docs/benchmarks/DECEMBER_2026.md) and [limitations](docs/LIMITATIONS.md) as the current claim boundary.

## Non-goals

Do not turn the Engine into a generic enterprise document store, build a commodity general-purpose SAST replacement, promise perfect code understanding or autonomous business decisions, or make organizations dependent on one model vendor. Integrate with specialist tools where appropriate.

[Vision](VISION.md) · [Knowledge Base design direction](docs/KNOWLEDGE_BASE.md)
