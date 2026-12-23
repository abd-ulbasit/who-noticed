#!/usr/bin/env bash
# Try scripts/close-milestone-1.sh on a made-up run: one that passes, then one plant for each point.
# A copy of the script runs in a made-up repository. "go test" is the real one, on a tiny module.
# "noticed score" is a stand-in, because the real one needs whole recordings.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
repo=$tmp/repo
real_go=$(command -v go)
replay=.runs/02-run/stack-defaults.json
skipped=recordings/skipped-injection/02-20261223T191206Z-0954.json
unset SKIPPED # or a value from outside would stand for the committed run
"$root/scripts/get-tools.sh" jq
jq=$root/.tools/bin/jq

mkdir "$tmp/bin"
cat >"$tmp/bin/go" <<END
#!/usr/bin/env bash
real_go='$real_go'
END
cat >>"$tmp/bin/go" <<'END'
if [[ $1 == run ]]; then
  set=$7
  echo "MadeUpAlert: verdict named" # what noticed says may not come through
  [[ $* == "run ./cmd/noticed score -recording 02-run -set $set -fault .tools/wrong-target/02.yaml -out .tools/wrong-target/$set.score.json" ]] || exit 1
  [[ ! -f stand-in/$set.json ]] || cp "stand-in/$set.json" ".tools/wrong-target/$set.score.json"
  [[ ! -f stand-in/fails ]] || exit 1
  exit 0
fi
args=()
for arg; do
  [[ $arg == -count=1 && -f drop-count ]] || args+=("$arg")
done
exec "$real_go" "${args[@]}"
END
# The jq on PATH always fails: the script has to take the pinned one.
printf '#!/bin/sh\nexit 127\n' >"$tmp/bin/jq"
chmod +x "$tmp/bin/go" "$tmp/bin/jq"

# A fresh made-up repository in which every point holds. The skipped run is the committed one.
madeup() {
  rm -rf "$repo"
  mkdir -p "$repo"/{scripts,specs/faults,specs/scores/cases,internal/score,recordings/skipped-injection,.runs/02-run,.tools/bin,stand-in}
  cp "$root"/scripts/{close-milestone-1.sh,get-tools.sh,tools.txt} "$repo/scripts/"
  ln -s "$jq" "$jq.sha256" "$repo/.tools/bin/"
  cp "$root/specs/faults/02.yaml" "$repo/specs/faults/"
  cp "$root/$skipped" "$repo/$skipped"
  printf 'module madeup\n\ngo 1.26\n' >"$repo/go.mod"
  # A case file says what its case does: nothing, skip or fail.
  : >"$repo/specs/scores/cases/named.yaml"
  : >"$repo/specs/scores/cases/wrong-target.yaml"
  cat >"$repo/internal/score/score_test.go" <<'END'
package score

import (
	"os"
	"strings"
	"testing"
)

func TestExpectedScores(t *testing.T) {
	cases, _ := os.ReadDir("../../specs/scores/cases")
	for _, c := range cases {
		t.Run(strings.TrimSuffix(c.Name(), ".yaml"), func(t *testing.T) {
			switch says, _ := os.ReadFile("../../specs/scores/cases/" + c.Name()); string(says) {
			case "skip\n":
				t.Skip("MadeUpAlert")
			case "fail\n":
				t.Error("MadeUpAlert")
			}
		})
	}
}
END
  printf '{"recording":"02-run","set":{"name":"stack-defaults"},"agreement":{"same":true,"compared":1,"largest_seconds":60},"alerts":["MadeUpAlert"]}\n' >"$repo/$replay"
  local set
  for set in stack-defaults awesome; do
    printf '{"recording":"02-run","set":{"name":"%s"},"fault":"02","scored":true,"quiet_used":["q1","q2","q3"],"verdict":"named","new":["MadeUpAlert"]}\n' \
      "$set" >"$repo/.runs/02-run/$set.score.json"
    printf '{"recording":"02-run","set":{"name":"%s"},"scored":true,"target_changed":true,"verdict":"misleading","new":["MadeUpAlert"]}\n' \
      "$set" >"$repo/stand-in/$set.json"
  done
}

failed=0
report() {
  printf 'FAIL: %s: status %s, output:\n%s\n' "$1" "$status" "$out" >&2
  failed=1
}
# Run the script on the made-up run. Whatever it finds, it may not say a verdict or name an alert.
closing() {
  status=0
  out=$(cd "$repo" && PATH="$tmp/bin:$PATH" scripts/close-milestone-1.sh 02-run 2>&1) || status=$?
  ! grep -qE 'MadeUpAlert|named|symptom|misleading|unjudged|silent' <<<"$out" || report "a verdict or a name is printed"
}
# plant <case> <the lines that must say FAIL, and no others> command...: the command spoils a fresh run.
plant() {
  local name=$1 want=$2
  shift 2
  madeup
  (cd "$repo" && "$@")
  closing
  [[ $status == 1 && $(grep '^FAIL' <<<"$out") == "$want" ]] || report "$name"
}
# change <file> <jq expression>
change() { "$jq" "$2" "$1" >"$1.new" && mv "$1.new" "$1"; }
write() { printf '%s\n' "$2" >"$1"; }
# says <text>: the last run of the script said why a file could not be used.
says() { [[ $out == *"$1"* ]] || report "not said: $1"; }

madeup
closing
[[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == 10 && $out == *"OK: milestone 1 may be closed"* ]] || report "a run that passes"
# The copy for the wrong target has that target alone, and the rest of the fault file.
copy=$(<"$repo/.tools/wrong-target/02.yaml")
[[ $copy == *$'target:\n  - \'{job="kube-controller-manager"}\'\nconsequences:'* && $copy != *kube-scheduler\"* ]] ||
  { printf 'FAIL: the fault file with the wrong target:\n%s\n' "$copy" >&2; failed=1; }
# Every verdict but "named" is one that a wrong target may get. The made-up run has "misleading".
for verdict in symptom unjudged silent; do
  madeup
  change "$repo/stand-in/awesome.json" ".verdict = \"$verdict\""
  closing
  [[ $status == 0 && $(grep -c '^OK: ' <<<"$out") == 10 ]] || report "a wrong target with the verdict $verdict"
done

compared="FAIL: at least one alert is compared: $replay"
same="FAIL: live and replayed alerts are the same set: $replay"
within="FAIL: live and replayed alerts are within 60 seconds: $replay"
all_three="$compared"$'\n'"$same"$'\n'"$within"
plant "nothing compared" "$compared" change "$replay" '.agreement.compared = 0'
# A file that was read and says no is a result of the run, not a file that could not be used.
[[ $out != *"no such file"* && $out != *"not one JSON value"* ]] || report "a readable file is called unusable"
plant "compared is no number" "$compared" change "$replay" '.agreement.compared = "MadeUpAlert"'
plant "not the same set" "$same" change "$replay" '.agreement.same = false'
plant "no same" "$same" change "$replay" 'del(.agreement.same)'
plant "61 seconds apart" "$within" change "$replay" '.agreement.largest_seconds = 60.001'
plant "no largest_seconds" "$within" change "$replay" 'del(.agreement.largest_seconds)'
plant "no replay file" "$all_three" rm "$replay"
says "no such file: $replay"
plant "broken JSON" "$all_three" write "$replay" '{"alerts":"MadeUpAlert'
says "not one JSON value: $replay"
plant "an empty replay file" "$all_three" cp /dev/null "$replay"
says "not one JSON value: $replay"
twice() { cat "$replay" "$replay" >new && mv new "$replay"; }
plant "two values in the replay file" "$all_three" twice
says "not one JSON value: $replay"
plant "agreement is a text" "$all_three" change "$replay" '.agreement = "MadeUpAlert"'
plant "the replay of another run" "$all_three" change "$replay" '.recording = "02-other"'

scored() { echo "FAIL: fault 2 is scored with at least three quiet runs: .runs/02-run/$1.score.json"; }
for set in stack-defaults awesome; do
  file=.runs/02-run/$set.score.json
  plant "$set: not scored" "$(scored "$set")" change "$file" '.scored = false'
  plant "$set: no score file" "$(scored "$set")" rm "$file"
done
file=.runs/02-run/awesome.score.json
plant "two quiet runs" "$(scored awesome)" change "$file" '.quiet_used = ["q1","q2"]'
plant "one quiet run three times" "$(scored awesome)" change "$file" '.quiet_used = ["q1","q1","q1"]'
plant "quiet_used is a text" "$(scored awesome)" change "$file" '.quiet_used = "q1q2q3"'
plant "the score of another fault" "$(scored awesome)" change "$file" '.fault = "03"'
plant "the score of another set" "$(scored awesome)" change "$file" '.set.name = "stack-defaults"'

wrong() { echo "FAIL: a wrong target does not pass for the right one: .tools/wrong-target/$1.score.json, log in .tools/wrong-target/$1.log"; }
both="$(wrong stack-defaults)"$'\n'"$(wrong awesome)"
for set in stack-defaults awesome; do
  file=stand-in/$set.json
  plant "$set: the wrong target is taken" "$(wrong "$set")" change "$file" '.verdict = "named"'
  plant "$set: the wrong target is not scored" "$(wrong "$set")" change "$file" '.scored = false | .verdict = ""'
done
file=stand-in/awesome.json
plant "no verdict" "$(wrong awesome)" change "$file" 'del(.verdict)'
plant "scored against the recorded target" "$(wrong awesome)" change "$file" '.target_changed = false'
plant "the wrong target on another run" "$(wrong awesome)" change "$file" '.recording = "02-other"'
plant "the wrong target on another set" "$(wrong awesome)" change "$file" '.set.name = "stack-defaults"'
plant "noticed score fails" "$both" write stand-in/fails yes
stale() {
  mkdir -p .tools/wrong-target
  mv stand-in/awesome.json .tools/wrong-target/awesome.score.json
}
plant "a score left from before" "$(wrong awesome)" stale
plant "the wrong target is a right one" "$both" write specs/faults/02.yaml \
  "$(sed 's/^target:$/&\n  - '\''{job="kube-controller-manager"}'\''/' "$root/specs/faults/02.yaml")"

rejected="FAIL: a run with a skipped injection is rejected for it: $skipped"
plant "a trial that stopped early, but injected" "$rejected" change "$skipped" '.problems -= ["the injection was skipped"]'
plant "an accepted run" "$rejected" change "$skipped" '.accepted = true'
plant "a quiet run" "$rejected" change "$skipped" '.fault = "quiet"'
plant "problems is one text" "$rejected" change "$skipped" '.problems = "the injection was skipped"'
plant "no ID.json" "$rejected" rm "$skipped"
# SKIPPED names another file.
SKIPPED=none.json plant "SKIPPED is not there" "FAIL: a run with a skipped injection is rejected for it: none.json" true

scores="FAIL: the expected scores come out right, a wrong target among them: specs/scores, log in .tools/expected-scores.log"
plant "a case fails" "$scores" write specs/scores/cases/named.yaml fail
plant "a case is skipped" "$scores" write specs/scores/cases/named.yaml skip
plant "no case with a wrong target" "$scores" rm specs/scores/cases/wrong-target.yaml
renamed() { sed 's/TestExpectedScores/TestScores/' internal/score/score_test.go >new && mv new internal/score/score_test.go; }
plant "the test is renamed" "$scores" renamed
skip_all() { sed 's/^func Test.*/&\n\tt.Skip()/' internal/score/score_test.go >new && mv new internal/score/score_test.go; }
plant "the whole test is skipped" "$scores" skip_all
# Without -count=1, which drop-count takes away, the second run of go test answers from its cache. Go
# does not cache a test that read a file changed just now, so the files get an old time.
cached() {
  touch drop-count && find . -exec touch -t 202601010000 {} + &&
    PATH="$tmp/bin:$PATH" scripts/close-milestone-1.sh 02-run >/dev/null
}
plant "a cached test run" "$scores" cached

madeup
rm "$repo/specs/faults/02.yaml"
closing
[[ $status != 0 && $out == *specs/faults/02.yaml* && $out != *"may be closed"* ]] || report "no fault file"
status=0
out=$("$repo/scripts/close-milestone-1.sh" 2>&1) || status=$?
[[ $status == 2 && $out == "usage: scripts/close-milestone-1.sh RUN" ]] || report "no run named"

((failed == 0)) || exit 1
ok=1
echo "OK: closing script of milestone 1"
