ALTER TABLE users ADD COLUMN IF NOT EXISTS public_key BYTEA;
ALTER TABLE users ADD COLUMN IF NOT EXISTS encrypted_private_key BYTEA;
ALTER TABLE users ADD COLUMN IF NOT EXISTS recovery_wrapped_private_key BYTEA;

ALTER TABLE vault_invites ADD COLUMN IF NOT EXISTS encrypted_vault_key BYTEA;

CREATE TABLE IF NOT EXISTS vault_keys (
    vault_id UUID NOT NULL REFERENCES vaults(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    encrypted_key BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (vault_id, user_id)
);
