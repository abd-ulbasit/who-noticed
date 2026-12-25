#!/usr/bin/env bash
# Check specs/blindspot.tsv, the list of BlindSpot's files that specs/README.md compares us with.
# A wrong list would compare us with other files than the ones written down before our runs.
# Usage: blindspot.sh [FILE]             its form: the header, which lines, each path once. No network.
#        blindspot.sh --download [FILE]  also get each file at the pinned commit and compare its sha256.
#        blindspot.sh --keep DIR [FILE]  the same, and leave the files in DIR, for "noticed compare -files DIR".
#                                        DIR/rules-yaml gets their rule file with the ending .yaml.
# DIR and FILE are taken from the root of the repository.
set -euo pipefail
cd "$(dirname "$0")/.."
export LC_ALL=C # so that "sort" gives the same order on every machine

download=
keep=
case ${1:-} in
--download)
  download=1
  shift
  ;;
--keep)
  download=1
  keep=${2:?--keep needs a folder}
  shift 2
  ;;
esac
file=${1:-specs/blindspot.tsv}
commit=2dbac924598d4c1543d4faf3c090f9a549ec04ef

fail() {
  echo "FAIL: $file: $1" >&2
  exit 1
}

header="# BlindSpot's files that README.md compares us with. Columns, separated by tabs.
# From https://github.com/aymen-nasri/blindspot (Apache-2.0) at commit $commit.
$(printf 'fault\tset\tpath\tsha256')"
[[ $(head -n 3 "$file") == "$header" ]] || fail "the header is not the one in this script"
rows=$(tail -n +4 "$file")

bad=$(awk -F'\t' 'NF != 4 || length($4) != 64 || $4 ~ /[^0-9a-f]/' <<<"$rows")
[[ -z $bad ]] || fail "not four columns that end in a sha256 of 64 hex digits:"$'\n'"$bad"
twice=$(cut -f3 <<<"$rows" | sort | uniq -d)
[[ -z $twice ]] || fail "these paths are there twice:"$'\n'"$twice"

# How many lines there are of each fault, set and file: 15 result files, 2 fault files, 1 rule file.
# "N" stands for a trial number from 1 to 5. Each path is there once, so five such lines are trials 1 to 5.
want="1 - stack-defaults+blindspot rules/blindspot.rules.yml
1 07 - faults/control-plane/webhook-down.yaml
5 07 stack-defaults results/v0.2/webhook-down-N.json
5 07 stack-defaults+blindspot results/v0.5/webhook-down-N.json
1 17 - faults/nodes/kubelet-stopped.yaml
5 17 stack-defaults results/v0.3/kubelet-stopped-N.json"
got=$(awk -F'\t' '{sub("-[1-5][.]json$", "-N.json", $3); print $1, $2, $3}' <<<"$rows" |
  sort | uniq -c | awk '{$1 = $1} 1')
diff <(echo "$want") <(echo "$got") >&2 ||
  fail "these lines are not there (<) or should not be (>): count, fault, set, file"
echo "OK: $file has the header and the right lines"
[[ -n $download ]] || exit 0

archive=$(mktemp)
made=
trap 'rm -rf "$archive" ${made:+"$made"}' EXIT
if [[ -n $keep ]]; then
  dir=$keep
  mkdir -p "$dir"
  # A copy and a list of checksums from before must not stand for this download.
  rm -f "$dir/rules-yaml/blindspot.rules.yaml" "$dir/sha256sums"
else
  made=$(mktemp -d)
  dir=$made
fi
# One archive of that commit, and not file after file. "make check" needs the 18 files twice, and GitHub's
# server for single files has answered 503 for minutes when it was asked that often.
# 8 tries again wait about four minutes (1+2+4+...+128 s). A server that does not answer at all would hold each
# try for 5 minutes without the timeout.
curl -fsSL --retry 8 --connect-timeout 20 -o "$archive" \
  "https://codeload.github.com/aymen-nasri/blindspot/tar.gz/$commit" ||
  fail "cannot get the archive of commit $commit from codeload.github.com"
# Only the files of the list are taken out. One that is not in the archive stops this.
paths=()
while IFS=$'\t' read -r _ _ path sha; do
  paths+=("blindspot-$commit/$path")
  echo "$sha  $path" >>"$dir/sha256sums"
done <<<"$rows"
tar -xzf "$archive" -C "$dir" --strip-components 1 "${paths[@]}" ||
  fail "cannot take the listed files out of the archive of commit $commit"
(cd "$dir" && shasum -a 256 -c sha256sums) || fail "a file at commit $commit has another sha256"
[[ -n $keep ]] || exit 0
# Replay reads only *.yaml, and refuses a folder that has a .yml file. So the copy has a folder of its own.
mkdir -p "$dir/rules-yaml"
cp "$dir/rules/blindspot.rules.yml" "$dir/rules-yaml/blindspot.rules.yaml"
