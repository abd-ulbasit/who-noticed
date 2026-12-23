#!/usr/bin/env bash
# Try the scripts of the recordings on made-up runs, without a network: the lines for the index,
# then getting a recording back from a file URL with those lines, and what the workflow hides.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

# expect <case> <status> <text the output must hold> command...
failed=0
expect() {
  local name=$1 want_status=$2 want=$3 out status=0
  shift 3
  out=$("$@" 2>&1) || status=$?
  [[ $status == "$want_status" && $out == *"$want"* ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$name" "$status" "$out" >&2
  failed=1
}

# run <folder> <id> <accepted> <problems as JSON> [text in the manifest]: what the recorder leaves.
run() {
  local dir=$1 id=$2 files=$tmp/files/$2
  mkdir -p "$dir" "$files"
  printf '{"id":"%s","output":"%s"}\n' "$id" "${5:-fine}" >"$files/manifest.json"
  tar -czf "$dir/$id.tar.gz" -C "$files" manifest.json
  printf '{"format":1,"id":"%s","fault":"02","trial":false,"accepted":%s,"problems":%s,"archive":"%s.tar.gz","bytes":7,"sha256":"%s"}\n' \
    "$id" "$3" "$4" "$id" "$(shasum -a 256 "$dir/$id.tar.gz" | awk '{print $1}')" >"$dir/$id.json"
}
sum() { shasum -a 256 "$1" | awk '{print $1}'; }

release=$tmp/release
run "$release" 02-good true '[]'
run "$release" 02-rejected false '["the first problem","a second\none\twith a tab"]'
index=$root/recordings/index-lines.sh
index_lines=$("$index" "$release" "file://$release" 2>/dev/null) || index_lines="status $?"
want=$(printf '02-good\t02\tyes\t\t7\t%s\tfile://%s/02-good.tar.gz\n' "$(sum "$release/02-good.tar.gz")" "$release"
  printf '02-rejected\t02\tno\tthe first problem; a second\\none\\twith a tab\t7\t%s\tfile://%s/02-rejected.tar.gz' \
    "$(sum "$release/02-rejected.tar.gz")" "$release")
[[ $index_lines == "$want" ]] || { printf 'FAIL: the lines of two runs:\n%s\n' "$index_lines" >&2; failed=1; }

# refused <case> <folder> <message>: what must stop the publish job. It may not print a line.
refused() {
  local name=$1 out status=0
  out=$("$index" "$2" url 2>"$tmp/said") || status=$?
  [[ $status == 1 && -z $out && $(cat "$tmp/said") == *"$3"* ]] && return
  printf 'FAIL: %s: status %s, lines:\n%s\nmessages:\n%s\n' "$name" "$status" "$out" "$(cat "$tmp/said")" >&2
  failed=1
}
empty=$tmp/empty && mkdir "$empty"
refused "no archive" "$empty" "FAIL: no archive in $empty"
# The home path and the address are put together here, so that this file passes the text check.
run "$tmp/home" 02-home true '[]' "$(printf '/%s/someone' Users)"
refused "a home path in a manifest" "$tmp/home" "FAIL: home path in:"
run "$tmp/mail" 02-mail false "$(printf '["ask someone%sexample.com"]' @)"
refused "an address in ID.json" "$tmp/mail" "FAIL: email address in:"
run "$tmp/changed" 02-changed true '[]'
echo >>"$tmp/changed/02-changed.tar.gz"
refused "an archive that is not the one ID.json names" "$tmp/changed" "FAIL: the sha256 of 02-changed.tar.gz"
run "$tmp/half" 02-half true '[]'
run "$tmp/half" 02-other true '[]'
rm "$tmp/half/02-other.json"
refused "an archive without its ID.json" "$tmp/half" "FAIL: 2 archives and 1 files ID.json"
rm "$tmp/half/02-half.tar.gz"
refused "an ID.json without its archive" "$tmp/half" "FAIL: no archive for 02-half.json"

# get.sh reads the index of the repository it is in, so it runs from a copy.
repo=$tmp/repo
mkdir -p "$repo/recordings"
cp "$root/recordings/get.sh" "$repo/recordings/"
{ cat "$root/recordings/index.tsv" && echo "$index_lines"; } >"$repo/recordings/index.tsv"
get=$repo/recordings/get.sh
expect "get a recording" 0 "OK: 02-good is in" "$get" 02-good
cmp -s "$repo/.recordings/02-good/manifest.json" "$tmp/files/02-good/manifest.json" ||
  { echo "FAIL: get a recording: not the manifest that was released" >&2; failed=1; }
expect "a recording that is there already" 1 "is there already" "$get" 02-good
expect "an id that is not in the index" 2 'got "02-nothing"' "$get" 02-nothing
expect "the header of the index" 2 'got "id"' "$get" id
# Another archive under the same name: only the checksum of the index can tell.
cp "$release/02-good.tar.gz" "$release/02-rejected.tar.gz"
expect "a wrong checksum" 1 "recordings/index.tsv wants" "$get" 02-rejected
[[ ! -e $repo/.recordings/02-rejected ]] || { echo "FAIL: a wrong checksum: the folder is there" >&2; failed=1; }

# The recorder and bed/healthy.sh name alerts while they wait for a healthy bed. The logs of the
# workflow are public.
printf '12:00:00 not healthy yet: alert pending: MadeUpName; alert firing: Other_1; pod not ready: a/b\n' >"$tmp/log"
hidden=$("$root/recordings/hide-alerts.sh" <"$tmp/log")
want="12:00:00 not healthy yet: alert pending: (name hidden); alert firing: (name hidden); pod not ready: a/b"
[[ $hidden == "$want" ]] || { printf 'FAIL: names of alerts are not hidden:\n%s\n' "$hidden" >&2; failed=1; }

((failed == 0)) || exit 1
ok=1
echo "OK: recordings"
