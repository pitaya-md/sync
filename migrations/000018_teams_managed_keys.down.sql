CREATE TABLE vault_encryption (
    vault_id UUID PRIMARY KEY REFERENCES vaults(id) ON DELETE CASCADE,
    salt BYTEA NOT NULL,
    encrypted_vek BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

DROP INDEX IF EXISTS idx_vaults_team_id;

ALTER TABLE vaults
    DROP CONSTRAINT IF EXISTS vaults_managed_key_check,
    DROP CONSTRAINT IF EXISTS vaults_encryption_mode_check,
    DROP COLUMN IF EXISTS managed_key,
    DROP COLUMN IF EXISTS encryption_mode,
    DROP COLUMN IF EXISTS team_id;

DROP TABLE IF EXISTS team_invites;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS teams;
DROP TYPE IF EXISTS team_role;
