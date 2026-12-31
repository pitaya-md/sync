ALTER TABLE devices ADD COLUMN is_agent BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE agent_accesses (
    id UUID PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    vault_id UUID NOT NULL REFERENCES vaults(id) ON DELETE CASCADE,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    folders TEXT[] NOT NULL,
    memory_folder TEXT NOT NULL,
    auth_hash BYTEA NOT NULL,
    public_key BYTEA NOT NULL,
    encrypted_vault_key BYTEA NOT NULL,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_agent_accesses_vault_user ON agent_accesses(vault_id, created_by);
