import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  pageView,
  textOf,
  wordsOf,
  type ExplorerData,
} from '../src/index.ts';
import type { ProjectCardsJson, ProjectsJson } from '../src/data.ts';
import { keptCards, sinceSeen } from '../src/seen.ts';
import { seenView } from '../src/views/projects.ts';
import { chatView } from '../src/views/chat.ts';
import { NO_THREADS } from '../src/threads.ts';

/**
 * The projects of one server (ADR 0083): the switch in the bar of a page served among several,
 * and what changed since this browser last showed the project.
 */
const data = JSON.parse(
  readFileSync(fileURLToPath(new URL('./golden/aws-built.data.json', import.meta.url)), 'utf8'),
) as ExplorerData;

const cards: ProjectCardsJson = {
  decisions: 2,
  proposals: 2,
  conflicts: 2,
  unknowns: 10,
  fillable: 0,
  changed: 177,
  indexedAt: '2026-11-29T00:00:00.000Z',
  mode: 'full',
};
const projects: ProjectsJson = {
  current: 'beta',
  base: '/p/beta',
  list: [
    { name: 'alpha', href: '../alpha/' },
    { name: 'beta', href: '../beta/' },
  ],
  cards,
};
const served: ExplorerData = { ...data, projects };

describe('the switch of projects', () => {
  it('lists every project by name in the bar, the one shown marked', () => {
    const tree = pageView(createLookup(served, 'en'), { page: 'overview' });
    const nav = elementsOf(tree).find((element) => element.attrs['data-projects'] !== undefined);
    expect(nav).toBeDefined();
    const links = (nav === undefined ? [] : elementsOf(nav)).filter(
      (element) => element.tag === 'a',
    );
    expect(
      links.map((link) => [textOf(link), link.attrs['href'], link.attrs['aria-current']]),
    ).toEqual([
      ['alpha', '../alpha/', undefined],
      ['beta', '../beta/', 'page'],
    ]);
  });

  it('shows a project by the name it was given, and goes under its ID (ADR 0083, decision 11)', () => {
    const named: ExplorerData = {
      ...served,
      projects: {
        ...projects,
        list: [
          { name: 'alpha', href: '../alpha/', title: '勤怠' },
          { name: 'beta', href: '../beta/' },
        ],
      },
    };
    const links = elementsOf(pageView(createLookup(named, 'ja'), { page: 'overview' })).filter(
      (element) => element.attrs['class'] === 'projects__link',
    );
    expect(links.map((link) => [textOf(link), link.attrs['href']])).toEqual([
      ['勤怠', '../alpha/'],
      ['beta', '../beta/'],
    ]);
  });

  // A project registered without a name was shown by its ID ("alpha-multi"), though its documents
  // name it (the interviews of 2026-12-03); then two projects registered without a name were both
  // "Orders service (synthetic)", the name their READMEs give (the eighth interviews). A link says
  // the name a project was registered under, else its ID; the name its documents give is its title.
  it('shows a project registered without a name by its ID, the name of its documents its title', () => {
    const described: ExplorerData = {
      ...served,
      projects: {
        ...projects,
        list: [
          { name: 'alpha', href: '../alpha/', described: 'Orders service (synthetic)' },
          { name: 'gamma', href: '../gamma/', described: 'Orders service (synthetic)' },
          { name: 'beta', href: '../beta/', title: '勤怠', described: 'Attendance' },
        ],
      },
    };
    const tree = pageView(createLookup(described, 'ja'), { page: 'overview' });
    const links = elementsOf(tree).filter((element) => element.attrs['class'] === 'projects__link');
    expect(links.map((link) => [textOf(link), link.attrs['title']])).toEqual([
      ['alpha', 'Orders service (synthetic)'],
      ['gamma', 'Orders service (synthetic)'],
      ['勤怠', 'Attendance'],
    ]);
  });

  it('is not there in a page of one project', () => {
    const tree = pageView(createLookup(data, 'en'), { page: 'overview' });
    expect(elementsOf(tree).some((element) => element.attrs['data-projects'] !== undefined)).toBe(
      false,
    );
  });
});

describe('the name in the bar', () => {
  // The bar said "Context Atlas", a project cut short and the name of the project served, side by
  // side (the interviews of 2026-11-30). It says the name of the project once, whole.
  const named: ExplorerData = {
    ...served,
    projects: {
      ...projects,
      list: [
        { name: 'alpha', href: '../alpha/' },
        { name: 'beta', href: '../beta/', title: 'Alpha 基盤' },
      ],
    },
  };
  const nameIn = (tree: ReturnType<typeof pageView>) =>
    elementsOf(tree)
      .filter((element) => element.attrs['data-project-name'] !== undefined)
      .map((element) => [textOf(element), element.attrs['title']]);

  it('is the name the served project was given', () => {
    expect(nameIn(pageView(createLookup(named, 'ja'), { page: 'overview' }))).toEqual([
      ['Alpha 基盤', 'Alpha 基盤'],
    ]);
  });

  it('is the name of the project the documents describe in a page of one project', () => {
    const tree = pageView(createLookup(data, 'ja'), { page: 'wiki', id: 'overview' });
    expect(nameIn(tree)).toEqual([['Orders service (synthetic)', 'Orders service (synthetic)']]);
    expect(elementsOf(tree).some((element) => element.attrs['class'] === 'bar__project')).toBe(
      false,
    );
  });
});

describe('the name of the map of the wiki', () => {
  // The bar said the name the project was registered under and the card of the map the name of
  // its README ("Orders service (synthetic)"), as though they were two projects (the interviews
  // of 2026-12-03): the card is headed by the name of the bar, and the README's stands under it.
  const legend = (tree: ReturnType<typeof pageView>) =>
    elementsOf(tree)
      .filter((element) => /^atlas-legend__(name|subname)$/.test(String(element.attrs['class'])))
      .map((element) => [element.attrs['class'], textOf(element)]);

  it('is the name the project was registered under, the name of its documents under it', () => {
    const named: ExplorerData = {
      ...served,
      projects: {
        ...projects,
        list: [
          { name: 'alpha', href: '../alpha/' },
          { name: 'beta', href: '../beta/', title: '受注基盤' },
        ],
      },
    };
    expect(legend(pageView(createLookup(named, 'ja'), { page: 'wiki', id: 'overview' }))).toEqual([
      ['atlas-legend__name', '受注基盤'],
      ['atlas-legend__subname', 'Orders service (synthetic)'],
    ]);
  });

  it('is the name of the documents alone when the bar says it too', () => {
    expect(legend(pageView(createLookup(data, 'ja'), { page: 'wiki', id: 'overview' }))).toEqual([
      ['atlas-legend__name', 'Orders service (synthetic)'],
    ]);
  });

  it('is the name of the documents when the project was registered without a name', () => {
    expect(legend(pageView(createLookup(served, 'ja'), { page: 'wiki', id: 'overview' }))).toEqual([
      ['atlas-legend__name', 'Orders service (synthetic)'],
    ]);
  });
});

describe('what changed since it was last shown', () => {
  it('is the first look when nothing was kept, or what was kept cannot be read', () => {
    expect(sinceSeen(null, cards)).toEqual({ kind: 'first' });
    expect(sinceSeen('not JSON', cards)).toEqual({ kind: 'first' });
    expect(sinceSeen('{"decisions":"two"}', cards)).toEqual({ kind: 'first' });
  });

  it('is nothing when the counts and the run are the same', () => {
    expect(sinceSeen(keptCards(cards), cards)).toEqual({ kind: 'same' });
  });

  it('is each count that moved, and whether the index was written again', () => {
    const before = { ...cards, proposals: 1, conflicts: 3, indexedAt: '2026-11-20T00:00:00.000Z' };
    expect(sinceSeen(keptCards(before), cards)).toEqual({
      kind: 'changed',
      indexedAgain: true,
      counts: [
        { name: 'proposals', before: 1, after: 2 },
        { name: 'conflicts', before: 3, after: 2 },
      ],
    });
  });

  it('is said in the words of the page', () => {
    const change = sinceSeen(keptCards({ ...cards, proposals: 1 }), cards);
    const english = textOf(seenView(wordsOf('en'), 'beta', change));
    expect(english).toContain('beta');
    expect(english).toContain('proposals not decided: 1 → 2');
    const japanese = textOf(seenView(wordsOf('ja'), 'beta', change));
    expect(japanese).toContain('未決の提案：1 → 2');
    // Each count is a link to where its records are listed (Y4).
    const links = elementsOf(seenView(wordsOf('ja'), 'beta', change)).filter((e) => e.tag === 'a');
    expect(links.map((e) => e.attrs['href'])).toEqual(['#/audit/proposals']);
    expect(textOf(seenView(wordsOf('en'), 'beta', { kind: 'first' }))).toContain('first time');
    expect(textOf(seenView(wordsOf('ja'), 'beta', { kind: 'same' }))).toContain(
      '変わったことはありません',
    );
  });
});

describe('a project whose questions are off', () => {
  it('has a panel that says why and how to allow them, and no field', () => {
    const off: ExplorerData = {
      ...served,
      chat: { key: 'k'.repeat(64) },
      projects: { ...projects, questionsOff: 'no_source_opted_in' },
    };
    for (const language of ['en', 'ja'] as const) {
      const panel = chatView(createLookup(off, language), NO_THREADS);
      expect(panel.attrs['data-chat']).toBe('off');
      expect(elementsOf(panel).some((element) => element.tag === 'textarea')).toBe(false);
      expect(textOf(panel)).toContain('agentExtraction');
      expect(textOf(panel)).toContain('atlas serve --projects');
    }
    // Its model is off this machine, and the server was not allowed the network (ADR 0083,
    // decision 10): the panel says so and how to allow it.
    const network: ExplorerData = {
      ...off,
      projects: { ...projects, questionsOff: 'network_not_allowed' },
    };
    for (const language of ['en', 'ja'] as const) {
      const panel = chatView(createLookup(network, language), NO_THREADS);
      expect(panel.attrs['data-chat']).toBe('off');
      expect(elementsOf(panel).some((element) => element.tag === 'textarea')).toBe(false);
      expect(textOf(panel)).toContain('--allow-network');
      expect(textOf(panel)).not.toContain('agentExtraction');
    }
    const served2 = chatView(createLookup({ ...off, projects }, 'en'), NO_THREADS);
    expect(served2.attrs['data-chat']).toBe('served');
  });
});
