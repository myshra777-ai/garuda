# Garuda Engine v2.0.0

**GitHub publication:** 2026-12-14, 16:25 UTC · **Embedded release date:** 2026-12-15 · **License:** Apache-2.0 · [Changelog](CHANGELOG.md) · [Install guide](INSTALL.md) · [Limitations](docs/LIMITATIONS.md) · [Release history](docs/RELEASE_HISTORY.md)

The exact source commit is shown on the [GitHub release](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0). The evidence in section 3 was recorded at `d1efaaa`. Between that commit and the tag, the only changes are documentation and the release-date metadata (`capabilities.json` and `internal/version/manifest.go`).

This is the first stable Engine release since v1.9.16. It replaces the v2.0.0-rc.1 prerelease. Engine stays free under Apache-2.0. Garuda Teams and Garuda Harness follow their own release gates and are not part of this release.

## 1. What's new since v1.9.16

**Languages and analysis**
- **JavaScript.** Plain and mixed JavaScript projects are analysed: `.js`, `.mjs`, `.cjs` and `.jsx`, CommonJS `require`, dynamic `import()`, and `allowJs` TypeScript projects (#190).
- **More accurate TypeScript and JavaScript extraction.** This covers literal and type-only imports and imports across file extensions (#196). It applies to the static release binaries too (#217).
- **Python.** Standard-library and `importlib` imports are classified correctly (#196).
- **Offline Go builds.** `replace` directives and `GOMODCACHE` dependencies are resolved without network access. An import that still cannot be resolved is reported explicitly, not left as a silent `analysis_complete=false` (#194).
- **Fewer false positives.**
  - The dynamic-import diagnostic no longer matches strings, template literals or regexes (#192).
  - Fixture exclusions match repository-relative paths only (#193).
  - Hygiene reports leave test suites out of the duplicate and dead-symbol findings (#187).

**Speed**
- **Incremental analysis.** Dependency-aware caching of ASTs and the disk index, and graph updates that persist only what changed (#198).
- **Faster indexing.** Cached Go export data that keeps standard-library identity, parallel TypeScript parsing, and batched database writes (#200).

**Policies and governance**
- **Absent scope is no longer a pass.** A policy whose scope is absent returns INCONCLUSIVE. Retired policies are reactivated only with an explicit `--reactivate` (#188).
- **Per-workspace policy registry.** Policies are registered per workspace and keep their definitions, and retired policies keep a tombstone (migrations 106–107).
- **Integrity fixes (#215).**
  - A policy or graph change made while an evaluation is running can no longer produce a stale ALLOW or seal a ledger entry for an invalid decision.
  - Two concurrent first writes to a new ledger no longer conflict.
  - Knowledge is bound to its repository, and evidence errors fail closed in the CLI and MCP.
- **Starter policy wording corrected.** Its reason text now says "Requires human review before merge". The earlier text described a co-sign mechanism that never existed. The policy's logic is unchanged.

**Knowledge and context**
- **Documentation from your own repository.** Documents in the repository are indexed and retrieved with a token budget (#197, migrations 109 and 111).
- **Continuity Envelope.** Agent hand-offs are checked against the Continuity Envelope contract (r7.v1). Secrets are kept out of them, inspection does not consume them, and drift fails closed (#199).

**MCP and clients**
- **60 MCP tools in both naming profiles.** The portable profile is for clients that restrict tool names (#186).
- **Tenant and workspace isolation fails closed.** This applies to every tool and to resuming a session (#186, #195).
- **Antigravity.** `garuda doctor` detects Antigravity's portable MCP profile and checks client hooks honestly (#189).

**Installation and provenance**
- **Binary provenance.** Release binaries are stamped with their provenance, and this now works from a git worktree too (#171, #203).
- **Installers.** Native PostgreSQL provisioning is fixed, Unix gets a portable PostgreSQL that needs no client tools, and the default installer installs the stable version again (#167, #172, #173).

## 2. Limits to know before adopting

- **Test files are not indexed by Talon.** Changes to `_test.go` files are shown as coverage gaps, not analysed. Test-aware evidence is tracked in #208. CI test runs remain the evidence for test code.
- **Some languages are not analysed.** SQL, shell, Ruby and PowerShell files are listed as "languages Garuda does not analyze yet". Java remains beta.
- **One repository per workspace.** Each Engine workspace analyses a single repository, and multiple enabled repositories fail closed. Cross-repository analysis and the organization-wide graph are part of [Garuda Teams](docs/PAID_TIERS_AND_CAPABILITIES.md).
- **ADR-0004.** Two claims recovered from history have no established origin.
- **A partial-coverage result is not a pass.** Garuda's strict gate on its own `v1.9.16...v2.0.0` diff returns **REVIEW**:
  - 0 net-new violations;
  - all 13 policies ALLOW;
  - evidence coverage PARTIAL: 126 of 379 changed files analysed, in the shipped no-cgo configuration.

  Most of the unanalysed files are test files, Python scripts and unsupported languages (see section 3). Treat REVIEW on your own repositories the same way: look at the coverage gaps before merging.
- All existing boundaries in [LIMITATIONS.md](docs/LIMITATIONS.md) still apply.

## 3. Verification

Unless a CI result says otherwise, everything below was run locally on disposable PostgreSQL 16 containers at commit `d1efaaa`.

**CI on `main` at `d1efaaa` (the merge of #218).** All six workflows passed:
- CI & Governance Engine;
- Semantic Correctness;
- Architectural & Data-Logic PR Gate;
- CI Hygiene;
- Native Windows and macOS acceptance;
- CodeQL.

**Strict release evaluation, `v1.9.16...d1efaaa`.** Each of the six targets (`linux`, `darwin` and `windows`, each on `amd64` and `arm64`) was indexed fresh, and `--coverage-gate strict` was run on it:

| Build configuration | Outcome on every target | Policies | Net-new | Coverage |
|---|---|---|---|---|
| cgo on | REVIEW | 13 ALLOW | 0 | PARTIAL, 125/379 |
| cgo off (shipped) | REVIEW | 13 ALLOW | 0 | PARTIAL, 126/379 |

The release binaries are built with `CGO_ENABLED=0`, so the cgo-off row is the configuration that ships. In that evaluation the no-cgo TypeScript parser was analysed. The 253 changed files that were not analysed are:
- 124 non-code files;
- 89 Go test files (see #208);
- 12 Python files;
- 3 JavaScript files under `scripts/` and the dashboard;
- 4 Go files outside the evaluated build configuration:
  - the cgo-only TypeScript parser;
  - two platform files, for other-OS checkout identity;
  - `tools/lint`;
- 21 files in unsupported languages: 12 shell, 7 SQL, 1 Ruby and 1 PowerShell.

**Expected-test check.** Every top-level test function in the Go test files changed since v1.9.16 was listed, then run with `-count=1` against a disposable migrated database: **212 of 212 passed**, with 0 failed, skipped or missing. Three helper-only files contain no tests.

**Schema upgrade.**
- The v1.9.16 migrator was run first, a fixture workspace was added, and then the current migrator was run.
- The upgrade succeeded, and a second run changed nothing.
- The fixture was preserved, and the new tables (for example `talon_graph_publications`) are present.

**Earlier candidate evidence.** These runs were on `release/v2-acceptance` on 13 December, before #217 and #218. They are recorded here as candidate evidence, not release evidence.
- **Medium benchmark, 40 samples per mode, with no deadlocks:**

  | Mode | Median |
  |---|---|
  | Cache hit | 335 ms |
  | Cold | 860 ms |
  | Concurrent write | 1,413 ms |

- **G2 boundary cases.** All 8 pass, and so does the new interrupted-publication case. As the negative control, the interrupted-publication case fails on the pre-repair candidate. These fixtures are not yet in CI.


## 4. Availability and upgrade

- **Archives** for Linux, macOS and Windows on amd64 and arm64. Each is checked with SHA-256 and a GitHub build attestation, and `release.yml` installs it on all six runners before publication.
- **FreeBSD amd64 and Android Termux arm64** archives are cross-built and checked for integrity. They have not been installed natively.
- **Upgrading from v1.9.16.**
  - Back up PostgreSQL and keep your v1.9.16 binaries.
  - Run the new `migrate`, which applies migrations 106–111.
  - In each workspace, check that representative policies still give the decision you expect before enforcing them in CI.
- **Rollback.** Restore the pre-migration backup and use the v1.9.16 binaries. Running v1.9.16 against a database that has already been migrated was not tested.
- **Unchanged identities.** The CLI, MCP, package and site identities are the same as v1.9.16.
