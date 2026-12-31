CREATE TABLE github_connections (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    github_id BIGINT NOT NULL UNIQUE,
    login TEXT NOT NULL,
    connected_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_github_connections_login ON github_connections(lower(login), connected_at DESC);

CREATE TABLE public_profiles (
    user_id UUID PRIMARY KEY REFERENCES github_connections(user_id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    bio TEXT NOT NULL DEFAULT '',
    site TEXT NOT NULL DEFAULT ''
);
