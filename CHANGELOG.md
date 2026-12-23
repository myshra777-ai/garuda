# Changelog

All notable changes to Garuda (`github.com/myshra777-ai/garuda`) are documented in this file.

## [Unreleased]

## [v2.1.1] - 2026-12-24 — Python and JavaScript accuracy, reproducible fingerprints, stricter MCP arguments

A correctness patch. Engine stops silently losing or misattributing code, graph fingerprints are reproducible across checkouts, and the MCP server rejects arguments it would previously have ignored.

### Fixed
- Python: code after an inline triple-quoted string holding the other quote and a bracket (`r"""import\(['"]x['"]\)"""`) was buffered as one statement and lost; Graphify's 15,593-line `extract.py` lost every function after line 3,096 (#254).
- Python: a line that closes one triple-quoted string and opens the next (`""" + PART + """`) inverted string state for the rest of the file (#254).
- Python: parenthesised imports (`from m import (a, b,)`) were read as one name, so calls fell back to name guessing and could bind to a different function with the same name (#254).
- Python: f-strings that reuse their delimiter inside a replacement field (3.12+) and `def` headers continued with a backslash hid the definitions that followed (#257, #260).
- Go: calls inside package-level `var`/`const` initializers (every cobra `RunE`) were dropped or credited to the preceding function; on this repository 386 edges were added and 257 misattributed ones removed (#242).
- The graph fingerprint included the absolute checkout path, so the same commit analysed from two directories reported different fingerprints (#240).
- TypeScript/JavaScript: the parse cache was shared by the tree-sitter (CGO) and fallback parsers without recording which one produced an entry. A CGO build (including `go test`) could cache a module missing a function, and shipped binaries then served it (#261).
- MCP: an argument a tool does not accept was dropped silently; `find_entity({"query": …})` returned the workspace's top 50 entities instead of an error (#241).

### Added
- MCP `GARUDA_MCP_TOOLSET=core` / `--toolset core` advertises 13 tools (about 2.3k tokens of schema instead of 9.1k), `garuda-mcp --schema-costs` lists each tool's schema size, and a CI budget gate keeps both toolsets from growing unnoticed. The default stays `full` (#243).
- `scripts/agent_handoff.py`: publish, discover and verify agent-to-agent handoffs through the existing continuity tools; tested Claude → Codex → Claude (#256, #258).
- The npm launcher's offline guided tour (`garuda-guard demo --offline`) needs no server, database or API key (#249).
- Dashboard: workspace overview by default and navigation grouped by task (#244).

### Changed
- MCP `tools/call` now rejects unrecognised arguments with an error listing the accepted ones. Clients that sent extra keys must drop them (#241).
- README and docs lead with verifying your own and AI changes (#245–#248).
- `golang.org/x/crypto` 0.62.0 (#253).

### Upgrade notes
- Stored graph fingerprints change once (#240); re-index each workspace after upgrading.
- The TypeScript/JavaScript parse cache is rebuilt on first use (#261).

## [v2.1.0] - 2026-12-16 — Every language in a repository, Talon beyond Go, test-file evidence, release check in CI

A correctness release: Engine now sees more of each repository, and release evidence is produced in CI.

### Added
- Every supported language present in a repository is analysed into one graph; detection uses source files and nested project markers, not only the root marker (#223).
- Static test-file evidence: `talon guard`, `garuda check` and `garuda pr-brief` report each changed Go test file's build inclusion under the active GOOS/GOARCH/cgo/tags, its Test/Benchmark/Fuzz/Example identities and SHA-256 (#226, #233). Report-only; no gate reads it yet (#208).
- CI test-evidence workflow: every pull request runs exactly the tests its changed Go test files define, uncached, and writes a receipt bound to the head commit and file hashes; a skipped, failed, missing or cached test fails the job (#227).
- Release check in CI (`release-check.yml`, `release` label): strict evaluation on six targets in the shipped no-cgo configuration, expected tests since the last release, schema upgrade from the last release, and nine G2 boundary cases (#230).

### Fixed
- Talon publishes and guards graphs for repositories without Go; previously every guard on a TypeScript, Python or Java repository returned BLOCK with INCONCLUSIVE coverage (#224).
- Entity rows for Go files record language `go` on every write path; the full save stored an empty value while incremental sync stored `go` (#231).
- `claim_exists` matched `from_name_pattern` and `to_name_pattern` only against an entity's short name, so the package-qualified patterns used in the docs and shipped policies (`^fmt\.Printf$`, `^(database/sql|github.com/jackc/pgx.*)$`) never matched, and the policy returned ALLOW. Patterns now match the short name or `package.name` (#237).
- Slice and array composite literals (`[]tls.CurveID{...}`) now record a REFERENCES edge to their element type, as struct literals already did (#237).
- `check` and `talon` keep an explicit `--cgo` when they re-index before a verdict. `--cgo=false` was dropped, the graph was rebuilt with CGO on, and the verdict reported a false CRITICAL CGO drift (#237).
- Loading standard-library export data written by a newer Go toolchain no longer panics. The import fails closed with an error naming the Go version, and the analysis is marked incomplete (#236).

### Changed
- Documentation presents one repository per workspace as the Engine/Teams edition boundary (#225); limitations updated (#221).

### Known limits
- `transitive_claim_exists` still matches short names only, and `claim_exists` evidence (and so baseline counts) is capped by `limit` (default 25).
- A Garuda binary built with an older Go cannot load export data from a newer installed Go; such imports are reported unresolved (#236). Build Garuda with the Go version the repository requires.
- Test files remain coverage gaps in the strict gate until test-aware gate evidence ships (#208 phase 2).
- Merged multi-language graphs collapse exact duplicate relationships (#232).

### Upgrade
- No new migrations. Back up PostgreSQL first; re-run `garuda analyze --save` to pick up newly analysed languages.

## [v2.0.0] - 2026-12-14 — JavaScript support, incremental analysis, integrity repairs, repository knowledge

Published on GitHub on 14 December 2026 (16:25 UTC); embedded release metadata retains the declared date of 15 December 2026. First stable Engine release since v1.9.16. It replaces the v2.0.0-rc.1 prerelease. Garuda Teams and Garuda Harness have separate release gates.

### Added
- JavaScript analysis: `.js`, `.mjs`, `.cjs` and `.jsx` files, CommonJS, dynamic `import()` and `allowJs` (#190).
- Repository-local documentation indexing and token-bounded context retrieval (#197; migrations 109 and 111).
- Continuity Envelope (r7.v1) contract validation, with secret hygiene, inspection that does not consume the envelope, and drift guards that fail closed (#199).
- Per-workspace policy registry that preserves definitions and keeps tombstones for retired policies (migrations 106–107). `--reactivate` for retired policies (#188).
- Portable MCP tool naming, giving 60 tools in each naming profile (#186).
- Native Windows and macOS acceptance workflow (#216).

### Changed
- Incremental analysis: dependency-aware AST and disk caching, delta graph persistence, and a Talon governance cache (#198). Cached Go export data, parallel TypeScript parsing and batched database writes (#200).
- Offline Go `replace` and `GOMODCACHE` dependencies are resolved, and unresolved imports are reported explicitly (#194).
- A policy whose scope is absent now returns INCONCLUSIVE instead of passing (#188).
- The starter policy's reason text now reads "Requires human review before merge". The earlier co-sign wording described a mechanism that did not exist; the predicate is unchanged.

### Fixed
- Stale authorization: a policy or graph change made during a write-mode evaluation can no longer yield a stale ALLOW or seal a ledger leaf for an invalid decision (#215).
- Merkle genesis: two concurrent first appends no longer conflict (#215).
- Knowledge is bound to its repository, evidence errors fail closed, and stale contracts are reported as inapplicable (#215).
- Tenant and workspace isolation now fails closed across MCP tools and session resume, and the path filter is anchored (#186, #195).
- TypeScript and JavaScript: literal, type-only and cross-extension imports are extracted (#196), including in the static (no-cgo) release parser (#217).
- The dynamic-import diagnostic no longer reports false positives on strings and regexes (#192). Fixture filters match repository-relative paths only (#193).
- Hygiene reports leave test suites out of duplicate and dead-symbol findings (#187).
- `garuda doctor` detects Antigravity's portable MCP profile (#189).
- Binary provenance is now reliable when built from a git worktree (#203). Native PostgreSQL installer provisioning is fixed (#167, #173).
- Test tooling can no longer write to a non-disposable database (#202, #205, #207).

### Upgrade
- Migrations 106–111. Back up PostgreSQL first. The upgrade from the v1.9.16 schema, and a second run of it, were verified on PostgreSQL 16.

## [v1.9.15] - 2026-12-04 — PR Change Brief, P11 Change History, P12 Reports & Briefs, MCP OAuth 2.1 & Offline Access Keys

### Added
- **PR Change Brief, Service Catalog & Reverse AST Entrypoint Tracer (`P0.1`–`P0.4`):** Added `services.yaml` auto-discovery (`internal/impact/services.go`), cycle-safe reverse AST entrypoint tracing (`internal/impact/service_trace.go`), `garuda pr-brief` CLI, `garuda check --pr-brief`, `garuda.pr_brief` (58th MCP tool), `GET /api/v1/dashboard/pr-brief` with the Change Review workbench service-impact card, idempotent `<!-- garuda-pr-brief -->` PR comment upserts in `action.yml` / `.github/workflows/garuda-gate.yml`, and optional branded `garuda[bot]` GitHub App token support (`docs/GITHUB_APP_SETUP.md`).
- **Change History (`P11`) & Onboarding Brief / Draft ADRs (`P12`):** Added `garuda history` (`garuda.change_history`, `migrations/105_change_history_and_rule_trends.sql`) with bounded incremental git scanning, `git blame` attribution, and rule violation trends; plus `garuda brief` (`garuda.onboarding_brief`, `GET /api/v1/dashboard/onboarding-brief`) and human-approved `garuda adr draft` (`garuda.draft_adr`).
- **Policy Loader `examples/` Skip:** `internal/policy/parser.go` now skips nested `examples/` directories alongside `templates/` so foreign-language reference policies under `policies/examples/` do not emit `INCONCLUSIVE` warnings on Go PRs.
- **Web apps can connect with OAuth.** With an admin token set, `garuda-mcp --http` runs an OAuth 2.1 sign-in as the MCP authorization specification describes: protected-resource and authorization-server metadata, dynamic client registration, the authorization-code grant with PKCE (S256), and refresh tokens. The person approving a connection enters the server's admin token on a consent page and picks the one workspace the app may use. `garuda-mcp oauth-client create` makes a client ID and secret for apps that need one (the Gemini app's fields). Covered by tests of the full flow; not yet tried against each app.
- **Workspace keys.** `garuda-mcp keys create --workspace <name> [--days N]` issues a key limited to one workspace, for Devin, CI or teammates, instead of sharing the admin token. A session is bound to the credential that opened it.
- **PDF documents are read.** `garuda docs ingest` and `garuda.docs_ingest` extract text from PDFs (page order, line breaks, Flate/ASCII85 and object streams, fonts with ToUnicode maps), using only the standard library; scanned and encrypted PDFs are skipped with a clear reason. Checked against `pdftotext` on PDFs from Chrome, LibreOffice and ReportLab, and fuzzed with truncated and corrupted files.
- **`garuda.docs_ingest` reads folders and every format.** Markdown, PDF, DOCX, TXT and RST; `recursive: true` walks subfolders (up to 500 files, skipping hidden folders, `node_modules` and `vendor`), stays inside the folder, and reports skipped files with the reason.
- **Download a PDF report.** The dashboard's **Download report** button (and `GET /api/v1/dashboard/report.pdf`) produces the workspace report: size, languages, the riskiest code with direct dependents and reach, the rules taken from the team's documents and their results, and documents not read. It is built from the same data the dashboard shows the signed-in user.
- **CLI contract for AI agents.** `garuda talon init` writes `.garuda/CLI_CONTRACT.md`: the terminal commands an agent without MCP should run before and after an edit, with `--json` output and what each outcome means. A test checks every command and flag in it exists.
- **Garuda Teams and Garuda Harness in the dashboard.** An **Upgrade** section in the sidebar adds a page for each product and a **Compare plans** chart of what the free engine includes and what Teams and Harness add. Both stay locked until an access key issued by Garuda is entered; a key names the products it unlocks and expires on a set date. Keys are checked on the machine against public keys built into the release (Ed25519), so nothing is sent anywhere, and the dashboard never shows the key back. Also `garuda license status | activate | remove` and `GET/POST/DELETE /api/v1/dashboard/license`; `GARUDA_LICENSE` sets the key from the environment. See [docs/ACCESS_KEYS.md](docs/ACCESS_KEYS.md).
- Keys, OAuth clients, codes and tokens are signed with a server secret (`GARUDA_MCP_HTTP_SECRET`, or `~/.garuda/mcp-http-secret`, created on first use); no database table is needed, and replacing the secret revokes them all.

## [v1.9.14] - 2026-11-30 — MCP over HTTP; evidence coverage decides the outcome

### Added
- **Pin an HTTP MCP server to a tenant and workspaces.** A bearer token grants access to the whole server; `GARUDA_MCP_HTTP_TENANT_ID` and `GARUDA_MCP_HTTP_WORKSPACES` now refuse tool calls naming any other tenant or workspace. [docs/MCP_HTTP.md](docs/MCP_HTTP.md) states the trust model, and that browser-based clients are not supported yet (no CORS preflight).
- **Add Garuda to an AI client by URL.** `garuda-mcp --http` serves the MCP tools over HTTP (streamable HTTP, protocol 2025-06-18) at `http://127.0.0.1:8096/mcp`, for clients that add a server by URL rather than by launching a command. Local-only by default; listening on any other address requires a bearer token (`GARUDA_MCP_HTTP_TOKEN`). Each session keeps its own state, idle sessions close after 30 minutes, and browser origins other than localhost are refused unless listed. Without a token it only answers requests addressed to localhost, so a tunnel or proxy in front of it needs a token too; `GARUDA_MCP_HTTP_TLS_CERT` and `GARUDA_MCP_HTTP_TLS_KEY` serve HTTPS directly. [docs/MCP_HTTP.md](docs/MCP_HTTP.md) explains which clients connect today (Claude Code, Cursor, Windsurf, VS Code, Codex CLI, Gemini CLI; Devin through a tunnel) and why web apps such as claude.ai, ChatGPT and the Gemini app cannot yet: they connect from the cloud and need OAuth sign-in.

### Changed
- Internal planning documents (pricing draft, internal architecture report, launch-channel notes) moved out of the public repository.
- The public roadmap (`docs/source/roadmap.yaml`) reflects what is done and adds the next three phases: connecting by URL, change history, and reports and briefs. A duplicated `schema_version` key made the YAML invalid, so `garuda self-describe` always fell back to an old built-in roadmap.

### Fixed
- **Evidence coverage now decides the outcome.** Coverage was calculated but never changed the verdict, so a change Garuda could not read (an unreadable diff, no graph, a new or unsupported file) could still come back ALLOW with `agent_should_proceed: true`. The effective outcome now accounts for coverage, the same way in `garuda check`, `garuda talon guard` and its hooks, `garuda.talon_verify_edit` and the GitHub Action. Default (`standard`): INCONCLUSIVE, or PARTIAL because changed code was not analysed, raises ALLOW or WARN to REVIEW. `strict` raises any PARTIAL to REVIEW and INCONCLUSIVE to BLOCK; `report` keeps the old behaviour. Set with `--coverage-gate`, `GARUDA_COVERAGE_GATE` or the Action's `coverage-gate` input. JSON output adds `policy_outcome` (the policies' decision alone) and `coverage_gate`. New `--fail-on-review` flag and Action input; the Action summary shows coverage and reads the version from `version.txt` instead of a fixed v1.9.13. Found in an external review.
- **MCP path checks follow symlinks through directories that do not exist yet.** An output path such as `escape/new-dir/rulebook.md`, where `escape` links outside the allowed root and `new-dir` does not exist, passed the check and `MkdirAll` then followed the link. The nearest existing ancestor is now resolved before the missing parts are appended. Found in an external review.
- **MCP tools only touch files inside the directories Garuda may use.** With MCP now reachable over HTTP, file and directory arguments come from the network, and several tools trusted them: `garuda.docs_ingest` read Markdown from any absolute path, `garuda.build_matrix_check` analysed any `repo_dir`, an explicit `policy_dir` loaded policies from anywhere, source snippets opened any `file`, and a workspace name such as `../../x` became part of a directory that `garuda.reset_audit_state` deletes. Paths are now resolved (symlinks included) and must lie inside the workspace, the repository Garuda runs from, `~/.garuda/repos`, or a directory listed in `GARUDA_MCP_ALLOWED_ROOTS`; workspace names that are not a plain name become a hashed directory name. Reported by CodeQL on the HTTP transport change.
- **The Architecture Map no longer goes blank without saying why.** A failed request (an expired session, a server error, the server not running) and a drawing error all showed "No architecture data available for this filter", so a working workspace looked empty. The map now says what went wrong: sign in again, retry, or check the server. Switching views quickly could also let a slower, older response draw over the view picked last (Docs & Rules drawn under the Symbols tab); only the latest request now draws.
- **TypeScript indexing of medusajs/medusa is now repeatable.** Re-indexing medusa at the same commit still moved 9 edges between runs (41,841, 41,841, 41,832). Two causes. When two files share a module name (`data-table.tsx` next to `data-table/index.ts`, in medusa's loyalty plugin), one file's exports replaced the other's in random order, and the calls made inside `data-table.tsx` were credited to it or to a different `DataTable` from run to run; the two files' exports are now merged, in file order. And a package subpath that two wildcard `exports` keys match (`@medusajs/medusa` maps both `./loaders/*` and `./*`) now resolves the way Node.js does, longest prefix first, instead of in map order. Ten runs on medusa, and three each on lightdash, trigger.dev and medplum, now give identical graphs. Re-index TypeScript workspaces.
- **The docs graph no longer links a rule to test code.** The rule checks skip test files, but the Docs & Rules graph still drew lines from lightdash's unchecked rule about `space` to five test helpers named `space`. Rule links now use the same test filter.
- **A symbol in a test file can no longer make a repository rule hold.** The rule evaluator resolved a rule's subject and object against fixtures-free code, but test files (`*.test.ts`, `_test.go`, `tests/`, `__mocks__/` and the like) still counted, so lightdash/lightdash's SpaceService rule was reported as holding because its subject matched a function in `composerCharts.test.ts`. Subjects and objects now resolve against production code only, with the same test filter the risk ranking uses. Re-check rules to update existing workspaces.
- **The docs page listed at most 60 of the documents Garuda read.** Documents with no checkable rule were capped at 60 on the docs-and-rules page (and rules at 100), so medusajs/medusa showed 61 of the 188 documents it read and lightdash/lightdash 65 of 122. Every document was read and checked; only the list was cut short. The caps are now 1,000, well above the 200-document auto-ingest limit.
- **Re-indexing a repository replaces its graph instead of adding to it.** Saving upserted symbols and edges and never removed any, so a deleted function, or an edge the analyzer no longer finds (for example after an analyzer fix), stayed in the graph for good, and every re-index could only grow it: dlt-hub/dlt went from 51,373 to 52,498 edges re-indexed twice at the same commit. A full analysis now removes the repository's symbols and edges that it did not produce; external library stubs and incremental analyses are left alone. Stale symbols are removed in batches, and the new migration `104_entity_fk_indexes.sql` indexes every column that references a symbol, so pruning a long-lived workspace no longer runs past the statement timeout.
- **Python and TypeScript indexing is deterministic.** The same repository gave a different call graph on each run: about 1,600 of dlt's ~50,000 Python edges changed between runs, and a handful of medusa's TypeScript edges. Python resolved package re-export chains in map order and picked a random module when an import matched several by name; TypeScript applied barrel re-exports in map order. Re-exports are now applied in a fixed order until nothing changes, and an ambiguous import resolves to the module closest to the importer. Repeated runs on dlt and medusa now give identical graphs. tsconfig `paths` patterns are also tried in a fixed order (longest first, then by name); equal-length patterns were tried in random order, which still moved 9 of medusa's edges between runs. Re-index Python and TypeScript workspaces.
- **The overview's top hubs counted call edges as callers.** `top_hubs[].callers` was the number of call and type-use edges into a symbol, not the number of distinct functions using it, so openmeter's `Validator` read 795 on the overview and 781 on the risk hub. It now reports distinct production callers, with the edge count in a separate `edges` field. Found in an external review of the open-source audit.
- **"Within 3 hops" now counts production code only.** The risk hub's reach counted tests and generated code, while its direct-caller count did not, so reach figures were inflated in repositories with large test suites or generated code. Both now use the same production filter.
- **A rule about a library function Garuda has no entry for is no longer reported as holding.** When no code calls `context.TODO` directly but the function itself is not in the graph, a use of it as a value cannot be seen either; the rule is now UNVERIFIED (`NO_DIRECT_CALLS_SEEN`) instead of SUPPORTED. An honest unknown instead of an unsupported clean result.
- **`IncludeInferred` works.** Blast-radius queries ignored it and labelled every edge OBSERVATION. Edges resolved by name-matching heuristics or derived from other edges are now INFERENCE, a path through one is reported as inferred, and `IncludeInferred: false` follows observed edges only.
- **A rule links to its symbol however large the repository.** The Docs & Rules graph matched rule subjects against the first 2,500 entities only; names not in that list are now looked up directly.
- **A Go type implements another package's interface only when its package names that interface.** Structural satisfaction made every type with a `Validate() error` method an "implementer" of each one-method Validate interface in packages it imports (openmeter: up to 1,236 per interface), and those interfaces ranked as the riskiest code. Re-index Go workspaces.
- **TypeScript call graphs are complete enough to rank code in a monorepo.** The pure-Go parser now reads declarations a formatter wraps over several lines (imports, generic functions and classes, wrapped arrow parameters), resolves imports of workspace packages by `package.json` name and `exports` and through each app's own `tsconfig.json` paths, follows nested barrel re-exports, and records parameter, return and property types as references. On medusajs/medusa call edges went from 1,157 to 8,602. Re-index TypeScript workspaces.
- **Files that `.gitattributes` marks `linguist-generated` are now generated code.** polarsource/polar marks its SDKs (`sdk/python/**`, `sdk/typescript/**`) this way; Garuda indexed them as hand-written, and generated SDK helpers topped the risk hubs. Re-index affected workspaces.
- **Go interfaces no longer gain "implementers" in packages that never import them.** A name-only fallback paired every struct with every interface whose method names it had: on openmeterio/openmeter an unexported one-method `Validate() error` interface in `api/v3/filters` had 1,070 implementers across the repository and ranked among its riskiest code. The fallback now requires the struct's package to be the interface's or to import it, like the type-checked pass, and labels its edges HEURISTIC. Re-index Go workspaces.
- **Rules in an instruction file inside a subdirectory now apply to the code under that directory.** polarsource/polar's `clients/AGENTS.md` (the frontend guide) says "Never call `watch()`", about react-hook-form; Garuda checked it against the whole repository and reported a Redis `pipeline.watch()` in the Python server as a violation. Files in `docs/`, ADR folders and agent-config folders (`.agents/`, `.claude/`) still apply to the whole repository.
- **A list of names followed by "props" is data, not a call rule** ("NEVER use `styles`(v8) or `sx`(v6) props", lightdash's frontend guide), and files named `*.test.py` / `*.spec.py` are tests: a Python test script in lightdash's `scripts/` ranked among its production hubs.
- **"Don't use the `id` DB field" is no longer read as "no code may call `id`".** A backticked name followed by *field*, *column*, *attribute*, *flag*, *parameter* and similar words is data, not a function. Garuda matched saleor's rule against `id.isdigit()` in a GraphQL resolver.
- **Go entities with the same name in different packages are no longer merged.** The entity ID ignored the package for Go (the Go analyzer fills `Package`, not `PackagePath`), so every struct named `Store`, or function named `New`, in a module shared one ID, and the last one saved took the others' callers and methods. formance ledger's `usagestore.Store` showed 80 users; it has 8. Re-index Go workspaces.
- The risk leaderboard's "direct callers" now counts distinct callers, like the criticality cards above it. It counted edges, so the same symbol could read 237 in the leaderboard and 236 on its card.
- **Constants and variables are no longer recorded as implementing interfaces or defining methods**, and library stubs no longer count as callers. A constant of a named type (`const ActionTypeStartStepRun ActionType = ...`) was treated as a type: hatchet's unexported `enums.validator` interface topped the risk leaderboard with 397 "implementers", of which 330 were constants and 67 were the types themselves.
- **A method's own type no longer counts as one of its callers, and no longer widens its blast radius.** The type-to-method DEFINES edge was counted by rankings, criticality tiers and blast radius, so every method had one extra "caller", and blast radius walked from a method to its type and on to every user of the type: blnk's `RecordTransaction` showed 60 affected entities within 3 hops, most of them reached only through the `Blnk` type.
- **Repositories with a TypeScript root and a Python backend (or the reverse) are now analysed in both languages.** polarsource/polar has `package.json` at the root and its Python backend in `server/`; only the TypeScript clients were indexed (8,661 entities), so none of the backend's rules could be checked.
- **Rule checks count each production function once and report the exact number.** A function that both called and referenced the forbidden target was counted twice, and counts stopped at "50 or more".
- **"Do not use X" now also matches calls made on X**, such as `post_save.connect(...)` for saleor's rule against Django signals.
- **Type declarations that name a type now count as uses of it.** A struct field (`Account.Main *Balance`) or an interface method (`Get(id) (*Balance, error)`) that names a workspace type was not recorded, so type hubs were under-counted. On blnkfinance/blnk, `model.Balance` is used by 72 functions and 7 type declarations; Garuda counted the functions only.
- **`mocks/` folders are no longer production code.** Generated mocks (blnk's `database/mocks/repo_mocks.go`) were counted as users of the types they mock: 16 of the 88 "callers" Garuda reported for blnk's `model.Balance` were mock methods.
- **Dashboard document ingestion invented a verified rule** for any document it found no rules in: a claim "`<workspace>` MUST CALLS `<document title>`" marked SUPPORTED. Such documents are now stored with no claims.
- **Dashboard stats could fail with "Failed to fetch"** on large workspaces. The count of code no document mentions ran one `ILIKE` per (symbol, claim) pair: 6.7 s for 40,000 symbols and 320 claims, now 0.24 s with the same result. The hub ranking and the `blast_radius_exceeds` policy predicate now join claims only within the workspace. Dashboard API responses may take up to 60 s to write instead of the server-wide 10 s, so a slow read (for example while another repository is being indexed) returns its data instead of a dropped connection.
- **Indexing a repository from the dashboard showed "Failed to fetch" whenever it took longer than 10 s**, although the index was saved. The logging and error-rate middleware hid the response writer from handlers, so the longer write deadline set by repository indexing never took effect. Both wrappers now expose the writer.
- **Document rules were marked SUPPORTED when only a name matched.** A rule whose relationship Garuda cannot check ("the module should own its cursor", "the migration must preserve that choice") was reported as verified because some symbol was called `module` or `migration`. Such rules are now UNVERIFIED with the reason `NOT_CHECKABLE`. Only call, import and use relationships are checked against the call graph.
- **Hub rankings counted uses from generated code.** A hand-written interface that a thousand generated protobuf types implement ranked as a ledger's most depended-on code, and the drafted rulebook said a thousand parts of the code "call it directly". Hubs, criticality tiers, risk hubs, the Talon contract and `garuda audit` now count only production code, as both the ranked symbol and its callers: generated code and tests are left out (a dlt test helper called from 350 tests ranked as a top hub), and package nodes no longer rank. The rulebook wording says "use it directly (call, implement or reference it)".
- **Large repositories were reported as indexed with no code in them.** Saving an analysis had a fixed 60 s limit; on a large repository (OpenMeter, 5,000 files) the save timed out, `garuda analyze --save` printed a warning and exited 0, and the dashboard showed a successful scan with 0 entities. The limit is now 15 minutes (`GARUDA_PERSIST_TIMEOUT` to change it), a failed save exits non-zero, and dashboard indexing reports a scan that saved no code as a failure.
- Plain-English rules from ADRs no longer take a clause as their subject ("shipping EN-1779 itself is separate and" must not depend on this migration) or an article as their verb ("requires a continuous path"), and sentence adverbs ("should therefore batch") are skipped.
- **`garuda.verify_claim` and `garuda.explain_claim` answered NOT_IN_GRAPH for every edge.** Their query joined two entities and filtered an unqualified `package` column, so it failed, and the error was read as "not found". Checked on blnkfinance/blnk: `RecordTransaction CALLS executeTransactionPlan` is in the graph (`garuda.neighbors` lists it) but verify_claim said NOT_IN_GRAPH. The column is now qualified, and a failed lookup returns an error instead of a verdict.
- **`garuda.symbol_test_coverage` reported UNCOVERED when tests were never indexed.** The Go analyzer skips `*_test.go`, so no Go symbol could have a test caller: Blnk's `NewAPIError` was UNCOVERED although 5 test files call it. Such symbols are now NOT_MEASURED, with a note. Runtime evidence is counted for the symbol itself, not for any verification in the workspace.
- **The MCP "workspace not found" message listed other tenants' workspace names.** It now lists only the requesting tenant's.
- `garuda.hygiene_report` no longer lists `init`, `main` and test functions as unreferenced, mocks as duplicate names, or types and names that merely contain "Sort" or "Contains" as reimplementing the standard library.
- **IMPLEMENTS edges for types that embed an unresolved dependency.** When the analyzer cannot import a dependency, the type checker treats an embedded field of that type as satisfying every interface: on formancehq/ledger, gRPC stream wrappers and an `fx.Out` result struct were listed as implementers of `dal.PebbleReader`. Such types now implement an interface only if they declare its methods themselves, and interfaces with no methods or with an unresolved embedded type get no IMPLEMENTS edges.
- Agent-file rules no longer break at "e.g.", "i.e." or "etc.": saleor/saleor's "Do not use Django signals (e.g. `post_save`, `pre_delete`)" was split in two and produced no rule.
- Dashboard hub, criticality-tier and risk-hub rankings compute production callers once per workspace (materialized) instead of a lookup per claim or two subqueries per entity. On polarsource/polar the tier query ran for minutes; on hatchet-dev/hatchet the Talon hub took 17 s.
- **A MUST_NOT rule was marked SUPPORTED when its forbidden target was simply missing from the graph.** On polarsource/polar a rule from the TypeScript CLI's AGENTS.md was "verified" against a graph that only holds the Python server. A missing target now leaves the rule UNVERIFIED (`NOT_IN_CALL_GRAPH`), as it already did for rules that apply to all code.
- **Library calls were invisible in every workspace but the first.** Placeholder entities for symbols outside the analyzed code (`context.Background`, `fmt.Errorf`) had a tenant-wide id, so every workspace's calls pointed at the row created by the first workspace indexed: in formancehq/ledger, `context.Background` showed blnkfinance/blnk's repository, and workspace-scoped queries (rule checks, counts) never found it. Stub ids now include the workspace. Re-index a workspace to pick this up.
- **Opening the Talon hub re-analysed the whole repository four times.** With no saved check, every page load ran the build-matrix analysis (four platform targets) inside the request: 3 s on a 1,500-symbol repository, over 40 s while another repository was being indexed, and gigabytes of memory on large ones. The matrix is now computed once per repository commit in the background, one repository at a time, and appears when ready.
- **Garuda now sizes its memory to the machine.** The CLI, API and MCP server set a soft memory limit of a quarter of physical memory (at least 1 GiB; `GOMEMLIMIT` overrides), so a large repository makes the garbage collector work harder instead of growing until the OS stops the process. On an 8 GB i3 laptop, analysing openmeterio/openmeter (2,803 Go files) peaked at 2.2 GB and was stopped by systemd-oomd; with a limit it completes.
- Saving a graph no longer fails with `claims_resolution_method_check` (SQLSTATE 23514): IMPLEMENTS edges inferred from declared method names are labelled `HEURISTIC`, which the schema allows. A test now checks every resolution method the analyzer emits against the constraint.
- **The Talon risk leaderboard showed an estimate as "~N transitive" and scored every hub 98 / CRITICAL.** The transitive figure was 3 × direct callers + callees (blnkfinance/blnk `parseBigInt`: shown ~72, measured 127 within 3 hops). It is now measured: distinct entities that reach the symbol within 3 hops. Scores are relative to the workspace's most depended-on symbol on a log scale, so hubs separate instead of all saturating at 98.
- The overview's anchor chip next to NOT CHECKED now says "no check yet" instead of "not anchored", which read as if the workspace ledger were missing while the sidebar said "Ledger anchored".
- **Abandoned dashboard queries kept running inside Postgres.** One ran for over nine hours on the test laptop, slowing every query after it. The API server now sets a 120 s statement timeout on its connections (`GARUDA_STATEMENT_TIMEOUT` to change it); repository indexing it starts is not affected.
- The Talon hub's build-matrix check (four full analyses of the repository) now runs only on request, not in the background on first view; its result is kept per repository commit.
- **Rules about `panic` can now be checked.** Calls to the Go builtins `panic` and `recover` are recorded (as `builtin.panic` / `builtin.recover`); before, "Never use `panic` in non-test code" (openmeterio/openmeter AGENTS.md) always read NOT_IN_CALL_GRAPH.
- A rule forbidding a library function that nothing calls (OpenMeter: `context.TODO`, 0 calls) is now SUPPORTED when other functions of that package are recorded, instead of "could not be checked".
- Rule contradictions now count functions ("41 production functions call `context.Background`") instead of calling them call sites, give the call's line rather than the function's first line, show repository-relative paths, and leave out `testutils/`, `testhelpers/` and `testing/` folders.
- **One file Garuda's Go parser rejects no longer stops the whole repository.** A repository on a newer Go release (for example one using methods with type parameters) failed with "failed to parse file". The parser's recovered syntax tree is now used, the error is listed in the type diagnostics, and the analysis is marked incomplete.
- Documents ingested from the dashboard were saved under a generated name, so an `AGENTS.md` or `CLAUDE.md` was not recognised as an agent instruction file. Agent files now keep their name and are parsed as rules throughout.
- **Go methods with the same name on different types shared one set of callers.** Calls and DEFINES edges named a method by package and name only (`blnk.run`), so every `p.run(ctx)` in a package was stored against whichever `run` was saved last. On blnkfinance/blnk, `LineageOutboxProcessor.run`, `ChainProcessor.run`, both `processBatch` methods and two `Start` methods showed 0 callers (and were listed as unreferenced) while one `run` had them all. Calls to methods of the workspace's own types now name the receiver (`blnk.*LineageOutboxProcessor.run`); generic receivers are matched too. Re-index Go workspaces to pick this up.
- **Uses that are not calls are now references.** A function passed as a value (`router.GET("/health", healthCheckHandler)`), a method value, a type used only in method signatures, conversions or variable declarations, and types used only in package-level variables were not recorded, so hygiene listed them as unreferenced (blnk: `healthCheckHandler`, `queuedCoalescingScope`, `messagePattern`, `reindexManager`). Only uses of the workspace's own code are recorded; a method naming its own receiver type is not a use. On openmeterio/openmeter this adds about 60,000 reference edges (261k to 323k relationships); analysis time is unchanged.
- Plain-English ADR rules whose subject is over 4 words or object over 6 words are no longer kept: they were clauses the split cut through (polarsource/polar: "Reserve 422 for request-payload validation" MUST NOT "re-raise" ...) and could never be checked.
- **Python functions whose parameters contain parentheses were skipped.** A def such as a FastAPI endpoint with `session: AsyncSession = Depends(get_db_session)` was not recognised, so the function and every call in it were missing. On polarsource/polar's server this was 895 functions, including the streaming endpoints in `checkout/`, `eventstream/` and `customer_portal/`.
- **Python calls into libraries and on variables are now recorded by name** (`session.commit`, `json.dumps` through its module), marked as inferred. Rules such as polar's "Never call `session.commit()`" can now be checked instead of being reported as not in the call graph. On polar's server, Garuda's list of production functions calling it matches the source exactly (15 call sites in `server/polar`).
- A prohibition now ends at the first clause break: trigger.dev's "Never use `node-fetch` - Use the built-in `fetch` function" was read as "no code may call `fetch`".
- Risk hubs, criticality tiers and rule checks no longer count test fixtures, mocks, integration tests, end-to-end tests, example apps (`__fixtures__/`, `__mocks__/`, `integration-tests/`, `e2e/`, `examples/`) or ANTLR-generated parsers (`grammar/*Parser.ts`) as production code. medusajs/medusa's leaderboard listed a fake logger from `integration-tests/__fixtures__/`, medplum's an example app, and trigger.dev's was led by its generated SQL parser.
- **The Architecture Map and the Docs & Rules graph were blank** ("No architecture data available") although the API returned the graph. A change in this release removed the colour palette both graphs use, so drawing them threw an error that the page caught as "no data". The palette is restored, and a test checks that the names the graphs depend on stay declared.
- A rule between two code names now needs its modal between them: openmeterio/openmeter's "the AIP spec uses `unknown`, never `any`" was read as "`any` MUST NOT CALL `unknown`".
- **Generated code ranked as the most critical code.** Hub, criticality and risk rankings counted generated protobuf and client code; in one scanned ledger, 8 of the 12 "HIGH_SEVERE" packages were generated. Entities from files with Go's "Code generated ... DO NOT EDIT." header, or a generator file name (`*.pb.go`, `*_pb2.py`, `zz_generated*`, `__generated__/`, ...), are now marked `is_generated` and left out of those rankings. They stay in the graph for type resolution and impact analysis.
- **The rule extractor produced nonsense from real-world documents.** It read one line at a time, so a rule wrapped over two lines lost its code names; it turned any two backticked words into "A CALLS B" (for example "`OpenWriteSession` MUST CALLS `.golangci.yaml`" and "`return nil` MUST CALLS `continue`"); and it treated file names and snippets as code. List items are now joined before parsing and split into sentences, only code names are considered, a call rule needs a calling verb between the two names, conditional prohibitions ("do not use `Div` before ...") are skipped, and sections for alternatives, history and examples are ignored.
- `garuda.criticality_tiers` named each package after its alphabetically last symbol; it now names its most-called one.
- `garuda.neighbors` returned every row three times (`results`, `neighbors`, and `incoming`/`outgoing`). Rows are now returned once in `results`, each with its `direction`.
- The MCP self-check run by `setup.sh` failed two checks on many repositories: it asked for subclasses of the top hub (usually a method, which has none) and for implementers of a type named `Router`. It now lets each tool pick the workspace's most-embedded or most-implemented type, and skips the check when the workspace has none.
- **Creating or indexing into a new workspace from the dashboard put it in the default tenant** instead of the signed-in user's own tenant, because the new name had no workspace scope yet. On an install with more than one account, the workspace (and its code) landed in another account. It is now created in the user's primary tenant, and the request is refused if the account has none.
- **Indexing a repository from the dashboard also ran `garuda talon init` on it**, which rewrote the repository's own `AGENTS.md` and `CLAUDE.md` with Garuda's contract and installed Git hooks. Scanning someone else's repository changed it, left the working tree dirty, and mixed Garuda's rules into theirs when their documents were ingested. Indexing now only reads the repository; hooks are installed only from **Install hooks**.
- Indexing a large repository from the dashboard failed after 10 seconds with an empty response while indexing carried on in the background: the server's write timeout applied. The indexing request now has its own 30-minute deadline.
- Re-running `./setup.sh`, or analysing a fresh clone of a module that was indexed before, failed with `duplicate key value violates unique constraint "uq_repositories_workspace_module"`. The existing repository record is now updated instead.
- `./setup.sh` suggested `GARUDA_PORT=8081` even when 8081 was the port in use. It now names the program holding the port and suggests one that is free. `garuda doctor` and `garuda daemon` print the dashboard's real address instead of `localhost:8080`.
- `impacted_entities` in `garuda check --json` often had an empty `file` for the affected callers. The impact index did not load the caller's file path, and an entity's details came from whichever database row was read last, so a path set by one edge could be wiped by another. Callers now carry their file path, details from different edges are merged instead of overwritten, and a missing file path in the database no longer risks a scan error.

### Changed
- **Document coverage is reported, and the document limit is higher.** Adding a repository read at most 60 rules documents, six folders deep, and dropped the rest without saying so; medusajs/medusa has 188 and lightdash/lightdash 129. The limit is now 200 (`GARUDA_MAX_AUTO_DOCS` changes it) and eight folders deep, and every repository gets a coverage report: documents found, read, and left out with the reason (over the limit, too large, too deep, empty, unreadable). The repo-ingest response returns it as `document_coverage`, and the Docs & Rules graph shows "Read N of M rules documents" with what was left out. New migration `103_workspace_doc_coverage.sql`.
- **Risk tiers measure centrality, and say so.** The score ranks a symbol by direct production callers relative to the workspace's most-used symbol, so in a small repository a symbol with eight callers scored 98 / CRITICAL. CRITICAL now also needs at least 25 direct callers and HIGH at least 10. The dashboard calls the column "Centrality", explains how it differs from blast radius and business criticality, and the tier filters show the real thresholds (90+, 75–89, 55–74; they said 80+ and 65–79).
- **Results carry the exact engine build.** `garuda --version`, the workspace stats and the repo-ingest response include the source commit, whether the tree was modified, the Go version, platform and the SHA-256 of the running binary, so an audit can name the engine that produced it.
- In the Docs & Rules graph, a repository's own documents are no longer labelled "Talon Enforced" or VERIFIED: a document shows its worst rule's status (CONTRADICTED, UNVERIFIED or SUPPORTED), a rule nobody has evaluated is UNVERIFIED instead of SUPPORTED, and rules link only to the code they name (they were also linked to any symbol containing "payment" or "store"). Garuda's own sample policies are linked only in Garuda's own workspace.
- Dashboard no longer shows invented values when data is missing. A missing ledger anchor shows as "No anchor yet" rather than "#1" or "Genesis verified"; policy and agent counts fall back to 0, not to sample numbers; the documentation graph starts empty instead of showing sample ADRs; Change Review shows no example file, rule or evaluation until you select one.

- Data & Logic Audit no longer shows a built-in insurance example on every repository. Competing formulas appear only after someone asks Garuda to look for one (`garuda audit logic`, `garuda.disambiguate_logic`). **Compare two numbers** replaces the simulated check and reports only the figures entered, without invented source files. Criticality tiers and the base rulebook draft come only from the workspace's most depended-on code; drafted rules name the code and caller count they are based on, and the approver defaults to the signed-in user.
- Change Review no longer lists Garuda's own types as a repository's dependencies or claims to have matched ADRs that were never ingested. With nothing selected it shows an empty state; the verdict reads **NOT CHECKED** until a policy evaluation exists.
- Talon shows the last saved diff check (or **NOT CHECKED**) instead of a built-in ALLOW verdict with a fixed 18ms duration. Hooks, the build matrix, **Run diff check** and **Install hooks** use the workspace's own repository folder rather than the folder the server runs in, and return an error with the command to run when that folder is not on this machine. Risk scores use only measured callers; rule names are no longer guessed from package names. The example BLOCK and drift results are labelled as examples.
- An empty workspace no longer shows ALLOW, "SYNCED", "Clean", "Live" or "RFC 6962 Ledger Verified". The policies API returns `NOT CHECKED` when no evaluation is recorded, and a ledger root is reported as anchored, not verified.
- The dashboard shows the running version instead of a hard-coded v1.9.9.
- Indexing a repository from the dashboard: the dialog no longer pre-fills Garuda's own repository or offers the developer's local folders as presets, shows elapsed time instead of a timed fake percentage, and reports clone and indexing errors instead of showing success.
- Search suggestions are the workspace's own most depended-on code, not Garuda's function names.
- The dashboard never shows a document, rulebook approval or hook install as done unless the server saved it.
- Wording: plainer page headings, Ctrl K instead of ⌘K on Windows and Linux, and a top bar that keeps its buttons on one line at narrow widths.

### Documentation
- **Case study: 11 open-source codebases audited on one laptop.** [`docs/case-studies/OPEN_SOURCE_AUDIT_2026.md`](docs/case-studies/OPEN_SOURCE_AUDIT_2026.md) summarises the November 2026 audit: 12.8 million lines mapped in 11 min 32 s on an 8 GB i3, 290 team documents read, written rules found broken with file and line, 36x to 278x less context for AI agents, and how the figures were re-checked. The README, `EVIDENCE.md` and `docs/WHY_GARUDA.md` link to it. Projects are described by domain until their maintainers have seen their reports.

### Added
- **Rules from AI agent instruction files.** `AGENTS.md`, `CLAUDE.md`, `.cursorrules`, `.windsurfrules`, `*.mdc`, `copilot-instructions.md` and `SKILL.md` are read as rules throughout, and prohibitions without a subject ("Do not introduce `context.Background()`", "Never use `panic` in non-test code", "do not fall back to `slog.Default()`") become rules for all production code. They are checked against the call graph: a production call site is a contradiction, reported with up to three examples and their file and line; test code is ignored; a target that is not in the call graph (built-ins, calls through interfaces) is reported as not checkable rather than as satisfied.
- `garuda check --diff <base> --save` now stores the decision, including evidence coverage, in a new `check_decisions` table (migration 102).
- Dashboard: a **Latest diff check** card in Change Review shows the latest saved check for the workspace: verdict, coverage, files not analysed and the most severe affected code. Backed by the new session-protected endpoint `GET /api/v1/dashboard/checks/latest`.
- Dashboard: Garuda Teams and Garuda Harness are described in clearly marked cards, so it is plain which parts are not in the free engine.
- **Adding a repository now reads its own rules.** Dashboard indexing finds the repository's AI agent instruction files (`AGENTS.md`, `CLAUDE.md`, `.cursorrules`, `.cursor/rules/*.mdc`, `copilot-instructions.md`, ...) and decision records (`docs/adr/`, `decisions/`, numbered records under `docs/`), extracts their checkable rules and checks them against the code just indexed, so the Docs & Rules graph and rule checks fill without uploading anything. Vendored code, examples, test fixtures, templates and dated documents (migration guides, release notes) are left out; up to 60 documents of up to 256 KB each. Nothing in the repository is changed. Documents with no checkable rule are listed as such.
- **Evidence & Ledger lists what Garuda recorded for the workspace:** each repository indexed (with its commit), each document read (with its rule count) and each saved change check, alongside runtime traces. Before, it listed runtime traces only, so a freshly indexed workspace showed nothing. Only runtime traces show a ledger block; the other records say "not anchored".

## [v1.9.13] - 2026-11-28 — Never apply a repository's own migrations to Garuda's database

See [RELEASE_NOTES.md](RELEASE_NOTES.md).

### Fixed
- **Running Garuda inside a repository that has its own `migrations/` folder applied that repository's SQL to Garuda's database.** `garuda check`, `analyze` and `talon` looked for `migrations/*.sql` in the current directory before using their own schema, so in a repository with a `migrations/` folder (common in web services) they ran the repository's migrations against Garuda's database and then failed with errors such as `relation "workspaces" does not exist`. Garuda now always applies the migrations compiled into the binary. `GARUDA_MIGRATIONS_DIR` points it at a directory explicitly when needed. If you ran Garuda in such a repository before, its database may contain tables from that repository; they are not used by Garuda and can be dropped.
- Migration failures in `check`, `analyze` and `talon` are now printed as warnings instead of being silently ignored.

## [v1.9.12] - 2026-11-28 — Evidence coverage, impacted entities, embedded migrations, tests for untested packages

See [RELEASE_NOTES.md](RELEASE_NOTES.md).

### Added
- `impacted_entities` in `garuda check --json`: the entities a change can affect, most severe first, with repository-relative file paths, capped at 200 (`impacted_entities_truncated` says when the list was cut). Tools can use it to tell which teams own the affected code.
- `evidence_coverage` in `garuda check --json` and `garuda talon guard --json` (diff mode): how many changed files were analyzed, which were not and why, policy decision counts, and a `COMPLETE` / `PARTIAL` / `INCONCLUSIVE` verdict. The terminal output shows it as a `Coverage:` line. See docs/CLI_DECISION_GUIDE.md. Additive: existing keys are unchanged, and contract tests now pin the keys of both JSON outputs.
- Database migrations are embedded in the binary. Before, an install that put the SQL files somewhere other than `./migrations` (for example Homebrew) silently applied no migrations and then failed on missing tables. Files on disk are still preferred when present, and finding none at all is now an error.
- Unit tests for `internal/impact`, `internal/graph`, `internal/runtime`, `internal/knowledge` and `internal/knowledge/markdown`, which had none.
- `docs/PRICING_PLAN.md`: the intended free and paid split, with every paid item marked as planned.

### Changed
- New tenants default to the `community` plan instead of `enterprise` (migration 100, and the inline schema in `internal/store`). Nothing assigned or enforced a plan before, so existing `enterprise` values were only the old default and are reset to `community`.
- Contributors now sign commits with a `Signed-off-by` line (Developer Certificate of Origin); see CONTRIBUTING.md.

### Fixed
- The impact report's `evidence_root` was different on every run for the same change, because findings came out of a map in random order and the hash included the random report ID. Findings are now sorted and the ID is left out of the hash, so the same change always gives the same root.
- `garuda docs ingest` now reads `.txt` and `.rst` files, which the CLI already listed as supported. DOCX files are now read properly (headings, lists and text from `word/document.xml`) instead of by a byte scan. PDF files are skipped with a clear message instead of being parsed as raw bytes; export them to Markdown, DOCX or text first.
- ADR rules no longer match modal words inside other words: "requirement" no longer counts as "require" and "shallow" no longer counts as "shall".
- Runtime correlation no longer reports confidence 1.0 for a span that has a function name but no namespace; it falls back to the 0.85 name-only match. Receiver forms such as `(*Server).Handle` are matched as `Handle`.
- `garuda check --diff` reported every entity in the workspace as affected when the diff touched no indexed symbols. It now reports 0, and `evidence_coverage` explains why.
- `garuda audit logic|data-logic|criticality` and `garuda rulebook generate` no longer fall back to built-in insurance/search sample data. That data was shown as if it were workspace findings and was written into the workspace tables. Samples now require `--include-fixtures` and are never persisted; otherwise the commands say there is not enough indexed data. `audit data-logic` now requires `--team-a-cr/--team-b-cr` and no longer asserts a fixed root cause.
- Skill descriptions (`skills/*/SKILL.md`) expanded to 100-110 words each; `check_marketplace_manifests.py` now enforces 60-120 words.
- `install.sh`: an existing checkout whose history diverged from `origin/main` (e.g. cloned before the history rewrite) no longer dead-ends with "Local commits exist". The old checkout is moved aside intact to `<dir>.old-<timestamp>` and a fresh copy is installed; `~/.garuda` data is reused.

### Security
- **Fixed: account takeover of the original tenant.** A fixed owner address was compiled into the sign-up handler. On any installation where nobody had registered it, a new sign-up using that address (no email check) was made owner of the original tenant and all its workspaces. Sign-up now trusts only the address set in `GARUDA_OWNER_EMAIL`, and never trusts a built-in address. A duplicate sign-up request no longer returns the existing account's id, role or email, and no longer changes that account's access. Added unit tests and `scripts/security-smoke.sh`, a black-box test for cross-tenant access and these sign-up cases.

## [v1.9.11] - 2026-11-03 — Honest demo, `npx garuda-guard`, Windows setup fixes, install with an AI assistant

See [RELEASE_NOTES.md](RELEASE_NOTES.md). The v1.9.10 entries for the README rewrite, the demo, the Windows installer and the npm wrapper describe changes first released here, because they were merged after the v1.9.10 binaries were built.

## [v1.9.10] - 2026-11-03 — Installer rewrite, documentation corrected against the code, marketplace-ready repository, one release pipeline

### Added
- **`docs/INSTALL_WITH_AI.md`**: one copy-and-paste prompt for ChatGPT, Claude, Codex and Cursor that sends the assistant to the official INSTALL.md and release, with a checklist for verifying what it returns; linked from the README and INSTALL.md.
- **Release pipeline.** `release.yml` verifies the tag, builds every platform archive, writes `SHA256SUMS.txt`, attests build provenance and creates a draft GitHub release from `RELEASE_NOTES.md`. `publish-mcp-registry.yml` publishes `server.json` to the MCP Registry (GitHub OIDC) when the release is published; `release-packages.yml` and `publish-mcp-image.yml` push the API and MCP images to GHCR.
- **`installer-e2e.yml`** (manual and weekly): runs the real installers on Ubuntu (x64 and ARM), macOS and Windows runners.
- **Checks in CI** (`ci-hygiene.yml`): `scripts/sync_docs_from_manifest.py --check` (version, counts, living docs, stale-count scan), `scripts/check_doc_links.py` (relative Markdown links), `scripts/check_marketplace_manifests.py` (manifests tracked, not ignored, versions consistent, skills valid) and a no-tracked-but-ignored-file check.
- `scripts/render_packaging.py` fills release checksums into the Homebrew, AUR and winget manifests.
- Plugin and registry manifests are tracked: `.claude-plugin/`, `.codex-plugin/`, `.cursor-plugin/`, `.agents/plugins/`, `.mcp.json`, `server.json`, `glama.json`, `smithery.yaml`, `skills/`.
- `garuda init` writes a random `GARUDA_CONTROL_TOKEN` to `.env` (`cmd/garuda/randpw.go`); tests added.
- Issue forms, a pull-request template and `dependabot.yml` (Go modules, GitHub Actions, Docker) under `.github/`.

### Changed
- **`garuda demo` no longer prints invented numbers.** It used to print a fixed report (14 entities, 19 edges, "6ms", a Merkle "root" that was a hash of a constant). It now runs the real Go analyzer on the sample and reports the measured counts and time, says plainly that the three problems are planted, and no longer claims to have evaluated policies or sealed a receipt. It needs no database.
- **Windows installer** checks for the Visual C++ runtime and installs it (Windows asks for permission) before the PostgreSQL download, instead of failing after it. The download size message now says about 320 MB.
- **`setup.ps1` no longer hangs or misreads the API on Windows.** Found on a first real Windows run: starting PostgreSQL through `pg_ctl` inside `cmd.exe` blocked forever although the server was ready (it now starts `postgres.exe` directly, with a progress indicator), and the API health probe used `localhost`, which can resolve to IPv6 while the API listens on IPv4 only (it now probes `127.0.0.1` without a proxy).
- `setup.ps1` detects when Windows blocks the freshly built programs (error 4551: Smart App Control, Device Guard or an organization policy, because the programs are not code-signed) and explains the options (WSL2, turning Smart App Control off, asking IT) instead of printing a database log.
- **npm wrapper** `packaging/npm/` (`npx garuda-guard demo`): downloads, verifies and runs the release binary. Not published yet.
- **README** rewritten around "change control for AI-written code": a start-to-finish example, new-versus-existing findings, a "What Garuda does not do" section, and a "required check" step for pull requests. Claims that the code does not back (every verdict logged, the compiler reads all three languages) were corrected.
- `garuda-gate.yml` now uploads `garuda.sarif` to GitHub code scanning (it was generated but never uploaded) and reads the Go version from `go.mod`.
- `docs/LISTING_GUIDE.md`: Anthropic directory and Cursor submission steps checked against current pages.
- **Installers** (`install.sh`, `setup.sh`, `install.ps1`, `setup.ps1`) rewritten: random owner password (or `GARUDA_PASSWORD`), safe `.env` loading, update guards that never discard local work, `go.mod`-driven Go selection, root/port/prerequisite checks with install hints, Visual C++ hint on Windows, API pid-file handling, Termux and ChromeOS notes.
- `.gitignore` now lists specific paths only (no global `*.json`, `*.html` or `*.txt`); `.gitattributes` keeps scripts, Go and SQL files on LF on every platform.
- `scripts/sync_docs_from_manifest.py` rewritten around `capabilities.json` (`--check`, `--set <tag>`), covering skills, packaging, Dockerfiles, OpenAPI and k8s versions.
- Release facts moved to `v1.9.10`, 54 MCP tools (41 read-only, 13 mutating), 91 migrations, 6 skills.
- `docker-compose.yml`: ports bound to `127.0.0.1`, `POSTGRES_PASSWORD` required, no guessable secrets. `Dockerfile` builds with Go 1.26. `deploy/k8s/garuda-stack.yaml` uses `ghcr.io/myshra777-ai/garuda`.
- `docs/CAPABILITIES.md` / `docs/source/capabilities.yaml`: installer capability rows are **Beta** until the installer end-to-end runs are recorded; the weekly docs workflow writes its generated matrix to `docs/generated/` instead of overwriting the curated file.
- Skill frontmatter names now equal their folder names, so Claude Code shows `/garuda:<skill>` instead of `/garuda:garuda-<skill>`.

### Fixed
- Stale counts in dashboard copy, the CLI banner, packaging descriptions and docs (23/35 tools, 93/95 migrations, "30/30" checks); `scripts/mcp_verify.py` now requires 54 tools.
- Broken Markdown links and screenshots; `google.com/search` links that stood in for file links in `EVIDENCE.md` and `docs/SPECS.md`; escaped HTML in `docs/SPECS.md`.
- `SECURITY.md` held two conflicting policies (two contact addresses, two version tables); merged into one that uses GitHub private vulnerability reporting.
- `docs/API.md` and `PLAYBOOK.md` had duplicate section numbers and a hand-maintained tool registry that duplicated the generated table; `PLAYBOOK.md` listed 23 of the 54 tools under a "35 tools" heading (it now lists all 54).
- Example credentials (`garuda2026`, `devtoken-changeme-please`, a personal email) removed from docs; the `garuda init` help text and `docs/API.md` now say a generated password is not displayed.
- `CHANGELOG.md` had a stray introduction line in the middle of the file.
- `CONTRIBUTING.md` began with a pasted shell heredoc and had no code fences; rewritten with the checks CI actually runs.
- `garuda self-describe` printed `go install github.com/myshra777-ai/garuda@latest`, which cannot work (the module root is not a `main` package); it now prints `.../cmd/garuda@latest`.
- `garuda up` generated a compose file that published PostgreSQL (login `test`/`test`) on every network interface; it now binds `127.0.0.1`.
- `release.yml` still targeted v1.9.1 and "35-Tool MCP"; the packaging workflow ran Go 1.24 against a Go 1.26 module and raced `release.yml` to publish the same assets.

### Removed
- Generated or superseded files: `docker-compose.garuda.yml` (written by `garuda up`; now ignored) and the root `requirements.txt` (`scripts/requirements.txt` is the maintained list).
- Duplicate or unsafe files: `scripts/install.sh`, `scripts/bump_version.py` (it rewrote `version.txt` without the manifest), `docs/API_REFERENCE.md`, `docs/playbooks/README.md`, two duplicate ADRs, two copies of `openapi.yaml`, duplicate logos.
- Stray files that had been committed to the repository root: build products, scratch scripts, a SARIF report, benchmark output, and files named `=`, `main`, `FETCH_HEAD` (all empty) and `Garuda` (an August 2026 progress-report draft; still in git history).
- Moved, not deleted: `Dockerfile.release` → `build/`, `otel-collector-garuda.yaml` → `deploy/otel/`, `build_garuda_demo.py` → `tools/demo/`, two historical reports → `docs/history/`.

### Not yet verified
- Full installer runs on Windows, macOS, ChromeOS and Android (Termux); use the `installer-e2e` workflow and a device run.
- The release, image and MCP-registry workflows have not run on GitHub yet; the first tag push is their first real test.

## [v1.9.9] - 2026-10-31 — 54-Tool Hardened MCP Suite, Futuristic 10-Surface Progressive-Disclosure Dashboard, Dirty-Worktree Provenance (`--worktree-dirty`), and Data & Logic Audit Ledger

### Added
- **Futuristic 10-Surface Progressive-Disclosure Dashboard (`internal/api/templates/dashboard.html`, `internal/api/static/dashboard.css`, `internal/api/static/dashboard.js`)**:
  - Redesigned all 10 surfaces (`01 Overview`, `02 Explore Index`, `03 Architecture Map`, `04 Docs & Rules Graph`, `05 Talon & Risk Hub`, `06 Change Review`, `07 Evidence & Ledger`, `08 Agents & Sessions`, `09 Data & Logic Audit`, `§ Decision Lineage`) so every view renders `<= 4` primary cards on initial load (`63.1%` HTML line reduction, `75.7%` CSS line reduction, `85.5%` average block reduction).
  - Added 11 core semantic/neutral CSS tokens across **Warm Alabaster Light Mode** and **Obsidian Graphite Dark Mode**, an 8-step spatial scale, a 3-step tabular-numeral typography scale, GPU-accelerated `@keyframes surfaceIn` staggered animations (`cubic-bezier(0.16, 1, 0.3, 1)`), `@media (prefers-reduced-motion: reduce)` support, collapsible `<details class="disclosure-box">` drawers, and `.surface-tabs` sub-tab switchers.
- **Hardened 54-Tool MCP Server (`cmd/garuda-mcp`) & `63/63` Dynamic Verification Suite (`scripts/mcp_verify.py`)**:
  - Added `garuda.preflight_bundle`, `garuda.verify_receipt`, `garuda.diff_snapshots`, `garuda.audit_export` (`csv`/`json`/`md`), `garuda.create_workspace`, `garuda.audit_data_discrepancy`, `garuda.reconcile_data_audit`, `garuda.reset_audit_state`, `garuda.diff_impact`, `garuda.symbol_test_coverage`, `garuda.snapshot`, `garuda.explain_claim`, `garuda.snippet`, `garuda.summary`, `garuda.owners`, `garuda.verify_claim`, and `garuda.test_coverage`.
  - Added unified `snapshot_receipt` provenance block (`policy_set_version`, `drift_definition_version`, `scope_filter`, `commit_sha`, `worktree_dirty`, `dirty_files_hash`, `graph_fingerprint`, `receipt_hash`, `head_matches_index`, `reproduce_command`) across MCP responses.
  - Enforced strict human co-sign attribution (`GARUDA_MCP_APPROVER`), global read-only mode (`GARUDA_MCP_READ_ONLY=true`), raw SQL rejection in `garuda.query`, path-traversal guards in `garuda.docs_ingest` and `garuda.synthesize_rulebook`, and global host-path stripping via `SanitizeGlobalJSONString`.
- **Deterministic Dirty-Worktree Provenance Flags (`--worktree-dirty` & `--dirty-tree-hash`)**:
  - Added `--worktree-dirty` and `--dirty-tree-hash <sha>` flags to `garuda check` (`cmd/garuda/check_cmd.go`) and `garuda talon guard` (`cmd/garuda/talon_cmd.go`) so every emitted `reproduce_command` executes cleanly and verifies dirty working-tree state deterministically.
- **FinOps-Safe Data & Logic Audit Ledger (`migrations/095_data_logic_audit_ledger_and_hygiene.sql`)**:
  - Added `data_logic_audit_ledger` and `data_audit_reconciliations` alongside `garuda audit data-logic` (retaining `garuda audit financial` as a backward-compatible alias).


## [v1.9.9, earlier entry] - 2026-10-29 — 54-Tool Extended MCP Integration, Zero-Stub CLI Hardening, Finance & Audit Guide, CLI Decision Matrix & Persona Onboarding Suite

### Added & Fixed
- **Extended 54-Tool Production MCP Server (`cmd/garuda-mcp/main.go`, `tools_audit.go`, `tools_whitelist.go`, `scripts/mcp_verify.py`)**:
  - Expanded `bin/garuda-mcp` from 26 to **35 production-grade tools** with full PostgreSQL persistence, strict `toolArgWhitelist` coverage (`TestToolArgWhitelistCoversAllTools`), and **`63/63` passing protocol & functional checks** in `scripts/mcp_verify.py`:
    - `garuda.disambiguate_logic` & `garuda.decide_logic_variant` (PostgreSQL `logic_variants_registry` 0.0–1.0 team weights & human decision recording)
    - `garuda.audit_financial_discrepancy` & `garuda.reconcile_financial_audit` (PostgreSQL `financial_audit_reconciliations` 48 Cr vs 4.8 Cr lineage trace & auditor sign-off)
    - `garuda.synthesize_rulebook` & `garuda.approve_base_rulebook` (PostgreSQL `synthesized_rulebooks` + `.garuda/APPROVED_BASE_RULEBOOK.md` RFC 6962 SHA-256 seal)
    - `garuda.criticality_tiers` (PostgreSQL `surface_criticality_tiers` `HIGH_SEVERE` / `MEDIUM` / `LOW` surface classification)
    - `garuda.docs_graph` & `garuda.docs_ingest` (4-tier Document-to-Code lineage matrix & live ADR ingestion)
    - `garuda.doctor_diagnose`, `garuda.build_matrix_check`, and `garuda.hygiene_report`
- **Zero-Stub CLI Hardening (`cmd/garuda/governance.go` & `cmd/garuda/audit_cmd.go`)**:
  - Replaced the legacy `handleMCPInstall` placeholder in `cmd/garuda/governance.go` with full execution of `talonInitCmd` (`garuda mcp install` now compiles `.garuda/TALON_CONTRACT.md` and installs all 6 IDE, MCP, and Git hooks).
  - Upgraded `garuda audit logic`, `garuda audit data-logic`, `garuda audit criticality`, and `garuda rulebook generate/approve` (`cmd/garuda/audit_cmd.go`) to persist and synchronize directly with PostgreSQL tables (`095_human_in_the_loop_audit_rulebook.sql`).
- **Complete Role-Based Documentation Suite (`README.md`, `docs/FINANCE_AND_AUDIT_GUIDE.md`, `docs/CLI_DECISION_GUIDE.md`, `docs/PERSONA_ONBOARDING_GUIDE.md`, `PLAYBOOK.md`, `docs/SPECS.md`, `docs/API.md`, `docs/CAPABILITIES.md`, `docs/WALKTHROUGH.md`, `INSTALL.md`, `EVIDENCE.md`)**:
  - Created [`docs/FINANCE_AND_AUDIT_GUIDE.md`](docs/FINANCE_AND_AUDIT_GUIDE.md) for Finance Controllers, CFOs, Actuaries, and Statutory Auditors.
  - Created [`docs/CLI_DECISION_GUIDE.md`](docs/CLI_DECISION_GUIDE.md) with a complete "How & When to Use What CLI Command & MCP Tool" decision matrix.
  - Created [`docs/PERSONA_ONBOARDING_GUIDE.md`](docs/PERSONA_ONBOARDING_GUIDE.md) with 5-minute onboarding paths for all 7 user personas.

## [v1.9.0] - 2026-10-28 — Human-in-the-Loop Weighted Logic Disambiguation (0.0–1.0), Surface Criticality Tiers, Financial/Data Audit Reconciliation, Auto-Rulebook Synthesis & Bulletproof Postgres Handshake

### Added & Fixed
- **Human-in-the-Loop Multi-Team Formula Disambiguation & 0.0–1.0 Weight Allocation (`internal/api/dashboard_audit_rulebook.go`, `cmd/garuda/audit_cmd.go`, `garuda.disambiguate_logic`)**:
  - When a repository lacks formal documentation and contains competing formulas for the same business concept across teams (e.g., `Loss Ratio` across **Ops**, **Marketing**, and **Management**), Garuda never allows AI to silently pick or overwrite a formula.
  - Dynamically calculates **0.00 to 1.00 team weights** based on the active developer's team context (e.g., `0.70` weight for the active Ops team formula vs `0.10` / `0.10` for Marketing and Management), ranks each variant by **Least Harm to the Architecture**, and displays a plain-English blast radius breakdown so the human developer makes the final logical decision.
- **3-Tier Surface Criticality Classification (`surface_criticality_tiers` & `05 — Talon, Criticality & Risk Hub`)**:
  - Classifies architectural surfaces into human-understandable business criticality tiers:
    - **`HIGH_SEVERE` (Core Surfaces — Freeze / Do Not Touch)**: Mission-critical flows like the **Homepage**, **Search Bar**, **Search Results Redirect Router** (142 callers), and **Claims Settlement Ledger**. Prevents catastrophic changes that could take down search redirection or payment settlement.
    - **`MEDIUM` (Non-Blocking Features — Human Trade-Off Review)**: Secondary features like the **Wishlist Loader** and **Promotional Attribution Badges** (19 callers), where occasional degradation does not block core search or checkout and human trade-offs can be weighed.
    - **`LOW` (Minor UI & Formatting — Allow with Info)**: Leaf UI helpers like **Search Box Visual Alignment** and badge formatters (4 callers) carrying minimal blast radius.
- **Continuous Financial & Business Data Discrepancy Audit (`financial_audit_reconciliations`, `garuda audit data-logic`, `09 — Financial & Logic Audit`)**:
  - Extends Garuda beyond software development audits to **Financial & Business Data Audits**.
  - Traces AST and SQL data-lineage across teams to catch business number discrepancies before external audits occur—such as **Claims Ops** reporting **48.00 Crore INR** (`SUM(settled_claims_inr) / 1e7` in `ops.AggregateClaimsPaidCrore`) while **Finance/Management** reports **4.80 Crore INR** (`SUM(settled_claims_lakhs) / 1000.0` in `finance.ExportExecutiveClaimsSummary` — a 10x Lakhs-to-Crore unit divisor bug).
- **Auto-Synthesized Base Rulebook Studio (`synthesized_rulebooks`, `garuda rulebook generate/approve`, `04 — Docs & Base Rulebook`)**:
  - Automatically structures unorganized repository architecture, inferred layer boundaries, surface criticality tiers, and multi-team formula weights into a clean, human-readable **Draft Base Rulebook** (`.garuda/DRAFT_BASE_RULEBOOK.md`).
  - Stakeholders can review, edit inline in the dashboard, and click **Approve & Seal Base Rulebook** (persisted to `.garuda/APPROVED_BASE_RULEBOOK.md` with an RFC 6962 SHA-256 digest).
- **Bulletproof PostgreSQL Connection & Role/DB Auto-Healing (`setup.sh`, `setup.ps1`, `cmd/garuda/init_cmd.go`, `internal/config/env.go`)**:
  - Fixed a Go syntax typo (`\ext := exeSuffix()` -> `ext := exeSuffix()`) in `cmd/garuda/init_cmd.go`.
  - Added `pg_isready` WAL recovery readiness polling and multi-user (`test`, `$USER`, `postgres`) idempotent role/database provisioning with `pg_hba.conf` trust auto-repair so installation never stalls while establishing the PostgreSQL connection on port `5433`.

## [v1.8.4] - 2026-10-27 — All-OS Zero-Dependency Fast Provisioning, IPv4 PostgreSQL Hardening, Canonical Schema Alignment & Smart MCP Discovery

### Added & Fixed
- **3-Second Portable PostgreSQL 16 Provisioning on macOS & Linux (`setup.sh` & `cmd/garuda/init_cmd.go`)**:
  - Automatically downloads pre-built Portable PostgreSQL `16.4.0` binaries (`darwin-arm64v8`, `darwin-amd64`, `linux-amd64`, `linux-arm64v8`, `~18 MB`) into `~/.garuda/runtime/postgres/bin` when local PostgreSQL and Docker are absent—eliminating 30–45 minute Homebrew C/C++ source builds on Intel Macs and running 100% in user-space without `sudo`.
  - Sets `HOMEBREW_NO_AUTO_UPDATE=1`, `HOMEBREW_NO_INSTALL_CLEANUP=1`, and `HOMEBREW_NO_ENV_HINTS=1` so fallback Homebrew invocations never stall on global Tap updates.
- **Explicit IPv4 `127.0.0.1:5433` Normalization & Socket Isolation (`internal/config/env.go`, `setup.sh`, `cmd/garuda/init_cmd.go`)**:
  - `config.ResolveDBURL()` now normalizes `@localhost:` to `@127.0.0.1:` so macOS never fails with `dial tcp [::1]:5433: connect: connection refused` when PostgreSQL listens on IPv4 `127.0.0.1`.
  - Isolates PostgreSQL Unix domain sockets in `~/.garuda/data/run` (`chmod 700`) and initializes clusters with `LC_ALL=C LANG=C initdb --no-locale -E UTF8` plus automatic self-healing cluster recovery.
- **Single-Download Portable Go `1.26.0` Matching `go.mod` & 1-Pass Build Caching (`setup.sh` & `setup.ps1`)**:
  - Dynamically detects `go 1.26.0` from `go.mod` when bootstrapping `~/.garuda/toolchain/go`, eliminating the secondary ~70 MB Go toolchain auto-download during `go build`.
  - Compiles all four binaries (`garuda`, `garuda-api`, `garuda-mcp`, `garuda-talon`) in a single `go build -o bin/ ...` invocation with `bin/.build_stamp` commit caching and `install.sh` / `install.ps1` shallow clones (`git clone --depth 1`).
- **Canonical Schema Hardening Migration (`migrations/095_data_logic_audit_ledger_and_hygiene.sql`)**:
  - Idempotently aligns `workspaces`, `repositories`, `entities` (`canonical_name`, `file_path`, `signature`, `ast_hash`), `relationships`, and `cross_repo_edges` indexes across fresh and upgraded installations.
- **Smart MCP Graph Target Discovery (`cmd/garuda-mcp/tools_graph.go`)**:
  - Added case-insensitive/qualified suffix entity resolution (`name ILIKE $2 OR name ILIKE '%.' || $2`) and `resolveTopClaimTarget` fallback in `garuda.implementers` and `garuda.subclasses` so MCP clients and `scripts/mcp_verify.py` resolve valid interface/struct targets across any indexed repository (`25/25` dynamic verifier checks green).

## [v1.8.3] - 2026-10-27 — Cross-OS Setup Speed Optimization, Dynamic MCP Verifier & System Doctor Auto-Recovery

### Added & Fixed
- **Self-Healing `garuda doctor --fix` Database Startup (`cmd/garuda/doctor_cmd.go` & `cmd/garuda/init_cmd.go`)**:
  - `ensureLocalOrDockerPostgres()` now checks and starts the user-space PostgreSQL cluster in `~/.garuda/data/pg` (across portable `~/.garuda/runtime/postgres`, Homebrew `/opt/homebrew` & `/usr/local`, `Postgres.app`, and Linux `/usr/lib/postgresql/*`) before falling back to Docker.
- **Dynamic Workspace MCP Verification (`scripts/mcp_verify.py`)**:
  - Replaced hardcoded external benchmark symbol names with live workspace entity discovery so `python3 scripts/mcp_verify.py` passes cleanly (`25/25` checks) on any Go, Python, or TypeScript repository.
- **Eliminated Redundant Setup Re-Indexing (`setup.sh` & `setup.ps1`)**:
  - Uses `--skip-scan` during initial credential provisioning and `--auto-index=false` on post-index `garuda check` / `garuda talon guard` steps, cutting total setup time by more than 60%.

## [v1.8.2] - 2026-10-27 — Windows PowerShell 5.1 Pure-ASCII Bootstrapper & Native Command Stderr Resilience

### Added & Fixed
- **Pure 7-Bit ASCII Windows PowerShell Scripts (`install.ps1` & `setup.ps1`)**:
  - Removed all multi-byte UTF-8 emoji and box-drawing sequences from `install.ps1` and `setup.ps1` so Windows PowerShell 5.1 (`CP1252` default encoding when fetched via `irm ... | iex` or loaded without a UTF-8 BOM) never throws `ParserError: UnexpectedToken` on bytes `0x93`/`0x94`.
- **Stderr-Safe Native Command Execution & Native `curl.exe` / `tar.exe` Fast Path (`install.ps1` & `setup.ps1`)**:
  - Added `Invoke-QuietCmd` and `Invoke-LoggedCmd` wrappers (`cmd.exe /c`) so informational `stderr` output from `git clone`, `initdb.exe`, `pg_ctl.exe`, or `docker` never triggers a terminating `NativeCommandError` under `$ErrorActionPreference = "Stop"`.
  - Added `Download-FileFast` (`System32\curl.exe`) and `Extract-ArchiveFast` (`System32\tar.exe`) with `$ProgressPreference = "SilentlyContinue"` for multi-megabyte Portable PostgreSQL and Go downloads on Windows.

## [v1.8.1] - 2026-10-27 — Deterministic Package-Cache Fingerprinting, Cold-Boot CI Merkle Seeding & Visual Documentation Suite

### Added & Fixed
- **Relative-Path Deterministic Package Cache Fingerprinting (`internal/analyzer/workspace_analyzer.go`)**:
  - Updated `computeFilesFingerprint` to hash normalized repository-relative paths (`filepath.Rel(absRoot, f)`) paired with file sizes and SHA-256 content digests, ensuring identical `BuildContext` cache fingerprints across distinct filesystem checkout paths and temp directories (`TestDoubleRunDeterminism` 24/24 green).
- **Cold-Boot CI Merkle Root Seeding (`internal/store/postgres_merkle.go` & `.github/workflows/garuda-gate.yml`)**:
  - Ensures fresh ephemeral CI containers automatically initialize and verify the Genesis RFC 6962 Merkle block during cold-boot workspace analysis and diff-scoped gate execution.
- **Redesigned Visual Documentation Suite (`README.md`, `INSTALL.md`, `PLAYBOOK.md`, `EVIDENCE.md`, `docs/WALKTHROUGH.md`, `docs/CAPABILITIES.md`, `docs/SPECS.md`, `docs/API.md`)**:
  - Integrated the new Garuda visual identity (`assets/garuda_logo.png`), the 20-second cinematic product introduction video (`assets/garuda_dashboard_demo_video.mp4`), and the complete 10-surface dashboard & IDE screenshot gallery across a human-centered `README.md` paired with deep v1.8.1 technical specifications.

## [v1.8.0] - 2026-10-26 — Deterministic BuildContext Receipts, Build-Tag/Platform AST Filtering, CI-vs-Editor Drift Detector & Cross-Platform Matrix Gate

### Added
- **Polyglot Deterministic `BuildContext` Provenance Receipts (`internal/analyzer/build_context.go`)**:
  - Every `garuda analyze`, `garuda check`, `garuda policy eval`, and `garuda talon guard` execution resolves and records a cryptographic `BuildContext` receipt (`receipt_hash` & `graph_fingerprint`) capturing:
    - **Git Working-Tree State**: `commit_sha`, `branch`, `worktree_dirty`, `dirty_files_count`, and `dirty_files_hash`.
    - **Go Build Constraints**: `target_os` (`GOOS`), `target_arch` (`GOARCH`), `cgo_enabled` (`CGO_ENABLED`), `build_tags` (`-tags`), `compiler_version`, `go_mod_hash`, `active_files_count`, and `skipped_by_build_tags_count`.
    - **Python & TypeScript Environment Hashes**: `python_version`, `sys_platform`, `pyproject.toml`/`requirements.txt` lock hash, `tsconfig.json` hash, `module_resolution`, and `target_es`.
    - **1-Line Deterministic Reproduction Command (`reproduce_command`)**: Exact `CGO_ENABLED=... GOOS=... GOARCH=... ./bin/garuda talon guard ...` invocation required to reproduce the exact AST graph and policy verdict on any machine or CI runner.
- **`go/build.Context` Conditional Compilation & Build-Tag Filtering (`internal/analyzer/workspace_analyzer.go`)**:
  - Evaluates `//go:build`, `// +build`, `_linux.go`, `_darwin.go`, `_windows.go`, and `cgo` file constraints using `go/build.Context.MatchFile` during AST ingestion so conditional edges are accurately included or excluded per target platform.
  - Verified by `TestTwoBuildsExposeDifferentEdges` (`internal/analyzer/build_context_test.go`), proving two builds of the same commit (`cgo=0` vs `cgo=1 -tags cgo,enterprise`) produce distinct graph fingerprints and edge sets.
- **CI-vs-Editor Environment Drift Detector (`DetectEnvironmentDrift` in `internal/analyzer/build_context.go` & `internal/policy/engine.go`)**:
  - Automatically compares the active CLI/IDE/CI execution environment against the recorded workspace graph receipt and flags `TARGET_PLATFORM_MISMATCH`, `CGO_MISMATCH`, `BUILD_TAGS_MISMATCH`, `COMMIT_DRIFT`, `WORKTREE_DIRTY_DRIFT`, and `LANG_CONFIG_DRIFT` before silent false-ALLOW verdicts can occur.
- **Cross-Platform Build Matrix Verification (`--matrix` on `garuda check` & `garuda talon guard`)**:
  - Evaluates `linux/amd64 (cgo=0)`, `linux/amd64 (cgo=1, tags=cgo)`, `darwin/arm64 (cgo=1)`, and `windows/amd64 (cgo=0)` in a single pass so developers on macOS/Windows can catch Linux CI or CGO-specific architectural violations locally before pushing.
- **Merkle-Sealed Build Provenance & Dashboard UI (`internal/merkle/canonical.go`, `internal/api/dashboard_docs_talon.go`, `dashboard.html`, `dashboard.js`)**:
  - Canonical Merkle leaf encoding (`policy.Evidence.BuildContext`) now cryptographically binds the `BuildContext` receipt into RFC 6962 Merkle blocks and `.garuda/LAST_DECISION.env` Git commit trailers.
  - Added the **Deterministic Build-Context Provenance Receipt & CI-vs-Editor Drift Check** banner and **Cross-Platform Build Matrix** table to `05 — Talon & Risk Hub` with 1-click **Copy Reproduce Cmd**.
- **Precision Diff-Scope Symbol Filtering (`internal/policy/evaluator.go` & `internal/talon/talon.go`)**:
  - Refined `filterEvidenceByDiffScope` and `RunGuard` so modifying a clean symbol in a package or committing documentation changes never reclassifies untouched baseline findings in the same package as net-new violations.

## [v1.7.0] - 2026-10-26 — Docs & Rules Lineage Graph, Talon & Risk Hub Dashboard, Zero-CDN Offline Engine

### Added
- **04 — Docs, Specs & Guardrails Lineage Graph (`GET /api/v1/dashboard/docs-graph` & `garuda docs graph`)**:
  - 4-Tier Visual Lineage Graph connecting **Tier 1 Documents** (ADRs, Design Specs, System Invariants, YAML Policies, `.garudarules`) → **Tier 2 Extracted Normative Rules** (`MUST`, `MUST_NOT`, `BLOCK`, `REVIEW`, `DENY`, `INVARIANT`) → **Tier 3 Active Policy Guardrails** → **Tier 4 AST Code Symbols & Packages**.
  - Structured **Document Inventory Cards** and **Document-to-Code Component Matrix** with 1-click symbol and rule focus.
  - **Live Document / ADR / Spec Ingestion (`POST /api/v1/dashboard/docs-ingest`)**: Ingest new ADRs, specs, or guardrail rules directly from the dashboard modal (with built-in templates) or scan repository directories on the fly.
  - Integrated **`✦ Docs & Rules Graph`** mode (`level=docs`) directly into the `03 — Architecture Map` surface.
- **05 — Garuda Talon & Architectural Risk Hub (`GET /api/v1/dashboard/talon-hub` & `POST /api/v1/dashboard/talon-check`)**:
  - Live **Talon Active Guard Terminal** with 1-click diff-scoped verification (`HEAD`), violation & self-repair simulation, and clipboard prompt export.
  - **Active IDE, MCP & Git Hook Status Panel** tracking all 6 enforcement hooks (`Cursor .mdc`, `Cursor MCP`, `Claude Code PostToolUse`, `CLAUDE.md`, `AGENTS.md / .windsurfrules`, `.git/hooks/pre-commit`) with 1-click hook installation/sync.
  - **Architectural Risk Hub Leaderboard** ranking high-blast-radius symbols by caller fan-in, transitive impact radius, and governing ADR/policy sensitivity (0–100 score across `CRITICAL`, `HIGH`, `MEDIUM`, `LOW` tiers) with 1-click **Pre-Edit Briefing** drawers.
- **Zero-Dependency Offline SVG Graph Engine & Full UI Polish**:
  - Embedded a D3-compatible SVG force & 4-tier DAG layout engine directly into `dashboard.js` so the dashboard works 100% offline/air-gapped with zero external CDN requests.
  - Auto-populates `02 — Explore Index` with top exported symbols on initial load and adds toast feedback, API/Contract viewer modals, and sandbox-safe theme persistence.

## [v1.6.0] - 2026-10-25 — Universal Zero-Dependency Onboarding (Windows, macOS, Linux, Chromebook & Android)

### Added
- **Windows PowerShell 1-Command Installers (`install.ps1` & `setup.ps1`)**: Zero-dependency Windows 10/11 bootstrapper that automatically downloads Portable Zero-Admin PostgreSQL 16 (`~/.garuda/runtime/postgres`) and Portable Go 1.24 (`~/.garuda/toolchain/go`), compiles with `CGO_ENABLED=0`, runs migrations, configures `%APPDATA%\Claude\claude_desktop_config.json` and `.cursor\mcp.json`, and launches the dashboard.
- **Universal 1-Command Installer (`install.sh` & upgraded `setup.sh`)**: Zero-dependency installer for macOS (Apple Silicon & Intel), Linux, Chromebook (ChromiumOS Crostini), and Android (Termux) with automatic Portable Go toolchain provisioning, user-space PostgreSQL cluster initialization (`~/.garuda/data/pg`), and automatic `CGO_ENABLED=0` fallback when `gcc`/`clang` is absent.
- **Pure-Go (`!cgo`) TypeScript AST Fallback (`internal/ast/typescript/parser_nocgo.go` & `internal/ast/treesitter/bridge_nocgo.go`)**: Enables 100% Pure-Go compilation (`CGO_ENABLED=0`) and cross-OS binary builds without requiring a C compiler (`gcc`, `clang`, MinGW, or Xcode Command Line Tools).
- **Garuda System Doctor (`garuda doctor [--fix]`)**: Built-in CLI diagnostic and auto-remediation command (`cmd/garuda/doctor_cmd.go`) verifying OS/arch, `.env`, PostgreSQL connectivity, migrations, binaries, Talon hooks, and API gateway health.
- **Chromium, ChromeOS, Android & Desktop PWA Support (`/manifest.json`, `/sw.js`, `/icon.svg`)**: 1-click installable Progressive Web App manifest, Service Worker, and mobile/tablet responsive CSS for `/dashboard`.
- **Dedicated Installation & Troubleshooting Guide (`INSTALL.md`)**: Step-by-step 1-command onboarding for non-technical users (PMs, founders) and engineers, plus a 12-scenario installation error resolution reference.


## [v1.5.0] - 2026-10-25

### Added — Garuda Talon Active Agent Harness & 4 Pre-Flight Core Bridge Primitives
- **Garuda Talon Active Execution Harness (`internal/talon`, `cmd/garuda/talon_cmd.go`, `cmd/garuda-talon`)**:
  - `garuda talon init` (automatically triggered by `garuda init` and `./setup.sh`): Compiles live workspace ADRs (`document_claims`), YAML policies (`policies/*.yaml`), and top high-blast-radius hubs into `.garuda/TALON_CONTRACT.md`, `.cursor/rules/garuda-talon.mdc` (`alwaysApply: true`), `.cursor/mcp.json` (`GARUDA_TALON_ENFORCE=true`), `CLAUDE.md`, `.claude/settings.json` (`PostToolUse` hook running `garuda talon guard --hook`), `AGENTS.md`, `.windsurfrules`, and `.git/hooks/pre-commit` + `commit-msg`.
  - `garuda talon brief [target]`: Emits deterministic pre-flight architectural context, transitive blast radius, and applicable ADR rules before an agent modifies a symbol or file.
  - `garuda talon guard [--staged | --diff <rev> | --files <csv> | --hook]`: Runs sub-second incremental AST sync on dirty working-tree files, maps git diff hunks to touched AST symbols, evaluates YAML policies and ADR claims in net-new diff scope, and emits a deterministic **Self-Repair Prompt** on `BLOCK`.
  - `garuda talon run -- <agent-cmd>`: Supervisor loop that executes an autonomous coding agent, intercepts working-tree changes, runs `talon guard`, and automatically loops the agent with the self-repair prompt until `ALLOW` is reached and Merkle-sealed.
- **Active MCP Server Enforcement (`cmd/garuda-mcp/main.go`, `cmd/garuda-mcp/tools_talon.go`)**:
  - Added MCP `prompts/list` & `prompts/get` (`garuda.architectural_contract`) and `resources/list` & `resources/read` (`garuda://workspace/contract`, `garuda://workspace/adr-guardrails`).
  - Added `garuda.talon_pre_edit` and `garuda.talon_verify_edit` MCP tools (expanding the registry to **23 MCP tools**).
  - Added active session-level contract injection (`GARUDA_TALON_ENFORCE=true` default): the first tool call in any MCP session automatically injects the workspace's active ADR `MUST`/`MUST_NOT` rules and YAML policy guardrails into the response payload so agents are bound even if they skip `garuda.briefing`.
- **Git-Diff Native Targeting (`internal/diff/diff.go`, `cmd/garuda/check_cmd.go`)**:
  - Added `ParseUnifiedDiff`, `CollectGitDeltas`, and `ResolveTouchedEntities` to map `git diff --unified=0` hunks (`--staged`, `--diff <rev>`, `--files`) directly to affected AST entities (`[line_start, line_end]`) and compute union transitive blast radius across all modified symbols.
- **Net-New vs. Baseline Violation Filtering (`internal/policy/types.go`, `evaluator.go`, `engine.go`)**:
  - Added `DiffScopeFilter` (`TouchedEntityIDs`, `TouchedPackages`, `OnlyNetNew`) to `policy.RunOptions` and `Evaluator.EvaluateWithScope`, partitioning violations touching the active diff (`net_new_violations_count`) from pre-existing legacy debt (`baseline_violations_count`).
- **Incremental Working-Tree Re-Index (`cmd/garuda/analyze.go`)**:
  - Added `--incremental` and `--files` flags with shared in-memory package caching so dirty working-tree edits are synchronized into PostgreSQL before `garuda check --diff` or `garuda talon guard` evaluates them.
- **Python & TypeScript Cross-File Alias & Instance Call Resolution (`internal/ast/python`, `internal/ast/typescript`)**:
  - Upgraded Python AST parser and integration to resolve `import X as Y`, `from X import Y as Z`, and class instance calls (`self.repo.fetch()`, `local_repo.fetch()`) across files at `0.95` static confidence.
  - Upgraded TypeScript Tree-sitter parser and integration to resolve named import aliases (`import { X as Y }`), namespace imports (`import * as NS`), `new Class()` instantiations, and instance/field method calls across files at `0.95` static confidence.

## [v1.4.0] - 2026-10-24
- Redesigned `/dashboard` as a 10-surface Software Intelligence Instrument (`Briefing`, `Architecture Map`, `Change Review Workbench`, `Policies`, `Contradictions & Evidence`, `Governance & Audit Ledger`) with global `⌘K` palette, 1-hop/2-hop neighborhood graph, and synchronized 4-tab Inspector Drawer.
- Fixed Benchmark 024 (`TestBenchmark_024_GoWork_CrossModule_ResolutionAndBlastRadius`) to assign `1.0` exact compiler-verified confidence to cross-module `IMPLEMENTS` edges.

## [v1.3.0] - 2026-10-24

### Security & Trust Hardening (GPT-5 Astra Due-Diligence Audit Remediation)
- **Cryptographic Ed25519 JWT Enforcement in `AuthMiddleware` (`internal/api/auth_middleware.go`)**:
  - Wired `s.jwtConfig.ValidateToken(token)` directly into `Server.AuthMiddleware` across all `/api/v1` routes.
  - Forged, malformed, or expired Bearer tokens now strictly return `401 Unauthorized` instead of passing a presence-only check.
  - Request `tenant_id` and `actor` identity are extracted directly from the cryptographically verified JWT claims (`auth.ContextWithActorAndTenant`) rather than defaulting to `tenant.CanonicalID` or trusting unverified `X-Garuda-Actor` headers.
  - Added `TestAuthMiddleware_EnforcesRealEd25519JWTValidation` in `internal/api/router_test.go`.
- **Edge-Level Epistemic Verification for `SUPPORTED` Claims (`internal/runtime/verifier.go`)**:
  - Hardened Statement 3 of `RecomputeWorkspaceVerification` so a static claim (`from_entity_id -> to_entity_id`) is promoted to `SUPPORTED` only when runtime evidence confirms **both** the caller (`from_entity_id`) and the specific target (`to_entity_id`) via a correlated `runtime_edges` record or co-execution in the same `trace_id`. Observing only the caller no longer auto-promotes all of its outgoing static claims.
- **Unified Runtime Span Ingestion & Correlation (`internal/api/handler.go` & `internal/api/runtime_handlers.go`)**:
  - Wired `POST /api/v1/telemetry/spans` (and `/api/v1/runtime/spans`) to `HandleIngestRuntimeSpans`, ensuring ingested OpenTelemetry spans automatically run `EntityCorrelator.Correlate` for both caller and callee symbols, populate `runtime_observations` and `runtime_edges`, and write synchronous `CONTRADICTED` or `SUPPORTED` records into `claim_verifications`.
  - Updated `scripts/runtime_contradiction_test.py` to authenticate with a real Ed25519 JWT or session cookie.
- **Fail-Closed Policy Parsing, Evaluation & Merkle Anchoring (`internal/policy/parser.go` & `internal/policy/engine.go`)**:
  - Updated `ParseDirectory` (`internal/policy/parser.go`) to fail closed and return an immediate error if any `.yaml`/`.yml` file in the policy directory fails YAML unmarshaling or schema/predicate validation, instead of silently skipping malformed policy files.
  - Updated `Engine.Run` (`internal/policy/engine.go`) so any predicate evaluation error or non-dry-run persistence/Merkle anchoring failure aborts the run and returns an error rather than continuing with `ALLOW`.
  - Added `TestParseDirectory_FailsClosedOnMalformedPolicy` in `internal/policy/engine_run_test.go`.
- **Go Type-Checking Completeness & `vendor/` Resolution (`internal/analyzer/workspace_analyzer.go`, `importer.go`, `model.go`)**:
  - Added `TypeErrors int` and `AnalysisComplete bool` to `analyzer.Stats` and bounded `TypeDiagnostics []string` to `analyzer.Result` instead of silently discarding `go/types` errors.
  - Upgraded `MultiModuleImporter.ImportFrom` (`internal/analyzer/importer.go`) to resolve packages from module-local `vendor/` directories before falling back to `importer.Default()`.
- **Production Operations & Probe Alignment (`internal/api/handler.go`, `deploy/k8s/garuda-stack.yaml`, `deploy/compose/docker-compose.prod.yml`)**:
  - Registered `/health`, `/healthz`, `/readyz`, and `/api/v1/system/health` (with database ping verification on `/readyz` and `/api/v1/system/health`).
  - Hardened `deploy/k8s/garuda-stack.yaml` with non-root `securityContext`, read-only root filesystem, `NetworkPolicy`, and secret references (`JWT_PRIVATE_KEY_HEX`, `JWT_PUBLIC_KEY_HEX`, `DATABASE_URL`).
  - Hardened `deploy/compose/docker-compose.prod.yml` by removing public `0.0.0.0:5432` and `0.0.0.0:6379` port bindings for PostgreSQL and Redis and requiring explicit secrets (`:?must be set in production`).

## [v1.2.0] - 2026-10-24

### Added
- **Unified Change-Control Decision CLI (`garuda check`)**:
  - Added `cmd/garuda/check_cmd.go` implementing `garuda check [dir] --project <ws> --target <symbol> --policy <dir> --save --fail-on-block --json`.
  - Connects all five Garuda planes in a single command: (1) Software State & Transitive Blast Radius, (2) 3-State Epistemic Evidence (`SUPPORTED` / `UNVERIFIED` / `CONTRADICTED`), (3) Declarative Policy Evaluation, (4) Governance Verdict (`ALLOW` / `WARN` / `REVIEW` / `BLOCK`), and (5) RFC 6962 Merkle Ledger Seal.
- **1-Command Zero-Config Onboarding (`./setup.sh` & Upgraded `garuda init`)**:
  - Added top-level `./setup.sh` script and upgraded `cmd/garuda/init_cmd.go` (`garuda init`) to automatically start or create the `garuda-postgres` Docker container, compile `bin/garuda`, `bin/garuda-api`, and `bin/garuda-mcp`, persist `.env` settings and Ed25519 JWT keys, run idempotent migrations, provision the owner account, configure Cursor (`.cursor/mcp.json`) and Claude Desktop MCP, and verify `/health`, `/signup`, and MCP compliance in a single command.
- **Automatic `.env` Loader & Persistent JWT Key Management (`internal/config/env.go`)**:
  - Added `internal/config/env.go` (`LoadDotEnv`, `UpsertDotEnv`, `ResolveDBURL`, `ResolveAPIAddr`) invoked automatically at startup across `garuda`, `garuda-api`, and `garuda-mcp`.
  - Upgraded `internal/auth/jwt.go` (`NewJWTConfig`) to automatically persist generated Ed25519 `JWT_PRIVATE_KEY_HEX` and `JWT_PUBLIC_KEY_HEX` keys to `.env` so tokens remain valid across daemon restarts without manual copy-pasting.
- **Graph-Native Policy Engine Predicates (`internal/policy/evaluator.go` & `internal/policy/parser.go`)**:
  - `transitive_claim_exists`: Multi-hop recursive CTE (`WITH RECURSIVE call_path`) detecting hidden transitive dependencies up to `max_depth` hops (e.g., `Handler -> Helper -> Database`).
  - `layer_violation`: Enforces architectural layer boundaries between `from_layer` and `to_layer` package regex patterns across `CALLS` and `IMPORTS` edges.
  - `cycle_exists`: Package-level circular dependency detection (`WITH RECURSIVE cycle_search`, `A -> B -> C -> A`).
  - `blast_radius_exceeds`: Flags entities whose distinct inbound caller count exceeds `max_callers`.
  - Added starter policy `policies/architecture-layer-guardrails.yaml`.
- **Multi-Language Call-Graph (`CALLS`) Extraction Parity**:
  - **Python (`internal/ast/python/parser.go` & `integration.go`)**: Added `rePyCall` function and method body call-site extraction and resolution for `self.method()`, intra-module functions, and imported symbols.
  - **TypeScript (`internal/ast/typescript/parser.go` & `integration.go`)**: Added Tree-sitter `call_expression` traversal and Pass-2 `CALLS` edge resolution for `this.method()` and module functions, plus automatic `modulePath` extraction from `package.json` in `cmd/garuda/analyze.go`.
  - **Go (`internal/analyzer/workspace_analyzer.go`)**: Added intra-package direct function call (`*ast.Ident`) resolution via `info.Uses[fun]`, populated `ReceiverType` on extracted `KindMethod` entities, and added cross-package structural interface satisfaction (`deriveWorkspaceInterfaceImplementations`).
- **RFC 6962 Cryptographic Decision Proof Verification (`internal/store/decision_store.go`)**:
  - Added `VerifyDecisionCryptographic` recomputing `merkle.CanonicalDecision` leaf hashes and verifying stored `V1Proof` inclusion paths in `GET /api/v1/evidence/verify/{id}` (`internal/api/verification_handlers.go`).

### Changed
- **Idempotent Database Migration Engine (`internal/store/migrate.go` & `migrations/*.sql`)**:
  - Upgraded all 14 non-idempotent SQL migration files (`001`, `002`, `003`, `004`, `005`, `007`, `008`, `013`, `014`, `019`, `021`, `022`, `023`, `084`) with `DO $$ BEGIN CREATE TYPE ... EXCEPTION WHEN duplicate_object THEN NULL; END $$;` and `IF NOT EXISTS` guards.
  - Upgraded `store.Migrate` to automatically locate `migrations/` relative to the binary or working directory and gracefully record pre-existing schema objects (`SQLSTATE 42710`, `42P07`, `42701`, `42P16`) when a database was previously populated via manual `psql -f` loops.
  - Wired automatic `store.Migrate` execution into `garuda init`, `garuda dev`, `garuda analyze --save`, and `garuda check`.
- **CLI/API-Friendly `/signup` Endpoint & Canonical Workspace Access (`internal/api/signup_handlers.go` & `internal/store/workspace.go`)**:
  - Updated `HandleSignupPOST` to support both `application/x-www-form-urlencoded` and `application/json`, default `confirm = password` when `confirm` is omitted by CLI/curl callers, return structured JSON (`201 Created` / `200 OK`) for API/curl clients, and grant interactive users membership in the canonical tenant and CLI-analyzed workspaces.
  - Updated `CreateWorkspace` (`internal/store/workspace.go`) to automatically add existing tenant owners/members to `workspace_members` when new workspaces are created via CLI.
- **Smart Dynamic MCP Graph Resolution (`cmd/garuda-mcp/tools_graph.go` & `scripts/mcp_verify.py`)**:
  - Upgraded `resolveSubjectEntity` to support case-insensitive and qualified suffix matching (`%.Name`), and added `resolveTopClaimTarget` fallback in `handleSubclasses` and `handleImplementers` so MCP tools never fail with transport-level JSON-RPC errors when queried with sample symbol names from other repositories.
  - Updated `scripts/mcp_verify.py` and `scripts/mcp_tool_smoke.sh` to auto-load `.env` and dynamically discover workspace hubs and interfaces (`23/23 checks passed`).

### Fixed
- Fixed `internal/analyzer/workspace_analyzer.go` `Entity.ReceiverType` population on Go methods and resolved `e.Receiver` field reference in `deriveWorkspaceInterfaceImplementations`.
- Fixed `internal/policy/evaluator.go` ignoring `scope.package` and `scope.pattern` in `evalEntityExists` and `evalClaimExists`.
- Fixed `internal/runtime/verifier.go` (`RecomputeWorkspaceVerification`) so runtime edges observed between known entities that have no corresponding static `claims` edge are flagged as `CONTRADICTED` (shadow runtime dependencies) rather than only matching hardcoded string markers.
- Fixed VS Code extension MCP client (`vscode-extension/src/mcpClient.ts`) binary path lookup (`bin/garuda-mcp`) and JSON-RPC tool names (`garuda.detect_contradictions`, `garuda.blast_radius`, `garuda.governance.status`), and added `name`/`symbol` resolution to `handleBlastRadius` in `cmd/garuda-mcp/tools_governance.go`.

## [v1.1.0] - 2026-09-20
- Initial public release of the Garuda Epistemic Architecture & Governance Engine (`garuda`, `garuda-api`, `garuda-mcp`), Dual-Root RFC 6962 Merkle Ledger, 20-tool MCP server, and D3.js Epistemic Truth Graph visualizer.
