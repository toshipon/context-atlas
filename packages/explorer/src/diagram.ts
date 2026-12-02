import { contextFor, type LimitName } from './context.ts';
import type { ClaimStatus, EntityRecord } from './data.ts';
import type { Lookup } from './lookup.ts';
import { containmentRoots } from './model.ts';

export type EdgeLine = 'solid' | 'dashed' | 'dotted';

/** How an edge is drawn says how it stands: only what a source confirms is a solid line. */
export const LINE_BY_STATUS: Readonly<Record<ClaimStatus, EdgeLine>> = {
  confirmed_fact: 'solid',
  confirmed_decision: 'solid',
  inference: 'dashed',
  proposal: 'dotted',
  conflict: 'dashed',
  unknown: 'dotted',
};

export interface DiagramRequest {
  readonly seedIds: readonly string[];
  /** Edges away from a seed. 2 when absent. */
  readonly maxDepth?: number;
  /** 40 when absent: more than that cannot be read. */
  readonly maxEntities?: number;
}

export interface DiagramNode {
  readonly id: string;
  readonly name: string;
  readonly type: string;
  readonly status: ClaimStatus;
  readonly seed: boolean;
  /** Edges away from the nearest seed. */
  readonly layer: number;
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
  /** `#` and six hex digits. */
  readonly color: string;
}

export interface DiagramEdge {
  readonly id: string;
  readonly type: string;
  readonly status: ClaimStatus;
  readonly from: string;
  readonly to: string;
  readonly line: EdgeLine;
  /** Where the line starts, bends and ends: an SVG cubic curve. */
  readonly curve: readonly [number, number, number, number, number, number, number, number];
}

export interface Diagram {
  readonly nodes: readonly DiagramNode[];
  readonly edges: readonly DiagramEdge[];
  readonly width: number;
  readonly height: number;
  readonly limits: { readonly maxDepth: number; readonly maxEntities: number };
  /** Empty `limitsHit` means everything reachable from the seeds is drawn. */
  readonly cut: {
    readonly limitsHit: readonly LimitName[];
    /** Entities one step beyond what is drawn. */
    readonly frontier: readonly string[];
  };
}

const NODE_WIDTH = 200;
const NODE_HEIGHT = 46;
const GAP_X = 110;
const GAP_Y = 14;
const PADDING = 16;
/** How far a curve between two nodes of one column swings out. */
const SWING = 46;

const DEFAULT_DEPTH = 2;
const DEFAULT_ENTITIES = 40;
const MAX_SEEDS = 50;

const FALLBACK_COLOR = '#5b6570';
const CORE_COLORS: Readonly<Record<string, string>> = {
  project: '#1f4e79',
  component: '#2f6f8f',
  resource: '#4a6fa5',
  configuration: '#6b7a8f',
  requirement: '#2e7d5b',
  decision: '#7a4fa3',
  constraint: '#8a6d1f',
  risk: '#a8442e',
  issue: '#8f4a6b',
};

function colorOf(lookup: Lookup, entity: EntityRecord): string {
  const hinted = lookup.typeInfo(entity.type)?.visualization?.color;
  if (hinted !== undefined && /^#[0-9a-f]{6}$/.test(hinted)) return hinted;
  return CORE_COLORS[lookup.coreTypeOf(entity.type) ?? ''] ?? FALLBACK_COLOR;
}

/**
 * Where the diagram of a whole project starts: its projects, or failing those, whatever
 * contains other things and is contained in nothing.
 */
export function overviewSeeds(lookup: Lookup): string[] {
  const projects = lookup.entitiesOfCoreType('project');
  return (projects.length > 0 ? projects : containmentRoots(lookup))
    .map((entity) => entity.id)
    .slice(0, MAX_SEEDS);
}

/**
 * The structure around some entities as a drawing: nodes in columns by their distance from the
 * seeds, and the edges between them. What is drawn is what the bounded walk includes, so the
 * diagram has the limits of every other view and says when one of them cut it.
 */
export function diagramOf(lookup: Lookup, request: DiagramRequest): Diagram | undefined {
  const maxDepth = request.maxDepth ?? DEFAULT_DEPTH;
  const maxEntities = request.maxEntities ?? DEFAULT_ENTITIES;
  const context = contextFor(lookup, {
    question: 'structure',
    seedIds: request.seedIds.slice(0, MAX_SEEDS),
    // Evidence is not drawn, and the budget of a prompt is not the budget of a drawing.
    limits: { maxDepth, maxEntities, maxEvidence: 0, maxTokens: 200_000 },
  });
  if (!context) return undefined;

  const seeds = new Set(context.seeds.map((seed) => seed.id));
  const layerOf = new Map([...seeds].map((id) => [id, 0]));
  const queue = [...seeds];
  for (const current of queue) {
    for (const edge of context.relationships) {
      const other = edge.from === current ? edge.to : edge.to === current ? edge.from : undefined;
      if (other === undefined || layerOf.has(other)) continue;
      layerOf.set(other, (layerOf.get(current) ?? 0) + 1);
      queue.push(other);
    }
  }

  // Columns keep the order of the walk, which puts an entity near what led to it.
  const columns: EntityRecord[][] = [];
  for (const entity of context.entities) {
    const layer = layerOf.get(entity.id) ?? 0;
    (columns[layer] ??= []).push(entity);
  }
  const tallest = Math.max(...columns.map((column) => column.length));
  const heightOf = (count: number): number => count * NODE_HEIGHT + (count - 1) * GAP_Y;

  const nodes = new Map<string, DiagramNode>();
  columns.forEach((column, layer) => {
    const top = PADDING + (heightOf(tallest) - heightOf(column.length)) / 2;
    column.forEach((entity, row) => {
      nodes.set(entity.id, {
        id: entity.id,
        name: entity.name,
        type: entity.type,
        status: entity.status,
        seed: seeds.has(entity.id),
        layer,
        x: PADDING + SWING + layer * (NODE_WIDTH + GAP_X),
        y: Math.round(top + row * (NODE_HEIGHT + GAP_Y)),
        width: NODE_WIDTH,
        height: NODE_HEIGHT,
        color: colorOf(lookup, entity),
      });
    });
  });

  const edges = context.relationships.flatMap((edge): DiagramEdge[] => {
    const from = nodes.get(edge.from);
    const to = nodes.get(edge.to);
    if (!from || !to) return [];
    const middle = (node: DiagramNode): number => node.y + node.height / 2;
    let curve: DiagramEdge['curve'];
    if (from.layer === to.layer) {
      // Both ends on the left side of the column, the line swinging out between them.
      const out = from.x - SWING;
      curve = [from.x, middle(from), out, middle(from), out, middle(to), to.x, middle(to)];
    } else {
      const forward = to.layer > from.layer;
      const start = forward ? from.x + from.width : from.x;
      const end = forward ? to.x : to.x + to.width;
      const bend = (end - start) / 2;
      curve = [
        start,
        middle(from),
        start + bend,
        middle(from),
        end - bend,
        middle(to),
        end,
        middle(to),
      ];
    }
    return [
      {
        id: edge.id,
        type: edge.type,
        status: edge.status,
        from: edge.from,
        to: edge.to,
        line: LINE_BY_STATUS[edge.status],
        curve,
      },
    ];
  });

  return {
    nodes: [...nodes.values()],
    edges,
    width: PADDING * 2 + SWING + columns.length * NODE_WIDTH + (columns.length - 1) * GAP_X,
    height: PADDING * 2 + heightOf(tallest),
    limits: { maxDepth, maxEntities },
    cut: {
      limitsHit: context.truncation.limitsHit.filter((limit) => limit !== 'maxEvidence'),
      frontier: context.truncation.frontier,
    },
  };
}
