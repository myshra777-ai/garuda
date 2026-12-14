# Garuda progress over time

The expanded December research programme evaluated **30 repositories and eight external tools**, with six additional repositories reserved for unseen validation. The AGY-5.1 specialist phase recorded 567 local trials and 90/90 matching normalized graph fingerprints; its per-repository scorecard totals 781,355 entities and 1,309,223 relationships. These are recorded frozen-baseline graph counts, not estimates of accuracy or full analysis coverage. The later repaired candidate achieved 100% F1 on 64 known architecture fixtures and 35/35 known retrieval facts; a fresh matched rematch remains pending.

**Engine v2.0.0 was released on 15 December 2026.** It includes the database-safety and build-provenance merges (#202, #203) and the v2 stabilization repairs (#215–#218). See the [release notes](RELEASE_NOTES.md). Teams and Harness operational acceptance remains separate.

**Evidence cutoff: 11 December 2026.** This is a living engineering ledger, not a certification. The cumulative Engine [#195](https://github.com/myshra777-ai/garuda/pull/195) is merged and shipped in v2.0.0. [Latest stable download](https://github.com/myshra777-ai/garuda/releases/latest).

![Garuda's engineering progress: historical corpus, rule detection, cross-client verification and release gates](assets/garuda-progress-timeline.svg)

## How to read the evidence

Three distinct research series are tracked: original Claude Code/founder benchmarks (Runs 1–4), Codex laboratory phases, and Antigravity (AGY) phases. They share selected frozen inputs but not necessarily binaries, configuration or persisted database state. Do not add their results to create a single accuracy or readiness score. Historical API exports are observations, not controlled comparisons. Source merges are publicly inspectable; execution summaries are founder-supplied unless linked to a public raw evidence bundle. Private local artifacts remain pending sanitized publication.

## Milestones

| Date / series | What changed | Evidence / boundary |
|---|---|---|
| Nov 29–30, historical snapshots | Early dashboard, graph, policy and ledger outputs; incomplete parsers | Historical 11-repository audit: 351,242 entities, 938,926 relationships; not comparable as accuracy to later corpus |
| Dec 5, dashboard | Partial verification explicitly disclosed; anchored decisions distinguished from recorded events | Lightdash dashboard exports: 122/129 documents, one of five rules verified; four unverified |
| Dec 6, original Runs 1–2 | Frozen 12-repository corpus; Python indexing performance improvement | 624,939 entities / 980,810 edges in Run 2; reported 36/36 repeats per machine; normalized cross-machine comparison 12/12 in Run 2; raw cloud WARN vs laptop ALLOW differs |
| Dec 6–7, Runs 3–4 | Python triple-quote and Go init identity recovery; diff baseline and undo fixes | #156–159; 130/130 selected labels, 9/9 patched layering decisions, 3/3 clean undo; 634,962 entities / 1,014,304 edges |
| Dec 7–8, Codex P1–8 | Policy lifecycle, ownership, coverage, release candidate and installation work | 288/288 reported builds across eight distinct candidates; architecture cases 4/12 to 12/12; [P7](docs/benchmarks/phase-seven-engine/README.md), [P8](docs/benchmarks/phase-eight-engine/README.md) public corpus; P8 executable hash discrepancy unresolved |
| Codex P11 | Original pure JavaScript fixture exposed missing analysis; specialist and Alibaba preview experiments | Historical v1.9.16 failure; offline Alibaba context preview only, no verified four-arm live model study |
| Dec 8, AGY-0 → AGY-1 | Portable MCP tool names; tenant/workspace isolation; hygiene and budget exception corrections | [#186](https://github.com/myshra777-ai/garuda/pull/186), [#187](https://github.com/myshra777-ai/garuda/pull/187), [Harness #8](https://github.com/myshra777-ai/garuda-harness/pull/8); 0/60 → 60/60 schemas accepted; representative calls executed, 21/21 profile equivalence |
| Dec 8–9, AGY-2 | Pure/mixed JavaScript, CommonJS, static dynamic imports, policy absent-scope handling, explicit reactivation, Doctor client checks | [#188](https://github.com/myshra777-ai/garuda/pull/188), [#189](https://github.com/myshra777-ai/garuda/pull/189), [#190](https://github.com/myshra777-ai/garuda/pull/190); combined pre-merge candidate: 36/36 builds, 130/130 labels, 12/12 architecture states, 9/9 Talon cases; AGY-2 merged closure subsequently recorded |
| Dec 9–10, AGY-3–5 and six remediation waves | Commercial trust and recovery, extraction, retrieval, incremental indexing and continuity | Known architecture F1 83.64% → 100%; retrieval 11/35 → 35/35; 30/30 measured edits completed |
| Dec 11, cumulative Engine integration | #195 merged; governance and CI acceptance for the PR head | Four workflows passed; final artifact and unseen validation pending |

![Current engineering evidence](assets/garuda-evidence-dec11.svg)

[Detailed December update](docs/benchmarks/DECEMBER_2026_UPDATE.md)

## Six dimensions

| Dimension | Progress | Next acceptance |
|---|---|---|
| Features | Static code map → contracts, supplied runtime traces, policy lifecycle, portable MCP, expanded JS support | Supported scope, client and language matrix |
| Correctness | 121/130 → 130/130 on four historical rules; 4/12 → 12/12 Codex architecture cases | Negative controls, parser diagnostics, policy lifecycle and evidence gaps |
| Metrics | Run 2 → Run 4: +10,023 entities, +33,494 relationships; 593 s → 250 s aggregate laptop indexing, then 228 s confirmation | Matched cold/warm measurements and RSS |
| Benchmarks | 30 evaluated repos, eight external tools, 64 labeled architecture fixtures; original 12 are a historical subset | Larger matched JS tasks and live-model comparisons |
| Functionality | Local hooks and dashboard → RC1 native installs on six targets → live portable MCP in Antigravity | Final merged smoke, stable artifact install/upgrade/rollback |
| Product maturity | Policy isolation, explicit uncertainty, receipts and correction history | Teams scoped identity/trust; Harness durable recovery; stable distribution |

## Measured growth, not inferred accuracy

| Historical measurement | Earlier | Later |
|---|---:|---:|
| Run 2 → Run 4 entities | 624,939 | 634,962 |
| Run 2 → Run 4 edges | 980,810 | 1,014,304 |
| Selected rule calls (Run 2 → Run 4) | 121/130 | 130/130 |
| Run 1 → Run 4 aggregate laptop indexing | 593 s | 250 s |
| Run 4 → #159 confirmation aggregate | 250 s | 228 s |
| AGY-0 → AGY-1 accepted MCP schemas | 0/60 | 60/60 |

Run 4 timing uses the quiet-machine report. Polar 321.2 s → 17.0 s is approximately 18.9×, not the 18.1× headline in one earlier report. These are reported measurements, not a universal speed or token-saving guarantee.

AGY-2 compared the combined candidate against predecessor a018c067: +6,877 entities and +3,360 edges across five repositories, seven with zero count delta. These counts are not added to historical Run 4 totals because the intervening builds differ. On a single labeled JS fixture (one positive), Garuda, Semgrep CE 1.188.0 and dependency-cruiser 18.9.0 tied at F1=1.0. Different execution modes are not equivalent end-to-end timings.

## Platform architecture and acceptance

![Garuda platform architecture](assets/garuda-platform-dec11.svg)

The diagram describes intended integration, not proof of every production workflow. Engine remains Apache-2.0 and free; commercial Teams and Harness require separate security and recovery acceptance.

| Gate | State at cutoff |
|---|---|
| AGY-0 environment audit / AGY-1 interoperability | Reported complete |
| AGY-2 Engine | Merged closure recorded; later six-wave candidate distinct |
| AGY-3 Teams | Selected laboratory trust controls verified; operational acceptance pending |
| AGY-4 Harness | Selected local recovery controls verified; multi-host and live-provider acceptance pending |
| AGY-5 comparisons | Discovery and known-fixture remediation complete; matched rematch pending |
| AGY-6 release | Stable distribution and integrated acceptance pending |
| AGY-7–9 publication | Evidence consolidation, claim audit, separate investor/public reports planned |

Current limits are described as practical workflows in [limitations](docs/LIMITATIONS.md). Next gates include matched rematch, unseen validation, upgrade compatibility and stable artifact acceptance. No universal accuracy or commercial production-readiness claim.

## Evidence and reproduction

- [Detailed research record](docs/benchmarks/RESEARCH_RECORD.md), [growth ledger](docs/benchmarks/GROWTH.md), [historical progression CSV](docs/benchmarks/progress-timeline.csv), [competitor register](docs/benchmarks/COMPETITOR_REGISTER.md).
- [Frozen public corpus and scripts](docs/benchmarks/phase-eight-engine/README.md), [limitations](docs/LIMITATIONS.md), [editions](docs/EDITIONS.md), [roadmap](ROADMAP.md).
- Additional maintainer-held research records are reconciled into the [December update](docs/benchmarks/DECEMBER_2026_UPDATE.md). Public raw export requires sanitization, exact manifests and claim review.

Append new observations with date, source and binary identity, corpus, environment, configuration, denominator, raw evidence, limitations and release status. Never overwrite historical failures or treat missing values as zero.
