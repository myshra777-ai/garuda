# Business logic reconciliation for Finance, Actuarial and RevOps teams

Garuda is engineering infrastructure for software that calculates business metrics. Financial and operational stakeholders can use it to review conflicting outputs, candidate code locations, dependency impact and recorded decisions. It does not determine financial truth, establish statutory audit evidence on its own, or replace professional review.

## Current implementation boundaries

- `garuda audit logic` discovers candidate symbols using names, signatures and graph fan-in (with a Go filesystem heuristic when applicable); it does not establish that two functions compute the same business concept, extract arbitrary formula semantics, or prove team ownership. Candidate team labels and criticality ranks are heuristics to review, not authoritative ownership or business risk. The CLI can fall back to general workspace hubs; inspect actual symbols and sources.
- Team-context weights are preferences, not probabilities of correctness or approval authority. The CLI presets sum to 1.00: Ops 0.70/0.20/0.10; Marketing 0.20/0.70/0.10; Management 0.10/0.20/0.70 (Ops/Marketing/Management order).
- `garuda audit data-logic` compares two user-supplied amounts in crore INR. It does not extract amounts or determine their root cause automatically. Candidate source symbols are leads for human inspection.
- `garuda audit criticality` and graph fan-in can help prioritize review; caller counts are not a proof of monetary harm, production outage, safety, or enforced freeze. Use reviewed policies and a configured required CI gate for enforcement.
- Built-in sample data is opt-in with `--include-fixtures` and is not customer evidence. The scripted `scripts/demo_active_contradiction.sh` is an illustrative walkthrough printing predetermined output, not an executing verification harness.
- Reconciliation and approvals require authorized human review. The existence of a database record or cryptographic hash alone does not establish financial correctness, authenticated approval, statutory audit, or regulatory compliance.

## Illustrative discrepancy: 48 crore versus 4.8 crore

If two teams report these figures for the same period and metric, their ratio is 10:1 and the difference is 43.2 crore. A possible explanation is a Lakhs-to-Crore divisor mistake (1000 instead of 100); other explanations include different populations, time periods, units or accounting conventions. This is a constructed example, not a customer result or automatic root-cause finding.

```bash
garuda audit data-logic --metric "Claims paid" --team-a-cr 48.0 --team-b-cr 4.8 --json
garuda audit logic "Loss Ratio" --team ops --json
garuda audit criticality
garuda rulebook generate
```

## Review workflow

1. Agree on the metric, period, units, source systems and responsible people; collect both reported amounts.
2. Compare the figures and inspect candidate implementations in the Data & Logic Audit dashboard or CLI. Verify exact source locations and actual formulas independently.
3. Trace graph-visible downstream dependencies and inspect applicable architecture decisions and policies. Fan-in is an engineering signal, not business criticality by itself.
4. Have the responsible domain expert and engineer agree on a canonical definition and validate it with representative business tests. Treat alternative definitions as legitimate where their scope differs.
5. Record the decision and review the proposed rulebook. Apply only authorized, reviewed checks through the configured governance gate; verify any cryptographic receipt separately.

Avoid live reconciliation mutations until the intended record scope and authorization have been verified. Sample outputs must be explicitly identified as such.

See [Data & Logic Audit](DATA_AND_LOGIC_AUDIT_GUIDE.md), [dashboard](DASHBOARD_WALKTHROUGH.md), [API](API.md), [limitations](LIMITATIONS.md), and [product editions](EDITIONS.md).
