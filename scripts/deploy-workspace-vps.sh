#!/usr/bin/env bash
# Upgrade an existing Ubuntu VPS installation after the Owner drains the queue.
set -euo pipefail
umask 077
cd /opt/xom-agent
project=${XOM_COMPOSE_PROJECT:-xom-agent-phase00}
dc() {
  docker compose -p "$project" --env-file /etc/xom-agent/compose.env \
    -f compose.yaml -f compose.vps.yaml "$@"
}
phase() { dc run --rm --no-deps -T app phase00 "$@"; }

git log -1 --format='Deploy %h %s'
docker compose -f compose.yaml config --quiet
dc config --quiet
container=$(dc ps --all --quiet app)
if [[ -z "$container" || "$container" == *$'\n'* ]]; then
  echo "Expected one existing app container for $project. Check docker compose ls -a." >&2
  exit 1
fi
sudo -v
dc build app
docker info --format '{{json .SecurityOptions}}' | grep -q 'apparmor'
docker info --format '{{json .SecurityOptions}}' | grep -q 'seccomp'
docker build --platform linux/amd64 -f runtime/project/Dockerfile -t xom-project:local .
python3 scripts/tests/project-runner.py --preflight
backup=$(mktemp -d "$HOME/xom-agent-pre-v13.XXXXXXXX")
printf 'Backup: %s/data.tar\n' "$backup"
dc stop app
docker cp "$container:/data/." - > "$backup/data.tar"
tar -tf "$backup/data.tar" | grep -E '(^|/)xom-agent\.sqlite$' >/dev/null

sudo systemctl stop xom-agent-worker@01.socket xom-agent-worker@02.socket
sudo systemctl stop xom-agent-worker@01.service xom-agent-worker@02.service
sudo bash scripts/setup-vps.sh
sudo install -m 0755 runtime/project/run.sh /usr/local/libexec/xom-agent/run-project.sh
sudo install -m 0644 runtime/systemd/xom-project.socket runtime/systemd/xom-project@.service /etc/systemd/system/
sudo systemd-analyze verify /etc/systemd/system/xom-project.socket /etc/systemd/system/xom-project@.service
sudo systemctl daemon-reload
sudo systemctl enable --now xom-project.socket
dc config --quiet
for account in 01 02; do
  unit="xom-agent-worker@$account.service"
  if [[ $(systemctl show "$unit" -p RuntimeMaxUSec --value) != infinity ||
        $(systemctl show "$unit" -p WatchdogUSec --value) != 0 ]]; then
    echo "Check runtime or watchdog overrides for $unit before starting the queue." >&2
    exit 1
  fi
  job=$(phase "$account" sandbox | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')
  printf 'Sandbox %s · %s\n' "$account" "$job"
  phase "$account" wait "$job"
done

sudo python3 scripts/tests/project-runner.py --socket --preflight
dc up --no-build -d app
dc ps app
curl -fsS --retry 8 --retry-delay 2 --retry-all-errors "http://${XOM_BIND_IP:-127.0.0.1}:${XOM_PORT:-8080}/api/health"
