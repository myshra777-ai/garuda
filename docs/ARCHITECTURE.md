# Garuda architecture and product boundaries

Garuda is an institutional software intelligence, knowledge and governance platform. Its released Engine supplies deterministic graph and rule evidence, including business-logic review of supplied values and candidate symbols. Teams and Harness extend organizational context and execution in separate commercial candidate tracks; the complete self-maintaining Knowledge Base is planned.

![Garuda platform architecture](../assets/garuda-platform-dec11.svg)

Garuda is a model-independent software intelligence and change-control plane. Its purpose is to ground proposed engineering actions in supported relationships, approved policy and recorded evidence.

## Engine — verified system state

The Apache-2.0 Engine owns local source indexing, graph-visible relationships, local repository knowledge, contracts, supplied runtime reconciliation, change-impact analysis, policy evaluation and receipts. The CLI, MCP, local dashboard, Talon and CI consume those capabilities. Static and runtime evidence have different scope; neither proves all business behavior.

## Teams — organizational governance (commercial candidate)

Teams adds organization-level ownership, approval coordination and versioned directives. Customer runners can deliver scoped governance evidence. A local integration or test does not prove operational enterprise isolation or production availability.

## Harness — governed execution (commercial candidate)

Harness owns bounded agent execution, budgets, portable state and recovery coordination. Engine supplies the verified system state; Teams provides organizational governance. Provider simulation verifies contracts, not live model performance. Cross-provider and multi-host acceptance remain separate.

## Knowledge Base — planned separate commercial subscription

The planned knowledge layer connects authorized historical decisions to current code evidence. It is not the same as Engine's repository document index, and connectors are not claimed released. It is approval-based and not bundled with Teams or Harness.

## Change workflow

1. Index the target revision with its build context and supported repository documents.
2. Inspect relevant entities, impact, rules and missing evidence before proposing changes.
3. Make scoped changes and re-index as required.
4. Evaluate the diff against applicable policies and effective coverage; run independent tests and specialist checks.
5. Route review to appropriate owners and require a CI status before merge.
6. Preserve the revision, decision and receipt with their evidence scope.

Local hooks support early feedback; required CI is the merge enforcement boundary. A receipt is evidence integrity, not a general security certification.

[API](API.md) · [Use cases](USE_CASES_AND_EDGE_CASES.md) · [Limitations](LIMITATIONS.md) · [Research](benchmarks/DECEMBER_2026_UPDATE.md) · [Editions](EDITIONS.md)
