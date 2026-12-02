"""The first questions of a measured bank as Markdown, in Japanese, for grading by hand.

usage: python3 -I listing.py <bank.json> <japanese.go> [count]
"""
import json, re, sys
bank = json.load(open(sys.argv[1]))
go = open(sys.argv[2]).read()
ja = dict(re.findall(r'^\s*"((?:[^"\\]|\\.)*)":\s*"((?:[^"\\]|\\.)*)",', go, re.M))
count = int(sys.argv[3]) if len(sys.argv) > 3 else 20
for n, q in enumerate(bank["questions"][:count], 1):
    print(f"### {n}. `{q['template']}`（{q['level']}）— GRADE\n")
    print(f"- 学習目標：{ja.get(q['objective'], q['objective'])}")
    print(f"- これを知ると何ができるか：{ja.get(q['matters'], q['matters'])}")
    print(f"- 問い：{ja.get(q['prompt'], q['prompt'])}")
    for g in q["given"]:
        print(f"- {ja.get(g['label'], g['label'])}：{g['text']}")
    print("- 選択肢：")
    for o in q["options"]:
        mark = "**（正解）** " if o["id"] == q["answer"] else ""
        print(f"  - {o['id']}) {mark}{o['text']}")
    print()
