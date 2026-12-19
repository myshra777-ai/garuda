# Garuda documentation

**What could this change break, and how can I show I checked?** Start with the code you or your AI just edited. Garuda shows which callers it found, which rules the change violates and what still needs review.

## Start with your goal

| I want to… | Start here |
|---|---|
| See an example before installing | [Try the payment demo](../README.md#quick-start) |
| Find out who calls a function before I change it | [Ask about your code](PROMPT_GUIDE.md) |
| Check an AI edit against my team’s rules | [Run a check on your project](../QUICKSTART.md) |
| Resume work with a different assistant | [See what carries over](../README.md#cross-agent-continuity-the-context-is-bound-to-the-graph-not-to-the-model) |
| Give a reviewer evidence | [Check a pull request](../README.md#gate-pull-requests) and [understand the limits of a receipt](LIMITATIONS.md) |
| Investigate two reports that disagree | [Compare figures](DATA_AND_LOGIC_AUDIT_GUIDE.md) · [Review definitions with Finance](FINANCE_AND_AUDIT_GUIDE.md) |

## Setup and reference

| I want to… | Read |
|---|---|
| Install a released Engine | [Installation](../INSTALL.md) · [AI-assisted setup](INSTALL_WITH_AI.md) |
| Run my first rule and change check | [Quickstart](../QUICKSTART.md) |
| Explore the interface | [Visual walkthrough](WALKTHROUGH.md) |
| Configure CI, policies and MCP | [Playbook](../PLAYBOOK.md) · [API and CLI](API.md) |
| Understand the system design | [Architecture](ARCHITECTURE.md) · [Capabilities](CAPABILITIES.md) |
| Understand what is supported | [Use cases](USE_CASES_AND_EDGE_CASES.md) · [Limitations](LIMITATIONS.md) |
| Evaluate the research | [December update](benchmarks/DECEMBER_2026_UPDATE.md) · [Evidence](../EVIDENCE.md) · [Progress](../GARUDA_PROGRESS.md) |
| Compare products and availability | [Editions](EDITIONS.md) · [Packaging](PAID_TIERS_AND_CAPABILITIES.md) |
| Follow releases and direction | [Release history](RELEASE_HISTORY.md) · [Roadmap](../ROADMAP.md) · [Vision](../VISION.md) |
| Contribute or report security issues | [Contribution guide](../CONTRIBUTING.md) · [Private security reporting](../SECURITY.md) |

## Guides for humans and AI agents

- [Garuda Prompt Guide](PROMPT_GUIDE.md): workflows, tool selection, composition and evidence interpretation.
- [Native editor integration](IDE_INTEGRATION.md): implemented capabilities, prerequisites and packaging status.

## Release status

[Download the latest stable Engine](https://github.com/myshra777-ai/garuda/releases/latest) or read the [release notes](../RELEASE_NOTES.md). The main branch may include unreleased features. Teams and Harness are commercial development tracks. Knowledge Base is a separately offered planned subscription.

![Platform architecture](../assets/garuda-platform-dec11.svg)

![Candidate progress](../assets/garuda-evidence-dec11.svg)

The public documentation summarizes verified scope, limitations and safe usage. Detailed security investigation and commercial internal evidence are handled separately.
