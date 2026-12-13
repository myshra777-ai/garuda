-- Repository-scoped document versions. Existing rows remain unresolved.
CREATE UNIQUE INDEX IF NOT EXISTS repositories_document_scope
    ON repositories (tenant_id, workspace_id, id);

CREATE TABLE IF NOT EXISTS governance_document_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    workspace_id UUID NOT NULL,
    repository_id UUID NOT NULL,
    document_path TEXT NOT NULL CHECK (document_path <> '' AND document_path !~ '(^/|(^|/)\.\.(/|$))'),
    source_revision TEXT NOT NULL,
    content_sha256 TEXT NOT NULL CHECK (content_sha256 ~ '^[0-9a-f]{64}$'),
    extractor_version TEXT NOT NULL,
    extracted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    superseded_at TIMESTAMPTZ,
    archived_claims JSONB,
    archived_facts JSONB,
    unresolved_prior_facts JSONB,
    FOREIGN KEY (tenant_id, workspace_id, repository_id)
        REFERENCES repositories (tenant_id, workspace_id, id) ON DELETE CASCADE,
    UNIQUE (tenant_id, workspace_id, document_path, id)
);

CREATE UNIQUE INDEX IF NOT EXISTS governance_document_current
    ON governance_document_versions (tenant_id, workspace_id, repository_id, document_path)
    WHERE superseded_at IS NULL;

ALTER TABLE document_claims ADD COLUMN IF NOT EXISTS document_version_id UUID;
ALTER TABLE document_claims ADD COLUMN IF NOT EXISTS verification_graph_revision UUID;
ALTER TABLE document_knowledge ADD COLUMN IF NOT EXISTS document_version_id UUID;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='document_claims_repository_version' AND conrelid='document_claims'::regclass) THEN
        ALTER TABLE document_claims ADD CONSTRAINT document_claims_repository_version
            FOREIGN KEY (tenant_id, workspace_id, document_path, document_version_id)
            REFERENCES governance_document_versions (tenant_id, workspace_id, document_path, id)
            ON DELETE CASCADE;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname='document_knowledge_repository_version' AND conrelid='document_knowledge'::regclass) THEN
        ALTER TABLE document_knowledge ADD CONSTRAINT document_knowledge_repository_version
            FOREIGN KEY (tenant_id, workspace_id, document_path, document_version_id)
            REFERENCES governance_document_versions (tenant_id, workspace_id, document_path, id)
            ON DELETE CASCADE;
    END IF;
END $$;
