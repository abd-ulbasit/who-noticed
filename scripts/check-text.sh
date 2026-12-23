#!/usr/bin/env bash
# Fail on an em dash, a home path, an email address or a token. Usage: check-text.sh [FILE...]
# Without arguments: in every text file git does not ignore. Skipped: LICENSE (the licence text as
# published), and binary files.
# With arguments: in these files and no others, for files git does not know, such as a recording's.
# A path is from the repository root, or absolute.
set -euo pipefail
cd "$(dirname "$0")/.."
# In a UTF-8 locale a byte that is not UTF-8 can hide a matching line from grep, and can make the cut
# of macOS fail. In the C locale every byte is a character, and the patterns here are ASCII ranges.
export LC_ALL=C

em_dash=$(printf '\xe2\x80\x94')
checks=(
  "em dash|$em_dash"
  'home path|/(Users|home)/[A-Za-z0-9._-]+'
  'email address|[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+\.)+[A-Za-z]{2,}'
  # Since 2026 a ghs_ token, such as the one a workflow holds, is ghs_APPID_JWT, with _ . and - in it.
  # sk- must start a word, or names like "disk-pressure-..." match. In JSON a line break or a tab
  # before it is written as two characters, such as \n, so those count as a start too.
  'token or key|(AKIA|ASIA)[0-9A-Z]{16}|gh[pour]_[A-Za-z0-9]{30,}|ghs_[A-Za-z0-9._-]{30,}|github_pat_[A-Za-z0-9_]{30,}|(^|[^A-Za-z0-9]|\\[nrt])sk-[A-Za-z0-9_-]{30,}|xox[abprs]-[A-Za-z0-9-]{10,}|AIza[0-9A-Za-z_-]{35}|-----BEGIN [A-Z ]*PRIVATE KEY'
)

files=()
binary=-I
if (($#)); then
  # A named file is never skipped. -a reads it even if it looks binary.
  binary=-a
  for file; do
    [[ -f $file ]] || { echo "FAIL: not a file: $file" >&2; exit 1; }
    files+=("$file")
  done
else
  while IFS= read -r -d '' file; do
    [[ $file == LICENSE || ! -f $file ]] || files+=("$file")
  done < <(git ls-files -z --cached --others --exclude-standard)
fi
((${#files[@]})) || { echo "no files to check" >&2; exit 1; }
# grep reads "-" as standard input, also after "--". With ./ in front, a name is only ever a file.
files=("${files[@]/#-/./-}")

failed=0
for check in "${checks[@]}"; do
  # Keep only file and line, so a real secret is not copied into a log.
  status=0
  # grep ends with 1 when it finds nothing. A failing cut must not look like that, so it ends with 2.
  found=$(grep -HnE "$binary" -e "${check#*|}" "${files[@]}" | { cut -d: -f1,2 || exit 2; }) || status=$?
  ((status < 2)) || { echo "grep or cut failed on the ${check%%|*} check" >&2; exit 1; }
  if [[ -n $found ]]; then
    echo "FAIL: ${check%%|*} in:" >&2
    echo "$found" >&2
    failed=1
  fi
done
((failed == 0)) || exit 1
echo "OK: text check, ${#files[@]} files"
