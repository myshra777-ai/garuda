# Comparative research register

Updated 11 December 2026. Scope: software intelligence, architecture governance, code review and complementary specialist tools. This register records historical comparisons and planned tests; it does not rank products universally.

## Expanded programme: eight evaluated external tools

The expanded December research programme evaluated **30 repositories and eight external tools**, with six additional repositories reserved for unseen validation. The AGY-5.1 specialist phase recorded 567 local trials and 90/90 matching normalized graph fingerprints; its per-repository scorecard totals 781,355 entities and 1,309,223 relationships. These are recorded frozen-baseline graph counts, not estimates of accuracy or full analysis coverage. The later repaired candidate achieved 100% F1 on 64 known architecture fixtures and 35/35 known retrieval facts; a fresh matched rematch remains pending.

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

[Expanded evidence register](EXPANDED_RESEARCH_SCOPE.md).

## Measured historical results (Run 4 final report)

| Experiment | Garuda | Comparator | Difference | Interpretation |
|---|---:|---:|---:|---|
| Existing four rules, precision | 130/130 | Tuned Semgrep 129/130 | +0.77 pp | Targeted |
| Existing four rules, recall | 130/130 | Tuned Semgrep 129/130 | +0.77 pp | Targeted |
| Architecture, nine decisions | 9/9 patched | Semgrep diff-aware 9/9 | 0 pp | Tie |
| Architecture, nine decisions | 9/9 patched | Semgrep full scan 7/9 | +22.22 pp | Targeted |
| Architecture, nine decisions | 9/9 patched | CodeQL 6/9 | +33.33 pp | Includes a CodeQL build failure; not purely detection accuracy |
| Architecture, six applicable cases | 6/6 patched | Import Linter + dependency-cruiser 4/6 | +33.33 pp | Python/TS subset only |
| Planted layering recall | 5/5 | Semgrep both modes 5/5 | 0 pp | Tie |
| Planted layering recall | 5/5 | CodeQL 4/5 | +20 pp | Targeted |
| Planted layering recall | 4/4 applicable | Import Linter + dependency-cruiser 4/4 | 0 pp | Tie |

Before correction Garuda b44e828 achieved 7/9, not 9/9, and 0/3 undo checks; patched 3/3. Semgrep, CodeQL and the import tools were stateless in this fixture, so undo behavior is not an equivalent comparison.

Semgrep CE 1.188.0 historical tuned configuration used four hand-written rules, timeout disabled, production scope and generated-code filters. Public registry without those custom rules found none of the four selected violations in that reported experiment. This is not a claim about generic vulnerability detection. Import Linter 2.17 and dependency-cruiser 16.10.4 were named in the historical report. CodeQL used custom queries; exact bundle/configuration and raw outputs need export. The CodeQL Go fixture could not compile due to the planted import cycle. Preserve separate execution/coverage status on future comparisons.

## AGY-2 JavaScript fixture (reported)

On the original Phase Eleven .mjs fixture (one positive), Garuda combined candidate, Semgrep CE 1.188.0 and dependency-cruiser 18.9.0 each recorded TP=1, FP=0, FN=0, F1=1.0. Four previously failing Garuda JS fixtures were corrected. Six alternating post-warmup repeats reported median 1.3346 s Semgrep, 0.1732 s dependency-cruiser, 0.0181 s Garuda analyze, 0.0350 s cached policy and 0.0916 s cold analyze + save. Different operations are not equivalent end-to-end speedups. Raw AGY-2 evidence awaits sanitized publication and merged verification. [Progress timeline](../../GARUDA_PROGRESS.md).

## Local fixture and pipeline status

Phase Two reported six correct local competitor fixture slots, with Trivy download checksum failure. Phase Three reported seven correct slots after verified Trivy archive execution and two comparable JavaScript fixture slots. These are not seven Garuda wins. Full per-tool run IDs/configuration/results are pending export; do not invent allocation.

The blind intake pipeline was incomplete: missing judges, truncation of findings and missing-score handling. No aggregate ranking or live model token comparison is supported.

## December 11 comparative update

![Known-control comparisons](../../assets/garuda-evidence-dec11.svg)

The later AGY specialist study measured 64 architecture fixtures, with frozen Garuda F1 83.64%, configured Semgrep CE 98.18% and configured CodeQL 94.34%. The repaired Garuda candidate reached 100% on that same known set; this is regression evidence, not an unseen competitive win. Dependency-cruiser reached 100% on 32 JS/TS applicable cases; Import Linter reached 92.31% on 16 Python cases. Historical standalone retrieval scores were Wingbox 24/35, Graphify 26/35, Graph-It-Live 27/35 and frozen Garuda 11/35; the candidate reached 35/35.

[Method, metrics and scope](DECEMBER_2026_UPDATE.md). No general-purpose SAST replacement claim: specialist source-to-sink analysis is complementary. Matched rematch and unseen acceptance remain pending.

## Current and planned competitors

| Tool | Research task | Status |
|---|---|---|
| Semgrep CE | Existing rules, diff gates, security patterns | Historical targeted results; default/recommended/tuned rerun pending |
| CodeQL | Cross-file query and architecture fixtures | Historical targeted results; pinned bundle rerun pending |
| Import Linter | Python import contracts | Historical subset |
| dependency-cruiser | JS/TS dependency rules | Historical subset |
| Trivy | Known vulnerabilities and IaC fixtures | Local fixture reported; matched product comparison pending |
| Gitleaks | Secrets fixture | Planned or raw evidence pending |
| golangci-lint | Go lint fixture | Planned or raw evidence pending |
| Spectral | API specification rules | Planned or raw evidence pending |
| SonarQube | Code quality and security | Planned |
| Sourcegraph / Cody | Repository retrieval and code graph context | Planned |
| Greptile | Review and repository context | Planned |
| Graphite | PR workflow | Planned |
| CodeRabbit | PR review | Planned |
| Qodo | Review and test assistance | Planned |
| Cursor Bugbot | PR review | Planned |
| Graphify | Graph intelligence | Historical known-question comparison; rematch pending |
| Wingbox | Architecture and retrieval | Historical known-question comparison; rematch pending |
| Graph-It-Live | Graph intelligence and retrieval | Historical known-question comparison; rematch pending |
| ArchRadar | Architecture checks | Historical language-scoped evaluation; rematch pending |
| Snyk | Dependency and security analysis | Planned |
| Alibaba Open Code Review | Vendor benchmark, AI review accuracy and token use | Offline context preview reported; live arms unverified |

Alibaba: candidate [repository](https://github.com/alibaba/open-code-review) and [AACR-Bench](https://github.com/alibaba/aacr-bench); verify identity, licensing, corpus and reported results before scoring. Proposed same-model arms: model alone, OCR plus model, Garuda plus model, both where integration is supported. No completed live Alibaba-versus-Garuda comparison established. An offline context preview is not a model-quality or token benchmark.

## Experimental protocol and update template

Separate default, vendor-recommended and manually tuned configurations. Record setup minutes, human edits, dependencies, hardware, tool versions, rule sets, input scope, frozen SHAs and execution budgets. Give every tool its best supported configuration on applicable tasks. Measure TP/FP/FN, precision/recall/F1, verdict accuracy, evidence correctness, coverage, execution time, peak RSS, tokens, direct cost, configuration effort and failures. Compare only identical denominators. For live AI tasks use the same model and budget; separate deterministic zero-token operations from entire model sessions.

For each result append:

| Run ID | Tool/version | Corpus/task | Config class | TP/FP/FN or correct/total | Wall time/RSS/tokens | Manual effort | Status | Evidence |
|---|---|---|---|---|---|---|---|---|
| Pending | Pending | Pending | Default / recommended / tuned | — | — | — | NOT TESTED | — |

Statuses: PASS, FAIL, REVIEW, BLOCKED, NOT TESTED, UNSUPPORTED. Report execution failure separately from incorrect prediction. A dash is missing, not zero. Record original results, then fixes and reruns. Publish configuration and reproduction scripts with sanitized outputs.
