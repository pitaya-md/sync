#!/bin/sh
# docker compose run --rm backup
# Writes backups/pitaya-<date>.tar with the database, the files and the secrets. The server can stay on.
set -eu
umask 077

work=/data/.backup
name=pitaya-$(date -u +%Y-%m-%d-%H%M%S).tar
target=/pitaya/backups/$name
trap 'rm -rf "$work" "$target.part"' EXIT

link_files() {
	for folder in /data/*; do
		[ -e "$folder" ] || continue
		cp -alf "$folder" "$work/files/" 2>/dev/null || true
	done
}

rm -rf "$work"
mkdir -p "$work/files" /pitaya/backups

# The files are linked before and after the dump: what a delete removes, or an upload adds, in between is in
# one of the two. The list of names comes from the same snapshot as the dump.
link_files
psql --quiet --no-psqlrc --tuples-only --set ON_ERROR_STOP=1 <<'SQL'
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT pg_export_snapshot() AS snapshot \gset
\setenv SNAPSHOT :snapshot
\copy (SELECT encrypted_blob_key FROM file_snapshots UNION SELECT blob_key FROM note_shares UNION SELECT avatar_key FROM users UNION SELECT image_key FROM teams) TO '/data/.backup/names'
\! pg_dump --format=custom --snapshot="$SNAPSHOT" --file=/data/.backup/database.dump || rm -f /data/.backup/database.dump
COMMIT;
SQL
[ -s "$work/database.dump" ] || { echo "The database was not copied. No backup was written." >&2; exit 1; }
link_files

missing=0
while read -r file; do
	case $file in "" | '\N') continue ;; esac
	[ -f "$work/files/$file" ] || missing=$((missing + 1))
done <"$work/names"
rm "$work/names"

cp /pitaya/.env /pitaya/compose.yml /pitaya/backup.sh /pitaya/restore.sh "$work/"
tar -cf "$target.part" -C "$work" .env compose.yml backup.sh restore.sh database.dump files
sync "$target.part"
mv "$target.part" "$target"
chown "$(stat -c %u:%g /pitaya/.env)" /pitaya/backups "$target"

echo "Wrote backups/$name ($(du -h "$target" | cut -f1))."
echo "It holds the secrets of this server: whoever has it can read Standard vaults. Keep it in a safe place, outside this computer."
if [ "$missing" -gt 0 ]; then
	echo "WARNING: $missing files that the database names are not in the storage folder, so they are not in the backup." >&2
	exit 1
fi
