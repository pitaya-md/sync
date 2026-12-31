-- name: CreateTeam :exec
INSERT INTO teams (id, name, owner_id, image_key, image_bytes, created_at, updated_at)
VALUES (@id, @name, @owner_id, @image_key, @image_bytes, @created_at, @updated_at);

-- name: GetTeam :one
SELECT * FROM teams WHERE id = $1;

-- name: UpdateTeam :execrows
UPDATE teams SET name = @name, updated_at = now() WHERE id = @id;

-- name: UpdateTeamImage :execrows
UPDATE teams SET image_key = @image_key, image_bytes = @image_bytes, updated_at = now() WHERE id = @id;

-- name: SumOwnedTeamImageBytes :one
SELECT COALESCE(SUM(image_bytes), 0)::bigint FROM teams WHERE owner_id = $1;

-- name: DeleteTeam :execrows
DELETE FROM teams WHERE id = $1;

-- name: ListTeamsForUser :many
SELECT t.*, m.role
FROM team_members m
JOIN teams t ON t.id = m.team_id
WHERE m.user_id = $1
ORDER BY m.created_at;

-- name: AddTeamMember :execrows
INSERT INTO team_members (team_id, user_id, role, created_at)
SELECT @team_id, u.id, @role, @created_at FROM users u WHERE u.id = @user_id AND u.deleted_at IS NULL
FOR KEY SHARE;

-- name: GetTeamMember :one
SELECT * FROM team_members WHERE team_id = @team_id AND user_id = @user_id;

-- name: ListTeamMembers :many
SELECT * FROM team_members WHERE team_id = $1 ORDER BY created_at;

-- name: UpdateTeamMemberRole :execrows
UPDATE team_members SET role = @role WHERE team_id = @team_id AND user_id = @user_id;

-- name: RemoveTeamMember :execrows
DELETE FROM team_members WHERE team_id = @team_id AND user_id = @user_id;

-- name: CreateTeamInvite :execrows
INSERT INTO team_invites (id, team_id, inviter_id, invitee_email, role, token_hash, accepted, expires_at, created_at)
VALUES (@id, @team_id, @inviter_id, @invitee_email, @role, NULLIF(@token_hash::text, ''), false, @expires_at, @created_at)
ON CONFLICT (id) DO NOTHING;

-- name: GetTeamInvite :one
SELECT * FROM team_invites WHERE id = $1;

-- name: GetTeamInviteByTokenHash :one
SELECT * FROM team_invites WHERE token_hash = $1;

-- name: RotateTeamInviteToken :execrows
UPDATE team_invites SET token_hash = @token_hash WHERE id = @id AND accepted = false;

-- name: ListPendingTeamInvitesByTeam :many
SELECT * FROM team_invites WHERE team_id = $1 AND accepted = false AND expires_at > now() ORDER BY created_at;

-- name: ListPendingTeamInvitesForEmail :many
SELECT i.*, t.name AS team_name, u.display_name AS inviter_name, u.email AS inviter_email
FROM team_invites i
JOIN teams t ON t.id = i.team_id
JOIN users u ON u.id = i.inviter_id
WHERE lower(i.invitee_email) = lower(@email::text) AND i.accepted = false AND i.expires_at > now()
ORDER BY i.created_at;

-- name: PendingTeamInviteExists :one
SELECT EXISTS (
    SELECT 1 FROM team_invites
    WHERE team_id = @team_id AND lower(invitee_email) = lower(@email::text) AND accepted = false AND expires_at > now()
);

-- name: AcceptTeamInvite :execrows
UPDATE team_invites SET accepted = true WHERE id = $1 AND accepted = false;

-- name: DeleteTeamInvite :execrows
DELETE FROM team_invites WHERE id = $1;

-- name: DeleteExpiredPendingTeamInvite :exec
DELETE FROM team_invites
WHERE team_id = @team_id AND lower(invitee_email) = lower(@email::text) AND accepted = false AND expires_at <= now();

-- name: DeleteExpiredTeamInvites :execrows
DELETE FROM team_invites WHERE expires_at < now() AND accepted = false;

-- name: AddTeamInviteVaults :exec
INSERT INTO team_invite_vaults (invite_id, vault_id, role)
SELECT @invite_id::uuid, unnest(@vault_ids::uuid[]), unnest(@roles::text[])::vault_role;

-- name: ListTeamInviteVaults :many
SELECT iv.invite_id, iv.vault_id, iv.role, v.name, v.encryption_mode
FROM team_invite_vaults iv
JOIN team_invites i ON i.id = iv.invite_id
JOIN vaults v ON v.id = iv.vault_id AND v.team_id = i.team_id
WHERE iv.invite_id = ANY(@invite_ids::uuid[])
ORDER BY v.name, v.id;

-- name: LockTeam :one
SELECT * FROM teams WHERE id = $1 FOR UPDATE;

-- name: TransferTeamOwner :execrows
UPDATE teams SET owner_id = @owner_id, updated_at = now() WHERE id = @id;
