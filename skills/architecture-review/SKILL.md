---
name: architecture-review
description: "Use when asked to review a repository's architecture, check whether code follows documented layer or service boundaries, audit package coupling, or test ADR and AGENTS.md compliance. Garuda indexes the code into a call and import graph, extracts the rules written in ADRs, specs and agent instruction files, and evaluates them with declarative YAML policies. Every finding cites the file and line behind it, labels whether the match was exact or only keyword-based, and lists contradictions between documented intent and actual code. It reports only what the code graph supports, labels any match that is not exact, and separates confirmed violations from advisory observations so reviewers can trust what they read. Read-only by default."
version: "2.0.0"
license: "Apache-2.0"
read_only_default: true
---

# 01 — Garuda Architecture Review

Reviews actual repository architecture against documented ADRs, design specs, and declarative YAML policies with file-and-line AST evidence.

## 1. Purpose & Triggers
Invoke this skill when the user or coding workflow asks:
- "Review this codebase's architecture"
- "Are we following our service or layer boundaries?"
- "Audit package coupling and ADR compliance"

## 2. Required Context
- `workspace`: Target Garuda workspace name (default: `"default"`).
- `repo_dir`: Repository root path (default: `"."`).
- `diff` / `target`: Git revision range (e.g. `"HEAD"`) or symbol/package name.

## 3. Ordered MCP Workflow
1. `garuda.summary` — Retrieve workspace entity, relationship, package, and epistemic verification counts.
2. `garuda.docs_graph` — Inspect the 4-tier Document -> Rule -> Policy -> Code lineage graph and check `match_method` (`ast_exact` vs `package_or_keyword_match`).
3. `garuda.criticality_tiers` — Rank packages across `HIGH_SEVERE`, `MEDIUM`, and `LOW` blast-radius tiers.
4. `garuda.contradictions` — Surface any active static-vs-ADR or runtime-vs-static contradictions.
5. `garuda.policy_evaluate` — Run all 9 graph-native YAML policy predicates in dry-run mode.

**CLI Fallback (when MCP stdio is not attached)**:
```bash
garuda summary && garuda check . --policy policies --json
```

## 4. Decision & Epistemic Rules
- **Epistemic States**: Always distinguish `SUPPORTED` (backed by compiler/AST + runtime evidence where required), `UNVERIFIED` (statically extracted, awaiting runtime trace), and `CONTRADICTED` (violates ADR, policy, or static boundary).
- **Governance Verdicts**: `ALLOW` (configured gate passed within measured scope), `WARN` (review warning and evidence coverage), `REVIEW` (requires human architectural review), `BLOCK` (halt and remediate net-new violation), `INCONCLUSIVE` (0 entities matched policy scope; never treat as vacuous `ALLOW`).

## 5. Output Contract
Format every report using this six-part structure:
`Finding -> Evidence (file:line & match_method) -> Affected Components (callers & tier) -> Policy / ADR -> Confidence / Status -> Recommended Action`

## 6. Safety & Limitations
- **Read-only review**: Verify the actual server is configured with `GARUDA_MCP_READ_ONLY=true` for read-only workflows; do not assume all installations are read-only. Never invoke mutating tools (`garuda.approve_base_rulebook`, `garuda.decide_logic_variant`, `garuda.reconcile_data_audit`) without explicit human authorization and the applicable server approval controls (`GARUDA_MCP_APPROVER` where required). Never bypass a configured gate.
- **Scope Qualification**: RFC 6962 Merkle proofs (`H_leaf = SHA256(0x00 || data)`) establish tamper-evident integrity and inclusion of recorded governance evaluations; they do not replace unit, integration, or dynamic security testing.

- **Evidence freshness**: Record source revision, build context, workspace scope and coverage. A clean result is not proof of complete analysis, financial correctness or production behavior. Preserve unknowns and follow human/CI approval requirements.
