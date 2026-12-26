#!/usr/bin/env bash
# GitHub runs "make check" in parts, side by side. Try that the parts hold all of it, and that the last
# job of .github/workflows/check.yml is green when every part passed, and only then. A check that no
# part has, or a part whose failure is not seen, would show nowhere else.
set -euo pipefail
cd "$(dirname "$0")/.."
# This runs under "make check" and asks make. The flags of the make above must not change the answers.
unset MAKEFLAGS MFLAGS MAKELEVEL
scripts/get-tools.sh yq
yq=.tools/bin/yq workflow=.github/workflows/check.yml
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

failed=0
fail() { echo "FAIL: $1" >&2; failed=1; }

# Everything: one line for each part, "name|targets".
everything=$(scripts/parts.sh <<<check)
lines=$($yq '.[] | .name + "|" + .targets' <<<"$everything")
names=$(cut -d'|' -f1 <<<"$lines" | paste -sd, -)
[[ $names == "scripts,closing,go,mutate 1/2,mutate 2/2" ]] || fail "the parts are \"$names\""
halves=$(grep '^mutate' <<<"$lines" | cut -d'|' -f2 | paste -sd, -)
[[ $halves == "mutate MUTATE_PART=1/2,mutate MUTATE_PART=2/2" ]] || fail "the mutation tests run as \"$halves\""

# The targets of all parts, those of the second half of the mutation tests left out.
targets=$(grep -v '^mutate 2/2|' <<<"$lines" | cut -d'|' -f2 | tr ' ' '\n' | grep -v =)
twice=$(sort <<<"$targets" | uniq -d)
[[ -z $twice ]] || fail "in two parts: $twice"
# A target that leaves its part leaves "make check" with it. So taking one out needs a change here too.
for target in lint text affected healthy facts rulesets blindspot rules recordings closing fmt vet test fuzz mutate; do
  grep -qx "$target" <<<"$targets" || fail "no part has the target $target"
done
# A target or a command that "make check" has and no part has would never run on GitHub.
whole=$(make -n check)
# shellcheck disable=SC2086 # one word for each target
split=$(make -n $targets)
differ=$(diff <(sort <<<"$whole") <(sort <<<"$split")) || fail "make check (<) and its parts (>) run other commands:"$'\n'"$differ"

# A half must reach the mutation program, and a run without one must get all. Else mutants go untried
# and nothing turns red. The halves above are only what parts.sh prints, so ask make.
# tries <share> <make argument>...
tries() {
  local share=$1 said
  shift
  said=$(make -n "$@") || true
  [[ $said == *"scripts/mutate -part $share "* ]] || fail "make $* does not run the mutation tests with -part $share"
}
tries 1/1 mutate
while IFS='|' read -r name run; do
  # shellcheck disable=SC2086 # one word for each argument
  [[ $name != 'mutate '* ]] || tries "${name#mutate }" $run
done <<<"$lines"

# A draft gets the parts that have something to do, each with those targets. expect <parts> <target>...
expect() {
  local want=$1 got
  shift
  got=$(printf '%s\n' "$@" | scripts/parts.sh 2>&1) || true
  [[ $got == "$want" ]] || fail "for $*: got $got, want $want"
}
expect '[{"name":"scripts","targets":"text rules"}]' rules text
expect '[{"name":"go","targets":"test"},{"name":"mutate 1/2","targets":"mutate MUTATE_PART=1/2"},{"name":"mutate 2/2","targets":"mutate MUTATE_PART=2/2"}]' mutate test
expect 'parts.sh: no part of make check has the target "nonsense"' text nonsense
if said=$(scripts/parts.sh </dev/null 2>&1); then fail "no target at all gives $said"; fi
# Every target that affected.sh can print has a part.
named=$(sed -n 's/.*targets+*=(\([^)]*\)).*/\1/p' scripts/affected.sh | tr ' ' '\n' | sort -u)
grep -qx mutate <<<"$named" || fail "cannot read the targets of affected.sh: $named"
for target in $named; do
  scripts/parts.sh <<<"$target" >/dev/null || fail "affected.sh can print $target"
done

# The workflow. main takes a green "check", and GitHub counts a skipped job as green.
# is <yq expression> <value>
is() {
  local got
  got=$($yq "$1" "$workflow")
  [[ $got == "$2" ]] || fail "$workflow: $1 is \"$got\", want \"$2\""
}
# shellcheck disable=SC2016 # GitHub expressions, not of the shell
{
  is '.jobs | keys | join(" ")' 'plan part check'
  is '.jobs.check.name' "\${{ github.event.pull_request.draft && 'draft' || 'check' }}"
  is '.jobs.check.needs | join(" ")' 'plan part'
  is '.jobs.check.if' 'always()'
  is '.jobs.check.steps | length' 1
  is '.jobs.check.steps[0].if' 'always()'
  is '.jobs.check.steps[0].env | to_entries | map(.key + "=" + .value) | join(" ")' \
    'PLAN=${{ needs.plan.result }} PART=${{ needs.part.result }} PARTS=${{ needs.plan.outputs.parts }}'
  is '.jobs.plan.outputs.parts' '${{ steps.plan.outputs.parts }}'
  is '.jobs.plan.steps[] | select(.id == "plan") | .env.DRAFT' '${{ github.event.pull_request.draft }}'
  is '.jobs.part.strategy.matrix.include' '${{ fromJSON(needs.plan.outputs.parts) }}'
  is '.jobs.part.name' '${{ matrix.name }}'
  # Nothing else in any env: with MAKEFLAGS=-i, say, a failed part would pass.
  is '.jobs.part.steps[-1].env | to_entries | map(.key + "=" + .value) | join(" ")' 'TARGETS=${{ matrix.targets }}'
  is '[(., .jobs.part) | select(has("env"))] | length' 0
  is '.jobs.part.steps[-1].run' 'make $TARGETS'
  is '[(.jobs.part, .jobs.part.steps[]) | select(has("if"))] | length' 0
  is '[.. | select(tag == "!!map" and has("continue-on-error"))] | length' 0
}

# The rule of the last job, run as GitHub would. last <passes|fails> <plan> <part> <list>
rule=$($yq '.jobs.check.steps[0].run' "$workflow")
last() {
  local got=fails
  if PLAN=$2 PART=$3 PARTS=$4 bash -e -c "$rule" >/dev/null 2>&1; then got=passes; fi
  [[ $got == "$1" ]] || fail "the last job $got with plan \"$2\", part \"$3\" and list \"$4\""
}
last passes success success "$everything"
for result in failure cancelled skipped ''; do
  last fails "$result" success "$everything"
  last fails success "$result" "$everything"
done
last fails success success ''
last fails success success '[]'

# The plan: everything, unless the pull request is a draft. Here git says that one rule of ours changed.
plan=$($yq '.jobs.plan.steps[] | select(.id == "plan") | .run' "$workflow")
printf '#!/bin/sh\necho rules/a.yaml\n' >"$tmp/git"
chmod +x "$tmp/git"
# planned <DRAFT> <list>
planned() {
  local got
  : >"$tmp/output"
  DRAFT=$1 GITHUB_OUTPUT=$tmp/output PATH=$tmp:$PATH bash -eo pipefail -c "$plan" >/dev/null 2>&1 || true
  got=$(sed -n 's/^parts=//p' "$tmp/output")
  [[ $got == "$2" ]] || fail "with DRAFT=\"$1\" the plan is $got, want $2"
}
planned '' "$everything" # main, and a run started by hand
planned false "$everything"
planned true '[{"name":"scripts","targets":"text rules"}]'

((!failed)) || exit 1
echo "OK: parts.sh and the workflow"
