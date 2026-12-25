#!/usr/bin/env bash
# Try recordings/downloads.sh in a made-up repository: the real bed/env.sh, bed/kind.yaml and
# scripts/get-tools.sh, made-up checksums, and stand-ins for curl, docker, go, sleep and timeout in PATH.
# No network and no waiting: a stand-in that never answers is stopped as soon as it is reached.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
made=$tmp/made
calls=$tmp/calls
plan=$tmp/plan

# The tools that bed/up.sh asks for. Only these get a line in the made-up tools.txt, so downloads.sh
# can't fetch another one, and each of them has to be fetched.
asked=$(sed -n 's/^get_tools //p' bed/up.sh)
[[ -n $asked ]] || { echo "FAIL: no line get_tools in bed/up.sh" >&2; exit 1; }
image=$(awk '$1 == "image:" {print $2; exit}' bed/kind.yaml)
[[ $image == *@sha256:* ]] || { echo "FAIL: the image in bed/kind.yaml has no digest: $image" >&2; exit 1; }

TIMEOUT=$(command -v timeout) || { echo "FAIL: no command timeout" >&2; exit 1; }
export TIMEOUT

mkdir "$tmp/bin"
cat >"$tmp/bin/stand-in" <<'END'
#!/bin/sh
# One stand-in for curl, docker, go, sleep and timeout. A call is a line in $CALLS: what was asked for, then
# the command. It fails as many times as the file $PLAN/WHAT says, and works after that.
name=${0##*/}
said="$name $*"
case $name in
sleep) echo "$said" >>"$CALLS"; exit ;;
timeout)
  # The real one. For the command named in $PLAN/cut, one time, the limit is over as soon as the silent
  # stand-in is reached: a TERM makes "timeout" do then what it does after its limit. So the test does
  # not wait 300 seconds, and a busy machine can't end the try too early.
  echo "$said" >>"$CALLS"
  for last; do :; done
  [ -f "$PLAN/cut" ] && [ "$last" = "$(cat "$PLAN/cut")" ] || exec "$TIMEOUT" "$@"
  rm "$PLAN/cut"
  "$TIMEOUT" "$@" &
  while ls "$PLAN"/silent-* >/dev/null 2>&1 && kill -0 $! 2>/dev/null; do /bin/sleep 0.1; done
  kill $! 2>/dev/null
  wait $!; exit ;;
curl) while [ "$1" != -o ]; do shift; done; out=$2; what=${3##*/}; case $what in *.tgz) what=chart ;; esac ;;
docker) what=image ;;
go) what=modules; [ -f go.mod ] || { echo "stand-in: go is not run in the repository" >&2; exit 2; } ;;
esac
echo "$what $said" >>"$CALLS"
# A server that takes the connection and then sends nothing. Left alone it ends well after a minute,
# so that only being stopped makes this a failed try.
[ ! -f "$PLAN/silent-$what" ] || { rm "$PLAN/silent-$what"; /bin/sleep 60 || exit 1; }
fails=0
[ ! -f "$PLAN/$what" ] || fails=$(cat "$PLAN/$what")
[ "$(grep -c "^$what " "$CALLS")" -gt "$fails" ] || { echo "stand-in: $what fails" >&2; exit 22; }
[ "$name" != curl ] || { [ -f "$PLAN/wrong-$what" ] && echo other || echo "made-up $what"; } >"$out"
END
chmod +x "$tmp/bin/stand-in"
for name in curl docker go sleep timeout; do ln -s stand-in "$tmp/bin/$name"; done

sum() { echo "made-up $1" | shasum -a 256 | awk '{print $1}'; }

# A new made-up repository with nothing fetched, and no plan.
fresh() {
  rm -rf "$made" "$plan"
  mkdir -p "$made/bed" "$made/scripts" "$made/recordings" "$plan"
  cp bed/env.sh bed/kind.yaml "$made/bed"
  cp scripts/get-tools.sh "$made/scripts"
  cp recordings/downloads.sh "$made/recordings"
  touch "$made/go.mod"
  local tool platform
  for tool in $asked; do
    for platform in darwin-arm64 linux-amd64; do
      echo "$tool $platform $(sum "$tool") https://example.invalid/$tool"
    done
  done >"$made/scripts/tools.txt"
  printf 'CHART_VERSION=1\nCHART_SHA256=%s\n' "$(sum chart)" >"$made/bed/chart.env"
}

# Run downloads.sh from outside its repository. Sets "status" and "out".
run() {
  : >"$calls"
  status=0
  out=$(cd "$tmp" && PATH=$tmp/bin:$PATH CALLS=$calls PLAN=$plan "$made/recordings/downloads.sh" 2>&1) || status=$?
}

failed=0
fail() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$(tail -n 8 <<<"$out")" >&2
  failed=1
}

count() { grep -c "^$1" "$calls" || true; }

# tally <case> <status> <waits> <what> <times>: each thing was asked for once, but <what> <times> times.
things="modules $asked chart image"
tally() {
  local name=$1 want_status=$2 waits=$3 other=$4 times=$5 what want got
  want="waits=$waits" got="waits=$(count 'sleep 30$')"
  for what in $things; do
    if [[ $what == "$other" ]]; then want+=" $what=$times"; else want+=" $what=1"; fi
    got+=" $what=$(count "$what ")"
  done
  [[ $status == "$want_status" && $got == "$want" ]] && return
  fail "$name: got $got, want status $want_status and $want"
}

# The command that names a thing in the messages of downloads.sh.
command_of() {
  case $1 in
  modules) echo "go mod download" ;;
  chart) echo chart ;;
  image) echo "docker pull --quiet $image" ;;
  *) echo "get_tools $1" ;;
  esac
}

fresh
run
tally "all there at once" 0 0 none 1
grep -qxF "image docker pull --quiet $image" "$calls" || fail "the node image is not pulled with its digest"
(($(count 'timeout -k 10 300 bash ') == $(wc -w <<<"$things"))) || fail "not every try has a limit of 300 seconds"
# "make up" asks get-tools.sh and "chart" again. What is there must not be downloaded again.
run
[[ $status == 0 && $(grep -c ' curl ' "$calls" || true) == 0 ]] || fail "a second run downloads files again"

# One case for each of the four parts: the modules, the tools (the first of them), the chart and the image.
for what in modules helm chart image; do
  fresh
  echo 2 >"$plan/$what"
  run
  tally "$what fails twice" 0 2 "$what" 3
  [[ $out == *"try 1 of 40, still missing: $(command_of "$what")"$'\n'* ]] ||
    fail "$what fails twice: no line says what is still missing"

  fresh
  echo 999 >"$plan/$what"
  run
  tally "$what never works" 1 39 "$what" 40
  [[ $(tail -n 1 <<<"$out") == "FAIL: still missing after 40 tries: $(command_of "$what")" ]] ||
    fail "$what never works: the last line does not name it, and only it"
done

# A try that gets no answer is stopped, and the next one is made. Each of the four parts, as above.
for what in modules helm chart image; do
  fresh
  touch "$plan/silent-$what"
  command_of "$what" >"$plan/cut"
  run
  tally "$what never answers once" 0 1 "$what" 2
done

# A wrong file is never taken, however often it arrives.
for what in kind chart; do
  fresh
  touch "$plan/wrong-$what"
  run
  tally "$what with a wrong sha256" 1 39 "$what" 40
  [[ $(tail -n 1 <<<"$out") == *": $(command_of "$what")" ]] || fail "$what with a wrong sha256 is not named"
  [[ ! -e $made/.tools/bin/kind || $what != kind ]] || fail "kind with a wrong sha256 was kept"
done

fresh
printf '    image: %s\n' a@sha256:1 b@sha256:2 a@sha256:1 >"$made/bed/kind.yaml"
run
[[ $status == 0 && $(grep '^image ' "$calls") == "image docker pull --quiet a@sha256:1
image docker pull --quiet b@sha256:2" ]] || fail "two images, one of them twice, are not each pulled once"

fresh
echo 'nodes: []' >"$made/bed/kind.yaml"
run
[[ $status == 1 && $out == *"FAIL: no image in bed/kind.yaml"* ]] || fail "a kind.yaml with no image passes"

((failed == 0)) || exit 1
ok=1
echo "OK: downloads.sh waits for the modules, tools, chart and node image, and names what never came"
