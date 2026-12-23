#!/usr/bin/env bash
# Print one line for recordings/index.tsv for each run in DIR, which holds what the recorder left:
# ID.tar.gz and ID.json. URL is where the archives are released. Usage: index-lines.sh DIR URL
# Rejected runs get a line too: they are kept and listed. Before any line, every manifest and every
# ID.json, which are published, must pass the text check. One bad run stops all of them.
# The last column is the bed_sha256 of the run's manifest: later runs are selected by bed with it.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
dir=${1:?usage: index-lines.sh DIR URL}
url=${2:?usage: index-lines.sh DIR URL}
fail() { echo "FAIL: $1" >&2; exit 1; }
# In the workflow there is no DIR at all when no run left an archive.
[[ -d $dir ]] || fail "no archive in $dir"
dir=$(cd "$dir" && pwd)
"$root/scripts/get-tools.sh" jq

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

shopt -s nullglob
archives=("$dir"/*.tar.gz)
reports=("$dir"/*.json)
((${#archives[@]})) || fail "no archive in $dir"
((${#archives[@]} == ${#reports[@]})) || fail "${#archives[@]} archives and ${#reports[@]} files ID.json in $dir"

manifests=()
for report in "${reports[@]}"; do
  name=$(basename "$report" .json)
  archive=$dir/$name.tar.gz
  [[ -f $archive ]] || fail "no archive for $name.json"
  # get.sh refuses a download that does not have the sha256 of the index, which is this one.
  [[ $(shasum -a 256 "$archive" | awk '{print $1}') == "$("$root/.tools/bin/jq" -r .sha256 "$report")" ]] ||
    fail "the sha256 of $name.tar.gz is not the one in $name.json"
  mkdir "$tmp/$name"
  tar -xzf "$archive" -C "$tmp/$name" manifest.json
  "$root/.tools/bin/jq" -e '.bed_sha256 | strings | length > 0' "$tmp/$name/manifest.json" >/dev/null ||
    fail "no bed_sha256 in the manifest of $name"
  manifests+=("$tmp/$name/manifest.json")
done
"$root/scripts/check-text.sh" "${manifests[@]}" "${reports[@]}" >&2

# @tsv writes a tab or a line break inside a problem as \t or \n, so a run stays one line.
for report in "${reports[@]}"; do
  # shellcheck disable=SC2016 # $url and $manifest are variables of jq
  "$root/.tools/bin/jq" -r --arg url "$url" --slurpfile manifest "$tmp/$(basename "$report" .json)/manifest.json" \
    '[.id, .fault, (if .accepted then "yes" else "no" end), (.problems | join("; ")), .bytes, .sha256,
    "\($url)/\(.archive)", $manifest[0].bed_sha256] | @tsv' "$report"
done
