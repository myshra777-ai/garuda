# Case study: 11 open-source codebases, 12.8 million lines, one laptop

In November 2026 we pointed Garuda at 11 production open-source codebases and let it do what it does on any repository: map the code, rank what is riskiest to change, read the team's own written rules and check the code against them. Nobody configured anything, and the maintainers were not involved. Everything ran on one Intel Core i3 laptop with 8 GB of RAM.

This page summarises the results. The projects are described by domain, not named, until each team has seen its own report. The full per-project reports, with file and line for every finding, are available on request: [contact@getgaruda.in](mailto:contact@getgaruda.in).

<p align="center">
  <img src="../../assets/screenshots/audit-risk-hub.jpg" alt="Garuda's risk leaderboard on one of the audited codebases, with package paths blurred" width="900">
</p>
<p align="center"><sub>Garuda's risk leaderboard on the billing platform. Its top symbol has 781 direct callers and reaches 7,856 production symbols within three steps. Package paths are blurred.</sub></p>

## The result in one paragraph

Garuda mapped **12.8 million lines** across 11 codebases in **11 minutes 32 seconds**, linking **351,242 functions and types** by **938,926 calls and type uses**. It read **486 documents** the teams wrote for their engineers and AI agents (AGENTS.md, CLAUDE.md, ADRs, Cursor rules, agent skills) and found written rules broken in production code, with file and line for each. Peak memory was about 1.8 GB. Doing the same mapping by hand would take about **6,500 engineer-hours**, or 37 weeks for a team of five. Figures are from the final run on 30 November 2026, made after an external review of the first edition.

## What was audited

| Codebase | Language indexed | Source lines | Symbols / links | Docs read | Index time | Top symbol: direct dependents |
| :--- | :--- | ---: | ---: | ---: | ---: | ---: |
| Financial ledger A | Go | 0.10M | 1,466 / 6,755 | 0 | 8.3 s | 236 |
| Financial ledger B | Go | 0.90M | 33,160 / 109,482 | 17 | 37.6 s | 229 |
| Workflow engine | Go | 0.84M | 16,843 / 68,019 | 12 | 26.8 s | 280 |
| Billing platform | Go | 1.65M | 89,977 / 325,308 | 11 | 2 min 28 s | 781 |
| Commerce platform A | Python | 0.86M | 23,365 / 55,355 | 22 | 1 min 22 s | 258 |
| Data-loading library | Python | 0.35M | 17,066 / 49,876 | 22 of 24 | 38.6 s | 55 |
| Payments platform | Python + TypeScript | 1.26M | 42,740 / 99,604 | 50 | 2 min 37 s | 473 |
| Healthcare platform | TypeScript | 0.73M | 13,746 / 29,102 | 4 | 28.3 s | 272 |
| Commerce platform B | TypeScript | 1.28M | 26,408 / 41,841 | 188 | 41.3 s | 249 |
| BI tool | TypeScript | 3.20M | 51,766 / 100,143 | 122 of 129 | 1 min 24 s | 917 |
| Jobs and AI-agent platform | TypeScript | 1.59M | 34,705 / 53,441 | 38 | 40.6 s | 117 |
| **Total** | | **12.76M** | **351,242 / 938,926** | **486** | **11 min 32 s** | |

Source lines count every file in the language, tests and generated code included. Among each codebase's 15 highest-ranked symbols, Garuda marked 60 critical and 98 high risk across the audit.

## Rules the code breaks

Garuda extracted 31 checkable rules from the teams' documents. Four were broken, two held, and 25 were marked not checkable with the reason (most ADRs state design intent such as "the KMS key never sits in the database", which needs a person or runtime evidence). Separately, a manual follow-up review of rules in the same documents that Garuda surfaced but did not turn into checks found six more broken; those six are marked "follow-up review" below and are not counted in Garuda's 31.

| Codebase | The team's rule | What was found | Severity | Found by |
| :--- | :--- | :--- | :--- | :--- |
| Payments platform | "CRITICAL: Never call `session.commit()`" | 61 functions: 15 in the application, 46 in maintenance scripts | High | Garuda |
| Billing platform | Do not use `context.Background()` to bypass context propagation | 37 functions | High | Garuda |
| Billing platform | Never use `panic` in non-test code | 18 functions | Medium | Garuda |
| Billing platform | Do not fall back to `slog.Default()` | 5 functions | Low | Garuda |
| Commerce platform A | Non-API code must never import from the API layer | 78 imports in 56 files | Medium | Follow-up review |
| Commerce platform A | Do not use Django signals | 11 signal hookups | Medium | Follow-up review |
| BI tool | Always wrap `JSON.parse` in try/catch | 57 call sites without a local guard | Medium | Follow-up review |
| Jobs platform | Import the core package by subpath, never the root | 45 root imports | Low | Follow-up review |
| Payments platform | Keep imports at module top | 35 function-level imports | Low | Follow-up review |
| Jobs platform | Never mock; use real dependencies in tests | 413 of 1,327 test files mock | Low | Follow-up review |

Some of these are deliberate, and the reports say so where they are. The point is that each exception is now visible, by file and line, and can be written down as one instead of being rediscovered in review.

## What this means for AI coding agents

Before an agent edits a heavily used function it needs to know what depends on it. Without a map it has to read every file that mentions the function. With Garuda it asks for a brief of about 2,500 tokens that lists the dependents, the blast radius and the rules that apply.

| Top symbol of | Tokens an agent must read without Garuda | With Garuda | Less to read |
| :--- | ---: | ---: | ---: |
| Commerce platform B | ~694,000 | ~2,500 | ~278× |
| Billing platform | ~581,000 | ~2,500 | ~230× |
| Healthcare platform | ~556,000 | ~2,500 | ~222× |
| Commerce platform A | ~426,000 | ~2,500 | ~170× |
| Payments platform | ~320,000 | ~2,500 | ~128× |
| Workflow engine | ~283,000 | ~2,500 | ~110× |
| BI tool (component files only) | ~273,000 | ~2,500 | ~110× |
| Financial ledger A | ~212,000 | ~2,500 | ~85× |
| Data-loading library | ~204,000 | ~2,500 | ~81× |
| Financial ledger B | ~196,000 | ~2,500 | ~78× |
| Jobs platform | ~91,000 | ~2,500 | ~36× |

These are estimates of how much source an agent would need to read, not measurements of a live agent's token use. Tokens are estimated at four characters each over the production files that mention the symbol. In ten of the eleven codebases that is close to or more than a 200,000-token context window, so an agent working without a map reads a sample and misses dependents.

## Engineering effort without Garuda

Assumptions: a senior engineer maps dependencies at a generous 2,000 lines an hour, a team of five works 35 focused hours a week each, checking one written rule takes 4 hours, and an engineering hour costs $100.

| | By hand | With Garuda |
| :--- | :--- | :--- |
| Map 12.8 million lines | ~6,381 hours | 11 min 32 s |
| Check 37 written rules (31 extracted by Garuda, 6 from the follow-up review) | ~150 hours | included |
| Team of five | ~37 weeks | one laptop |
| Cost | ~$650,000 | |
| After the next commit | Out of date | Re-run automatically |

## How accurate it is

We re-counted 42 Go figures with separate tools that share no code with Garuda (Go's own type checker, Python's syntax-tree module, the TypeScript compiler). 36 match exactly; the other 6 are within 1% or explained, and in one case Garuda was right and our counter was wrong. All 15 application functions in the payments platform's `session.commit()` finding match by name and line. Building this audit also surfaced 14 accuracy issues in Garuda itself; all were fixed and tested before the final run.

## Limits

- Static analysis cannot see calls made through dependency-injection containers, framework hooks or reflection, so some Python and TypeScript counts are a floor.
- The Go codebases were indexed for their Go code only.
- No runtime traces were supplied.
- Each codebase was audited at one commit; some findings may already be fixed.

## Get the same report on your code

One repository, one afternoon: what is riskiest to change, how far each change reaches, and which of your own written rules the code breaks, with file and line. [contact@getgaruda.in](mailto:contact@getgaruda.in)
