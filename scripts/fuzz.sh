#!/usr/bin/env bash
# Run every fuzz target for a few seconds. go test -list finds them, so that a new one is never
# forgotten.
set -euo pipefail
cd "$(dirname "$0")/.."
seconds=5

# The names of a package's targets come before its "ok" line.
listed=$(go test -list '^Fuzz' ./...) || { echo "$listed"; echo "FAIL: cannot list the fuzz targets" >&2; exit 1; }
targets=$(awk '/^Fuzz/ { name[++n] = $1 }
  $1 == "ok" { for (i = 1; i <= n; i++) print $2, name[i]; n = 0 }' <<<"$listed")
[[ -n $targets ]] || { echo "FAIL: no fuzz target found" >&2; exit 1; }

# deadline_bug LOG TARGET: did the run fail only because of a fault in Go? At the end of -fuzztime
# the coordinator can report its own deadline as the failure (https://go.dev/issue/75804, not fixed
# in the Go of go.mod). Then the target ran its full time and found nothing. Only this exact shape
# is let through, without a retry: the target failed at or after the time limit, and its whole
# message is "context deadline exceeded". A real failure says more: the failing input and
# "Failing input written to", or the name of the seed it failed on. Anything else counts as real.
deadline_bug() {
  awk -v target="$2" -v seconds="$seconds" '
    /^--- FAIL: / { at = NR; took = $4; gsub(/[()s]/, "", took); ours = $3 == target && took + 0 >= seconds }
    at && NR == at + 1 { deadline = $0 == "    context deadline exceeded" }
    at && NR == at + 2 { alone = $0 == "FAIL" }
    END { exit !(ours && deadline && alone) }' "$1"
}

log=$(mktemp)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -f "$log"; [[ -n $ok ]] || exit 1' EXIT
failed=0
while read -r package target; do
  echo "fuzz $package $target"
  # No input, so that go cannot eat the rest of the list.
  go test -run='^$' -fuzz="^$target\$" -fuzztime="${seconds}s" "$package" >"$log" 2>&1 </dev/null && continue
  cat "$log"
  if deadline_bug "$log" "$target"; then
    echo "not counted: $target ran its $seconds s, and Go reported its own deadline (go.dev/issue/75804)"
  else
    failed=1
  fi
done <<<"$targets"
((failed == 0)) || { echo "FAIL: fuzzing" >&2; exit 1; }
ok=1
echo "OK: fuzz, $(wc -l <<<"$targets" | tr -d ' ') targets"
