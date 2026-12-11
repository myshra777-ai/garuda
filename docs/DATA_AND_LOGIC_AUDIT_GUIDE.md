# Garuda Data & Business Logic Audits

**Engineering evidence for reconciling business calculations and contradictory decisions.**

Business logic can disagree across teams even when compilation, linting and local unit tests pass. Garuda provides a supported engineering workflow to inspect candidate implementations, compare reported figures, assess graph-visible consequences and record human decisions. It is not a financial adviser, statutory auditor or universal formula-verification engine.

## Current implementation boundaries

- `garuda audit logic` discovers candidate symbols using names, signatures and graph fan-in (with a Go filesystem heuristic when applicable); it does not establish that two functions compute the same business concept, extract arbitrary formula semantics, or prove team ownership. Candidate team labels and criticality ranks are heuristics to review, not authoritative ownership or business risk. The CLI can fall back to general workspace hubs; inspect actual symbols and sources.
- Team-context weights are preferences, not probabilities of correctness or approval authority. The CLI presets sum to 1.00: Ops 0.70/0.20/0.10; Marketing 0.20/0.70/0.10; Management 0.10/0.20/0.70 (Ops/Marketing/Management order).
- `garuda audit data-logic` compares two user-supplied amounts in crore INR. It does not extract amounts or determine their root cause automatically. Candidate source symbols are leads for human inspection.
- `garuda audit criticality` and graph fan-in can help prioritize review; caller counts are not a proof of monetary harm, production outage, safety, or enforced freeze. Use reviewed policies and a configured required CI gate for enforcement.
- Built-in sample data is opt-in with `--include-fixtures` and is not customer evidence. The scripted `scripts/demo_active_contradiction.sh` is an illustrative walkthrough printing predetermined output, not an executing verification harness.
- Reconciliation and approvals require authorized human review. The existence of a database record or cryptographic hash alone does not establish financial correctness, authenticated approval, statutory audit, or regulatory compliance.

## Three kinds of contradictions

| Kind | Example (illustrative) | Garuda's role |
| --- | --- | --- |
| Document vs code | An approved ADR forbids a handler calling a raw database adapter | Evaluate machine-checkable rules against supported graph evidence, report source locations and coverage; configured policy gates may BLOCK |
| Decision vs decision | PostgreSQL is an active decision for a scoped session store; a proposal chooses Redis without supersession | The scoped contradiction engine uses title/technology-token rules and can quarantine a conflicting proposal; it is not general semantic reasoning or enforcement outside the configured workflow |
| Cross-team business metric | Operations and Growth use different retention denominators | Inspect candidate symbols and supplied results, compare preferences and fan-in, then have the responsible people validate definitions and approve the canonical rule |

## Context weights and human decisions

| Active context | Ops | Marketing | Management |
| --- | ---: | ---: | ---: |
| Ops | 0.70 | 0.20 | 0.10 |
| Marketing / Growth | 0.20 | 0.70 | 0.10 |
| Management / Finance | 0.10 | 0.20 | 0.70 |

Weights do not determine which calculation is correct. Review source expressions, data units, time periods, inclusion criteria, ownership and domain tests. LOW, MEDIUM and HIGH_SEVERE are review signals; a large fan-in warrants investigation rather than automatic edits.

## Reproduce a real engineering check

Use a disposable, indexed workspace with the intended Engine revision; review all applicable rules and the actual exit code. Do not point validation at a persistent database.

```bash
garuda audit logic "Retention Rate" --team ops --json
garuda audit data-logic --metric "Claims paid" --team-a-cr 48.0 --team-b-cr 4.8 --json
garuda audit criticality
garuda rulebook generate
```

The supplied amounts are an illustrative 10x discrepancy. The command compares them; inspect both pipelines before deciding why they differ. For architecture enforcement, index the real fixture, ingest its ADR, run `garuda docs verify` and `garuda check` with the relevant workspace and configured gate, and record actual coverage and output. A scripted printout is not verification.

See [CLI reference](API.md), [decision guide](CLI_DECISION_GUIDE.md), [limitations](LIMITATIONS.md), [finance/RevOps workflow](FINANCE_AND_AUDIT_GUIDE.md), and [verification record](benchmarks/DECEMBER_2026_UPDATE.md).
