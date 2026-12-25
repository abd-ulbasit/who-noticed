#!/usr/bin/env bash
# Try scripts/blindspot.sh on specs/blindspot.tsv and on copies of it with one mistake planted in
# each. No network: for --download and --keep, a stand-in for curl gives an archive of files with made-up words.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
# Only the last line sets "ok": see bed/healthy_test.sh.
ok=
trap 'rm -rf "$tmp"; [[ -n $ok ]] || exit 1' EXIT
list=specs/blindspot.tsv
copy=$tmp/copy.tsv

scripts/blindspot.sh

# refused <mistake> <words that the message must hold> <command>...
refused() {
  local mistake=$1 words=$2 said
  shift 2
  if said=$("$@" 2>&1) || [[ $said != *"$words"* ]]; then
    printf 'FAIL: %s was not caught:\n%s\n' "$mistake" "$said" >&2
    exit 1
  fi
  echo "OK: $mistake is caught"
}

# planted <mistake> <words> <sed script>: the check of the form on a copy with that change.
planted() {
  sed "$3" "$list" >"$copy"
  refused "$1" "$2" scripts/blindspot.sh "$copy"
}

# Lines 1 to 3 are the header, line 4 is a fault file and lines 5 to 9 are result files.
planted "another commit in the header" "header" '2s/ 2dbac/ 3dbac/'
planted "a line dropped" "these lines are not there" '4d'
planted "a sha256 of 63 digits" "sha256" '4s/.$//'
planted "a sha256 with another letter" "sha256" '4s/.$/g/'
planted "a result compared with another set" "these lines are not there" '5s/stack-defaults/&+blindspot/'
# A file of another fault from the same folder, and a trial number that there is not.
planted "another fault's result file" "these lines are not there" '5s/webhook-down/disk-full/'
planted "another fault's fault file" "these lines are not there" '15s/kubelet-stopped/disk-full/'
planted "a sixth trial" "these lines are not there" '9s/-5[.]json/-6.json/'
# The number of lines of each kind stays right, so only the rule about paths can see it.
{ sed -n '1,5p' "$list"; sed -n '5p' "$list"; sed -n '7,$p' "$list"; } >"$copy"
refused "one path twice" "twice" scripts/blindspot.sh "$copy"

# archive <made-up words>: what GitHub would send, with every file of the list holding these words.
commit=$(sed -n 's/.*at commit \([0-9a-f]*\)[.]$/\1/p' "$list")
archive() {
  local path top="$tmp/made/blindspot-$commit"
  rm -rf "$tmp/made"
  while IFS=$'\t' read -r _ _ path _; do
    mkdir -p "$(dirname "$top/$path")" && echo "$1" >"$top/$path"
  done < <(tail -n +4 "$list")
  tar -czf "$tmp/archive.tar.gz" -C "$tmp/made" "blindspot-$commit"
}
archive made-up

mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<END
#!/bin/sh
# As curl with -o PATH and one address behind it, but it copies the made-up archive. Each call is a line in "calls".
while [ "\$1" != -o ]; do shift; done
echo "\$3" >>"$tmp/calls"
cp "$tmp/archive.tar.gz" "\$2" || exit 22
END
# And mktemp makes everything in one folder, to see what is left at the end.
mkdir "$tmp/left"
cat >"$tmp/bin/mktemp" <<END
#!/bin/sh
exec /usr/bin/mktemp "\$@" "$tmp/left/XXXXXX"
END
chmod +x "$tmp/bin/curl" "$tmp/bin/mktemp"

# A list whose checksums are those of the made-up words. Then one digit of one of them is changed.
made=$(echo made-up | shasum -a 256)
awk -F'\t' -v OFS='\t' -v sha="${made%% *}" 'NR > 3 {$4 = sha} 1' "$list" >"$tmp/made.tsv"
PATH=$tmp/bin:$PATH scripts/blindspot.sh --download "$tmp/made.tsv" >/dev/null
[[ $(<"$tmp/calls") == "https://codeload.github.com/aymen-nasri/blindspot/tar.gz/$commit" ]] ||
  { echo "FAIL: not one download, of the archive of the pinned commit: $(<"$tmp/calls")" >&2; exit 1; }
digit=0
[[ $made != 0* ]] || digit=1
sed "4s/.\{64\}\$/$digit${made:1:63}/" "$tmp/made.tsv" >"$copy"
refused "one digit changed in a checksum" "FAILED" env PATH="$tmp/bin:$PATH" scripts/blindspot.sh --download "$copy"

# --keep leaves the files, and a copy of the rule file that replay can read, also a second time.
for _ in 1 2; do PATH=$tmp/bin:$PATH scripts/blindspot.sh --keep "$tmp/kept" "$tmp/made.tsv" >/dev/null; done
cmp "$tmp/kept/rules/blindspot.rules.yml" "$tmp/kept/rules-yaml/blindspot.rules.yaml"
[[ -f $tmp/kept/faults/nodes/kubelet-stopped.yaml ]] || { echo "FAIL: --keep lost a file" >&2; exit 1; }
echo "OK: --keep leaves the files and the .yaml copy"
refused "a wrong checksum with --keep" "FAILED" env PATH="$tmp/bin:$PATH" scripts/blindspot.sh --keep "$tmp/kept" "$copy"
[[ ! -e $tmp/kept/rules-yaml/blindspot.rules.yaml ]] || { echo "FAIL: a copy is left of files that failed" >&2; exit 1; }

# The kept files are there from before. They must not stand for one that the archive lacks, nor for a changed one.
PATH=$tmp/bin:$PATH scripts/blindspot.sh --keep "$tmp/kept" "$tmp/made.tsv" >/dev/null
tar -czf "$tmp/archive.tar.gz" -C "$tmp/made" --exclude kubelet-stopped.yaml "blindspot-$commit"
refused "a file that the archive lacks" "cannot take the listed files out of the archive of commit $commit" \
  env PATH="$tmp/bin:$PATH" scripts/blindspot.sh --keep "$tmp/kept" "$tmp/made.tsv"
archive other
refused "other words in the archive" "FAILED" env PATH="$tmp/bin:$PATH" scripts/blindspot.sh --keep "$tmp/kept" "$tmp/made.tsv"
[[ ! -e $tmp/kept/rules-yaml/blindspot.rules.yaml ]] || { echo "FAIL: a copy is left of files that failed" >&2; exit 1; }

mv "$tmp/archive.tar.gz" "$tmp/away"
refused "a download that fails" "cannot get the archive of commit $commit" \
  env PATH="$tmp/bin:$PATH" scripts/blindspot.sh --download "$tmp/made.tsv"
[[ -z $(ls -A "$tmp/left") ]] || { echo "FAIL: something temporary is left: $(ls "$tmp/left")" >&2; exit 1; }
[[ -f $tmp/kept/faults/nodes/kubelet-stopped.yaml ]] || { echo "FAIL: the folder of --keep was cleaned up" >&2; exit 1; }
echo "OK: nothing temporary is left, and the folder of --keep stays"

ok=1
echo "OK: blindspot.sh"
