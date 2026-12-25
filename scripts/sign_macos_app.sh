#!/bin/sh
# Signs the app bundle inside-out, without codesign --deep (Sparkle's advice;
# --deep re-signs Sparkle's helpers with the app's entitlements).
# Usage: scripts/sign_macos_app.sh APP IDENTITY ENTITLEMENTS
# IDENTITY "-" signs ad hoc (local checks; no timestamp).
set -eu
app=${1:?app}; identity=${2:?identity}; entitlements=${3:?entitlements}
if [ "$identity" = "-" ]; then timestamp=""; else timestamp="--timestamp"; fi
sign() { codesign --force --options runtime $timestamp --sign "$identity" "$@"; }

framework="$app/Contents/Frameworks/Sparkle.framework"
if [ -d "$framework" ]; then
  # The XPC services are only for sandboxed apps; Postilaatikko is not one.
  rm -rf "$framework/Versions/B/XPCServices" "$framework/XPCServices"
  sign "$framework/Versions/B/Autoupdate"
  sign "$framework/Versions/B/Updater.app"
  sign "$framework"
fi

main=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$app/Contents/Info.plist")
for binary in "$app"/Contents/MacOS/*; do
  # Helpers (the Send Later helper) keep the app's entitlements, as --deep gave them.
  # Their identity is their name: launchd ties the login item to it.
  name=$(basename "$binary")
  [ "$name" = "$main" ] || sign --identifier "$name" --entitlements "$entitlements" "$binary"
done
sign --entitlements "$entitlements" "$app"
codesign --verify --deep --strict --verbose=2 "$app"
