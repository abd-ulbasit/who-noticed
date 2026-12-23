#!/usr/bin/env bash
# Try scripts/check-text.sh on made-up files. A copy of the script runs in an empty git folder, so
# the files made here are all it can find. The words it must catch are put together while this runs,
# so that this file passes the check itself.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
# A UTF-8 locale, as a user has. In it, grep can miss a line that holds a broken UTF-8 byte. Only a
# locale this machine has: for another, bash warns, and the warning lands in the compared output.
utf8=$(locale -a | grep -ixE '(en_US|C)\.utf-?8' | head -n 1) || true
export LC_ALL=${utf8:-C}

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
# As on a Linux runner.
linux_home_path=$(printf '/%s/someone' home)
email=$(printf 'someone%sexample.com' @)
token=$(printf 'AKIA%016d' 0)

failed=0
# expect <case> <status> <output> [file...]
expect() {
  local name=$1 want_status=$2 want=$3 out status=0
  shift 3
  # Started from another folder: a path is from the repository root, wherever the caller stands.
  # No input, so that a check that reads standard input instead of a file says OK and fails here.
  out=$(cd "$tmp" && repo/scripts/check-text.sh "$@" 2>&1 </dev/null) || status=$?
  [[ $status == "$want_status" && $out == "$want" ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$name" "$status" "$out" >&2
  failed=1
}

# Without arguments: every file git does not ignore, but not LICENSE and not binary files.
echo "$email" >"$repo/LICENSE"
printf 'a\0b %s\n' "$email" >"$repo/binary"
echo clean >"$repo/sub/note"
echo ignored >"$repo/.gitignore"
echo "$email" >"$repo/ignored"
expect "clean folder" 0 "OK: text check, 4 files"
# The em dash is not ASCII, and grep must not take its file for a binary one in the C locale.
echo "$em_dash" >"$repo/sub/note"
expect "em dash in the folder" 1 $'FAIL: em dash in:\nsub/note:1'
printf '%s\377\n' "$email" >"$repo/sub/note"
expect "a broken UTF-8 byte in the folder" 1 $'FAIL: email address in:\nsub/note:1'
echo "$email" >"$repo/sub/note"
expect "bad file in the folder" 1 $'FAIL: email address in:\nsub/note:1'
# To grep, "-" is standard input.
echo clean >"$repo/sub/note"
echo "$email" >"$repo/-"
expect "a file named - in the folder" 1 $'FAIL: email address in:\n./-:1'
echo "$email" >"$repo/sub/note"

# With arguments: these files and no others. sub/note stays bad for the first two cases.
out=$tmp/outside/file
echo '{}' >"$repo/clean.json"
expect "only the named file is read" 0 "OK: text check, 1 files" clean.json
expect "path from the repository root" 1 $'FAIL: email address in:\nsub/note:1' sub/note
for bad in "em dash|$em_dash" "home path|$home_path" "home path|$linux_home_path" "email address|$email" "token or key|$token"; do
  printf 'a clean line\n%s\n' "${bad#*|}" >"$out"
  expect "${bad%%|*} outside git" 1 "FAIL: ${bad%%|*} in:"$'\n'"$out:2" "$out"
done
echo "$home_path" >"$out"
expect "a bad file among clean ones" 1 $'FAIL: home path in:\n'"$out:1" clean.json "$out" scripts/check-text.sh
expect "a file named -, when named" 1 $'FAIL: email address in:\n./-:1' -
# A name that starts with a dash is not an option.
echo "$email" >"$repo/-v"
expect "a file named -v" 1 $'FAIL: email address in:\n./-v:1' -v
expect "LICENSE, when named" 1 $'FAIL: email address in:\nLICENSE:1' LICENSE
expect "a file with a NUL byte" 1 $'FAIL: email address in:\nbinary:1' binary
printf 'a\377b %s\n' "$home_path" >"$out"
expect "a line with a broken UTF-8 byte" 1 $'FAIL: home path in:\n'"$out:1" "$out"

# One made-up value of each kind of token or key.
a=$(printf 'a%.0s' {1..40})
rsa_key=$(printf -- '-----BEGIN %s KEY' 'RSA PRIVATE')
# The PKCS#8 header names no kind of key.
plain_key=$(printf -- '-----BEGIN %s KEY' 'PRIVATE')
values=("$token" "ASIA${token#AKIA}" "github_pat_$a" "sk-$a" "AIza$a" "$rsa_key" "$plain_key")
for kind in p o u s r; do values+=("gh${kind}_${a:0:30}"); done
for kind in a b p r s; do values+=("xox${kind}-$a"); done
# The form of GitHub App and Actions tokens since 2026, ghs_APPID_JWT. Its parts are cut short, so
# that the underscore, the dots and the dash are all needed to reach the length the check asks for.
values+=("ghs_1234567_eyJ${a:0:4}.eyJ${a:0:4}.${a:0:2}-${a:0:20}")
for value in "${values[@]}"; do
  echo "$value" >"$out"
  expect "token or key $value" 1 $'FAIL: token or key in:\n'"$out:1" "$out"
done
# In a JSON string a line break or a tab is a backslash and a letter.
for letter in n r t; do
  printf '{"output":"key:\\%ssk-%s"}\n' "$letter" "$a" >"$out"
  expect "sk- after \\$letter in JSON" 1 $'FAIL: token or key in:\n'"$out:1" "$out"
done
printf 'disk-%s {"output":"\\ndisk-%s"}\n' "$a" "$a" >"$out"
expect "sk- inside a word" 0 "OK: text check, 1 files" "$out"

# A grep or a cut that fails is an error, not "nothing found". Each is played by a stand-in that only
# fails, because chmod does not stop root from reading a file.
for tool in grep:2 cut:1; do
  dir=$tmp/failing-${tool%:*}
  mkdir "$dir"
  printf '#!/bin/sh\nexit %s\n' "${tool#*:}" >"$dir/${tool%:*}"
  chmod +x "$dir/${tool%:*}"
  PATH=$dir:$PATH expect "a failing ${tool%:*}" 1 "grep or cut failed on the em dash check" clean.json
done

# A name that is no file is an error, also beside a good one.
expect "missing file" 1 "FAIL: not a file: nope" clean.json nope
expect "folder" 1 "FAIL: not a file: sub" sub
expect "empty name" 1 "FAIL: not a file: " ""

((failed == 0)) || exit 1
ok=1
echo "OK: check-text.sh on made-up files"
