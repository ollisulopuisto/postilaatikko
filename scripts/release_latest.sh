#!/bin/bash
# Keeps releases/latest on a release whose files are all there. The Mac apps and
# helpers read their updates from it, so a release still being built must not be
# "latest": their checks would find no feed.
#
#   release_latest.sh create TAG    make the release at once, not as latest
#   release_latest.sh promote TAG   make it latest when every file is uploaded
set -euo pipefail

command=${1:?create or promote}
tag=${2:?tag}

case "$command" in
create)
  if ! gh release view "$tag" >/dev/null 2>&1; then
    # Another workflow can create it at the same moment; the check below decides.
    gh release create "$tag" --title "Postilaatikko $tag" --generate-notes --latest=false || true
    gh release view "$tag" >/dev/null
  fi
  ;;
promote)
  required=(
    "Postilaatikko-$tag-darwin-arm64.dmg" "Postilaatikko-$tag-darwin-amd64.dmg"
    appcast-arm64.xml appcast-amd64.xml
    postilaatikko-helper-linux-amd64 postilaatikko-helper-linux-arm64 SHA256SUMS
  )
  # release.yml uploads the helpers; it normally finishes before the Macs.
  for attempt in $(seq 1 "${PROMOTE_ATTEMPTS:-40}"); do
    assets=$(gh release view "$tag" --json assets --jq '.assets[].name')
    missing=()
    for name in "${required[@]}"; do
      grep -qxF -- "$name" <<<"$assets" || missing+=("$name")
    done
    (( ${#missing[@]} )) || break
    echo "Attempt $attempt, still missing: ${missing[*]}"
    sleep "${PROMOTE_DELAY:-30}"
  done
  if (( ${#missing[@]} )); then
    echo "::error::$tag is not marked as latest; missing: ${missing[*]}"
    exit 1
  fi
  latest=$(gh api "repos/$GH_REPO/releases/latest" --jq .tag_name 2>/dev/null || true)
  if [[ -n "$latest" && "$(printf '%s\n%s\n' "$tag" "$latest" | sort -V | tail -1)" != "$tag" ]]; then
    echo "$latest is newer than $tag; leaving it as latest"
    exit 0
  fi
  gh release edit "$tag" --latest
  ;;
*)
  echo "Unknown command: $command" >&2
  exit 2
  ;;
esac
