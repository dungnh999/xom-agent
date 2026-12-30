#!/usr/bin/env bash
# Recover a stopped e75cde5 app. Reuse its built image and existing named volume.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
project=${XOM_COMPOSE_PROJECT:-xom-agent-phase00}
dc() {
  docker compose -p "$project" --env-file "${XOM_COMPOSE_ENV:-/etc/xom-agent/compose.env}" \
    -f compose.yaml -f compose.vps.yaml "$@"
}
fail() { echo "$*" >&2; exit 1; }
data_volume() {
  docker inspect -f '{{range .Mounts}}{{if and (eq .Destination "/data") (eq .Type "volume") .RW}}{{.Name}}{{end}}{{end}}' "$1"
}
dc config --quiet
old=$(dc ps --all --quiet app)
[[ -n "$old" && "$old" != *$'\n'* ]] || fail "Expected exactly one existing app. Check docker compose ls -a."
[[ $(docker inspect -f '{{.State.Status}}' "$old") == exited ]] || fail "App must already be stopped."
volume=$(data_volume "$old")
[[ -n "$volume" ]] || fail "Missing writable named volume at /data."
image=$(docker inspect -f '{{.Image}}' "$old")
[[ $(docker image inspect --format '{{.Id}}' "$(docker inspect -f '{{.Config.Image}}' "$old")") == "$image" ]] || fail "App image tag changed. Check deployment first."
backup=$(mktemp -d "${XOM_BACKUP_DIR:-$HOME}/xom-agent-recovery.XXXXXXXX")
printf 'Volume: %s\nBackup: %s/data.tar\n' "$volume" "$backup"
docker cp "$old:/data/." - > "$backup/data.tar"
tar -tf "$backup/data.tar" | grep -E '^(\./)?xom-agent\.sqlite$' >/dev/null || fail "Database missing from backup."

dc create --force-recreate --no-build --pull never app
new=$(dc ps --all --quiet app)
[[ $(data_volume "$new") == "$volume" && $(docker inspect -f '{{.Image}}' "$new") == "$image" ]] || fail "Image or volume changed. App left stopped."
docker update --restart=no "$new" >/dev/null
docker start "$new" >/dev/null
for ((i=0; i<30; i++)); do
  if docker exec "$new" wget -T 2 -qO- http://127.0.0.1:8080/api/health 2>/dev/null | grep -q '"sqlite":"available"'; then
    docker update --restart=unless-stopped "$new" >/dev/null
    echo 'SQLite available. App running on the original volume.'
    dc ps app
    exit 0
  fi
  [[ $(docker inspect -f '{{.State.Running}}' "$new") == true ]] || break
  sleep 1
done
docker stop "$new" >/dev/null
fail "Health check failed. App stopped. Inspect docker logs $new and keep the backup."
