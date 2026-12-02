#!/usr/bin/env bash
# Copies a synthetic fixture's source/ into the run and indexes it the way a user would:
# atlas init, then atlas index. Never indexes the fixture in place.
# Usage: scripts/project.sh <fixture-dir-under-examples> [config.json | --ground-truth]
# --ground-truth copies the hand-written ground-truth index instead of indexing (AWS fixture).
# Prints the project directory on its last line.
source "$(dirname "$0")/lib.sh"; need_run
fixture="$1"; config="${2:-}"
src="$REPO/examples/$fixture/source"
[[ -d "$src" ]] || { echo "no such fixture: $src" >&2; exit 2; }
suffix=""; [[ "$config" == "--ground-truth" ]] && suffix="-ground-truth"
dir="$VERIFY_RUN/projects/$fixture$suffix"
rm -rf "$dir"; cp -R "$src" "$dir"
# Old enough that the first update does not read every file again (sourcefs.TagOf).
find "$dir" -type f -exec touch -t 202601010000 {} +
if [[ "$config" == "--ground-truth" ]]; then
  # The hand-written index of the fixture instead of one built by the pipeline: what the
  # explorer shows when the index holds every record the fixture means (the e2e tests use it).
  mkdir -p "$dir/.atlas"; cp "$REPO/examples/$fixture/ground-truth/atlas-index.json" "$dir/.atlas/"
  printf '{"version":1,"sources":[{"id":"src:orders-repo","adapter":"filesystem","description":"ground truth"}],"domains":["aws"]}\n' > "$dir/.atlas/config.json"
  rec "$fixture-index" "$ATLAS" status --dir "$dir" --lang en
  echo "$dir"; exit 0
elif [[ -n "$config" ]]; then
  mkdir -p "$dir/.atlas"; cp "$config" "$dir/.atlas/config.json"
else
  rec "$fixture-index" "$ATLAS" init --dir "$dir" --lang en >/dev/null
fi
rec "$fixture-index" "$ATLAS" index --dir "$dir" --lang en
echo "$dir"
