"""Counts of a measured bank (measure.py): levels, templates, the share of reasons and impact, and
the questions whose answer alone holds a word of the name shown first.

usage: python3 -I stats.py <bank.json>...

A word is what lies between the marks a name is joined with, lower-cased, three characters or more
(as internal/learning wordsOf). A word held by more than half the names shown first by the questions
of the same template (every decision record is named "ADR …", most resources "….main"), or one of
the words nearly every name holds (atlas, internal, module, azurerm, main; ADR 0090), is left
out, as docs/measurements/learning-0090.md did.
"""
import collections
import json
import re
import sys

COMMON = {"atlas", "internal", "module", "azurerm", "main"}


def words(text):
    return {w for w in re.split(r"[ ._\-/:()\[\]{}<>\"'`,;=]+", text.lower()) if len(w) >= 3}


for path in sys.argv[1:]:
    bank = json.load(open(path))
    qs = bank["questions"]
    shown = [words(q["given"][0]["text"]) if q["given"] else set() for q in qs]
    held, of = collections.defaultdict(collections.Counter), collections.Counter()
    for q, name in zip(qs, shown):
        held[q["template"]].update(name)
        of[q["template"]] += 1
    giveaway = []
    for q, name in zip(qs, shown):
        common = COMMON | {w for w, c in held[q["template"]].items() if c * 2 > of[q["template"]]}
        rare = name - common
        right = next(o for o in q["options"] if o["id"] == q["answer"])
        alone = words(right["text"]) & rare
        for o in q["options"]:
            if o["id"] != q["answer"]:
                alone -= words(o["text"])
        if alone:
            giveaway.append((q["id"], sorted(alone)))
    levels = collections.Counter(q["level"] for q in qs)
    first = qs[:20]
    why = levels["rationale"] + levels["impact"]
    print(path)
    print("  total", bank["total"], "listed", len(qs), "intro", len(bank["intro"]))
    print("  levels", dict(levels))
    print("  rationale+impact", why, f"{100 * why / max(1, len(qs)):.1f}%")
    f = collections.Counter(q["level"] for q in first)
    print("  first 20 levels", dict(f), "rationale+impact", f["rationale"] + f["impact"])
    print("  templates", dict(collections.Counter(q["template"] for q in qs)))
    print("  first 20 templates", dict(collections.Counter(q["template"] for q in first)))
    print("  name gives away", len(giveaway), giveaway[:5])
