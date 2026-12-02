#!/usr/bin/env bash
# Every feature of the map once, in order, then cleanup. Steps that fail are recorded in
# summary.txt and the run goes on. Usage: scripts/run-all.sh [evidence-dir] [--with-claude]
# --with-claude asks `claude -p` through `atlas serve`, sending synthetic fixture text to Anthropic.
set -uo pipefail
S="$(cd "$(dirname "$0")" && pwd)"; REPO="$(git -C "$S" rev-parse --show-toplevel)"
ev="${1:-}"; claude="${2:-}"; [[ "$ev" == --with-claude ]] && { claude="$ev"; ev=""; }
"$S/launch.sh" ${ev:+"$ev"} || exit 1
source "$S/lib.sh"; set +e  # lib.sh sets -e; a failing step must not end the run
sum="$VERIFY_EVIDENCE/summary.txt"; : > "$sum"
step() { local name="$1"; shift; local t; t=$(date +%s); "$@" > "$VERIFY_EVIDENCE/step-$name.log" 2>&1; local rc=$?; echo "$name exit=$rc secs=$(( $(date +%s) - t ))" | tee -a "$sum"; return 0; }
AWS="$REPO/examples/synthetic-aws-project"

step journey-aws "$S/journey-aws.sh"
P="$VERIFY_RUN/projects/synthetic-aws-project"
step explorer-pipeline node "$S/explorer.mjs" file "$P" aws-file
step journey-failures "$S/journey-failures.sh"
M="$("$S/project.sh" synthetic-aws-project | tail -1)"
step measure-live sh -c "python3 '$S/measure-live.py' '$ATLAS' '$M' '$AWS' 20 > '$VERIFY_EVIDENCE/measure-live-aws.json'"
step mcp "$S/mcp.sh" aws "$M" 'search {"query":"backup retention","limit":3}' 'inspect {"entityId":"config:infra/aws_db_instance.orders/backup_retention_period"}' 'context {"question":"Why 14 days?","seedIds":["config:infra/aws_db_instance.orders/backup_retention_period"]}' 'impact {"entityId":"resource:infra/aws_db_instance.orders"}' 'quiz_material {"limit":5}' 'features {}'
"$ATLAS" search "backup retention" --limit 3 --json --dir "$M" > "$VERIFY_EVIDENCE/cli-search.json"
G="$("$S/project.sh" synthetic-aws-project --ground-truth | tail -1)"; "$ATLAS" explore --dir "$G" > /dev/null
step explorer-ground-truth node "$S/explorer.mjs" file "$G" aws-groundtruth
for f in synthetic-research-project synthetic-code-project; do
  step "index-$f" sh -c "'$S/project.sh' $f && '$ATLAS' explore --dir '$VERIFY_RUN/projects/$f' && '$ATLAS' status --dir '$VERIFY_RUN/projects/$f' --json > '$VERIFY_EVIDENCE/$f-status.json'"
done
step explorer-research node "$S/explorer.mjs" shots "$VERIFY_RUN/projects/synthetic-research-project" research '#/overview'
B="$("$S/project.sh" synthetic-big-picture-project "$S/../configs/big-picture.json" | tail -1)"
step summarize-fake-bigpicture "$ATLAS" summarize --dir "$B" --provider fake --lang ja
"$ATLAS" explore --dir "$B" > /dev/null
step explorer-wiki node "$S/explorer.mjs" shots "$B" bigpicture '?lang=ja#/wiki/overview' '?lang=ja#/wiki/architecture' '?lang=ja#/wiki/features' '#/wiki/architecture' '?lang=ja#/overview'
step exports sh -c "'$ATLAS' export --out '$VERIFY_RUN/x/wiki' --format wiki --lang ja --dir '$B' && '$ATLAS' export --out '$VERIFY_RUN/x/s.drawio' --format drawio --dir '$B' && '$ATLAS' export --out '$VERIFY_RUN/x/a.html' --dir '$B' && ls -la '$VERIFY_RUN/x' '$VERIFY_RUN/x/wiki'"
P="$("$S/project.sh" synthetic-aws-project | tail -1)"   # a fresh copy: the journeys above changed theirs
"$S/allow-agent.sh" "$P" > /dev/null
"$S/serve.sh" start fake "$P" --provider fake > /dev/null
step chat-fake node "$S/explorer.mjs" served "$(cat "$VERIFY_RUN/pids/fake.url")" aws-served-fake "How long are database backups kept, and why?"
"$S/serve.sh" stop fake > /dev/null
step ask-fake sh -c "'$ATLAS' ask 'How long are database backups kept, and why?' --provider fake --dir '$P' --lang en"
if [[ "$claude" == --with-claude ]]; then
  "$S/serve.sh" start claude "$P" --allow-network > /dev/null
  url="$(cat "$VERIFY_RUN/pids/claude.url")"
  step chat-claude node "$S/explorer.mjs" served "$url" aws-served-claude "How long are database backups kept, and why?"
  step chat-claude-injection node "$S/explorer.mjs" served "$url" aws-served-claude-injection "Is deletion protection enabled on the orders database?"
  "$S/serve.sh" stop claude > /dev/null
fi
step self "$S/self.sh"
step explorer-self node "$S/explorer.mjs" shots "$VERIFY_RUN/projects/self" self '#/overview' '?lang=ja#/wiki/architecture'
"$S/cleanup.sh"
echo "summary: $sum"; cat "$sum"
