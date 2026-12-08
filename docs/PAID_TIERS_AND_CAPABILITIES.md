# Garuda Paid Tiers & Full Capabilities Guide

> **Availability note (8 December 2026):** Engine is open source; Teams and its AWS Cloud Intelligence module are early access, Harness is under development, and Enterprise capabilities are planned unless explicitly confirmed for a released build. Inclusion in a commercial tier describes intended packaging, not independent acceptance or general availability. See [December benchmark evidence](benchmarks/DECEMBER_2026.md) for current reported testing boundaries. Configured external AI providers have their own source-data handling policies.

This document defines exactly what is included in the **Free Open-Source Engine (`garuda`)** versus the **Paid Commercial Tiers (`Garuda Teams`, `Garuda Cloud Intelligence`, `Garuda Harness`, and `Garuda Enterprise`)**, including dashboard panels, granular filtered report exports, and data-privacy boundaries.

---

## 1. Tier Comparison Matrix

| Capability Area | Garuda Engine (Free · Apache-2.0) | Garuda Teams (Paid · Early Access) | Garuda Harness (Paid · Beta) | Garuda Enterprise (Custom) |
| :--- | :---: | :---: | :---: | :---: |
| **Single-Repo AST, Blast Radius & 60 MCP Tools** | Included | Included | Included | Included |
| **Talon Guard, Rulebook & `garuda check --diff`** | Included | Included | Included | Included |
| **P5 Contract Scan, P6 Overview, P7 OTel Reconcile** | Included | Included | Included | Included |
| **Local Dashboard & Detailed Summary PDF** | Included | Included | Included | Included |
| **GitHub App PR Change Briefs & Owner Routing** | — | Included | Included | Included |
| **P4 Multi-Repo Org Dependency Graph** | — | Included | Included | Included |
| **Slack, MS Teams & Outlook Manager Alerts** | — | Included | Included | Included |
| **P11 Commit-History Rule Violation Attribution** | — | Included | Included | Included |
| **Granular Per-Panel & Filtered Report Exports** | Grayed out (Preview) | **Unlocked** | **Unlocked** | **Unlocked** |
| **Garuda Cloud Intelligence (AWS + IaC + Code-to-IAM)** | Grayed out (Preview) | **Unlocked** | **Unlocked** | **Unlocked** |
| **4-Role Leased Agent Orchestration & Repair Loop** | — | — | **Unlocked** | **Unlocked** |
| **Two-Lane Epistemic Firewall (`ratified_by` Ledger)** | — | Backend Ledger | **Full Workflow** | **Full Workflow** |
| **P9 SHA-256 Compliance Exports & Audit Packs** | — | Included | Included | Included + Retention |
| **SSO/SAML, RBAC, Air-Gapped Self-Hosting & SLA** | — | — | — | Included |

---

## 2. Dashboard Report Exports: Free vs. Paid

Garuda's local dashboard gives every user immediate visibility while reserving fine-grained audit reporting for paid commercial teams:

### Free Tier (`Garuda Engine`)
- **Detailed Summary Report (PDF):** Active and free forever — exports workspace architecture, top risk hubs, rulebook status, and summary findings.
- **Paid Export Controls:** Visible in the dashboard as grayed-out previews with `Paid` lock badges so teams can inspect available enterprise reporting formats before activating a key.

### Paid Tiers (`Garuda Teams` & `Garuda Harness`)
Unlocks the **Reports & Exports Center** plus **per-panel Download buttons** on every dashboard panel (`Overview`, `Arch Map`, `Docs & Rules`, `Talon`, `Change Review`, `Evidence`, `Teams`, `Harness`, and `Cloud Intelligence`):
- **Report Types:**
  1. **Detailed Summary Report** (PDF / JSON)
  2. **Commit History & Attribution** (introducing commit SHAs, rule trends, author/co-author breakdown)
  3. **Evidence & Merkle Receipts Pack** (RFC 6962 receipts, reviewer approvals, human-ratified `CorrectionRecord`s)
  4. **Cloud Intelligence & 3-Way Drift Report** (canonical AWS/IaC inventory, Code-to-IAM violations, multi-hop blast radius)
  5. **SHA-256 Compliance Export** (tamper-evident JSON/CSV pack for SOC 2 / ISO 27001 / internal audit)
- **Fine-Grained Filters & Sorting:** Filter any paid export by **Date From / Date To**, **Author**, **Co-Author**, **Reviewer**, **Service**, and **Function / Symbol**, and sort by **Date**, **Severity**, **Reviewer**, **Author**, or **Service**.

---

## 3. Garuda Cloud Intelligence (Paid Tier Exclusive)

Garuda Cloud Intelligence lives exclusively inside the private commercial repository (`garuda-teams/internal/cloud/`) and is gated via Ed25519 license verification (`402 Payment Required` when unlicensed):

- **Mode A — Zero-Credential Offline IaC Graph:** Scans Terraform `.tf`, CloudFormation/SAM `.yaml/.json`, and Serverless Framework v3 (`serverless.yml`) alongside Go, Python, and TypeScript source files to map Lambda, API Gateway, EventBridge, Step Functions, Glue, SQS, SNS, DynamoDB, RDS, S3, IAM, Kinesis, and Redshift.
- **Code-to-IAM Permission Verification:** Extracts AWS SDK calls from application code (`dynamodb:PutItem`, `kinesis:PutRecord`, `sns:Publish`, `bedrock:InvokeModel`, `s3:GetObject`, etc.) and verifies whether discovered IAM policies grant those exact permissions.
- **Serverless Operational Policy Pack:** Flags `Resource: "*"` IAM wildcards, missing Lambda handler files (`CLOUD-LAMBDA-MISSING-HANDLER`), empty IaC stubs (`CLOUD-IAC-EMPTY-STUB`), `SQS VisibilityTimeout < 6× Lambda Timeout`, and queues lacking a DLQ.
- **3-Way Drift & Bounded Impact:** Compares Intended IaC vs. Observed Cloud vs. Approved Receipts (ignoring provider-managed defaults) and downgrades `ALLOW` to `REVIEW` whenever coverage is incomplete or snapshots are `STALE`.
- **Sensitive-Data Exclusions:** Never ingests Lambda environment-variable values, secret keys, tokens, DB passwords, or customer/database payloads.

---

## 4. Garuda Harness (Paid Tier Exclusive)

Garuda Harness (`garuda-harness`, private commercial repository) governs AI coding agents (`claude-cli`, `codex-cli`, `gemini-cli`, `cursor-cli`) without ever allowing an agent to grade its own work or merge to protected branches:

- **`ExecutionLease` (`auto_merge: false`):** Cryptographically binds each run to `head_sha`, `graph_snapshot_hash`, `policy_set_hash`, `allowed_paths`, `max_usd`, and `max_attempts`, halting immediately (`STALE_LEASE`) on mid-run drift.
- **4-Role Fail-Closed `ToolBroker`:** `planner` (read-only), `implementer` (scoped write/exec), `tester` (read + test execution only, zero source writes), and `reviewer` (read-only signal, never overrides deterministic checks).
- **`MonotonicRepairController`:** Bounded self-healing loop that stops immediately if violations stop strictly decreasing (`STALLED`) or budget is hit (`BUDGET_EXCEEDED`).
- **Two-Lane Epistemic Firewall:** Raw Engine verdicts (`SUPPORTED` / `UNVERIFIED` / `CONTRADICTED` / `INCONCLUSIVE`) remain immutable; agent-proposed exemptions require explicit human `ratified_by` + `human_rationale`.

---

## 5. Data & Privacy Boundaries Across Tiers

| Product | Where Code Executes | What Leaves Your Environment |
| :--- | :--- | :--- |
| **Garuda Engine (Free)** | 100% local machine or customer CI | Nothing. Zero cloud upload, telemetry off by default. |
| **Garuda Teams & Cloud (Paid)** | Analysis in customer CI / local; metadata control plane hosted or self-hosted | Allowlisted symbol metadata, verdicts, receipt hashes, and sanitized cloud topology — never source files, diffs, or secrets. |
| **Garuda Harness (Paid)** | Customer CI runners or local isolated git worktrees | Allowlisted run manifests, action logs, and receipts — Garuda control-plane metadata only by design; external agent providers have separate data boundaries. |

---

## 6. Activating a Paid License

Paid dashboard panels (`Teams`, `Harness`, `Cloud Intelligence`, and Granular Exports) unlock immediately with an offline-verifiable Ed25519 access key (`glk1.`). See [`docs/ACCESS_KEYS.md`](ACCESS_KEYS.md) or request an evaluation key at [getgaruda.in](https://getgaruda.in/#talk).

## 7. Planned institutional memory

Garuda Knowledge Base is planned for Teams and Harness, not an included or generally available feature today. Intended scope: authorized engineering-event connectors, source permission preservation, requirement/decision graph, revision-aware code links and governed feasibility briefs. Email/CRM follow only after ACL and privacy acceptance. Packaging and pricing are not yet committed. See [Knowledge Base design](KNOWLEDGE_BASE.md) and [roadmap](../ROADMAP.md).
