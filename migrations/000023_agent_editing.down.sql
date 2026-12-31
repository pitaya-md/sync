ALTER TABLE agent_accesses
    DROP COLUMN IF EXISTS changed_at,
    DROP COLUMN IF EXISTS all_folders,
    DROP COLUMN IF EXISTS mode;
