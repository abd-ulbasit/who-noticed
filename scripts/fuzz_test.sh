#!/usr/bin/env bash
# Try scripts/fuzz.sh with a go that only prints made-up output: does it run every target it is
# told of, and which failures does it let through?
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)

tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
cat >"$tmp/go" <<'EOF'
#!/usr/bin/env bash
if [[ $2 == -list ]]; then
  cat "$FAKE/list"
  exit "$(cat "$FAKE/list-status")"
fi
echo "$*" >>"$FAKE/calls"
cat "$FAKE/output"
exit "$(cat "$FAKE/status")"
EOF
chmod +x "$tmp/go"
export FAKE=$tmp
printf 'FuzzA\nok  \ttoy/a\t0.1s\n?   \ttoy/none\t[no test files]\nFuzzB\nFuzzC\nok  \ttoy/b\t0.1s\n' >"$tmp/all"

failed=0
# expect <case> <status> <status of each go test> <its output> [targets listed] [status of -list]
expect() {
  local name=$1 want=$2 status=0 out
  echo "$3" >"$tmp/status"
  printf '%b' "$4" >"$tmp/output"
  cp "${5:-$tmp/all}" "$tmp/list"
  echo "${6:-0}" >"$tmp/list-status"
  : >"$tmp/calls"
  out=$(PATH=$tmp:$PATH "$root/scripts/fuzz.sh" 2>&1) || status=$?
  [[ $status == "$want" ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$name" "$status" "$out" >&2
  failed=1
}

expect "all pass" 0 0 'PASS\n'
ran=$(sed -E 's/.*-fuzz=\^([A-Za-z]+)\$ -fuzztime=5s (.*)/\2 \1/' "$tmp/calls")
[[ $ran == $'toy/a FuzzA\ntoy/b FuzzB\ntoy/b FuzzC' ]] || { echo "FAIL: ran: $ran" >&2; failed=1; }

# The known fault of Go: nothing but the deadline, at the time limit. All three targets
# print it, so each must be FuzzA to pass: one target is listed.
printf 'FuzzA\nok  \ttoy/a\t0.1s\n' >"$tmp/one"
deadline='    context deadline exceeded\n'
end='FAIL\nexit status 1\nFAIL\ttoy/a\t5.2s\n'
expect "the deadline of the Go fault" 0 1 "--- FAIL: FuzzA (5.10s)\n$deadline$end" "$tmp/one"
written='    Failing input written to testdata/fuzz/FuzzA/0123\n'
expect "a failing input" 1 1 "--- FAIL: FuzzA (5.10s)\n    --- FAIL: FuzzA (0.00s)\n        a_test.go:9: bad\n$written$end" "$tmp/one"
expect "a failing input that is a deadline" 1 1 "--- FAIL: FuzzA (5.10s)\n$deadline$written$end" "$tmp/one"
expect "a deadline before the time limit" 1 1 "--- FAIL: FuzzA (0.50s)\n$deadline$end" "$tmp/one"
expect "more than the deadline" 1 1 "--- FAIL: FuzzA (5.10s)\n$deadline    and a write failed\n$end" "$tmp/one"
expect "a deadline inside a test" 1 1 "--- FAIL: FuzzA (5.10s)\n    a_test.go:9: bad\n$deadline$end" "$tmp/one"
expect "another error alone" 1 1 "--- FAIL: FuzzA (5.10s)\n    open testdata: permission denied\n$end" "$tmp/one"
expect "a failing seed" 1 1 "--- FAIL: FuzzA (0.00s)\n    --- FAIL: FuzzA/seed#0 (0.00s)\n$end" "$tmp/one"
expect "another target's deadline" 1 1 "--- FAIL: FuzzZ (5.10s)\n$deadline$end" "$tmp/one"
expect "a build that fails" 1 1 'FAIL\ttoy/a [build failed]\n' "$tmp/one"

printf 'ok  \ttoy/a\t0.1s\n' >"$tmp/no-target"
expect "no target at all" 1 0 'PASS\n' "$tmp/no-target"
expect "go test -list fails" 1 0 'PASS\n' "$tmp/all" 1

((failed == 0)) || exit 1
ok=1
echo "OK: fuzz.sh on made-up output"
