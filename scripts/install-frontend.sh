#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../desktop/frontend"

if [ -z "${GLASS_DEPLOY_KEY:-}" ]; then
  echo "GLASS_DEPLOY_KEY is not set, so the private glass package cannot be installed." >&2
  exit 1
fi

keydir="$(mktemp -d)"
trap 'rm -rf "$keydir"' EXIT
umask 077
printf '%s\n' "$GLASS_DEPLOY_KEY" > "$keydir/key"
unset GLASS_DEPLOY_KEY
echo 'github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl' > "$keydir/known_hosts"
export GIT_SSH_COMMAND="ssh -i '$keydir/key' -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile='$keydir/known_hosts'"

npm ci --prefer-offline --no-audit --no-fund
