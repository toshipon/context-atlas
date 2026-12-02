#!/usr/bin/env bash
# Starts or stops one `atlas serve` of this run. Port 0: the server picks a free port, so two
# runs never share one. Ready means the address is printed AND the page answers with 200.
# Usage: scripts/serve.sh start <name> <project-dir> [atlas serve options...]
#        scripts/serve.sh stop <name>
source "$(dirname "$0")/lib.sh"; need_run
action="$1"; name="$2"; shift 2
pidfile="$VERIFY_RUN/pids/$name.pid"; log="$VERIFY_EVIDENCE/serve-$name.log"
case "$action" in
  start)
    project="$1"; shift
    "$ATLAS" serve --dir "$project" --port 0 --lang en "$@" > "$log" 2>&1 &
    echo $! > "$pidfile"
    for _ in $(seq 1 100); do
      url="$(grep -Eo 'http://127\.0\.0\.1:[0-9]+/' "$log" | head -1 || true)"
      if [[ -n "$url" ]] && curl -fsS -o /dev/null "$url"; then
        echo "$url" > "$VERIFY_RUN/pids/$name.url"; echo "ready: $name at $url (pid $(cat "$pidfile"))"; exit 0
      fi
      kill -0 "$(cat "$pidfile")" 2>/dev/null || { echo "atlas serve exited:"; cat "$log"; exit 1; }
      sleep 0.2
    done
    echo "atlas serve did not become ready:"; cat "$log"; exit 1 ;;
  stop)
    [[ -f "$pidfile" ]] || exit 0
    pid="$(cat "$pidfile")"; kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 25); do kill -0 "$pid" 2>/dev/null || break; sleep 0.2; done
    rm -f "$pidfile" "$VERIFY_RUN/pids/$name.url"; echo "stopped $name" ;;
  *) echo "usage: serve.sh start|stop <name> ..." >&2; exit 2 ;;
esac
