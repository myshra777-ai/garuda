-- 104: index every column that references entities(id), so deleting
-- entities does not scan whole tables. Re-indexing now removes symbols the
-- latest analysis no longer finds; each deleted entity makes PostgreSQL
-- check every table that references it (ON DELETE CASCADE / SET NULL), and
-- an unindexed referencing column turns that into a sequential scan per
-- row. Pruning a long-lived workspace timed out without these indexes.
-- Columns that do not exist in this database are skipped.
DO $$
DECLARE
    c record;
BEGIN
    FOR c IN
        SELECT * FROM (VALUES
            ('claims', 'from_entity_id'),
            ('claims', 'to_entity_id'),
            ('claims', 'subject_entity_id'),
            ('claims', 'object_entity_id'),
            ('cross_repo_edges', 'from_entity_id'),
            ('cross_repo_edges', 'to_entity_id'),
            ('runtime_observations', 'source_entity_id'),
            ('runtime_observations', 'target_entity_id'),
            ('runtime_observations', 'entity_id'),
            ('runtime_edges', 'source_entity_id'),
            ('runtime_edges', 'target_entity_id'),
            ('claim_verifications', 'source_entity_id'),
            ('claim_verifications', 'target_entity_id'),
            ('document_claims', 'matched_entity_id'),
            ('contradictions', 'source_entity_id')
        ) AS t(tbl, col)
    LOOP
        IF EXISTS (
            SELECT 1 FROM information_schema.columns
             WHERE table_schema = 'public' AND table_name = c.tbl AND column_name = c.col
        ) THEN
            EXECUTE format('CREATE INDEX IF NOT EXISTS %I ON %I (%I)',
                           'idx_' || c.tbl || '_' || c.col || '_fk', c.tbl, c.col);
        END IF;
    END LOOP;
END $$;
