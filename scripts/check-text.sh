#!/usr/bin/env bash
# Fail on an em dash, a home path, an email address or a token. Usage: check-text.sh [FILE...]
# Without arguments: in every text file git does not ignore. Skipped: LICENSE (the licence text as
# published), and binary files.
# With arguments: in these files and no others, for files git does not know, such as a recording's.
# A path is from the repository root, or absolute.
set -euo pipefail
cd "$(dirname "$0")/.."

em_dash=$(printf '\xe2\x80\x94')
checks=(
  "em dash|$em_dash"
  'home path|/(Users|home)/[A-Za-z0-9._-]+'
  'email address|[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+\.)+[A-Za-z]{2,}'
  # sk- must start a word, or names like "disk-pressure-..." match.
  'token or key|(AKIA|ASIA)[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|(^|[^A-Za-z0-9])sk-[A-Za-z0-9_-]{30,}|xox[abprs]-[A-Za-z0-9-]{10,}|AIza[0-9A-Za-z_-]{35}|-----BEGIN [A-Z ]*PRIVATE KEY'
)

files=()
binary=-I
if (($#)); then
  # A named file is never skipped. -a reads it even if it looks binary, and in the C locale a byte
  # that is not UTF-8 cannot hide the rest of its line.
  binary=-a
  export LC_ALL=C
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

failed=0
for check in "${checks[@]}"; do
  # Keep only file and line, so a real secret is not copied into a log.
  status=0
  found=$(grep -HnE "$binary" -e "${check#*|}" -- "${files[@]}" | LC_ALL=C cut -d: -f1,2) || status=$?
  ((status < 2)) || { echo "grep failed on the ${check%%|*} check" >&2; exit 1; }
  if [[ -n $found ]]; then
    echo "FAIL: ${check%%|*} in:" >&2
    echo "$found" >&2
    failed=1
  fi
done
((failed == 0)) || exit 1
echo "OK: text check, ${#files[@]} files"
