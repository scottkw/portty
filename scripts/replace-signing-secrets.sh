#!/usr/bin/env bash
# scripts/replace-signing-secrets.sh FILE.p12
#
# Puts a new signing certificate on GitHub. FILE is the certificate with its key, exported from
# Keychain Access. The script asks for the file's password, checks that the file holds exactly the
# certificate Portty's profile names, replaces the two secrets that release.yml imports (password
# first, then the file) and deletes the file. A file that fails a check is never sent.
#
# The password and the key go through pipes only: never an argument, the environment or a second file.
# PROFILE names another profile, for the test and the rehearsal.

set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROFILE="${PROFILE:-$ROOT/build/Portty.provisionprofile}"
FILE="${1:-}"
# The system's openssl: a newer one needs an extra option for the form Keychain Access writes.
SSL=/usr/bin/openssl
AGAIN="then run this command again; that is safe."

stop() {
  echo "$1"
  exit 1
}
# p12 OPTION...: openssl on the file as it was read, with the password on file descriptor 3.
p12() {
  printf '%s' "$P12" | base64 -D | $SSL pkcs12 -passin fd:3 "$@" 3< <(printf '%s\n' "$PASSWORD") 2>/dev/null
}
# x509 CERTIFICATE OPTION...: openssl on one certificate, given as base64 without line breaks.
x509() {
  local c="$1"
  shift
  printf '%s' "$c" | base64 -D | $SSL x509 -inform der -noout "$@"
}
until_date() { x509 "$1" -enddate | sed 's/.*=//' | awk '{print $1, $2, $4}'; }
# gh in the project folder, so that it finds Portty's repository from any folder.
github() { (cd "$ROOT" && GH_PROMPT_DISABLED=1 GH_NO_UPDATE_NOTIFIER=1 gh secret "$@" --env release >/dev/null); }

[[ $# -eq 1 ]] || stop "Give the exported file: bash scripts/replace-signing-secrets.sh ~/Downloads/portty-signing.p12"
[[ -f "$FILE" ]] || stop "There is no file $FILE: export it again from Keychain Access, or correct the name."
[[ -s "$FILE" ]] || stop "The file is empty: delete it and export it again from Keychain Access."
WANT=$($SSL smime -verify -noverify -inform der -in "$PROFILE" 2>/dev/null |
  plutil -extract DeveloperCertificates.0 raw -o - -) && [[ -n "$WANT" ]] ||
  stop "Portty's profile can't be read: run this command in the Portty project folder."

IFS= read -rsp "Password of this file (nothing shows while you type): " PASSWORD
echo
[[ -n "$PASSWORD" ]] || stop "No password was typed: run this command again and type the password you made up for the file."
P12=$(base64 -i "$FILE") || stop "The file can't be read: export it again from Keychain Access."

p12 -noout ||
  stop "This password doesn't open the file: run this command again, or export the file again with a password of plain letters and digits."
RIGHT_ROW="export the row that expires $(until_date "$WANT") from Keychain Access, that row alone."
case $(p12 -nocerts -nodes | grep -c '^-----BEGIN .*PRIVATE KEY-----') in
  0) stop "The file holds no private key: choose My Certificates in Keychain Access and $RIGHT_ROW" ;;
  1) ;;
  *) stop "The file holds more than one certificate with its key: $RIGHT_ROW" ;;
esac
KEY=$(p12 -nocerts -nodes | $SSL pkey -pubout 2>/dev/null) || stop "The private key can't be read: $RIGHT_ROW"
CERT=""
while IFS= read -r c; do
  [[ "$(x509 "$c" -pubkey)" == "$KEY" ]] || continue
  [[ -z "$CERT" ]] || stop "The file holds more than one certificate for its key: $RIGHT_ROW"
  CERT="$c"
done < <(p12 -nokeys | awk '/^-----BEGIN CERT/ {c = ""; on = 1; next} /^-----END CERT/ {print c; on = 0} on {c = c $0}')
[[ -n "$CERT" ]] || stop "The file holds no certificate for its private key: $RIGHT_ROW"
[[ "$CERT" == "$WANT" ]] || stop "This isn't the certificate Portty's profile names: $RIGHT_ROW"
x509 "$CERT" -checkend $((90 * 86400)) >/dev/null ||
  stop "This certificate has less than 90 days left: it needs a new certificate and a new profile first."
echo "This is the certificate Portty's profile names, valid until $(until_date "$CERT")."

command -v gh >/dev/null || stop "GitHub's command gh isn't installed: install it, $AGAIN"
github list || stop "GitHub can't be reached or gh isn't signed in: check the connection and gh auth status, $AGAIN"
printf '%s' "$PASSWORD" | github set MACOS_CERTIFICATE_PWD ||
  stop "GitHub didn't take the first secret, nothing was replaced: check the connection, $AGAIN"
printf '%s' "$P12" | github set MACOS_CERTIFICATE ||
  stop "GitHub took only the first of the two secrets: check the connection, $AGAIN"
rm -f -- "$FILE" || stop "Both secrets are replaced, but the file couldn't be deleted: move it to the Trash and empty the Trash."
echo "Done. Both secrets are replaced and the file is deleted."
