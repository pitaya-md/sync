#!/bin/sh
# docker compose stop sync
# docker compose run --rm restore pitaya-<date>.tar
# docker compose up -d
# Replaces the database and the files with those of a backup in the folder backups.
set -eu
umask 077
export PGOPTIONS=--client-min-messages=warning

fail() {
	echo "$1" >&2
	exit 1
}

secret() {
	sed -n 's/^PITAYA_VAULT_KEY_SECRET=//p' "$1" | tail -n 1
}

[ $# -eq 1 ] || fail "Name a file of the folder backups: docker compose run --rm restore pitaya-<date>.tar"
backup=/pitaya/backups/$(basename "$1")
[ -f "$backup" ] || fail "There is no $(basename "$1") in the folder backups."

work=/data/.restore
old=/data/.before-restore
trap 'rm -rf "$work"' EXIT
rm -rf "$work"
mkdir "$work"
tar -xpf "$backup" -C "$work" || fail "$(basename "$1") is not complete. Nothing changed."
[ -s "$work/database.dump" ] && [ -d "$work/files" ] || fail "$(basename "$1") is not a backup of Pitaya sync. Nothing changed."
[ "$(secret "$work/.env")" = "$(secret /pitaya/.env)" ] ||
	fail "The backup has another PITAYA_VAULT_KEY_SECRET, and its Standard vaults open only with that one. Copy the value from the .env inside the backup to your .env, then run this again. Nothing changed."

sql() {
	psql --quiet --no-psqlrc --tuples-only --no-align --set ON_ERROR_STOP=1 --dbname=postgres --command="$1"
}
[ "$(sql "SELECT count(*) FROM pg_stat_activity WHERE datname = 'pitaya_sync'")" = 0 ] ||
	fail "The server is running. Stop it first: docker compose stop sync"

dropdb --if-exists pitaya_sync_restoring
createdb pitaya_sync_restoring
pg_restore --exit-on-error --no-owner --dbname=pitaya_sync_restoring "$work/database.dump" ||
	fail "The database of the backup could not be read. Nothing changed."

dropdb --if-exists pitaya_sync_before_restore
rm -rf "$old"
mkdir "$old"
sql "ALTER DATABASE pitaya_sync RENAME TO pitaya_sync_before_restore; ALTER DATABASE pitaya_sync_restoring RENAME TO pitaya_sync"
for folder in /data/*; do
	[ -e "$folder" ] || continue
	mv "$folder" "$old/"
done
for folder in "$work"/files/*; do
	[ -e "$folder" ] || continue
	mv "$folder" /data/
done
# A new volume and its files can belong to root or to another person, and the server runs as this user.
chown -R 65532:65532 /data
dropdb pitaya_sync_before_restore
rm -rf "$old"

echo "Restored $(basename "$1"). Start the server: docker compose up -d"
