#!/usr/bin/env bash
# Plant wrong pins of promtool and see bed/facts.sh catch each one, on a copy of the files.
# It is not in bed/: a new file there would change the checksum of the test bed.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$root/.tools" "$tmp/scripts"
cp -R "$root/bed" "$tmp/bed"
cp "$root/scripts/get-tools.sh" "$tmp/scripts/"
ln -s "$root/.tools" "$tmp/.tools"

failed=0
plant() { # what is wrong, and the sed that makes it so
  sed -E "$2" "$root/scripts/tools.txt" >"$tmp/scripts/tools.txt"
  if cmp -s "$root/scripts/tools.txt" "$tmp/scripts/tools.txt"; then
    echo "FAIL: $1: nothing was planted" >&2
  elif "$tmp/bed/facts.sh" >"$tmp/out" 2>&1; then
    echo "FAIL: $1: bed/facts.sh passed" >&2
  elif ! grep -q "does not pin promtool" "$tmp/out"; then
    echo "FAIL: $1: bed/facts.sh failed for another reason:" >&2
    cat "$tmp/out" >&2
  else
    echo "OK: bed/facts.sh fails on $1"
    return
  fi
  failed=1
}

plant "another version of promtool" '/^promtool /s/[0-9]+\.[0-9]+\.[0-9]+/0.0.0/g'
plant "another version on one platform" '/^promtool linux-amd64 /s/[0-9]+\.[0-9]+\.[0-9]+/0.0.0/g'
plant "a platform without promtool" '/^promtool darwin-arm64 /d'
exit "$failed"
