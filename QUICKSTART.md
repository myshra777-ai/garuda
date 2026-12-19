# Check your first change with Garuda

**Find out whether an edit breaks a team rule before you merge it.** Use the free, open-source Engine to set up rules, check a change and review the result.

- **Just exploring?** Run the payment demo below. It shows what a problem looks like and how to fix it.
- **Checking your own code?** [Install Garuda](INSTALL.md) with its database, then skip to [setting up rules](#set-up-your-first-rules). Review the reported violations and any gaps in coverage before deciding to merge.

## Before you begin

Run `garuda --version` to confirm your [installed release](https://github.com/myshra777-ai/garuda/releases/latest). If you’re upgrading an existing workspace, back it up and test the upgrade first.

## Try the payment demo

### Interactive walkthrough

Open [the standalone HTML](packaging/npm/lib/demo.html) from a local checkout in a modern browser. Or run the launcher from the repository root with Node.js 18+.

```bash
node packaging/npm/bin/garuda.js demo --offline
```

1. Trace the proposed write and compare it with the repository route.
2. Run the sample rule, apply the suggested change and check it again.
3. Verify the local SHA-256 chain. Change the first record, observe the mismatch, then restore it.
4. Save and download the demo checkpoint. Open it in a new tour to resume as a simulated reviewer.

The page runs locally with no server, API keys or database. Its one rule compares two preset calls. The hash chain illustrates consistency only. It is unsigned, has no independent trust anchor and cannot replace an Engine receipt. The demo JSON works only in this walkthrough. No assistant is contacted and no project files are edited.

### npm and terminal modes

The published 2.1.0 package still uses the terminal. With the updated launcher installed, `npx garuda-guard demo` opens the tour in an interactive terminal. It tries to measure the generated Go project when Go is installed. The first measured run downloads and verifies the Engine archive. Use `--offline` to skip this download. npm itself may need a network connection to obtain the package.

| Launcher arguments after `demo` | Result |
|---|---|
| `--offline` | Built-in exercise only, no Engine download or Go requirement |
| `--no-open` | Print the temporary HTML file URL without launching a browser |
| `--web` | Generate the tour even when output is redirected or CI is set |
| `--terminal` | Run the existing native demo |
| `--json` | Preserve the Engine JSON report |

Combine the first three options as needed. By default, redirected output and CI keep the terminal behavior. Delete the printed temporary tour directory after use. The dashboard does not need a background process.

### Native terminal demo

Use `./bin/garuda demo` on macOS or Linux, or `.\bin\garuda.exe demo` on Windows. The native command requires Go for analysis.

This spins up `acme-pay` (4 Go files, ~200 lines) with 3 intentional violations:
1. **`[CRITICAL]` Direct `database/sql` bypass in Payment Handler** (`internal/payment/checkout.go:5`)
2. **`[CRITICAL]` `float64` currency rounding + 10x Crore/Lakh unit scale drift (`48 Cr` vs `4.8 Cr`)** (`internal/payment/settlement.go:7`)
3. **`[HIGH]` Upward layer dependency (`internal/store` → `internal/payment`, created by `garuda demo`)** (`internal/store/ledger_repo.go:8`)

The demo writes this sample, runs the real Garuda Go analyzer on it (the entity and relationship counts and the timing are measured, and analyzing Go code needs a Go toolchain), and lists the three planted problems with the repair instructions an agent would receive. It does not evaluate policies or seal a Merkle receipt: those need a database. Finish [INSTALL.md](INSTALL.md), then use the steps below to see real checks.

---

<a id="set-up-your-first-rules"></a>

## 🚀 Your First 3 Rules in 10 Minutes (The Happy Path)

### Step 1: Initialize With a Starter Template (or the 5-Question Wizard) — *2 mins*

Pick one of Garuda's **10 pre-built starter policy templates** (`hexagonal`, `layered`, `microservices`, `no-circular-imports`, `financial`, `zero-trust-auth`, `ai-agent-safety`, `pii-gdpr-hipaa`, `idempotent-mutations`, or `all`):

```bash
# Option A: One-command init with a starter template
./bin/garuda init . --template financial

# Option B: Interactive 5-question CLI wizard (auto-detects your stack & critical paths)
./bin/garuda init . --wizard
```

What just happened:
- Provisioned local/Docker PostgreSQL, ran migrations, and indexed your repository's AST & call graph.
- Installed starter YAML policies into `./policies/`.
- Configured MCP & active pre-edit/post-edit hooks for Claude Code, Cursor, Codex, and Git.
- Reverse-engineered `.garuda/DRAFT_BASE_RULEBOOK.md` directly from your codebase.

### Step 2: Review Your Auto-Synthesized Base Rulebook in the Dashboard — *3 mins*

Start the Garuda Gateway (or run `./setup.sh` which starts it automatically) and open **`http://localhost:8080/dashboard`**:

1. Navigate to **Surface `04 — Docs & Rules Graph`** → click tab **`02 · Base Rulebook Studio`**.
2. Inspect the reverse-engineered layer boundaries, **Surface Criticality Tiers (`SEVERE / HIGH / MEDIUM / LOW`)**, and **Multi-Team Formula Weights (`0.0–1.0`)** where available; verify candidate symbols and actual business definitions before adopting generated rules.
3. Edit the Markdown directly in the studio if needed.

### Step 3: Approve & Seal Your Base Rulebook — *2 mins*

Click **✓ Approve & Seal Rulebook** in the Dashboard, or run from your terminal:

```bash
./bin/garuda rulebook generate --approve --approver "Staff Architect"
```

This writes `.garuda/APPROVED_BASE_RULEBOOK.md` and anchors its SHA-256 digest into the RFC 6962 Merkle ledger.

### Step 4: Run Your First Diff-Scoped Governance Check — *3 mins*

Evaluate your working tree or PR diff against your active policies and approved rulebook:

```bash
./bin/garuda check . \
  --diff HEAD \
  --policy policies \
  --pr-comment garuda-pr-report.md \
  --sarif garuda.sarif
```

To send instant violation alerts to Slack or Microsoft Teams:

```bash
./bin/garuda check . --diff HEAD --notify-slack "https://hooks.slack.com/services/T00/B00/X00"
```

---

### Step 5: Trace Impacted Services, Entrypoints & Owners (`garuda pr-brief`)

Add a `services.yaml` at your repo root (see `services.yaml.example`) or rely on `.github/CODEOWNERS`, then run:

```bash
./bin/garuda pr-brief --diff main...HEAD
# Or combine with full policy & coverage gating:
./bin/garuda check . --diff main...HEAD --policy policies --pr-brief -
```

You can also inspect git change history (`./bin/garuda history`), generate an AI agent onboarding brief (`./bin/garuda brief`), or propose a draft ADR + YAML policy (`./bin/garuda adr draft --title "Isolate Payment Store"`).

---

## 📦 Pre-Built Starter Policy Templates (`policies/templates/`)

List or install any template at any time with `./bin/garuda templates list` or `./bin/garuda templates install <name>`:

| Template Key | File | What It Enforces |
|---|---|---|
| `hexagonal` | `policies/templates/hexagonal.yaml` | Domain/Core packages must never import infrastructure adapters (`database/sql`, `http`, `redis`, `grpc`). |
| `layered` | `policies/templates/layered.yaml` | Persistence (`store`/`repo`) must never import service or transport (`api`/`handler`) layers. |
| `microservices` | `policies/templates/microservices.yaml` | Services must never call or import another microservice's internal persistence store directly. |
| `no-circular-imports` | `policies/templates/no-circular-imports.yaml` | Blocks bidirectional package dependency cycles across internal modules. |
| `financial-no-direct-sql` | `policies/templates/financial-no-direct-sql.yaml` | Payment, refund, and billing code must route through an audited Repository interface, never `database/sql`. |
| `financial-decimal-precision` | `policies/templates/financial-decimal-precision.yaml` | Monetary, fee, tax, and loss-ratio calculations must use fixed-point Decimal or `int64` minor units, never `float64`. |
| `zero-trust-auth` | `policies/templates/zero-trust-auth.yaml` | Exported API handlers must enforce `tenant_id` and `workspace_id` scope before store queries. |
| `ai-agent-safety` | `policies/templates/ai-agent-safety.yaml` | Freezes `SEVERE` criticality Merkle & auth signing code against autonomous AI edits without human co-sign. |
| `pii-gdpr-hipaa` | `policies/templates/pii-gdpr-hipaa.yaml` | Blocks customer PII/PHI structs from flowing into unredacted stdout/file loggers. |
| `idempotent-mutations` | `policies/templates/idempotent-mutations.yaml` | External payment/transfer mutations must verify an idempotency key via `IdempotencyStore`. |

---

## 🔄 Import Existing Rules (ArchUnit, Dependency-Cruiser, Import Linter)

Already have architecture tests in Java, TypeScript, or Python? Translate them directly into Garuda YAML without re-authoring:

```bash
# Java ArchUnit -> policies/imported-archunit.yaml
./bin/garuda import --from archunit --input src/test/java/ArchitectureTest.java

# JS/TS Dependency-Cruiser -> policies/imported-dependency-cruiser.yaml
./bin/garuda import --from dependency-cruiser --input .dependency-cruiser.json

# Python Import Linter -> policies/imported-importlinter.yaml
./bin/garuda import --from importlinter --input .importlinter
```

---

## 📜 Versioned Rulebooks in Git & CI/CD Workflow

Rulebooks are first-class policy artifacts that live in Git alongside your code:

1. **Commit `.garuda/APPROVED_BASE_RULEBOOK.md` and `policies/*.yaml` to Git.**
2. **PR Diff Review**: Any change to `.garuda/APPROVED_BASE_RULEBOOK.md` or `policies/*.yaml` is diffable in GitHub PRs and requires human architect co-sign (`garuda rulebook generate --approve`).
3. **GitHub Actions Gate**: Copy `.github/workflows/garuda-gate.yml` into your repository. On every PR, it runs `garuda check` against the PR diff, posts a Markdown table on the PR, uploads `garuda.sarif` to GitHub Code Scanning, and fails the workflow with exit code `2` on `BLOCK` violations.

---

## 🏢 Monorepo setup (one repository per workspace)

An Engine workspace holds one repository. Cross-repository analysis across an organization is part of [Garuda Teams](docs/PAID_TIERS_AND_CAPABILITIES.md). For a single monorepo with 10+ microservices (`services/payments`, `services/orders`, `packages/core`), run:

```bash
./bin/garuda monorepo init .
```

Garuda discovers every service root (`go.mod`, `package.json`, `pyproject.toml`, `Cargo.toml`, `pom.xml`) and writes `.garuda/monorepo.yaml`, composing root baseline policies (`policies/*.yaml`) with service-local policies (`services/*/policies/*.yaml`) while enforcing cross-service database isolation.
