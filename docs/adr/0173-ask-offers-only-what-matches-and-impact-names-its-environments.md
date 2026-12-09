---
id: adr-0173
date: 2026-11-30
---

# ADR 0173: Ask offers only what matches the question, and impact names the environments first

- Status: proposed. The owner asked for both after the sixth interviews of 2026-11-30 (the third
  and the fourth items) and has not reviewed this record. It changes ADR 0085 (what an answer that
  found nothing offers) and adds to ADR 0063 and ADR 0107 (the text of an impact). No core
  principle of `docs/architecture.md` changes.
- Date: 2026-11-30
- Builds on: ADR 0025, ADR 0076, ADR 0085, ADR 0091, ADR 0107.

## Context

- On context-atlas itself (B), with fixtures left out, a question nothing answers ("Service Bus の
  再試行回数は？") was offered ADR 0000, 0001 and 0002 every time, as 「こう聞くこともできます」 and
  as 「最初に読む文書」, for the fourth interviews in a row. When nothing matched the words of a
  question, `suggest` offered what the project records first (ADR 0085): its decisions and
  requirements, whatever the question. The heading 「このプロジェクトの記録から始めるなら：」 was
  sometimes followed by nothing, in the panel of `atlas serve` too.
- On M, `atlas impact infra/modules/network` lists 33 entities, among them `module.network` of
  dev, stg and prod. That the change reaches the three environments could not be seen at a glance.

## Decisions

1. **Nothing is offered that does not match.** A question that no record answers at least half
   of the words of (ADR 0085) is offered no question and no document: only where to write what
   would answer it, "Nothing recorded is near the question. Writing the reason into a decision
   record (ADR) or a comment next to the setting would let it be answered.", and, for a question
   that asks why, where its reason would be written (ADR 0098). The headings "Records of the
   project to start from:" and "Documents to start from:" are gone; the panel of the explorer says
   the same, and no heading is said with nothing under it.
2. **An impact says first the environments it reaches.** The environments are those page 6 of the
   wiki names (`wiki.EnvironmentsOf`, the families of ADR 0025 and 0091). An environment is reached
   when it holds what depends on the target that is not a setting, a file or a folder, such as the
   call of a module; those are the callers. The text begins with "Environments it reaches: dev,
   stg, prod (3 callers)", 「影響する環境：dev・stg・prod（呼び出し元 3 件）」, stages in the order a change
   goes through them (`wiki.StageRank`); `--json` and the tool `impact` of `atlas mcp` have
   `environments` (`names`, `callers`). An impact that reaches no environment says nothing of it.

## Consequences

- The recorded outputs of `ask` that found nothing near change; those of `impact` change where
  the target is called from an environment, and the explorer page where it is written. They are
  recorded again with `-accept`.
