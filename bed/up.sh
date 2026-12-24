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
# Before the chart, so that Prometheus never sees its API down while the cluster starts.
kubectl apply -f "$root/bed/metrics-server.yaml"
kubectl --namespace kube-system rollout status deployment/metrics-server --timeout=5m
kubectl wait apiservice/v1beta1.metrics.k8s.io --for=condition=Available --timeout=2m
helm install "$RELEASE" "$chart_file" --namespace "$NAMESPACE" --create-namespace \
  --values "$root/bed/values.yaml" --timeout 10m
kubectl apply -f "$root/bed/workload.yaml"

echo "waiting up to ${UP_TIMEOUT}s for bed/healthy.sh to find nothing wrong"
deadline=$((SECONDS + UP_TIMEOUT))
until left=$("$root/bed/healthy.sh"); do
  if ((SECONDS >= deadline)); then
    printf 'timed out after %ss. Still wrong:\n%s\n' "$UP_TIMEOUT" "$left" >&2
    exit 1
  fi
  sleep 10
done
ok=1
echo "healthy after $((SECONDS - deadline + UP_TIMEOUT))s of waiting. Kubeconfig: .kube/config in the repository"
