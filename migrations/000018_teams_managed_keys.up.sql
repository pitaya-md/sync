CREATE TYPE team_role AS ENUM ('owner', 'admin', 'member');

CREATE TABLE teams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_teams_owner_id ON teams(owner_id);

CREATE TABLE team_members (
    team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role team_role NOT NULL DEFAULT 'member',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id)
);

CREATE INDEX idx_team_members_user_id ON team_members(user_id);

CREATE TABLE team_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    team_id UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    inviter_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_email TEXT NOT NULL,
    role team_role NOT NULL DEFAULT 'member',
    token_hash TEXT,
    accepted BOOLEAN NOT NULL DEFAULT false,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_team_invites_team_id ON team_invites(team_id);
CREATE INDEX idx_team_invites_invitee_email_lower ON team_invites(lower(invitee_email));
CREATE UNIQUE INDEX idx_team_invites_pending_email ON team_invites(team_id, lower(invitee_email)) WHERE accepted = false;
CREATE UNIQUE INDEX idx_team_invites_token_hash ON team_invites(token_hash) WHERE token_hash IS NOT NULL;

ALTER TABLE vaults
    ADD COLUMN team_id UUID REFERENCES teams(id) ON DELETE SET NULL,
    ADD COLUMN encryption_mode TEXT NOT NULL DEFAULT 'e2e',
    ADD COLUMN managed_key BYTEA;

ALTER TABLE vaults
    ADD CONSTRAINT vaults_encryption_mode_check CHECK (encryption_mode IN ('e2e', 'managed')),
    ADD CONSTRAINT vaults_managed_key_check CHECK (
        (encryption_mode = 'e2e' AND managed_key IS NULL)
        OR (encryption_mode = 'managed' AND managed_key IS NOT NULL)
    );

CREATE INDEX idx_vaults_team_id ON vaults(team_id);

DROP TABLE IF EXISTS vault_encryption;
