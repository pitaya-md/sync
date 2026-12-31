ALTER TABLE teams
    DROP COLUMN IF EXISTS image_bytes,
    DROP COLUMN IF EXISTS image_key;
