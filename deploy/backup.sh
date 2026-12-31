#!/bin/sh
# Nightly pg_dump. Keeps 14 daily and 8 weekly dumps (the Sunday ones).
# Optional upload with rclone when BACKUP_REMOTE is set (S3 or Storage Box over SFTP).
set -eu
HOUR=${BACKUP_HOUR:-3}
mkdir -p /backups/daily /backups/weekly

if [ -n "${BACKUP_REMOTE:-}" ]; then
  apk add --no-cache rclone >/dev/null
fi

prune() { # dir keep
  ls -1t "$1"/*.dump 2>/dev/null | tail -n +"$(($2 + 1))" | xargs -r rm -f
}

run_backup() {
  day=$(date -u +%F)
  file=/backups/daily/doti-$day.dump
  pg_dump --format=custom --no-owner --file="$file.tmp" && mv "$file.tmp" "$file" || return 1
  # The admin page shows this time. The API itself never sees the backups.
  psql -qc "insert into backup_runs default values" || echo "could not record the backup time" >&2
  [ "$(date -u +%u)" = 7 ] && cp "$file" /backups/weekly/
  prune /backups/daily 14
  prune /backups/weekly 8
  if [ -n "${BACKUP_REMOTE:-}" ]; then
    rclone sync /backups "$BACKUP_REMOTE" --quiet
  fi
  echo "backup ok: $file"
}

[ "${1:-}" = "now" ] && { run_backup; exit 0; }

while true; do
  # sleep until the next HOUR:00 UTC
  now=$(date -u +%s)
  next=$((now / 86400 * 86400 + HOUR * 3600))
  [ "$next" -le "$now" ] && next=$((next + 86400))
  sleep $((next - now))
  run_backup || echo "backup failed" >&2
done
