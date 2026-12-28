#!/usr/bin/env bash
# tests/verify-launch.test.sh
# Fixture tests for scripts/verify-launch.sh. The app is a shell script in a Portty.app; codesign,
# open, launchctl and csrutil are fakes on PATH. Never needs a real Portty, a keychain or launchd,
# and never opens anything through LaunchServices. Needs plutil, ditto, curl, nc.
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

# codesign: --force stands for signing the canary, which macOS then kills.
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
  [[ "${FAKE_CANARY:-}" == survive ]] || printf '#!/bin/bash\nkill -9 $$\n' >"$target/Contents/MacOS/Portty"
  exit 0
fi
[[ -z "${FAKE_UNSIGNED:-}" ]]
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
    SIGN_IDENTITY=- LAUNCH_WAIT=3 "$@" /bin/bash "$GATE" "$d/Portty.app" 2>&1)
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
  "Portty.app, its background service and the portty command would not launch"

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
echo "================================================"
echo "Results: $PASS passed, $FAIL failed"
echo "================================================"

if [[ $FAIL -gt 0 ]]; then
  exit 1
fi
exit 0
