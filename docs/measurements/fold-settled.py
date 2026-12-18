"""Measures ADR 0190: what folding the settled records takes out of `atlas context`.

Usage:
  python3 docs/measurements/fold-settled.py write <empty directory>
  python3 docs/measurements/fold-settled.py measure <atlas binary> <indexed project> <question>...

`write` writes a synthetic project with a long history. `measure` asks `atlas context --json
--full` each question with and without `--fold-settled`, checks that every record left out is
covered by a summary, and prints a Markdown table: the size of the output (characters, and
tokens estimated as the command line does, a quarter of the characters), the entities, and the
current decisions (those nothing supersedes) before and kept after.

Every name is made up. Six topics of a made-up service each have a chain of four decision
records, every one replacing the one before it; the decisions cite the issues they were argued
in. Of the issues of a topic, three are closed and were argued by the replaced decisions only,
one closed issue is cited by the current decision, and one is still open.
"""

import json
import os
import subprocess
import sys

TOPICS = [
    ("queue", "the job queue", ["one in-memory queue", "a queue per worker", "a shared broker", "a broker with a dead-letter queue"]),
    ("cache", "the response cache", ["no cache", "a cache in each process", "one shared cache", "a shared cache with a time to live per route"]),
    ("tokens", "the session tokens", ["opaque tokens in the database", "signed tokens without expiry", "signed tokens of one hour", "signed tokens of fifteen minutes with refresh"]),
    ("deploy", "the deployment", ["a copy over the network", "one image per release", "images rolled out one zone at a time", "images rolled out behind a flag"]),
    ("logging", "the logs", ["plain text files", "lines of JSON in files", "lines of JSON to one collector", "lines of JSON to a collector with sampling"]),
    ("storage", "the file storage", ["a local disk", "a network share", "an object store", "an object store with a lifecycle rule"]),
]


def write(root, path, text):
    full = os.path.join(root, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w", encoding="utf-8") as out:
        out.write(text)


def main(root):
    number = 0
    issue = 0
    write(root, "README.md", "# Harbor\n\nA made-up service that takes jobs and stores what they make.\n\n- `docs/adr/`: decision records\n- `issues/`: issues\n")
    for t, (slug, subject, choices) in enumerate(TOPICS):
        keys = []
        for k in range(5):
            issue += 1
            key = "HBR-%d" % issue
            status = "Open" if k == 4 else "Closed"
            keys.append(key)
            write(root, "issues/%s.json" % key, json.dumps({
                "key": key, "type": "Task", "status": status, "created": "2025-%02d-01" % (t + 1),
                "summary": "Look again at %s (%s)" % (subject, ["load", "cost", "failures", "audit", "follow-up"][k]),
            }, indent=2) + "\n")
        previous = None
        for step, choice in enumerate(choices):
            number += 1
            ident = "adr-%04d" % number
            front = ["---", "id: " + ident, "date: 2025-%02d-%02d" % (t + 1 + step * 2, 10 + step), "tags: [%s]" % slug]
            if previous:
                front.append("supersedes: [%s]" % previous)
            front.append("---")
            last = step == len(choices) - 1
            # Each replaced decision was argued in one closed issue; the current one cites a
            # closed issue and the open one.
            cited = [keys[3], keys[4]] if last else [keys[min(step, 2)]]
            body = [
                "",
                "# ADR %04d: Use %s for %s" % (number, choice, subject),
                "",
                "- Status: %s" % ("accepted" if last else "superseded"),
                "",
                "## Context",
                "",
                "%s of Harbor needed a rule. The discussion is in %s." % (subject[0].upper() + subject[1:], " and ".join(cited)),
                "" if not previous else "This replaces ADR %s, which no longer held under the load of the time." % previous[4:],
                "",
                "## Decision",
                "",
                "Use %s for %s." % (choice, subject),
                "",
                "## Alternatives considered",
                "",
                "".join("- %s\n" % other for other in choices if other != choice),
                "## Consequences",
                "",
                "Operators change the runbook of %s." % subject,
                "",
            ]
            write(root, "docs/adr/%04d-%s-%d.md" % (number, slug, step + 1), "\n".join(front + body))
            previous = ident


def measure(atlas, project, questions):
    with open(os.path.join(project, ".atlas", "atlas-index.json"), encoding="utf-8") as index_file:
        index = json.load(index_file)
    superseded = {r["to"] for r in index["relationships"] if r["type"] == "supersedes"}
    types = {e["id"]: e["type"] for e in index["entities"]}

    def run(question, fold):
        argv = [atlas, "context", question, "--dir", project, "--json", "--full"] + (["--fold-settled"] if fold else [])
        out = subprocess.run(argv, capture_output=True, text=True, check=True).stdout
        return out, json.loads(out)

    def current(ids):
        return {i for i in ids if types.get(i) == "decision" and i not in superseded}

    total_before = total_after = 0
    print("| question | characters before → after | estimated tokens before → after | less | entities before → after | folded: records / summaries | current decisions before / kept |")
    print("|---|---|---|---|---|---|---|")
    for question in questions:
        text_before, before = run(question, False)
        text_after, after = run(question, True)
        ids_before = {e["id"] for e in before["entities"]}
        ids_after = {e["id"] for e in after["entities"]}
        covers = {c for summary in after["folded"] for c in summary["covers"]}
        if ids_before != ids_after | covers:
            sys.exit("left out and not covered: %s" % sorted(ids_before - ids_after - covers))
        kept = current(ids_before) & current(ids_after)
        total_before += len(text_before)
        total_after += len(text_after)
        print("| %s | %d → %d | %d → %d | %.1f%% | %d → %d | %d / %d | %d / %d |" % (
            question, len(text_before), len(text_after), (len(text_before) + 3) // 4, (len(text_after) + 3) // 4,
            100 * (len(text_before) - len(text_after)) / len(text_before), len(ids_before), len(ids_after),
            len(covers), len(after["folded"]), len(current(ids_before)), len(kept)))
    print("| all | %d → %d | %d → %d | %.1f%% | | | |" % (
        total_before, total_after, (total_before + 3) // 4, (total_after + 3) // 4, 100 * (total_before - total_after) / total_before))


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "write":
        main(sys.argv[2])
    elif len(sys.argv) >= 5 and sys.argv[1] == "measure":
        measure(sys.argv[2], sys.argv[3], sys.argv[4:])
    else:
        sys.exit(__doc__)
