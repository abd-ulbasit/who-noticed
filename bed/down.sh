#!/usr/bin/env bash
# Delete the test bed and its kubeconfig.
set -euo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/env.sh"

get_tools kind
kind delete cluster --name "$CLUSTER"
rm -rf "$root/.kube"
