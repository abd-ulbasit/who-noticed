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

# -fuzzminimizetime: without it, go may spend up to 60 s making one new input smaller. That is
# longer than the whole run, and the workers try no new input meanwhile, so a crash goes unfound.
# Any failure of go counts. go.mod asks for Go 1.26.12 or later because before it a run could fail
# with nothing but its own deadline, also after finding a crash (https://go.dev/issue/75804).
failed=0
while read -r package target; do
  echo "fuzz $package $target"
  # No input, so that go cannot eat the rest of the list.
  go test -run='^$' -fuzz="^$target\$" -fuzztime="${seconds}s" -fuzzminimizetime=10x "$package" </dev/null || failed=1
done <<<"$targets"
((failed == 0)) || { echo "FAIL: fuzzing" >&2; exit 1; }
echo "OK: fuzz, $(wc -l <<<"$targets" | tr -d ' ') targets"
