#!/usr/bin/env bash
# Create the test bed and wait until it is healthy. A failed run deletes the cluster.
set -euo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/env.sh"

UP_TIMEOUT=${UP_TIMEOUT:-900} # seconds to wait for health after the chart is installed

get_tools helm kubectl kind jq
docker info >/dev/null 2>&1 || { echo "Docker does not answer. Start it first (on a Mac: colima start)." >&2; exit 1; }
if grep -qx "$CLUSTER" <<<"$(kind get clusters 2>/dev/null)"; then
  echo "cluster $CLUSTER already exists. Run make down first." >&2
  exit 1
fi
chart_file=$(chart)

ok=
cleanup() {
  [[ -n $ok ]] && return
  # A second Ctrl-C must not stop the deletion. Nor must a closed pipe: in
  # "make up | tee log" the same Ctrl-C kills tee, so nothing here may rely on output.
  trap '' HUP INT TERM PIPE
  echo "make up failed, deleting the cluster" >&2 || true
  "$root/bed/down.sh" >"$root/.tools/down.log" 2>&1 ||
    echo "could not delete the cluster, see .tools/down.log" >&2
}
trap cleanup EXIT
trap 'exit 130' HUP INT TERM PIPE

kind create cluster --name "$CLUSTER" --config "$root/bed/kind.yaml" --wait 3m
# Nothing but the monitoring may run on its node. Done before the chart, so nothing lands there first.
kubectl taint nodes --selector who-noticed/role=monitoring who-noticed/role=monitoring:NoSchedule
helm install "$RELEASE" "$chart_file" --namespace "$NAMESPACE" --create-namespace \
  --values "$root/bed/values.yaml" --timeout 10m

# Print one line for each reason the test bed is not healthy yet. No output means healthy.
problems() {
  local targets alerts='' monitors cluster
  if ! targets=$(prom 'targets?state=active' 2>&1) || ! alerts=$(prom alerts 2>&1); then
    echo "Prometheus does not answer: ${alerts:-$targets}"
    return
  fi
  if ! monitors=$(kubectl --namespace "$NAMESPACE" get servicemonitors -o json) ||
    ! cluster=$(kubectl get nodes,pods,deployments,statefulsets,daemonsets --all-namespaces -o json); then
    echo "the Kubernetes API does not answer"
    return
  fi
  # Sent through a pipe: Linux refuses an argument longer than 128 KiB, and the cluster's state is longer.
  printf '%s\n' "$targets" "$alerts" "$monitors" "$cluster" | jq -rn '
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
      # Every DaemonSet here belongs on every node. Its own "desired" number shrinks
      # when it is limited to some nodes, so compare with the number of nodes.
      ($c.items[] | select(.kind == "DaemonSet" and (.status.numberReady // 0) != ($nodes | length))
        | "DaemonSet not ready on every node: \(.metadata.namespace)/\(.metadata.name)"),
      (select(all($a.data.alerts[]; .labels.alertname != "Watchdog" or .state != "firing"))
        | "Watchdog is not firing")'
}

echo "waiting up to ${UP_TIMEOUT}s for all Pods ready, all targets up and no alert but Watchdog"
deadline=$((SECONDS + UP_TIMEOUT))
until left=$(problems) && [[ -z $left ]]; do
  if ((SECONDS >= deadline)); then
    printf 'timed out after %ss. Still wrong:\n%s\n' "$UP_TIMEOUT" "$left" >&2
    exit 1
  fi
  sleep 10
done
ok=1
echo "healthy after $((SECONDS - deadline + UP_TIMEOUT))s of waiting. Kubeconfig: .kube/config in the repository"
