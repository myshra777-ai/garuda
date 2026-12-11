# December 2026 engineering update

**Evidence cutoff: 11 December 2026.** Maintainer-led research, checked against recorded results and public source revisions. This is a scoped research summary, not independent certification or a release announcement.

![Garuda engineering evidence: architecture accuracy and knowledge retrieval](../../assets/garuda-evidence-dec11.svg)

## Source and release status

- The six-wave Engine development candidate was measured at [a129a45](https://github.com/myshra777-ai/garuda/commit/a129a45dc6de05347f2b713d8639151b452ac372).
- The cumulative [PR #195](https://github.com/myshra777-ai/garuda/pull/195) is merged at [6994cbc](https://github.com/myshra777-ai/garuda/commit/6994cbc4b8e107d648b7717127622c4c9f7940cf). Four workflow-level checks passed on the final PR head [a3399c9](https://github.com/myshra777-ai/garuda/commit/a3399c976a271c3cb868268266102685bd3d7f8c).
- Laboratory measurements on earlier candidates do not automatically apply to the merged tree or a released binary. Use the [published stable download](https://github.com/myshra777-ai/garuda/releases/latest); the next stable build remains subject to candidate acceptance.
- Engine remains free under Apache-2.0. Teams and Harness are separate commercial development tracks; the Knowledge Base is planned and separately offered, not a released connector product.

## Historical production corpus — recalculated

12 frozen production repositories; 13.4 million lines reported in the historical programme. Every row below has three graph executions per repository (36 trials), matching the recorded normalized fingerprints within each repository and batch. These are distinct batches, not independent evaluations of an unseen corpus.

| Engine source | Entities | Relationships | Sum of per-repository mean graph times | Median of repository means |
|---|---:|---:|---:|---:|
| e5e9c00 | 624,939 | 980,810 | 238.101 s | 16.154 s |
| fe90f2f | 624,939 | 980,828 | 114.543 s | 7.496 s |
| b63a2b6 | 624,939 | 980,828 | 221.245 s | 14.449 s |
| b44e828 | 634,962 | 1,014,304 | 250.221 s | 16.070 s |
| 9d3a74f | 634,962 | 1,014,304 | 227.672 s | 14.644 s |

![Historical graph measurements by revision](../../assets/garuda-corpus-dec11.svg)

Timing is the sum of per-repository averages, not elapsed time for the complete benchmark workflow or all 36 executions. Machine state and build settings matter. The additional 33,494 relationships between Run 2 and Run 4 are graph counts, not an accuracy percentage. All five batches reported 3 BLOCK / 9 ALLOW under their recorded local configurations. Raw JSON hashes can differ while normalized semantic fingerprints match. A separate historical selected-rule comparison reached 130/130; its denominator is not the same as the architecture suite.

## Expanded research cohort (historical frozen baseline)

The specialist programme selected 36 repositories: 12 historical, 18 additional evaluated repositories and six sealed for unseen validation. The 30 evaluated repositories include Garuda itself. The recorded specialist baseline executed 567 local tool trials and recorded 90/90 matching normalized fingerprints (three graph runs per evaluated repository). Entity/relationship counts matched exactly in 29/30 repositories; the Hatchet count discrepancy was subsequently addressed in targeted candidate regression. This cohort is not the same as the original 12-repository timing corpus. No matched post-remediation competitor rematch or sealed-corpus result is asserted. The aggregate is maintainer-led and the complete underlying research artifacts are not all public.

## Known-fixture correctness and retrieval

| Control | Frozen reference | Repaired candidate |
|---|---:|---:|
| Architecture fixture F1 (64 cases) | 83.64% | 100% |
| True positives / false positives / false negatives / true negatives | 23 / 5 / 4 / 32 | 27 / 0 / 0 / 37 |
| Standalone query gold facts (35 labels) | 11/35 | 35/35 |
| Hatchet repeatability | Historical count discrepancy | 3/3 matching candidate graphs; 17,652 internal entities, 84,488 relationships/claims |
| MCP canonical / portable tools | Earlier client compatibility work | 60/60 each |
| Clean Go incremental vs full graph | — | 6/6 targeted equivalence scenarios |

The repaired candidate was developed against known fixtures and questions; these are regression results, not held-out estimates. Precision = TP/(TP+FP), recall = TP/(TP+FN), F1 = 2TP/(2TP+FP+FN). The label set contains 27 positives and 37 negatives across Go, Python, JavaScript and TypeScript. Java remains beta outside this comparison.

## Responsiveness and scope

![Candidate incremental analysis and warm operation timings](../../assets/garuda-latency-dec11.svg)

The 30-repository edit sweep completed all 30 measured incremental edits, with 13 below 3 s and 23 below 10 s; the slowest measured edit was 38.62 s. One cold index timed out at the sweep's configured limit. Targeted large-repository runs show that some edits still require substantial analysis. The warm no-op and edit workloads are not cold builds.

| Operation | Recorded warm p50 | Recorded warm p95 |
|---|---:|---:|
| Read-only cached check | 142.17 ms | 142.62 ms |
| Talon pre-edit | 40.95 ms | 41.12 ms |
| Talon verify-edit (auto-index disabled) | 1,088.01 ms | 1,249.28 ms |

These are the recorded timing-table values (10 warm trials per operation), not network or LLM latency. Small samples and differing execution modes constrain interpretation; do not compare them directly with full scans by another tool. The cold primers are separate.

## Comparative research

| Task | Historical comparator | Result | Interpretation |
|---|---|---:|---|
| 64 architecture fixtures | Semgrep CE 1.188.0, configured YAML | 98.18% F1 | Strong historical reference |
| 64 architecture fixtures | CodeQL 2.27.6, configured QL | 94.34% F1 | Strong historical reference |
| JS/TS subset, 32 architecture fixtures | dependency-cruiser 18.9.1 | 100% F1 | Language-specific subset |
| Python subset, 16 architecture fixtures | Import Linter 2.17 | 92.31% F1 | Language-specific subset |
| Standalone retrieval, 35 facts | Wingbox / Graphify / Graph-It-Live | 24 / 26 / 27 | Historical tool configurations |
| Known 64 architecture fixtures | Garuda, repaired candidate | 100% F1 | Post-remediation regression; rematch pending |
| Known 35 retrieval facts | Garuda, repaired candidate | 35/35 | Post-remediation regression; rematch pending |

These scores are not an overall ranking. Earlier comparator runs used different supported configurations; the candidate has seen the labels. A matched rematch and sealed unseen validation are required before claiming comparative generalization. On dedicated security questions, specialist source-to-sink analysis remains complementary: do not treat architectural call edges or a clean governance decision as a vulnerability verdict. See [limitations](../LIMITATIONS.md) and [comparative register](COMPETITOR_REGISTER.md).

## Platform acceptance — laboratory scope

Recorded candidate results: 39 Engine Go packages, 16 Teams Go packages and 124 Harness tests passed in the reported suites. A 16-step integrated workflow passed using real local components and a deterministic provider simulation; 17 continuity negative controls passed. This does not establish live cross-provider execution, distributed exactly-once behavior, enterprise deployment acceptance or customer ROI. Cold/repeated migration tests and local Linux amd64 runtime checks were reported; cross-compilation does not prove native runtime behavior on other targets.

## Next stable acceptance

1. Freeze an exact candidate with artifact and build identities.
2. Repeat matched tool comparisons, preserve failures and assess unseen repositories without tuning against them.
3. Validate supported upgrade paths, policy migration and coverage behavior, native installs, rollback and compatibility.
4. Verify integrated commercial trust, recovery and live-provider behavior within authorized budgets.
5. Publish sanitized reproducibility artifacts and accurately scoped release notes after review.

Known capability boundaries were identified during adversarial testing and practical use. Corrections and broader acceptance are priorities for the next stable release; no unresolved item is claimed fixed until verified. See [user-facing limitations](../LIMITATIONS.md), [roadmap](../../ROADMAP.md), and [growth record](GROWTH.md).

## Evidence and interpretation

[Machine-readable selected metrics](candidate-results-dec11.csv) · [Historical public corpus](phase-eight-engine/README.md) · [Research protocol](RESEARCH_RECORD.md) · [Public PR and checks](https://github.com/myshra777-ai/garuda/pull/195). The aggregate results above were reconciled from maintainer-held research records; not every raw artifact is publicly available. Security-sensitive investigation details and commercial internals are handled through appropriate private review and responsible disclosure. Neither missing raw public evidence nor a clean CI run implies certification.
