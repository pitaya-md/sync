-- name: CreateAccountPageLink :execrows
INSERT INTO account_page_links (code_hash, user_id, device_id, expires_at)
SELECT @code_hash, t.user_id, t.device_id, now() + make_interval(secs => @ttl_seconds::float8)
FROM refresh_tokens t
WHERE t.user_id = @user_id AND t.device_id = @device_id AND NOT t.revoked AND t.expires_at > now()
LIMIT 1
FOR SHARE;

-- name: LockAccountPageLink :one
SELECT user_id, device_id FROM account_page_links WHERE code_hash = @code_hash AND expires_at > now() FOR UPDATE;

-- name: DeleteAccountPageLink :exec
DELETE FROM account_page_links WHERE code_hash = @code_hash;

-- name: CreateAccountSessionWithPassword :execrows
INSERT INTO account_sessions (token_hash, user_id, browser, expires_at)
SELECT @token_hash, u.id, @browser, now() + make_interval(secs => @ttl_seconds::float8)
FROM users u WHERE u.id = @user_id AND u.password_hash = @password_hash
FOR SHARE;

-- name: CreateAccountSessionForDevice :exec
INSERT INTO account_sessions (token_hash, user_id, device_id, browser, expires_at)
VALUES (@token_hash, @user_id, @device_id::uuid, @browser, now() + make_interval(secs => @ttl_seconds::float8));

-- name: GetAccountSession :one
SELECT s.id, s.user_id, s.device_id, s.browser, s.created_at, s.expires_at, u.email
FROM account_sessions s
JOIN users u ON u.id = s.user_id
LEFT JOIN devices d ON d.id = s.device_id
WHERE s.token_hash = @token_hash AND s.expires_at > now() AND NOT COALESCE(d.revoked, false);

-- name: ListAccountSessions :many
SELECT s.id, s.token_hash, s.user_id, s.device_id, s.browser, s.created_at, s.expires_at, u.email
FROM account_sessions s
JOIN users u ON u.id = s.user_id
LEFT JOIN devices d ON d.id = s.device_id
WHERE s.user_id = @user_id AND s.expires_at > now() AND NOT COALESCE(d.revoked, false)
ORDER BY s.created_at DESC;

-- name: DeleteAccountSessionByID :execrows
DELETE FROM account_sessions WHERE user_id = @user_id AND id = @id;

-- name: DeleteAccountSession :exec
DELETE FROM account_sessions WHERE token_hash = @token_hash;

-- name: DeleteAccountPageLinksByUser :exec
DELETE FROM account_page_links WHERE user_id = @user_id;

-- name: DeleteAccountSessionsByUserExcept :exec
DELETE FROM account_sessions WHERE user_id = @user_id AND token_hash <> @kept_token_hash;

-- name: DeleteAccountPageLinksByDevice :exec
DELETE FROM account_page_links WHERE user_id = @user_id AND device_id = @device_id;

-- name: DeleteAccountSessionsByDevice :exec
DELETE FROM account_sessions WHERE user_id = @user_id AND device_id = @device_id::uuid;

-- name: DeleteExpiredAccountPageLinks :execrows
DELETE FROM account_page_links WHERE expires_at < now();

-- name: DeleteExpiredAccountSessions :execrows
DELETE FROM account_sessions WHERE expires_at < now();
