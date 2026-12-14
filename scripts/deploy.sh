#!/usr/bin/env bash
# Run as the repository owner, not root. The existing systemd unit uses this checkout.
set -Eeuo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
# Avoid two concurrent deployments.
exec 9>.deploy.lock
flock -n 9 || { echo 'Deployment already running' >&2; exit 1; }
git pull --ff-only
# Build and test while the current bot is still running.
go test ./...
tmp=$(mktemp "$PWD/arkadiabot.XXXXXX.tmp")
trap 'rm -f -- "$tmp"' EXIT
make build OUTPUT="$tmp"
chmod 755 "$tmp"
"$tmp" --version
# Only register if Discord is configured; do not interrupt the running service on failure.
set -a
source .env
set +a
if [[ -n ${DISCORD_APP_ID:-} || -n ${DISCORD_GUILD_ID:-} || -n ${DISCORD_BOT_TOKEN:-} ]]; then
  "$tmp" register-discord
fi
sudo systemctl stop arkadiabot
# Atomic replacement in the same directory.
mv -f -- "$tmp" arkadiabot
sudo systemctl start arkadiabot
sleep 4
sudo systemctl status arkadiabot --no-pager
sudo journalctl -u arkadiabot -n 12 --no-pager
