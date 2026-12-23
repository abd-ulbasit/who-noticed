#!/usr/bin/env bash
# Try scripts/affected.sh on made-up lists of paths, and compare its rules with the Makefile and with
# what the Go packages import. A wrong rule skips a check without a word, so it must not go unseen.
set -euo pipefail
cd "$(dirname "$0")/.."

failed=0
fail() { echo "FAIL: $1" >&2; failed=1; }

# expect <case> <targets, sorted> <path>...
expect() {
  local name=$1 want=$2 got
  shift 2
  got=$(if (($#)); then printf '%s\n' "$@"; fi | scripts/affected.sh | paste -sd ' ' -)
  [[ $got == "$want" ]] || fail "$name: got \"$got\", want \"$want\""
}

go="fmt fuzz test text vet"
deciding="fmt fuzz mutate test text vet"
expect "a page" text docs/PRD.md
expect "the definitions, which no program reads" text specs/README.md
expect "a Go file" "$go" cmd/noticed/main.go
expect "a Go file of a package that decides" "$deciding" internal/agree/match.go
expect "a page and a Go file" "$go" README.md internal/prom/client.go
expect "the program that plants mistakes" "$deciding" scripts/mutate/find.go
expect "the limits" check specs/limits.yaml
expect "an expected score" check specs/scores/cases/named.yaml
expect "a script" check scripts/coverage.sh
expect "a workflow" check .github/workflows/check.yml
expect "the Go version" check go.mod
expect "data that a test reads" check internal/spec/testdata/limits.yaml
expect "a page that a test reads" check internal/spec/testdata/page.md
expect "a file nobody knows, first in the list" check strange README.md
expect "a file nobody knows, last in the list" check README.md strange
expect "no path at all" check

# has <targets> <target>
has() { [[ " $1 " == *" $2 "* ]]; }

# A change in a package that decides, or in one that it or its tests import, can change its mutants.
deciding_packages=$(sed -n 's/^DECIDING := //p' Makefile)
[[ -n $deciding_packages ]] || fail "no DECIDING in the Makefile"
module=$(go list -m)
# shellcheck disable=SC2046,SC2086 # one word for each package
imported=$(go list -deps -test $(printf './%s ' $deciding_packages) | sed -n "s|^$module/\(internal/[a-z]*\)\$|\1|p" | sort -u)
[[ $(wc -w <<<"$imported") -gt $(wc -w <<<"$deciding_packages") ]] || fail "found no imports: $imported"
for package in $imported; do
  has "$(scripts/affected.sh <<<"$package/x.go" | paste -sd ' ' -)" mutate ||
    fail "$package can change what the mutants of $deciding_packages do, but it does not start them"
done

# Before a merge everything runs. So what a draft runs must be a part of it.
all=$(sed -n 's/^check: \([^#]*\)##.*/\1/p' Makefile)
for target in $deciding; do has "$all" "$target" || fail "make check does not run $target"; done

((!failed)) || exit 1
echo "OK: affected.sh"
