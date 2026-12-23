#!/usr/bin/env bash
# Try scripts/fuzz.sh with a go that only prints made-up output: does it run every target it is
# told of, and does every failure fail it?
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
[[ $* == *"-fuzz=^$(cat "$FAKE/bad")\$"* ]] || exit 0
cat "$FAKE/output"
exit 1
EOF
chmod +x "$tmp/go"
export FAKE=$tmp
printf 'FuzzA\nok  \ttoy/a\t0.1s\n?   \ttoy/none\t[no test files]\nFuzzB\nFuzzC\nok  \ttoy/b\t0.1s\n' >"$tmp/all"

failed=0
# expect <case> <status> <target whose go test fails> <its output> [targets listed] [status of -list]
expect() {
  local name=$1 want=$2 status=0 out
  echo "$3" >"$tmp/bad"
  printf '%b' "$4" >"$tmp/output"
  cp "${5:-$tmp/all}" "$tmp/list"
  echo "${6:-0}" >"$tmp/list-status"
  : >"$tmp/calls"
  out=$(PATH=$tmp:$PATH "$root/scripts/fuzz.sh" 2>&1) || status=$?
  [[ $status == "$want" ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$name" "$status" "$out" >&2
  failed=1
}
# every <case>: the last run tried all three targets.
every() {
  local ran
  ran=$(sed -E 's/.*-fuzz=\^([A-Za-z]+)\$ -fuzztime=5s -fuzzminimizetime=10x (.*)/\2 \1/' "$tmp/calls")
  [[ $ran == $'toy/a FuzzA\ntoy/b FuzzB\ntoy/b FuzzC' ]] || { echo "FAIL: $1: ran: $ran" >&2; failed=1; }
}

expect "all pass" 0 none ''
every "all pass"
end='FAIL\nexit status 1\nFAIL\ttoy/a\t5.2s\n'
written='    Failing input written to testdata/fuzz/FuzzA/0123\n'
expect "a failing input" 1 FuzzA "--- FAIL: FuzzA (5.10s)\n$written$end"
every "a failing input"
expect "the last target fails" 1 FuzzC "--- FAIL: FuzzC (0.00s)\n$end"

# Go before 1.26.12 could print these, the second also with a crash it had found
# (https://go.dev/issue/75804). No shape of a failure is let through.
deadline='    context deadline exceeded\n'
expect "nothing but the deadline" 1 FuzzA "--- FAIL: FuzzA (5.10s)\n$deadline$end"
minimizing='fuzz: minimizing 86-byte failing input file\n'
expect "a crash found at the deadline" 1 FuzzA "$minimizing--- FAIL: FuzzA (6.34s)\n$deadline$end"

printf 'ok  \ttoy/a\t0.1s\n' >"$tmp/no-target"
expect "no target at all" 1 none '' "$tmp/no-target"
expect "go test -list fails" 1 none '' "$tmp/all" 1

((failed == 0)) || exit 1
ok=1
echo "OK: fuzz.sh on made-up output"
