#!/usr/bin/env bash
# Get a released recording: download it, check it against its line in recordings/index.tsv and
# unpack it into FOLDER/ID. Usage: recordings/get.sh ID [FOLDER], where FOLDER is .recordings without
# one. FOLDER has to be on the disk of the repository, or the last move is a copy that can stop half way.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
id=${1:-}
# Columns: id fault accepted reason bytes sha256 url bed_sha256. awk, because "read" would take the
# two tabs around an empty reason for one.
line=$(awk -F'\t' -v id="$id" 'NR > 1 && $1 == id {print $6, $7}' "$root/recordings/index.tsv")
[[ -n $line ]] || { echo "usage: $0 ID [FOLDER], an id in recordings/index.tsv; got \"$id\"" >&2; exit 2; }
read -r want url <<<"$line"
into=${2:-$root/.recordings}
dir=$into/$id
[[ ! -e $dir ]] || { echo "$dir is there already. Delete it to get it again." >&2; exit 1; }

# Unpacked next to where it will be, so that a half unpacked folder never has the name of a recording.
mkdir -p "$into" "$root/.tools"
tmp=$(mktemp -d "$root/.tools/get.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --retry 3 -o "$tmp/archive" "$url"
got=$(shasum -a 256 "$tmp/archive" | awk '{print $1}')
[[ $got == "$want" ]] || { echo "sha256 of $url is $got, recordings/index.tsv wants $want" >&2; exit 1; }
mkdir "$tmp/unpacked"
tar -xzf "$tmp/archive" -C "$tmp/unpacked"
mv "$tmp/unpacked" "$dir"
echo "OK: $id is in $dir"
