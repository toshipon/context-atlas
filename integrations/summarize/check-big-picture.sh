#!/bin/sh
# Check with a real model what `atlas summarize` makes of the synthetic big-picture fixture
# (ADR 0029): copy the fixture into a temporary directory, index it with features, show what
# would be sent, and, when you say yes, have the program write the explanations; then score the
# kept sentences against the rubric of the big picture, and grade the Overview in a browser.
# Only the synthetic fixture of this repository is sent. Nothing is sent until you said yes.
#
# Usage: integrations/summarize/check-big-picture.sh [ja|en] [program]
#
#   program   the model program, with the prompt on its standard input (default: claude -p)
#
# ATLAS_SEND=yes skips the question; ATLAS_BIN names a binary built from cmd/atlas;
# ATLAS_CHECK_OUT names where the report, the explorer and the pictures go (default: a new
# temporary directory). The browser grade needs `pnpm install` and
# `pnpm exec playwright install chromium`; without them, or with ATLAS_CHECK_BROWSER=no, it is
# skipped.
set -eu

repository=$(cd "$(dirname "$0")/../.." && pwd)
language=${1:-ja}
program=${2:-claude -p}
fixture="$repository/examples/synthetic-big-picture-project"
out=${ATLAS_CHECK_OUT:-$(mktemp -d "${TMPDIR:-/tmp}/atlas-big-picture-XXXXXX")}
project="$out/project"

run_atlas() {
	if [ -n "${ATLAS_BIN:-}" ]; then
		"$ATLAS_BIN" "$@"
	else
		(cd "$repository" && go run ./cmd/atlas "$@")
	fi
}

mkdir -p "$project/.atlas"
cp -R "$fixture/source/." "$project/"
cat >"$project/.atlas/config.json" <<'CONFIG'
{"version":1,"sources":[{"id":"src:mirai","adapter":"filesystem","root":".","description":"Mirai workspace (synthetic)","features":true,"agentExtraction":true}]}
CONFIG
run_atlas index --dir "$project"
run_atlas summarize --dir "$project" --lang "$language" --provider command --command "$program" --dry-run
if [ "${ATLAS_SEND:-}" != "yes" ]; then
	printf 'Send the excerpts of the synthetic fixture listed above to "%s"? [y/N] ' "$program"
	read -r answer
	case "$answer" in
	y | Y | yes) ;;
	*)
		echo "Nothing was sent."
		exit 0
		;;
	esac
fi
run_atlas summarize --dir "$project" --lang "$language" --provider command --command "$program" --allow-network
run_atlas explore --dir "$project"
(cd "$repository" && go run ./internal/tools/bigpicture "$project" "$fixture/ground-truth/big-picture.json" "$language") | tee "$out/big-picture.json"
if [ "${ATLAS_CHECK_BROWSER:-yes}" != "no" ] && [ -d "$repository/node_modules/playwright" ]; then
	(cd "$repository" && node tests/e2e/check-overview.ts "$project/.atlas/explorer.html" "$fixture/ground-truth/overview-rubric.json" --out "$out/overview" --lang "$language") ||
		echo "The browser grade was skipped: run pnpm exec playwright install chromium."
fi
echo "The report, the explorer and the pictures are in $out"
