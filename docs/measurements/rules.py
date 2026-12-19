#!/usr/bin/env python3
"""Count, check and compare the rules of docs/measurements/rules.json (docs/measurements/rules.md).

    python3 docs/measurements/rules.py locate [--write]   # find the line each quote is on
    python3 docs/measurements/rules.py count              # the tables of rules.md
    python3 docs/measurements/rules.py check repo=<dir> aws=<dir> ...
                                                          # compare every rule of check i with an index
    python3 docs/measurements/rules.py conflicts          # rules that say different things of one subject
    python3 docs/measurements/rules.py linker <atlas> repo=<dir> aws=<dir> ...
                                                          # the same rules written as front matter (ADR 0191),
                                                          # checked by `atlas rules`, beside what check says

A <dir> is a directory that `atlas init` and `atlas index` were run in. Nothing here calls a model
or the network; only the standard library is used.
"""

import ast
import json
import operator
import os
import re
import subprocess
import sys
import unicodedata
from collections import Counter, defaultdict

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
RULES = os.path.join(HERE, "rules.json")

CHECKS = ["i", "ii-value", "ii-behaviour", "ii-runtime", "iii"]
NOT_ADOPTED = {"proposal", "pending"}
UNITS = {"B": 1, "KiB": 1024, "MiB": 1024 * 1024}


def load():
    with open(RULES, encoding="utf-8") as f:
        return json.load(f)


def counted(doc):
    return doc.get("counted", True)


def rules_of(doc):
    for unit in doc["units"]:
        for rule in unit["rules"]:
            yield unit, rule


# ---------------------------------------------------------------- locate


def normalized(text):
    """The text with every run of white space as one space, and the line of each character."""
    chars, lines = [], []
    line, space = 1, False
    for ch in text:
        if ch.isspace():
            if not space and chars:
                chars.append(" ")
                lines.append(line)
            space = True
            if ch == "\n":
                line += 1
            continue
        space = False
        chars.append(ch)
        lines.append(line)
    return "".join(chars), lines


def find(doc_text, quote):
    # The words of the record, below its front matter, which may quote them as rules (ADR 0191).
    skipped = 0
    if doc_text.startswith("---\n"):
        end = doc_text.find("\n---\n", 3)
        if end >= 0:
            skipped = doc_text[: end + 5].count("\n")
            doc_text = "\n" * skipped + doc_text[end + 5 :]
    text, lines = normalized(doc_text)
    q, _ = normalized(quote)
    at = text.find(q)
    if at < 0:
        return None, 0
    again = text.count(q)
    return [lines[at], lines[at + len(q) - 1]], again


def locate(write):
    data = load()
    problems = 0
    for doc in data["docs"]:
        with open(os.path.join(ROOT, doc["doc"]), encoding="utf-8") as f:
            text = f.read()
        items = [r for _, r in rules_of(doc)] + [u["left"] for u in doc["units"] if u.get("left")]
        for item in items:
            where, times = find(text, item["quote"])
            name = item.get("id", "left of " + doc["doc"])
            if where is None:
                print(f"NOT FOUND {name}: {item['quote']!r} in {doc['doc']}")
                problems += 1
                continue
            if times > 1:
                print(f"found {times} times, first taken: {name}")
            if item.get("lines") not in (None, where) and not write:
                print(f"MOVED {name}: {item['lines']} -> {where}")
                problems += 1
            item["lines"] = where
    if write:
        with open(RULES, "w", encoding="utf-8") as f:
            json.dump(data, f, ensure_ascii=False, indent=2)
            f.write("\n")
    print(f"{problems} problem(s)")
    return 1 if problems else 0


# ---------------------------------------------------------------- count


def coverage(doc):
    units = doc["units"]
    written = sum(1 for u in units if u["rules"])
    left = sum(1 for u in units if u.get("left"))
    if written == 0:
        return "c"
    return "a" if left == 0 else "b"


FORMS = ["number or boolean", "token or set", "none (must, must-not)", "prose"]


def value_form(rule):
    v = rule.get("value")
    if v is None:
        return "none (must, must-not)"
    if isinstance(v, (bool, int, float)):
        return "number or boolean"
    if isinstance(v, list) or (isinstance(v, str) and " " not in v.strip()):
        return "token or set"
    return "prose"


def value_written(doc, rule):
    """Whether every value of the rule is in the record's text as the rule writes it: a boolean,
    a number written in words or with a separator, or a word the reader coined is not."""
    v = rule.get("value")
    values = v if isinstance(v, list) else [v]
    if not values or any(x is None or isinstance(x, bool) for x in values):
        return False
    with open(os.path.join(ROOT, doc["doc"]), encoding="utf-8") as f:
        text = unicodedata.normalize("NFKC", f.read()).lower()
    return all(str(x).lower() in text for x in values)


def pct(n, total):
    return f"{100 * n / total:.0f}%" if total else "-"


def table(header, rows):
    print("| " + " | ".join(header) + " |")
    print("| " + " | ".join("---" for _ in header) + " |")
    for row in rows:
        print("| " + " | ".join(str(c) for c in row) + " |")
    print()


def count():
    data = load()
    docs = [d for d in data["docs"] if counted(d)]
    groups = {"this repository": [d for d in docs if d["set"] == "repo"], "fixtures": [d for d in docs if d["set"] != "repo"]}
    groups["all"] = docs

    print("Documents by how much of their decisions could be written as rules\n")
    rows = []
    for name, ds in groups.items():
        c = Counter(coverage(d) for d in ds)
        rows.append([name, len(ds)] + [f"{c[k]} ({pct(c[k], len(ds))})" for k in "abc"])
    table(["documents", "n", "(a) all", "(b) part", "(c) none"], rows)

    print("Rules by what they can be checked against\n")
    rows = []
    for name, ds in groups.items():
        rs = [r for d in ds for _, r in rules_of(d)]
        c = Counter(r["check"] for r in rs)
        ii = c["ii-value"] + c["ii-behaviour"] + c["ii-runtime"]
        rows.append(
            [name, len(rs), f"{c['i']} ({pct(c['i'], len(rs))})", f"{ii} ({pct(ii, len(rs))})"]
            + [f"{c[k]}" for k in ["ii-value", "ii-behaviour", "ii-runtime"]]
            + [f"{c['iii']} ({pct(c['iii'], len(rs))})"]
        )
    table(["rules of", "n", "(i) index", "(ii) not extracted", "of (ii): value", "behaviour", "runtime", "(iii) no machine"], rows)

    print("Rules by the form of their value\n")
    rows = []
    for name, ds in groups.items():
        rs = [r for d in ds for _, r in rules_of(d)]
        c = Counter(value_form(r) for r in rs)
        rows.append([name, len(rs)] + [f"{c[k]} ({pct(c[k], len(rs))})" for k in FORMS])
        prose_i = sum(1 for r in rs if value_form(r) == "prose" and r["check"] == "i")
        assert prose_i == 0, "a rule of check i must have a value a machine compares"
    table(["rules of", "n"] + FORMS, rows)

    print("Rules of check i whose value the record writes as the rule does (digits, the same word)\n")
    rows = []
    for name, ds in groups.items():
        rs = [(d, r) for d in ds for _, r in rules_of(d) if r["check"] == "i"]
        n = sum(1 for d, r in rs if value_written(d, r))
        rows.append([name, len(rs), f"{n} ({pct(n, len(rs))})"])
    table(["rules of", "check i", "value written in the record"], rows)

    print("Rules by the kind of document\n")
    kinds = defaultdict(Counter)
    for d in docs:
        for _, r in rules_of(d):
            kinds[d["kind"]][r["check"]] += 1
    rows = []
    for kind in sorted(kinds, key=lambda k: -sum(kinds[k].values())):
        c = kinds[kind]
        rows.append([kind, sum(c.values())] + [c[k] for k in CHECKS])
    table(["kind", "rules"] + CHECKS, rows)

    print("Units left unwritten, and why\n")
    rows = []
    for d in docs:
        for u in d["units"]:
            if u.get("left"):
                rows.append([d["doc"].split("/")[-1][:48], u["left"]["why"]])
    table(["document", "why"], rows)

    print("Per document\n")
    rows = []
    for d in docs:
        c = Counter(r["check"] for _, r in rules_of(d))
        name = d["doc"].split("/")[-1][:48] if d["set"] == "repo" else d["set"] + ": " + d["doc"].split("/")[-1][:40]
        rows.append([name, d["standing"], coverage(d), sum(c.values())] + [c[k] for k in CHECKS])
    table(["document", "standing", "cov.", "rules"] + CHECKS, rows)
    return 0


# ---------------------------------------------------------------- check


def number(text):
    """A Go constant expression of numbers (`256 * 1024 * 1024`, `200_000.0`, `16 << 10`)."""
    ops = {ast.Mult: operator.mul, ast.Add: operator.add, ast.Sub: operator.sub, ast.LShift: operator.lshift}

    def ev(node):
        if isinstance(node, ast.Constant) and isinstance(node.value, (int, float)):
            return node.value
        if isinstance(node, ast.BinOp) and type(node.op) in ops:
            return ops[type(node.op)](ev(node.left), ev(node.right))
        raise ValueError(text)

    return ev(ast.parse(text.replace("_", ""), mode="eval").body)


def value_of(text):
    if text in ("true", "false"):
        return text == "true"
    try:
        return number(text)
    except (ValueError, SyntaxError):
        return text


def compare(op, seen, want):
    if op == "=":
        return seen == want
    if op == "!=":
        return seen != want
    if op in ("<", "<=", ">", ">="):
        return {"<": operator.lt, "<=": operator.le, ">": operator.gt, ">=": operator.ge}[op](seen, want)
    raise ValueError(op)


class Index:
    def __init__(self, directory):
        path = os.path.join(directory, ".atlas", "atlas-index.json")
        with open(path, encoding="utf-8") as f:
            self.raw = f.read()
        self.data = json.loads(self.raw)
        self.claims = {c["id"]: c for c in self.data["claims"]}
        self.entities = {e["id"]: e for e in self.data["entities"]}

    def records(self):
        return self.data["entities"] + self.data["relationships"] + self.data["claims"]

    def imports(self, prefix, skip_tests=True):
        for r in self.data["relationships"]:
            if r["type"] == "code:imports" and r["from"].startswith(prefix):
                if skip_tests and re.search(r"(_test\.go|\.test\.ts)$", r["from"]):
                    continue
                yield r


CONTROL = re.compile("[\u0000-\u0008\u000b-\u001f\u007f-\u009f­​-‏ -‮⁠-⁤﻿-]")


def probe(rule, indexes):
    """(result, what was seen): result is pass, fail, absent (the subject is not there) or error."""
    p = rule["probe"]
    ix = indexes.get(p["index"])
    if ix is None:
        return "not run", f"no index {p['index']}"
    kind = p["kind"]

    if kind == "claim":
        claim = ix.claims.get(p["id"])
        if claim is None:
            return "error", f"no claim {p['id']}"
        m = re.search(p["pattern"], claim["statement"])
        if not m:
            return "error", f"{claim['statement']!r} does not match"
        if "via" in p:
            via = ix.claims.get(p["via"]["id"])
            if via is None or not re.search(p["via"]["pattern"], via["statement"]):
                return "error", f"the setting does not read the variable ({p['via']['id']})"
        seen = value_of(m.group("v"))
        want = rule["value"]
        if "unit" in p and rule.get("unit") in UNITS:
            want = want * UNITS[rule["unit"]] / UNITS[p["unit"]]
        ok = compare(rule["op"], seen, want)
        return ("pass" if ok else "fail"), claim["statement"]

    if kind == "entity-set":
        seen = sorted(e["id"][len("package:") :] for e in ix.data["entities"] if e["type"] == p["type"] and e["id"].startswith(p["prefix"]))
        return ("pass" if seen == sorted(rule["value"]) else "fail"), ", ".join(seen)

    if kind == "entities-exist":
        missing = [i for i in p["ids"] if i not in ix.entities]
        return ("pass" if not missing else "fail"), ("all there" if not missing else "missing " + ", ".join(missing))

    if kind == "entities-absent":
        there = [i for i in p["ids"] if i in ix.entities]
        return ("pass" if not there else "fail"), ("none there" if not there else ", ".join(there))

    if kind == "entity-type-exists":
        there = [e["id"] for e in ix.data["entities"] if e["type"].startswith(p["typePrefix"])]
        return ("pass" if there else "absent"), (", ".join(there) or f"no entity of a type {p['typePrefix']}*")

    if kind == "imports-any":
        edges = list(ix.imports(p["from"]))
        return ("absent" if not edges else "fail"), f"{len(edges)} imports from {p['from']}"

    if kind == "imports-only":
        bad = sorted(
            {r["to"] for r in ix.imports(p["from"]) if r["to"] not in p.get("allow", []) and not r["to"].startswith(p.get("allowPrefix", "\0"))}
        )
        return ("pass" if not bad else "fail"), ("only allowed" if not bad else "also " + ", ".join(bad))

    if kind == "no-edge-from":
        edges = [r["to"] for r in ix.data["relationships"] if r["type"] == p["type"] and r["from"] == p["from"]]
        if p["from"] not in ix.entities:
            return "error", f"no entity {p['from']}"
        return ("pass" if not edges else "fail"), (", ".join(edges) or "none")

    if kind == "files-under":
        bad = [e["id"] for e in ix.data["entities"] if e["type"] == "code:file" and e["id"].endswith(p["suffix"]) and not e["id"][len("file:") :].startswith(tuple(p["prefixes"]))]
        return ("pass" if not bad else "fail"), ("all under " + ", ".join(p["prefixes"]) if not bad else ", ".join(bad[:5]))

    if kind == "index-keys":
        keys = set(ix.data)
        if "exactly" in p:
            collections = {k for k, v in ix.data.items() if isinstance(v, list)}
            return ("pass" if collections == set(p["exactly"]) else "fail"), "collections: " + ", ".join(sorted(collections))
        there = keys & set(p["absent"])
        return ("pass" if not there else "fail"), ", ".join(sorted(keys))

    if kind == "sorted-by-id":
        bad = [k for k, v in ix.data.items() if isinstance(v, list) and [r["id"] for r in v] != sorted((r["id"] for r in v), key=lambda s: s.encode("utf-16-be"))]
        return ("pass" if not bad else "fail"), ("every collection" if not bad else "not sorted: " + ", ".join(bad))

    if kind == "layout":
        lines = ix.raw.count("\n")
        records = sum(len(v) for v in ix.data.values() if isinstance(v, list))
        seen = "one-record-per-line" if lines < records * 1.5 else "two-space-indent"
        return ("pass" if seen == rule["value"] else "fail"), f"{seen} ({lines} lines, {records} records)"

    if kind == "evidence-summary-max":
        longest = max((len(e.get("summary", "").encode("utf-16-le")) // 2 for e in ix.data["evidence"]), default=0)
        return ("pass" if longest <= p["max"] else "fail"), f"longest summary {longest}"

    if kind == "record-fields":
        bad = [r["id"] for r in ix.records() if not all(f in r for f in p["fields"])]
        return ("pass" if not bad else "fail"), (f"{len(ix.records())} records" if not bad else ", ".join(bad[:5]))

    if kind == "status-evidence":
        rs = [r for r in ix.records() if r["status"] == p["status"]]
        bad = [r["id"] for r in rs if len(r["evidenceIds"]) < p["min"] or len(r["evidenceIds"]) > p.get("max", 10**9)]
        if not rs:
            return "absent", f"no record of status {p['status']}"
        return ("pass" if not bad else "fail"), (f"{len(rs)} records" if not bad else ", ".join(bad[:5]))

    if kind == "agent-not-confirmed":
        bad = [r["id"] for r in ix.records() if r["assertedBy"]["kind"] == "agent" and r["status"].startswith("confirmed")]
        return ("pass" if not bad else "fail"), (f"{len(ix.records())} records" if not bad else ", ".join(bad[:5]))

    if kind == "field-in":
        seen = Counter(r.get(p["field"]) for r in ix.data[p["collection"]])
        bad = [v for v in seen if v not in p["values"]]
        return ("pass" if not bad else "fail"), ", ".join(f"{k}: {v}" for k, v in sorted(seen.items(), key=str))

    if kind == "locators-relative":
        bad = [e["id"] for e in ix.data["evidence"] if re.match(r"^(/|[A-Za-z]:|\\)|(^|/)\.\.?(/|$)|\\", e["locator"].get("path", ""))]
        return ("pass" if not bad else "fail"), (f"{len(ix.data['evidence'])} locators" if not bad else ", ".join(bad[:5]))

    if kind == "no-control-chars":
        bad = []
        for r in ix.records():
            for field in ("name", "description", "statement"):
                if CONTROL.search(r.get(field, "") or ""):
                    bad.append(r["id"])
        return ("pass" if not bad else "fail"), (f"{len(ix.records())} records" if not bad else ", ".join(bad[:5]))

    if kind == "unprefixed-types-in":
        seen = sorted({r["type"] for r in ix.data[p["collection"]] if ":" not in r["type"]})
        bad = [t for t in seen if t not in p["values"]]
        return ("pass" if not bad else "fail"), ("all core" if not bad else "not in the list: " + ", ".join(bad))

    return "error", f"unknown probe {kind}"


def check(args):
    indexes = {}
    for arg in args:
        name, _, directory = arg.partition("=")
        indexes[name] = Index(directory)
    data = load()
    results = Counter()
    rows = []
    for doc in data["docs"]:
        for _, rule in rules_of(doc):
            if rule["check"] != "i":
                continue
            result, seen = probe(rule, indexes)
            if counted(doc):
                results[result] += 1
            rows.append([rule["id"], doc["standing"], rule["op"], json.dumps(rule.get("value"), ensure_ascii=False), result, seen[:90]])
    table(["rule", "standing", "op", "value", "result", "seen in the index"], rows)
    print("Counted documents: " + ", ".join(f"{k} {v}" for k, v in sorted(results.items())))
    return 1 if results["error"] else 0


# ---------------------------------------------------------------- conflicts


def doc_id(doc):
    m = re.search(r"/(\d{4})-", doc["doc"])
    return f"adr-{m.group(1)}" if m else doc["doc"].split("/")[-1]


def as_set(v):
    return set(map(json.dumps, v)) if isinstance(v, list) else {json.dumps(v)}


def disagree(a, b):
    """Whether two rules about the same thing cannot both hold."""
    oa, ob = a["op"], b["op"]
    va, vb = a.get("value"), b.get("value")
    if va is None or vb is None:
        return False
    if oa == ob and oa in ("=", "in"):
        return as_set(va) != as_set(vb)
    if {oa, ob} in ({"=", "contains"}, {"in", "contains"}):
        eq, ct = (va, vb) if oa != "contains" else (vb, va)
        return not as_set(ct) <= as_set(eq)
    nums = all(isinstance(v, (int, float)) and not isinstance(v, bool) for v in (va, vb))
    if nums and oa == ob and oa in ("<=", "<", ">=", ">"):
        return va != vb
    if nums and "=" in (oa, ob):
        eq, other = (a, b) if oa == "=" else (b, a)
        return not compare(other["op"], eq["value"], other["value"])
    return False


def how_resolved(a, da, b, db):
    for x, dx, y, dy in ((a, da, b, db), (b, db, a, da)):
        for link in dx.get("replacedBy", []) + dx.get("changedBy", []):
            if link["doc"] == doc_id(dy):
                if dy["standing"] in NOT_ADOPTED:
                    return f"{doc_id(dx)} says {doc_id(dy)} replaced it, but {doc_id(dy)} is {dy['standing']}: which one holds is not written anywhere"
                if link["recorded"] == "front-matter":
                    return f"{doc_id(dx)} is replaced by {doc_id(dy)} in its front matter: no conflict now"
                return f"{doc_id(dy)} changes {doc_id(dx)}, said only in prose ({link['recorded']}): a machine sees two live rules"
    for x, dx in ((a, da), (b, db)):
        if dx["standing"] in NOT_ADOPTED:
            return f"{doc_id(dx)} is a {dx['standing']} that is not adopted: a proposal against a rule, not a conflict"
    return "both stand and nothing says which holds: a conflict"


def conflicts():
    data = load()
    by_key = defaultdict(list)
    for doc in data["docs"]:
        for _, rule in rules_of(doc):
            key = (doc["set"], rule["subject"], rule["attribute"], json.dumps(rule.get("when"), sort_keys=True))
            by_key[key].append((rule, doc))
    found, repeated = [], []
    for key, items in by_key.items():
        for i in range(len(items)):
            for j in range(i + 1, len(items)):
                (a, da), (b, db) = items[i], items[j]
                if da is db:
                    continue
                if disagree(a, b):
                    found.append((key, a, da, b, db))
                elif a["op"] == b["op"] and a.get("value") == b.get("value"):
                    repeated.append((key, a, b))
    rows = [
        [f"{k[1]} / {k[2]}" + (f" ({json.loads(k[3])})" if k[3] != "null" else ""), f"{a['id']}: {a['op']} {json.dumps(a.get('value'), ensure_ascii=False)}", f"{b['id']}: {b['op']} {json.dumps(b.get('value'), ensure_ascii=False)}", how_resolved(a, da, b, db)]
        for k, a, da, b, db in found
    ]
    print(f"{len(found)} pairs of rules that cannot both hold\n")
    table(["subject / attribute", "one", "other", "what the records say of it"], rows)
    print(f"{len(repeated)} rules said again by another document, the same way: " + ", ".join(f"{a['id']} = {b['id']}" for _, a, b in repeated))
    near = defaultdict(set)
    for (s, subject, attribute, when), items in by_key.items():
        near[(s, subject, attribute)].add(when)
    split = [k for k, w in near.items() if len(w) > 1]
    print(f"\n{len(split)} subjects with rules under different conditions (never compared with each other): " + "; ".join(f"{k[1]} / {k[2]} ({k[0]})" for k in split))
    return 0


# ---------------------------------------------------------------- linker

# What `atlas rules` says, as what `check` says: a rule that holds passes, one that does not
# fails (a conflict of an adopted record, or a proposal that differs), one not checked is absent.
AS_CHECK = {"holds": "pass", "conflict": "fail", "differs": "fail", "unchecked": "absent", "replaced": "absent", "none": "absent"}


def yaml_scalar(value):
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        return json.dumps(value)
    return "'" + str(value).replace("'", "''") + "'"


def as_front_matter(rule):
    """A rule of rules.json as ADR 0191 writes it, or the reason it cannot be written."""
    p = rule["probe"]
    kind = p["kind"]
    out = {"id": rule["id"], "quote": rule["quote"], "op": rule["op"]}
    value, when = rule.get("value"), rule.get("when")
    if kind == "claim":
        subject = p["id"][len("claim:") :].rsplit("/", 1)[0]
        if subject.startswith("const:"):
            out.update(subject=subject, attribute="value")
            if rule.get("unit") in UNITS:
                out["unit"] = rule["unit"]
        elif p["id"].endswith("/default") and "via" not in p:
            # The default of a variable the rule names in words of its own ("ALB access logs"):
            # the variable is the subject.
            out.update(subject=subject, attribute="value")
        else:
            out.update(subject=rule["subject"], attribute=rule["attribute"])
            if rule.get("unit"):
                out["unit"] = rule["unit"]
        # What the measurement compared with: the value of the environment it read, or the default.
        if when and not p["id"].endswith("/default") and "environment" in when:
            out["when"] = {"environment": when["environment"]}
    elif kind in ("imports-only", "imports-any"):
        out.update(subject="dir:" + p["from"][len("file:") :].rstrip("/"), attribute="imports")
        if kind == "imports-any" or p.get("allowPrefix") == p["from"]:
            out["op"], value = "must-not", None
        else:
            out["op"], value = "in", [a[len("dir:") :] for a in p["allow"]]
    elif kind == "no-edge-from":
        out.update(subject=p["from"], attribute=p["type"], op="must-not")
        value = None
    else:
        return None, f"a probe of kind {kind} is not a value of the index"
    if value is not None:
        out["value"] = value
    return out, None


def write_rules(path, rules):
    with open(path, encoding="utf-8") as f:
        text = f.read()
    lines = ["rules:"]
    for rule in rules:
        first = True
        for key in ("id", "quote", "subject", "attribute", "op", "value", "unit", "when"):
            if key not in rule:
                continue
            value = rule[key]
            if isinstance(value, list):
                said = "[" + ", ".join(yaml_scalar(v).strip("'") if isinstance(v, str) and "," not in v else yaml_scalar(v) for v in value) + "]"
            elif isinstance(value, dict):
                said = "{ " + ", ".join(f"{k}: {yaml_scalar(v)}" for k, v in value.items()) + " }"
            else:
                said = yaml_scalar(value)
            lines.append(("  - " if first else "    ") + f"{key}: {said}")
            first = False
    block = "\n".join(lines) + "\n"
    if text.startswith("---\n"):
        head, sep, rest = text[4:].partition("\n---\n")
        head = re.sub(r"(?m)^rules:\n(?:[ -].*\n?)*", "", head + "\n").rstrip("\n")
        text = "---\n" + (head + "\n" if head else "") + block.rstrip("\n") + sep + rest
    else:
        text = "---\n" + block + "---\n\n" + text
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)


def linker(args):
    atlas, args = os.path.abspath(args[0]), args[1:]
    directories = dict(arg.partition("=")[::2] for arg in args)
    indexes = {name: Index(directory) for name, directory in directories.items()}
    data = load()
    written, skipped = defaultdict(lambda: defaultdict(list)), []
    for doc in data["docs"]:
        if not counted(doc):
            continue
        for _, rule in rules_of(doc):
            if rule["check"] != "i":
                continue
            name = rule["probe"]["index"]
            if name not in directories:
                skipped.append((rule, doc, "no index " + name))
                continue
            front, why = as_front_matter(rule)
            if front is None:
                skipped.append((rule, doc, why))
                continue
            path = re.sub(r"^examples/[^/]+/source/", "", doc["doc"]) if name != "repo" and name != "repo-full" else doc["doc"]
            written[name][path].append((front, rule, doc))
    outcomes = {}
    for name, docs in written.items():
        for path, items in docs.items():
            write_rules(os.path.join(directories[name], path), [front for front, _, _ in items])
        subprocess.run([atlas, "index", "--dir", directories[name]], check=True, capture_output=True)
        found = json.loads(subprocess.run([atlas, "rules", "--json", "--dir", directories[name]], check=True, capture_output=True, text=True).stdout)
        for one in found["rules"]:
            outcomes[(name, one["path"], one["id"])] = one
        for one in found["unread"]:
            outcomes[(name, one["path"], "unread")] = outcomes.get((name, one["path"], "unread"), []) + [one["said"]]
    rows, same, results = [], Counter(), Counter()
    for name, docs in written.items():
        for path, items in docs.items():
            for front, rule, doc in items:
                checked, _ = probe(rule, indexes)
                one = outcomes.get((name, path, rule["id"]))
                if one is None:
                    said = "not read: " + "; ".join(outcomes.get((name, path, "unread"), ["(no claim)"]))
                    outcome = "not read"
                else:
                    outcome, said = one["outcome"], one["said"] or ""
                agree = AS_CHECK.get(outcome) == checked
                same["agree" if agree else "differ"] += 1
                results[outcome] += 1
                rows.append([rule["id"], doc["standing"], checked, outcome, "yes" if agree else "NO", said[:100]])
    table(["rule", "standing", "check", "atlas rules", "same", "what atlas rules says"], rows)
    print(f"\n{sum(same.values())} rules written as front matter: " + ", ".join(f"{k} {v}" for k, v in sorted(results.items())))
    print("As check said: " + ", ".join(f"{k} {v}" for k, v in sorted(same.items())))
    reasons = Counter(why for _, _, why in skipped)
    print(f"{len(skipped)} rules of check i not written: " + "; ".join(f"{why} ({n})" for why, n in sorted(reasons.items())))
    return 0


def main(argv):
    if not argv:
        print(__doc__)
        return 2
    command, rest = argv[0], argv[1:]
    if command == "locate":
        return locate("--write" in rest)
    if command == "count":
        return count()
    if command == "check":
        return check(rest)
    if command == "conflicts":
        return conflicts()
    if command == "linker":
        return linker(rest)
    print(__doc__)
    return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
