# Garuda Knowledge Base — design direction (planned)

**Historical context, checked against current software evidence.** This is a proposed separate commercial subscription, with approval-based access, not a setup guide for an available product. It is not bundled into Teams or Harness. Local repository document retrieval in Engine is distinct from the planned external connector layer.

![Platform boundaries](../assets/garuda-platform-dec11.svg)

## Implemented foundations versus planned product

The Engine has structured repository-document extraction, persistent document knowledge and supported rule/graph verification. Teams has candidate versioned organizational directives and scoped history. Harness has candidate portable execution records, leases, checkpoints and local recovery controls. These are foundations for a future event-driven, self-maintaining knowledge layer, not evidence that permission-aware enterprise connectors, end-to-end revocation or distributed/live-provider workflows have shipped.

On authorized source changes, the intended Knowledge Base invalidates affected links, rechecks supported claims against current evidence and preserves the historical decision with its provenance and uncertainty. Model-assisted retrieval/extraction may incur model costs; deterministic supported verification does not need an LLM.

## Architecture

Authorized source events → normalized evidence records → permission-filtered semantic retrieval → requirement/decision graph → Engine code and policy verification → Harness feasibility brief → human decision → versioned Teams evidence.

Teams owns connector authorization, event records, permission-aware retrieval, feature/decision relationships and lifecycle history. Harness owns bounded feasibility and approved implementation workflows. The open-source Engine remains the deterministic code/policy verification boundary. PostgreSQL relational relationships and a possible pgvector index are design candidates, not committed implementation dependencies.

## Feature evidence and lifecycle

Each feature record should carry a stable ID, source references, source ACLs, decision history, linked symbol identities and revisions, confidence, observation timestamps, policy references and explicit coverage gaps.

| Proposed state | Evidence needed |
|---|---|
| LIVE_IN_PROD | Current deployment or sufficiently fresh runtime evidence linked to the implementation |
| SHIPPED_BUT_DEAD_CODE | Historical shipment plus corroborated inactivity evidence; absence of static callers alone is insufficient |
| DEPRECATED_BY_ADR | Applicable approved ADR and current status; distinguish intent from actual removal |
| REJECTED_IN_DESIGN | Explicit recorded rejection and rationale; not simply missing code |
| IMPLEMENTED_UNVERIFIED | Code evidence exists but deployment or activity cannot be established |
| UNKNOWN / CONFLICTED | Evidence missing, stale or inconsistent |

Lifecycle and verification status are separate dimensions: a historical rejection can coexist with later implementation. State transitions are derived from versioned evidence and authorized decisions, never from a model guess. Preserve prior states and reasons.

## Build vs. Revive workflow

Retrieve only authorized candidate history; resolve linked symbols at a pinned commit; verify dependencies, call paths, hygiene signals, contracts, policies and available deployment/runtime evidence; compare current and historical constraints; enumerate owners and uncertainty; propose options (build, revive, replace, retire, defer). Produce a reviewable brief with evidence links, no unsupported safety guarantee. Harness may execute approved work under scoped tools and budgets, subject to independent checks and human governance.

## Enterprise design requirements

- Source ACLs before retrieval and at output; check entitlements again before handoff/export. Derived records and embeddings must not widen access. For mixed-source claims, enforce all relevant restrictions or produce an authorized subset with explicit gaps.
- Tenant isolation across storage, indexes, caches, logs, background jobs and APIs. Least-privilege connector scopes; encrypted secrets; auditable access; no plaintext credentials in evidence.
- Revocation, source deletion, retention and PII minimization propagate to derived indexes and summaries; reconcile missed events. Preserve permitted audit records without retaining revoked source content.
- Verify webhook authenticity, deduplicate and order events, handle retries and backfill under bounded quotas. Treat documents as untrusted content; resist prompt injection.
- Model-assisted extraction produces candidate claims with citations; only supported Engine checks or other verified evidence can establish corresponding facts. Human review for consequential decisions.
- Record source versions, graph fingerprints, policy versions and timestamps. Invalidate stale links and approvals on relevant changes. Merkle evidence does not replace authentication or access control.

## Measurement

Measure retrieval precision/recall on permission-aware labeled questions, unauthorized disclosure attempts, provenance completeness, code-link resolution precision/recall, lifecycle classification by evidence type, unknown calibration, stale-link detection, revocation propagation latency, event deduplication and recovery, feasibility task success, human interventions and cost. Publish denominators and failures. Never treat a semantic similarity score as a proof of code behavior.

## Rollout

Engineering-safe sources first: GitHub, Jira/Linear and opted-in Slack channels. Scoped email, CRM and support data follow only after ACL, PII and retention controls are verified. Event-driven extraction and targeted deterministic revalidation are preferred over continuous model polling.

[Vision](../VISION.md) · [Roadmap](../ROADMAP.md) · [Limitations](LIMITATIONS.md)
