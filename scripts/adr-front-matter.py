#!/usr/bin/env python3
"""Write front matter into the decision records of this repository (ADR 0186).

Only what is derived mechanically from what a record already says: its ID from the file name,
its date from its `- Date:` line, and `superseded_by` where its status line says the whole record
was superseded by one other record. A record that has front matter is left alone. No tag is
written: tags are chosen by a person.

    python3 scripts/adr-front-matter.py [--check]

--check writes nothing and exits 1 if a record would change.
"""
import pathlib
import re
import sys

ADR = pathlib.Path(__file__).resolve().parent.parent / "docs" / "adr"
NUMBERED = re.compile(r"^(\d{4})-")
DATE = re.compile(r"^- Date: (\d{4}-\d{2}-\d{2})\b", re.M)
STATUS = re.compile(r"^- Status: (.*)$", re.M)
WHOLLY_SUPERSEDED = re.compile(r"^superseded by ADR (\d{4})\b", re.I)


def front_matter(path: pathlib.Path, text: str) -> str | None:
    if text.startswith("---\n"):
        return None
    number = NUMBERED.match(path.name)
    if not number:
        return None
    lines = [f"id: adr-{number.group(1)}"]
    date = DATE.search(text)
    if date:
        lines.append(f"date: {date.group(1)}")
    status = STATUS.search(text)
    if status:
        replaced = WHOLLY_SUPERSEDED.match(status.group(1))
        if replaced:
            lines.append(f"superseded_by: [adr-{replaced.group(1)}]")
    return "---\n" + "\n".join(lines) + "\n---\n\n"


def main() -> int:
    check = "--check" in sys.argv[1:]
    changed = 0
    for path in sorted(ADR.glob("*.md")):
        text = path.read_text(encoding="utf-8")
        front = front_matter(path, text)
        if front is None:
            continue
        changed += 1
        if not check:
            path.write_text(front + text, encoding="utf-8")
    print(f"{changed} record(s) {'would change' if check else 'changed'}")
    return 1 if check and changed else 0


if __name__ == "__main__":
    sys.exit(main())
