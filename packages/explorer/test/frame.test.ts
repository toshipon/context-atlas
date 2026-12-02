import { beforeAll, describe, expect, it } from 'vitest';
import {
  CLAIM_STATUSES,
  createLookup,
  elementsOf,
  hrefOf,
  pageView,
  textOf,
  type ExplorerData,
  type Lookup,
  type Route,
  type VElement,
  type VNode,
} from '../src/index.ts';
import { loadData } from './golden.ts';

/**
 * What every page has around its records (`docs/design.md`): the bar, the list of sections,
 * one name, the key to the marks, and for an entity the trail to it. Read as trees.
 */
const BACKUP_RETENTION = 'config:infra/aws_db_instance.orders/backup_retention_period';

let data: ExplorerData;
let lookup: Lookup;
beforeAll(async () => {
  data = await loadData('aws');
  lookup = createLookup(data);
});

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const tagged = (tree: VNode, tag: string): VElement[] =>
  elementsOf(tree).filter((element) => element.tag === tag);
const one = (found: readonly VElement[]): VElement => {
  expect(found).toHaveLength(1);
  return found[0] as VElement;
};

const ROUTES: readonly Route[] = [
  { page: 'overview' },
  { page: 'entity', id: BACKUP_RETENTION },
  { page: 'entity', id: 'ghost:1' },
  { page: 'search', query: 'backup retention' },
  { page: 'search', query: '' },
  { page: 'type', type: 'requirement' },
  { page: 'learn' },
  { page: 'question', id: 'q:describe:0000000000000000' },
];

describe('the frame of a page', () => {
  it.each(ROUTES)('$page: one name, the bar, and a way past the bar', (route) => {
    const tree = pageView(lookup, route);
    expect(tagged(tree, 'h1')).toHaveLength(1);
    expect(tagged(tree, 'main')).toHaveLength(1);

    // The first control skips to the text.
    const first = elementsOf(tree).find((element) =>
      ['a', 'button', 'input'].includes(element.tag),
    );
    expect(first).toMatchObject({ tag: 'button', attrs: { 'data-action': 'jump' } });
    expect(first?.attrs['data-target']).toBe('');
    expect(one(tagged(tree, 'main')).attrs['tabindex']).toBe('-1');

    const bar = one(tagged(tree, 'header'));
    const modes = one(tagged(bar, 'nav'));
    expect(modes.attrs['aria-label']).toBe('Modes');
    expect(tagged(modes, 'a').map((mode) => [textOf(mode), mode.attrs['href']])).toEqual([
      ['Explore', hrefOf({ page: 'overview' })],
      ['Learn', hrefOf({ page: 'learn' })],
    ]);
    // One mode is the current one: Learn on the pages of Learning, Explore on every other.
    const current = one(withAttr(modes, 'aria-current'));
    expect(current.attrs['aria-current']).toBe('true');
    expect(textOf(current)).toBe(
      route.page === 'learn' || route.page === 'question' ? 'Learn' : 'Explore',
    );
    expect(one(tagged(bar, 'input')).attrs['aria-label']).toBe('Search the index');
    // An icon is never read out: the word beside it is.
    for (const drawing of tagged(bar, 'svg')) expect(drawing.attrs['aria-hidden']).toBe('true');
  });

  it.each(ROUTES)('$page: lists its sections in order, each a jump to its heading', (route) => {
    const tree = pageView(lookup, route);
    const sections = withAttr(one(tagged(tree, 'main')), 'data-section')
      .map((section) => ({
        name: section.attrs['data-section'],
        heading: section.children.find(
          (child): child is VElement => typeof child !== 'string' && child.tag === 'h2',
        ),
      }))
      .filter((section) => section.heading !== undefined);
    const lists = tagged(tree, 'nav').filter((nav) => nav.attrs['aria-label'] === 'On this page');
    if (sections.length < 2) {
      expect(lists).toEqual([]);
      return;
    }
    const jumps = withAttr(one(lists), 'data-target');
    expect(jumps.map((jump) => [jump.attrs['data-target'], textOf(jump)])).toEqual(
      sections.map((section) => [section.name, textOf(section.heading ?? '')]),
    );
    for (const jump of jumps) {
      expect(jump).toMatchObject({
        tag: 'button',
        attrs: { type: 'button', 'data-action': 'jump' },
      });
    }
    // A heading takes the keyboard when its section is jumped to.
    for (const section of sections) expect(section.heading?.attrs['tabindex']).toBe('-1');
  });

  it('counts its sections on the Overview and on an entity', () => {
    // The list of sections is the one in the table of contents: a section may also offer a
    // jump to another, as the project's decisions do to the decision log.
    const names = (route: Route): (string | undefined)[] =>
      elementsOf(pageView(lookup, route))
        .filter((element) => element.attrs['class'] === 'toc')
        .flatMap((toc) => withAttr(toc, 'data-target'))
        .map((jump) => jump.attrs['data-target'])
        .filter((name) => name !== '');
    // In the order a reader new to the project needs them, each a short list (ADR 0027): what
    // it is, what it is made of, what each part does, why, then the rest.
    expect(names({ page: 'overview' })).toEqual([
      'generated-summary',
      'project',
      'architecture',
      // What each component does is listed only when a model has written it.
      'why',
      'environments',
      'components',
      'decisions',
      'changes',
      'gaps',
      'structure',
      'diagram',
      // How the records of the index stand, after what the project is (ADR 0030).
      'about-index',
      'kinds',
    ]);
    expect(names({ page: 'entity', id: BACKUP_RETENTION })).toEqual([
      'claims',
      'connections',
      'diagram',
      'deep-dive',
      'bridge',
    ]);
  });

  it.each(ROUTES)('$page: ends with the key to the six marks', (route) => {
    const foot = one(tagged(pageView(lookup, route), 'footer'));
    const entries = withAttr(foot, 'data-key');
    expect(entries.map((entry) => entry.attrs['data-key'])).toEqual([...CLAIM_STATUSES]);
    for (const entry of entries) {
      const mark = one(withAttr(entry, 'data-badge'));
      expect(mark.attrs['data-badge']).toBe(entry.attrs['data-key']);
      // The mark, and what it means in a sentence.
      expect(textOf(entry).length).toBeGreaterThan(textOf(mark).length + 10);
    }
  });
});

describe('the Overview', () => {
  it('opens with its title, and says how the records of the index stand, as counts, near the end', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const head = one(
      withAttr(tree, 'data-section').filter(
        (section) => section.attrs['data-section'] === 'summary',
      ),
    );
    expect(textOf(one(tagged(head, 'h1')))).toBe('Overview');
    expect(withAttr(head, 'data-count-status')).toEqual([]);
    const summary = one(
      withAttr(tree, 'data-section').filter(
        (section) => section.attrs['data-section'] === 'about-index',
      ),
    );
    const records = [...data.index.entities, ...data.index.relationships, ...data.index.claims];
    const counted: Record<string, number> = Object.fromEntries(
      withAttr(summary, 'data-count-status').map((row): [string, number] => [
        row.attrs['data-count-status'] ?? '',
        Number(row.attrs['data-count']),
      ]),
    );
    expect(counted).toEqual(
      Object.fromEntries(
        CLAIM_STATUSES.map((status) => [
          status,
          records.filter((record) => record.status === status).length,
        ]),
      ),
    );
    expect(Object.values(counted).reduce((sum, count) => sum + count, 0)).toBe(111);
    // Each count is shown as a number, with the mark of its status and a bar for its share.
    for (const row of withAttr(summary, 'data-count-status')) {
      expect(one(withAttr(row, 'data-badge')).attrs['data-badge']).toBe(
        row.attrs['data-count-status'],
      );
      expect(textOf(row)).toContain(row.attrs['data-count']);
      const bar = one(tagged(row, 'svg').filter((drawing) => 'data-share' in drawing.attrs));
      expect(Number(bar.attrs['data-share'])).toBeCloseTo(Number(row.attrs['data-count']) / 111, 3);
    }
    const stats = Object.fromEntries(
      withAttr(summary, 'data-stat').map((stat): [string, string] => [
        stat.attrs['data-stat'] ?? '',
        textOf(stat),
      ]),
    );
    expect(stats).toEqual({
      sources: `Sources${String(data.index.sources.length)}`,
      evidence: `Evidence records${String(data.index.evidence.length)}`,
      gaps: `Gaps${String(data.gaps.length)}`,
    });
  });
});

describe('the page of an entity', () => {
  const trailOf = (id: string): (string | undefined)[] => {
    const tree = pageView(lookup, { page: 'entity', id });
    const trail = one(
      tagged(tree, 'nav').filter((nav) => nav.attrs['aria-label'] === 'Where this is'),
    );
    return tagged(trail, 'a').map((link) => link.attrs['href']);
  };

  it('has a trail from the Overview through what contains the entity', () => {
    expect(trailOf(BACKUP_RETENTION)).toEqual([
      hrefOf({ page: 'overview' }),
      hrefOf({ page: 'entity', id: 'resource:infra/aws_db_instance.orders' }),
    ]);
    expect(trailOf('component:orders-db')).toEqual([
      hrefOf({ page: 'overview' }),
      hrefOf({ page: 'entity', id: 'project:orders' }),
    ]);
    expect(trailOf('project:orders')).toEqual([hrefOf({ page: 'overview' })]);
  });

  it('has a trail that ends, whatever the records say contains what', () => {
    const [first, second] = data.index.entities;
    if (!first || !second) throw new Error('no entities');
    const edge = data.index.relationships.find((record) => record.type === 'part_of');
    if (!edge) throw new Error('no containment');
    const looped = createLookup({
      ...data,
      index: {
        ...data.index,
        relationships: [
          { ...edge, id: 'rel:loop-1', from: first.id, to: second.id },
          { ...edge, id: 'rel:loop-2', from: second.id, to: first.id },
        ],
      },
    });
    const tree = pageView(looped, { page: 'entity', id: first.id });
    const trail = one(
      tagged(tree, 'nav').filter((nav) => nav.attrs['aria-label'] === 'Where this is'),
    );
    expect(tagged(trail, 'a').map((link) => link.attrs['href'])).toEqual([
      hrefOf({ page: 'overview' }),
      hrefOf({ page: 'entity', id: second.id }),
    ]);
  });
});

describe('a diagram', () => {
  it('is a named group whose boxes are links that say what they are and how they stand', () => {
    const tree = pageView(lookup, { page: 'overview' });
    const drawing = one(tagged(tree, 'svg').filter((svg) => svg.attrs['role'] !== undefined));
    expect(drawing.attrs).toMatchObject({ role: 'group', 'aria-label': 'Structure diagram' });
    const nodes = withAttr(drawing, 'data-node');
    expect(nodes).toHaveLength(5);
    for (const node of nodes) {
      const entity = lookup.entity(node.attrs['data-node'] ?? '');
      if (!entity) throw new Error('no entity');
      expect(node.attrs['aria-label']).toBe(
        `${entity.name} (${entity.type}, ${entity.status.replaceAll('_', ' ')})`,
      );
      // The mark of the status is drawn in the box: the same shape as in a statement.
      expect(one(withAttr(node, 'data-glyph')).attrs['data-glyph']).toBe(entity.status);
    }
    // The key below the drawing shows the three lines, and the heavy edge of where it starts.
    const key = one(elementsOf(tree).filter((element) => element.attrs['class'] === 'legend'));
    expect(textOf(key)).toBe(
      'confirmed by a sourceinferred or disputedproposed or unknownwhere the diagram starts',
    );
    expect(tagged(key, 'rect').map((sample) => sample.attrs['class'])).toEqual(['node node--seed']);
  });
});

describe('the labels of the edges of a diagram', () => {
  const labelsOf = (tree: VNode) =>
    withAttr(tree, 'data-edge').map((edge) => {
      const label = one(tagged(edge, 'text'));
      return {
        id: edge.attrs['data-edge'] ?? '',
        x: Number(label.attrs['x']),
        y: Number(label.attrs['y']),
        anchor: label.attrs['text-anchor'],
        // 10 px monospaced text is about 6 px a character.
        width: textOf(label).length * 6,
      };
    });
  const boxOf = (label: ReturnType<typeof labelsOf>[number]) => {
    const left =
      label.anchor === 'start'
        ? label.x
        : label.anchor === 'end'
          ? label.x - label.width
          : label.x - label.width / 2;
    return { left, right: left + label.width, top: label.y - 9, bottom: label.y + 2 };
  };

  it.each([
    ['the Overview', { page: 'overview' }],
    ['around a property', { page: 'entity', id: BACKUP_RETENTION }],
  ] as const)('%s: no label is written over another or over a box', (_, route) => {
    const tree = pageView(lookup, route);
    const drawing = one(tagged(tree, 'svg').filter((svg) => svg.attrs['role'] === 'group'));
    const labels = labelsOf(drawing).map((label) => ({ ...label, box: boxOf(label) }));
    expect(labels.length).toBeGreaterThan(3);
    const overlap = (a: ReturnType<typeof boxOf>, b: ReturnType<typeof boxOf>): boolean =>
      a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
    const collisions: string[] = [];
    labels.forEach((label, at) => {
      for (const other of labels.slice(at + 1)) {
        if (overlap(label.box, other.box)) collisions.push(`${label.id} and ${other.id}`);
      }
      for (const node of withAttr(drawing, 'data-node')) {
        const rect = one(
          tagged(node, 'rect').filter((box) => box.attrs['class']?.startsWith('node ')),
        );
        const box = {
          left: Number(rect.attrs['x']),
          right: Number(rect.attrs['x']) + Number(rect.attrs['width']),
          top: Number(rect.attrs['y']),
          bottom: Number(rect.attrs['y']) + Number(rect.attrs['height']),
        };
        if (overlap(label.box, box)) {
          collisions.push(`${label.id} and the box of ${String(node.attrs['data-node'])}`);
        }
      }
    });
    expect(collisions).toEqual([]);
  });
});
