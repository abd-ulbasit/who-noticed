#!/usr/bin/env bash
# Check both rule sets: the pinned files arrive, they hold as many alert rules as docs/PRD.md
# says, and mistakes planted on purpose are caught.
set -euo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/../bed/env.sh"
get_tools yq

for pair in stack-defaults:159 awesome:152; do
  name=${pair%:*} want=${pair#*:}
  "$root/rulesets/get.sh" "$name"
  got=$(yq eval-all '[.groups[].rules[] | select(has("alert"))] | length' "$root/.tools/rulesets/$name"/*.yaml)
  [[ $got == "$want" ]] || { echo "FAIL: $name has $got alert rules, want $want" >&2; exit 1; }
  echo "OK: $name has $got alert rules"
done

# The checksum check, on three mistakes planted on purpose. get.sh must refuse each and name it.
tmp=$(mktemp -d)
file=$root/.tools/rulesets/awesome/etcd-embedded-exporter.yaml
# A hidden name, because "*" leaves those out unless get.sh asks for them.
extra=$root/.tools/rulesets/awesome/.extra.yaml
cp "$file" "$tmp/kept"
trap 'cp "$tmp/kept" "$file"; rm -rf "$extra" "$tmp"' EXIT

# Run a get.sh that has to fail with a message holding these words.
refused() {
  local mistake=$1 words=$2 said
  shift 2
  if said=$("$@" 2>&1) || [[ $said != *"$words"* ]]; then
    printf 'FAIL: %s was not caught:\n%s\n' "$mistake" "$said" >&2
    exit 1
  fi
  echo "OK: $mistake is caught"
}

echo >>"$file"
refused "one byte more in a downloaded file" etcd-embedded-exporter.yaml "$root/rulesets/get.sh" awesome
cp "$tmp/kept" "$file"

echo 'groups: []' >"$extra"
refused "an extra file" .extra.yaml "$root/rulesets/get.sh" awesome
rm "$extra"

# stack-defaults is made anew on every call, so its mistake goes into the pin. get.sh reads the
# pins of the repository it is in, so it runs from a copy that holds a wrong one.
cp -R "$root"/{bed,rulesets,scripts,specs} "$tmp"
ln -s "$root/.tools" "$tmp/.tools"
awk -F'\t' -v OFS='\t' '$1 == "stack-defaults" {$3 = "0000"} 1' "$root/specs/rulesets.tsv" >"$tmp/specs/rulesets.tsv"
refused "a wrong pin for stack-defaults" "0000  *" "$tmp/rulesets/get.sh" stack-defaults
