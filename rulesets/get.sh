#!/usr/bin/env bash
# Put one rule set into .tools/rulesets/NAME and check it against specs/rulesets.tsv.
# A replay reads every file in that folder, so a changed, missing or extra file fails here.
set -euo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/../bed/env.sh"
# So that file names sort the same way on every machine.
export LC_ALL=C

name=${1:-}
pins=$root/specs/rulesets.tsv
want=$(awk -F'\t' -v set="$name" '$1 == set {print $3 "  " $2}' "$pins" | sort -k2)
[[ -n $want ]] || { echo "usage: $0 NAME, a set in $pins; got \"$name\"" >&2; exit 2; }
dir=$root/.tools/rulesets/$name

if [[ $name == stack-defaults ]]; then
  # Made from the chart every time, so that it follows bed/chart.env and bed/values.yaml.
  # One file for each PrometheusRule, named after it and holding its groups.
  get_tools helm yq
  rm -rf "$dir"
  mkdir -p "$dir"
  objects=$(render_chart | yq 'select(.kind == "PrometheusRule")')
  for object in $(yq -N .metadata.name <<<"$objects"); do
    yq -N "select(.metadata.name == \"$object\") | .spec" <<<"$objects" >"$dir/$object.yaml"
  done
else
  mkdir -p "$dir"
  # Only missing files are downloaded. All of them are checked below, old and new.
  awk -F'\t' -v set="$name" '$1 == set {print $2, $4}' "$pins" | while read -r file url; do
    [[ -f $dir/$file ]] && continue
    echo "getting $name/$file from $url" >&2
    curl -fsSL --retry 6 --connect-timeout 20 -o "$dir.part" "$url" # why: see scripts/blindspot.sh
    mv "$dir.part" "$dir/$file"
  done
fi

# With dotglob, "*" also takes a file whose name starts with a dot.
shopt -s dotglob
got=$(cd "$dir" && shasum -a 256 -- *)
# The chart makes many files, so one sha256 of that whole list is pinned, under the file name "*".
[[ $name != stack-defaults ]] || got="$(shasum -a 256 <<<"$got" | awk '{print $1}')  *"
if ! diff <(echo "$want") <(echo "$got") >&2; then
  echo "FAIL: $dir (>) is not what $pins pins (<)." >&2
  echo "If the pins are right, delete that folder and run this again." >&2
  exit 1
fi
echo "OK: $name is in $dir"
