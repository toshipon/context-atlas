#!/usr/bin/env bash
# Read-only: is this run worth driving? The binary exists and was built from HEAD, the project
# is indexed and healthy, and any server this run started is still alive on its port.
# Usage: scripts/doctor.sh [project-dir]
source "$(dirname "$0")/lib.sh"; need_run
ok=0
head="$(git -C "$REPO" rev-parse HEAD)"
if [[ "$head" == "$VERIFY_SHA" ]]; then echo "ok      binary built from HEAD $head"; else echo "STALE   binary built from $VERIFY_SHA, HEAD is $head: run launch.sh again"; ok=1; fi
[[ "$VERIFY_DIRTY_GO_FILES" == 0 ]] || echo "note    binary built with $VERIFY_DIRTY_GO_FILES uncommitted Go file(s)"
if [[ -n "${1:-}" ]]; then
  "$ATLAS" doctor --dir "$1" --lang en || ok=1
fi
for pidfile in "$VERIFY_RUN"/pids/*.pid; do
  [[ -e "$pidfile" ]] || continue
  pid="$(cat "$pidfile")"; url="$(cat "${pidfile%.pid}.url" 2>/dev/null || true)"
  if kill -0 "$pid" 2>/dev/null && curl -fsS -o /dev/null "$url"; then echo "ok      $(basename "$pidfile" .pid) pid $pid answers at $url"; else echo "DEAD    $(basename "$pidfile" .pid) pid $pid ($url)"; ok=1; fi
done
exit $ok
