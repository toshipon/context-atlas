#!/usr/bin/env bash
# Makes an evidence directory fit to commit: screenshots to JPEG (quality 70, macOS sips) with
# the reports pointing at them, and absolute paths of this machine replaced by <repo>, $RUN,
# $EVIDENCE and <tmp>. Usage: scripts/publish-evidence.sh <evidence-dir>
set -euo pipefail
dir="$(cd "$1" && pwd)"; repo="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
cd "$dir"
for f in *.png; do [[ -e "$f" ]] || continue; sips --resampleWidth 1000 -s format jpeg -s formatOptions 60 "$f" --out "${f%.png}.jpg" > /dev/null && rm "$f"; done
for f in *.txt *.json *.jsonl *.log; do
  [[ -e "$f" ]] || continue
  perl -pi -e "s#\Q$dir\E#\\\$EVIDENCE#g; s#\Q$repo\E#<repo>#g; s#/var/folders/[^ \"']*?/verify-context-atlas-[0-9A-Za-z-]+#\\\$RUN#g; s#${TMPDIR%/}/+verify-context-atlas-[0-9A-Za-z-]+#\\\$RUN#g; s#/private/tmp/[^ \"']*#<tmp>#g; s#\\.png#.jpg#g if /report|\\.png/" "$f"
done
left="$(grep -l "$HOME" -- * 2>/dev/null || true)"
[[ -z "$left" ]] || { echo "still holds $HOME: $left" >&2; exit 1; }
echo "ready to commit: $(find . -type f | wc -l | tr -d ' ') files, $(du -sh . | cut -f1)"
