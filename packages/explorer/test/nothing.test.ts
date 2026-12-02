import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { createLookup, elementsOf, pageView, textOf, type ExplorerData } from '../src/index.ts';

/**
 * No page of nothing (ADR 0077, decision 7), on the data documents of indexes the command line
 * built: a page of environments and operations that cites no file, of one environment and no part
 * of operations, is not in the wiki; the trail of a Deep Dive names the top folder in words.
 */
const load = (name: string): ExplorerData =>
  JSON.parse(
    readFileSync(fileURLToPath(new URL(`./golden/${name}.data.json`, import.meta.url)), 'utf8'),
  ) as ExplorerData;

describe('the pages of the wiki', () => {
  // A page that would hold one link is left out by the plan (internal/wiki,
  // TestNoPageOfOperationsThatWouldHoldOneLink). Since the sections of documents are recorded by
  // default (ADR 0095), the AWS fixture has one: what its decision record says of backups.
  it('number the pages without a hole, and list only those there are', () => {
    const built = load('aws-built');
    const pages = built.wiki?.pages ?? [];
    const operations = pages.find((page) => page.kind === 'operations');
    expect(operations?.evidence).toContain('ev:docs/adr/0003-rds-backup-retention.md#L10-12');
    const top = pages.filter((page) => page.parent === undefined);
    expect(top.map((page) => page.number)).toEqual(top.map((_, n) => String(n + 1)));
    const nav = textOf(pageView(createLookup(built), { page: 'wiki', id: 'overview' }));
    expect(nav).toContain('Environments and operations');
  });

  it('keep it where there is something to say', () => {
    for (const name of ['workspace', 'bigpicture', 'multienv']) {
      const kinds = (load(name).wiki?.pages ?? []).map((page) => page.kind);
      expect(kinds, name).toContain('operations');
    }
  });
});

describe('the trail of a Deep Dive', () => {
  it('names the top folder in words, not by its name "."', () => {
    const built = load('aws-built');
    for (const language of ['en', 'ja'] as const) {
      const tree = pageView(createLookup(built, language), {
        page: 'entity',
        id: 'file:docs/runbook.md',
      });
      const crumbs = elementsOf(tree).find((element) => element.attrs['class'] === 'crumbs');
      if (crumbs === undefined) throw new Error('no trail');
      const items = elementsOf(crumbs)
        .filter((element) => element.tag === 'li')
        .map((element) => textOf(element).trim());
      expect(items).not.toContain('.');
      expect(items.join(' / ')).toContain(language === 'en' ? 'Top folder' : '最上位のフォルダ');
      expect(items.join(' / ')).toContain('docs');
      // Nor anywhere else on the page.
      const refs = elementsOf(tree).filter((element) => element.attrs['data-ref'] === 'dir:.');
      expect(refs.length).toBeGreaterThan(0);
      expect(refs.map((element) => textOf(element).trim())).not.toContain('.');
    }
  });
});
