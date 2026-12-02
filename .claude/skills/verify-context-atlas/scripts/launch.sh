#!/usr/bin/env bash
# Builds the atlas binary from this checkout into a new scratch run and names the evidence
# directory. Prints the two paths. Usage: scripts/launch.sh [evidence-dir]
set -euo pipefail
REPO="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
stamp="$(date +%Y%m%d-%H%M%S)"
VERIFY_RUN="$(mktemp -d "${TMPDIR:-/tmp}/verify-context-atlas-$stamp-XXXX")"
VERIFY_EVIDENCE="${1:-$REPO/.verify-evidence/$stamp}"
mkdir -p "$VERIFY_RUN/bin" "$VERIFY_RUN/projects" "$VERIFY_RUN/pids" "$VERIFY_EVIDENCE"
VERIFY_EVIDENCE="$(cd "$VERIFY_EVIDENCE" && pwd)"
(cd "$REPO" && CGO_ENABLED=0 go build -trimpath -o "$VERIFY_RUN/bin/atlas" ./cmd/atlas)
sha="$(git -C "$REPO" rev-parse HEAD)"
dirty="$(git -C "$REPO" status --porcelain -- cmd internal go.mod | wc -l | tr -d ' ')"
cat > "$VERIFY_RUN/env" <<ENV
VERIFY_RUN='$VERIFY_RUN'
VERIFY_EVIDENCE='$VERIFY_EVIDENCE'
VERIFY_SHA='$sha'
VERIFY_DIRTY_GO_FILES='$dirty'
ENV
echo "$VERIFY_RUN" > "${TMPDIR:-/tmp}/verify-context-atlas.current"
{ echo "commit $sha"; echo "uncommitted Go files: $dirty"; go version; node --version 2>/dev/null || true; git --version; date -u +%FT%TZ; } > "$VERIFY_EVIDENCE/run-info.txt"
echo "VERIFY_RUN=$VERIFY_RUN"
echo "VERIFY_EVIDENCE=$VERIFY_EVIDENCE"
echo "ready: $VERIFY_RUN/bin/atlas built from $sha"
