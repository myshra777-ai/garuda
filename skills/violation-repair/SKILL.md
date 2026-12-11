---
name: violation-repair
description: "Use after Garuda reports a BLOCK or REVIEW finding and you need to fix it without causing a second violation. Garuda returns the exact violating lines together with self-repair instructions, explains which policy or documented rule was broken and how the match was resolved, and lets you check a proposed replacement interface or helper before editing. Make the smallest diff that satisfies the rule, ask a human before touching a high-severity surface, then re-run verification until the outcome is allow. The skill keeps repairs minimal and prevents fixes that move the problem to another layer boundary. Use it for remediation, not for first-time review."
version: "2.0.0"
license: "Apache-2.0"
read_only_default: true
---

# 05 — Garuda Assisted Violation Repair

Guides an agent through remediating a `BLOCK` or `REVIEW` governance finding without introducing secondary boundary violations.

## 1. Purpose & Triggers
Invoke this skill when the user or coding workflow asks:
- "Fix this Talon violation without breaking service boundaries"
- "Remediate the architectural BLOCK reported by Garuda"
- "Propose a minimal repair plan for this policy failure"

## 2. Required Context
- `workspace`: Target Garuda workspace name (default: `"default"`).
- `repo_dir`: Repository root path (default: `"."`).
- `diff` / `target`: Git revision range (e.g. `"HEAD"`) or symbol/package name.

## 3. Ordered MCP Workflow
1. `garuda.talon_verify_edit` — Retrieve the exact `violations` list and `self_repair_instructions`.
2. `garuda.explain_claim` — Inspect the exact source line, resolution method (`GO_TYPES`, `AST`, `DOC_RULE`), and governing policy.
3. `garuda.talon_pre_edit` — Check the proposed replacement interface or store helper before editing.
4. Propose a minimal diff (requesting human confirmation before touching `HIGH_SEVERE` surfaces), apply the fix, and re-run `garuda.talon_verify_edit` to confirm `ALLOW`.

**CLI Fallback (when MCP stdio is not attached)**:
```bash
garuda check . --diff HEAD --policy policies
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
