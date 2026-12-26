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

go="affected fmt fuzz test text vet"
deciding="affected fmt fuzz mutate test text vet"
# The reasons of a run are read out of these two, by a check in "recordings".
expect "a Go file with reasons of a run" "affected fmt fuzz mutate recordings test text vet" internal/proof/proof.go
expect "a Go file of the recorder" "affected fmt fuzz recordings test text vet" internal/record/save.go
expect "a page" text docs/PRD.md
expect "the definitions, which no program reads" text specs/README.md
expect "a page among the fault files, which tests read whole" check specs/faults/README.md
expect "a page among the repeat cases, which tests read whole" check specs/repeats/README.md
expect "a Go file" "$go" cmd/noticed/main.go
expect "a Go file of a package that decides" "$deciding" internal/agree/match.go
expect "a page and a Go file" "$go" README.md internal/prom/client.go
expect "the program that plants mistakes" "$deciding" scripts/mutate/find.go
expect "the limits" check specs/limits.yaml
expect "an expected score" check specs/scores/cases/named.yaml
expect "a script" check scripts/coverage.sh
expect "a rule of ours" "rules text" rules/missing-alerts.yaml
expect "a test of a rule of ours" "rules text" rules/tests/a.yaml
expect "a page among our rules, which their check refuses" "rules text" rules/README.md
# Their check, and what it reads, run everything: the rules target among it.
for read in scripts/check-rules.sh scripts/check-rules_test.sh rulesets/get.sh specs/rulesets.tsv \
  scripts/blindspot.sh specs/blindspot.tsv specs/faults/01.yaml bed/chart.env scripts/tools.txt; do
  expect "$read, which the check of our rules reads" check "$read"
done
expect "a workflow" check .github/workflows/check.yml
expect "the Go version" check go.mod
expect "data that a test reads" check internal/spec/testdata/limits.yaml
expect "a page that a test reads" check internal/spec/testdata/page.md
expect "a file nobody knows, first in the list" check strange README.md
expect "a file nobody knows, last in the list" check README.md strange
expect "no path at all" check

# git ends every line. A last path without a line break must still not be dropped.
got=$(printf 'README.md\nstrange' | scripts/affected.sh | paste -sd ' ' -)
[[ $got == check ]] || fail "a last path without a line break: got \"$got\", want \"check\""

# has <targets> <target>
has() { [[ " $1 " == *" $2 "* ]]; }

# A change in a package that decides, or in one that it or its tests import, can change its mutants.
deciding_packages=$(sed -n 's/^DECIDING := //p' Makefile)
[[ -n $deciding_packages ]] || fail "no DECIDING in the Makefile"
# A package that decides and is left out of DECIDING loses its mutation tests without a word. So
# taking one out needs a change here too.
for package in internal/proof internal/judgeable internal/agree internal/score internal/repeat internal/blindspot; do
  has "$deciding_packages" "$package" || fail "$package decides, but DECIDING does not list it"
done
module=$(go list -m)
# shellcheck disable=SC2046,SC2086 # one word for each package
imported=$(go list -deps -test $(printf './%s ' $deciding_packages) | sed -n "s|^$module/\(internal/[a-z]*\)\$|\1|p" | sort -u)
[[ $(wc -w <<<"$imported") -gt $(wc -w <<<"$deciding_packages") ]] || fail "found no imports: $imported"
for package in $imported; do
  has "$(scripts/affected.sh <<<"$package/x.go" | paste -sd ' ' -)" mutate ||
    fail "$package can change what the mutants of $deciding_packages do, but it does not start them"
done

# Before a merge everything runs. So what a draft runs must be a part of it.
# "make check" is made of the parts: parts_test.sh holds that.
all=$(sed -n 's/^PART_[a-z]* := //p' Makefile | paste -sd ' ' -)
for target in $deciding recordings rules; do has "$all" "$target" || fail "make check does not run $target"; done

((!failed)) || exit 1
echo "OK: affected.sh"
