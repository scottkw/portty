#!/usr/bin/env bash
# build.sh: sign and, with --notarize, notarize Portty Probe (Phase 27, SIGN-01).
# Usage: PROBE_PROFILE=<Developer ID profile> bash spike/icloud/build.sh [--notarize]
#
# Signing identity: PROBE_SIGN_ID, default the certificate the profile names, by hash: an old and
# a renewed certificate share one name, which codesign calls ambiguous. Ad-hoc ("-") and any other team are refused, as is a missing profile (exit 2).
# The static launch gate runs before notarization, so a wrong profile costs none. --notarize
# uses the stored portty-notarize login and writes build/PorttyProbe.zip from the stapled app.
# It never asks for a password, installs nothing and launches nothing.
set -euo pipefail

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
BUILD="$HERE/build"
APP="$BUILD/Portty Probe.app"
ZIP="$BUILD/PorttyProbe.zip"
TEAM=S2K7P43927
ID="${PROBE_SIGN_ID:-}"
PROFILE="${PROBE_PROFILE:-}"

refuse() {
  echo "build.sh: $1" >&2
  exit 2
}
[[ $# -eq 0 || ($# -eq 1 && "$1" == "--notarize") ]] || refuse "usage: build.sh [--notarize]"
[[ "$ID" != "-" ]] || refuse "refusing an ad-hoc signature; a profile needs a Developer ID signature"
[[ -z "$ID" || "$ID" == *"($TEAM)" ]] || refuse "the signing identity is not of team $TEAM"
[[ -f "$PROFILE" && -r "$PROFILE" ]] || refuse "set PROBE_PROFILE to the probe's Developer ID profile"
[[ -n "$ID" ]] || ID=$(security cms -D -i "$PROFILE" | plutil -extract DeveloperCertificates.0 raw -o - - |
  base64 -D | shasum | cut -c1-40 | tr a-f A-F)

# Without a minimum version the linker takes this Mac's own, and an older Mac refuses the app.
MIN=$(plutil -extract LSMinimumSystemVersion raw "$HERE/Info.plist")
CGO_CFLAGS="-mmacosx-version-min=$MIN" CGO_LDFLAGS="-mmacosx-version-min=$MIN" \
  GOTOOLCHAIN=go1.26.11 CGO_ENABLED=1 GOARCH=arm64 go -C "$HERE" build -trimpath -o build/portty-probe .
vtool -show-build "$BUILD/portty-probe" | grep -qE "minos $MIN\$" || refuse "the binary doesn't have macOS $MIN as its minimum"

rm -rf "$APP" "$ZIP"
mkdir -p "$APP/Contents/MacOS"
cp "$BUILD/portty-probe" "$APP/Contents/MacOS/portty-probe"
cp "$HERE/Info.plist" "$APP/Contents/Info.plist"
cp "$PROFILE" "$APP/Contents/embedded.provisionprofile"
codesign --force --options runtime --timestamp \
  --entitlements "$HERE/entitlements.plist" \
  --sign "$ID" "$APP"
codesign --verify --strict --verbose=2 "$APP"
bash "$ROOT/scripts/verify-launch.sh" "$APP" --static

[[ $# -eq 1 ]] || exit 0

SUBMIT="$BUILD/PorttyProbe-submit.zip"
ditto -c -k --keepParent "$APP" "$SUBMIT"
xcrun notarytool submit "$SUBMIT" --keychain-profile portty-notarize --wait
rm -f "$SUBMIT"
xcrun stapler staple "$APP"
xcrun stapler validate "$APP"
assessment=$(spctl -a -t exec -vv "$APP" 2>&1) || {
  echo "$assessment" >&2
  exit 1
}
echo "$assessment"
grep -q 'source=Notarized Developer ID' <<<"$assessment"
ditto -c -k --keepParent "$APP" "$ZIP"
echo "delivery zip: spike/icloud/build/PorttyProbe.zip"
