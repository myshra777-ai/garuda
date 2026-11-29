-- 103: how completely Garuda read a workspace's rules documents (agent
-- instruction files and decision records): how many it found, how many it
-- read, and which it left out and why. Shown next to the rule results so a
-- governance result never hides that its knowledge is incomplete.
CREATE TABLE IF NOT EXISTS workspace_doc_coverage (
    workspace_id UUID PRIMARY KEY,
    tenant_id    UUID NOT NULL,
    coverage     JSONB NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
