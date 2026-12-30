#!/usr/bin/env bash
set -euo pipefail

scripts=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
# Run the installer's read-only AppArmor check against a fixture, without provisioning.
preflight=$(awk '
  { sub(/\r$/, "") }
  /^apparmor_profiles=/ { checking = 1; print "apparmor_profiles=$1"; next }
  checking { print }
  checking && /^fi$/ { exit }
' "$scripts/setup-vps.sh")
if [[ -z $preflight ]]; then
  printf 'AppArmor preflight block not found.\n' >&2
  exit 1
fi

profiles=$(mktemp)
trap 'rm -f -- "$profiles"' EXIT

check() {
  local name=$1 expected=$2 status=0 output
  shift 2
  printf '%s\n' "$@" > "$profiles"
  output=$(bash -c "$preflight" preflight "$profiles" 2>&1) || status=$?
  if [[ $status != "$expected" ||
        ( $expected == 1 && $output != *'AppArmor profiles in enforce mode.'* ) ]]; then
    printf 'FAIL %s (expected %s, got %s): %s\n' "$name" "$expected" "$status" "$output" >&2
    exit 1
  fi
  printf 'PASS %s\n' "$name"
}

check enforced 0 'docker-default (enforce)' 'unpriv_bwrap (enforce)' 'bwrap (enforce)'
check missing-bwrap 1 'unpriv_bwrap (enforce)'
check missing-unpriv-bwrap 1 'bwrap (enforce)'
check bwrap-complain 1 'bwrap (complain)' 'unpriv_bwrap (enforce)'
check unpriv-bwrap-complain 1 'bwrap (enforce)' 'unpriv_bwrap (complain)'
check policy-filename 1 'bwrap-userns-restrict (enforce)'
check profile-name-suffix 1 'bwrap-extra (enforce)' 'unpriv_bwrap (enforce)'
