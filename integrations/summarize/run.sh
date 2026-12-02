#!/bin/sh
# Have a local agent program write the explanations of a project, then write its explorer
# again (ADR 0027). Nothing is sent until the plan has been shown and you said yes.
#
# Usage: integrations/summarize/run.sh <project directory> [ja|en] [program]
#
#   program   the model program to run, with the prompt on its standard input
#             (default: claude -p)
#
# The sources whose text may be sent need "agentExtraction": true in .atlas/config.json; the
# headings of their documents are recorded unless a source says "sections": false. ATLAS_SEND=yes skips the
# question; ATLAS_BIN names a binary built from cmd/atlas, to run in place of `go run`.
set -eu

repository=$(cd "$(dirname "$0")/../.." && pwd)
[ $# -ge 1 ] || { echo "usage: $0 <project directory> [ja|en] [program]" >&2; exit 2; }
project=$(cd "$1" && pwd)
language=${2:-ja}
program=${3:-claude -p}

run_atlas() {
	if [ -n "${ATLAS_BIN:-}" ]; then
		"$ATLAS_BIN" "$@"
	else
		(cd "$repository" && go run ./cmd/atlas "$@")
	fi
}

run_atlas index --dir "$project"
run_atlas summarize --dir "$project" --lang "$language" --provider command --command "$program" --dry-run
if [ "${ATLAS_SEND:-}" != "yes" ]; then
	printf 'Send the files listed above to "%s"? [y/N] ' "$program"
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
