# Expanded research evidence — December 2026

**30 evaluated repositories (29 external plus Garuda), eight external tools evaluated across applicable tasks, 36 repositories selected including six reserved for unseen validation.** This is a public aggregate reconciliation, not a new benchmark execution or independent certification.

The expanded December research programme evaluated **30 repositories and eight external tools**, with six additional repositories reserved for unseen validation. The AGY-5.1 specialist phase recorded 567 local trials and 90/90 matching normalized graph fingerprints; its per-repository scorecard totals 781,355 entities and 1,309,223 relationships. These are recorded frozen-baseline graph counts, not estimates of accuracy or full analysis coverage. The later repaired candidate achieved 100% F1 on 64 known architecture fixtures and 35/35 known retrieval facts; a fresh matched rematch remains pending.

## Corpus and execution denominators

| Cohort | Selected | Evaluated |
|---|---:|---:|
| A — historical regression | 12 | 12 |
| B — fresh evaluation | 18 | 18 |
| C — reserved unseen | 6 | 0 |
| Total | 36 | 30 |

The frozen AGY-5.1 per-repository scorecard contains 30 distinct repository IDs and one row per repository. Summing `garuda_entities` and `garuda_relationships` gives 781,355 and 1,309,223 respectively. Twenty rows have `garuda_analysis_complete=True`; ten do not. These are reported graph counts, not complete dependency coverage, unique cross-corpus symbol counts, or an accuracy estimate. Three normalized graph fingerprints per repository matched (90/90); exact counts matched on 29/30. The Hatchet count discrepancy was later addressed in targeted regression. The scorecard has no uniform LOC column; the historical 13.4M LOC cannot be used as the total for 30 repositories.

## Eight external tools

| Tool | Applicable architecture scoring | Historical F1 |
|---|---|---:|
| Semgrep CE 1.188.0 | Configured YAML, 64 cases | 98.18% |
| CodeQL 2.27.6 | Configured QL, 64 cases | 94.34% |
| dependency-cruiser 18.9.1 | JS/TS, 32 cases | 100% |
| Import Linter 2.17 | Python, 16 cases | 92.31% |
| Graphify (normalized v2 scoring) | Graph-edge scoring, 64 cases | 92.59% |
| Wingbox | Graph-edge/capability scoring, 64 cases | 94.34% |
| ArchRadar | Supported TS, 16 cases | 72.73% |
| Graph-It-Live | Native architecture, 64 cases | 84.00% |
| Garuda frozen baseline | Native policy, 64 cases | 83.64% |
| Garuda repaired candidate | Known-fixture regression, 64 cases | 100% |

Graph-It-Live also reached 100% on its 58 supported local-dependency cases; ArchRadar scored 47.06% on the broader 32 JS/TS cases. Different task types, configuration and applicability prevent a universal ranking.

## Measured candidate improvements

The six-wave candidate at [a129a45](https://github.com/myshra777-ai/garuda/commit/a129a45dc6de05347f2b713d8639151b452ac372) recorded 64/64 known architecture fixtures, 35/35 known retrieval facts, 30/30 incremental edits completed (23 below ten seconds), 60/60 MCP tools under each naming profile, 39 Engine packages, 16 Teams packages, 124 Harness tests, 16 integrated local workflow steps with simulated providers, and 17 continuity negative controls. These are recorded regression and laboratory results; the sealed unseen corpus, matched comparator rematch, live-provider and stable artifact acceptance are separate.

## Current source and artifacts

At source revision [18d60e6](https://github.com/myshra777-ai/garuda/commit/18d60e674966e75b97ca4fb897071dcbc7b73a9a), all four push workflows completed successfully. The [semantic benchmark workflow](https://github.com/myshra777-ai/garuda/actions/runs/48894830892) passed its recorded strict gate and uploaded [benchmark-results](https://github.com/myshra777-ai/garuda/actions/runs/48894830892/artifacts/16580250662). The job log includes a skipped multi-repository fixture, so this CI result is not an all-fixture or 30-repository rerun. It does not establish stable-artifact acceptance.

## Provenance and maintenance

Reconciled on 12 December from the maintainer-held engineering research repository at revision `e56501c0a90baff126dbdbe15a430203265c9453`: AGY-5.1 specialist report, Cohort A and B/C manifests, AGY-5.1 per-repository scorecard, AGY-5.6 consolidated competitive scorecard, AGY-5.8 final discovery summary and Wave 6 engineering report. Raw internal material remains subject to publication review. The reported 567 trials are from AGY-5.1, not a total of the later discovery phases; no paid external API charges were recorded for those local deterministic trials, but host model and broader research expenditure are not quantified here.

For future updates, use these source records and current verified artifacts before modifying public claims. Preserve historical figures and compare like-for-like measurements. [Detailed update](DECEMBER_2026_UPDATE.md) · [Comparative register](COMPETITOR_REGISTER.md) · [Machine-readable metrics](candidate-results-dec11.csv).
