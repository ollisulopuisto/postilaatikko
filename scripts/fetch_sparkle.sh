#!/bin/sh
# Downloads the pinned Sparkle release, checks its SHA-256 and prints the
# directory that holds Sparkle.framework and bin/ (sign_update,
# generate_appcast). Usage: scripts/fetch_sparkle.sh DEST_DIR
set -eu
VERSION=2.11.0
SHA256=34940e60a4f8a0b1c3bcbb8a6ecc15a0708b55d0b667e9a3bfc732df354bb89e
dest=${1:?usage: fetch_sparkle.sh DEST_DIR}
mkdir -p "$dest"
archive="$dest/Sparkle-$VERSION.tar.xz"
curl -fsSL -o "$archive" "https://github.com/sparkle-project/Sparkle/releases/download/$VERSION/Sparkle-$VERSION.tar.xz"
echo "$SHA256  $archive" | shasum -a 256 -c - >/dev/null
tar -xf "$archive" -C "$dest"
rm "$archive"
echo "$dest"
