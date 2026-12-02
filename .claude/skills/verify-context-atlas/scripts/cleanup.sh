#!/usr/bin/env bash
# Stops every process this run started (by the pid it recorded, never by name), deletes the
# scratch run, and keeps the evidence. Usage: scripts/cleanup.sh
source "$(dirname "$0")/lib.sh"
[[ -n "${VERIFY_RUN:-}" && -d "$VERIFY_RUN" ]] || { echo "nothing to clean"; exit 0; }
for pidfile in "$VERIFY_RUN"/pids/*.pid; do
  [[ -e "$pidfile" ]] || continue
  "$(dirname "$0")/serve.sh" stop "$(basename "$pidfile" .pid)"
done
case "$VERIFY_RUN" in */verify-context-atlas-*) rm -rf "$VERIFY_RUN" ;; *) echo "refusing to delete $VERIFY_RUN" >&2; exit 1 ;; esac
rm -f "${TMPDIR:-/tmp}/verify-context-atlas.current"
echo "deleted the run; evidence kept in $VERIFY_EVIDENCE ($(find "$VERIFY_EVIDENCE" -type f | wc -l | tr -d ' ') files)"
