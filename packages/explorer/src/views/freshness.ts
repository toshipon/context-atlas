import type { Words } from '../i18n/index.ts';
import { changedDocuments, type LiveState } from '../live.ts';
import type { Lookup } from '../lookup.ts';
import { h, type VElement } from '../vnode.ts';

/**
 * How fresh the page is (ADR 0073): under the bar, when the index was written and what each
 * source was read at; when documents changed since, a band that says how many and what brings
 * the page up to date. What the server is doing at the moment is drawn apart (`liveView`), so
 * that the page need not be drawn again for it.
 */

/** The commands that bring a page that is a file up to date, as a reader types them. */
const UPDATE_COMMANDS = 'atlas index && atlas explore';

/** The command that takes in what changed at the remote sources (ADR 0078). */
const SYNC_COMMAND = 'atlas sync --allow-network';

/** The length of a revision as it is shown: enough to find the commit. */
const SHOWN_REVISION = 12;

/** An ISO 8601 time as a reader reads it: to the minute, in UTC, in the words of the page. */
export function shownTime(words: Words, at: string): string {
  const match = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})(?::\d{2}(?:\.\d+)?)?Z$/.exec(at);
  const [, day, minute] = match ?? [];
  return day !== undefined && minute !== undefined ? words.freshness.time(day, minute) : at;
}

export function freshnessView(lookup: Lookup): VElement | false {
  const { data, words } = lookup;
  const freshness = data.freshness;
  if (freshness === undefined) return false;
  const said = words.freshness;
  const parts: (VElement | string)[] = [];
  if (freshness.indexedAt !== undefined) {
    parts.push(h('span', {}, said.indexed(shownTime(words, freshness.indexedAt))));
  }
  for (const source of freshness.sources) {
    // When it was last read to the end, else the latest time any of its evidence was read.
    const fetched = source.fetchedAt ?? source.capturedAt;
    if (source.remote && fetched !== undefined) {
      parts.push(
        h(
          'span',
          { 'data-source': source.id, 'data-remote': 'true' },
          h('code', {}, source.id),
          ' ',
          said.fetched(shownTime(words, fetched)),
        ),
      );
    } else if (source.revision !== undefined) {
      parts.push(
        h(
          'span',
          { 'data-source': source.id },
          h('code', {}, source.id),
          ' ',
          said.revision,
          ' ',
          h('code', { title: source.revision }, source.revision.slice(0, SHOWN_REVISION)),
          source.dirty === true && said.dirty,
        ),
      );
    }
  }
  const changed = changedDocuments(freshness.changes);
  const outOfDate = freshness.sources.filter((source) => source.remote && source.stale === true);
  return h(
    'div',
    { class: 'freshness', 'aria-label': said.label, 'data-region': 'freshness' },
    parts.length > 0 && h('p', { class: 'freshness__line' }, parts),
    changed > 0 &&
      h(
        'p',
        { class: 'freshness__band', 'data-changed': String(changed) },
        said.changed(changed),
        said.between,
        data.chat === undefined
          ? [said.byHand, ' ', h('code', {}, UPDATE_COMMANDS)]
          : said.byServer,
      ),
    outOfDate.length > 0 &&
      h(
        'p',
        {
          class: 'freshness__band',
          'data-out-of-date': outOfDate.map((source) => source.id).join(' '),
        },
        said.outOfDate(outOfDate.length, freshness.staleDays ?? 0),
        ' ',
        outOfDate.map((source, position) => [
          position > 0 && said.listSeparator,
          h('code', {}, source.id),
        ]),
        said.between,
        said.bySync,
        ' ',
        h('code', {}, SYNC_COMMAND),
      ),
  );
}

/** What the server is doing, when there is something to say: nothing while it only watches. */
export function liveView(words: Words, live: LiveState): VElement | false {
  const said = words.freshness;
  let text: string;
  switch (live.state) {
    case 'watching':
    case 'off':
      return false;
    case 'indexing':
      text = live.remote ? said.indexingRemote : said.indexing(live.changed);
      break;
    case 'failed':
      text = said.failed(live.code);
      break;
    case 'unreachable':
      text = said.unreachable;
      break;
  }
  return h('p', { class: 'freshness__band freshness__band--live', 'data-live': live.state }, text);
}
