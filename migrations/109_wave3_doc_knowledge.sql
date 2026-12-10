-- 109: Wave 3 local documentation intelligence
-- Persists non-normative repository-local structural documentation knowledge
-- strictly scoped by (tenant_id, workspace_id), distinct from normative document_claims.

CREATE TABLE IF NOT EXISTS document_knowledge (
    id              UUID PRIMARY KEY,
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    workspace_id    UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_path   TEXT NOT NULL,
    document_title  TEXT NOT NULL,
    doc_format      TEXT NOT NULL DEFAULT 'markdown',
    section_heading TEXT NOT NULL DEFAULT 'Preamble',
    fact_kind       TEXT NOT NULL,
    subject         TEXT NOT NULL,
    summary         TEXT NOT NULL,
    code_refs       JSONB NOT NULL DEFAULT '[]'::jsonb,
    line_start      INT NOT NULL DEFAULT 1,
    line_end        INT NOT NULL DEFAULT 1,
    normative       BOOLEAN NOT NULL DEFAULT FALSE,
    repo_revision   TEXT NOT NULL DEFAULT '',
    content_sha256  TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, workspace_id, document_path, section_heading, fact_kind, subject, line_start)
);

CREATE INDEX IF NOT EXISTS idx_doc_knowledge_ws ON document_knowledge (tenant_id, workspace_id, document_path);
