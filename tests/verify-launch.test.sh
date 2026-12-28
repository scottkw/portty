#!/usr/bin/env bash
# tests/verify-launch.test.sh
# Fixture tests for scripts/verify-launch.sh. The app is a shell script in a Portty.app; codesign,
# security, open, launchctl and csrutil are fakes on PATH. Never needs a real Portty, a keychain or
# launchd, and never opens anything through LaunchServices. Needs plutil, ditto, curl, nc, jq.
#
# Run: bash tests/verify-launch.test.sh    (from project root)

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GATE="$SCRIPT_DIR/../scripts/verify-launch.sh"
PASS=0
FAIL=0

WORK="$(mktemp -d)"
WORK="$(cd "$WORK" && pwd -P)"
trap 'rm -rf "$WORK"' EXIT

pass() {
  echo "  PASS: $1"
  PASS=$((PASS + 1))
}

fail() {
  echo "  FAIL: $1"
  [[ -n "${2:-}" ]] && echo "        $2"
  FAIL=$((FAIL + 1))
}

mkdir -p "$WORK/bin"

# The fixture app. Behaviour comes from a file inside the bundle, because the gate clears the
# environment of everything it starts. It records each start and its environment in $REC.
cat >"$WORK/fixture" <<'FIXTURE'
#!/bin/bash
self="$0"
[[ -L "$self" ]] && self="$(readlink "$self")"
. "${self%/MacOS/*}/Resources/behaviour" # MODE, REC, JOBFILE
echo "run $*" >>"$REC/marker"
env >>"$REC/env"
[[ "$MODE" == killed ]] && kill -9 $$
case "${1:-}" in
  --version)
    [[ "$MODE" == hang ]] && exec sleep 30
    if [[ "$MODE" == wrongversion ]]; then echo v0.0.0; else echo v1.2.3; fi
    ;;
  list) ;;
  daemon)
    [[ "$MODE" == daemonexit ]] && exit 3
    dir="$HOME/Library/Application Support/portty"
    mkdir -p "$dir"
    body='{"status":"ok","version":"v1.2.3"}'
    while :; do
      rm -f "$dir/daemon.sock"
      printf 'HTTP/1.1 200 OK\r\nContent-Length: %s\r\nConnection: close\r\n\r\n%s' "${#body}" "$body" |
        nc -lU "$dir/daemon.sock" >/dev/null
    done
    ;;
  *)
    # The GUI. The real one installs a LaunchAgent that names its own path.
    [[ -n "$JOBFILE" ]] && echo "program = $self" >"$JOBFILE"
    while :; do sleep 1; done
    ;;
esac
FIXTURE

# codesign: --force stands for signing the canary, which macOS then kills. It answers the
# entitlements query from the file FAKE_ENT and "extracts" FAKE_CERT as the leaf certificate.
cat >"$WORK/bin/codesign" <<'FAKE'
#!/usr/bin/env bash
echo "codesign $*" >>"$FAKE_LOG"
target="${*: -1}"
if [[ " $* " == *" --force "* ]]; then
  [[ "${FAKE_CANARY:-}" == refuse ]] && exit 1
  while [[ $# -gt 1 ]]; do
    [[ "$1" == --entitlements ]] && cp "$2" "$FAKE_LOG.canary"
    shift
  done
  case "${FAKE_CANARY:-}" in
    survive) ;;
    exit3) printf '#!/bin/bash\nexit 3\n' >"$target/Contents/MacOS/Portty" ;;
    *) printf '#!/bin/bash\nkill -9 $$\n' >"$target/Contents/MacOS/Portty" ;;
  esac
  exit 0
fi
[[ -z "${FAKE_UNSIGNED:-}" ]] || exit 1
for a in "$@"; do
  [[ "$a" == --extract-certificates=* ]] && printf '%s' "${FAKE_CERT:-leaf certificate}" >"${a#*=}0"
done
[[ " $* " == *" --entitlements - --xml "* && -n "${FAKE_ENT:-}" ]] && cat "$FAKE_ENT"
exit 0
FAKE
# security cms -D: prints the file FAKE_PROFILE as the decoded profile.
cat >"$WORK/bin/security" <<'FAKE'
#!/usr/bin/env bash
[[ -n "${FAKE_PROFILE:-}" ]] && cat "$FAKE_PROFILE"
exit "${FAKE_SECURITY_RC:-0}"
FAKE
# open: starts the bundle's binary directly with the given HOME, never through LaunchServices.
cat >"$WORK/bin/open" <<'FAKE'
#!/usr/bin/env bash
home=""
for a in "$@"; do [[ "$a" == HOME=* ]] && home="$a"; done
env "$home" "${*: -1}/Contents/MacOS/Portty" >/dev/null 2>&1 &
FAKE
cat >"$WORK/bin/launchctl" <<'FAKE'
#!/usr/bin/env bash
echo "launchctl $*" >>"$FAKE_LOG"
[[ "$1" == print ]] || exit 0
if [[ "${FAKE_JOB:-}" == loaded ]]; then
  echo "gui/501/app.portty.Portty.daemon = {"
  exit 0
fi
if [[ -f "${FAKE_JOBFILE:-}" ]]; then
  cat "$FAKE_JOBFILE"
  exit 0
fi
echo 'Could not find service "app.portty.Portty.daemon" in domain for user gui: 501' >&2
exit 113
FAKE
cat >"$WORK/bin/csrutil" <<'FAKE'
#!/usr/bin/env bash
echo "System Integrity Protection status: enabled."
FAKE
chmod +x "$WORK"/bin/*

# make_case MODE [JOBFILE] builds a fixture app in a fresh folder and prints the folder.
make_case() {
  local d app
  d="$(mktemp -d "$WORK/case.XXXXXX")"
  app="$d/Portty.app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp "$WORK/fixture" "$app/Contents/MacOS/Portty"
  chmod +x "$app/Contents/MacOS/Portty"
  plutil -create xml1 "$app/Contents/Info.plist"
  plutil -insert CFBundleExecutable -string Portty "$app/Contents/Info.plist"
  plutil -insert CFBundleIdentifier -string app.portty.launchgate-fixture "$app/Contents/Info.plist"
  printf 'MODE=%q\nREC=%q\nJOBFILE=%q\n' "$1" "$d" "${2:-}" >"$app/Contents/Resources/behaviour"
  echo "$d"
}

# gate DIR [env args...] runs the whole gate on DIR's app; sets OUT and RC.
gate() {
  local d="$1"
  shift
  OUT=$(env PATH="$WORK/bin:$PATH" FAKE_LOG="$d/calls" VERIFY_LAUNCH_OK=1 EXPECTED_VERSION=v1.2.3 \
    SIGN_IDENTITY=- LAUNCH_WAIT=3 CANARY_SURVIVOR= "$@" /bin/bash "$GATE" "$d/Portty.app" 2>&1)
  RC=$?
}

# check NAME WANT_EXIT TEXT... looks at the last gate run: exit code and every text in the output.
check() {
  local name="$1" want="$2" t
  shift 2
  if [[ $RC -ne $want ]]; then
    fail "$name" "exit $RC, want $want. output: $OUT"
    return
  fi
  for t in "$@"; do
    grep -qF -- "$t" <<<"$OUT" || {
      fail "$name" "output lacks '$t'. output: $OUT"
      return
    }
  done
  pass "$name"
}

# only_tag NAME TAG: every FAIL line of the last run carries TAG.
only_tag() {
  if [[ $(grep -c '^FAIL:' <<<"$OUT") -eq $(grep -c "^FAIL: $2" <<<"$OUT") ]]; then
    pass "$1"
  else
    fail "$1" "output: $OUT"
  fi
}

echo ""
echo "=== verify-launch.sh launch checks ==="

D=$(make_case good)
gate "$D" SECRET_NOTARY_PWD=hunter2
check "good app passes and prints canary exit=137" 0 "canary: exit=137" "OK:" "status: enabled"

if grep -qF 'com.apple.developer.endpoint-security.client' "$D/calls.canary" &&
  grep -qF -- '--options runtime --timestamp=none --sign - ' "$D/calls"; then
  pass "canary claims endpoint-security and is signed with SIGN_IDENTITY"
else
  fail "canary claims endpoint-security and is signed with SIGN_IDENTITY" "$(cat "$D/calls")"
fi

if [[ -s "$D/env" ]] && ! grep -qF 'hunter2' "$D/env"; then
  pass "a secret in the caller's environment never reaches anything the gate starts"
else
  fail "a secret in the caller's environment never reaches anything the gate starts" "$(cat "$D/env")"
fi

# HOME of everything started is this run's temp folder.
T="$(sed -n 's/^HOME=//p' "$D/env" | head -1)"
if [[ "$T" == /private/tmp/pg.* && ! -e "$T" ]] && ! grep -qF -- "$T/" <<<"$(ps -axww -o args=)"; then
  pass "after a run neither a fixture process nor the /tmp/pg.* folder remains"
else
  fail "after a run neither a fixture process nor the /tmp/pg.* folder remains" "T=$T"
fi

D=$(make_case killed)
gate "$D"
check "killed binary fails command, symlink, daemon and app" 1 \
  "FAIL: launch command: portty --version: killed by macOS at launch (exit 137)" \
  "FAIL: launch symlink" "FAIL: launch daemon" "FAIL: launch app" \
  "macOS may refuse to launch Portty.app, its background service and the portty command"

D=$(make_case wrongversion)
gate "$D"
check "wrong version fails" 1 "FAIL: launch command" "printed 'v0.0.0', want 'v1.2.3'"

D=$(make_case daemonexit)
gate "$D"
check "daemon that exits fails" 1 "FAIL: launch daemon" "exit 3"
only_tag "daemon that exits fails nothing else" "launch daemon"

D=$(make_case hang)
gate "$D"
check "hang is reported as no answer" 1 "FAIL: launch command: portty --version: no answer within 3 s"
if grep -qF 'FAIL: launch command: portty --version: killed' <<<"$OUT"; then
  fail "hang is not reported as killed" "$OUT"
else
  pass "hang is not reported as killed"
fi

D=$(make_case good)
gate "$D" FAKE_CANARY=survive
check "surviving canary fails although everything else passes" 1 "canary: exit=0" "FAIL: canary survived" \
  "prove nothing here"
only_tag "surviving canary is the only failure" "canary"

D=$(make_case good)
gate "$D" FAKE_CANARY=refuse
check "canary that cannot be signed fails" 1 "FAIL: canary could not be signed"
only_tag "unsignable canary is the only failure" "canary"

# CANARY_SURVIVOR=report is for GitHub's runners, which run with SIP off (SIGN-02 note).
SURVIVED="does not enforce entitlements"
D=$(make_case good)
gate "$D" FAKE_CANARY=survive CANARY_SURVIVOR=report
check "report mode: a surviving canary passes and says only the static checks guard" 0 "canary: exit=0" \
  "NOTE: this Mac $SURVIVED" "only the static profile checks guard this build" "OK:"
if grep -qF 'canary was killed' <<<"$OUT"; then
  fail "report mode: the OK line does not claim the canary was killed" "$OUT"
else
  pass "report mode: the OK line does not claim the canary was killed"
fi

D=$(make_case good)
gate "$D" FAKE_CANARY=survive CANARY_SURVIVOR=yes
check "any other CANARY_SURVIVOR value stays strict" 1 "FAIL: canary survived"

D=$(make_case good)
gate "$D" CANARY_SURVIVOR=report
check "report mode: a killed canary is still reported as killed" 0 "canary: exit=137" "the canary was killed"
if grep -qF "$SURVIVED" <<<"$OUT"; then
  fail "report mode: no note where the canary dies" "$OUT"
else
  pass "report mode: no note where the canary dies"
fi

D=$(make_case good)
gate "$D" FAKE_CANARY=refuse CANARY_SURVIVOR=report
check "report mode: a canary that cannot be signed still fails" 1 "FAIL: canary could not be signed"

D=$(make_case good)
gate "$D" FAKE_CANARY=exit3 CANARY_SURVIVOR=report
check "report mode: a canary that ends another way still fails" 1 "FAIL: canary: exit 3, want exit 137"

D=$(make_case killed)
gate "$D" FAKE_CANARY=survive CANARY_SURVIVOR=report
check "report mode: a launch failure still fails" 1 "FAIL: launch command" "FAIL: launch app"

D=$(make_case good)
gate "$D" FAKE_CANARY=survive CANARY_SURVIVOR=report FAKE_UNSIGNED=1
check "report mode: a static failure still fails" 1 "FAIL: signature"

D=$(make_case good "$WORK/jobfile")
gate "$D" FAKE_JOBFILE="$WORK/jobfile"
if [[ $RC -eq 0 ]] && grep -qF "launchctl bootout gui/$(id -u)/app.portty.Portty.daemon" "$D/calls"; then
  pass "a LaunchAgent that the started app installed is booted out"
else
  fail "a LaunchAgent that the started app installed is booted out" "rc $RC, $(cat "$D/calls") $OUT"
fi

echo ""
echo "=== verify-launch.sh refusals: exit 2 and nothing started ==="

# refused NAME [env args...]
refused() {
  local name="$1" d
  shift
  d=$(make_case good)
  gate "$d" "$@"
  if [[ $RC -eq 2 && ! -e "$d/marker" ]] && ! grep -q 'bootout' "$d/calls" 2>/dev/null; then
    pass "$name"
  else
    fail "$name" "rc $RC, output: $OUT"
  fi
}
refused "refused without CI and without VERIFY_LAUNCH_OK" CI= VERIFY_LAUNCH_OK=
refused "refused when a Portty job is loaded, even under CI" CI=true FAKE_JOB=loaded
refused "refused without EXPECTED_VERSION" EXPECTED_VERSION=
refused "refused without SIGN_IDENTITY" SIGN_IDENTITY=

OUT=$(bash "$GATE" 2>&1)
RC=$?
check "no argument exits 2" 2 "Usage:"
D=$(make_case good)
OUT=$(bash "$GATE" "$D/Portty.app" --launch 2>&1)
RC=$?
check "unknown option exits 2" 2 "Usage:"

echo ""
echo "=== verify-launch.sh --static ==="

# static DIR [env args...]: no EXPECTED_VERSION, no opt-in.
static() {
  local d="$1"
  shift
  OUT=$(env -u CI -u VERIFY_LAUNCH_OK PATH="$WORK/bin:$PATH" FAKE_LOG="$d/calls" "$@" \
    /bin/bash "$GATE" "$d/Portty.app" --static 2>&1)
  RC=$?
}

D=$(make_case good)
static "$D"
check "--static passes without any opt-in" 0 "OK: static checks passed"
if [[ ! -e "$D/marker" ]] && ! grep -q 'launchctl' "$D/calls"; then
  pass "--static starts nothing and asks launchd nothing"
else
  fail "--static starts nothing and asks launchd nothing" "$(cat "$D/calls")"
fi
static "$D" FAKE_UNSIGNED=1
check "unreadable signature fails" 1 "FAIL: signature"

echo ""
echo "=== verify-launch.sh profile checks (--static) ==="

APP_ID='"com.apple.application-identifier":"S2K7P43927.app.portty.launchgate-fixture"'
KVS_KEY=com.apple.developer.ubiquity-kvstore-identifier
CAPTURE='"com.apple.developer.persistent-content-capture":true'
KVS="\"$KVS_KEY\":\"S2K7P43927.app.portty.launchgate-fixture\""
GROUPS_CLAIM='"keychain-access-groups":["S2K7P43927.app.portty.launchgate-fixture"]'
ALLOWED="{$APP_ID,$KVS,$CAPTURE,\"keychain-access-groups\":[\"S2K7P43927.*\"],\"com.apple.developer.team-identifier\":\"S2K7P43927\"}"

# make_profile FILE writes a good Developer ID profile, with date and data elements as Apple's
# have. The fixture's leaf certificate is the second of two.
make_profile() {
  cat >"$1" <<XML
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>ExpirationDate</key><date>$(date -u -v+10y +%Y-%m-%dT%H:%M:%SZ)</date>
<key>ProvisionsAllDevices</key><true/>
<key>TeamIdentifier</key><array><string>S2K7P43927</string></array>
<key>DeveloperCertificates</key><array>
<data>$(printf 'another certificate' | base64)</data>
<data>$(printf 'leaf certificate' | base64)</data>
</array>
<key>Entitlements</key><dict/>
</dict></plist>
XML
  plutil -replace Entitlements -json "$ALLOWED" "$1"
}
GOOD="$WORK/good.plist"
make_profile "$GOOD"
# variant NAME PLUTIL_ARGS... copies the good profile, edits it and prints its path.
variant() {
  local f="$WORK/$1.plist"
  shift
  cp "$GOOD" "$f"
  plutil "$@" "$f"
  echo "$f"
}

# profile_case NAME TAG TEXT CLAIMS_JSON PROFILE [env args...] runs --static on a fixture whose
# signature claims CLAIMS_JSON ("" none) and that embeds PROFILE ("" none). TAG empty: expect a
# pass. Otherwise exit 1, TEXT in the output and every FAIL line carrying exactly TAG.
profile_case() {
  local name="$1" tag="$2" text="$3" claims="$4" profile="$5" d total tagged
  shift 5
  d=$(make_case good)
  [[ -z "$claims" ]] || echo "$claims" | plutil -convert xml1 -o "$d/claims.plist" -
  [[ -z "$profile" ]] || echo profile >"$d/Portty.app/Contents/embedded.provisionprofile"
  static "$d" FAKE_ENT="${claims:+$d/claims.plist}" FAKE_PROFILE="$profile" "$@"
  if [[ -z "$tag" ]]; then
    check "$name" 0 "OK: static checks passed"
    return
  fi
  total=$(grep -c '^FAIL:' <<<"$OUT")
  tagged=$(grep -c "^FAIL: $tag" <<<"$OUT")
  if [[ $RC -eq 1 && $total -ge 1 && $total -eq $tagged ]] && grep -qF -- "$text" <<<"$OUT"; then
    pass "$name"
  else
    fail "$name" "exit $RC, want only 'FAIL: $tag' with '$text'. output: $OUT"
  fi
}

NETWORK='{"com.apple.security.network.client":true}'
profile_case "no restricted claim and no profile passes (today's shape)" "" "" "$NETWORK" ""
profile_case "restricted claims all allowed, keychain group through the wildcard, pass" "" "" \
  "{$APP_ID,$GROUPS_CLAIM,\"com.apple.developer.team-identifier\":\"S2K7P43927\"}" "$GOOD"
profile_case "iCloud key-value, keychain groups and persistent-content-capture in one profile pass" "" "" \
  "{$APP_ID,$KVS,$GROUPS_CLAIM,$CAPTURE}" "$GOOD"
profile_case "restricted claim without an embedded profile fails" profile "embedded.provisionprofile is missing" \
  "{$APP_ID,$KVS}" ""
profile_case "claimed value not in the profile fails" entitlement "$KVS_KEY = S2K7P43927.other" \
  "{$APP_ID,\"$KVS_KEY\":\"S2K7P43927.other\"}" "$GOOD"
profile_case "claimed key not in the profile fails" entitlement "com.apple.developer.endpoint-security.client" \
  "{$APP_ID,\"com.apple.developer.endpoint-security.client\":true}" "$GOOD"
profile_case "one bad element in an array fails" entitlement "keychain-access-groups = ABCDE12345.x" \
  "{$APP_ID,\"keychain-access-groups\":[\"S2K7P43927.ok\",\"ABCDE12345.x\"]}" "$GOOD"
profile_case "restricted claims without application-identifier fail" entitlement "com.apple.application-identifier" \
  "{$KVS}" "$GOOD"
profile_case "application-identifier other than team and bundle ID fails" entitlement \
  "com.apple.application-identifier is 'S2K7P43927.app.portty.other'" \
  '{"com.apple.application-identifier":"S2K7P43927.app.portty.other"}' \
  "$(variant appid -replace Entitlements -json '{"com.apple.application-identifier":"S2K7P43927.*"}')"
profile_case "expired profile fails with its date" profile "expires 2020-01-01T00:00:00Z" \
  "{$APP_ID}" "$(variant expired -replace ExpirationDate -date 2020-01-01T00:00:00Z)"
SOON="$(date -u -v+6m +%Y-%m-%dT%H:%M:%SZ)"
profile_case "profile expiring in under a year fails with its date" profile "expires $SOON" \
  "{$APP_ID}" "$(variant soon -replace ExpirationDate -date "$SOON")"
profile_case "another team's profile fails" profile "TeamIdentifier" \
  "{$APP_ID}" "$(variant team -replace TeamIdentifier -json '["ABCDE12345"]')"
profile_case "development profile (no ProvisionsAllDevices) fails" profile "ProvisionsAllDevices" \
  "{$APP_ID}" "$(variant dev -remove ProvisionsAllDevices)"
profile_case "signing certificate not in the profile fails" certificate "DeveloperCertificates" \
  "{$APP_ID}" "$GOOD" FAKE_CERT="some other certificate"
profile_case "security exiting non-zero fails" profile "cannot be decoded" "{$APP_ID}" "$GOOD" FAKE_SECURITY_RC=1
echo "garbage" >"$WORK/garbage.plist"
profile_case "security printing garbage fails" profile "cannot be decoded" "{$APP_ID}" "$WORK/garbage.plist"
profile_case "profile without restricted claims is still checked (expired fails)" profile "expires 2020" \
  "$NETWORK" "$WORK/expired.plist"

# jq ships with macOS, so it cannot be hidden by trimming PATH: link every other tool.
mkdir -p "$WORK/nojq"
for t in bash env id mktemp ps awk rm sleep cat plutil date base64; do
  ln -sf "$(command -v "$t")" "$WORK/nojq/$t"
done
D=$(make_case good)
static "$D" PATH="$WORK/bin:$WORK/nojq"
check "jq missing from PATH fails" 1 "need jq on PATH"

echo ""
echo "================================================"
echo "Results: $PASS passed, $FAIL failed"
echo "================================================"

if [[ $FAIL -gt 0 ]]; then
  exit 1
fi
exit 0
