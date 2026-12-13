-- The active graph is published only after persistence, pruning and source checks.
-- A NULL revision marks an enrolled checkout whose graph is being refreshed.
CREATE TABLE IF NOT EXISTS talon_graph_publications (
    repository_id UUID PRIMARY KEY REFERENCES repositories(id) ON DELETE CASCADE,
    tenant_id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    checkout_root TEXT NOT NULL,
    git_dir TEXT NOT NULL,
    git_common_dir TEXT NOT NULL,
    directory_identity TEXT NOT NULL,
    revision_id UUID REFERENCES decision_revisions(id) ON DELETE SET NULL,
    source_digest TEXT NOT NULL DEFAULT ''
);
