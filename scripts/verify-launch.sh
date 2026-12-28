#!/usr/bin/env bash
# Launch gate (SIGN-02): proves macOS will run a signed Portty.app before it is published.
# Usage: scripts/verify-launch.sh APP [--static]
# Static half: every restricted entitlement the signature claims must be allowed by
# Contents/embedded.provisionprofile, which must be a Developer ID profile of the team, valid for
# a year and listing the signing certificate. --static stops there: it starts nothing and is safe
# on any Mac. Needs codesign, plutil, security, jq.
# Without it, a temp copy is started as the app, `daemon`, the command and a symlink to the
# command, after a canary copy that claims an entitlement Portty was never given. If the canary
# survives, this machine does not enforce entitlements and the launch checks prove nothing, so
# the gate fails. CANARY_SURVIVOR=report prints that and goes on instead; only build.yml and
# release.yml set it, because GitHub's runners have SIP off (SIGN-02 note in REQUIREMENTS.md).
# The launch half needs EXPECTED_VERSION (the exact --version output) and SIGN_IDENTITY (signs
# the canary, "-" for ad-hoc), runs only under CI or with VERIFY_LAUNCH_OK=1, and refuses while
# Portty's background service is loaded. LAUNCH_WAIT (seconds, default 30) is for the fixture
# tests. Also needs ditto, curl, open, launchctl, csrutil, sw_vers.
# Exit: 0 ok, 1 gate failed, 2 usage or refused.
set -uo pipefail

TEAM_ID="S2K7P43927" # equals updater.TeamID
LABEL="app.portty.Portty.daemon"
WAIT="${LAUNCH_WAIT:-30}"
WOULD="macOS may refuse to launch Portty.app, its background service and the portty command"

usage() {
  echo "Usage: scripts/verify-launch.sh APP [--static]" >&2
  exit 2
}
refuse() {
  echo "REFUSED: $1" >&2
  exit 2
}

[[ $# -ge 1 && $# -le 2 ]] || usage
APP="${1%/}"
[[ -d "$APP" ]] || usage
MODE="${2:-}"
case "$MODE" in
  "" | --static) ;;
  *) usage ;;
esac

JOB="gui/$(id -u)/$LABEL"
if [[ -z "$MODE" ]]; then
  [[ -n "${EXPECTED_VERSION:-}" ]] || refuse "EXPECTED_VERSION is not set"
  [[ -n "${SIGN_IDENTITY:-}" ]] || refuse "SIGN_IDENTITY is not set (- signs the canary ad-hoc)"
  [[ -n "${CI:-}" || "${VERIFY_LAUNCH_OK:-}" == 1 ]] ||
    refuse "this starts Portty; outside CI set VERIFY_LAUNCH_OK=1, or use --static"
  # A Mac with Portty installed holds live sessions, whatever the variables say.
  job="$(launchctl print "$JOB" 2>&1)"
  [[ "$job" == *"Could not find service"* ]] ||
    refuse "Portty's background service may be installed here: ${job%%$'\n'*}"
fi

FAILED=0
fail() {
  echo "FAIL: $1"
  FAILED=1
}

# Short and fully resolved: the daemon's socket path has a 104 byte limit, so not TMPDIR.
T="$(mktemp -d /tmp/pg.XXXXXX)" && T="$(cd "$T" && pwd -P)" || {
  echo "FAIL: no temp folder"
  exit 1
}
# Only processes that name this run's random folder. D travels in the environment so that awk
# does not match itself.
ours() { ps -axww -o pid=,args= | D="$T/" awk 'index($0, ENVIRON["D"]) {print $1}'; }
cleanup() {
  local pids
  # The launched app installs its LaunchAgent; boot it out first, or KeepAlive restarts it.
  if [[ -z "$MODE" && "$(launchctl print "$JOB" 2>/dev/null)" == *"$T/"* ]]; then
    launchctl bootout "$JOB" >/dev/null 2>&1
  fi
  pids="$(ours)"
  if [[ -n "$pids" ]]; then
    # shellcheck disable=SC2086 # a list of pids
    kill $pids 2>/dev/null
    sleep 1
    # shellcheck disable=SC2046
    kill -9 $(ours) 2>/dev/null
  fi
  rm -rf "$T"
}
trap cleanup EXIT

# --- Static checks: nothing is started ---
profile_get() { plutil -extract "$1" "$2" -o - "$T/profile.plist" 2>/dev/null; }

static_checks() {
  local t claims restricted app_id want allow bad line got limit cert="" i=0 listed=0 \
    embedded="$APP/Contents/embedded.provisionprofile"
  for t in codesign plutil security jq; do
    command -v "$t" >/dev/null 2>&1 || {
      fail "entitlement checks need $t on PATH (not found)"
      return
    }
  done
  if ! codesign -d "$APP" >/dev/null 2>&1 ||
    ! claims="$(codesign -d --entitlements - --xml "$APP" 2>/dev/null)"; then
    fail "signature of the app cannot be read (codesign -d): $WOULD"
    return
  fi
  # Empty output means no claims. Restricted is any key outside com.apple.security. (a few inside
  # it, such as application-groups, need a profile too; Portty claims none of them).
  if [[ -z "$claims" ]]; then
    claims='{}'
  else
    claims="$(plutil -convert json -o - - <<<"$claims" 2>/dev/null)"
  fi
  restricted="$(jq -rn --argjson c "$claims" \
    '[$c | keys[] | select(startswith("com.apple.security.") | not)] | join(" ")' 2>/dev/null)" || {
    fail "entitlement claims of the signature cannot be read: $WOULD"
    return
  }
  if [[ -n "$restricted" ]]; then
    app_id="$(jq -rn --argjson c "$claims" '$c["com.apple.application-identifier"] // ""')"
    want="$TEAM_ID.$(plutil -extract CFBundleIdentifier raw -o - "$APP/Contents/Info.plist" 2>/dev/null)"
    [[ "$app_id" == "$want" ]] ||
      fail "entitlement com.apple.application-identifier is '$app_id', want $want; $WOULD"
  fi

  if [[ ! -f "$embedded" ]]; then
    [[ -z "$restricted" ]] ||
      fail "profile Contents/embedded.provisionprofile is missing, and the signature claims $restricted; $WOULD"
    return
  fi
  # Single keys only: the whole profile holds dates and data, which have no JSON form.
  if ! security cms -D -i "$embedded" >"$T/profile.plist" 2>/dev/null ||
    ! allow="$(profile_get Entitlements json)"; then
    fail "profile cannot be decoded (security cms -D): $WOULD"
    return
  fi
  [[ "$(profile_get ProvisionsAllDevices raw)" == true ]] ||
    fail "profile ProvisionsAllDevices is not true, so it is not a Developer ID profile; $WOULD"
  got="$(profile_get TeamIdentifier json)" || got=""
  [[ "$got" == *"\"$TEAM_ID\""* ]] ||
    fail "profile TeamIdentifier is ${got:-missing}, want $TEAM_ID; $WOULD"
  got="$(profile_get ExpirationDate raw)" || got=""
  limit="$(date -u -v+1y +%Y-%m-%dT%H:%M:%SZ)" # same format, so the strings compare as times
  [[ "$got" == 2???-* && "$got" > "$limit" ]] ||
    fail "profile expires ${got:-at an unreadable date}, want at least a year from now; after that date $WOULD"

  # A claim is allowed when the profile's value, or one element of it, equals it or is a
  # wildcard that it starts with. Arrays are checked element by element.
  if ! bad="$(jq -rn --argjson claims "$claims" --argjson allow "$allow" '
    def allowed($c): . == $c or
      (type == "string" and ($c | type) == "string" and endswith("*") and (.[:-1] as $p | $c | startswith($p)));
    $claims | to_entries[]
    | select(.key | startswith("com.apple.security.") | not)
    | .key as $k
    | if ($allow | has($k) | not) then "\($k) (no such key)"
      else (.value | if type == "array" then .[] else . end) as $c
        | select([$allow[$k] | if type == "array" then .[] else . end | allowed($c)] | any | not)
        | "\($k) = \($c)"
      end' 2>/dev/null)"; then
    fail "entitlement claims cannot be compared with the profile: $WOULD"
  fi
  while IFS= read -r line; do
    [[ -z "$line" ]] || fail "entitlement $line is not allowed by the profile; $WOULD"
  done <<<"$bad"

  if codesign -d --extract-certificates="$T/cert" "$APP" >/dev/null 2>&1 && [[ -s "$T/cert0" ]]; then
    cert="$(base64 -i "$T/cert0")"
  fi
  while got="$(profile_get "DeveloperCertificates.$i" raw)"; do
    [[ -n "$cert" && "$got" == "$cert" ]] && listed=1
    i=$((i + 1))
  done
  ((listed)) ||
    fail "certificate that signed the app is not among the profile's DeveloperCertificates; $WOULD"
}
static_checks

# --- Launch checks, all on copies ---
# await PID SECONDS: sets RC and TIMED_OUT (macOS has no timeout command). A process this kills
# is reported as a hang, never as a kill by macOS.
await() {
  local n=0
  TIMED_OUT=0
  while kill -0 "$1" 2>/dev/null; do
    if ((++n > $2 * 10)); then
      TIMED_OUT=1
      kill -9 "$1" 2>/dev/null
      break
    fi
    sleep 0.1
  done
  wait "$1" 2>/dev/null
  RC=$?
}
# run CMD...: sets OUT, RC and TIMED_OUT.
run() {
  "$@" >"$T/out" 2>"$T/err" &
  await $! "$WAIT"
  OUT="$(cat "$T/out")"
}
why() {
  if ((TIMED_OUT)); then
    echo "no answer within $WAIT s"
  elif ((RC == 137)); then
    echo "killed by macOS at launch (exit 137)"
  else
    echo "exit $RC"
  fi
}
# version_check TAG PATH HOW: --version through PATH must print EXPECTED_VERSION.
version_check() {
  run "${CLEAN[@]}" "$2" --version
  if ((TIMED_OUT || RC != 0)); then
    fail "$1: $3: $(why); $WOULD"
  elif [[ "$OUT" != "$EXPECTED_VERSION" ]]; then
    fail "$1: $3 printed '$OUT', want '$EXPECTED_VERSION'; $WOULD"
  fi
}
app_pid() {
  ps -axww -o pid=,args= |
    B="$BIN" awk 'substr($0, length($0) - length(ENVIRON["B"]) + 1) == ENVIRON["B"] {print $1; exit}'
}

launch_checks() {
  local copy="$T/app/Portty.app" canary="$T/canary/Portty.app" open_bin dpid pid end v got="" \
    sock="$T/Library/Application Support/portty/daemon.sock"
  CANARY="the canary was killed"
  BIN="$copy/Contents/MacOS/Portty"
  # env -i: the release job's environment holds the signing and notary secrets.
  CLEAN=(env -i "HOME=$T" PATH=/usr/bin:/bin:/usr/sbin:/sbin "USER=${USER:-$(id -un)}" "TMPDIR=$T")

  echo "macOS $(sw_vers -productVersion)"
  csrutil status

  if ! ditto "$APP" "$copy" || ! ditto "$APP" "$canary"; then
    fail "launch command: the app cannot be copied"
    return
  fi

  # Canary first: a launch that passes means nothing where macOS does not enforce entitlements.
  codesign -d --entitlements - --xml "$APP" >"$T/canary.plist" 2>/dev/null
  [[ -s "$T/canary.plist" ]] || plutil -create xml1 "$T/canary.plist"
  if plutil -insert 'com\.apple\.developer\.endpoint-security\.client' -bool true "$T/canary.plist" &&
    codesign --force --options runtime --timestamp=none --sign "$SIGN_IDENTITY" \
      --entitlements "$T/canary.plist" "$canary" >/dev/null 2>&1; then
    run "${CLEAN[@]}" "$canary/Contents/MacOS/Portty" --version
    echo "canary: exit=$RC"
    if ((!TIMED_OUT && RC == 0)) && [[ "${CANARY_SURVIVOR:-}" == report ]]; then
      CANARY="the canary survived, so only the static profile checks count"
      echo "NOTE: this Mac does not enforce entitlements (the canary survived); only the static profile checks guard this build"
    elif ((!TIMED_OUT && RC == 0)); then
      fail "canary survived: this Mac ran a copy with an entitlement nobody gave Portty, so the launch checks prove nothing here and only the static profile checks count"
    elif ((TIMED_OUT || RC != 137)); then
      fail "canary: $(why), want exit 137, so the launch checks prove nothing here"
    fi
  else
    fail "canary could not be signed, so nothing shows that this Mac enforces entitlements"
  fi

  version_check "launch command" "$BIN" "portty --version"
  ln -s "$BIN" "$T/portty"
  version_check "launch symlink" "$T/portty" "portty --version through a symlink"

  "${CLEAN[@]}" "$BIN" daemon >"$T/daemon.log" 2>&1 &
  dpid=$!
  end=$((SECONDS + WAIT))
  while ((SECONDS < end)) && kill -0 "$dpid" 2>/dev/null; do
    if v="$(curl -s --max-time 2 --unix-socket "$sock" http://portty/health |
      plutil -extract version raw -o - - 2>/dev/null)"; then
      got="$v"
      break
    fi
    sleep 0.2
  done
  if [[ "$got" == "$EXPECTED_VERSION" ]]; then
    # Only after /health: before it, the command might start the real LaunchAgent.
    run "${CLEAN[@]}" "$T/portty" list
    ((TIMED_OUT || RC != 0)) && fail "launch daemon: portty list against portty daemon: $(why); $WOULD"
  elif [[ -n "$got" ]]; then
    fail "launch daemon: portty daemon answered with version '$got', want '$EXPECTED_VERSION'; $WOULD"
  elif kill -0 "$dpid" 2>/dev/null; then
    fail "launch daemon: portty daemon: no answer within $WAIT s; $WOULD"
  else
    await "$dpid" "$WAIT"
    fail "launch daemon: portty daemon ended before /health answered: $(why); $WOULD"
  fi
  kill "$dpid" 2>/dev/null
  await "$dpid" $((WAIT / 3))

  # Resolved before env -i changes PATH.
  open_bin="$(command -v open)"
  "${CLEAN[@]}" "$open_bin" -n -g --env "HOME=$T" "$copy" >/dev/null 2>&1
  end=$((SECONDS + WAIT))
  while pid="$(app_pid)" && [[ -z "$pid" ]] && ((SECONDS < end)); do
    sleep 0.2
  done
  if [[ -z "$pid" ]]; then
    fail "launch app: open of Portty.app: no process within $WAIT s; $WOULD"
  else
    sleep $((WAIT / 3))
    kill -0 "$pid" 2>/dev/null ||
      fail "launch app: open of Portty.app: the process was gone $((WAIT / 3)) s later; $WOULD"
  fi
}
[[ -n "$MODE" ]] || launch_checks

if [[ $FAILED -ne 0 ]]; then
  exit 1
fi
echo "OK: $([[ -n "$MODE" ]] && echo "static checks passed" || echo "app, daemon, command and symlink launch; $CANARY")"
