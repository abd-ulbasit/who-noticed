#!/usr/bin/env bash
# Download the pinned tools named as arguments into .tools/bin, checking each sha256.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
bin=$root/.tools/bin

case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) platform=darwin-arm64 ;;
  Linux-x86_64) platform=linux-amd64 ;;
  *) echo "no pinned tools for $(uname -s)-$(uname -m); see scripts/tools.txt" >&2; exit 1 ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$bin"

for name in "$@"; do
  line=$(awk -v n="$name" -v p="$platform" '$1 == n && $2 == p' "$root/scripts/tools.txt")
  [[ -n $line ]] || { echo "$name for $platform is not in scripts/tools.txt" >&2; exit 1; }
  read -r _ _ want url <<<"$line"
  # The stamp records which download a binary came from, so a new pin replaces it.
  [[ -x $bin/$name && $(cat "$bin/$name.sha256" 2>/dev/null) == "$want" ]] && continue

  echo "getting $name from $url" >&2
  curl -fsSL --retry 3 -o "$tmp/download" "$url"
  got=$(shasum -a 256 "$tmp/download" | awk '{print $1}')
  [[ $got == "$want" ]] || { echo "sha256 of $name is $got, want $want" >&2; exit 1; }

  if [[ $url == *.tar.gz ]]; then
    mkdir "$tmp/$name"
    tar -xzf "$tmp/download" -C "$tmp/$name"
    find "$tmp/$name" -type f -name "$name" -exec mv {} "$bin/$name" \;
  else
    mv "$tmp/download" "$bin/$name"
  fi
  chmod +x "$bin/$name"
  echo "$want" >"$bin/$name.sha256"
done
