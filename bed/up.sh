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
# The two webhooks, also before the chart, so that Prometheus never sees one fail while the cluster starts. The
# API server talks to a webhook over TLS only. The certificate is made anew for each cluster, so that no key
# is in the repository.
tls=$root/.kube/tls # down.sh deletes it with the rest of .kube
mkdir -p "$tls"
said=$(openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=hooks \
  -addext 'subjectAltName=DNS:admission.hooks.svc,DNS:converter.hooks.svc' \
  -keyout "$tls/key" -out "$tls/crt" 2>&1) ||
  { echo "openssl could not make the certificate of the webhooks: $said" >&2; exit 1; }
kubectl create namespace hooks
kubectl --namespace hooks create secret tls hooks --cert="$tls/crt" --key="$tls/key"
kubectl apply -f "$root/bed/hooks.yaml"
rollout() { kubectl --namespace hooks rollout status "deployment/$1" --timeout=5m; }
rollout admission
rollout converter
# A new Service is reached a moment after its Pod is ready, when kube-proxy has written its rules. The API server
# runs on the control plane, so wait until both webhooks answer there. A call of the API server that fails would
# stay counted in its metrics, and such counts are what faults 7 and 8 make. So no question to a webhook below is
# asked again after a failure. -k: this asks only whether there is an answer. Whether the API server accepts the
# certificate is what the questions below show.
for service in admission converter; do
  address=$(kubectl --namespace hooks get service "$service" -o 'jsonpath={.spec.clusterIP}')
  docker exec "$CONTROL_PLANE" curl -ksSf -o /dev/null -m 2 --retry 30 --retry-delay 1 --retry-connrefused \
    --retry-max-time 30 "https://$address/readyz" ||
    { echo "the Service of the $service webhook of bed/hooks.yaml does not answer on the control plane" >&2; exit 1; }
done
# Only now, when both are ready, is the API server told to ask them.
sed "s|CA_BUNDLE|$(base64 <"$tls/crt" | tr -d '\n')|" "$root/bed/hooks-in-use.yaml" | kubectl apply -f -
kubectl wait crd/backends.stable.example.com --for=condition=Established --timeout=1m
# Ask for a Pod, as a dry run that creates nothing, until the API server's own count shows that it asked the
# webhook. That the Pod is allowed proves nothing by itself: a rule that does not match new Pods, or a
# configuration that is not active yet, allows it without a call. A webhook that cannot be used, for example
# because of its certificate, stops "make up" here with the reason, not minutes later in the middle of the chart.
# The tests of Kubernetes also ask until the webhook answers, for at most 30 s:
# https://github.com/kubernetes/kubernetes/blob/v1.37.0/test/e2e/apimachinery/webhook.go
asked='apiserver_admission_webhook_request_total{code="200",name="pods\.hooks\.example\.com",operation="CREATE"'
deadline=$((SECONDS + 30))
while true; do
  kubectl run hooks-probe --image="$AGNHOST" --dry-run=server >/dev/null ||
    { echo "the API server cannot use the admission webhook of bed/hooks.yaml" >&2; exit 1; }
  # Into a variable first: "grep -q" in a pipe would end kubectl early, and pipefail would call that a failure.
  metrics=$(kubectl get --raw /metrics) || { echo "could not read the metrics of the API server" >&2; exit 1; }
  grep -q "$asked" <<<"$metrics" && break
  ((SECONDS < deadline)) || {
    echo "the API server did not ask the admission webhook about a new Pod in 30s, see bed/hooks-in-use.yaml" >&2
    exit 1
  }
  sleep 1
done
helm install "$RELEASE" "$chart_file" --namespace "$NAMESPACE" --create-namespace \
  --values "$root/bed/values.yaml" --timeout 10m
kubectl apply -f "$root/bed/workload.yaml"
# The same for the converter: read the object of workload.yaml in its new version.
kubectl --namespace shop get backends.v2.stable.example.com payment >/dev/null ||
  { echo "the API server cannot use the conversion webhook of bed/hooks.yaml" >&2; exit 1; }
# The program that reads that object for fault 8 drops every answer, and its Pod is Ready whatever the answer is.
# So make its read once more, inside its Pod and with its token, and see that it works.
kubectl --namespace shop rollout status deployment/router --timeout=5m
# shellcheck disable=SC2016 # READ is a variable of the Pod, see workload.yaml
kubectl --namespace shop exec deployment/router -- sh -c 'sh -c "$READ --fail --show-error"' ||
  { echo "the reader of fault 8, Deployment shop/router of bed/workload.yaml, cannot read its object" >&2; exit 1; }
# That shows that the read works, not that the loop of the Pod makes it. So wait until the API server has counted
# one more successful read of the object in its new version. The loop reads every 15 s.
reads() {
  local metrics
  metrics=$(kubectl get --raw /metrics) || { echo "could not read the metrics of the API server" >&2; return 1; }
  awk '/^apiserver_request_total\{code="200",.*group="stable\.example\.com",resource="backends",.*verb="GET",version="v2"\}/ { n += $NF }
    END { print n + 0 }' <<<"$metrics"
}
before=$(reads)
deadline=$((SECONDS + 45))
while true; do
  now=$(reads)
  ((now > before)) && break
  ((SECONDS < deadline)) || {
    echo "the reader of fault 8 did not read its object by itself in 45s, see its command in bed/workload.yaml" >&2
    exit 1
  }
  sleep 1
done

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
