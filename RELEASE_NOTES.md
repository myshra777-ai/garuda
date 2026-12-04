# Garuda v1.9.15

**Release date:** 2026-12-04 · **License:** Apache-2.0 · [Full changelog](CHANGELOG.md) · [Install guide](INSTALL.md)

v1.9.15 adds the **PR Change Brief** with `services.yaml` and reverse AST entrypoint tracing, **P11 Change History**, **P12 Reports & Briefs** (PDF ingest, downloadable PDF audit reports, agent onboarding briefs, and human-approved draft ADRs), **MCP OAuth 2.1 + workspace keys**, and **offline Ed25519 access keys** for Garuda Teams and Garuda Harness.

## Highlights

- **PR Change Brief & Reverse AST Service Tracer (`P0.1`–`P0.4`):** Auto-discovers `services.yaml` and `.github/CODEOWNERS`, traces modified symbols backwards to HTTP, CLI, and service entrypoints, and renders a unified Change Brief across CLI (`garuda pr-brief`, `garuda check --pr-brief`), MCP (`garuda.pr_brief`, 58th tool), Dashboard Change Review (`GET /api/v1/dashboard/pr-brief`), and idempotent GitHub PR comments (`action.yml` + optional branded `garuda[bot]` GitHub App token).
- **Change History & Rule Trends (`P11`):** Bounded incremental git history scanning (`garuda history`, `garuda.change_history`, and collapsed drawer in `07 — Evidence & Ledger`), `git blame` finding attribution, written-rule violation trends, and commit/doc decision extraction (authors omitted by default).
- **Reports & Briefs (`P12`):** Standard-library PDF document ingest, downloadable workspace PDF audit reports (`GET /api/v1/dashboard/report.pdf`), first-connect AI onboarding briefs (`garuda brief`, `garuda.onboarding_brief`, `✦ Agent Brief`), and human-approved draft ADRs + YAML policies (`garuda adr draft`, `garuda.draft_adr`, `✎ Draft ADR`).
- **MCP over HTTP + OAuth 2.1 & Workspace Keys:** Full OAuth 2.1 flow (PKCE S256, dynamic client registration, refresh tokens) and HMAC-signed single-workspace keys (`garuda-mcp keys create`) for connecting web apps and cloud agents to `garuda-mcp --http`.
- **Offline Ed25519 Access Keys (`docs/ACCESS_KEYS.md`):** Unlock Garuda Teams and Garuda Harness locally via `glk1.` keys (`garuda license status | activate | remove`) with zero network phone-home.
- **Cleaner Policy Loading:** `ParseDirectory` skips nested `examples/` directories alongside `templates/` so foreign-language reference policies never emit `INCONCLUSIVE` warnings on Go PRs.

## Downloads

Attached to this release (`<tag>` is `v1.9.15`):

| Platform | File |
| :--- | :--- |
| Windows x64 / ARM64 | `garuda-<tag>-windows-amd64.zip`, `garuda-<tag>-windows-arm64.zip` |
| macOS Apple Silicon / Intel | `garuda-<tag>-darwin-arm64.tar.gz`, `garuda-<tag>-darwin-amd64.tar.gz` |
| Linux x64 / ARM64 (and ChromeOS Linux) | `garuda-<tag>-linux-amd64.tar.gz`, `garuda-<tag>-linux-arm64.tar.gz`, `garuda_1.9.15_amd64.deb`, `garuda_1.9.15_arm64.deb` |
| Android (Termux, ARM64) | `garuda-<tag>-android-arm64-termux.tar.gz` |
| FreeBSD x64 | `garuda-<tag>-freebsd-amd64.tar.gz` |
| Source plus installers | `garuda-<tag>-universal-source.tar.gz`, `install.sh`, `install.ps1`, `setup.sh`, `setup.ps1` |
| Checksums | `SHA256SUMS.txt` |
| Package-manager manifests with checksums filled in | `packaging/` (Homebrew, AUR, winget, RPM, Chocolatey) |

Containers: `ghcr.io/myshra777-ai/garuda:v1.9.15` (API and dashboard) and `ghcr.io/myshra777-ai/garuda-mcp:1.9.15` (MCP server).

Binaries are static (`CGO_ENABLED=0`) and build provenance is attested with GitHub's artifact attestations: `gh attestation verify <file> --repo myshra777-ai/garuda`.

## Install

```bash
# macOS, Linux, ChromeOS (Linux), Android (Termux)
curl -fsSL [https://raw.githubusercontent.com/myshra777-ai/garuda/main/install.sh](https://raw.githubusercontent.com/myshra777-ai/garuda/main/install.sh) | bash
PowerShell
# Windows 10 / 11
irm [https://raw.githubusercontent.com/myshra777-ai/garuda/main/install.ps1](https://raw.githubusercontent.com/myshra777-ai/garuda/main/install.ps1) | iex
