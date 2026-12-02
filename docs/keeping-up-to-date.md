# Keeping the explorer up to date

The explorer is as new as the index it was written from (ADR 0073). Every page says, under the
bar, when its index was written and what each source was read at, and when documents changed
since, a band says how many. There are four ways to keep it new.

## `atlas sync`: the remote sources, on a schedule

```sh
atlas sync --allow-network                 # what changed since the last run, indexed; the page written
atlas sync --allow-network --json          # the same, as one JSON document
atlas sync --allow-network --full          # every source listed whole, every document worked through
atlas sync --allow-network --summarize --provider command   # and the explanations whose evidence changed
```

One run asks each remote source (GitHub, Jira, Confluence, Google Drive) only for what changed
since its last listing (ADR 0078): the changes of a drive since a page token, the pages of a
space whose version changed or that a search by `lastmodified` finds, the issues a search by
`updated` finds, the issues, pull requests and comments of a repository `since` a time. It lists
the local sources as `atlas index` does, indexes what changed, and writes
`.atlas/explorer.html`. When nothing changed, a source costs a request or two and no document is
read. Once a week (`"sync": {"reconcileDays": 7}` in `.atlas/config.json`) each source is listed
whole, which finds what was deleted and what may no longer be seen; such a document is kept, its
evidence marked inaccessible, until `atlas sync --full`.

It prints what it took in from each source, the records that changed, the conflicts that are new
and what failed, and exits with 0 when it did everything, 1 when it did not, 2 for a wrong
command line. A source that cannot be read leaves the index, the page and what was remembered as
they were. A run takes `.atlas/sync.lock`: a second run while one holds it ends with
`sync_running` and does nothing. It needs `--allow-network`, and is refused when
`ATLAS_OFFLINE=1`.

Explanations written by a model are not written again unless `--summarize` is given, and then
only those whose evidence changed (`atlas summarize --stale`). Without it, the output says how
many are out of date.

Tokens come from the environment, or from the keychain of the system under the name of their
variable (`docs/security.md`). Give tokens that may only read.

`atlas status` and `atlas doctor` say when each remote source was last read to the end, and that
it is out of date after `"sync": {"staleDays": 7}`; the page says so under the bar.

The schedule is yours. Some ways to run it:

**cron** (every hour on weekdays; `crontab -e`). cron starts with an empty environment, so the
tokens come from the keychain or from a file of the user the job runs as:

```cron
0 * * * 1-5  cd /path/to/project && /usr/local/bin/atlas sync --allow-network >> .atlas/sync.log 2>&1
```

**A terminal that stays open** (a pane of cmux, tmux or any terminal): a loop of the shell. It runs
with the environment of that shell.

```sh
while true; do atlas sync --allow-network --dir /path/to/project; sleep 3600; done
```

**An automation of Orca**, which starts an agent on a schedule in a workspace of the project:

```sh
orca automations create --name atlas-sync --trigger weekdays --time 08:00 \
  --provider claude --workspace <selector> \
  --prompt "Run atlas sync --allow-network --json in this workspace and report what it took in, the new conflicts and any source that failed."
```

**CI**: the job below, with `atlas sync --allow-network` in place of `atlas index`, and the tokens
of the remote sources as secrets of the repository (`ATLAS_JIRA_TOKEN` and the others of
`docs/security.md`). The runner keeps nothing between runs unless `.atlas/` is cached, so without
a cache every run lists whole.

## `atlas serve`: the page follows the sources

```sh
atlas serve --allow-network            # claude -p answers questions; local sources are watched
atlas serve --provider fake            # the same, with the fake model of the tests
atlas serve --watch 10s                # look every ten seconds instead of two
atlas serve --watch 0                  # do not look: the page stays as it was built
atlas serve --allow-network --refresh 1h   # also ask the remote sources again every hour
```

The server lists the local sources (a directory, a Git working tree) every two seconds. When a
document changed and nothing has moved for one more look, it runs `atlas index` (an update) and
builds the page again, and every open page draws itself again with the new records, where the
reader is. A file whose time changed and whose text did not runs nothing. While it indexes, and
when a run fails, a band at the top of the page says so; the page stays as it was until a run
succeeds.

A remote source (GitHub, Jira, Confluence, Google Drive) is asked again only with `--refresh`,
which needs `--allow-network`; it is asked as `atlas sync` asks it, for what changed since, and
under the same lock, so the server and a scheduled `atlas sync` never run at once. A run started
by a local change does not ask it: what the last run made of it stays, its evidence marked stale,
and the page says it is as it was fetched then.

Explanations written by a model (`atlas summarize`) are never written again by the server. One
whose evidence changed is marked, with the command that writes it again.

## Hooks of Git: the file follows the branch

```sh
atlas hooks install
```

writes `post-merge` and `post-checkout` into the hooks of the repository. After a merge or a
checkout of a branch, each runs, in the background and only when `atlas` is on the path:

```sh
atlas index --dir '<project>' && atlas explore --dir '<project>'
```

A hook that is already there and was not written by atlas is left alone; add the line above to it
by hand. Delete the file to stop it.

## A scheduled run in CI

A job of the project's repository that indexes on a schedule and keeps the explorer as an artifact
of the run. The example is for GitHub Actions. atlas is not published: the job takes a binary the
team built from this repository (`go build -trimpath -o atlas ./cmd/atlas`) and keeps where its
runners can read it, here `tools/atlas`. A remote source takes its token from the environment, as
it does on a machine (`docs/security.md`).

```yaml
name: explorer
on:
  schedule:
    - cron: '0 6 * * 1-5'
  workflow_dispatch: {}
jobs:
  explorer:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
      - run: tools/atlas index && tools/atlas export --out explorer.html
      - uses: actions/upload-artifact@v4
        with:
          name: explorer
          path: explorer.html
          retention-days: 7
```

`atlas export` writes a file with no link to the machine it was written on; it still holds names,
descriptions and short pieces of the sources, so keep the artifact where the project is kept.
Add `--allow-network` to `atlas index` only for a job that may read the remote sources.
