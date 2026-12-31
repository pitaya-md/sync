-- name: UpsertFileLatest :exec
INSERT INTO file_latest (vault_id, file_path, current_version, latest_snapshot_version, checksum, size_bytes, content_type,
    deleted, last_modified_by, last_device_id, created_by, deltas_since_snapshot, delta_bytes_since_snapshot, updated_at, created_at)
VALUES (@vault_id, @file_path, @current_version, @latest_snapshot_version, @checksum, @size_bytes, @content_type,
    @deleted, @last_modified_by, @last_device_id, @created_by, @deltas_since_snapshot, @delta_bytes_since_snapshot, @updated_at, @created_at)
ON CONFLICT (vault_id, file_path) DO UPDATE SET
    current_version = EXCLUDED.current_version,
    latest_snapshot_version = EXCLUDED.latest_snapshot_version,
    checksum = EXCLUDED.checksum,
    size_bytes = EXCLUDED.size_bytes,
    content_type = EXCLUDED.content_type,
    deleted = EXCLUDED.deleted,
    last_modified_by = EXCLUDED.last_modified_by,
    last_device_id = EXCLUDED.last_device_id,
    created_by = EXCLUDED.created_by,
    deltas_since_snapshot = EXCLUDED.deltas_since_snapshot,
    delta_bytes_since_snapshot = EXCLUDED.delta_bytes_since_snapshot,
    updated_at = EXCLUDED.updated_at;

-- name: GetFileLatest :one
SELECT * FROM file_latest WHERE vault_id = @vault_id AND file_path = @file_path;

-- name: GetFileLatestForUpdate :one
SELECT * FROM file_latest WHERE vault_id = @vault_id AND file_path = @file_path FOR UPDATE;

-- name: ListFileLatestByPaths :many
SELECT * FROM file_latest WHERE vault_id = @vault_id AND file_path = ANY(@paths::text[]);

-- name: ListFiles :many
SELECT * FROM file_latest
WHERE vault_id = @vault_id
  AND (@include_deleted::bool OR deleted = false)
  AND file_path > @after_path::text
  AND (@all_paths::bool OR file_path = ANY(@exact_paths::text[]) OR file_path LIKE ANY(@path_patterns::text[]))
ORDER BY file_path
LIMIT @row_limit;

-- name: SummarizeVaultFiles :many
SELECT vault_id,
    (count(*) FILTER (WHERE NOT deleted AND lower(file_path) LIKE '%.md' AND file_path NOT LIKE '.pitaya/%'))::bigint AS note_count,
    (count(*) FILTER (WHERE NOT deleted))::bigint AS file_count,
    (COALESCE(sum(size_bytes) FILTER (WHERE NOT deleted), 0))::bigint AS content_bytes,
    max(updated_at)::timestamptz AS last_change_at
FROM file_latest
WHERE vault_id = ANY(@vault_ids::uuid[])
GROUP BY vault_id;

-- name: DeleteFileLatest :execrows
DELETE FROM file_latest WHERE vault_id = @vault_id AND file_path = @file_path;

-- name: CreateSnapshot :exec
INSERT INTO file_snapshots (id, vault_id, file_path, version, encrypted_blob_key, size_bytes, checksum, created_by, device_id, created_at)
VALUES (@id, @vault_id, @file_path, @version, @encrypted_blob_key, @size_bytes, @checksum, @created_by, @device_id, @created_at);

-- name: GetSnapshot :one
SELECT * FROM file_snapshots WHERE id = $1;

-- name: GetLatestSnapshot :one
SELECT * FROM file_snapshots WHERE vault_id = @vault_id AND file_path = @file_path ORDER BY version DESC LIMIT 1;

-- name: GetSnapshotAtOrBefore :one
SELECT * FROM file_snapshots WHERE vault_id = @vault_id AND file_path = @file_path AND version <= @version
ORDER BY version DESC LIMIT 1;

-- name: GetSnapshotByVersion :one
SELECT * FROM file_snapshots WHERE vault_id = @vault_id AND file_path = @file_path AND version = @version;

-- name: ListSnapshotsByPath :many
SELECT * FROM file_snapshots WHERE vault_id = @vault_id AND file_path = @file_path ORDER BY version;

-- name: ListLatestSnapshotsByPaths :many
SELECT DISTINCT ON (file_path) * FROM file_snapshots
WHERE vault_id = @vault_id AND file_path = ANY(@paths::text[])
ORDER BY file_path, version DESC;

-- name: ListSnapshotsAtOrBefore :many
SELECT (wanted.idx - 1)::int AS request_index, s.id, s.vault_id, s.file_path, s.version, s.encrypted_blob_key,
    s.size_bytes, s.checksum, s.created_by, s.device_id, s.created_at
FROM unnest(@paths::text[]) WITH ORDINALITY AS wanted(file_path, idx)
JOIN LATERAL (
    SELECT * FROM file_snapshots fs
    WHERE fs.vault_id = @vault_id AND fs.file_path = wanted.file_path
      AND fs.version <= (@versions::int[])[wanted.idx]
    ORDER BY fs.version DESC LIMIT 1
) s ON true;

-- name: ListSnapshotsByIDs :many
SELECT * FROM file_snapshots WHERE vault_id = @vault_id AND id = ANY(@ids::uuid[]);

-- name: ListHistory :many
SELECT * FROM (
    SELECT s.id, s.vault_id, s.file_path, s.version, s.encrypted_blob_key, s.size_bytes, s.checksum,
        s.created_by, s.device_id, s.created_at,
        coalesce(u.display_name, '')::text AS author_name,
        coalesce(u.avatar_key, '')::text AS author_avatar_key,
        coalesce(d.device_name, '')::text AS device_name,
        (u.deleted_at IS NOT NULL)::boolean AS author_deleted
    FROM file_snapshots s
    LEFT JOIN users u ON u.id = s.created_by
    LEFT JOIN devices d ON d.id = s.device_id
    WHERE s.vault_id = @vault_id AND s.file_path = @file_path
    ORDER BY s.version DESC
    LIMIT @row_limit
) h ORDER BY h.version;

-- name: DeleteOlderSnapshots :many
DELETE FROM file_snapshots AS target
WHERE target.vault_id = @vault_id AND target.file_path = @file_path AND target.id NOT IN (
    SELECT kept.id FROM file_snapshots AS kept WHERE kept.vault_id = @vault_id AND kept.file_path = @file_path
    ORDER BY kept.version DESC LIMIT @keep_count
) AND target.id NOT IN (
    SELECT person.id FROM file_snapshots AS person JOIN devices AS d ON d.id = person.device_id
    WHERE person.vault_id = @vault_id AND person.file_path = @file_path AND NOT d.is_agent
      AND person.encrypted_blob_key <> ''
    ORDER BY person.version DESC LIMIT 1
)
RETURNING target.*;

-- name: CaseVariantExists :one
SELECT EXISTS (
    SELECT 1 FROM file_latest f
    WHERE f.vault_id = @vault_id AND NOT f.deleted AND f.file_path <> @exclude::text AND (
        (lower(f.file_path) = lower(@file_path::text) AND f.file_path <> @file_path::text)
        OR EXISTS (
            SELECT 1 FROM unnest(@folders::text[]) AS folder
            WHERE lower(left(f.file_path, length(folder))) = lower(folder) AND left(f.file_path, length(folder)) <> folder
        )
    )
);

-- name: DeleteSnapshotsByPath :many
DELETE FROM file_snapshots WHERE vault_id = @vault_id AND file_path = @file_path RETURNING *;

-- name: MoveSnapshots :exec
UPDATE file_snapshots SET file_path = @new_path WHERE vault_id = @vault_id AND file_path = @old_path;

-- name: ListBlobKeysByVault :many
SELECT encrypted_blob_key FROM file_snapshots WHERE vault_id = $1 AND encrypted_blob_key <> '';

-- name: GetHistoryUsage :one
WITH old_versions AS (
    SELECT s.size_bytes
    FROM file_latest l
    JOIN LATERAL (
        SELECT max(k.version) AS version FROM file_snapshots k
        WHERE k.vault_id = l.vault_id AND k.file_path = l.file_path AND k.created_at <= sqlc.arg(before)::timestamptz
          AND (l.latest_snapshot_version = 0 OR k.version <= l.latest_snapshot_version)
    ) kept ON true
    JOIN file_snapshots s ON s.vault_id = l.vault_id AND s.file_path = l.file_path
    WHERE l.vault_id = @vault_id AND NOT l.deleted AND s.version < kept.version AND s.encrypted_blob_key <> ''
), deleted_content AS (
    SELECT c.file_path, c.size_bytes
    FROM file_latest l
    JOIN LATERAL (
        SELECT s.file_path, s.size_bytes FROM file_snapshots s
        WHERE s.vault_id = l.vault_id AND s.file_path = l.file_path AND s.encrypted_blob_key <> ''
        UNION ALL
        SELECT d.file_path, d.size_bytes FROM file_deltas d
        WHERE d.vault_id = l.vault_id AND d.file_path = l.file_path
        UNION ALL
        SELECT c.file_path, 0 FROM collab_documents c
        WHERE c.vault_id = l.vault_id AND c.file_path = l.file_path AND c.updated_at <= sqlc.arg(before)::timestamptz
    ) c ON true
    WHERE l.vault_id = @vault_id AND l.deleted AND l.updated_at <= sqlc.arg(before)::timestamptz
)
SELECT
    (SELECT count(*) FROM old_versions)::bigint AS old_version_count,
    (SELECT coalesce(sum(size_bytes), 0) FROM old_versions)::bigint AS old_version_bytes,
    (SELECT count(DISTINCT file_path) FROM deleted_content)::bigint AS deleted_file_count,
    (SELECT coalesce(sum(size_bytes), 0) FROM deleted_content)::bigint AS deleted_file_bytes;

-- name: LockPurgeablePaths :many
SELECT l.file_path FROM file_latest l
WHERE l.vault_id = @vault_id AND (
    (l.deleted AND l.updated_at <= sqlc.arg(before)::timestamptz AND (
        EXISTS (SELECT 1 FROM file_snapshots s WHERE s.vault_id = l.vault_id AND s.file_path = l.file_path AND s.encrypted_blob_key <> '')
        OR EXISTS (SELECT 1 FROM file_deltas d WHERE d.vault_id = l.vault_id AND d.file_path = l.file_path)
        OR EXISTS (SELECT 1 FROM collab_documents c WHERE c.vault_id = l.vault_id AND c.file_path = l.file_path AND c.updated_at <= sqlc.arg(before)::timestamptz)
    ))
    OR (NOT l.deleted AND EXISTS (
        SELECT 1 FROM file_snapshots s
        WHERE s.vault_id = l.vault_id AND s.file_path = l.file_path AND s.encrypted_blob_key <> '' AND s.version < (
            SELECT max(k.version) FROM file_snapshots k
            WHERE k.vault_id = l.vault_id AND k.file_path = l.file_path AND k.created_at <= sqlc.arg(before)::timestamptz
              AND (l.latest_snapshot_version = 0 OR k.version <= l.latest_snapshot_version)
        )
    ))
)
ORDER BY l.file_path
LIMIT @row_limit
FOR UPDATE OF l;

-- name: PurgeSnapshotContents :many
WITH target AS (
    SELECT s.id, s.encrypted_blob_key, s.size_bytes
    FROM file_latest l
    JOIN LATERAL (
        SELECT max(k.version) AS version FROM file_snapshots k
        WHERE k.vault_id = l.vault_id AND k.file_path = l.file_path AND k.created_at <= sqlc.arg(before)::timestamptz
          AND (l.latest_snapshot_version = 0 OR k.version <= l.latest_snapshot_version)
    ) kept ON true
    JOIN file_snapshots s ON s.vault_id = l.vault_id AND s.file_path = l.file_path
    WHERE l.vault_id = @vault_id AND l.file_path = ANY(@paths::text[]) AND s.encrypted_blob_key <> ''
      AND CASE WHEN l.deleted THEN l.updated_at <= sqlc.arg(before)::timestamptz ELSE s.version < kept.version END
)
UPDATE file_snapshots s SET encrypted_blob_key = '', size_bytes = 0
FROM target WHERE s.id = target.id
RETURNING target.encrypted_blob_key AS blob_key, target.size_bytes AS freed_bytes;

-- name: PurgeDeletedDeltas :one
WITH purged AS (
    DELETE FROM file_deltas d USING file_latest l
    WHERE l.vault_id = @vault_id AND l.file_path = ANY(@paths::text[]) AND l.deleted AND l.updated_at <= sqlc.arg(before)::timestamptz
      AND d.vault_id = l.vault_id AND d.file_path = l.file_path
    RETURNING d.size_bytes
)
SELECT coalesce(sum(size_bytes), 0)::bigint FROM purged;

-- name: PurgeDeletedCollab :exec
WITH purged AS (
    DELETE FROM collab_documents c USING file_latest l
    WHERE l.vault_id = @vault_id AND l.file_path = ANY(@paths::text[]) AND l.deleted AND l.updated_at <= sqlc.arg(before)::timestamptz
      AND c.vault_id = l.vault_id AND c.file_path = l.file_path AND c.updated_at <= sqlc.arg(before)::timestamptz
    RETURNING c.vault_id, c.file_path
)
DELETE FROM collab_updates u USING purged WHERE u.vault_id = purged.vault_id AND u.file_path = purged.file_path;

-- name: MarkDeletedFilesPurged :exec
UPDATE file_latest SET latest_snapshot_version = 0, deltas_since_snapshot = 0, delta_bytes_since_snapshot = 0
WHERE vault_id = @vault_id AND file_path = ANY(@paths::text[]) AND deleted AND updated_at <= sqlc.arg(before)::timestamptz;

-- name: CreateDelta :exec
INSERT INTO file_deltas (id, vault_id, file_path, base_version, target_version, encrypted_delta, size_bytes, created_by, device_id, created_at)
VALUES (@id, @vault_id, @file_path, @base_version, @target_version, @encrypted_delta, @size_bytes, @created_by, @device_id, @created_at);

-- name: ListDeltas :many
SELECT * FROM file_deltas
WHERE vault_id = @vault_id AND file_path = @file_path AND base_version >= @since_version
ORDER BY base_version
LIMIT @row_limit;

-- name: DeleteDeltasBefore :one
WITH deleted AS (
    DELETE FROM file_deltas
    WHERE vault_id = @vault_id AND file_path = @file_path AND target_version < @before_version
    RETURNING size_bytes
)
SELECT coalesce(sum(size_bytes), 0)::bigint FROM deleted;

-- name: MoveDeltas :exec
UPDATE file_deltas SET file_path = @new_path WHERE vault_id = @vault_id AND file_path = @old_path;

-- name: CreateSyncEvent :one
INSERT INTO sync_events (vault_id, event_type, file_path, version, actor_id, device_id, metadata, created_at)
VALUES (@vault_id, @event_type, @file_path, @version, @actor_id, @device_id, @metadata, @created_at)
RETURNING id;

-- name: GetSyncEvent :one
SELECT * FROM sync_events WHERE id = $1;

-- name: ListSyncEvents :many
SELECT * FROM sync_events
WHERE vault_id = @vault_id AND id > @since_id
  AND (@all_paths::bool
       OR file_path = ANY(@exact_paths::text[]) OR file_path LIKE ANY(@path_patterns::text[])
       OR coalesce(metadata->>'old_path', '') = ANY(@exact_paths::text[])
       OR coalesce(metadata->>'old_path', '') LIKE ANY(@path_patterns::text[]))
ORDER BY id
LIMIT @row_limit;

-- name: LatestSyncEventID :one
SELECT coalesce(max(id), 0)::bigint FROM sync_events WHERE vault_id = $1;

-- name: DeleteSyncEventsBefore :one
WITH deleted AS (
    DELETE FROM sync_events WHERE id IN (
        SELECT e.id FROM sync_events e WHERE e.created_at < sqlc.arg(before)::timestamptz ORDER BY e.created_at LIMIT sqlc.arg(row_limit)
    )
    RETURNING id
)
SELECT count(*)::bigint AS deleted, coalesce(max(id), 0)::bigint AS max_id FROM deleted;

-- name: AdvanceSyncEventWatermark :exec
INSERT INTO sync_event_watermark (id, pruned_through) VALUES (1, @pruned_through)
ON CONFLICT (id) DO UPDATE SET pruned_through = GREATEST(sync_event_watermark.pruned_through, EXCLUDED.pruned_through);

-- name: GetSyncEventWatermark :one
SELECT coalesce((SELECT w.pruned_through FROM sync_event_watermark w WHERE w.id = 1), 0)::bigint;

-- name: ListSyncEventsAfter :many
SELECT * FROM sync_events WHERE id > @after_id ORDER BY id LIMIT @row_limit;
