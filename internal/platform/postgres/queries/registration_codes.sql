-- name: ReserveRegistrationCode :execrows
INSERT INTO registration_codes (email_hash, code_hash, next_send_at, expires_at)
VALUES (@email_hash, @code_hash, now() + make_interval(secs => @wait_seconds::float8), now() + make_interval(secs => @ttl_seconds::float8))
ON CONFLICT (email_hash) DO UPDATE SET
    code_hash = excluded.code_hash,
    attempts = 0,
    sends = CASE WHEN registration_codes.window_started_at <= now() - make_interval(secs => @window_seconds::float8) THEN 1 ELSE registration_codes.sends + 1 END,
    window_started_at = CASE WHEN registration_codes.window_started_at <= now() - make_interval(secs => @window_seconds::float8) THEN now() ELSE registration_codes.window_started_at END,
    next_send_at = excluded.next_send_at,
    expires_at = excluded.expires_at
WHERE registration_codes.next_send_at <= now()
  AND (registration_codes.sends < @max_sends::int OR registration_codes.window_started_at <= now() - make_interval(secs => @window_seconds::float8));

-- name: GetRegistrationCodeWait :one
SELECT sends,
    EXTRACT(EPOCH FROM next_send_at - now())::float8 AS next_send_seconds,
    (EXTRACT(EPOCH FROM window_started_at - now()) + @window_seconds::float8)::float8 AS window_seconds
FROM registration_codes WHERE email_hash = @email_hash;

-- name: ReleaseRegistrationCode :exec
UPDATE registration_codes SET sends = sends - 1, next_send_at = now()
WHERE email_hash = @email_hash AND code_hash = @code_hash AND sends > 0;

-- name: LockActiveRegistrationCode :one
SELECT code_hash, attempts FROM registration_codes
WHERE email_hash = @email_hash AND expires_at > now() FOR UPDATE;

-- name: CountRegistrationCodeAttempt :exec
UPDATE registration_codes SET attempts = attempts + 1 WHERE email_hash = @email_hash;

-- name: SpendRegistrationCode :execrows
DELETE FROM registration_codes WHERE email_hash = @email_hash AND code_hash = @code_hash;

-- name: DeleteExpiredRegistrationCodes :execrows
DELETE FROM registration_codes
WHERE window_started_at <= now() - make_interval(secs => @window_seconds::float8) AND expires_at <= now();
