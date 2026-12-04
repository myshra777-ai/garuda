<!-- GARUDA-TALON:START -->
# GARUDA TALON — ACTIVE ARCHITECTURAL CONTRACT

- **Workspace**: `go-validation-10` (`8f66e9ea-62c5-4cb6-9f69-377048723eaa`)
- **Graph Scale**: 2399 AST entities | 12485 verified edges
- **Build Receipt**: `lang=go platform=linux/amd64 cgo=off tags=[none] commit=5db02898f431-dirty graph_fp=ba9c34676b29`
- **Reproduce Command**: `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 garuda check --target linux/amd64 --cgo=false --commit 5db02898f431 --worktree-dirty --dirty-tree-hash 6a11b18ab249 --workspace go-validation-10`
- **Enforcement Mode**: `ACTIVE (FAIL-CLOSED)`

## 1. Mandatory Agent Execution Protocol (Non-Negotiable)

You are operating inside a **Garuda Talon Enforced Workspace**. Every code change is verified against the AST call graph, ingested Architecture Decision Records (ADRs), and declarative YAML policies before completion:

1. **BEFORE editing any file or symbol**: Call MCP tool `garuda.talon_pre_edit` with the target file or symbol name to inspect its callers, layer boundaries, and ADR rules.
2. **WHILE writing code**: Respect all `MUST` / `MUST_NOT` ADR rules and YAML architectural policies listed below.
3. **IMMEDIATELY AFTER editing any file**: Call MCP tool `garuda.talon_verify_edit` to verify 0 net-new policy & ADR violations.
4. **ON `BLOCK` VERDICT**: Follow the `self_repair_instructions` in the verdict immediately and re-run `garuda.talon_verify_edit` until `ALLOW` is returned.
5. **NO MCP TOOLS?** Run the same checks from a terminal with JSON output: see `.garuda/CLI_CONTRACT.md`.

## 2. Active Declarative Policy Guardrails

- **`[BLOCK]` AI Agent Harness: Autonomous agents must not modify cryptographic ledger or auth signing keys** (`tpl-ai-agent-safety-gate`, predicates: `claim_exists`): Autonomous agent attempted to modify a frozen SEVERE criticality security/Merkle surface.
Human architect CLI co-sign (GARUDA_MCP_APPROVER) is required.
- **`[BLOCK]` Financial Guardrail: Monetary & fee calculations must use Decimal or integer minor units, never float64** (`tpl-financial-decimal-precision`, predicates: `claim_exists`): Floating-point (float64) arithmetic detected in financial calculation path.
Use shopspring/decimal, Python decimal.Decimal, or int64 minor units (cents/paise).
- **`[BLOCK]` Financial Guardrail: Payment & billing code must not import database/sql directly** (`tpl-financial-no-direct-sql`, predicates: `claim_exists`): Direct SQL driver import in financial/payment path violates ADR-0001. Route all
monetary mutations through the audited PaymentRepository / LedgerStore interface.
- **`[BLOCK]` Zero-Trust API Guardrail: Exported handlers must enforce tenant & workspace scope** (`tpl-zero-trust-tenant-scope`, predicates: `claim_exists`): API handler bypassed tenant/workspace scope enforcement (Invariant I-11).
Call workspaceScopeFromRequest(r) before invoking store methods.
- **`[BLOCK]` Privacy Guardrail: Customer PII/PHI records must never flow into raw log sinks** (`tpl-pii-gdpr-hipaa-sink-guard`, predicates: `claim_exists`): Unredacted PII/PHI struct passed to raw logger. Route through internal/redact.SanitizePII
before emitting telemetry or logs.
- **`[REVIEW]` Reliability Guardrail: External payment & state mutations must enforce idempotency keys** (`tpl-idempotent-state-mutations`, predicates: `claim_exists`): External state mutation must verify an idempotency key via IdempotencyStore
before invoking downstream banking/payment gateways.
- **`[BLOCK]` Microservices Boundary: No cross-service internal store or table access** (`tpl-microservices-db-isolation`, predicates: `claim_exists`): Cross-service database boundary violation detected. Access foreign service state
via its public API/gRPC client rather than calling its internal Store directly.
- **`[BLOCK]` Hexagonal Architecture: Domain core must not import infrastructure adapters** (`tpl-hexagonal-ports-adapters`, predicates: `claim_exists`): Domain/Core layer imported an infrastructure adapter directly. Define an outbound Port
interface in the domain package and inject the adapter implementation from cmd/ or internal/wiring.
- **`[BLOCK]` Layered Architecture: Lower layers must never import upper layers** (`tpl-layered-no-upward-deps`, predicates: `claim_exists`): Upward dependency violation: persistence/store layer imported service/transport symbols.
Move shared DTOs or interfaces into a domain/types package.
- **`[BLOCK]` Package Hygiene: Zero circular package or module dependencies** (`tpl-no-circular-imports`, predicates: `claim_exists`): Circular dependency hazard detected between internal packages. Extract shared
value types into internal/types to keep the dependency DAG acyclic.
- **`[BLOCK]` API handlers must not bypass store layer to access database/sql directly or transitively** (`architecture-no-api-to-store-bypass`, predicates: `layer_violation`): API layer must route persistence operations through internal/store interfaces
rather than calling raw database/sql packages directly.
- **`[REVIEW]` Exported payment handlers must have runtime evidence** (`require-runtime-evidence-for-exported`, predicates: `verification_missing`): Exported handler has no runtime evidence. Requires SRE review
before merge. Add a smoke test or confirm the handler is exercised.
- **`[WARN]` Exported functions should have runtime evidence** (`warn-missing-runtime`, predicates: `verification_missing`): Exported functions should have runtime evidence

## 3. Ingested ADR & Documentation Claims (`document_claims`)

- **`[MUST_NOT]`** `HandleDashboard` **MUST_NOT CALLS** `DirectBankAPI` *(source: ADR-0004: Zero-Trust Agent Execution & Pre-Edit Gate, current status: UNVERIFIED)*
- **`[MUST_NOT]`** `RefundHandler` **MUST_NOT CALLS** `DirectBankAPI` *(source: ADR 0001: Payment Refund Processing, current status: UNVERIFIED)*
- **`[MUST]`** `AppendLeafAndSealTx` **MUST CALLS** `IdempotencyKey` *(source: ADR-0004: Zero-Trust Agent Execution & Pre-Edit Gate, current status: UNVERIFIED)*
- **`[MUST]`** `Autonomous agents editing this workspace` **MUST bound** `to the indexed AST` *(source: ADR-0004: Zero-Trust Agent Execution & Pre-Edit Gate, current status: UNVERIFIED)*
- **`[MUST]`** `RefundHandler` **MUST IDEMPOTENT** `IdempotencyKey` *(source: ADR 0001: Payment Refund Processing, current status: UNVERIFIED)*
- **`[MUST]`** `RefundHandler` **MUST CALLS** `IdempotencyStore` *(source: ADR 0001: Payment Refund Processing, current status: UNVERIFIED)*
- **`[MUST]`** `RunGuard` **MUST CALLS** `CompileContract` *(source: ADR-0004: Zero-Trust Agent Execution & Pre-Edit Gate, current status: SUPPORTED)*

## 4. High-Blast-Radius Architectural Hubs

- **`github.com/myshra777-ai/garuda/internal/store.PostgresStore`** (struct, 83 inbound edges) — `internal/store/postgres.go`
- **`github.com/myshra777-ai/garuda/cmd/garuda-mcp.safePool`** (method, 65 inbound edges) — `cmd/garuda-mcp/tools_common.go`
- **`github.com/myshra777-ai/garuda/internal/store.Pool`** (method, 56 inbound edges) — `internal/store/postgres.go`
- **`github.com/myshra777-ai/garuda/cmd/garuda-mcp.resolveTenantAndWorkspace`** (method, 54 inbound edges) — `cmd/garuda-mcp/tools_governance.go`
- **`github.com/myshra777-ai/garuda/cmd/garuda-mcp.resolveMCPWorkspaceName`** (method, 42 inbound edges) — `cmd/garuda-mcp/tools_audit.go`
- **`github.com/myshra777-ai/garuda/internal/types.Decision`** (struct, 32 inbound edges) — `internal/types/types.go`
- **`github.com/myshra777-ai/garuda/internal/api.RespondWithError`** (method, 32 inbound edges) — `internal/api/error.go`
- **`github.com/myshra777-ai/garuda/internal/api.applySecurityHeaders`** (function, 27 inbound edges) — `internal/api/dashboard_handlers.go`
- **`github.com/myshra777-ai/garuda/internal/analyzer.Result`** (struct, 26 inbound edges) — `internal/analyzer/model.go`
- **`github.com/myshra777-ai/garuda/internal/api.workspaceScopeFromRequest`** (function, 26 inbound edges) — `internal/api/workspace_scope.go`

<!-- GARUDA-TALON:END -->

















































































