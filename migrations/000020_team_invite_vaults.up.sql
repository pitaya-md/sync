CREATE TABLE team_invite_vaults (
    invite_id UUID NOT NULL REFERENCES team_invites(id) ON DELETE CASCADE,
    vault_id UUID NOT NULL REFERENCES vaults(id) ON DELETE CASCADE,
    role vault_role NOT NULL,
    PRIMARY KEY (invite_id, vault_id)
);

CREATE INDEX idx_team_invite_vaults_vault_id ON team_invite_vaults(vault_id);
