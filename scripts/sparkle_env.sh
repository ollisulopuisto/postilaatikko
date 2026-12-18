#!/bin/sh
# Prepares a macOS build for Sparkle (ported from kuulas, 2026-12-18). Reads
# the SPARKLE_ED_PRIVATE_KEY secret from the environment, derives the public
# key and fetches the pinned framework, then writes SPARKLE_PUBLIC_KEY and
# SPARKLE_FRAMEWORK to $GITHUB_ENV. The private key is never written out.
# Without the secret the build goes on without Sparkle ("updates off").
set -eu
if [ -z "${SPARKLE_ED_PRIVATE_KEY:-}" ]; then
  echo "::warning::No SPARKLE_ED_PRIVATE_KEY secret: Sparkle updates off in this build."
  exit 0
fi
here=$(dirname "$0")
public=$(printf '%s' "$SPARKLE_ED_PRIVATE_KEY" | python3 "$here/sparkle_public_key.py")
framework=$("$here/fetch_sparkle.sh" "${RUNNER_TEMP:?}/sparkle")
echo "Sparkle: updates on, public key $public"
{
  echo "SPARKLE_PUBLIC_KEY=$public"
  echo "SPARKLE_FRAMEWORK=$framework"
} >> "${GITHUB_ENV:?}"
