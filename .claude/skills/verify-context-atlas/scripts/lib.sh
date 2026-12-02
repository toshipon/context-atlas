#!/usr/bin/env bash
# Shared by every helper. Source it; do not run it.
#   VERIFY_RUN       scratch: the binary, the copied projects, pid files. Deleted by cleanup.sh.
#   VERIFY_EVIDENCE  proof: transcripts, JSON, screenshots. Never deleted by any helper.
# Both are fixed by launch.sh and written to $VERIFY_RUN/env, which every other helper reads.
set -euo pipefail
REPO="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
SKILL="$REPO/.claude/skills/verify-context-atlas"
if [[ -z "${VERIFY_RUN:-}" && -f "${TMPDIR:-/tmp}/verify-context-atlas.current" ]]; then
  VERIFY_RUN="$(cat "${TMPDIR:-/tmp}/verify-context-atlas.current")"
fi
if [[ -n "${VERIFY_RUN:-}" && -f "$VERIFY_RUN/env" ]]; then
  # shellcheck disable=SC1091
  source "$VERIFY_RUN/env"
fi
ATLAS="${VERIFY_RUN:-}/bin/atlas"

need_run() {
  [[ -n "${VERIFY_RUN:-}" && -x "$ATLAS" ]] || { echo "no run: start with scripts/launch.sh" >&2; exit 2; }
}

# rec <transcript-name> <command...>: runs the command, appends "$ command", its output and its
# exit code to $VERIFY_EVIDENCE/<name>.txt, prints the output too, and returns the exit code.
rec() {
  local name="$1"; shift
  local file="$VERIFY_EVIDENCE/$name.txt" rc=0 out
  out="$("$@" 2>&1)" || rc=$?
  { printf '$ %s\n' "$*" | sed "s#$VERIFY_RUN#\$RUN#g"; printf '%s\n' "$out"; printf '[exit %d]\n\n' "$rc"; } >> "$file"
  printf '%s\n' "$out"
  return "$rc"
}
