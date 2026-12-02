"""Measure the questions of a project as docs/measurements/learning-0090.md did.

usage: python3 -I measure.py <atlas binary> <project dir> <out.json> [--ignore-fixtures] [--sections]

Builds the index with `atlas init` and `atlas index`, lists every question (by level, so that no
limit cuts the list), answers each once with `atlas quiz answer <id> a --json` to read its answer,
and writes the questions in the order `atlas quiz` asks a new learner (`--limit 100`), then the rest.
"""
import json
import subprocess
import sys

atlas, project, out = sys.argv[1:4]
flags = sys.argv[4:]


def run(*argv):
    done = subprocess.run([atlas, *argv], cwd=project, capture_output=True, text=True)
    if done.returncode != 0:
        raise SystemExit(f"{argv}: {done.returncode}\n{done.stderr}")
    return done.stdout


init = ["init"] + (["--ignore-fixtures"] if "--ignore-fixtures" in flags else [])
run(*init)
if "--sections" in flags:
    path = f"{project}/.atlas/config.json"
    config = json.load(open(path))
    for source in config["sources"]:
        source["sections"] = True
    json.dump(config, open(path, "w"), indent=2)
run("index")

order = [q["id"] for q in json.loads(run("quiz", "--json", "--limit", "100"))["questions"]]
total = json.loads(run("quiz", "--json", "--limit", "1"))["total"]
ids = set(order)
for level in ["recognition", "relationships", "rationale", "impact"]:
    for q in json.loads(run("quiz", "--json", "--limit", "100", "--level", level))["questions"]:
        if q["id"] not in ids:
            ids.add(q["id"])
            order.append(q["id"])
intro = [q["id"] for q in json.loads(run("quiz", "--json", "--set", "intro"))["questions"]]
questions = []
for qid in order:
    questions.append(json.loads(run("quiz", "answer", qid, "a", "--json"))["question"])
json.dump({"total": total, "intro": intro, "questions": questions}, open(out, "w"), ensure_ascii=False, indent=1)
print(project, total, len(questions))
