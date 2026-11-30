#!/usr/bin/env bash
set -euo pipefail

# Default: the host directory mounted by docker-compose.local.yml at /app/data.
data_dir=${1:-"$(dirname "$0")/data"}
release='https://github.com/zz314657917/cc-haha/releases/download/v0.9.1'
fetch_installer() (
  dest="$data_dir/public/downloads/$1"
  asset=$2
  sha=$3
  verify() { printf '%s  %s\n' "$sha" "$1" | sha256sum --check --status; }
  if [[ -f "$dest" ]] && verify "$dest"; then
    printf 'Installer already verified: %s\n' "$dest"
    exit 0
  fi
  mkdir -p -- "$(dirname "$dest")"
  tmp=$(mktemp "${dest}.tmp.XXXXXX")
  trap 'rm -f -- "$tmp"' EXIT
  curl --fail --location --proto '=https' --proto-redir '=https' --retry 2 --output "$tmp" "$release/$asset"
  verify "$tmp" || { printf 'SHA-256 mismatch for %s; not installed.\n' "$asset" >&2; exit 1; }
  chmod 0644 "$tmp"
  mv -f -- "$tmp" "$dest"
  printf 'Installed and verified: %s\n' "$dest"
)

fetch_installer luoyeai-windows-x64.exe LuoyeAI-0.9.1-Windows-x64-Setup.exe 285e4026351f16b5a3f70078c4df08f71040233739220afd6d7bc13c72494b47
fetch_installer luoyeai-android-arm64.apk LuoyeAI-0.1.8-Android-arm64.apk d41c040b5ae9694c1c10d9ebece034e836ad1d82b1fc3b19ae0e8bd0c35615b0
