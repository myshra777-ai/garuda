-- Copyright 2026 Rohit Mishra
-- SPDX-License-Identifier: Apache-2.0
--
-- Migration 105: Phase P11 Change History cursors & written-rule violation trends.
-- Stores bounded incremental git-history watermarks and chronological rule
-- violation observations so Garuda can report when each written rule was first
-- broken and its trend since without storing author PII by default.

CREATE TABLE IF NOT EXISTS workspace_history_cursors (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL,
    workspace_id       UUID NOT NULL,
    repo_path          TEXT NOT NULL,
    last_commit_sha    TEXT NOT NULL DEFAULT '',
    window_limit       INT  NOT NULL DEFAULT 200,
    commits_scanned    INT  NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, workspace_id, repo_path)
);

CREATE INDEX IF NOT EXISTS idx_workspace_history_cursors_scope
    ON workspace_history_cursors (tenant_id, workspace_id);

CREATE TABLE IF NOT EXISTS rule_violation_history (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL,
    workspace_id       UUID NOT NULL,
    rule_id            TEXT NOT NULL,
    rule_title         TEXT NOT NULL DEFAULT '',
    commit_sha         TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'UNVERIFIED',
    violation_count    INT  NOT NULL DEFAULT 0,
    recorded_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_rule_violation_history_scope_rule
    ON rule_violation_history (tenant_id, workspace_id, rule_id, recorded_at DESC);
