# Security Policy

## Reporting a vulnerability

Report security issues privately. **Do not open a public GitHub issue.**

1. **Preferred:** use GitHub's private vulnerability reporting: open the repository's **Security** tab and choose **Report a vulnerability** (<https://github.com/myshra777-ai/garuda/security/advisories/new>).
2. **Fallback:** email the maintainer, Rohit Mishra, at `contact@getgaruda.in` with the subject `Garuda security report`.

Include:

- A description of the issue and its impact
- Steps to reproduce, or a proof of concept
- The version or commit hash where you observed it
- Your name and contact, if you want credit
- Whether you intend to publish, and on what timeline

You will receive an acknowledgement within 72 hours. If the issue is valid, we will:

1. Confirm the affected versions.
2. Develop and test a fix.
3. Release the fix and credit you (unless you prefer otherwise).
4. Publish a short advisory describing the issue and the fix.

If the issue is not valid, we will explain why and close the report.

## Engineering evidence and disclosure

Public documentation describes capability boundaries and safe workflows rather than sensitive internal investigation records. A passing benchmark or cryptographic receipt is not a security certification. Use defense in depth, appropriate specialist security scanners, restricted credentials, verified build context and required CI gates. Security-relevant reports, affected-version assessment and mitigations follow the private reporting and coordinated advisory process above. See [current limitations](docs/LIMITATIONS.md).

## Supported versions

Security fixes go into the latest release. Older releases receive a fix only when the issue is critical and the fix is small.

| Version | Supported |
| :--- | :--- |
| Latest release (see [Releases](https://github.com/myshra777-ai/garuda/releases)) | Yes |
| Older releases | Critical issues only |

## Scope

In scope:

- The Garuda API server (`cmd/garuda-api/`)
- The Garuda CLI and daemon (`cmd/garuda/`, `internal/api/`)
- The MCP server (`cmd/garuda-mcp/`)
- The Merkle trust layer (`internal/merkle/`)
- The policy engine (`internal/policy/`)
- The PostgreSQL schema and migrations (`migrations/`)

Out of scope:

- Findings that require an attacker to already have database credentials
- Findings that require an attacker to already have filesystem access to the host
- Denial of service from unbounded resource consumption without authentication
- Missing rate limits on endpoints that already require authentication
- Findings in third-party dependencies where the maintainer has already published an advisory

## Security model

The following properties are part of the design. Findings that show any of them is violated are in scope and treated as high severity.

**Network exposure.** `garuda-api` binds to `127.0.0.1` by default. Set `GARUDA_BIND` (for example `0.0.0.0:8080`) only when you intend to expose it, and put TLS and access control in front of it.

**Authentication.** Mutation endpoints are guarded by Ed25519 JWTs. The signing key is loaded from `JWT_PRIVATE_KEY_HEX`. In production, the process refuses to start if the key is not set.

**Integrity.** Every governance decision is anchored to an RFC 6962 Merkle tree with a canonical, language-independent byte encoding. The inclusion proof is a pure function of the leaf hash, the proof path, and the epoch root. It does not depend on Garuda's database, servers, or keys.

**Idempotency.** Decision commits pass through `idempotency_keys`. A duplicate submission is detected and rejected before it is written.

**Isolation.** Every tenant-scoped query filters by `tenant_id`. A workspace belonging to one tenant is not visible to another.

**Non-root runtime.** The API binary runs in a scratch container as a non-root user (`65532:65532`).

## What is not a vulnerability

The following are known limitations, documented so they are not reported as findings:

- The Merkle ledger is anchored locally. Independent verification requires the source of `internal/merkle/`, not an external timestamp authority or a public ledger. If you want external anchoring, the source is available for you to integrate.
- Call edges at the leaf are sparse (median 1, 90th percentile 4). This is a property of the code under analysis, not a defect in the analyzer.
- The Python, TypeScript, and Java (Beta) analyzers resolve cross-file imports (`PYTHON_IMPORT` / `TS_IMPORT`), barrel re-exports, `tsconfig.json` paths, constructor fields, inheritance, and explicit parameter/return type annotations (`AST_EXACT` at `0.95` confidence), while unannotated dynamic calls are labelled at their derived resolution tier.
- Runtime verification correlates static structure with OpenTelemetry spans. The correlation path is exercised against synthetic spans. Production correlation is in beta.

## Credit

We credit reporters in the release notes and the advisory, unless they prefer to remain anonymous.

## History

No advisories have been published as of 2026-09-15.

## MCP & agent security controls

1. **Zero Fabricated Human Attribution (`GARUDA_MCP_APPROVER`)**: AI agents cannot self-approve business formulas, data reconciliations, or Base Rulebooks. Without an attested `GARUDA_MCP_APPROVER`, mutations are recorded as `PROPOSED_BY_AGENT_AWAITING_HUMAN_CLI_COSIGN`.
2. **Global Read-Only Enforcement (`GARUDA_MCP_READ_ONLY=true`)**: Blocks all mutating MCP tools across untrusted or exploratory agent sessions.
3. **Strict Argument Whitelisting (`toolArgWhitelist`)**: Every one of the 60 MCP tools strips unlisted JSON arguments prior to handler execution (`TestToolArgWhitelistCoversAllTools`).
4. **Raw SQL Rejection & Path-Traversal Confinement**: `garuda.query` rejects raw SQL statements (`SELECT`, `INSERT`, `UPDATE`, `DELETE`, `DROP`), and `garuda.docs_ingest` / `garuda.synthesize_rulebook` confine file paths to the repository root or `/tmp`.
5. **Global Host-Path Sanitization (`SanitizeGlobalJSONString`)**: Strips local user home directory prefixes from all serialized MCP JSON responses.

## Planned knowledge integrations

The proposed Knowledge Base introduces additional trust boundaries: connector scopes, tenant isolation, source-level permissions, derived data, revocation, retention and untrusted retrieved content. These are design requirements, not verified controls in a shipped KB. See [design direction](docs/KNOWLEDGE_BASE.md). Existing private vulnerability reporting applies to this work as it develops.
