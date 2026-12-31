#!/usr/bin/env bash
# notices.sh: writes THIRD_PARTY_NOTICES.txt, the licence texts of everything that goes into Portty.app: the Go
# modules of the release build, Go itself, and the page's runtime packages (web/vendor/xterm has the same ones).
# Reads the module cache and frontend/node_modules only. Fails when a licence is missing.
set -euo pipefail
export LC_ALL=C GOPROXY=off GOOS=darwin GOARCH=arm64 CGO_ENABLED=1
cd "$(dirname "${BASH_SOURCE[0]}")/.."
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# entry NAME FILE...: one part, with its licence files
entry() {
  local name=$1 f
  shift
  [[ $# -gt 0 ]] || { echo "ERROR: no licence file for $name" >&2; exit 1; }
  {
    printf '\n%s\n%s\n%s\n' "$BAR" "$name" "$BAR"
    for f in "$@"; do
      [[ -s "$f" ]] || { echo "ERROR: no licence text in $f for $name" >&2; exit 1; }
      printf '\n'
      tr -d '\r' <"$f"
      printf '\n'
    done
  } >"$WORK/$(printf %s "$name" | tr '/' '~').entry"
}
BAR='================================================================'

# licences DIR: the licence and NOTICE files right in it
licences() {
  find "$1" -maxdepth 1 -type f ! -name '*.go' \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'notice*' \) | sort
}

# Go modules, with the licences of folders inside them that are linked too.
TAGS=desktop,production,wailsassets # what `wails build -tags wailsassets` adds up to
go list -deps -tags "$TAGS" -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}{{"\t"}}{{.Module.Dir}}{{"\t"}}{{.Dir}}{{end}}{{end}}' . |
  sed '/^$/d' | sort -u >"$WORK/packages"
[[ -s "$WORK/packages" ]] || { echo "ERROR: go list found no module" >&2; exit 1; }
cut -f1,2 "$WORK/packages" | sort -u >"$WORK/modules"
while IFS=$'\t' read -r module root; do
  while IFS=$'\t' read -r _ _ dir; do
    while [[ "$dir" == "$root"/* ]]; do
      licences "$dir"
      dir=$(dirname "$dir")
    done
  done < <(awk -F'\t' -v m="$module" '$1 == m' "$WORK/packages") | sort -u >"$WORK/inner"
  files=()
  while IFS= read -r f; do files+=("$f"); done < <(
    licences "$root"
    find "$root/LICENSES" -name 'BSD*' 2>/dev/null | sort # pion: single files of some modules
    cat "$WORK/inner"
  )
  [[ -n "$(licences "$root")" ]] || files=()
  entry "$module" ${files[@]+"${files[@]}"}
done <"$WORK/modules"
entry "The Go standard library" "$(go env GOROOT)/LICENSE"

# The page's packages, and what those need in turn. pnpm puts a package's dependencies beside it.
deps() { node -p 'Object.keys(require(process.argv[1]).dependencies ?? {}).join("\n")' "$1/package.json"; }
XTERM=frontend/node_modules/@xterm
npm() { # NAME DIR
  local name=$1 dir files=() f dep
  dir=$(cd "$2" && pwd -P)
  while IFS= read -r f; do
    [[ "$name $f" == dompurify*-MPL ]] || files+=("$f") # Apache-2.0 or MPL-2.0: Portty takes Apache-2.0
  done < <(licences "$dir")
  if [[ "$name" == @xterm/addon-serialize && ${#files[@]} == 0 ]]; then
    files=("$XTERM/xterm/LICENSE") # MIT, from the same repository, but shipped without the text
  fi
  entry "$name" ${files[@]+"${files[@]}"}
  while IFS= read -r dep; do
    [[ -z "$dep" ]] || npm "$dep" "${dir%/"$name"}/$dep"
  done < <(deps "$dir")
}
while IFS= read -r name; do npm "$name" "frontend/node_modules/$name"; done < <(deps "$PWD/frontend")

# What the xterm packages bundle without its licence file. Their source maps have the copyright lines, all MIT.
MIT=$(sed -n '/^Permission is hereby granted/,$p' "$XTERM/xterm/LICENSE")
bundled() { # NAME PATTERN
  local lines
  lines=$(grep -ohE "$2" "$XTERM"/*/lib/*.js.map | sort -u) || true
  [[ -n "$lines" && -n "$MIT" ]] || { echo "ERROR: no copyright line for $1" >&2; exit 1; }
  printf '%s\n\n%s\n' "$lines" "$MIT" >"$WORK/bundled"
  entry "$1" "$WORK/bundled"
}
bundled "sixel (in @xterm/addon-image)" 'Copyright \(c\) [0-9]+ Joerg Breitbart'
bundled "Visual Studio Code (parts of it in @xterm/xterm and its add-ons)" 'Copyright \(c\) Microsoft Corporation'
# inwasm has no copyright line there; this one is from the LICENSE in github.com/jerch/inwasm (MIT, read 2026-12-31).
printf '%s\n\n%s\n' 'Copyright (c) 2022, 2026 Joerg Breitbart' "$MIT" >"$WORK/bundled"
entry "inwasm (in @xterm/addon-image)" "$WORK/bundled"

{
  echo 'Portty is under the MIT licence (see LICENSE in its source).'
  echo 'These parts of it come with their own licences:'
  cat "$WORK"/*.entry
} >"$WORK/all"
mv "$WORK/all" THIRD_PARTY_NOTICES.txt
