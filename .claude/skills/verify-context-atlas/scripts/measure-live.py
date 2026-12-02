#!/usr/bin/env python3
"""Measures, on an index the pipeline built (not the fixture's hand-written ground truth), what
the repository's tests measure on the ground truth:

  M13  the curated queries of ground-truth/search-queries.json: expected entity in the top 5 / 1
  M4   the curated questions of ground-truth/questions.json: of the evidence a right answer rests
       on, how much `atlas context <question> --json` points at (matched by file and lines, since
       the pipeline mints its own IDs), and its token estimate
  M10  wall time of `atlas search`, `atlas context`, `atlas index` (update, nothing changed),
       `atlas index --full`, over N runs: mean and standard deviation

    python3 scripts/measure-live.py <atlas> <project-dir> <fixture-dir> [runs]
"""
import json, statistics, subprocess, sys, time

atlas, project, fixture = sys.argv[1:4]
runs = int(sys.argv[4]) if len(sys.argv) > 4 else 10


def atlas_json(*args):
    out = subprocess.run([atlas, *args, "--dir", project, "--json"], capture_output=True, text=True)
    return json.loads(out.stdout)


def timed(*args):
    times = []
    for _ in range(runs):
        t = time.perf_counter()
        subprocess.run([atlas, *args, "--dir", project, "--json"], capture_output=True, check=True)
        times.append((time.perf_counter() - t) * 1000)
    return {"mean_ms": round(statistics.mean(times), 1), "stdev_ms": round(statistics.stdev(times), 1) if runs > 1 else 0, "runs": runs}


report = {"project": project.split("/projects/")[-1], "fixture": fixture.rstrip("/").split("/")[-1]}
index = atlas_json("status")
entity_ids = None
try:
    entity_ids = {e["id"] for e in json.load(open(f"{project}/.atlas/atlas-index.json"))["entities"]}
except Exception:
    pass

queries = json.load(open(f"{fixture}/ground-truth/search-queries.json"))
rows, top5, top1, absent = [], 0, 0, 0
for q in queries:
    hits = [h["id"] for h in atlas_json("search", q["query"], "--limit", "5")["hits"]]
    rank = hits.index(q["expect"]) + 1 if q["expect"] in hits else None
    exists = entity_ids is None or q["expect"] in entity_ids
    absent += 0 if exists else 1
    top5 += rank is not None
    top1 += rank == 1
    rows.append({"query": q["query"], "expect": q["expect"], "rank": rank, "entityInIndex": exists})
report["M13_live"] = {"queries": len(queries), "top5": top5, "top1": top1, "expectedEntityNotInIndex": absent, "rows": rows}

try:
    questions = json.load(open(f"{fixture}/ground-truth/questions.json"))
    truth = {e["id"]: e["locator"] for e in json.load(open(f"{fixture}/ground-truth/atlas-index.json"))["evidence"]}
except FileNotFoundError:
    questions = []


def covers(locators, want):
    # Same file, and lines that overlap when both name lines (a whole-file locator covers any).
    for got in locators:
        if got["path"] != want["path"]:
            continue
        a, b = got.get("lines"), want.get("lines")
        if not a or not b or (a["start"] <= b["end"] and b["start"] <= a["end"]):
            return True
    return False


qrows = []
for q in questions:
    ctx = atlas_json("context", q["question"])
    locators = [e["locator"] for e in ctx.get("evidence", [])]
    wanted = [(eid, truth.get(eid)) for eid in q["evidenceIds"]]
    found = [eid for eid, loc in wanted if loc and covers(locators, loc)]
    qrows.append({"id": q["id"], "question": q["question"], "evidenceWanted": [e for e, _ in wanted], "found": found,
                  "estimatedTokens": ctx.get("usage", {}).get("estimatedTokens"), "gaps": len(ctx.get("gaps", [])),
                  "limitsHit": ctx.get("truncation", {}).get("limitsHit", [])})
if qrows:
    report["M4_live"] = {"questions": len(qrows), "by": "evidence locator (path and overlapping lines) of the ground truth",
                         "evidenceWanted": sum(len(r["evidenceWanted"]) for r in qrows),
                         "evidenceFound": sum(len(r["found"]) for r in qrows),
                         "questionsAtOrAbove90Percent": sum(len(r["found"]) >= 0.9 * len(r["evidenceWanted"]) for r in qrows),
                         "maxEstimatedTokens": max(r["estimatedTokens"] or 0 for r in qrows),
                         "rows": qrows}

report["M10_live"] = {
    "search": timed("search", "backup retention"),
    "context": timed("context", "why is backup retention 14 days"),
    "index_update_nothing_changed": timed("index"),
    "index_full": timed("index", "--full"),
}
print(json.dumps(report, indent=1, ensure_ascii=False))
