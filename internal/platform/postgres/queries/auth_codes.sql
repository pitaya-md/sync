-- name: CreateAuthCode :execrows
INSERT INTO auth_codes (id, user_id, code_hash, code_challenge, redirect_uri, expires_at)
SELECT @id, u.id, @code_hash, @code_challenge, @redirect_uri, now() + make_interval(secs => @ttl_seconds::float8)
FROM users u WHERE u.id = @user_id AND u.password_hash = @password_hash
FOR SHARE;

-- name: LockActiveAuthCode :one
SELECT * FROM auth_codes WHERE code_hash = @code_hash AND used_at IS NULL AND expires_at > now() FOR UPDATE;

-- name: MarkAuthCodeUsed :execrows
UPDATE auth_codes SET used_at = now() WHERE id = @id AND used_at IS NULL;

-- name: DeleteAuthCodesByUser :exec
DELETE FROM auth_codes WHERE user_id = @user_id;

-- name: DeleteExpiredAuthCodes :execrows
DELETE FROM auth_codes WHERE expires_at < now();
