#!/usr/bin/env bash
# Read the paths that a change touches, one on each line, and print the make targets they affect.
# A pull request runs only these while it is a draft. Before a merge everything runs, so a wrong rule
# here cannot let a mistake into main, but the mistake would show late.
# A path without a rule means everything, and so does an empty list.
set -euo pipefail

everything=
targets=()
while IFS= read -r path || [[ -n $path ]]; do
  case $path in
    */testdata/*) everything=1 ;; # tests read these, whatever the end of the name
    *.md) targets+=(text) ;;
    # The packages that decide a verdict, what they import, and the program that plants mistakes in them.
    internal/agree/* | internal/judgeable/* | internal/proof/* | internal/recording/* | internal/result/* | \
      internal/score/* | internal/scorecase/* | internal/spec/* | scripts/mutate/*) targets+=(text fmt vet test fuzz mutate) ;;
    *.go) targets+=(text fmt vet test fuzz) ;;
    *) everything=1 ;;
  esac
done
if [[ -n $everything ]] || ((${#targets[@]} == 0)); then targets=(check); fi
printf '%s\n' "${targets[@]}" | sort -u
