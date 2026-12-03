import { beforeAll, describe, expect, it } from 'vitest';
import {
  CLAIM_STATUSES,
  contextFor,
  createLookup,
  elementsOf,
  hrefOf,
  pageView,
  parseRoute,
  textOf,
  type ExplorerData,
  type Lookup,
  type Route,
  type VElement,
  type VNode,
  h,
} from '../src/index.ts';
import { FIXTURE_NAMES, loadBuiltAws, loadData, type FixtureName } from './golden.ts';

/**
 * M11. The Overview and the page of every entity of every fixture are built and read as a
 * reader's browser would get them: as trees. Every statement in them must name its record, show
 * the record's status, and show where the evidence is or say that none is recorded.
 */
const loaded = new Map<FixtureName, { data: ExplorerData; lookup: Lookup }>();
beforeAll(async () => {
  for (const name of FIXTURE_NAMES) {
    const data = await loadData(name);
    loaded.set(name, { data, lookup: createLookup(data) });
  }
});
const get = (name: FixtureName) => {
  const entry = loaded.get(name);
  if (!entry) throw new Error('not loaded');
  return entry;
};

const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const section = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  if (!found) throw new Error(`no section ${name}`);
  return found;
};

function pagesOf(lookup: Lookup): { route: Route; tree: VElement }[] {
  const routes: Route[] = [
    { page: 'overview' },
    ...lookup.data.index.entities.map((entity): Route => ({ page: 'entity', id: entity.id })),
  ];
  return routes.map((route) => ({ route, tree: pageView(lookup, route) }));
}

/** Text nodes with the elements above them. */
function textNodes(
  node: VNode,
  path: readonly VElement[] = [],
): { text: string; path: readonly VElement[] }[] {
  if (typeof node === 'string') return [{ text: node, path }];
  return node.children.flatMap((child) => textNodes(child, [...path, node]));
}

describe('every statement shown is a record (M11)', () => {
  const counted = { pages: 0, statements: 0, withoutEvidence: 0, references: 0 };

  it.each(FIXTURE_NAMES)('%s: status and a locator, or marked as without evidence', (name) => {
    const { data, lookup } = get(name);
    const records = new Map(
      [...data.index.entities, ...data.index.relationships, ...data.index.claims].map((record) => [
        record.id,
        record,
      ]),
    );
    for (const { tree } of pagesOf(lookup)) {
      counted.pages += 1;
      const statements = withAttr(tree, 'data-record');
      expect(statements.length).toBeGreaterThan(0);
      for (const statement of statements) {
        const record = records.get(statement.attrs['data-record'] ?? '');
        if (!record) throw new Error(`no record ${String(statement.attrs['data-record'])}`);
        expect(CLAIM_STATUSES).toContain(statement.attrs['data-status']);
        expect(statement.attrs['data-status']).toBe(record.status);
        // The status is shown, in words.
        const badges = withAttr(statement, 'data-badge').filter(
          (badge) => badge.attrs['data-badge'] === record.status,
        );
        expect(badges.length).toBeGreaterThan(0);
        expect(textOf(badges[0] ?? '')).toBe(record.status.replaceAll('_', ' '));
        // A locator, or the statement that there is none.
        const locators = withAttr(statement, 'data-locator');
        const none = withAttr(statement, 'data-no-evidence');
        if (record.evidenceIds.length === 0) {
          // In the fixtures only an unknown has no evidence, and it is marked as not recorded.
          expect(record.status).toBe('unknown');
          expect(none.length).toBeGreaterThan(0);
          expect(textOf(none[0] ?? '')).toBe('not recorded: no evidence');
          counted.withoutEvidence += 1;
        } else {
          expect(locators.length).toBeGreaterThan(0);
        }
        counted.statements += 1;
      }
      for (const reference of withAttr(tree, 'data-ref')) {
        const entity = lookup.entity(reference.attrs['data-ref'] ?? '');
        expect(reference.attrs['data-status']).toBe(entity?.status);
        counted.references += 1;
      }
    }
  });

  it.each(FIXTURE_NAMES)('%s: no text of a record stands outside a statement', (name) => {
    const { data, lookup } = get(name);
    const fromRecords = new Set([
      ...data.index.entities.map((entity) => entity.description),
      ...data.index.claims.map((claim) => claim.statement),
      ...data.index.entities.map((entity) => entity.name).filter((text) => text.length >= 12),
    ]);
    let found = 0;
    for (const { tree } of pagesOf(lookup)) {
      for (const { text, path } of textNodes(tree)) {
        if (!fromRecords.has(text)) continue;
        found += 1;
        const inside = path.some(
          (element) => 'data-record' in element.attrs || 'data-ref' in element.attrs,
        );
        expect(inside, `${text} in <${path.at(-1)?.tag ?? ''}>`).toBe(true);
      }
    }
    expect(found).toBeGreaterThan(data.index.entities.length);
  });

  it('counted what it checked', () => {
    // 3 Overviews and 85 entity pages. The numbers are pinned so that a view that stops
    // showing something shows up here. Of the references, 137 are the trails above the
    // entities: one for each step of containment above each of them. Since ADR 0021 the
    // Overviews also list the decisions and the components with what is part of them. The
    // Overview lists the first eight of each kind of gap (ADR 0022); the decision log, with what
    // each decision rests on, is a page of its own. 1714 statements and 3169 references before
    // ADR 0075 halved the default budget of a context, which an entity page shows. 3162
    // references before ADR 0081: the place of what is in the top folder is not said, and the
    // reason of a setting names the decision about it. 1701 statements, 169 without evidence and
    // 3160 references before ADR 0084: the Overview says each disagreement, proposal and unknown a
    // person can fill under its counts, as a record. 3172 references before ADR 0105: the page
    // of a setting says its value, each sentence leading to the setting it is about.
    // 1711 statements and 3189 references before ADR 0171: the page of a setting says each
    // record of its reason that is not a decision, with its status and its line. 1718 statements
    // and 3194 references before the claim of what a proposed decision would decide became the
    // decision's item. 1717 before the page of a decision record said its decision once, not
    // again as its own claim and the claim of the setting it decides.
    expect(counted).toEqual({
      pages: 88,
      statements: 1715,
      withoutEvidence: 172,
      references: 3193,
    });
  });
});

describe('the Overview', () => {
  it.each(FIXTURE_NAMES)('%s: the decision log lists every decision', (name) => {
    const { lookup } = get(name);
    const log = section(pageView(lookup, { page: 'overview' }), 'decisions');
    const listed = withAttr(log, 'data-decision').map((entry) => entry.attrs['data-decision']);
    const decisions = lookup.entitiesOfCoreType('decision').map((entity) => entity.id);
    expect(decisions).toHaveLength(2);
    expect(listed).toEqual(decisions);
    for (const entry of withAttr(log, 'data-decision')) {
      const id = entry.attrs['data-decision'];
      expect(withAttr(entry, 'data-record').map((item) => item.attrs['data-record'])).toContain(id);
    }
  });

  it.each(FIXTURE_NAMES)(
    '%s: the known gaps are the first of each kind, and their pages are every gap',
    (name) => {
      const { data, lookup } = get(name);
      const gaps = section(pageView(lookup, { page: 'overview' }), 'gaps');
      const key = (entry: VElement): string =>
        `${String(entry.attrs['data-gap'])} ${String(entry.attrs['data-gap-record'])}`;
      expect(data.gaps).toHaveLength({ aws: 5, research: 3, code: 11 }[name]);
      const listed = withAttr(gaps, 'data-gap').map(key);
      const kinds = [...new Set(data.gaps.map((gap) => gap.kind))];
      expect([...listed].sort()).toEqual(
        kinds
          .flatMap((kind) => data.gaps.filter((gap) => gap.kind === kind).slice(0, 8))
          .map((gap) => `${gap.kind} ${gap.recordId}`)
          .sort(),
      );
      // The page of each kind holds every gap of it.
      const paged = kinds.flatMap((kind) =>
        withAttr(pageView(lookup, { page: 'gaps', kind, from: 0 }), 'data-gap').map(key),
      );
      expect([...paged].sort()).toEqual(
        data.gaps.map((gap) => `${gap.kind} ${gap.recordId}`).sort(),
      );
      for (const entry of withAttr(gaps, 'data-gap')) {
        const about = entry.attrs['data-gap-record'] ?? '';
        const kind = entry.attrs['data-gap'] ?? '';
        if (kind === 'stale_evidence' || kind === 'inaccessible_evidence') {
          expect(withAttr(entry, 'data-locator').length).toBeGreaterThan(0);
        } else {
          expect(withAttr(entry, 'data-record').map((item) => item.attrs['data-record'])).toContain(
            about,
          );
        }
      }
    },
  );

  it('aws: shows the project, its parts and the way down to a property', () => {
    const { lookup } = get('aws');
    const tree = pageView(lookup, { page: 'overview' });
    const structure = section(tree, 'structure');
    const links = withAttr(structure, 'href').map((link) => link.attrs['href']);
    expect(links).toContain(hrefOf({ page: 'entity', id: 'project:orders' }));
    expect(links).toContain(hrefOf({ page: 'entity', id: 'component:orders-db' }));
    expect(textOf(section(tree, 'project'))).toContain('Orders service');
    expect(textOf(section(tree, 'gaps'))).toContain(
      'No indexed document explains why deletion protection is disabled.',
    );
    expect(textOf(section(tree, 'footer'))).toContain(
      'No part of this page was written by a model',
    );
    expect(withAttr(section(tree, 'diagram'), 'data-node').length).toBe(5);
  });

  it('built aws: the outline of a document is not what the project is made of (ADR 0095)', async () => {
    const lookup = createLookup(await loadBuiltAws());
    const structure = section(pageView(lookup, { page: 'overview' }), 'structure');
    const roots = withAttr(structure, 'data-root').map((root) => String(root.attrs['data-root']));
    expect(roots.some((id) => id.startsWith('section:'))).toBe(false);
    const project = withAttr(structure, 'data-root').find(
      (root) => root.attrs['data-root'] === 'project:orders-service-synthetic',
    );
    const parts = withAttr(project ?? h('div', {}), 'data-ref').map(
      (link) => link.attrs['data-ref'],
    );
    expect(parts).toContain('component:orders-service-synthetic/orders-api');
  });

  it('code: starts from the packages when no project is recorded', () => {
    const { lookup } = get('code');
    const tree = pageView(lookup, { page: 'overview' });
    expect(textOf(section(tree, 'project'))).toContain('No project is recorded');
    const roots = withAttr(section(tree, 'structure'), 'data-root').map(
      (root) => root.attrs['data-root'],
    );
    expect(roots).toEqual([
      'package:@inventory/shared',
      'package:@inventory/web',
      'package:inventory',
      'package:inventory-worker',
    ]);
    // Eight of the eleven, and the way to the rest.
    expect(withAttr(section(tree, 'gaps'), 'data-gap')).toHaveLength(9);
    expect(
      withAttr(section(tree, 'gaps'), 'data-more').map((link) => link.attrs['data-more']),
    ).toEqual(['2']);
  });
});

describe('what the project is, what it can do and what it is made of (ADR 0021)', () => {
  const part = (tree: VNode, name: string): VElement => {
    const found = elementsOf(section(tree, 'project')).find(
      (element) => element.attrs['data-part'] === name,
    );
    if (!found) throw new Error(`no part ${name}`);
    return found;
  };
  const records = (tree: VNode): string[] =>
    withAttr(tree, 'data-record').map((element) => element.attrs['data-record'] ?? '');

  it('aws: the purpose from the project, the decisions as what was decided, the components', () => {
    const tree = pageView(get('aws').lookup, { page: 'overview' });
    expect(records(part(tree, 'purpose'))).toContain('project:orders');
    expect(textOf(part(tree, 'capabilities'))).toContain('Not recorded');
    expect(
      withAttr(part(tree, 'capabilities'), 'data-decision').map((d) => d.attrs['data-decision']),
    ).toEqual(
      get('aws')
        .lookup.entitiesOfCoreType('decision')
        .map((decision) => decision.id),
    );
    expect(
      withAttr(part(tree, 'parts'), 'data-component').map((c) => c.attrs['data-component']),
    ).toEqual(['component:orders-api', 'component:orders-db']);
  });

  it('code: says what is not recorded, and lists the packages with what lies in each', () => {
    const tree = pageView(get('code').lookup, { page: 'overview' });
    expect(textOf(part(tree, 'purpose'))).toContain('No project is recorded');
    expect(textOf(part(tree, 'capabilities'))).toContain('Not recorded');
    const components = withAttr(part(tree, 'parts'), 'data-component');
    expect(components.map((c) => c.attrs['data-component'])).toEqual([
      'package:@inventory/shared',
      'package:@inventory/web',
      'package:inventory',
      'package:inventory-worker',
    ]);
    // What lies in a package: the directories that are part of it, and what is in those.
    const inventory = components.find((c) => c.attrs['data-component'] === 'package:inventory');
    expect(records(inventory ?? h('div', {}))).toContain('dir:packages');
  });

  it('lists the capabilities its documents give, each with its record', () => {
    const { data } = get('code');
    const evidenceId = data.index.evidence[0]?.id ?? '';
    const capability = {
      ...data.index.entities[0],
      id: 'capability:inventory/search',
      type: 'capability',
      name: 'Search',
      description: 'Finds an item by its SKU.',
      evidenceIds: [evidenceId],
      status: 'confirmed_fact',
    } as ExplorerData['index']['entities'][number];
    const lookup = createLookup({
      ...data,
      index: { ...data.index, entities: [...data.index.entities, capability] },
    });
    const tree = pageView(lookup, { page: 'overview' });
    expect(records(part(tree, 'capabilities'))).toContain('capability:inventory/search');
    expect(textOf(part(tree, 'capabilities'))).toContain('Finds an item by its SKU.');
    expect(textOf(part(tree, 'capabilities'))).not.toContain('Not recorded');
  });
});

describe('the page of an entity (Deep Dive)', () => {
  const BACKUP_RETENTION = 'config:infra/aws_db_instance.orders/backup_retention_period';

  it('leads from a component to its resource and from the resource to its properties', () => {
    const { lookup } = get('aws');
    const hrefs = (id: string) =>
      withAttr(pageView(lookup, { page: 'entity', id }), 'href').map((link) => link.attrs['href']);
    expect(hrefs('project:orders')).toContain(
      hrefOf({ page: 'entity', id: 'component:orders-db' }),
    );
    expect(hrefs('component:orders-db')).toContain(
      hrefOf({ page: 'entity', id: 'resource:infra/aws_db_instance.orders' }),
    );
    expect(hrefs('resource:infra/aws_db_instance.orders')).toContain(
      hrefOf({ page: 'entity', id: BACKUP_RETENTION }),
    );
  });

  it('reaches the requirement, the decision and the proposal, and separates what is disputed', () => {
    const { lookup } = get('aws');
    const tree = pageView(lookup, { page: 'entity', id: BACKUP_RETENTION });
    const refs = withAttr(tree, 'data-ref').map((ref) => ref.attrs['data-ref']);
    expect(refs).toEqual(
      expect.arrayContaining([
        'requirement:REQ-001',
        'decision:adr-0003',
        'issue:ORD-57',
        'constraint:dr-policy',
      ]),
    );
    const standings = withAttr(section(tree, 'claims'), 'data-standing').map(
      (group) => group.attrs['data-standing'],
    );
    expect(standings).toEqual(['confirmed', 'disputed', 'proposed']);
    expect(textOf(section(tree, 'claims'))).toContain(
      'The runbook says automated backups are kept for 7 days.',
    );
  });

  it.each(FIXTURE_NAMES)(
    '%s: lists every gap of the bounded context and says where it was cut',
    (name) => {
      const { lookup, data } = get(name);
      for (const entity of data.index.entities) {
        const context = contextFor(lookup, { question: 'q', seedIds: [entity.id] });
        if (!context) throw new Error('no context');
        const dive = section(pageView(lookup, { page: 'entity', id: entity.id }), 'deep-dive');
        const listed = withAttr(dive, 'data-gap').map(
          (entry) => `${String(entry.attrs['data-gap'])} ${String(entry.attrs['data-gap-record'])}`,
        );
        expect([...listed].sort()).toEqual(
          context.gaps.map((gap) => `${gap.kind} ${gap.recordId}`).sort(),
        );
        const cut = withAttr(dive, 'data-limits-hit')[0]?.attrs['data-limits-hit'];
        expect(cut).toBe(context.truncation.limitsHit.join(' '));
        const next = withAttr(dive, 'data-frontier').map((item) => item.attrs['data-frontier']);
        expect(next).toEqual(context.truncation.frontier);
      }
    },
  );

  it('says so when the entity is not in the index', () => {
    const tree = pageView(get('aws').lookup, { page: 'entity', id: 'ghost:1' });
    expect(textOf(tree)).toContain('No entity with this ID is in the index.');
    expect(withAttr(tree, 'data-record')).toEqual([]);
  });
});

describe('search and listing by type', () => {
  it('shows the hits of a search as statements, best first', () => {
    const { lookup } = get('aws');
    const tree = pageView(lookup, { page: 'search', query: 'backup retention' });
    const hits = withAttr(section(tree, 'search'), 'data-hit').map((hit) => hit.attrs['data-hit']);
    expect(hits[0]).toBe('config:infra/aws_db_instance.orders/backup_retention_period');
    expect(hits.length).toBeGreaterThan(3);
    expect(textOf(section(tree, 'search'))).toContain('matching entities');
    expect(textOf(pageView(lookup, { page: 'search', query: 'zzzz' }))).toContain(
      'No entity matches',
    );
    expect(textOf(pageView(lookup, { page: 'search', query: '' }))).toContain('Type a word');
  });

  it('lists the entities of a type', () => {
    const { lookup } = get('aws');
    const tree = pageView(lookup, { page: 'type', type: 'requirement' });
    expect(
      withAttr(section(tree, 'type'), 'data-record').map((item) => item.attrs['data-record']),
    ).toEqual(['requirement:REQ-001', 'requirement:REQ-002']);
  });
});

describe('routes', () => {
  it.each<[string, Route]>([
    ['', { page: 'home' }],
    ['#/', { page: 'home' }],
    ['#/overview', { page: 'overview' }],
    ['#/wiki', { page: 'wiki', id: 'overview' }],
    ['#/wiki/flow%3Aa%2Fb', { page: 'wiki', id: 'flow:a/b' }],
    ['#/entity/config%3Ainfra%2Fa.b%2Fc', { page: 'entity', id: 'config:infra/a.b/c' }],
    ['#/search/backup%20retention', { page: 'search', query: 'backup retention' }],
    ['#/type/aws%3Adb_instance', { page: 'type', type: 'aws:db_instance' }],
    ['#/nowhere', { page: 'home' }],
    ['#/entity/%E0%A4%A', { page: 'home' }],
  ])('reads %j', (hash, route) => {
    expect(parseRoute(hash)).toEqual(route);
  });

  it('writes a link that reads back as the same route', () => {
    const routes: Route[] = [
      { page: 'overview' },
      { page: 'entity', id: 'package:@inventory/web' },
      { page: 'search', query: 'a b/c#d?e' },
      { page: 'type', type: 'code:file' },
    ];
    for (const route of routes) expect(parseRoute(hrefOf(route))).toEqual(route);
  });
});

describe('local source links', () => {
  it('links a locator to the file only when the document says where the source is', () => {
    const { data, lookup } = get('aws');
    const id = 'config:infra/aws_db_instance.orders/backup_retention_period';
    const plain = withAttr(pageView(lookup, { page: 'entity', id }), 'data-locator');
    expect(plain.every((locator) => locator.tag === 'span' && !('href' in locator.attrs))).toBe(
      true,
    );

    const linked = createLookup({
      ...data,
      sourceLinks: { 'src:orders-repo': { base: '../', notFiles: ['infra/variables'] } },
    });
    const locators = withAttr(pageView(linked, { page: 'entity', id }), 'data-locator');
    const own = locators.find(
      (locator) => locator.attrs['data-locator'] === 'src:orders-repo infra/main.tf:22',
    );
    expect(own).toMatchObject({ tag: 'a', attrs: { href: '../infra/main.tf' } });
    expect(textOf(own ?? '')).toBe('infra/main.tf:22');
    // A locator the document says is not a file gets no link.
    const variable = locators.find((locator) =>
      locator.attrs['data-locator']?.startsWith('src:orders-repo infra/variables.tf'),
    );
    expect(variable?.tag).toBe('span');
    // The wiki has no place on this machine.
    const wiki = withAttr(
      pageView(linked, { page: 'entity', id: 'constraint:dr-policy' }),
      'data-locator',
    ).filter((locator) => locator.attrs['data-locator']?.startsWith('src:orders-wiki'));
    expect(wiki.length).toBeGreaterThan(0);
    expect(wiki.every((locator) => locator.tag === 'span')).toBe(true);
  });
});

describe('text from a source that is written to be markup', () => {
  it('is only ever text, on every page', () => {
    const { data } = get('research');
    const hostile =
      '"><script>alert(1)</script><img src=x onerror=alert(1)><a href="javascript:alert(1)">x</a>';
    const attacked: ExplorerData = {
      ...data,
      index: {
        ...data.index,
        sources: data.index.sources.map((record) => ({ ...record, description: hostile })),
        evidence: data.index.evidence.map((record) => ({
          ...record,
          summary: hostile,
          revision: hostile,
          locator: { ...record.locator, path: `javascript:alert(1)/${record.locator.path}` },
        })),
        entities: data.index.entities.map((record) => ({
          ...record,
          name: hostile,
          description: hostile,
        })),
        claims: data.index.claims.map((record) => ({ ...record, statement: hostile })),
      },
      sourceLinks: { 'src:study-folder': { base: 'javascript:alert(1)//', notFiles: [] } },
      evidenceText: {
        notice: hostile,
        items: data.index.evidence.map((record) => ({
          evidenceId: record.id,
          outcome: 'fetched' as const,
          untrustedText: hostile,
        })),
      },
    };
    const lookup = createLookup(attacked);
    const routes: Route[] = [
      { page: 'overview' },
      { page: 'search', query: 'script' },
      { page: 'search', query: hostile },
      { page: 'type', type: hostile },
      { page: 'entity', id: hostile },
      ...attacked.index.entities.map((entity): Route => ({ page: 'entity', id: entity.id })),
    ];
    let seen = 0;
    for (const route of routes) {
      const tree = pageView(lookup, route);
      for (const element of elementsOf(tree)) {
        expect(['script', 'img', 'iframe', 'style', 'object', 'embed', 'link']).not.toContain(
          element.tag,
        );
        expect(Object.keys(element.attrs).filter((attr) => /^on|^style$|^src/.test(attr))).toEqual(
          [],
        );
        const href = element.attrs['href'];
        if (href !== undefined) expect(href.startsWith('#/')).toBe(true);
      }
      seen += textNodes(tree).filter(({ text }) => text.includes('<script>')).length;
    }
    expect(seen).toBeGreaterThan(100);
  });
});
