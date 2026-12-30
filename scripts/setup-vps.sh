#!/usr/bin/env bash
set -euo pipefail
umask 077

if (( EUID != 0 )); then
  printf 'Run setup with sudo. The worker services themselves run as non-root.\n' >&2
  exit 1
fi

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
source /etc/os-release
if [[ $ID != ubuntu || $VERSION_ID != 24.04 || $(uname -m) != x86_64 ]]; then
  printf 'Phase 00 setup requires Ubuntu 24.04 amd64.\n' >&2
  exit 1
fi
if [[ $(stat -fc %T /sys/fs/cgroup) != cgroup2fs ||
      $(sysctl -n kernel.apparmor_restrict_unprivileged_userns) != 1 ]]; then
  printf 'Expected cgroup v2 and the Ubuntu AppArmor unprivileged-userns restriction.\n' >&2
  exit 1
fi
apparmor_profiles=/sys/kernel/security/apparmor/profiles
if ! grep -Fxq 'bwrap (enforce)' "$apparmor_profiles" ||
   ! grep -Fxq 'unpriv_bwrap (enforce)' "$apparmor_profiles"; then
  printf 'Expected both bwrap and unpriv_bwrap AppArmor profiles in enforce mode.\n' >&2
  exit 1
fi
for binary in /usr/bin/bwrap /usr/bin/python3 /usr/bin/git /usr/bin/curl; do
  if [[ ! -x $binary ]]; then
    printf 'Missing %s. Install the Ubuntu bubblewrap, python3, git, curl and ca-certificates packages.\n' "$binary" >&2
    exit 1
  fi
done
docker info --format '{{.ServerVersion}}' >/dev/null
docker compose version

for group in xom-agent-rpc xom-agent-lock; do
  getent group "$group" >/dev/null || groupadd --system "$group"
  if [[ $(getent group "$group" | cut -d: -f3) == 0 ]]; then
    printf 'Expected a dedicated non-root GID for %s.\n' "$group" >&2
    exit 1
  fi
done
if [[ -n $(getent group xom-agent-rpc | cut -d: -f4) ]]; then
  printf 'The RPC group must be dedicated to the backend container.\n' >&2
  exit 1
fi
for account in 01 02; do
  worker="xom-codex$account"
  state="/var/lib/xom-agent-$account"
  if ! getent passwd "$worker" >/dev/null; then
    useradd --system --user-group --no-create-home --home-dir "$state" \
      --shell /usr/sbin/nologin "$worker"
  fi
  # Refuse to repurpose pre-existing login users or users with extra group membership.
  entry=$(getent passwd "$worker")
  IFS=: read -r _ _ uid gid _ home shell <<< "$entry"
  groups=$(id -nG "$worker")
  if [[ $uid == 0 || $home != "$state" || $shell != /usr/sbin/nologin ||
        $(getent group "$gid" | cut -d: -f1) != "$worker" ||
        ( $groups != "$worker" && $groups != "$worker xom-agent-lock" ) ]]; then
    printf 'Unexpected attributes for existing worker %s.\n' "$worker" >&2
    exit 1
  fi
  usermod -aG xom-agent-lock "$worker"
  if [[ -L $state || ( -e $state && ! -d $state ) ]]; then
    printf 'Unexpected worker directory type at %s.\n' "$state" >&2
    exit 1
  fi
  install -d -m 0700 -o "$worker" -g "$worker" "$state"
  # Work inside the home as the owner throughout, including during repeated setup.
  runuser -u "$worker" -- /bin/sh -ec '
    umask 077
    for directory in "$1/codex" "$1/workspace"; do
      test ! -L "$directory"
      mkdir -p "$directory"
      chmod 0700 "$directory"
      marker="$directory/.phase00-isolation"
      if [ ! -e "$marker" ] && [ ! -L "$marker" ]; then
        (set -C; printf "%s\n" "$2" > "$marker")
      fi
    done
  ' sh "$state" "$account"
done
if [[ $(id -u xom-codex01) == "$(id -u xom-codex02)" ]]; then
  printf 'Worker UIDs must be distinct.\n' >&2
  exit 1
fi

stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
install -d -m 0755 /usr/local/libexec/xom-agent /etc/xom-agent
libexec=/usr/local/libexec/xom-agent
version=0.180.0
if [[ ! -x $libexec/codex || ! -f $libexec/codex.version || $(cat "$libexec/codex.version") != "$version" ]]; then
  asset=codex-x86_64-unknown-linux-musl
  curl --fail --silent --show-error --location --retry 3 --proto '=https' --proto-redir '=https' \
    "https://github.com/openai/codex/releases/download/rust-v$version/$asset.tar.gz" \
    -o "$stage/$asset.tar.gz"
  printf '%s  %s\n' 5e71d014a798f154f0bf569f7b3b580b6506ddc3981fadbe8c7947c9bb8ea008 \
    "$stage/$asset.tar.gz" | sha256sum --check
  tar -xOzf "$stage/$asset.tar.gz" "$asset" > "$stage/codex"
  install -m 0755 "$stage/codex" "$libexec/codex"
  printf '%s\n' "$version" > "$stage/codex.version"
  install -m 0644 "$stage/codex.version" "$libexec/codex.version"
fi

docker build --platform linux/amd64 --target worker-export --output "type=local,dest=$stage/build" "$repo"
install_if_changed() {
  local mode=$1 source=$2 destination=$3
  if ! cmp -s -- "$source" "$destination"; then
    install -m "$mode" -- "$source" "$destination"
  fi
}
install_if_changed 0755 "$stage/build/xom-agent-worker" "$libexec/xom-agent-worker"
for unit in xom-agent-worker@.socket xom-agent-worker@.service; do
  install_if_changed 0644 "$repo/runtime/systemd/$unit" "/etc/systemd/system/$unit"
done
install_if_changed 0644 "$repo/runtime/systemd/xom-agent.conf" /etc/tmpfiles.d/xom-agent.conf
printf 'XOM_WORKER_RPC_GID=%s\n' "$(getent group xom-agent-rpc | cut -d: -f3)" > "$stage/compose.env"
install_if_changed 0644 "$stage/compose.env" /etc/xom-agent/compose.env

systemd-tmpfiles --create /etc/tmpfiles.d/xom-agent.conf
systemd-analyze verify /etc/systemd/system/xom-agent-worker@.socket /etc/systemd/system/xom-agent-worker@.service
systemctl daemon-reload
systemctl enable --now xom-agent-worker@01.socket xom-agent-worker@02.socket
printf 'Phase 00 sockets ready. Run the VPS runbook before logging in.\n'
