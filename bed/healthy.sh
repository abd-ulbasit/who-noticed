#!/usr/bin/env bash
# Is the test bed healthy? Print one line for each reason it is not.
# Exit status: 0 healthy, 1 something is wrong, 2 could not look.
# There is no "set -e": a command that fails by itself would end with status 1 and read as "something is wrong".
set -uo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/env.sh"
get_tools kubectl jq || exit 2

if ! targets=$(prom 'targets?state=active' 2>&1) || ! alerts=$(prom alerts 2>&1); then
  echo "Prometheus does not answer: ${alerts:-$targets}"
  exit 2
fi
if ! monitors=$(kubectl --namespace "$NAMESPACE" get servicemonitors -o json) ||
  ! cluster=$(kubectl get nodes,pods,deployments,statefulsets,daemonsets,cronjobs,apiservices --all-namespaces -o json); then
  echo "the Kubernetes API does not answer"
  exit 2
fi
# Sent through a pipe: Linux refuses an argument longer than 128 KiB, and the cluster's state is longer.
if ! problems=$(printf '%s\n' "$targets" "$alerts" "$monitors" "$cluster" | jq -rn '
  input as $t | input as $a | input as $m | input as $c |
  def ready: any(.status.conditions[]?; .type == "Ready" and .status == "True");
  [$c.items[] | select(.kind == "Node")] as $nodes
  |
  $t.data.activeTargets as $targets
  | ($targets[] | select(.health != "up") | "target down: \(.scrapePool) \(.lastError)"),
    # A part that cannot be found has no target at all, so "all up" alone would miss it.
    ($m.items[].metadata.name as $name
      | select(all($targets[]; .scrapePool | contains("/" + $name + "/") | not))
      | "no target for ServiceMonitor \($name)"),
    # A pending alert is a problem already there, which a fault would get the blame for.
    ($a.data.alerts[] | select(.labels.alertname != "Watchdog")
      | "alert \(.state): \(.labels.alertname)"),
    ($nodes[] | select(ready | not) | "node not ready: \(.metadata.name)"),
    ($c.items[] | select(.kind == "Pod" and .status.phase != "Succeeded" and (ready | not))
      | "pod not ready: \(.metadata.namespace)/\(.metadata.name)"),
    ($c.items[] | select(.kind == "Deployment" or .kind == "StatefulSet")
      | select((.status.readyReplicas // 0) != .spec.replicas)
      | "\(.kind) not ready: \(.metadata.namespace)/\(.metadata.name)"),
    ($c.items[] | select(.kind == "APIService")
      | select(any(.status.conditions[]?; .type == "Available" and .status == "True") | not)
      | "API not available: \(.metadata.name)"),
    # Every DaemonSet here belongs on every node. Its own "desired" number shrinks
    # when it is limited to some nodes, so compare with the number of nodes.
    ($c.items[] | select(.kind == "DaemonSet" and (.status.numberReady // 0) != ($nodes | length))
      | "DaemonSet not ready on every node: \(.metadata.namespace)/\(.metadata.name)"),
    # A CronJob that was never applied, or has not run yet, has no Pod that could be not ready.
    (select(any($c.items[]; .kind == "CronJob" and .metadata.namespace == "shop" and .metadata.name == "report"
        and .status.lastSuccessfulTime != null) | not)
      | "CronJob shop/report has not succeeded yet"),
    (select(all($a.data.alerts[];.labels.alertname != "Watchdog" or .state != "firing"))
      | "Watchdog is not firing")'); then
  echo "could not read the answers of Prometheus and the Kubernetes API"
  exit 2
fi
[[ -z $problems ]] && exit 0
echo "$problems"
exit 1
