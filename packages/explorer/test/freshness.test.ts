import { beforeAll, describe, expect, it } from 'vitest';
import { createLookup, textOf, type ExplorerData } from '../src/index.ts';
import { readServerEvent } from '../src/live.ts';
import { freshnessView, liveView, shownTime } from '../src/views/freshness.ts';
import { pageView } from '../src/views/page.ts';
import { wordsOf } from '../src/i18n/index.ts';
import { loadData } from './golden.ts';

/** How fresh an invented project is: a working tree read at a commit, and a tracker. */
const freshness = {
  indexedAt: '2026-11-29T09:30:12Z',
  sources: [
    { id: 'src:repo', remote: false, revision: '0123456789abcdef0123', dirty: true as const },
    { id: 'src:tickets', remote: true, capturedAt: '2026-11-27T12:00:00Z' },
  ],
  changes: { listed: 12, unchanged: 9, changed: 2, added: 1, removed: 0, notAsked: 4 },
};

describe('how fresh a page is (ADR 0073)', () => {
  let data: ExplorerData;
  beforeAll(async () => {
    data = { ...(await loadData('aws')), freshness };
  });

  it('says when the index was written and what each source was read at', () => {
    const view = freshnessView(createLookup(data, 'en'));
    if (view === false) throw new Error('nothing said');
    const text = textOf(view);
    expect(text).toContain('Index written 2026-11-29 09:30 UTC.');
    expect(text).toContain('src:repo read at 0123456789ab, with changes not committed');
    expect(text).toContain('src:tickets as fetched 2026-11-27 12:00 UTC.');
  });

  it('says how many documents changed, and on a file what brings it up to date', () => {
    const file = freshnessView(createLookup(data, 'en'));
    if (file === false) throw new Error('nothing said');
    expect(textOf(file)).toContain('3 documents have changed since the index was written');
    expect(textOf(file)).toContain('atlas index && atlas explore');
    const served = freshnessView(createLookup({ ...data, chat: { key: 'k'.repeat(64) } }, 'ja'));
    if (served === false) throw new Error('nothing said');
    expect(textOf(served)).toContain(
      'インデックスの作成後に 3 件の文書が変わりました。このページの内容は古い可能性があります。サーバーが',
    );
    expect(textOf(served)).toContain('サーバーが変更を見つけると');
    expect(textOf(served)).not.toContain('atlas index');
  });

  it('has no band when nothing changed, and nothing at all in a document written before', async () => {
    const still = freshnessView(
      createLookup(
        {
          ...data,
          freshness: { ...freshness, changes: { ...freshness.changes, changed: 0, added: 0 } },
        },
        'en',
      ),
    );
    if (still === false) throw new Error('nothing said');
    expect(textOf(still)).not.toContain('changed since');
    expect(freshnessView(createLookup(await loadData('aws'), 'en'))).toBe(false);
  });

  it('says when a remote source was last read, and which are out of date (ADR 0078)', () => {
    const synced = {
      ...freshness,
      staleDays: 7,
      sources: [
        { id: 'src:repo', remote: false, revision: '0123456789abcdef0123' },
        {
          id: 'src:tickets',
          remote: true,
          capturedAt: '2026-11-27T12:00:00Z',
          fetchedAt: '2026-11-28T06:00:00Z',
        },
        { id: 'src:minutes', remote: true, stale: true as const },
      ],
    };
    const english = freshnessView(createLookup({ ...data, freshness: synced }, 'en'));
    if (english === false) throw new Error('nothing said');
    expect(textOf(english)).toContain('src:tickets as fetched 2026-11-28 06:00 UTC.');
    expect(textOf(english)).toContain(
      '1 remote source was not read for more than 7 days, or never: src:minutes This command takes in what changed: atlas sync --allow-network',
    );
    const japanese = freshnessView(createLookup({ ...data, freshness: synced }, 'ja'));
    if (japanese === false) throw new Error('nothing said');
    expect(textOf(japanese)).toContain(
      '7 日より長く（またはまだ一度も）取得していないリモートのソースが 1 件あります： src:minutes次のコマンドで変わった分を取り込めます。 atlas sync --allow-network',
    );
    const fresh = freshnessView(
      createLookup(
        { ...data, freshness: { ...synced, sources: synced.sources.slice(0, 2) } },
        'en',
      ),
    );
    if (fresh === false) throw new Error('nothing said');
    expect(textOf(fresh)).not.toContain('atlas sync');
  });

  it('is under the bar of every page', () => {
    const page = pageView(createLookup(data, 'en'), { page: 'overview' });
    expect(textOf(page)).toContain('Index written 2026-11-29 09:30 UTC.');
  });

  it('reads what the server says and nothing else', () => {
    expect(readServerEvent({ type: 'updated', generatedAt: 'x' })).toEqual({ kind: 'updated' });
    expect(
      readServerEvent({ type: 'status', state: 'indexing', changes: { changed: 2, added: 1 } }),
    ).toEqual({ kind: 'status', live: { state: 'indexing', changed: 3, remote: false } });
    expect(readServerEvent({ type: 'status', state: 'failed', code: '<b>' })).toEqual({
      kind: 'status',
      live: { state: 'failed', code: 'failed' },
    });
    for (const value of [null, [], 'updated', { type: 'status', state: 'other' }, { type: 'x' }]) {
      expect(readServerEvent(value)).toBeUndefined();
    }
  });

  it('says what the server is doing, in either language, and nothing while it watches', () => {
    expect(liveView(wordsOf('en'), { state: 'watching' })).toBe(false);
    const indexing = liveView(wordsOf('en'), { state: 'indexing', changed: 1, remote: false });
    if (indexing === false) throw new Error('nothing said');
    expect(textOf(indexing)).toContain('Indexing 1 document that changed.');
    const failed = liveView(wordsOf('ja'), { state: 'failed', code: 'index_failed' });
    if (failed === false) throw new Error('nothing said');
    expect(textOf(failed)).toBe('最後の更新に失敗しました（index_failed）。ページは前のままです。');
  });

  it('shows a time to the minute, and one it cannot read as it is', () => {
    expect(shownTime(wordsOf('en'), '2026-11-29T09:30:12.5Z')).toBe('2026-11-29 09:30 UTC');
    expect(shownTime(wordsOf('ja'), '2026-11-29T09:30:12Z')).toBe('2026-11-29 09:30（協定世界時）');
    expect(shownTime(wordsOf('en'), 'yesterday')).toBe('yesterday');
  });
});
