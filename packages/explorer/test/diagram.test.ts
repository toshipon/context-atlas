import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  diagramOf,
  LINE_BY_STATUS,
  overviewSeeds,
  type Diagram,
  type ExplorerData,
  type Lookup,
} from '../src/index.ts';
import { FIXTURE_NAMES, loadBuiltAws, loadData, type FixtureName } from './golden.ts';

/**
 * M12. The diagram is tested on its data: which entities and edges it holds, how each edge is
 * drawn, and what it says when a limit cut it. What is expected is worked out here from the
 * records of the document alone, without the walk the diagram itself uses.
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

/** Entity IDs within `depth` edges of the seeds, by a search over the raw records. */
function within(data: ExplorerData, seedIds: readonly string[], depth: number): Set<string> {
  const distance = new Map(seedIds.map((id) => [id, 0]));
  const queue = [...seedIds];
  for (const current of queue) {
    const next = (distance.get(current) ?? 0) + 1;
    if (next > depth) continue;
    for (const edge of data.index.relationships) {
      const other = edge.from === current ? edge.to : edge.to === current ? edge.from : undefined;
      if (other === undefined || distance.has(other)) continue;
      distance.set(other, next);
      queue.push(other);
    }
  }
  return new Set(distance.keys());
}

const edgesAmong = (data: ExplorerData, ids: ReadonlySet<string>): string[] =>
  data.index.relationships
    .filter((edge) => ids.has(edge.from) && ids.has(edge.to))
    .map((edge) => edge.id)
    .sort();

const draw = (lookup: Lookup, request: Parameters<typeof diagramOf>[1]): Diagram => {
  const diagram = diagramOf(lookup, request);
  if (!diagram) throw new Error('no diagram');
  return diagram;
};
const nodeIds = (diagram: Diagram) => diagram.nodes.map((node) => node.id).sort();
const edgeIds = (diagram: Diagram) => diagram.edges.map((edge) => edge.id).sort();

describe('structure diagram (M12), on the index the pipeline built from the AWS fixture', () => {
  // What a reader gets (ADR 0056). That this index lacks edges of the ground truth is measured
  // in internal/integration (testdata/built-index-gaps.json); here, that the diagram draws
  // exactly the records it has.
  let data: ExplorerData;
  let lookup: Lookup;
  beforeAll(async () => {
    data = await loadBuiltAws();
    lookup = createLookup(data);
  });

  it('draws every entity and every edge when no limit cuts', () => {
    // A drawing starts from 50 entities at most; since the sections of documents are recorded
    // by default (ADR 0095) the index holds more, and what those 50 reach is all there is to draw.
    const seeds = data.index.entities.map((entity) => entity.id).slice(0, 50);
    const reachable = within(data, seeds, 8);
    const diagram = draw(lookup, { seedIds: seeds, maxDepth: 8, maxEntities: 500 });
    expect(nodeIds(diagram)).toEqual([...reachable].sort());
    expect(edgeIds(diagram)).toEqual(edgesAmong(data, reachable));
    expect(diagram.cut).toEqual({ limitsHit: [], frontier: [] });
  });

  it('draws exactly the entities within the depth, around every entity', () => {
    for (const entity of data.index.entities) {
      for (const maxDepth of [0, 1, 2]) {
        const diagram = draw(lookup, { seedIds: [entity.id], maxDepth, maxEntities: 500 });
        const expected = within(data, [entity.id], maxDepth);
        expect(nodeIds(diagram)).toEqual([...expected].sort());
        expect(edgeIds(diagram)).toEqual(edgesAmong(data, expected));
      }
    }
  });
});

describe('structure diagram (M12)', () => {
  it.each(FIXTURE_NAMES)('%s: every entity and every edge when no limit cuts', (name) => {
    const { data, lookup } = get(name);
    const all = data.index.entities.map((entity) => entity.id);
    const diagram = draw(lookup, { seedIds: all.slice(0, 50), maxDepth: 8, maxEntities: 500 });
    const reachable = within(data, all.slice(0, 50), 8);
    expect(nodeIds(diagram)).toEqual([...reachable].sort());
    expect(edgeIds(diagram)).toEqual(edgesAmong(data, reachable));
    expect(diagram.cut).toEqual({ limitsHit: [], frontier: [] });
    expect([diagram.nodes.length, diagram.edges.length]).toEqual(
      { aws: [39, 45], research: [8, 9], code: [38, 48] }[name],
    );
  });

  it('aws: the whole ground truth is drawn from the project when the limits allow', () => {
    const { data, lookup } = get('aws');
    const diagram = draw(lookup, { seedIds: ['project:orders'], maxDepth: 8, maxEntities: 500 });
    expect(diagram.nodes).toHaveLength(39);
    expect(diagram.edges).toHaveLength(45);
    expect(nodeIds(diagram)).toEqual(data.index.entities.map((entity) => entity.id).sort());
    expect(edgeIds(diagram)).toEqual(data.index.relationships.map((edge) => edge.id).sort());
  });

  it.each(FIXTURE_NAMES)(
    '%s: exactly the entities within the depth, around every entity',
    (name) => {
      const { data, lookup } = get(name);
      expect(data.index.entities).toHaveLength({ aws: 39, research: 8, code: 38 }[name]);
      for (const entity of data.index.entities) {
        for (const maxDepth of [0, 1, 2]) {
          const diagram = draw(lookup, { seedIds: [entity.id], maxDepth, maxEntities: 500 });
          const expected = within(data, [entity.id], maxDepth);
          expect(nodeIds(diagram)).toEqual([...expected].sort());
          expect(edgeIds(diagram)).toEqual(edgesAmong(data, expected));
          // Cut by depth exactly when something lies one step further.
          const further = within(data, [entity.id], maxDepth + 1);
          const beyond = [...further].filter((id) => !expected.has(id)).sort();
          expect(diagram.cut.limitsHit).toEqual(beyond.length > 0 ? ['maxDepth'] : []);
          expect([...diagram.cut.frontier].sort()).toEqual(beyond);
        }
      }
    },
  );

  it('says so when the number of entities cut the view, and draws only edges between what it shows', () => {
    const { data, lookup } = get('aws');
    const diagram = draw(lookup, { seedIds: ['project:orders'], maxDepth: 8, maxEntities: 10 });
    expect(diagram.nodes).toHaveLength(10);
    expect(diagram.cut.limitsHit).toContain('maxEntities');
    expect(diagram.cut.frontier.length).toBeGreaterThan(0);
    const shown = new Set(nodeIds(diagram));
    expect(edgeIds(diagram)).toEqual(edgesAmong(data, shown));
    expect(diagram.cut.frontier.filter((id) => shown.has(id))).toEqual([]);
    expect(diagram.limits).toEqual({ maxDepth: 8, maxEntities: 10 });
  });

  it('draws an inferred, a proposed and a disputed edge differently from a confirmed one', () => {
    expect(LINE_BY_STATUS).toEqual({
      confirmed_fact: 'solid',
      confirmed_decision: 'solid',
      inference: 'dashed',
      proposal: 'dotted',
      conflict: 'dashed',
      unknown: 'dotted',
    });
    for (const name of FIXTURE_NAMES) {
      const { data, lookup } = get(name);
      const all = data.index.entities.map((entity) => entity.id).slice(0, 50);
      const diagram = draw(lookup, { seedIds: all, maxDepth: 8, maxEntities: 500 });
      const statusOf = new Map(data.index.relationships.map((edge) => [edge.id, edge.status]));
      for (const edge of diagram.edges) {
        expect(edge.status).toBe(statusOf.get(edge.id));
        expect(edge.line).toBe(LINE_BY_STATUS[edge.status]);
      }
    }
    const { lookup } = get('aws');
    const lines = Object.fromEntries(
      draw(lookup, { seedIds: ['project:orders'], maxDepth: 8, maxEntities: 500 }).edges.map(
        (edge) => [edge.id, edge.line],
      ),
    );
    expect(lines['rel:db-instance-implements-db']).toBe('dashed');
    expect(lines['rel:ord-57-affects-backup-retention']).toBe('dotted');
    expect(lines['rel:api-depends-on-db']).toBe('solid');
  });

  it('places every node on its own spot, inside the drawing, nearest to the seeds first', () => {
    const { lookup } = get('aws');
    const diagram = draw(lookup, { seedIds: ['project:orders'], maxDepth: 3, maxEntities: 40 });
    const spots = new Set(diagram.nodes.map((node) => `${String(node.x)},${String(node.y)}`));
    expect(spots.size).toBe(diagram.nodes.length);
    for (const node of diagram.nodes) {
      expect(node.x).toBeGreaterThanOrEqual(0);
      expect(node.y).toBeGreaterThanOrEqual(0);
      expect(node.x + node.width).toBeLessThanOrEqual(diagram.width);
      expect(node.y + node.height).toBeLessThanOrEqual(diagram.height);
    }
    const project = diagram.nodes.find((node) => node.id === 'project:orders');
    expect(project).toMatchObject({ layer: 0, seed: true });
    expect(diagram.nodes.find((node) => node.id === 'component:orders-db')?.layer).toBe(1);
    expect(
      diagram.nodes.find((node) => node.id === 'resource:infra/aws_db_instance.orders'),
    ).toMatchObject({ layer: 2, color: '#3b48cc' });
    expect(draw(lookup, { seedIds: ['project:orders'], maxDepth: 3, maxEntities: 40 })).toEqual(
      diagram,
    );
  });

  it('gives nothing when no seed is in the index', () => {
    expect(diagramOf(get('aws').lookup, { seedIds: ['ghost'] })).toBeUndefined();
  });
});

describe('where the overview diagram starts', () => {
  it('starts at the project when there is one', () => {
    expect(overviewSeeds(get('aws').lookup)).toEqual(['project:orders']);
    expect(overviewSeeds(get('research').lookup)).toEqual(['project:sleep-memory']);
  });

  it('starts at what contains other things and is contained in nothing, otherwise', () => {
    expect(overviewSeeds(get('code').lookup)).toEqual([
      'package:@inventory/shared',
      'package:@inventory/web',
      'package:inventory',
      'package:inventory-worker',
    ]);
  });
});
