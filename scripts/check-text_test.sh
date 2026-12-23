#!/usr/bin/env bash
# Try scripts/check-text.sh on made-up files. A copy of the script runs in an empty git folder, so
# the files made here are all it can find. The words it must catch are put together while this runs,
# so that this file passes the check itself.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
# The usual locale of a user. In it, grep does not match a line that holds a broken UTF-8 byte.
export LC_ALL=en_US.UTF-8

tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
repo=$tmp/repo
mkdir -p "$repo/scripts" "$repo/sub" "$tmp/outside"
cp "$root/scripts/check-text.sh" "$repo/scripts/"
git init -q "$repo"

em_dash=$(printf '\xe2\x80\x94')
home_path=$(printf '/%s/someone' Users)
email=$(printf 'someone%sexample.com' @)
token=$(printf 'AKIA%016d' 0)

failed=0
# expect <case> <status> <output> [file...]
expect() {
  local name=$1 want_status=$2 want=$3 out status=0
  shift 3
  # Started from another folder: a path is from the repository root, wherever the caller stands.
  out=$(cd "$tmp" && repo/scripts/check-text.sh "$@" 2>&1) || status=$?
  [[ $status == "$want_status" && $out == "$want" ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$name" "$status" "$out" >&2
  failed=1
}

# Without arguments: every file git does not ignore, but not LICENSE and not binary files.
echo "$email" >"$repo/LICENSE"
printf 'a\0b %s\n' "$email" >"$repo/binary"
echo clean >"$repo/sub/note"
expect "clean folder" 0 "OK: text check, 3 files"
echo "$email" >"$repo/sub/note"
expect "bad file in the folder" 1 $'FAIL: email address in:\nsub/note:1'

# With arguments: these files and no others. sub/note stays bad for the first two cases.
out=$tmp/outside/file
echo '{}' >"$repo/clean.json"
expect "only the named file is read" 0 "OK: text check, 1 files" clean.json
expect "path from the repository root" 1 $'FAIL: email address in:\nsub/note:1' sub/note
for bad in "em dash|$em_dash" "home path|$home_path" "email address|$email" "token or key|$token"; do
  printf 'a clean line\n%s\n' "${bad#*|}" >"$out"
  expect "${bad%%|*} outside git" 1 "FAIL: ${bad%%|*} in:"$'\n'"$out:2" "$out"
done
echo "$home_path" >"$out"
expect "a bad file among clean ones" 1 $'FAIL: home path in:\n'"$out:1" clean.json "$out" scripts/check-text.sh
expect "LICENSE, when named" 1 $'FAIL: email address in:\nLICENSE:1' LICENSE
expect "a file with a NUL byte" 1 $'FAIL: email address in:\nbinary:1' binary
printf 'a\377b %s\n' "$home_path" >"$out"
expect "a line with a broken UTF-8 byte" 1 $'FAIL: home path in:\n'"$out:1" "$out"

# A name that is no file is an error, also beside a good one.
expect "missing file" 1 "FAIL: not a file: nope" clean.json nope
expect "folder" 1 "FAIL: not a file: sub" sub
expect "empty name" 1 "FAIL: not a file: " ""

((failed == 0)) || exit 1
ok=1
echo "OK: check-text.sh on made-up files"
