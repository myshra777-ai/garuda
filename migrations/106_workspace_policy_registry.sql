-- Workspace ownership for policies saved through the evaluator.
BEGIN;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE policies ADD COLUMN workspace_id uuid, ADD COLUMN workspace_local boolean NOT NULL DEFAULT FALSE;
ALTER TABLE policies ADD CONSTRAINT policy_workspace_owner
    FOREIGN KEY (tenant_id, workspace_id) REFERENCES workspaces(tenant_id, id);
ALTER TABLE policies ADD CONSTRAINT policy_workspace_scope CHECK (workspace_id IS NULL OR workspace_local);
ALTER TABLE policies DROP CONSTRAINT policies_tenant_statement_uniq;

WITH owner AS (
    SELECT p.id, (array_agg(DISTINCT w.id))[1] AS workspace_id, count(DISTINCT w.id) AS candidates
    FROM policies p
    LEFT JOIN policy_evaluations e ON e.policy_id = p.id AND e.tenant_id = p.tenant_id
    LEFT JOIN workspaces w ON w.id = e.workspace_id AND w.tenant_id = p.tenant_id
    WHERE p.metadata ? 'external_id' AND p.metadata ? 'then'
    GROUP BY p.id
)
UPDATE policies p
SET workspace_local = TRUE,
    workspace_id = CASE WHEN owner.candidates = 1 THEN owner.workspace_id END,
    status = CASE WHEN owner.candidates <> 1 AND p.status = 'active' THEN 'scope_unresolved' ELSE p.status END
FROM owner WHERE owner.id = p.id;

CREATE UNIQUE INDEX policies_tenant_statement_registry ON policies(tenant_id, statement) WHERE NOT workspace_local;
CREATE UNIQUE INDEX policies_workspace_statement_registry ON policies(tenant_id, workspace_id, statement)
    WHERE workspace_local AND workspace_id IS NOT NULL;
COMMIT;
