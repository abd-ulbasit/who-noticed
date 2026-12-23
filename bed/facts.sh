#!/usr/bin/env bash
# Compare the default rules with bed/facts.txt: their counts, and a digest of what they say.
# "live" also asks the running Prometheus, and compares its rules with the chart's one by one.
set -euo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/env.sh"

mode=${1:-rendered}
[[ $mode == rendered || $mode == live ]] || { echo "usage: $0 [live]" >&2; exit 2; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Both sources are turned into the same list: {type, name, expr, severity, seconds}.
get_tools helm jq yq
chart_file=$(chart)
helm template "$RELEASE" "$chart_file" --namespace "$NAMESPACE" --kube-version 1.37.0 \
  --values "$root/bed/values.yaml" >"$tmp/chart.yaml"
yq eval-all -o=json '[select(.kind == "PrometheusRule") | .spec.groups[].rules[]]' "$tmp/chart.yaml" |
  jq 'def seconds: [scan("([0-9]+)([hms])") | (.[0] | tonumber) * {h: 3600, m: 60, s: 1}[.[1]]] | add // 0;
      map({type: (if .alert then "alerting" else "recording" end), name: (.alert // .record), expr,
           severity: (.labels.severity // "none"), seconds: ((.for // "0s") | seconds)})' >"$tmp/rendered.json"

rules=$tmp/rendered.json
if [[ $mode == live ]]; then
  get_tools kubectl
  rules=$tmp/live.json
  prom rules |
    jq '[.data.groups[].rules[] | {type, name, expr: .query,
         severity: (.labels.severity // "none"), seconds: (.duration // 0)}]' >"$rules"
fi

jq -r -f "$root/bed/facts.jq" "$rules" >"$tmp/facts.txt"
# One line per rule, sorted, so the digest changes when a rule changes but not when one moves.
jq -c '.[] | [.type, .name, .expr, .severity, .seconds]' "$tmp/rendered.json" | LC_ALL=C sort >"$tmp/digest.in"
echo "sha256 of the chart's rules: $(sha256 "$tmp/digest.in")" >>"$tmp/facts.txt"
cat "$tmp/facts.txt"
if ! diff -u "$root/bed/facts.txt" "$tmp/facts.txt"; then
  echo "FAIL: the rules differ from bed/facts.txt" >&2
  exit 1
fi
echo "OK: same as bed/facts.txt"

[[ $mode == live ]] || exit 0

# Prometheus rewrites each expression when it loads it. So both sides are passed through
# its own formatter before they are compared.
formatted() {
  local rule expr
  jq -c '.[]' "$1" | while read -r rule; do
    expr=$(jq -r .expr <<<"$rule")
    expr=$(prom format_query --get --data-urlencode "query=$expr" | jq -r .data) || exit 1
    jq -c --arg expr "$expr" '[.type, .name, $expr, .severity, .seconds]' <<<"$rule"
  done | LC_ALL=C sort
}
formatted "$tmp/rendered.json" >"$tmp/want"
formatted "$tmp/live.json" >"$tmp/got"
if ! diff "$tmp/want" "$tmp/got"; then
  echo "FAIL: the running rules (>) differ from the chart's rules (<)" >&2
  exit 1
fi
echo "OK: the $(wc -l <"$tmp/got" | tr -d ' ') running rules are the chart's rules"
