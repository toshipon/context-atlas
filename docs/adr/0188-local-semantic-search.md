---
id: adr-0188
status: proposed
date: 2026-12-10
tags: [search, retrieval, embeddings]
relates: [adr-0027, adr-0048, adr-0074, adr-0099, adr-0187]
---

# ADR 0188: Semantic search with vectors computed on this machine

- Status: proposed. The owner asked for vector search that finds the English decision records
  from a Japanese question, computed on this machine. **Flagged for the owner**: it adds two
  commands to those that may call a model (`atlas embed` and `atlas search --semantic`; until
  now only `atlas summarize`, `atlas ask` and `atlas serve`), which `AGENTS.md` and
  `docs/architecture.md` state as a rule. Keyword search stays the default and calls nothing.
- Date: 2026-12-10

## Context

Keyword search finds a record by its words and by the groups of words of ADR 0074. A question
in Japanese finds an English record only when each of its words is in a group: 「秘密の値を伏せる
決定」 found every decision for 決定 and nothing for the rest. A multilingual embedding model finds
such a record by its meaning. The binary has no dependency (ADR 0010), and a model that runs in
pure Go and knows Japanese and English weighs hundreds of megabytes: it cannot be bundled.

## Decision

1. **The vectors are computed by a program of this machine that the owner names**:
   `atlas embed --command <program>`, or `ATLAS_EMBED_COMMAND` in the environment of whoever runs
   it, never `.atlas/config.json`. The program reads `{"task":"embed","texts":[...]}` on its
   standard input and prints `{"vectors":[[...],...]}`, one vector per text (a small wrapper
   around Ollama, llama.cpp or sentence-transformers does it). `internal/agent` builds the request
   and refuses an answer that is not one finite vector per text of one length.
2. **Nothing leaves the machine by default.** Such a program may send what it is given anywhere,
   so it is refused unless `--allow-network` is given or `ATLAS_EMBED_LOCAL=1` says it computes
   the vectors here; `ATLAS_OFFLINE=1` refuses it whatever is given.
3. **What is embedded is what the index says of a record, never a document**: its name, its
   description and the statements of its claims, without a claim of the status unknown and
   without a claim whose lines are withheld (ADR 0099), without a claim that has no evidence
   or evidence of a source without `agentExtraction`, and only of the records whose evidence
   all comes from sources with `agentExtraction` (the sources whose text may be sent to a model,
   as for `atlas ask`). Decisions, requirements, constraints, risks, issues and capabilities
   unless `--type` names others.
4. **The vectors are kept beside the index**, in `.atlas/atlas-embeddings.json`, with the hash of
   each text: a record whose text did not change is not sent again. They are derived from the
   index and from nothing else; deleting the file loses nothing.
5. **`atlas search <q> --semantic`** embeds the question with the same program (refused when the
   vectors were computed by another), ranks the 50 records nearest it, and fuses them with the
   first 50 keyword hits by their reciprocal ranks (k = 60). `--type` and `--tag` filter both. A
   hit says whether its words, its meaning or both found it. Without vectors it says to run
   `atlas embed` and that keyword search needs none.
6. The server of `atlas mcp` offers no semantic search: it calls no model.

## Consequences

- `AGENTS.md` and `docs/architecture.md` name `atlas embed` and `atlas search --semantic` among
  the commands that may call a model.
- The quality of a semantic search is that of the model the owner chooses; the tests use a
  stand-in that counts words of a few concepts in either language.
