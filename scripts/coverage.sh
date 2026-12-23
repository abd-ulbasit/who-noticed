#!/usr/bin/env bash
# Run the Go tests with the race detector. Fail when a package other than main has
# no test file, or when its own tests run less than 85% of its statements.
set -euo pipefail
cd "$(dirname "$0")/.."

untested=$(go list -f '{{if and (ne .Name "main") (not .TestGoFiles) (not .XTestGoFiles)}}{{.ImportPath}}{{end}}' ./...)
[[ -z $untested ]] || { printf 'FAIL: no test file in:\n%s\n' "$untested" >&2; exit 1; }

# Kept after the run, for "go tool cover -html=.tools/coverage.out".
profile=.tools/coverage.out
mkdir -p .tools
go test -race -coverprofile="$profile" ./...

# Counted from the profile, because go test prints a rounded number: 84.96% shows as 85.0%.
packages=$(go list -f '{{if ne .Name "main"}}{{.ImportPath}}{{end}}' ./...)
failed=0
for package in $packages; do
  # A line of the profile is "package/file.go:from,to statements times_run".
  awk -v package="$package" '
    { dir = $1; sub("/[^/]*$", "", dir) }
    dir == package { all += $2; if ($3 > 0) run += $2 }
    END {
      if (run * 100 < all * 85) {
        printf "FAIL: %s: tests run %d of %d statements, under 85%%\n", package, run, all
        exit 1
      }
    }' "$profile" >&2 || failed=1
done
((failed == 0)) || exit 1
echo "OK: coverage"
