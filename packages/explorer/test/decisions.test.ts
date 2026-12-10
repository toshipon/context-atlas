import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  contextFor,
  createLookup,
  elementsOf,
  h,
  pageView,
  parseRoute,
  hrefOf,
  textOf,
  type ExplorerData,
} from '../src/index.ts';

/**
 * The decision log (ADR 0187): newest first by the date the front matter gave, a filter by tag,
 * and a decision another supersedes said to be replaced, with a link to the one that is the rule
 * now. A context that holds a replaced decision says so, with the rule that travels with it.
 */
const golden = JSON.parse(
  readFileSync(fileURLToPath(new URL('./golden/aws-built.data.json', import.meta.url)), 'utf8'),
) as ExplorerData;

const OLD = 'decision:adr-0003';
const asserted = {
  confidence: 1,
  assertedBy: { kind: 'extractor', id: 'decision-records' },
  createdAt: '2026-11-27T00:00:00Z',
  updatedAt: '2026-11-27T00:00:00Z',
} as const;
const decisions = golden.index.entities.filter((entity) => entity.type === 'decision');
const NEW = decisions.find((entity) => entity.id !== OLD)?.id ?? '';
const evidenceOf = (id: string): string =>
  decisions.find((entity) => entity.id === id)?.evidenceIds[0] ?? '';
const claim = (id: string, subject: string, statement: string) => ({
  id,
  subjectIds: [subject],
  statement,
  status: 'confirmed_fact' as const,
  evidenceIds: [evidenceOf(subject)],
  ...asserted,
});

const data: ExplorerData = {
  ...golden,
  index: {
    ...golden.index,
    relationships: [
      ...golden.index.relationships,
      {
        id: 'rel:test/supersedes',
        type: 'supersedes',
        from: NEW,
        to: OLD,
        status: 'confirmed_fact',
        evidenceIds: [evidenceOf(NEW)],
        ...asserted,
      },
    ],
    claims: [
      ...golden.index.claims,
      claim(`claim:${OLD}/date`, OLD, 'Recorded date: 2026-01-05.'),
      claim(`claim:${OLD}/tags`, OLD, 'Tags: storage, backups.'),
      claim(`claim:${NEW}/date`, NEW, 'Recorded date: 2026-02-01.'),
      claim(`claim:${NEW}/tags`, NEW, 'Tags: storage.'),
    ],
  },
};

function articles(view: ReturnType<typeof pageView>) {
  return elementsOf(view).filter((element) => element.tag === 'article');
}

describe('the decision log', () => {
  it('lists the decisions newest first, a replaced one with the rule now', () => {
    const lookup = createLookup(data, 'en');
    const listed = articles(pageView(lookup, parseRoute('#/decisions')));
    expect(listed.map((article) => article.attrs['data-decision'])).toEqual([NEW, OLD]);
    const old = listed[1];
    if (old === undefined) throw new Error('two decisions');
    expect(textOf(old)).toContain('2026-01-05');
    expect(textOf(old)).toContain('storage, backups');
    expect(textOf(old)).toContain('Replaced: the rule now is');
    expect(
      elementsOf(old).some(
        (element) =>
          element.tag === 'a' && element.attrs.href === hrefOf({ page: 'entity', id: NEW }),
      ),
    ).toBe(true);
  });

  it('says it in Japanese', () => {
    const lookup = createLookup(data, 'ja');
    const listed = articles(pageView(lookup, parseRoute('#/decisions')));
    expect(textOf(listed[1] ?? h('p', {}))).toContain('置き換え済み：今の決定は');
  });

  it('is filtered by a tag', () => {
    const route = parseRoute('#/decisions/tag/backups');
    expect(route).toEqual({ page: 'decisions', from: 0, tag: 'backups' });
    expect(hrefOf(route)).toBe('#/decisions/tag/backups/0');
    const lookup = createLookup(data, 'en');
    const view = pageView(lookup, route);
    expect(articles(view).map((article) => article.attrs['data-decision'])).toEqual([OLD]);
    // Every tag is a link, and so is the whole log.
    const hrefs = elementsOf(view).map((element) => element.attrs.href);
    expect(hrefs).toContain('#/decisions/tag/storage/0');
    expect(hrefs).toContain('#/decisions/0');
  });
});

describe('a context that holds a replaced decision', () => {
  it('names what replaced it and carries the rule for it', () => {
    const lookup = createLookup(data, 'en');
    const context = contextFor(lookup, { question: 'backups', seedIds: [OLD] });
    expect(context?.replaced?.map((one) => [one.id, one.current])).toEqual([[OLD, NEW]]);
    expect(context?.answeringRules.at(-1)).toContain('A decision listed in replaced');
    const plain = contextFor(createLookup(golden, 'en'), { question: 'backups', seedIds: [OLD] });
    expect(plain?.replaced).toBeUndefined();
  });
});
