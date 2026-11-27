#!/usr/bin/env bash
set -euo pipefail

# Default: the host directory mounted by docker-compose.local.yml at /app/data.
data_dir=${1:-"$(dirname "$0")/data"}
dest="$data_dir/public/downloads/luoyeai-windows-x64.exe"
url='https://github.com/zz314657917/cc-haha/releases/download/v0.8.1/LuoyeAI-0.8.1-Windows-x64-Setup.exe'
sha='e2d25044dca827dd1ca19999763ee7aed92c5bff210be90e8ba41f62d902ec9b'

verify() { printf '%s  %s\n' "$sha" "$1" | sha256sum --check --status; }
if [[ -f "$dest" ]] && verify "$dest"; then
  printf 'Installer already verified: %s\n' "$dest"
  exit 0
fi
mkdir -p -- "$(dirname "$dest")"
tmp=$(mktemp "${dest}.tmp.XXXXXX")
trap 'rm -f -- "$tmp"' EXIT
curl --fail --location --proto '=https' --proto-redir '=https' --retry 2 --output "$tmp" "$url"
verify "$tmp" || { printf 'Installer SHA-256 mismatch; not installed.\n' >&2; exit 1; }
chmod 0644 "$tmp"
mv -f -- "$tmp" "$dest"
printf 'Installed and verified: %s\n' "$dest"
