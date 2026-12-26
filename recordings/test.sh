#!/usr/bin/env bash
# Try the scripts of the recordings on made-up runs, without a network: the lines for the index,
# then getting a recording back from a file URL with those lines, what the workflow hides and what
# it refuses to publish.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT

# expect <case> <status> <text the output must hold> command...
failed=0
expect() {
  local name=$1 want_status=$2 want=$3 out status=0
  shift 3
  out=$("$@" 2>&1) || status=$?
  [[ $status == "$want_status" && $out == *"$want"* ]] && return
  printf 'FAIL: %s: status %s, output:\n%s\n' "$name" "$status" "$out" >&2
  failed=1
}

# run <folder> <id> <accepted> <problems as JSON> [text in the manifest] [bed_sha256 as JSON]:
# what the recorder leaves.
run() {
  local dir=$1 id=$2 files=$tmp/files/$2
  local bed=${6:-\"bed-of-$id\"}
  mkdir -p "$dir" "$files"
  printf '{"id":"%s","output":"%s","bed_sha256":%s}\n' "$id" "${5:-fine}" "$bed" >"$files/manifest.json"
  tar -czf "$dir/$id.tar.gz" -C "$files" manifest.json
  printf '{"format":1,"id":"%s","fault":"02","trial":false,"accepted":%s,"problems":%s,"archive":"%s.tar.gz","bytes":7,"sha256":"%s"}\n' \
    "$id" "$3" "$4" "$id" "$(shasum -a 256 "$dir/$id.tar.gz" | awk '{print $1}')" >"$dir/$id.json"
}
sum() { shasum -a 256 "$1" | awk '{print $1}'; }

release=$tmp/release
run "$release" 02-good true '[]'
run "$release" 02-rejected false '["the first problem","a second\none\twith a tab"]'
index=$root/recordings/index-lines.sh
index_lines=$("$index" "$release" "file://$release" 2>/dev/null) || index_lines="status $?"
want=$(printf '02-good\t02\tyes\t\t7\t%s\tfile://%s/02-good.tar.gz\tbed-of-02-good\n' "$(sum "$release/02-good.tar.gz")" "$release"
  printf '02-rejected\t02\tno\tthe first problem; a second\\none\\twith a tab\t7\t%s\tfile://%s/02-rejected.tar.gz\tbed-of-02-rejected' \
    "$(sum "$release/02-rejected.tar.gz")" "$release")
[[ $index_lines == "$want" ]] || { printf 'FAIL: the lines of two runs:\n%s\n' "$index_lines" >&2; failed=1; }
header=$(printf 'id\tfault\taccepted\treason\tbytes\tsha256\turl\tbed_sha256')
[[ $(head -n 1 "$root/recordings/index.tsv") == "$header" ]] ||
  { echo "FAIL: the columns of recordings/index.tsv are not those of the lines" >&2; failed=1; }

# refused <case> <folder> <message>: what must stop the publish job. It may not print a line.
refused() {
  local name=$1 out status=0
  out=$("$index" "$2" url 2>"$tmp/said") || status=$?
  [[ $status == 1 && -z $out && $(cat "$tmp/said") == *"$3"* ]] && return
  printf 'FAIL: %s: status %s, lines:\n%s\nmessages:\n%s\n' "$name" "$status" "$out" "$(cat "$tmp/said")" >&2
  failed=1
}
empty=$tmp/empty && mkdir "$empty"
refused "no archive" "$empty" "FAIL: no archive in $empty"
# download-artifact makes no folder when no run left an archive.
refused "no folder" "$tmp/none" "FAIL: no archive in $tmp/none"
# A good run that sorts before the one under test, and one that sorts after it, so that a check has
# to reach every run, whatever its place.
for folder in home mail no-bed empty-bed; do
  run "$tmp/$folder" 02-a-good true '[]'
  run "$tmp/$folder" 02-z-good true '[]'
done
# The home path and the address are put together here, so that this file passes the text check.
run "$tmp/home" 02-home true '[]' "$(printf '/%s/someone' Users)"
refused "a home path in a manifest" "$tmp/home" "FAIL: home path in:"
run "$tmp/mail" 02-mail false "$(printf '["ask someone%sexample.com"]' @)"
refused "an address in ID.json" "$tmp/mail" "FAIL: email address in:"
run "$tmp/no-bed" 02-no-bed true '[]' fine null
refused "a manifest without bed_sha256" "$tmp/no-bed" "FAIL: no bed_sha256 in the manifest of 02-no-bed"
run "$tmp/empty-bed" 02-empty-bed true '[]' fine '""'
refused "a manifest with an empty bed_sha256" "$tmp/empty-bed" "FAIL: no bed_sha256 in the manifest of 02-empty-bed"
run "$tmp/changed" 02-changed true '[]'
echo >>"$tmp/changed/02-changed.tar.gz"
refused "an archive that is not the one ID.json names" "$tmp/changed" "FAIL: the sha256 of 02-changed.tar.gz"
run "$tmp/half" 02-half true '[]'
run "$tmp/half" 02-other true '[]'
rm "$tmp/half/02-other.json"
refused "an archive without its ID.json" "$tmp/half" "FAIL: 2 archives and 1 files ID.json"
rm "$tmp/half/02-half.tar.gz"
refused "an ID.json without its archive" "$tmp/half" "FAIL: no archive for 02-half.json"

# get.sh reads the index of the repository it is in, so it runs from a copy.
repo=$tmp/repo
mkdir -p "$repo/recordings"
cp "$root/recordings/get.sh" "$repo/recordings/"
{ cat "$root/recordings/index.tsv" && echo "$index_lines"; } >"$repo/recordings/index.tsv"
get=$repo/recordings/get.sh
expect "get a recording" 0 "OK: 02-good is in" "$get" 02-good
cmp -s "$repo/.recordings/02-good/manifest.json" "$tmp/files/02-good/manifest.json" ||
  { echo "FAIL: get a recording: not the manifest that was released" >&2; failed=1; }
expect "a recording that is there already" 1 "is there already" "$get" 02-good
expect "get it into another folder" 0 "OK: 02-good is in $tmp/into/it/02-good" "$get" 02-good "$tmp/into/it"
cmp -s "$tmp/into/it/02-good/manifest.json" "$tmp/files/02-good/manifest.json" ||
  { echo "FAIL: get it into another folder: not the manifest that was released" >&2; failed=1; }
# An archive that stops in the middle, listed with its own checksum: tar unpacks a part and fails.
head -c 100000 /dev/urandom >"$tmp/files/02-good/blocks"
tar -czf "$tmp/whole.tar.gz" -C "$tmp/files/02-good" manifest.json blocks
head -c 50000 "$tmp/whole.tar.gz" >"$release/02-half.tar.gz"
printf '02-half\t02\tyes\t\t7\t%s\tfile://%s/02-half.tar.gz\tbed\n' "$(sum "$release/02-half.tar.gz")" "$release" \
  >>"$repo/recordings/index.tsv"
if "$get" 02-half "$tmp/into/it" >/dev/null 2>&1 || [[ -e $tmp/into/it/02-half ]]; then
  echo "FAIL: a half unpacked recording: get.sh passed, or left a folder with its name" >&2
  failed=1
fi
expect "an id that is not in the index" 2 'got "02-nothing"' "$get" 02-nothing
expect "the header of the index" 2 'got "id"' "$get" id
# Another archive under the same name: only the checksum of the index can tell.
cp "$release/02-good.tar.gz" "$release/02-rejected.tar.gz"
expect "a wrong checksum" 1 "recordings/index.tsv wants" "$get" 02-rejected
[[ ! -e $repo/.recordings/02-rejected ]] || { echo "FAIL: a wrong checksum: the folder is there" >&2; failed=1; }

# The recorder and bed/healthy.sh name alerts while they wait for a healthy bed. The logs of the
# workflow are public.
printf '12:00:00 not healthy yet: alert pending: MadeUpName; alert firing: Other_1; pod not ready: a/b\n' >"$tmp/log"
hidden=$("$root/recordings/hide-alerts.sh" <"$tmp/log")
want="12:00:00 not healthy yet: alert pending: (name hidden); alert firing: (name hidden); pod not ready: a/b"
[[ $hidden == "$want" ]] || { printf 'FAIL: names of alerts are not hidden:\n%s\n' "$hidden" >&2; failed=1; }

# The list of runs: the real one, then made-up ones with one mistake each, between two good lines.
runs=$root/recordings/check-runs.sh
expect "recordings/runs.tsv" 0 "" "$runs" "$root/recordings/runs.tsv"
# listed <case> <status> <message> <line>...: a list with the header and LINE between two good lines.
listed() {
  local name=$1 status=$2 message=$3
  shift 3
  { printf 'run\tattempt\tkind\twhy\n11\t1\tplanted\ta guard\n'
    printf '%b\n' "$@"
    printf '12\t1\treleased\tfirst wave\n'; } >"$tmp/runs.tsv"
  expect "a list of runs: $name" "$status" "$message" "$runs" "$tmp/runs.tsv"
}
listed "a trial, and a second attempt" 0 "" '13\t1\ttrial\tthe bed' '13\t2\tnot released\trepeated in place'
listed "spaces for a tab" 1 "line 3: not 4 columns" '13\t1 trial\tthe bed'
listed "a column too many" 1 "line 3: not 4 columns" '13\t1\ttrial\tthe bed\tmore'
listed "an empty line" 1 "line 3: not 4 columns" ''
listed "a letter in the run number" 1 "line 3: the run is not a number" '13a\t1\ttrial\tthe bed'
listed "attempt 0" 1 "line 3: the attempt is not a number" '13\t0\ttrial\tthe bed'
listed "a zero before the run number" 1 "line 3: the run is not a number" '013\t1\ttrial\tthe bed'
listed "a letter before the attempt" 1 "line 3: the attempt is not a number" '13\tx1\ttrial\tthe bed'
listed "a letter after the attempt" 1 "line 3: the attempt is not a number" '13\t1x\ttrial\tthe bed'
listed "more before a kind" 1 "line 3: the kind is not" '13\t1\tunreleased\tthe bed'
listed "more after a kind" 1 "line 3: the kind is not" '13\t1\ttrials\tthe bed'
listed "no reason" 1 "line 3: no reason" '13\t1\ttrial\t '
listed "an attempt twice" 1 "line 3: this attempt of this run is listed already" '11\t1\ttrial\tagain'
printf 'run\tattempt\tkind\n' >"$tmp/runs.tsv"
expect "a list of runs: another header" 1 "line 1: the header" "$runs" "$tmp/runs.tsv"
: >"$tmp/runs.tsv"
expect "a list of runs: an empty file" 1 "is empty" "$runs" "$tmp/runs.tsv"

# Asking to publish what the release step would skip must fail, or the job ends green without one.
may=$root/recordings/may-publish.sh
for publish in true false; do
  for trial in true false; do
    for ref in refs/heads/main refs/heads/other; do
      status=0 said=
      [[ $publish == true && ($trial == true || $ref != refs/heads/main) ]] &&
        status=1 said="FAIL: publish needs trial off and the branch main"
      expect "publish=$publish trial=$trial $ref" "$status" "$said" "$may" "$publish" "$trial" "$ref"
    done
  done
done
# The workflow is not run here. These pieces of it keep trials and branches unreleased, and keep the
# good runs when one is rejected. Whole pieces: a line alone, such as that of TRIAL, is there twice.
workflow=$(<"$root/.github/workflows/record.yml")
# has [start of the line that must follow] <<lines that record.yml must hold, together and as they are
has() {
  local lines
  lines=$(cat)
  [[ $'\n'$workflow$'\n' == *$'\n'"$lines"$'\n'"${1-}"* ]] && return
  printf 'FAIL: record.yml does not have these lines:\n%s\n' "$lines" >&2
  failed=1
}
# A recording is never repeated in place: in the job "record", the guard is the step before the
# checkout. The line of its matrix says which job this is. The steps that run after a failure stay
# away from a second attempt, so that the job ends with its message.
has '      - uses: actions/checkout@' <<'END'
        fault: ${{ fromJSON(inputs.faults) }}
    steps:
      # A recording is never repeated in place. "publish" has no such step, so it alone may be repeated.
      - run: |
          [[ $GITHUB_RUN_ATTEMPT == 1 ]] || { echo "FAIL: a recording is never repeated in place. Start a new run." >&2; exit 1; }
END
has <<'END'
        if: always() && github.run_attempt == 1
        with:
          name: recording-${{ strategy.job-index }} # the same fault can be in the list twice
END
has <<'END'
      - run: make down
        if: always() && github.run_attempt == 1
END
# "publish", the last job, may be repeated. So nothing in it asks which attempt this is.
publish_job=${workflow#*$'\n  publish:\n'}
[[ $publish_job != *run_attempt* && $publish_job != *RUN_ATTEMPT* ]] ||
  { echo "FAIL: the job publish of record.yml asks for the attempt, but it alone may be repeated" >&2; failed=1; }
# GitHub's answer about a run has no inputs: its name says what it was.
has <<'END'
run-name: record, ${{ inputs.trial && 'trial' || 'full' }}, publish ${{ inputs.publish }}, ${{ inputs.faults }}
END
# The guard with the values it gets. The next step follows at once, so nothing can switch it off.
has '      - uses: actions/setup-go@' <<'END'
      - run: recordings/may-publish.sh "$PUBLISH" "$TRIAL" "$GITHUB_REF"
        env:
          PUBLISH: ${{ inputs.publish }}
          TRIAL: ${{ inputs.trial }}
END
# The downloads come before the cluster, and a step that fails there ends the job. The lines that
# follow it are part of the piece, so that nothing can be added to the step.
has <<'END'
      # Before the cluster, while waiting for a server costs nothing. The script says what it does not cover.
      - run: recordings/downloads.sh
      # Before the cluster, so that the compiler does not load the machine that is measured.
      # A built program, because "go run" turns exit status 2 into 1.
      - run: go build -o .tools/bin/noticed ./cmd/noticed
      - run: make up 2>&1 | recordings/hide-alerts.sh
        shell: bash # with pipefail
END
has <<'END'
  publish:
    needs: record
    if: ${{ !cancelled() }} # also when a run was rejected, or the good ones would be lost
END
has <<'END'
      - name: Release
        if: ${{ inputs.publish && !inputs.trial && github.ref == 'refs/heads/main' }}
END

((failed == 0)) || exit 1
ok=1
echo "OK: recordings"
