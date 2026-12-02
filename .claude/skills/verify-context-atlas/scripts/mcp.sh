#!/usr/bin/env bash
# Drives `atlas mcp` as an agent would, over standard input and output: initialize, list the
# tools, then each call given as "<tool> <json-arguments>". Writes the exchange to
# $VERIFY_EVIDENCE/mcp-<name>.jsonl. Usage:
#   scripts/mcp.sh <name> <project-dir> 'search {"query":"backup retention","limit":3}' ...
source "$(dirname "$0")/lib.sh"; need_run
name="$1"; project="$2"; shift 2
requests="$VERIFY_RUN/mcp-$name.in"
{
  echo '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"verify-context-atlas","version":"1"}}}'
  echo '{"jsonrpc":"2.0","method":"notifications/initialized"}'
  echo '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
  id=10
  for call in "$@"; do
    tool="${call%% *}"; args="${call#* }"
    printf '{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"%s","arguments":%s}}\n' "$id" "$tool" "$args"
    id=$((id + 1))
  done
  # A tool that writes does not exist; asking for one must be an error, not an action.
  echo '{"jsonrpc":"2.0","id":99,"method":"tools/call","params":{"name":"write_file","arguments":{"path":"x","text":"y"}}}'
} > "$requests"
out="$VERIFY_EVIDENCE/mcp-$name.jsonl"
cp "$requests" "$VERIFY_EVIDENCE/mcp-$name.requests.jsonl"
"$ATLAS" mcp --dir "$project" < "$requests" > "$out"
echo "responses: $(wc -l < "$out" | tr -d ' ') lines in $out"
python3 - "$out" <<'PY'
import json, sys
for line in open(sys.argv[1]):
    m = json.loads(line)
    if m.get("id") == 2:
        print("tools:", [t["name"] for t in m["result"]["tools"]])
    elif "error" in m:
        print(f"id {m['id']}: error {m['error']['code']} {m['error']['message'][:100]}")
    elif "result" in m and "content" in m["result"]:
        text = m["result"]["content"][0]["text"]
        print(f"id {m['id']}: isError={m['result'].get('isError', False)} fenced={'<<<ATLAS-DATA' in text} chars={len(text)}")
PY
