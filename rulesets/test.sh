#!/usr/bin/env bash
# Check both rule sets: the pinned files arrive, they hold as many alert rules as docs/PRD.md
# says, and one byte more in a downloaded file is caught.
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

# The checksum check, on a mistake planted on purpose. The good file is put back afterwards.
file=$root/.tools/rulesets/awesome/etcd-embedded-exporter.yaml
kept=$(mktemp)
cp "$file" "$kept"
trap 'mv "$kept" "$file"' EXIT
echo >>"$file"
if said=$("$root/rulesets/get.sh" awesome 2>&1) || [[ $said != *etcd-embedded-exporter.yaml* ]]; then
  printf 'FAIL: one byte more in %s was not caught:\n%s\n' "$file" "$said" >&2
  exit 1
fi
echo "OK: one byte more in a downloaded file is caught"
