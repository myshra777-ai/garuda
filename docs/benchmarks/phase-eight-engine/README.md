# Garuda Engine Phase Eight benchmark evidence

This package records exact-source evidence for `ef30ab229c6482a51cebed3a40976f139578d305` (v2.0.0-rc.1). These results refer to the checksum-verified amd64 Engine archive. The frozen public corpus and independent labeled ground truth were carried forward unchanged. The corpus identifies upstream URLs and frozen commits. The runner builds each checkout three times under linux/amd64 with CGO disabled and compares normalized fingerprints; rule matching uses independently labeled file, symbol and rule identities. The architecture fixtures compare baseline, control, planted and reverted changes.

Interim locally built binary at `a468ce35f01930c6e48210235fe098eba3cb678a`: 36 graph builds, 12 deterministic repos, 130 independent labels, no extra or missing edges. Independent architecture controls: 12/12. The local binary SHA differs from the first CI archive; neither is a published release.

Candidate results: 36/36 graph builds across 12/12 repositories, 130/130 rule matches and 12/12 architecture verdicts. Local Go: go version go1.26.10 linux/amd64. Linux amd64 Engine binary SHA-256: `4de4bedc9308d8c10e28db96deb687d85fdf99a30d84397bf71a17f36e40f268`. Comparable graph hashes describe repeatability within a checkout. Absolute-path-dependent hashes can differ when checkouts move. The paired Go-context experiment tested paths separately.

Reproduce from this evidence directory with `bash checkouts.sh ./frozen`, then set `GARUDA_BIN` to the exact SHA-verified executable. For each repository, run `bash reproduce.sh ./frozen/<repo> ./out-<repo>` and `python3 normalize-graph.py ./out-<repo>/graph_*.json`. Independently compare labels with `python3 compare-rules.py openmeter ./frozen/openmeter ./out-openmeter/graph_1.json` and the equivalent polar command. Report any extra, missing or unmatched rule edges. Engine suites use Ubuntu 26.04.1 on Linux amd64, Go 1.26.10, and disposable PostgreSQL 16. No claims about unrelated specialist tools or live models were tested.


Phase Two historical governance parity was 3/12. The original database snapshot is unavailable. Phase Seven's public evidence remains available. [Phase Seven evidence](https://github.com/myshra777-ai/garuda/tree/6dcf456d2f5077cabcf2b22a6b0fd71bb114bfd5/docs/benchmarks/phase-seven-engine)

## Artifact identity clarification (12 December 2026)

The historical README records executable SHA-256 `4de4bedc9308d8c10e28db96deb687d85fdf99a30d84397bf71a17f36e40f268`; [corpus.json](corpus.json) records `6c93ab3651a3cf607003b4d910722e4648b3512bceaaa000ab55d7f0da225b82`. These values differ. Both original records are preserved pending reconciliation against the release archive, extracted binary, published checksums, build configuration and original logs. Do not assume archive and executable hashes are interchangeable or that either value alone establishes exact artifact identity. The historical measured denominators are unchanged.
