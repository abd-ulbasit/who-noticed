# shellcheck shell=bash disable=SC2034 # the names are used by the scripts that source this
# Names and helpers shared by the test bed scripts. Source it, do not run it.

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
CLUSTER=who-noticed
NAMESPACE=monitoring
RELEASE=kps
# Prometheus, on a port of the monitoring node (see kind.yaml and values.yaml). It does not
# go through the API server, so it still answers when the API server is down.
PROM_URL=http://127.0.0.1:30090

# Everything kubectl, kind and helm write stays inside the repository.
export KUBECONFIG=$root/.kube/config
export KUBECACHEDIR=$root/.kube/cache
export HELM_CACHE_HOME=$root/.tools/helm/cache
export HELM_CONFIG_HOME=$root/.tools/helm/config
export HELM_DATA_HOME=$root/.tools/helm/data
export PATH=$root/.tools/bin:$PATH

get_tools() { "$root/scripts/get-tools.sh" "$@"; }

sha256() { shasum -a 256 "$1" | awk '{print $1}'; }

# Print the path of the pinned chart. Only a file with the right sha256 gets that name.
# Callers use $(chart), where "set -e" is off, so every step checks for itself.
chart() {
  local CHART_VERSION CHART_SHA256 file got
  # shellcheck source=bed/chart.env
  source "$root/bed/chart.env"
  file=$root/.tools/chart/kube-prometheus-stack-$CHART_VERSION.tgz
  if [[ ! -f $file || $(sha256 "$file") != "$CHART_SHA256" ]]; then
    mkdir -p "${file%/*}" || return 1
    curl -fsSL --retry 3 -o "$file.part" \
      "https://github.com/prometheus-community/helm-charts/releases/download/kube-prometheus-stack-$CHART_VERSION/kube-prometheus-stack-$CHART_VERSION.tgz" ||
      return 1
    got=$(sha256 "$file.part")
    if [[ $got != "$CHART_SHA256" ]]; then
      echo "chart sha256 is $got, bed/chart.env wants $CHART_SHA256 ($file.part)" >&2
      return 1
    fi
    mv "$file.part" "$file" || return 1
  fi
  echo "$file"
}

# Print everything the pinned chart installs with the bed's values. Needs get_tools helm first.
render_chart() {
  local file
  file=$(chart) || return 1
  helm template "$RELEASE" "$file" --namespace "$NAMESPACE" --kube-version 1.37.0 \
    --values "$root/bed/values.yaml"
}

# Call the Prometheus HTTP API. The first argument is the path, the rest go to curl.
prom() {
  local path=$1
  shift
  curl -fsS --max-time 30 "$@" "$PROM_URL/api/v1/$path"
}
