# Free, paid and enterprise capabilities

Updated 11 December 2026. This matrix describes intended packaging and present acceptance separately. A paid preview or source implementation is not a generally available service.

**Released** = available Engine functionality within documented scope; **candidate** = implementation/early-access track, commercial acceptance incomplete; **planned** = not a released offering; **—** = not included as a distinct commercial capability. Paid editions build on the free Engine, not a withdrawal of its features.

| Capability | Free Engine | Paid Teams | Paid Harness | Enterprise |
|---|---|---|---|---|
| AST, impact, 60 MCP tools (47 read-only, 13 mutating) | Released | Uses Engine | Uses Engine | Uses Engine |
| Rulebook, Talon, diff checks and CI gate | Released | Uses Engine | Uses Engine | Uses Engine |
| Local PR brief, service/owner mapping | Released | Uses Engine | Uses Engine | Uses Engine |
| Contract scan, overview, supplied OTel reconciliation | Released | Uses Engine | Uses Engine | Uses Engine |
| Local change history, briefs, PDF ingest and detailed summary report | Released within Engine scope | Uses Engine | Uses Engine | Uses Engine |
| Local supplied-value business discrepancy review, candidate-symbol ranking and scoped decision checks | Released within Engine scope | Uses Engine | Uses Engine | Uses Engine |
| Local Merkle evidence verification | Released | Uses Engine | Uses Engine | Uses Engine |
| Hosted GitHub App ownership routing and change briefs | — | Candidate | Teams integration | Planned offering |
| Cross-repo org graph and central policy management | — | Candidate / development | Teams integration | Planned |
| Manager alerts and filtered audit exports | Preview only | Candidate / development | Intended integration | Planned |
| AWS static Cloud Intelligence | Preview only | Candidate / development | Intended integration | Planned |
| Individual receipt-bound approvals and independent trust | Local evidence only | Candidate; security gates open | Teams integration | Planned |
| Bounded role/budget execution and portable run manifests | MCP tools and hooks | Dispatch integration | Candidate | Planned |
| Local recovery, leases and restart deduplication | — | — | Candidate; local controls tested | Planned |
| Local repository document retrieval (expanded) | Merged development source | Uses Engine | Uses Engine | Uses Engine |
| Versioned organizational directives | Local evidence only | Candidate | Teams integration | Planned |
| Governed portable continuity | Local primitives | Teams integration | Candidate | Planned |
| Knowledge Base, permission-aware decision memory | — | Separate planned subscription | Separate planned subscription | Separate planned subscription |
| SSO/SAML, SCIM, granular RBAC, self-hosting, SLA | — | — | — | Planned / negotiated |

## Report exports

Free local detailed summary PDF and supported CLI/JSON output remain free. Commercial plans intend to add per-panel and filtered exports, commit/author/service attribution, organization-level audit packs and cloud drift reports. Dashboard lock indicators are previews of packaging. Do not equate SHA-256 evidence with compliance certification or authenticated signatures.

## Cloud scope

AWS-focused static IaC and recognizable SDK/IAM analysis, serverless policies and bounded drift are intended paid capabilities. No always-on cloud monitor, deployment-state guarantee or Azure/GCP availability claim. Verify actual cloud access, snapshot freshness and data exclusions before making live claims.

## Commercial trust boundaries

Teams and Harness have recorded local trust and recovery controls; operational deployment, key custody, live-provider and multi-host acceptance remain separate. Knowledge Base is planned as an approval-based separate subscription and is not bundled. See the [research record](benchmarks/RESEARCH_RECORD.md). Pilot availability is conditional; contact the team rather than assuming production readiness.

## Privacy

Engine analysis runs locally or in customer CI. Teams is designed to ingest allowlisted governance metadata; Harness runs on customer runners or worktrees. Configured external AI providers may receive source context. Commercial isolation and data-handling guarantees require acceptance evidence; no blanket claim that nothing leaves the environment. Local hooks are bypassable; enforce required CI checks where necessary.

[Editions](EDITIONS.md) · [Access keys](ACCESS_KEYS.md) · [Limitations](LIMITATIONS.md) · [Roadmap](../ROADMAP.md) · [Knowledge Base design](KNOWLEDGE_BASE.md)
