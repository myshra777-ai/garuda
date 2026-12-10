# December 2026 benchmark — historical interim evidence summary

> **Latest:** [December 11 engineering update, charts and reconciled metrics](DECEMBER_2026_UPDATE.md). This page retains the original interim evidence and should not be read as current release status.

> Historical snapshot (Run 4 and Phases One/Two). For subsequent phases, public frozen commits, exact RC1 results, and ongoing research see [research record](RESEARCH_RECORD.md), [growth ledger](GROWTH.md), [comparative register](COMPETITOR_REGISTER.md) and [Phase Eight evidence](phase-eight-engine/README.md). Historical statements below describe the original cutoff, not current release status.

**Status:** founder-supplied Run 4 report and Codex Phase One/Two execution summaries, as of 8 December 2026. This is a public summary, not a complete independently downloadable evidence bundle. At that historical cutoff Phase Three was ongoing; corrected builds had not yet been released. Subsequent evidence is linked above.

## Frozen corpus

The preflight reported all 12 clean checkouts matching the frozen manifest. Abbreviated commit IDs below come from that report; full SHAs and upstream URLs must be supplied from the original manifest before claiming turnkey reproduction.

| Repository | Frozen commit prefix |
|---|---|
| OpenMeter | f4015e4 |
| Medusa | db8de99 |
| dlt | d0da61d |
| Formance Ledger | d2c3ac1 |
| BLNK | daafac1 |
| Polar | 936b44c |
| Lightdash | 453d9b0 |
| Hatchet | 5d86db5 |
| Saleor | f2f4d44 |
| Trigger.dev | 8270e56 |
| Medplum | 280dc02 |
| Garuda | 7082c9f |

Reported corpus size: 13.4 million lines across Go, Python and TypeScript repositories. Corpus Garuda is a separate target from the Engine build being tested.

## Results and scope

| Metric | Run 4 (Dec 7) | Codex Phase One | Codex Phase Two |
|---|---:|---:|---:|
| Graph repeatability | 36/36 | 36/36 | 36/36 |
| Selected labeled violation detection | 130/130 | 130/130 | 130/130 |
| Historical graph fingerprint parity | — | 12/12 after build alignment | 12/12 |
| Reconstructed architecture verdicts | — | 4/12 | 12/12 |
| Historical broad governance verdict parity | — | 5/12 | 3/12 |
| Harness existing/expanded tests passed | — | 89 | 93 |
| Evidence checksum entries | — | 882 | 976 |
| Direct external charges | — | $0 | $0 |

Run 4 reported 1,014,304 graph edges, 250 seconds total and 16.1 seconds median on a quiet laptop; these are historical measurements, not new release guarantees. Run 2 reported 121/130 detections before fixes. Run 4's cloud comparison completed six targets, not all twelve.

Phase One built Engine from `9d3a74f763a4bd1ec23f63a044e3ab9bf37406f1`. Matching CGO settings resolved graph fingerprint differences. Phase Two used separately corrected laboratory builds; exact patch/build digests are pending public export. The architecture matrix and broader governance parity measure different things. The historical database snapshot was unavailable; policy reconstruction and state differences remain under investigation.

## Historical targeted competitor comparisons

| Selected experiment | Garuda | Comparator |
|---|---:|---:|
| Four labeled rules | 130/130 | tuned Semgrep 129/130 |
| Nine architecture verdicts | 9/9 | Semgrep diff-aware 9/9 |
| Nine architecture verdicts | 9/9 | Semgrep full scan 7/9 |
| Nine architecture verdicts | 9/9 | CodeQL 6/9 |

These are targeted historical comparisons, not an overall ranking. The blind intake pipeline was incomplete; no aggregate ranking is supported. Phase Two reported six local tools producing correct fixture results; Trivy execution failed. Unsupported, missing and failed results must remain separate from incorrect results.

## Reproduction and publication checklist

- Pin full corpus SHAs, upstream URLs, toolchain, GOOS/GOARCH, CGO, dependency and binary digests.
- Use a fresh isolated database and record policies, registry state, fixtures and configuration.
- Run three graph builds per target; normalize only documented nondeterministic fields; compare fingerprints.
- Independently label violations and negatives, including exact file, line and symbol; measure precision and recall separately.
- Run architecture cases with known baselines and preserve failures before applying patches.
- Export sanitized raw outputs, commands, timings, manifests and checksums; exclude credentials and private source.
- Publish competitor versions, rules, capability coverage, failed/skipped cases and judging protocol.
- Re-run corrected release candidates and distinguish source, mock and live integration results.

The original laboratory evidence and full manifests have not yet been uploaded here. This summary is not a substitute for those artifacts. No customer ROI, universal correctness, enterprise security certification or overall competitor superiority is claimed.
