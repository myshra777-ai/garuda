# Garuda research record — December 2026

Status: public research ledger, updated 11 December 2026. This record distinguishes founder-reported historical experiments, published reproducibility data, and pending experiments. It is not an independent certification.

## Expanded specialist research

The expanded December research programme evaluated **30 repositories and eight external tools**, with six additional repositories reserved for unseen validation. The AGY-5.1 specialist phase recorded 567 local trials and 90/90 matching normalized graph fingerprints; its per-repository scorecard totals 781,355 entities and 1,309,223 relationships. These are recorded frozen-baseline graph counts, not estimates of accuracy or full analysis coverage. The later repaired candidate achieved 100% F1 on 64 known architecture fixtures and 35/35 known retrieval facts; a fresh matched rematch remains pending.

Historical runs were performed at frozen source revisions. The repaired candidate has seen the known labels; the fresh matched rematch and sealed corpus are pending.

For the eight-tool list, scope and recalculated graph totals, see [expanded evidence register](EXPANDED_RESEARCH_SCOPE.md).

## Research protocol

Set Garuda up to encounter failures. Give each competitor its recommended environment and compare equivalent tasks. Preserve first-run and tuned results separately, including configuration effort. Test the competitors in their domains. Do not treat a missing run as a loss, or a build failure as a false negative; disclose both. Keep original failures and subsequent fixes under separate source identifiers. AI agents are research operators, not the product being ranked.

## Historical Claude Code / founder-led research

The founder's December 7 Run 4 final report (15 pages, title *Garuda Engine Benchmark — December 2026 (Run 4, final)*) records PRs #150–159, Run 2 engine e5e9c00 and Run 4 b44e828. The founder identifies Claude Code as a research participant; the source report does not identify the operator of every individual test. Full Claude execution logs and model-specific attribution are pending public export. The Google/Antigravity and ChatGPT/Codex roles in the three-way blind judging plan do not establish completed judging.

| Metric | Earlier | Later | Scope |
|---|---:|---:|---|
| Selected rule matches | 121/130 | 130/130 | Four existing rules in OpenMeter and Polar |
| Graph edges | 980,810 | 1,014,304 | Reported Run 2 → Run 4, +33,494 |
| Polar index time | 321.2 s | 17.0 s | Reported historical comparison, not RC1 timing |
| Architecture decisions | 7/9 | 9/9 | b44e828 → #159 patch |
| Clean check after undo | 0/3 | 3/3 | Same historical patch |
| METER-1 rule scenarios | 1/4 | 4/4 | Same historical patch |
| Graph builds | 36/36 | 36/36 | Run 4 and subsequent main confirmation, not summed into Codex phases |

Run 4 quiet-machine aggregate: 250 s, median 16.1 s; subsequent main confirmation reported 228 s, median 14.6 s. The report describes recovered Go init functions and Python functions after SQL strings. These measurements describe the historical build and timing convention, not current cross-tool latency. The earlier report described six completed comparisons; recovered Run 2 laptop/cloud summaries report 12/12 normalized matches, with different governance verdict classes (3 BLOCK/9 ALLOW locally versus 3 BLOCK/9 WARN in cloud). Raw public export and configuration reconciliation remain pending.

Historical AWS experiment (founder-reported, raw logs not published): one retired application, seven detected services despite a misleading prompt suggesting ten; reported report generation with Claude plus Garuda 3.11 min versus 20.36 min without. Timing notation and matched protocol require verification. Not a general speed, token, accuracy or production cloud claim.

## ChatGPT/Codex verification progression

See [growth ledger](GROWTH.md) and [CSV](growth.csv) for phase-level counts. P1–6 are reported laboratory summaries; P7–8 include published corpus data.

| Phase | Principal observation and correction | Residual limitation at that point |
|---|---|---|
| 0 | Read-only source and environment audit; frozen 12-repo cohort; found blind intake defects, version drift | No tests executed |
| 1 | 36 builds; 130 labels; architecture 4/12; identified path-dependent policy, journal and authorization problems | Historical governance 5/12 |
| 2 | Architecture 12/12 after fixes; 93 Harness tests; database-backed verification | Historical governance 3/12; original DB unavailable; Trivy checksum failure |
| 3 | 12/12 reconstructed governance outcomes; 17 valid independent inclusion proofs, altered leaves/paths rejected in fixture; local competitor fixtures | 7/12 portable fingerprints; integrated commercial trust open |
| 4 | Three integration PRs; separate Go importer correction reproduced five previously unmatched graphs with matched CGO | Talon REVIEW; commercial acceptance incomplete |
| 5 | Three more PRs; Engine 786, Teams 130, Harness 96 passing events | Policy reload changed BLOCK to ALLOW; workspace leakage; distribution open |
| 6 | Local persistence and scope correction; 791 Engine events | Retirement still active; corpus predates final changes |
| 7 | Lifecycle/ownership fixes merged (#165–166); 796 named Engine events, 7 skips; 36/36 graph builds | macOS/Windows PostgreSQL provisioning; prerelease synchronizer |
| 8 | RC1 public; exact-archive corpus passed; six native targets and nine archive attestations reported | Stable publication tracked separately; FreeBSD/Termux runtime pending |

These are engineering outcomes, not a comparison of Claude versus Codex intelligence. Do not combine Run 4 and Codex counts without specifying different runs, or add test events to graph builds as if unique tests. No live-provider ablation result is established.

## Exact published corpus evidence

- [Phase Seven](phase-seven-engine/README.md): exact candidate f6060345dc91a31700156b250c9552a04682cc43; merged source tree matched 0f63238d06f9a5fd5b88d6bd3db2c95427bd26e0.
- [Phase Eight](phase-eight-engine/README.md): RC1 candidate ef30ab229c6482a51cebed3a40976f139578d305; [full 12-repository corpus](phase-eight-engine/corpus.json), [graph output](phase-eight-engine/graph-results.jsonl), [rule results](phase-eight-engine/rule-results.json), [architecture results](phase-eight-engine/architecture-results.jsonl).
- [RC1 release](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0-rc.1) supplies archive checksums and provenance. Native acceptance covers Ubuntu amd64/arm64, macOS Intel/Apple Silicon and Windows x64/ARM64; FreeBSD and Termux are cross-built, native runtime pending.

Rule labels: OpenMeter context 37, slog.Default 5, panic 23; Polar session.commit 65. All 130 exact matches in P8. Architecture: Garuda, Polar and Lightdash each baseline/control/planted/reverted; 12 expected outcomes matched. These cases are not 12 independent repository-wide architecture audits.

**Evidence reconciliation required:** Phase Eight README and corpus.json currently give different binary SHA-256 values. Do not silently select one; confirm intended executable against published archive and provenance, then correct the manifest. Source identity and raw output are documented, but exact binary binding needs reconciliation. Absolute-path-dependent graph hashes can differ across moved checkouts.

Historical Phase Two broad governance parity 3/12 is preserved. Later reconstructed outcomes do not establish exact historical database state; original snapshot unavailable.

## Antigravity research (AGY-0–2, historical)

Founder-supplied execution reports, not independently rerun here. [#186](https://github.com/myshra777-ai/garuda/pull/186) and [#187](https://github.com/myshra777-ai/garuda/pull/187) merged portable MCP naming, tenant/workspace isolation and hygiene fixes. [Harness #8](https://github.com/myshra777-ai/garuda-harness/pull/8) consolidated BudgetExceeded. AGY-1 recorded 60/60 accepted schemas (from 0/60), 21/21 equivalent representative invocations, read-only rejection and post-merge live smoke. AGY-2 recorded 36/36 repeat builds, 130/130 selected labels, 12/12 architecture states, 9/9 Talon cases and four corrected JS fixtures on a combined candidate. Against a018c067, five repositories gained 6,877 entities and 3,360 relationships in total; seven had zero count delta. [#188](https://github.com/myshra777-ai/garuda/pull/188), [#189](https://github.com/myshra777-ai/garuda/pull/189) and [#190](https://github.com/myshra777-ai/garuda/pull/190) are merged; AGY-2 merged closure was subsequently recorded. The original report is historical; the newer candidate results are separately documented. See [progress timeline](../../GARUDA_PROGRESS.md).


## December 11 update — six-wave candidate and merged source

![Candidate engineering evidence](../../assets/garuda-evidence-dec11.svg)

[Detailed research update](DECEMBER_2026_UPDATE.md) and [machine-readable metrics](candidate-results-dec11.csv) record the known-fixture improvement (83.64% → 100% F1 on 64 architecture fixtures), exact retrieval improvement (11/35 → 35/35), 30/30 measured edit completions and 60 MCP tools in each naming profile. The 16-step local platform workflow used deterministic provider simulation, not real cross-provider model execution. [Engine #195](https://github.com/myshra777-ai/garuda/pull/195) merged with four successful PR workflows. Final rematch, unseen validation and stable artifact acceptance remain pending. Historical evidence and denominators are preserved.

## Pending research and publication

| Track | Status | Required evidence |
|---|---|---|
| Stable Engine 2.0 | #181 open; latest stable v1.9.16 | Actual tag, public artifacts, installer and rollback |
| Teams | Pending scoped commercial acceptance | Identity, tenant/installation/repository scope, revocation, trusted receipts |
| Harness | Local laboratory recovery verified; commercial acceptance pending | Durable leases, fencing, idempotency, restart |
| AWS Cloud Intelligence | Static synthetic checks reported; authorized repository acceptance pending | Frozen fixture, service and IAM ground truth, no live claims |
| Claude/Codex/Gemini blind judging | Incomplete; not ranked | Full untruncated outputs, unbiased labels, model/config records, missingness policy |
| Competitor research | Discovery and known-fixture remediation recorded; rematch pending | Equivalent tasks, raw outputs, setup effort, pinned versions |
| Public audit PRs | Planned | Maintainer-relevant changes and verified architecture acceptance |

Update with exact evidence links after each completed run. No inferred scores. See [competitor register](COMPETITOR_REGISTER.md).
