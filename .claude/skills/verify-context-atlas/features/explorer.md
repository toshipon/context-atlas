# Explorer

One HTML file per project, opened from disk, that loads nothing from the network: an Overview
(what the system is, how it is built, the decisions, the gaps, the structure diagram), a page
for every entity with its Deep Dive, search, the Context Bridge that turns a question into a
prompt to copy, a wiki, and a switch between English and Japanese.

## Sub-features

- `overview`: statements each with a status badge and a locator or the mark that nothing is recorded.
- `navigate`: from the Overview to a configuration property by links.
- `search`: the same hits as `atlas search`.
- `deep-dive`: the entity, its connections, what is said around it, its gaps, where the view was cut.
- `bridge`: a prompt with the question, the data fenced between `<<<ATLAS-DATA` and `ATLAS-DATA>>>`, retrieval commands; copied to the clipboard.
- `wiki`: numbered pages, the C4 context and container drawings (`#/wiki/overview`, `#/wiki/architecture`).
- `lang`: `?lang=ja` or the switch in the bar.
- `no-network`: the page requests only its own file.

## How to get to it (user POV)

- `atlas explore --dir <project>` and open `.atlas/explorer.html`.
- `atlas export --out <file>` for one file to share; `--format wiki|drawio|feature-map` for the others.

## Driving it with explorer.mjs

Preconditions:

- A project of the run with `atlas explore` run on it (`journey-aws.sh` does).

- **Pipeline index.** `node scripts/explorer.mjs file "$P" aws-file`. Overview: 0 statements without status or locator; the property reached in 1 interaction (the Overview links it directly); search hit first; Context Bridge fenced and copied; 1 request (`file://.../explorer.html`). The Deep Dive step FAILS: on the pipeline's index the property's Deep Dive names no decision and no requirement, has 0 gaps and nothing disputed.
- **Ground-truth index.** `G=$(scripts/project.sh synthetic-aws-project --ground-truth | tail -1); "$VERIFY_RUN/bin/atlas" explore --dir "$G"; node scripts/explorer.mjs file "$G" aws-groundtruth`. The Deep Dive reaches `decision:adr-0003` and `requirement:REQ-001`, shows 1 disputed claim and 5 gaps.
- **Wiki and Japanese.** Big-picture copy with `configs/big-picture.json`, `atlas summarize --provider fake --lang ja`, `atlas explore`, then `node scripts/explorer.mjs shots "$P" bigpicture '?lang=ja#/wiki/overview' '?lang=ja#/wiki/architecture' '?lang=ja#/wiki/features' '#/wiki/architecture'`.

## Gotchas

- The M3 step follows `data-ref` links toward the entity; on a pipeline index there is no `project:`/`component:` record, so the path is not project -> component -> resource -> property.
- Text written by `--provider fake` is marked as inference and is not a model's work; screenshots of it do not show answer quality.
- `pnpm e2e` uses the ground-truth index; a green e2e says nothing about what the pipeline produced.
