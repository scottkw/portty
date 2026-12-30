#!/usr/bin/env bash
# tests/replace-signing-secrets.test.sh
# Tests for scripts/replace-signing-secrets.sh. Certificates, passwords and the profile are made here
# for each run; gh is a fake on PATH that notes names, options and the length and checksum of its
# input. Never needs a keychain, GitHub or the network. Needs /usr/bin/openssl, plutil, python3.
#
# Run: bash tests/replace-signing-secrets.test.sh    (from project root)

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SUT="$SCRIPT_DIR/../scripts/replace-signing-secrets.sh"
SSL=/usr/bin/openssl
PASS=0
FAIL=0

WORK="$(mktemp -d)"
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

# The password has a space, both quotes, a backslash and a dollar sign.
# shellcheck disable=SC2089
P12_PW="pw $(uuidgen) \"it's\" \\n\$HOME"
# shellcheck disable=SC2090
export P12_PW

# cert NAME DAYS: NAME.key and NAME.crt, all with one subject, as Portty's two certificates have.
cert() {
  $SSL req -x509 -newkey rsa:2048 -nodes -subj '/CN=Developer ID Application: Throwaway (TEST)' \
    -days "$2" -keyout "$WORK/$1.key" -out "$WORK/$1.crt" 2>/dev/null
}
# profile NAME CERT...: a signed profile that names the certificates in this order.
profile() {
  local out="$WORK/$1" i=0 c
  shift
  plutil -create xml1 "$WORK/profile.plist"
  plutil -insert DeveloperCertificates -array "$WORK/profile.plist"
  for c in "$@"; do
    plutil -insert "DeveloperCertificates.$i" -data "$($SSL x509 -in "$WORK/$c.crt" -outform der | base64)" "$WORK/profile.plist"
    i=$((i + 1))
  done
  $SSL smime -sign -nodetach -binary -outform DER -signer "$WORK/apple.crt" -inkey "$WORK/apple.key" \
    -in "$WORK/profile.plist" -out "$out" 2>/dev/null
}
# p12 NAME [openssl options...]
p12() {
  local out="$WORK/$1"
  shift
  $SSL pkcs12 -export -passout env:P12_PW -out "$out" "$@" 2>/dev/null
}

cert new 800
cert old 400
cert apple 4000
cert short 60
$SSL req -x509 -new -key "$WORK/new.key" -subj '/CN=Developer ID Application: Throwaway (TEST)' -days 300 \
  -out "$WORK/twin.crt" 2>/dev/null
profile good.profile new old
profile short.profile short
p12 new.p12 -in "$WORK/new.crt" -inkey "$WORK/new.key" -certfile "$WORK/apple.crt"
p12 old.p12 -in "$WORK/old.crt" -inkey "$WORK/old.key"
p12 short.p12 -in "$WORK/short.crt" -inkey "$WORK/short.key"
p12 nokey.p12 -nokeys -in "$WORK/new.crt"
p12 twin.p12 -in "$WORK/new.crt" -inkey "$WORK/new.key" -certfile "$WORK/twin.crt"
: >"$WORK/empty.p12"

# openssl writes one key per file, Keychain Access one per chosen row: join two files, with a new MAC.
python3 - "$WORK/new.p12" "$WORK/old.p12" "$WORK/both.p12" <<'PY'
import hashlib, hmac, os, sys
def read(b, i=0):  # (content, end) of the DER value at i
    n, i = b[i + 1], i + 2
    if n > 127: k = n & 127; n, i = int.from_bytes(b[i:i + k], "big"), i + k
    return b[i:i + n], i + n
def der(tag, b):
    n = len(b)
    if n < 128: return bytes([tag, n]) + b
    k = (n.bit_length() + 7) // 8
    return bytes([tag, 128 | k]) + n.to_bytes(k, "big") + b
def bags(path):
    pfx = read(open(path, "rb").read())[0]
    info = read(pfx, read(pfx)[1])[0]
    return read(read(read(info, read(info)[1])[0])[0])[0]
safe = der(0x30, bags(sys.argv[1]) + bags(sys.argv[2]))
salt, rounds = os.urandom(8), 2048
pw = os.environ["P12_PW"].encode("utf-16-be") + b"\0\0"
fill = lambda b: (b * 64)[:-(-len(b) // 64) * 64]
key = b"\3" * 64 + fill(salt) + fill(pw)
for _ in range(rounds): key = hashlib.sha1(key).digest()
sha1, data = bytes.fromhex("300906052b0e03021a0500"), bytes.fromhex("06092a864886f70d010701")
mac = der(0x30, der(0x30, sha1 + der(4, hmac.new(key, safe, "sha1").digest())) + der(4, salt) + der(2, rounds.to_bytes(2, "big")))
open(sys.argv[3], "wb").write(der(0x30, b"\2\1\3" + der(0x30, data + der(0xA0, der(4, safe))) + mac))
PY

mkdir "$WORK/bin"
cat >"$WORK/bin/gh" <<'FAKE'
#!/usr/bin/env bash
echo "gh $*" >>"$FAKE_LOG"
[[ "$GH_MODE" == signedout ]] && { echo "To get started with GitHub CLI, please run: gh auth login" >&2; exit 4; }
[[ "$1 $2" == "secret set" ]] || exit 0
cat >"$FAKE_LOG.in"
echo "input $3 $(wc -c <"$FAKE_LOG.in" | tr -d ' ') $(shasum -a 256 <"$FAKE_LOG.in" | cut -c1-64)" >>"$FAKE_LOG"
[[ "$3" == MACOS_CERTIFICATE ]] && base64 -D <"$FAKE_LOG.in" | shasum -a 256 | cut -c1-64 >"$FAKE_LOG.decoded"
rm -f "$FAKE_LOG.in"
[[ "$GH_MODE" == "fail $3" ]] && { echo "HTTP 403: Resource not accessible" >&2; exit 1; }
exit 0
FAKE
chmod +x "$WORK/bin/gh"

# Everything that must never be seen: in no output and in no argument that gh was given.
{
  printf '%s\n' "$P12_PW"
  for c in new old short twin; do
    $SSL x509 -in "$WORK/$c.crt" -noout -serial | cut -d= -f2
    for h in -sha1 -sha256; do
      f=$($SSL x509 -in "$WORK/$c.crt" -noout -fingerprint $h | cut -d= -f2)
      printf '%s\n%s\n' "$f" "${f//:/}"
    done
  done
  grep -hv -- '-----' "$WORK"/{new,old,short,twin}.{crt,key} 2>/dev/null | awk 'length > 20'
} >"$WORK/never"

# run NAME FILE WANT_EXIT GH_CALLS TEXT [env...] runs the script on a copy of FILE. GH_CALLS: the
# commands gh has to have seen, "-" for none. Checks also the file, the length and what must not show.
run() {
  local name="$1" file="$2" want="$3" calls="$4" text="$5" d rc why="" got
  shift 5
  d="$(mktemp -d "$WORK/run.XXXXXX")"
  FILE="$d/portty signing.p12"
  LOG="$d/log"
  : >"$LOG"
  [[ -e "$WORK/$file" ]] && cp "$WORK/$file" "$FILE"
  OUT=$(printf '%s\n' "$P12_PW" | env PATH="$WORK/bin:$PATH" PROFILE="$WORK/good.profile" GH_MODE=ok \
    FAKE_LOG="$LOG" "$@" /bin/bash "$SUT" "$FILE" 2>&1)
  rc=$?
  got=$(sed -n 's/^gh secret \([a-z]*\) *\(.*\)$/\1 \2/p' "$LOG" | paste -sd, -)
  [[ $rc -eq $want ]] || why="exit $rc, want $want"
  [[ "${got:--}" == "$calls" ]] || why="$why; gh saw: $got"
  grep -qF -- "$text" <<<"$OUT" || why="$why; output lacks '$text'"
  [[ $(grep -c . <<<"$OUT") -le 5 ]] || why="$why; more than five lines"
  if [[ $want -eq 0 ]]; then
    [[ ! -e "$FILE" ]] || why="$why; the file is still there"
  elif [[ -e "$WORK/$file" ]]; then
    cmp -s "$WORK/$file" "$FILE" || why="$why; the file is gone or changed"
  fi
  if grep -qiFf "$WORK/never" <<<"$OUT" || grep -qiFf "$WORK/never" "$LOG"; then
    fail "$name" "something secret in the output or in an argument (not shown)"
  elif [[ -n "$why" ]]; then
    fail "$name" "$why. output: $OUT"
  else
    pass "$name"
  fi
}

LIST="list --env release"
SET1="set MACOS_CERTIFICATE_PWD --env release"
SET2="set MACOS_CERTIFICATE --env release"

echo ""
echo "=== replace-signing-secrets.sh: the right file ==="
UNTIL=$($SSL x509 -in "$WORK/new.crt" -noout -enddate | sed 's/.*=//' | awk '{print $1, $2, $4}')
run "both secrets are set, password first, and the file is deleted" new.p12 0 "$LIST,$SET1,$SET2" \
  "This is the certificate Portty's profile names, valid until $UNTIL."
if [[ "$(tail -1 <<<"$OUT")" == "Done. Both secrets are replaced and the file is deleted." ]]; then
  pass "the last line is the one the owner is told to expect"
else
  fail "the last line is the one the owner is told to expect" "$OUT"
fi
if [[ "$(cat "$LOG.decoded")" == "$(shasum -a 256 <"$WORK/new.p12" | cut -c1-64)" ]]; then
  pass "the decoded secret is the file, byte for byte"
else
  fail "the decoded secret is the file, byte for byte"
fi
if grep -qF "input MACOS_CERTIFICATE_PWD ${#P12_PW} $(printf '%s' "$P12_PW" | shasum -a 256 | cut -c1-64)" "$LOG"; then
  pass "a password with a space, quotes and a backslash arrives as typed"
else
  fail "a password with a space, quotes and a backslash arrives as typed"
fi

# In a real terminal: the prompt is seen, the typed password isn't.
cp "$WORK/new.p12" "$WORK/tty.p12"
OUT=$(PATH="$WORK/bin:$PATH" PROFILE="$WORK/good.profile" GH_MODE=ok FAKE_LOG="$WORK/ttylog" \
  python3 - "$SUT" "$WORK/tty.p12" <<'PY'
import os, pty, sys
pid, fd = pty.fork()
if pid == 0: os.execv("/bin/bash", ["bash", sys.argv[1], sys.argv[2]])
out, sent = b"", False
while True:
    try: b = os.read(fd, 4096)
    except OSError: break
    if not b: break
    out += b
    if not sent and b": " in out: os.write(fd, os.environ["P12_PW"].encode() + b"\n"); sent = True
print(out.decode())
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
PY
)
if [[ $? -eq 0 && "$OUT" == *"Password of this file"*"Done."* ]] && ! grep -qiFf "$WORK/never" <<<"$OUT"; then
  pass "a terminal shows the question and not the password"
else
  fail "a terminal shows the question and not the password"
fi

echo ""
echo "=== replace-signing-secrets.sh: refused before GitHub is asked ==="
run "the other certificate of the same name" old.p12 1 - "isn't the certificate Portty's profile names: export the row that expires $UNTIL"
run "both certificates with their keys" both.p12 1 - "more than one certificate with its key"
run "two certificates for one key" twin.p12 1 - "more than one certificate for its key"
run "a certificate and no key" nokey.p12 1 - "no private key"
run "less than 90 days left" short.p12 1 - "less than 90 days" PROFILE="$WORK/short.profile"
run "an empty file" empty.p12 1 - "is empty"
run "a missing file" missing.p12 1 - "There is no file"
run "no profile" new.p12 1 - "profile" PROFILE="$WORK/none"
GOOD_PW="$P12_PW"
P12_PW="not the password"
run "a wrong password" new.p12 1 - "password doesn't open the file"
P12_PW=""
run "no password" new.p12 1 - "No password"
P12_PW="$GOOD_PW"

echo ""
echo "=== replace-signing-secrets.sh: GitHub fails ==="
AGAIN="run this command again; that is safe"
run "gh isn't installed" new.p12 1 - "$AGAIN" PATH=/usr/bin:/bin
run "gh isn't signed in" new.p12 1 "$LIST" "$AGAIN" GH_MODE=signedout
run "the first secret fails" new.p12 1 "$LIST,$SET1" "$AGAIN" GH_MODE="fail MACOS_CERTIFICATE_PWD"
run "the second secret fails" new.p12 1 "$LIST,$SET1,$SET2" "$AGAIN" GH_MODE="fail MACOS_CERTIFICATE"

echo ""
echo "=== replace-signing-secrets.sh against release.yml ==="
RELEASE="$SCRIPT_DIR/../.github/workflows/release.yml"
# shellcheck disable=SC2016
if grep -qF 'MACOS_CERTIFICATE: ${{ secrets.MACOS_CERTIFICATE }}' "$RELEASE" &&
  grep -qF 'MACOS_CERTIFICATE_PWD: ${{ secrets.MACOS_CERTIFICATE_PWD }}' "$RELEASE" &&
  grep -qF 'echo "$MACOS_CERTIFICATE" | base64 --decode' "$RELEASE" &&
  grep -qE '^ +environment: release$' "$RELEASE"; then
  pass "release.yml reads the same two names, in base64, from the environment release"
else
  fail "release.yml reads the same two names, in base64, from the environment release"
fi

echo ""
echo "=================================="
echo "Results: $PASS passed, $FAIL failed"
echo "=================================="
[[ $FAIL -eq 0 ]]
