#!/usr/bin/env python3
"""Compares an index the pipeline built with a fixture's hand-written ground truth.

    python3 compare-ground-truth.py <ground-truth/atlas-index.json> <project>/.atlas/atlas-index.json

Entities are compared by ID. Relationships are compared by (from, type, to), because the
pipeline mints relationship, claim and evidence IDs of its own. Wrote pipeline-vs-ground-truth.txt.
"""
import collections
import json
import sys

gt = json.load(open(sys.argv[1]))
ix = json.load(open(sys.argv[2]))
for k in ["entities", "relationships", "claims", "evidence"]:
    g = {r["id"] for r in gt[k]}
    i = {r["id"] for r in ix[k]}
    print(f"{k}: gt={len(g)} index={len(i)} both={len(g & i)} gt_only={len(g - i)} index_only={len(i - g)}")
print("gt claim status", collections.Counter(c["status"] for c in gt["claims"]))
print("index claim status", collections.Counter(c["status"] for c in ix["claims"]))
print("gt rel types", collections.Counter(r["type"] for r in gt["relationships"]))
print("index rel types", collections.Counter(r["type"] for r in ix["relationships"]))
ids = {r["id"] for r in ix["entities"]}
print("gt entities missing from index:", sorted(r["id"] for r in gt["entities"] if r["id"] not in ids))
key = lambda r: (r["from"], r["type"], r["to"])
G = {key(r) for r in gt["relationships"]}
I = {key(r) for r in ix["relationships"]}
print("edges by (from,type,to): gt", len(G), "index", len(I), "both", len(G & I))
for e in sorted(G - I):
    print("  MISSING", e)
