# Plans and pricing (draft, nothing here is for sale yet)

This page records how Garuda is meant to be offered. **There is no billing system and no paid plan today.** Everything that ships in this repository is free under Apache-2.0. Items marked *planned* are not built. Prices are not set; they will be decided with early customers.

## The principle

The protection is free. The coordination around it, across a team or a company, is what will be paid.

| | Community (today) | Team (early access) | Enterprise (planned) |
| :--- | :--- | :--- | :--- |
| Who | Individual developers, open-source projects, small self-run teams | AI-heavy engineering teams | Large or regulated organizations |
| Price | Free, Apache-2.0 | Free for design partners during early access; pricing set with them | Custom contract |
| Code analysis, dependency graph, change impact, evidence coverage | Yes | Yes | Yes |
| Pre-edit briefing, post-edit checks, Talon, local policies and templates | Yes | Yes | Yes |
| MCP server, skills, plugins, CLI, GitHub Action, local dashboard | Yes | Yes | Yes |
| Tamper-evident evidence and local verification | Yes | Yes | Yes |
| Change brief on every pull request, posted by a GitHub App | No | Yes | Yes |
| Alerts to the teams whose code a change can affect (from CODEOWNERS) | No | Yes | Yes |
| Approval from every affected team, tied to the exact change | Local hooks only | Planned | Planned |
| Hosted dashboard with history across repositories | No | Planned | Planned |
| Central policy management and rollout to every repository | No | Planned | Planned |
| Running AI coding agents under these rules (Garuda Harness) | No | Planned | Planned |
| Managed evidence retention and compliance exports | Local records, `garuda.audit_export` | Planned | Planned |
| SSO / SAML / OIDC, SCIM, advanced roles, self-hosting | No | No | Planned |
| Dedicated deployment, SLA, onboarding | No | Priority support | Planned |

## Commitments

- Basic policy enforcement, local Talon, the analyzer, the agent integrations and local evidence verification **stay free**.
- An expired or missing subscription will never switch off local checks or delete local evidence.
- Source code is not uploaded to any Garuda service by default.
- Paid services will live in a separate, private repository that uses released versions of this engine. The engine stays open.

## Available now

- **Garuda Teams early access** for design partners: the GitHub App, change briefs and team alerts on your pull requests. [Become a design partner](https://getgaruda.in/#teams).
- Help with a first rulebook, an architecture scan of your repository, and setup support. [Open an issue](https://github.com/myshra777-ai/garuda/issues/new/choose) to ask.
