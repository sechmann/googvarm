#!/usr/bin/env bash
# Consistent online backup of the SQLite DB (safe while the app is running),
# gzip'd, with simple retention. Run via googvarm-backup.timer.
set -euo pipefail

DB="${DB:-/var/lib/googvarm/googvarm-go.db}"
DEST="${DEST:-/var/backups/googvarm}"
KEEP_DAYS="${KEEP_DAYS:-30}"

mkdir -p "$DEST"
stamp="$(date +%Y%m%d-%H%M%S)"
tmp="$DEST/.googvarm-$stamp.db"
out="$DEST/googvarm-$stamp.db.gz"

sqlite3 -readonly "$DB" ".backup '$tmp'"
# Verify before keeping it.
[ "$(sqlite3 "$tmp" 'PRAGMA integrity_check;')" = "ok" ] || { echo "integrity check failed" >&2; rm -f "$tmp" "$tmp-shm" "$tmp-wal"; exit 1; }
gzip -c "$tmp" > "$out"
rm -f "$tmp" "$tmp-shm" "$tmp-wal"

find "$DEST" -name 'googvarm-*.db.gz' -mtime +"$KEEP_DAYS" -delete
echo "backup written: $out"

# Optional offsite copy, e.g. OFFSITE_TARGET=backup-host:/srv/backups/googvarm
# (rsync over ssh; the googvarm user needs a key). A failure here fails the
# unit, so it shows up in `systemctl --failed`.
if [ -n "${OFFSITE_TARGET:-}" ]; then
  rsync -a --delete-after "$DEST"/ "$OFFSITE_TARGET"/
  echo "offsite copy done: $OFFSITE_TARGET"
fi
