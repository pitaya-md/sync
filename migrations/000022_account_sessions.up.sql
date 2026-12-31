CREATE TABLE account_page_links (
    code_hash TEXT PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_account_page_links_user_id ON account_page_links(user_id);
CREATE INDEX idx_account_page_links_expires_at ON account_page_links(expires_at);

CREATE TABLE account_sessions (
    token_hash TEXT PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_id UUID REFERENCES devices(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_account_sessions_user_id ON account_sessions(user_id);
CREATE INDEX idx_account_sessions_expires_at ON account_sessions(expires_at);
