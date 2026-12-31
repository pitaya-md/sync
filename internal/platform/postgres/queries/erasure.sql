-- name: LockUserForErasure :one
SELECT * FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE;

-- name: HasOtherUsers :one
SELECT EXISTS (SELECT 1 FROM users WHERE id <> $1 AND deleted_at IS NULL);

-- name: EraseUser :exec
UPDATE users SET email = id::text || '@deleted.invalid', password_hash = '', display_name = @display_name,
    public_key = NULL, email_verified_at = NULL, avatar_key = '', locale = 'en', is_instance_admin = false,
    kdf_version = 0, kdf_salt = NULL, encrypted_private_key = NULL, recovery_wrapped_private_key = NULL,
    updated_at = now(), deleted_at = now()
WHERE id = @id;

-- name: EraseDevicesOfUser :exec
UPDATE devices SET device_name = '', device_type = '', device_token = 'deleted-' || id::text,
    last_seen_at = created_at, revoked = true
WHERE user_id = $1;

-- name: EraseCursorsOfUser :exec
DELETE FROM device_vault_cursors c USING devices d WHERE d.id = c.device_id AND d.user_id = $1;

-- name: EraseRefreshTokensOfUser :exec
WITH used AS (DELETE FROM refresh_tokens u WHERE u.user_id = $1 AND u.revoked)
UPDATE refresh_tokens t SET revoked = true WHERE t.user_id = $1 AND NOT t.revoked;

-- name: EraseUserTokensOfUser :exec
DELETE FROM user_tokens WHERE user_id = $1;

-- name: EraseAuthCodesOfUser :exec
DELETE FROM auth_codes WHERE user_id = $1;

-- name: EraseAccountSessionsOfUser :exec
DELETE FROM account_sessions WHERE user_id = $1;

-- name: EraseAccountPageLinksOfUser :exec
DELETE FROM account_page_links WHERE user_id = $1;

-- name: EraseGitHubOfUser :exec
DELETE FROM github_connections WHERE user_id = $1;

-- name: EraseSubscriptionOfUser :exec
DELETE FROM subscriptions WHERE user_id = $1;

-- name: EraseVaultKeysOfUser :exec
DELETE FROM vault_keys WHERE user_id = $1;

-- name: ErasePresenceOfUser :exec
DELETE FROM collab_presence WHERE user_id = $1;

-- name: EraseVaultInvitesOfUser :exec
DELETE FROM vault_invites WHERE inviter_id = @user_id OR lower(invitee_email) = lower(@email::text);

-- name: EraseTeamInvitesOfUser :exec
DELETE FROM team_invites WHERE inviter_id = @user_id OR lower(invitee_email) = lower(@email::text);

-- name: EraseTemplateOwner :exec
UPDATE template_shares SET owner_id = NULL WHERE owner_id = $1;

-- name: EraseGroupAuthor :exec
UPDATE vault_groups SET created_by = NULL WHERE created_by = $1;

-- name: EraseRuleAuthor :exec
UPDATE vault_path_rules SET updated_by = NULL WHERE updated_by = $1;

-- name: EraseEmailsTo :exec
DELETE FROM email_outbox WHERE lower(to_address) = lower(@email::text);
