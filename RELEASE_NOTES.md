# Garuda Engine v2.1.0

**Release date:** 2026-12-16 · **License:** Apache-2.0 · [Changelog](CHANGELOG.md) · [Install guide](INSTALL.md) · [Limitations](docs/LIMITATIONS.md) · [Release history](docs/RELEASE_HISTORY.md)

The exact source commit is shown on the [GitHub release](https://github.com/myshra777-ai/garuda/releases/tag/v2.1.0). Release evidence was produced in CI by `release-check.yml` on the release pull request.

v2.1.0 is a correctness release. Engine now analyses more of each repository, Talon works on repositories without Go, and changed test files are reported with their tests. Garuda Teams and Garuda Harness follow their own release gates.

## 1. What's new since v2.0.0

**Every language in a repository (#223)**
- v2.0.0 analysed one language per repository, chosen by the first project marker at the root (Go, then TypeScript/JavaScript, Python, Java).
- v2.1.0 detects every supported language from source files and nested project markers, and merges them into one graph in a fixed order.
- A language whose analysis fails or yields nothing is reported, and its files stay as coverage gaps.

**Talon beyond Go (#224)**
- Talon now publishes and guards workspace graphs for TypeScript, Python and Java repositories.
- Previously every `talon guard` on such a repository returned BLOCK with INCONCLUSIVE coverage, because the source digest required a Go module.
- Repositories with a `go.mod` keep the same binding, and still fail closed if Go discovery breaks.

**Test-file evidence (#226, #227, #233)**
- `talon guard`, `garuda check` and `garuda pr-brief` report each changed Go test file: whether the active build compiles it, its test/benchmark/fuzz/example identities, and its SHA-256.
- A CI workflow runs exactly those tests, uncached, and writes a receipt bound to the commit and file hashes. A skipped test, which plain `go test` reports as `ok`, fails the job.
- This evidence is report-only. Test files still count as coverage gaps in the strict gate until test-aware gate evidence ships (#208).

**Release check in CI (#230)**
- Pull requests labelled `release` run four checks against the previous release:
  - strict evaluation on six targets, in the shipped no-cgo configuration;
  - the expected tests for every changed test file;
  - the schema upgrade from the previous release;
  - nine G2 boundary cases.

**Fixes**
- Go entity rows record language `go` on every write path (#231).
- **Policies with package-qualified names now fire (#237).** `claim_exists` compared patterns with an entity's short name only, so patterns such as `^fmt\.Printf$` silently matched nothing and returned ALLOW. They now match the short name or `package.name`; short-name policies are unchanged. Found by replaying a documented architecture rule from a public Go repository offline: v2.0.0 allowed a local change that broke the rule; v2.1.0 blocks it at the exact line and leaves the real commit alone.
- Slice and array literals of a type now reference that type (#237).
- An explicit `--cgo=false` is kept when `check` or `talon` re-index; previously the verdict reported a false CRITICAL CGO drift (#237).
- A newer installed Go no longer crashes analysis; the affected imports fail closed with an actionable error (#236).

## 2. Limits to know before adopting
- **Test files are not yet gate evidence** (#208 phase 2).
- **`transitive_claim_exists` matches short names only**, and policy evidence (including baseline counts) is capped at 25 per predicate by default.
- **Merged multi-language graphs collapse exact duplicate relationships** (#232). No distinct dependency is lost.
- **Not analysed:** SQL, shell, Ruby and PowerShell. Java remains beta.
- **One repository per workspace.** Cross-repository analysis is part of Garuda Teams.
- All boundaries in [LIMITATIONS.md](docs/LIMITATIONS.md) apply.

## 3. Verification

**Release check on main `e25dd2b`** (workflow run 49721781166, against v2.0.0; the tagged commit adds only these notes): all 13 jobs passed: schema upgrade, expected tests, strict evaluation on 6 targets, and 9/9 G2 boundary cases.

**Release check (CI, release pull request #235, head `579bea9`, against v2.0.0):**

| Target | Outcome | Policy | Coverage | Analysed | Net-new |
|---|---|---|---|---|---|
| linux/amd64 · linux/arm64 · darwin/amd64 · darwin/arm64 · windows/amd64 · windows/arm64 | REVIEW | ALLOW (13/13) | PARTIAL | 21/70 | 0 |

- **Strict evaluation:** every target was indexed fresh and evaluated in the shipped no-cgo configuration. REVIEW comes from partial coverage; there was no BLOCK and no net-new violation.
- **Expected tests:** all 16 tests defined in Go test files changed since v2.0.0 passed, uncached. The receipt qualifies.
- **Schema upgrade:** upgrading from the v2.0.0 migrator succeeded, a second run was clean, and the fixture was preserved.
- **G2 boundary cases:** 9/9 passed. No stale ALLOW, and no ledger leaf was sealed for an invalid decision.

**Frozen-corpus A/B, v2.0.0 vs main** (`e6f7fdb`; linux/amd64, `CGO_ENABLED=0`; corpus `docs/benchmarks/phase-eight-engine/corpus.json`; 1 run with v2.0.0, 3 with main):

| Repository | Languages added by main | v2.0.0 languages (entities) | main languages (entities) | Entities | Relationships | Fingerprint |
|---|---|---|---|---|---|---|
| blnk | + javascript, python | go 1466 | go 1466, javascript 95, python 73 | 1466 → 1634 | 9047 → 9292 | changed · 3/3 stable |
| dlt | + javascript, typescript | python 34967 | javascript 173, python 34967, typescript 31 | 34967 → 35171 | 60370 → 58996 | changed · 3/3 stable |
| formance-ledger | + javascript, python, typescript | go 33296 | go 33296, javascript 78, python 155, typescript 546 | 33296 → 34075 | 123647 → 124447 | changed · 3/3 stable |
| garuda | + javascript, python, typescript | go 2667 | go 2667, javascript 236, python 233, typescript 53 | 2667 → 3189 | 14280 → 15275 | changed · 3/3 stable |
| hatchet | + javascript, python, typescript | go 17652 | go 17652, javascript 144, python 13854, typescript 14397 | 17652 → 46047 | 84488 → 105393 | changed · 3/3 stable |
| lightdash | none | javascript 4, python 267, typescript 122235 | javascript 4, python 267, typescript 122235 | 122506 → 122506 | 103122 → 103122 | same · 3/3 stable |
| medplum | none | javascript 362, python 11, typescript 35458 | javascript 362, python 11, typescript 35458 | 35831 → 35831 | 29845 → 29845 | same · 3/3 stable |
| medusa | none | javascript 2237, python 45, typescript 61831 | javascript 2237, python 45, typescript 61831 | 64113 → 64113 | 43378 → 43378 | same · 3/3 stable |
| openmeter | + javascript, python, typescript | go 90120 | go 90120, javascript 151, python 3277, typescript 2965 | 90120 → 96513 | 332011 → 340761 | changed · 3/3 stable |
| polar | none | javascript 412, python 68850, typescript 29267 | javascript 412, python 68850, typescript 29267 | 98529 → 98529 | 120279 → 120279 | same · 3/3 stable |
| saleor | none | python 59669 | python 59669 | 59669 → 59669 | 94411 → 94411 | same · 3/3 stable |
| trigger-dev | none | javascript 328, typescript 80570 | javascript 328, typescript 80570 | 80898 → 80898 | 57034 → 57034 | same · 3/3 stable |

- **Unchanged where nothing was added:** all six repositories where v2.1 adds no language have byte-identical fingerprints and counts.
- **Deterministic:** main produced the same fingerprint in 3/3 runs on all 12 repositories.
- **Nothing lost:** no repository lost an entity or a distinct relationship.
- **dlt:** the relationship count falls because 1,426 exact duplicate edges are collapsed (#232). The 58,944 distinct edges are all kept, and 52 are added.

The 30-repository research results are recorded in the engineering research archive; they were not re-run for this release.

## 4. Availability and upgrade
- **Archives:** Linux, macOS and Windows on amd64 and arm64. `release.yml` installs each archive natively on six runners before publication. FreeBSD amd64 and Android Termux arm64 archives are cross-built only.
- **Upgrading from v2.0.0:** there are no new migrations. Back up PostgreSQL, install the new binaries, and re-run `garuda analyze --save` on each workspace to pick up newly analysed languages. Coverage on multi-language repositories will rise.
- **Rollback:** reinstall the v2.0.0 binaries. The schema is unchanged.
