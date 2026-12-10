-- 108: Wave 2 extraction correctness — distinguish type-only import claims from
-- runtime dependencies while allowing explicit PYTHON_IMPORTLIB,
-- PYTHON_TYPE_CHECKING, and TS_TYPE_ONLY resolution methods.
DO $$
BEGIN
    IF to_regclass('public.claims') IS NOT NULL THEN
        ALTER TABLE claims ADD COLUMN IF NOT EXISTS is_type_only BOOLEAN NOT NULL DEFAULT FALSE;
        ALTER TABLE claims DROP CONSTRAINT IF EXISTS claims_resolution_method_check;
        ALTER TABLE claims ADD CONSTRAINT claims_resolution_method_check
            CHECK (resolution_method IN (
                'GO_TYPES',
                'IMPORT_RESOLUTION',
                'AST_EXACT',
                'HEURISTIC',
                'GRAPH_DERIVED',
                'PYTHON_IMPORT',
                'PYTHON_IMPORTLIB',
                'PYTHON_TYPE_CHECKING',
                'TS_IMPORT',
                'TS_TYPE_ONLY',
                'JAVA_IMPORT',
                'JVM_IMPORT'
            ));
    END IF;
END $$;
