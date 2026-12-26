#!/usr/bin/env bash
# Read make targets, one on each line, and print the parts of "make check" that run them, as the JSON
# list that .github/workflows/check.yml runs side by side. "check" stands for every target. A target
# that no part has is an error: left out without a word, it would be a check that nobody runs.
set -euo pipefail
cd "$(dirname "$0")/.."

wanted=" $(paste -sd ' ' -) "
placed=' ' list=()
# The parts are the PART_ lines of the Makefile.
while read -r name targets; do
  run=
  for target in $targets; do
    [[ $wanted == *" check "* || $wanted == *" $target "* ]] || continue
    run+="${run:+ }$target" placed+="$target "
  done
  [[ -n $run ]] || continue
  # The mutation tests take longest, so their part runs as two halves.
  if [[ $name == mutate ]]; then
    for half in 1/2 2/2; do list+=("{\"name\":\"mutate $half\",\"targets\":\"$run MUTATE_PART=$half\"}"); done
  else
    list+=("{\"name\":\"$name\",\"targets\":\"$run\"}")
  fi
done < <(sed -n 's/^PART_\([a-z]*\) := /\1 /p' Makefile)

for target in $wanted; do
  [[ $target == check || $placed == *" $target "* ]] ||
    { echo "parts.sh: no part of make check has the target \"$target\"" >&2; exit 1; }
done
((${#list[@]})) || { echo "parts.sh: no target, so no part" >&2; exit 1; }
(IFS=, && echo "[${list[*]}]")
