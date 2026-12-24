#!/usr/bin/env bash
# Try bed/healthy.sh on made-up answers, without a cluster. It copies env.sh and healthy.sh into
# an empty folder and gives them a kubectl and a curl that print those answers.
# Each case spoils one healthy answer and names the status and the lines that must come out.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
"$root/scripts/get-tools.sh" jq

tmp=$(mktemp -d)
# Only the last line sets "ok". The bash of macOS ends with status 0 after an unbound variable
# when an EXIT trap is set, so without this a test that broke halfway would count as passed.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
mkdir -p "$tmp/bed" "$tmp/scripts" "$tmp/.tools/bin" "$tmp/healthy" "$tmp/answers"
cp "$root/bed/env.sh" "$root/bed/healthy.sh" "$tmp/bed/"
ln -s "$root/.tools/bin/jq" "$tmp/.tools/bin/jq"
# shellcheck disable=SC2016 # the stub reads NO_TOOLS when it runs, not now
printf '#!/bin/sh\nexit "${NO_TOOLS:-0}"\n' >"$tmp/scripts/get-tools.sh"
# A missing answer makes "cat" fail, as a server that does not answer makes curl and kubectl fail.
cat >"$tmp/.tools/bin/curl" <<'END'
#!/bin/sh
case "$*" in
  *targets*) cat "$ANSWERS/targets.json" ;;
  */alerts) cat "$ANSWERS/alerts.json" ;;
  *) exit 22 ;;
esac
END
# Only the exact question gets an answer: the script cannot judge what it did not ask for.
cat >"$tmp/.tools/bin/kubectl" <<'END'
#!/bin/sh
case "$*" in
  "--namespace monitoring get servicemonitors -o json") cat "$ANSWERS/monitors.json" ;;
  "get nodes,pods,deployments,statefulsets,daemonsets,cronjobs,apiservices --all-namespaces -o json") cat "$ANSWERS/cluster.json" ;;
  *) exit 1 ;;
esac
END
chmod +x "$tmp/scripts/get-tools.sh" "$tmp/.tools/bin/curl" "$tmp/.tools/bin/kubectl"

cat >"$tmp/healthy/targets.json" <<'END'
{"data":{"activeTargets":[
  {"scrapePool":"serviceMonitor/monitoring/a/0","health":"up","lastError":""},
  {"scrapePool":"serviceMonitor/monitoring/b/0","health":"up","lastError":""}
]}}
END
echo '{"data":{"alerts":[{"state":"firing","labels":{"alertname":"Watchdog"}}]}}' >"$tmp/healthy/alerts.json"
echo '{"items":[{"metadata":{"name":"a"}},{"metadata":{"name":"b"}}]}' >"$tmp/healthy/monitors.json"
# Nodes and Pods have other conditions beside Ready, and those can be True while Ready is not.
# The APIService's "Other" is made up: it is there so that healthy.sh must look at the type.
cat >"$tmp/healthy/cluster.json" <<'END'
{"items":[
  {"kind":"Node","metadata":{"name":"n"},"status":{"conditions":[{"type":"MemoryPressure","status":"False"},{"type":"Ready","status":"True"}]}},
  {"kind":"Pod","metadata":{"namespace":"s","name":"p"},"status":{"phase":"Running","conditions":[{"type":"PodScheduled","status":"True"},{"type":"Ready","status":"True"}]}},
  {"kind":"Pod","metadata":{"namespace":"shop","name":"report-1"},"status":{"phase":"Succeeded"}},
  {"kind":"Deployment","metadata":{"namespace":"s","name":"d"},"spec":{"replicas":1},"status":{"readyReplicas":1}},
  {"kind":"DaemonSet","metadata":{"namespace":"s","name":"ds"},"status":{"numberReady":2}},
  {"kind":"CronJob","metadata":{"namespace":"shop","name":"report"},"status":{"lastSuccessfulTime":"2000-01-01T00:00:00Z"}},
  {"kind":"Node","metadata":{"name":"m"},"status":{"conditions":[{"type":"MemoryPressure","status":"False"},{"type":"Ready","status":"True"}]}},
  {"kind":"APIService","metadata":{"name":"v1.x"},"status":{"conditions":[{"type":"Other","status":"True"},{"type":"Available","status":"True"}]}}
]}
END

failed=0
# expect <case> <status> <output> [<answer to spoil> <jq filter, or "gone" or "garbage">]
expect() {
  local out status=0
  rm -f "$tmp/answers/"*
  cp "$tmp/healthy/"* "$tmp/answers/"
  case ${5-} in
    '') ;;
    gone) rm "$tmp/answers/$4.json" ;;
    garbage) echo 'no JSON' >"$tmp/answers/$4.json" ;;
    *) jq "$5" "$tmp/healthy/$4.json" >"$tmp/answers/$4.json" ;;
  esac
  out=$(ANSWERS=$tmp/answers "$tmp/bed/healthy.sh" 2>/dev/null) || status=$?
  # A status of 2 means "could not look". The words that explain it may change.
  [[ $2 == 2 ]] && out=
  [[ $status == "$2" && $out == "$3" ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}

no_cronjob="CronJob shop/report has not succeeded yet"
expect "healthy" 0 ""
expect "target down" 1 "target down: serviceMonitor/monitoring/a/0 refused" \
  targets '.data.activeTargets[0] += {health: "down", lastError: "refused"}'
expect "target health unknown" 1 "target down: serviceMonitor/monitoring/a/0 not scraped" \
  targets '.data.activeTargets[0] += {health: "unknown", lastError: "not scraped"}'
expect "monitor without target" 1 "no target for ServiceMonitor c" monitors '.items += [{metadata: {name: "c"}}]'
expect "pending alert" 1 "alert pending: X" alerts '.data.alerts += [{state: "pending", labels: {alertname: "X"}}]'
expect "firing alert" 1 "alert firing: X" alerts '.data.alerts += [{state: "firing", labels: {alertname: "X"}}]'
expect "no Watchdog" 1 "Watchdog is not firing" alerts '.data.alerts = []'
expect "Watchdog only pending" 1 "Watchdog is not firing" alerts '.data.alerts[0].state = "pending"'
expect "node not ready" 1 "node not ready: m" cluster \
  '.items[6].status.conditions = [{type: "MemoryPressure", status: "True"}, {type: "Ready", status: "False"}]'
expect "pod pending" 1 "pod not ready: s/p" cluster '.items[1].status = {phase: "Pending"}'
expect "pod running, not ready" 1 "pod not ready: s/p" cluster '.items[1].status.conditions[1].status = "False"'
expect "deployment not ready" 1 "Deployment not ready: s/d" cluster '.items[3].status = {}'
expect "deployment partly ready" 1 "Deployment not ready: s/d" cluster \
  '.items[3] |= . + {spec: {replicas: 2}, status: {readyReplicas: 1}}'
expect "StatefulSet not ready" 1 "StatefulSet not ready: s/d" cluster '.items[3] |= . + {kind: "StatefulSet", status: {}}'
expect "daemonset not ready" 1 "DaemonSet not ready on every node: s/ds" cluster '.items[4].status.numberReady = 1'
expect "CronJob never succeeded" 1 "$no_cronjob" cluster '.items[5].status = {}'
expect "CronJob missing" 1 "$no_cronjob" cluster 'del(.items[5])'
expect "another CronJob only" 1 "$no_cronjob" cluster '.items[5].metadata.name = "other"'
expect "CronJob in another namespace" 1 "$no_cronjob" cluster '.items[5].metadata.namespace = "other"'
expect "API not available" 1 "API not available: v1.x" cluster '.items[7].status.conditions[1].status = "False"'
expect "API availability unknown" 1 "API not available: v1.x" cluster '.items[7].status.conditions[1].status = "Unknown"'
expect "API without conditions" 1 "API not available: v1.x" cluster '.items[7].status = {}'
for answer in targets alerts monitors cluster; do
  expect "no $answer" 2 "" "$answer" gone
  expect "unreadable $answer" 2 "" "$answer" garbage
done
NO_TOOLS=1 expect "tools missing" 2 ""

# These files are applied as they are, so they write the image out. Fault checks use AGNHOST.
# shellcheck source=bed/env.sh
source "$root/bed/env.sh"
for file in workload.yaml hooks.yaml; do
  # Wherever it stands in its line: after a "- " or inside { } too.
  images=$(grep -o 'image: *[^ ,}]*' "$root/bed/$file" | sed 's/^image: *//' | sort -u) || true # no image at all fails below
  [[ $images == "$AGNHOST" ]] || { echo "FAIL: $file has an image that is not AGNHOST: $images" >&2; failed=1; }
done
# kind names the nodes after the cluster, in the order of kind.yaml. Fault 17 writes the second name out.
[[ ${WORKER-} == who-noticed-worker ]] ||
  { echo "FAIL: WORKER is '${WORKER-}', and kind names the second node who-noticed-worker" >&2; failed=1; }

((failed == 0)) || exit 1
ok=1
echo "OK: healthy.sh on made-up answers"
