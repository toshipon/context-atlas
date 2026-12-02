# Index and update

A user points `atlas` at a project, builds an index of typed records with status and evidence,
asks what it holds, changes a source and brings the index up to date; the update must write what
a full rebuild writes, and what could not be read must say so instead of disappearing.

## Sub-features

- `init` writes `.atlas/config.json` (filesystem or git adapter, `--ignore-fixtures`).
- `index` builds `.atlas/atlas-index.json` and `.atlas/atlas-state.jsonl`; later runs update.
- `status` counts records and gaps; `--changes` names changed documents and the records on them; `--verify` reads every cited line again.
- `search`, `inspect`, `context`, `impact`: the read path, text or `--json`.
- `doctor` checks configuration, sources, privacy of the index, secrets.
- failure cases: unreadable file, deleted file, unindexed change, remote source without `--allow-network`.

## How to get to it (user POV)

- `atlas init --dir <project>` then `atlas index --dir <project>`.
- `atlas status [--changes|--verify] --dir <project>`.
- `atlas search|inspect|context|impact ... --dir <project> [--json]`.

## Driving it with scripts/

Preconditions:

- A run from `launch.sh`.

- **MVP journey.** `scripts/journey-aws.sh`. `journey-aws.txt` shows `Indexed 9 of 9 documents`, the property `config:infra/aws_db_instance.orders/backup_retention_period` as `confirmed_fact` at `infra/main.tf:22`, `status --changes` naming `infra/variables.tf` with `2 stale`, the update reading 1 document, and `identical once the time of each run (*At fields) is removed: True`.
- **Failure cases.** `scripts/journey-failures.sh`. `journey-failures.txt` shows `Skipped: permission_denied 1` with 7 evidence `inaccessible`; `Evidence verified: 52 of 54 (0 stale, 2 inaccessible)` after the deletion; `1 stale` after an unindexed change; `Skipped: network_not_authorized 1` with exit 0 for the GitHub source.
- **Numbers on the pipeline's index.** `python3 scripts/measure-live.py "$VERIFY_RUN/bin/atlas" "$P" examples/synthetic-aws-project 10` on a fresh copy.
- **Own repository.** `scripts/self.sh`.

## Gotchas

- `project.sh` dates every file 2026-01-01 so that the first update does not read everything again (a file counts as unchanged by size and mtime).
- A byte comparison of an update with a full rebuild fails on the `*At` fields by design; compare without them, or use the repository's tests, which fix the clock.
- `atlas init` without `--ignore-fixtures` indexes `examples/` too when run on this repository.
- The fixture's ground truth has components, issues, a risk, a conflict and `decided_by`/`satisfies` edges that the pipeline does not produce from `source/`; do not expect them in a project indexed by `project.sh`. Use `--ground-truth` to see the explorer with them.
- A GitHub/Jira/Confluence/Drive source with `--allow-network` reaches the real service: do not do it from this skill.
