#!/usr/bin/env bash
# Lets the text of a copied project's sources be sent to a model (`atlas ask`, `serve`,
# `summarize` refuse otherwise) and keeps sections, then indexes again. Only for synthetic
# projects in this run. Usage: scripts/allow-agent.sh <project-dir>
source "$(dirname "$0")/lib.sh"; need_run
p="$1"; [[ "$p" == "$VERIFY_RUN"/* ]] || { echo "only projects of this run" >&2; exit 2; }
python3 - "$p/.atlas/config.json" <<'PY'
import json, sys
c = json.load(open(sys.argv[1]))
for s in c["sources"]:
    s["agentExtraction"] = True; s["sections"] = True
json.dump(c, open(sys.argv[1], "w"), indent=2)
PY
rec "$(basename "$p")-index" "$ATLAS" index --dir "$p" --lang en
