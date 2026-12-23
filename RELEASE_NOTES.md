# Garuda Engine v2.1.1

**Release date:** 2026-12-24 · **License:** Apache-2.0 · [Changelog](CHANGELOG.md) · [Install guide](INSTALL.md) · [Limitations](docs/LIMITATIONS.md) · [Release history](docs/RELEASE_HISTORY.md)

The exact source commit is shown on the [GitHub release](https://github.com/myshra777-ai/garuda/releases/tag/v2.1.1). Release evidence is produced in CI by `release-check.yml` on the release pull request.

v2.1.1 is a correctness patch. Engine stops silently losing or misattributing code in Python, Go and JavaScript, the same commit now produces the same fingerprint in any checkout, and the MCP server rejects arguments it used to ignore. There are no new migrations.

## 1. What's fixed since v2.1.0

**Python code no longer disappears (#254, #257, #260)**
- Five line-scanner defects made the parser lose every definition after: an inline triple-quoted string holding the other quote and a bracket; a line closing one triple-quoted string and opening the next; a same-delimiter f-string (3.12+); a backslash-continued `def` header. Parenthesised imports were read as one name, so calls fell back to name guessing.
- None produced a diagnostic. On Graphify @ `10e7522`, v2.1.0 found 2,720 of 3,020 functions; v2.1.1 finds 3,020. Production callers of `extractors.base._make_id`: 181 → 222 of 222. Calls bound to the wrong same-named function: 25 → 2 (the 2 real ones).

**Go calls in package-level initializers (#242)**
- Calls inside `var`/`const` initializers (every cobra `RunE`) were dropped, or credited to the preceding function. They now belong to the package, as their references already did.

**Reproducible evidence (#240, #261)**
- The graph fingerprint included the absolute checkout path; the same commit in two directories reported two fingerprints.
- The TypeScript/JavaScript parse cache was shared by the tree-sitter (CGO) and fallback parsers without recording which produced an entry. A CGO build, including `go test`, could cache a module missing a function that shipped binaries then served.

**MCP arguments (#241)**
- An argument a tool does not accept was ignored: `find_entity({"query": …})` returned the workspace's top 50 entities. Unknown arguments are now an error that lists the accepted ones.

## 2. What's new
- **Core MCP toolset (#243):** `GARUDA_MCP_TOOLSET=core` advertises 13 tools (about 2.3k tokens of schema instead of 9.1k). Opt-in; the default stays `full`. `garuda-mcp --schema-costs` lists schema sizes, and a CI gate holds both budgets.
- **Agent handoff (#256, #258):** `scripts/agent_handoff.py` publishes, discovers and verifies handoffs between coding agents through the existing continuity tools.
- **Offline guided tour (#249):** `garuda-guard demo --offline` opens a self-contained local walkthrough; no server, database or API key.
- **Dashboard (#244):** workspace overview by default, navigation grouped by task.

## 3. Limits to know before adopting
- **Python dataclasses with only builtin-typed fields** (`x: int`) get no generated `__init__` entity.
- **Tree-sitter (CGO) and fallback parsers disagree on some JavaScript** (for example arrow functions assigned to `const`). Shipped binaries use the fallback parser.
- **Test files are not yet gate evidence** (#208 phase 2); a staged Go test file raises the coverage gate to REVIEW.
- **`transitive_claim_exists` matches short names only**, and policy evidence is capped at 25 per predicate by default.
- All boundaries in [LIMITATIONS.md](docs/LIMITATIONS.md) apply.

## 4. Verification
- **Graphify @ `10e7522`**, compared with CPython's `ast`: 3,020/3,020 functions at the correct file and line; the 22 functions CPython's parser doesn't report are TypeScript functions and dataclass `__init__`s.
- **Python differential run** (#257, #260): 6,896 stdlib and site-packages files, before and after, with no regressed file.
- **Truth suite:** the 20-fixture suite is unchanged (entity P/R 100/100, relationship P/R 94.6/100).
- **Cross-backend cache, end to end** (#261): after a CGO build warms a shared cache, v2.1.0's shipped binary loses a JavaScript function; v2.1.1's keeps it.
- **Release check (CI, release pull request #264, head `8aaafb0`, run 51407707431, against v2.1.0):** all 13 jobs passed.

| Target | Outcome | Policy | Coverage | Analysed | Net-new |
|---|---|---|---|---|---|
| linux/amd64 · linux/arm64 · darwin/amd64 · darwin/arm64 · windows/amd64 · windows/arm64 | REVIEW | ALLOW | PARTIAL | 18/68 | 0 |

  - **Strict evaluation:** every target was indexed fresh in the shipped no-cgo configuration. REVIEW comes from partial coverage; there was no BLOCK and no net-new violation.
  - **Expected tests:** all 17 tests defined in Go test files changed since v2.1.0 passed, uncached. The receipt qualifies.
  - **Schema upgrade:** upgrading from the v2.1.0 migrator succeeded.
  - **G2 boundary cases:** 9/9 passed.

## 5. Availability and upgrade
- **Archives:** Linux, macOS and Windows on amd64 and arm64; `release.yml` installs each archive natively before publication. FreeBSD amd64 and Android Termux arm64 are cross-built only.
- **Upgrading from v2.1.0:** no new migrations. Install the new binaries and re-run `garuda analyze --save` on each workspace: stored fingerprints change once (#240), and the TypeScript/JavaScript parse cache is rebuilt on first use (#261).
- **MCP clients** that send arguments a tool does not declare will now get an error (#241); drop the extra keys.
- **Rollback:** reinstall the v2.1.0 binaries. The schema is unchanged.
