# What can I do with Garuda?

**Before you merge, find out what depends on your change and whether it breaks a team rule.** The same checks apply whether you wrote the code or an AI assistant did.

## 1. Practical Use Cases

| Your question | What to do | What to look for |
|---|---|---|
| Where do I start in this repo? | Ask a [connected assistant](PROMPT_GUIDE.md) to trace one request from its entry point. | Follow the files and functions it finds. Ask where the trail ends. |
| Can I delete this function? | Ask for direct and indirect callers. | Check affected services and tests. Missing callers can mean incomplete coverage. |
| Did my AI introduce a new problem? | [Set up rules](../QUICKSTART.md), then run `garuda check . --diff HEAD` on uncommitted edits. | Review new violations, source lines and anything the check skipped. |
| Will an API change affect clients? | Run `garuda contract` with a supported OpenAPI, Protobuf or GraphQL definition. | Review detected mismatches and test the clients that rely on the changed fields. |
| Can I share proof of the check? | Save the result in a workflow that issues a cryptographic receipt. | Use the receipt to check the integrity of the recorded evidence. It covers only the saved check. |
| Can another assistant continue my work? | Save a handoff and open the same workspace with a compatible client. | Confirm the revision, decisions and remaining work. Private chat history stays with the original client. |

## More workflows and availability

| What you want to do | How Garuda helps | Availability |
| :--- | :--- | :--- |
| **Protect customer data** | Flags configured destructive-operation and persistence-boundary risks before rollout. | Available Today (Engine) |
| **Check business calculations** | Compares supplied metric values and surfaces candidate implementation symbols and contextual review weights; actual formula semantics and root cause need human validation. | Available Today (Engine) |
| **Review production behavior** | Reconciles supplied OpenTelemetry OTLP/JSON traces against indexed static symbols (`garuda runtime reconcile`). | Available Today (Engine) |
| **Reconcile contradictory decisions** | Scoped decision-title/technology-token checks and quarantine of conflicting proposals; verify actual governance configuration. | Engine within supported scope |
| **Maintain institutional knowledge** | Local document intelligence and history foundations today; external connectors and self-maintenance remain planned. | Engine foundations · KB planned |
| **Work with multiple AI agents** | Briefings, pre/post-edit Talon hooks, and handoffs in the open-source Engine; governed multi-agent orchestration, budgets, and Change Passports in private **Garuda Harness**. | Engine (Today) · Harness (In Dev) |

## Practical acceptance scenarios

| Scenario | Useful workflow | Boundary |
|---|---|---|
| Onboard to a mixed Go/Python/JS/TS repository | Index the supported source; retrieve local docs, hubs and entrypoints; inspect change impact | Check build context and unresolved dependencies; Java remains beta. |
| Modify an architecture-sensitive component | Review Talon pre-edit context, check the diff, run tests and require the CI gate | Known fixture results do not establish universal business or security correctness. |
| Audit a large monorepo | Use cached checks for quick feedback and full verification for central edits | Some large edits need substantial analysis; [recorded timings](benchmarks/DECEMBER_2026_UPDATE.md). |
| Verify untrusted input handling | Combine architectural context with a specialist security scanner and human review | General-purpose taint analysis is not an established Engine capability. |
| Upgrade historical imported rules | Back up, rehearse the upgrade, compare positive and negative rule cases | Verify policy semantics before enforcing in production. |
| Continue work using another AI provider | Use portable context and verified revisions; approve consequential actions | Live cross-provider and distributed acceptance remain separate from local contracts. |

These limitations were identified through testing and practical use. Broader coverage is a next-release priority, subject to verification. See [limitations](LIMITATIONS.md).

## 2. Review an AI edit before merging

Suppose your team requires payment handlers to use the storage layer. Your assistant adds a direct database call instead.

1. **Check the diff.** With the relevant rule enabled, look for a violation pointing to the handler and source line.
2. **Ask for a focused fix.** “Route this write through the existing storage layer. Leave unrelated code alone.”
3. **Run the same check again.** Confirm the new violation is gone and review coverage. A supported saved check can issue a receipt for the audit trail.
4. **Test the behavior.** Verify that successful payments are saved and failed payments leave the expected state. Share the result with the reviewer.

[See what the Engine can verify](LIMITATIONS.md).

```text
  [1. Edited Symbol]              [2. Graph-Visible Callers]       [3. Contracts (P5) & OTel (P7)]
  pg.store.CallPayments  ──────▶  ChargeHandler, RefundWorker ──▶  OpenAPI/Proto + Supplied Traces
         │                                                                   │
         └──────────────────────────▶ [4. Combined Impact + Coverage Gaps] ◀─┘
                                                      │
                                                      ▼
         [5. Grounded Repair Brief] ──▶ [6. Chosen LLM Proposes Workaround] ──▶ [7. Garuda Recheck + Human/CI Gate]
```

## 3. The Cost of Uncontrolled Software Change

Independent industry research highlights the broad economic context behind software reliability and rapid AI-assisted delivery (these studies reflect overall industry costs rather than losses attributable solely to single deployments):

- **$2.41 trillion estimated annual cost of poor software quality** in the U.S. alongside **~$1.52 trillion** in accumulated technical debt ([CISQ — Cost of Poor Software Quality in the U.S., 2022 Report](https://www.it-cisq.org/the-cost-of-poor-quality-software-in-the-us-a-2022-report/)).
- **57% of surveyed organizations** reported their most recent major outage cost **more than $100,000**, and **1 in 5 (20%)** reported costs **exceeding $1 million** for the second consecutive year ([Uptime Institute — Annual Outage Analysis Report 2026](https://uptimeinstitute.com/about-ui/press-releases/uptime-announces-annual-outage-analysis-report-2026)).
- **AI amplifies existing engineering foundations:** DORA's research shows that rapid AI adoption correlates with higher delivery instability and more change failures when verification and governance practices do not keep pace ([Splunk Review of DORA State of DevOps Report](https://www.splunk.com/en_us/blog/learn/state-of-devops.html); [DORA Insights](https://dora.dev/insights/)).

## 4. Enterprise Failure Patterns

To keep provenance transparent, we separate our **anonymized founder-observed scenario** from **illustrative enterprise failure patterns**.

### A. Anonymized Founder-Observed Scenario

#### Case 1: The Multi-Cohort Customer Rollout & Active Database Deletion
- **What happened:** During a phased feature rollout across **30 lakh (3 million) customers** split into three cohorts, Cohorts 1 and 2 succeeded while **Cohort 3 (15,000 customers)** hit an unhandled edge case that executed a **hard delete** against the active customer coverage database. Because the rollout remained open during launch, active coverage records were deleted from the primary database and recovery depended on a single retained master replica.
- **Why traditional tools missed it:** Diff-scoped review and unit tests checked the cohort feature-flag routing, not whether a downstream fallback path reached an unguarded destructive `DELETE` operation on the coverage store.
- **How Garuda helps:** Traces graph-visible paths from handlers to persistence layers and, when paired with explicit data-safety policies (such as requiring soft-delete guards on customer tables), flags destructive paths pre-merge and supplies a grounded repair brief.

### B. Illustrative Enterprise Failure Patterns

#### Case 2: The 10× Financial Scaling Mismatch (48 Crore vs. 4.8 Crore)
- **What happened:** A pricing or reporting calculation applied a different unit multiplier than a downstream settlement service (for example, reporting **48 Crore vs. 4.8 Crore**—a 10× discrepancy—or double-applying a 100× sub-unit conversion), passing compilation because both sides used standard numeric types.
- **How Garuda helps:** Garuda's Data & Logic Audit compares supplied figures and offers candidate symbol leads; investigate actual pricing helpers, units and downstream effects before attributing root cause.

#### Case 3: The Ghost API Dependency After a Backend Cleanup (`P5`)
- **What happened:** A backend PR renamed an internal route and removed a response field while backend tests stayed green—breaking a frontend screen that still called the old path with silent 404/500 errors.
- **How Garuda helps:** `garuda contract scan|diff` compares OpenAPI, Protobuf, and GraphQL specifications against recognizable server routes and client calls, flagging Contractual Holes, breaking changes, and Ghost Dependencies with `file:line` evidence.

#### Case 4: The Shared-Utility Ripple (`pg.store.CallPayments`)
- **What happened:** Optimizing a shared store helper altered error behavior for upstream HTTP handlers and asynchronous workers owned by separate teams who were not tagged on the PR.
- **How Garuda helps:** Reverse-AST tracing (`garuda pr-brief` + `services.yaml` + `CODEOWNERS`) maps graph-visible impacted services and entrypoints so affected owners are notified before merge.

#### Case 5: The Hotfix That Bypassed Persistence & Tenant Guardrails
- **What happened:** Under incident pressure—or via an unguided coding agent—a handler imported the raw database driver directly instead of the approved repository layer, bypassing tenant isolation and audit logging.
- **How Garuda helps:** Compiles written team rules (`CLAUDE.md`, `AGENTS.md`, ADRs, YAML policies) into a fail-closed Talon CI gate with an exact self-repair prompt.

#### Case 6: The Phantom Production Path (`P7`)
- **What happened:** A handler assumed to be unused in static reviews was still serving live partner webhooks in production, or triggered an unapproved downstream call only at runtime.
- **How Garuda helps:** `garuda runtime reconcile` compares supplied OpenTelemetry OTLP/JSON traces against indexed static symbols—classifying paths as `SUPPORTED`, `UNVERIFIED`, `CONTRADICTED`, or `UNMAPPED`.
