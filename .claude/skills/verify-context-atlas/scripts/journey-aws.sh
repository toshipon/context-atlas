#!/usr/bin/env bash
# The MVP journey of the specification on the command line, on the synthetic AWS fixture
# indexed from its source (not from its hand-written ground truth):
# index -> search -> inspect a property -> context for a question -> impact -> explorer file
# -> quiz and an answer -> a source change -> status --changes -> update -> the update compared
# with a full rebuild of a fresh copy -> status --verify -> the quiz after the change.
# Writes journey-aws.txt and JSON documents to $VERIFY_EVIDENCE. Prints the project dir last.
source "$(dirname "$0")/lib.sh"; need_run
T=journey-aws; E="$VERIFY_EVIDENCE"
P="$("$(dirname "$0")/project.sh" synthetic-aws-project | tail -1)"
PROP='config:infra/aws_db_instance.orders/backup_retention_period'
rec $T "$ATLAS" status --dir "$P" --lang en
rec $T "$ATLAS" search "backup retention" --dir "$P" --lang en
rec $T "$ATLAS" inspect "$PROP" --dir "$P" --lang en
"$ATLAS" context "Why is backup retention 14 days, and what changes if it is 35?" --seed "$PROP" --dir "$P" --json > "$E/aws-context.json"
rec $T "$ATLAS" context "Why is backup retention 14 days, and what changes if it is 35?" --seed "$PROP" --dir "$P" --lang en
rec $T "$ATLAS" impact resource:infra/aws_db_instance.orders --dir "$P" --lang en
rec $T "$ATLAS" explore --dir "$P" --lang en
"$ATLAS" quiz --dir "$P" --json > "$E/aws-quiz-before.json"
rec $T "$ATLAS" quiz --dir "$P" --lang en --limit 3
# Answer the question about the variable the change below touches, so that the change must
# make it ask again (a question's fingerprint follows the evidence it rests on).
"$ATLAS" quiz --entity config:infra/var.backup_retention_days --dir "$P" --json > "$E/aws-quiz-variable.json"
read -r qid opt < <(python3 -c 'import json,sys;q=json.load(open(sys.argv[1]))["questions"][0];print(q["id"],q["options"][0]["id"])' "$E/aws-quiz-variable.json")
rec $T "$ATLAS" quiz answer "$qid" "$opt" --dir "$P" --lang en
rec $T "$ATLAS" quiz progress --dir "$P" --lang en

# A source change: the retention default moves from 14 to 21 days.
sed -i.bak 's/default *= *14/default     = 21/' "$P/infra/variables.tf" && rm "$P/infra/variables.tf.bak"
touch -t 202601020000 "$P/infra/variables.tf"
rec $T diff -u "$REPO/examples/synthetic-aws-project/source/infra/variables.tf" "$P/infra/variables.tf" || true
rec $T "$ATLAS" status --changes --dir "$P" --lang en || true
rec $T "$ATLAS" index --dir "$P" --lang en
cp "$P/.atlas/atlas-index.json" "$E/aws-index-updated.json"

# A full rebuild in the same directory: the claim of ADR 0014 is that it writes these bytes.
cp "$P/.atlas/atlas-index.json" "$VERIFY_RUN/updated.json"; cp "$P/.atlas/atlas-state.jsonl" "$VERIFY_RUN/updated-state.jsonl"
rec $T "$ATLAS" index --full --dir "$P" --lang en
if cmp -s "$VERIFY_RUN/updated.json" "$P/.atlas/atlas-index.json"; then
  rec $T echo "SAME DIRECTORY: the update and the full rebuild after it are byte-identical ($(wc -c < "$P/.atlas/atlas-index.json" | tr -d ' ') bytes)"
else
  rec $T echo "SAME DIRECTORY: the update and the full rebuild after it DIFFER"
  diff <(tr ',' '\n' < "$VERIFY_RUN/updated.json") <(tr ',' '\n' < "$P/.atlas/atlas-index.json") | head -20 >> "$E/$T.txt"
fi

# A full rebuild of a fresh copy of the changed tree, with the same configuration. Records keep
# the time they were first made across runs in one directory; a fresh copy has no earlier run,
# so its times are those of this run.
F="$VERIFY_RUN/projects/aws-full"; rm -rf "$F"; mkdir -p "$F"
rsync -a --exclude .atlas "$P/" "$F/"
mkdir -p "$F/.atlas"; cp "$P/.atlas/config.json" "$F/.atlas/"
rec $T "$ATLAS" index --full --dir "$F" --lang en
grep -q "Indexed 0 of 0" "$E/$T.txt" && { echo "the copy for the full rebuild is empty: harness bug" >&2; exit 1; }
cp "$F/.atlas/atlas-index.json" "$E/aws-index-full.json"
if cmp -s "$E/aws-index-updated.json" "$E/aws-index-full.json"; then
  rec $T echo "UPDATE == FULL REBUILD: byte-identical ($(wc -c < "$E/aws-index-full.json" | tr -d ' ') bytes)"
else
  rec $T echo "UPDATE != FULL REBUILD (raw bytes)"
  python3 - "$E/aws-index-updated.json" "$E/aws-index-full.json" <<'PY' | tee -a "$E/$T.txt"
import json, re, sys
def norm(p): return re.sub(r'"(createdAt|updatedAt|indexedAt|retrievedAt|capturedAt|[a-zA-Z]*At)":"[^"]*"', '"T":""', open(p).read())
same = norm(sys.argv[1]) == norm(sys.argv[2])
print("identical once the time of each run (*At fields) is removed:", same)
sys.exit(0 if same else 1)
PY
fi
rec $T "$ATLAS" status --verify --dir "$P" --lang en || true
rec $T "$ATLAS" inspect config:infra/var.backup_retention_days --dir "$P" --lang en
"$ATLAS" quiz --dir "$P" --json > "$E/aws-quiz-after.json"
rec $T python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print("questions whose evidence changed since they were answered:",d["stale"]);print("first asked now:",d["questions"][0]["id"],d["questions"][0].get("reason"))' "$E/aws-quiz-after.json"
rec $T "$ATLAS" quiz progress --dir "$P" --lang en
echo "$P"
