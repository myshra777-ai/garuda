-- 102: the latest `garuda check` decisions per workspace, so the dashboard can
-- show evidence coverage and the code a change can affect. One row per saved
-- diff-mode check; the decision column holds the JSON that `check --json` prints.
CREATE TABLE IF NOT EXISTS check_decisions (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL,
    workspace_id UUID NOT NULL,
    outcome      TEXT NOT NULL,
    diff_mode    TEXT NOT NULL DEFAULT '',
    coverage     TEXT NOT NULL DEFAULT '',
    decision     JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_check_decisions_workspace_created
    ON check_decisions (workspace_id, created_at DESC);
