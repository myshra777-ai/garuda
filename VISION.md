# Garuda — software that remembers why

**Your software. Your rules. Any compatible AI agent.**

Garuda's mission is to make engineering knowledge durable, verifiable and usable at the moment software changes. We are building a model-independent institutional software intelligence, knowledge and governance platform, not another coding assistant, general-purpose search engine or security scanner.

## The problem

Organizations accumulate decisions in pull requests, tickets, design documents, conversations and customer feedback. Code evolves independently. People leave, features are disabled, and AI providers change. Finding an old decision is not the same as knowing whether it still applies. A plausible answer can conceal a broken assumption, an obsolete dependency or a permission boundary.

## The platform

- **Engine (open source, available):** builds a local graph of supported code relationships, evaluates approved machine-checkable rules, describes impact and coverage, and produces verifiable records. Apache-2.0 remains the foundation.
- **Teams (commercial, early access):** coordinates ownership, cross-repository governance, approvals and organizational evidence. AWS-focused Cloud Intelligence extends the graph toward infrastructure and contracts.
- **Harness (commercial, development):** coordinates bounded agent execution, scoped tools, review and portable execution records. Local continuity and integrated contract tests are recorded; live provider acceptance is a separate milestone.
- **Garuda Knowledge Base (planned commercial capability):** connects authorized historical decisions and requirements to current code, policies and runtime evidence, then helps teams decide what to build, revive, replace or retire.

![Garuda platform boundaries](assets/garuda-platform-dec11.svg)

These are complementary layers, not four unrelated products. The planned Knowledge Base is a separate approval-based commercial subscription, not a bundled feature. See [editions](docs/EDITIONS.md), [roadmap](ROADMAP.md) and [evidence](EVIDENCE.md) for availability and verification.

## Code-verified institutional memory

Our planned knowledge layer will retrieve historical context and test its claims against the current software graph. Semantic retrieval finds candidates; deterministic analysis checks the supported code relationships and policies. Neither substitutes for the other.

Consider a fictional automated-payments feature requested in 2023, shipped in PR #412 and disabled in 2024. A conventional knowledge lookup might recover the conversation. Garuda's intended workflow goes further:

1. **History:** retrieve authorized requirements, decisions, implementation references and the reason for disabling the feature, with source links and timestamps.
2. **Current evidence:** locate the linked symbols at a pinned revision, check callers, flags, dependencies and available runtime observations, and disclose unknowns. Zero indexed callers alone is not proof of dead code.
3. **Feasibility:** identify affected services and owners, changed contracts, newly applicable policies, deprecated dependencies and missing evidence. Compare revival, replacement and retirement options.
4. **Execution:** after human approval, Harness would plan bounded work, recheck the diff with Engine, and preserve the relevant evidence and decision in Teams.

This example describes the target workflow, not a shipped connector or an actual customer result.

## Business logic is institutional knowledge

A passing build does not establish that teams use the same business metric, that an architectural decision is still valid, or that current infrastructure matches its documentation. Garuda connects supported evidence across these boundaries. The released Engine offers supplied-value discrepancy comparison and candidate-symbol review; human domain validation remains required. The longer-term Knowledge Base would connect approved metric definitions and their historical decisions to the implementations and evidence that evolve over time.

## Principles

**Evidence over fluency.** Retrieved statements are claims, not facts. Preserve source attribution, revision, observation time, verification scope and contradictions. Missing evidence remains unknown. Static analysis does not establish live deployment; runtime claims need fresh deployment or telemetry evidence.

**Durable knowledge, portable execution.** Organizational context should survive switching models and tools. Use documented interfaces, exportable records and explicit provenance. Portability does not imply that every provider supports every workflow or that provider-specific context can always be transferred.

**Permission preservation.** Retrieval, graph traversal, embeddings, derived summaries, exports and agent handoffs must enforce source entitlements and tenant boundaries. Revocation and deletion must propagate. Never grant access to a private source through a derived claim. Treat retrieved content as untrusted data, not executable instructions.

**Event-driven, not perpetual agents.** Process authorized events such as merged PRs, closed tickets and explicitly recorded decisions. Deduplicate events, reconcile missed deliveries, and revalidate affected links on relevant code or policy changes. Use model-assisted extraction selectively; supported deterministic verification requires no model tokens, but extraction and agent execution may incur costs.

**Human accountability.** Agents may propose changes and decision records, but they cannot manufacture human approval. A receipt establishes integrity within its proof model; it does not establish truth, completeness or compliance.

**Open foundation.** Keep general-purpose code analysis, local policy checks, MCP and evidence primitives in the free Apache-2.0 Engine. Commercial integrations, enterprise knowledge workflows and orchestration belong in Teams and Harness. The roadmap does not remove existing open-source capabilities.

## What we aim to make possible

A developer or product leader can ask: *What did we decide, why did we decide it, does the implementation still support it, and what would changing it affect?* The answer should distinguish historical evidence, current code evidence, runtime observations, inferred relationships and unresolved questions.

Our differentiation is the integration of these layers. We do not claim that other knowledge platforms cannot implement code-aware features, or that static analysis can replace domain expertise. We intend to earn trust through reproducible evidence, transparent limitations and real engineering workflows.

[Roadmap](ROADMAP.md) · [Knowledge Base design direction](docs/KNOWLEDGE_BASE.md) · [Current capabilities](docs/EDITIONS.md) · [Limitations](docs/LIMITATIONS.md)
