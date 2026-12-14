# Garuda for ChatGPT — public plugin preparation

Status: development draft, not submitted or deployed. Initial plugin version proposed: 0.1.0, independently of Engine version. Existing desktop/Codex plugin and local MCP installation remain unchanged.

## Scope

A dedicated, pre-indexed public demonstration repository in an isolated database and workspace, with read-only architecture exploration. No arbitrary repository ingestion, private customer repositories, code edits, approvals, autonomous agents, commercial Teams/Harness features or local filesystem access. Expand only after separate acceptance. No paid infrastructure authorized by this preparation.

Candidate tools (existing Engine names, not yet a reviewed public surface):
- garuda.find_entity: locate a symbol.
- garuda.inspect: inspect a resolved symbol.
- garuda.neighbors: show direct incoming/outgoing relationships.
- garuda.blast_radius: bounded transitive change impact.

Require an explicit server-side allowlist on both discovery and execution, not merely client instructions. Verify each tool's true side effects including telemetry, budget accounting and logging before declaring readOnlyHint. Exclude all other methods that can expose repository or filesystem data, including unreviewed resources/prompts. Enforce fixed tenant and workspace, bounded queries and response sizes. Use only public/synthetic source; sanitize absolute host paths and unnecessary identifiers.

## Repository audit at d173398e748ae5958782c04e8b5b1802f260e5f9

Existing .codex-plugin/plugin.json, .mcp.json and server.json are local/stdio distribution. Six desktop skills are present. HTTP transport and OAuth discovery, dynamic registration, PKCE and signed credentials exist. Current consent requires an instance administrator token; credential identity is a client/workspace rather than individually authenticated user. Authorization-code consumption is in process memory, and secret rotation revokes credentials collectively. Do not reuse this flow as public multi-user sign-in without durable replay protection, individual identity, token audience/issuer checks, revocation and cross-tenant acceptance. Read-only dispatch currently rejects classified mutations but tools/list exposes the complete registry.

Engine v2.0.0 is the stable release this integration targets. Before hosting, verify the published artifact and its exact SHA against the [release](https://github.com/myshra777-ai/garuda/releases/tag/v2.0.0). No runtime tests executed in this audit.

## Public submission checklist

- [ ] Select fixed production HTTPS MCP URL under a controlled domain (not a temporary tunnel).
- [ ] Deploy isolated sample-data service; no access to personal laptop or customer DB.
- [ ] Verify server-side allowlist, scope, rate limits, query budgets, response redaction, resource limits and negative tests.
- [ ] Verify transport and authentication configuration; public sample data only if using a no-user-auth mode permitted by the portal. Configure OpenAI client authentication as applicable.
- [ ] If supporting authenticated accounts, complete OAuth 2.1 identity, durable code consumption, expiry/revocation, audience/issuer, redirect and restart tests before deployment.
- [ ] Verify current OpenAI MCP auth schema and configure explicit auth in the supplied MCP config.
- [ ] Verify website, support, privacy and terms HTTPS URLs and publisher identity.
- [ ] Build ZIP using build_package.py and check all paths/assets.
- [ ] Test actual ChatGPT connection, all four tools, five positive and three negative cases in REVIEW_CASES.md.
- [ ] Complete domain challenge at the exact portal-provided well-known path.
- [ ] Record walkthrough, configure reviewer access if required, select supported regions, verify listing and attestations.
- [ ] Submit through OpenAI Platform, resolve scans and review, publish only after approval.

## Package

The builder requires a real remote MCP config file with explicit OpenAI authentication settings, and verified HTTPS support/privacy/terms URLs. It does not invent a server or credentials. It packages a separate web-specific skill, existing logo and Codex-format manifest. It is a preparation utility, not an OpenAI validator. Confirm final schema and metadata in the portal. Keep credentials out of package and source control.

Run from repository root:
```sh
python3 integrations/chatgpt/build_package.py --mcp-config /path/to/reviewed-mcp.json --support-url https://YOUR_VERIFIED_SUPPORT_URL --privacy-url https://YOUR_VERIFIED_PRIVACY_URL --terms-url https://YOUR_VERIFIED_TERMS_URL --output garuda-chatgpt-0.1.0.zip
```

Reference: https://developers.openai.com/plugins/deploy/submission
https://developers.openai.com/plugins/build/plugins
https://developers.openai.com/plugins/build/auth
https://developers.openai.com/plugins/plugin-guidelines
