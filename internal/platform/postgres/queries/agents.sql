-- name: CreateAgentAccess :exec
INSERT INTO agent_accesses (id, vault_id, created_by, name, folders, memory_folder, auth_hash, public_key, encrypted_vault_key, created_at, mode, all_folders)
VALUES (@id, @vault_id, @created_by, @name, @folders, @memory_folder, @auth_hash, @public_key, @encrypted_vault_key, @created_at, @mode, @all_folders);

-- name: GetAgentAccess :one
SELECT * FROM agent_accesses WHERE id = $1;

-- name: GetAgentAccessForUpdate :one
SELECT * FROM agent_accesses WHERE id = $1 FOR UPDATE;

-- name: ListAgentAccessesByVault :many
SELECT * FROM agent_accesses WHERE vault_id = $1 ORDER BY created_at;

-- name: CountAgentAccessesByVaultUser :one
SELECT count(*) FROM agent_accesses WHERE vault_id = $1 AND created_by = $2;

-- name: DeleteAgentAccess :execrows
DELETE FROM agent_accesses WHERE id = $1;

-- name: DeleteAgentAccessesByVaultUser :many
DELETE FROM agent_accesses WHERE vault_id = $1 AND created_by = $2 RETURNING id;

-- name: DeleteAgentAccessesByUser :many
DELETE FROM agent_accesses WHERE created_by = $1 RETURNING id;

-- name: TouchAgentAccess :exec
UPDATE agent_accesses SET last_used_at = now()
WHERE id = @id AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: UpdateAgentAccess :exec
UPDATE agent_accesses SET name = @name, mode = @mode, all_folders = @all_folders, folders = @folders,
    memory_folder = @memory_folder, changed_at = @changed_at
WHERE id = @id;

-- name: RenameAgentDevice :exec
UPDATE devices SET device_name = @device_name WHERE id = @id AND is_agent;

-- name: ListAgentChangedFiles :many
SELECT f.* FROM file_latest f
WHERE f.vault_id = @vault_id AND f.file_path > @after::text AND f.file_path !~ '(^|/)\.' AND f.file_path IN (
    SELECT s.file_path FROM file_snapshots s WHERE s.device_id = @device_id AND s.vault_id = @vault_id
    UNION
    SELECT e.file_path FROM sync_events e
    WHERE e.vault_id = @vault_id AND e.device_id = @device_id AND e.event_type = 'file_renamed'
    UNION
    SELECT d.file_path FROM file_latest d WHERE d.vault_id = @vault_id AND d.last_device_id = @device_id AND d.deleted
) AND EXISTS (SELECT 1 FROM file_snapshots x WHERE x.vault_id = f.vault_id AND x.file_path = f.file_path)
ORDER BY f.file_path
LIMIT @row_limit;

-- name: ListFileVersions :many
SELECT file_path, version, device_id, created_at, (encrypted_blob_key = '')::boolean AS purged
FROM file_snapshots
WHERE vault_id = @vault_id AND file_path = ANY(@paths::text[])
ORDER BY file_path, version;

-- name: ListRenameEvents :many
SELECT * FROM sync_events WHERE vault_id = @vault_id AND event_type = 'file_renamed' ORDER BY id;

-- name: ListLifeEvents :many
SELECT * FROM sync_events
WHERE vault_id = @vault_id AND event_type IN ('file_created', 'file_deleted') AND file_path = ANY(@paths::text[])
ORDER BY id;
