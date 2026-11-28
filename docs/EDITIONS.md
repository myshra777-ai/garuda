# Garuda editions: what each one does for you

Garuda comes in three editions. The engine in this repository is free and open source under Apache 2.0, and it stays that way: everything it does today keeps working without an account or a subscription.

| | Garuda engine | Garuda Teams | Garuda Enterprise |
| :--- | :--- | :--- | :--- |
| **Status** | Available, free | Early access for design partners | Planned |
| **For** | Individual developers and teams starting out | Engineering teams that share code across repositories | Large or regulated organisations |
| **Runs** | On your machine and in your CI | In your CI, with a GitHub App | In your CI, hosted or self-hosted |
| **Your source code** | Never leaves your machine | Never leaves your CI; only metadata is sent | Never leaves your environment |

## For individual developers: the Garuda engine

- Your AI assistant is told what depends on the code and which of your rules apply **before** it edits.
- Every change gets a verdict **after** the edit, with plain steps to fix what it broke.
- Each check says how much of the change it could see, so a clean result on a partly analysed change is never shown as safe.
- Saved checks become tamper-evident receipts you can verify later.
- Works with Claude Code, Codex, Cursor and any MCP client, plus a GitHub Action for pull requests and a local dashboard.

Start with [`QUICKSTART.md`](../QUICKSTART.md).

## For teams: Garuda Teams

- **A change brief on every pull request.** What the change can affect, who owns that code, which of your rules it touches and how much of it was checked, posted as a GitHub check.
- **The right people hear about it.** Garuda reads your CODEOWNERS file and tags the teams whose code a change can break, even when they did not touch a file in the pull request.
- **One click to connect.** Pick repositories on GitHub's own install screen; Garuda opens the setup pull request for you.
- **No secrets to manage.** Your CI proves who it is with GitHub's built-in identity token.
- **Your code stays in your CI.** Only names, file paths and results are sent, and every field is listed in the workflow file you merge.

Early teams join free as design partners: [getgaruda.in](https://getgaruda.in/#teams).

## For enterprises: Garuda Enterprise (planned)

- Company-wide rules written once and applied to every repository.
- Approval from every affected team, recorded with the exact change it approved, for audits.
- A record of every AI-written change: which checks ran, on which commit, and who approved it.
- Single sign-on, user provisioning, roles and self-hosting.

## Running AI agents: Garuda Harness (in development)

Garuda Harness is for teams that want AI coding agents to do work under the same rules, with every change going through the same checks and approvals as a person's. It is in development; [talk to us](https://getgaruda.in/#talk) if you want to try it early.

## Questions

- **Will the free engine lose features?** No. Local checks, policies, the analyser, agent integrations and local evidence verification stay free. An expired or missing subscription never switches off local checks or deletes local evidence.
- **Where are the paid editions developed?** In a separate, private repository that uses released versions of this engine. The engine stays open.
- **What does it cost?** Prices are not set yet; they are being decided with early customers. See [`PRICING_PLAN.md`](PRICING_PLAN.md).
