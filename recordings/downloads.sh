#!/usr/bin/env bash
# Get, before there is a cluster, what a run would get later: the Go modules, the tools and the chart
# that bed/up.sh asks for, and the node image of bed/kind.yaml. "make up" then finds them in place.
#
# Why: a download server can be away for minutes (raw.githubusercontent.com answered 503 for about two:
# https://github.com/abd-ulbasit/who-noticed/actions/runs/51825611855/attempts/1), and "curl --retry 3"
# in bed/ gives up after seconds. A full run that left nothing still counts as a run of its outage and
# gives no other ("Another run" in specs/README.md). So without this step, a short failure of a server
# loses that recording for good. Waiting here cannot change a result: nothing is broken or recorded yet,
# and no alert is looked at.
#
# Not covered: the images that the nodes pull inside the cluster. For those Kubernetes tries again by
# itself, up to the time limits in bed/up.sh. Nor what the workflow gets before this step, such as Go.
set -euo pipefail
# shellcheck source=bed/env.sh
source "$(dirname "$0")/../bed/env.sh"
cd "$root" # "go mod download" reads the go.mod of the folder it runs in

# Tries are counted, not the clock. With 30 seconds between, 40 tries wait for about 20 minutes, and
# the tries themselves take time on top. curl, go and docker can wait for ever for a server that takes
# the connection and then sends nothing. So one try of one thing is stopped after "limit" seconds.
tries=40
limit=300

images=$(sed -nE 's/^[ -]*image: *([^ ]+).*/\1/p' bed/kind.yaml | sort -u)
[[ -n $images ]] || { echo "FAIL: no image in bed/kind.yaml" >&2; exit 1; }

# What is still missing, each as the command that gets it. The tools are those that bed/up.sh asks
# for. get-tools.sh and "chart" download nothing that is there already.
missing=("go mod download")
for tool in helm kubectl kind jq; do missing+=("get_tools $tool"); done
missing+=(chart)
for image in $images; do missing+=("docker pull --quiet $image"); done

for ((try = 1; try <= tries; try++)); do
  left=()
  for get in "${missing[@]}"; do
    # A shell of its own, because "timeout" can't stop a function such as "chart". "set -e" is off in
    # it, and "chart" checks each of its steps itself. -k: kill what does not stop when asked.
    timeout -k 10 "$limit" bash -c 'source bed/env.sh && $1' _ "$get" >/dev/null || left+=("$get")
  done
  ((${#left[@]} > 0)) || { echo "all downloads are there, at try $try"; exit 0; }
  missing=("${left[@]}")
  list=$(IFS=,; echo "${missing[*]}")
  echo "try $try of $tries, still missing: $list"
  ((try == tries)) || sleep 30
done
echo "FAIL: still missing after $tries tries: $list" >&2
exit 1
