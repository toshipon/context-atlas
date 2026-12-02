import type { IconElement, IconShape } from '../data.ts';
import type { Diagram, DiagramEdge, DiagramNode } from '../diagram.ts';
import type { Words } from '../i18n/index.ts';
import type { Lookup } from '../lookup.ts';
import { hrefOf } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { entityRef } from './common.ts';
import { statusGlyph } from './icons.ts';

const DASHES = { solid: undefined, dashed: '7 4', dotted: '2 4' } as const;
const NAME_LENGTH = 22;

const shorten = (text: string, length: number): string =>
  text.length > length ? `${text.slice(0, length - 1)}…` : text;

/** Width of the band at the left of a box, in the colour of the entity's type. */
const BAND = 5;
const GLYPH = 12;

/**
 * An entity as a box that is a link: a band in the colour of its type, the shape of its status,
 * its name and its type. The edge of the box is drawn in the line of the status by the style
 * sheet.
 */
/**
 * What of an icon is drawn: the elements and attributes that make shapes, and a paint only when
 * it is a colour or a gradient of the same icon. The document was written to hold nothing else
 * (`internal/svgicon`); this is the same list again, for a page that holds more.
 */
const ICON_TAGS = new Set([
  'g',
  'defs',
  'path',
  'rect',
  'circle',
  'ellipse',
  'line',
  'polyline',
  'polygon',
  'linearGradient',
  'radialGradient',
  'stop',
]);
const ICON_ATTRIBUTES = new Set([
  'd',
  'x',
  'y',
  'x1',
  'y1',
  'x2',
  'y2',
  'cx',
  'cy',
  'r',
  'rx',
  'ry',
  'fx',
  'fy',
  'width',
  'height',
  'points',
  'offset',
  'fill',
  'stroke',
  'stop-color',
  'stroke-width',
  'opacity',
  'fill-opacity',
  'stroke-opacity',
  'stop-opacity',
  'stroke-miterlimit',
  'stroke-linecap',
  'stroke-linejoin',
  'fill-rule',
  'clip-rule',
  'gradientUnits',
  'spreadMethod',
  'transform',
  'gradientTransform',
  'id',
]);
const ICON_VALUE = /^[#\w.,%+\-\s]*$/;
/** A value with parentheses: a transform, a gradient of the icon, or a colour. */
const ICON_CALL =
  /^(url\(#[\w.-]+\)|rgba?\([\d.,\s%]+\)|((matrix|translate|scale|rotate|skewX|skewY)\s*\([\d.eE,+\-\s]*\)[\s,]*)+)$/;
const ICON_SIZE = 20;

function iconElements(elements: readonly IconElement[]): VElement[] {
  return elements.flatMap((element) => {
    if (!ICON_TAGS.has(element.tag)) return [];
    const attrs: Record<string, string> = {};
    for (const [name, value] of Object.entries(element.attrs)) {
      if (ICON_ATTRIBUTES.has(name) && (ICON_VALUE.test(value) || ICON_CALL.test(value))) {
        attrs[name] = value;
      }
    }
    return [h(element.tag, attrs, iconElements(element.children))];
  });
}

function iconView(icon: IconShape, x: number, y: number): VElement {
  return h(
    'svg',
    {
      class: 'node__icon',
      x,
      y,
      width: ICON_SIZE,
      height: ICON_SIZE,
      viewBox: icon.viewBox,
      'aria-hidden': 'true',
    },
    iconElements(icon.elements),
  );
}

function nodeView(words: Words, node: DiagramNode, icon: IconShape | undefined): VElement {
  const label = words.diagram.node(node.name, node.type, words.status[node.status]);
  const left = node.x + BAND + 9 + (icon ? ICON_SIZE + 6 : 0);
  return h(
    'a',
    {
      href: hrefOf({ page: 'entity', id: node.id }),
      'data-node': node.id,
      'data-ref': node.id,
      'data-status': node.status,
      'aria-label': label,
    },
    h('title', {}, label),
    h('rect', {
      class: `node node--${node.status}${node.seed ? ' node--seed' : ''}`,
      x: node.x,
      y: node.y,
      width: node.width,
      height: node.height,
      rx: 6,
    }),
    h('rect', {
      class: 'node__band',
      x: node.x + 3,
      y: node.y + 3,
      width: BAND,
      height: node.height - 6,
      rx: 2,
      fill: node.color,
    }),
    icon ? iconView(icon, node.x + BAND + 8, node.y + (node.height - ICON_SIZE) / 2) : [],
    statusGlyph(node.status, { x: node.x + node.width - GLYPH - 8, y: node.y + 8 }),
    h(
      'text',
      { x: left, y: node.y + 19, 'font-size': 13, class: 'node__name' },
      shorten(node.name, icon ? NAME_LENGTH - 4 : NAME_LENGTH),
    ),
    h(
      'text',
      { x: left, y: node.y + 36, 'font-size': 11, class: 'node__type' },
      shorten(node.type, icon ? NAME_LENGTH - 4 : NAME_LENGTH),
    ),
  );
}

/** Where the label of an edge is written, and from which side of that point. */
interface LabelSpot {
  readonly x: number;
  readonly y: number;
  readonly anchor: 'start' | 'middle' | 'end';
}

const LABEL_SIZE = 10;
/** Between a box and the label of a line that enters it. */
const LABEL_GAP = 9;
/** What a label needs: its height, and its width for each character of the monospaced face. */
const LABEL_HEIGHT = LABEL_SIZE + 2;
const LABEL_ADVANCE = LABEL_SIZE * 0.62;

/**
 * A place for the label of every edge. Lines that leave one box together run over each other
 * near it and come apart towards their other ends, so a label is written just above its line
 * where the line enters a box, at the end where fewer lines meet. A label that would still be
 * written over an earlier one moves down a line.
 */
function labelSpots(diagram: Diagram): {
  readonly spots: ReadonlyMap<string, LabelSpot>;
  /** How far left of the drawing the longest label starts. 0 when none does. */
  readonly overhang: number;
} {
  const sideOf = (edge: DiagramEdge, end: 'from' | 'to'): string => {
    const [x1, , , , , , x2] = edge.curve;
    const outward = end === 'from' ? x2 > x1 : x1 > x2;
    return `${end === 'from' ? edge.from : edge.to} ${outward ? 'right' : 'left'}`;
  };
  const between = diagram.edges.filter((edge) => edge.curve[0] !== edge.curve[6]);
  const meeting = new Map<string, number>();
  for (const edge of between) {
    for (const end of ['from', 'to'] as const) {
      meeting.set(sideOf(edge, end), (meeting.get(sideOf(edge, end)) ?? 0) + 1);
    }
  }

  const taken: { left: number; right: number; y: number }[] = [];
  const spots = new Map<string, LabelSpot>();
  for (const edge of diagram.edges) {
    const [x1, y1, , , , , x2, y2] = edge.curve;
    let spot: LabelSpot;
    if (x1 === x2) {
      // Between two boxes of one column the line swings out to the left. Its label ends just
      // before the column: at the middle of the line it would be under a box.
      spot = { x: x1 - LABEL_GAP, y: (y1 + y2) / 2 - 4, anchor: 'end' };
    } else {
      const atStart =
        (meeting.get(sideOf(edge, 'from')) ?? 0) <= (meeting.get(sideOf(edge, 'to')) ?? 0);
      const [x, y, towards] = atStart ? [x1, y1, x2] : [x2, y2, x1];
      spot =
        towards > x
          ? { x: x + LABEL_GAP, y: y - 5, anchor: 'start' }
          : { x: x - LABEL_GAP, y: y - 5, anchor: 'end' };
    }
    const width = edge.type.length * LABEL_ADVANCE;
    const left =
      spot.anchor === 'start'
        ? spot.x
        : spot.anchor === 'end'
          ? spot.x - width
          : spot.x - width / 2;
    let { y } = spot;
    while (
      taken.some(
        (other) =>
          left < other.right && other.left < left + width && Math.abs(other.y - y) < LABEL_HEIGHT,
      )
    ) {
      y += LABEL_HEIGHT;
    }
    taken.push({ left, right: left + width, y });
    spots.set(edge.id, { ...spot, y });
  }
  return { spots, overhang: Math.max(0, Math.ceil(2 - Math.min(...taken.map((at) => at.left)))) };
}

function edgeView(words: Words, edge: DiagramEdge, label: LabelSpot | undefined): VElement {
  const [x1, y1, c1x, c1y, c2x, c2y, x2, y2] = edge.curve;
  return h(
    'g',
    { 'data-edge': edge.id, 'data-status': edge.status, 'data-line': edge.line },
    h('title', {}, words.diagram.edge(edge.type, words.status[edge.status])),
    h('path', {
      class: `edge edge--${edge.line} edge--${edge.status}`,
      d: ['M', x1, y1, 'C', c1x, c1y, c2x, c2y, x2, y2].join(' '),
      fill: 'none',
      'stroke-width': 1.5,
      'stroke-dasharray': DASHES[edge.line],
      'marker-end': 'url(#arrow)',
    }),
    label &&
      h(
        'text',
        {
          x: label.x,
          y: label.y,
          'text-anchor': label.anchor,
          'font-size': LABEL_SIZE,
          class: 'edge__label',
        },
        edge.type,
      ),
  );
}

const LEGEND: readonly (keyof typeof DASHES)[] = ['solid', 'dashed', 'dotted'];

/** The diagram as a drawing, with what its lines mean and what a limit left out. */
export function diagramView(lookup: Lookup, diagram: Diagram | undefined): Child {
  const { words } = lookup;
  if (!diagram) return h('p', { class: 'notice' }, words.diagram.nothing);
  const { cut, limits } = diagram;
  const beyond = cut.frontier.flatMap((id) => lookup.entity(id) ?? []);
  const labels = labelSpots(diagram);
  // Room at the left for a label that starts before the first column.
  const width = diagram.width + labels.overhang;
  return [
    h(
      'div',
      { class: 'diagram' },
      h(
        'svg',
        {
          viewBox: `${String(-labels.overhang)} 0 ${String(width)} ${String(diagram.height)}`,
          width,
          height: diagram.height,
          // A group, not an image: its boxes are links and must stay reachable.
          role: 'group',
          'aria-label': words.diagram.label,
        },
        h(
          'defs',
          {},
          h(
            'marker',
            {
              id: 'arrow',
              viewBox: '0 0 10 10',
              refX: 9,
              refY: 5,
              markerWidth: 7,
              markerHeight: 7,
              orient: 'auto',
            },
            h('path', { d: 'M 0 0 L 10 5 L 0 10 z', class: 'arrowhead' }),
          ),
        ),
        diagram.edges.map((edge) => edgeView(words, edge, labels.spots.get(edge.id))),
        diagram.nodes.map((node) => nodeView(words, node, lookup.iconOf(node.id))),
      ),
    ),
    h(
      'p',
      { class: 'legend' },
      LEGEND.map((line) =>
        h(
          'span',
          { class: 'legend__item' },
          h(
            'svg',
            {
              width: 34,
              height: 10,
              viewBox: '0 0 34 10',
              class: 'legend__line',
              'aria-hidden': 'true',
            },
            h('path', {
              class: `edge edge--${line}`,
              d: 'M 0 5 L 34 5',
              'stroke-width': 1.5,
              'stroke-dasharray': DASHES[line],
            }),
          ),
          words.diagram[line],
        ),
      ),
      h(
        'span',
        { class: 'legend__item' },
        h(
          'svg',
          { width: 26, height: 14, viewBox: '0 0 26 14', 'aria-hidden': 'true' },
          h('rect', { class: 'node node--seed', x: 2, y: 2, width: 22, height: 10, rx: 3 }),
        ),
        words.diagram.start,
      ),
    ),
    h(
      'p',
      { class: 'notice', 'data-diagram-cut': cut.limitsHit.join(' ') },
      cut.limitsHit.length === 0
        ? words.diagram.complete(diagram.nodes.length, diagram.edges.length)
        : words.diagram.cut(
            words.list(cut.limitsHit.map((limit) => words.limit[limit])),
            limits.maxDepth,
            limits.maxEntities,
            diagram.nodes.length,
            cut.frontier.length,
          ),
    ),
    beyond.length > 0 &&
      h(
        'details',
        { class: 'more' },
        h('summary', {}, words.diagram.further),
        h(
          'p',
          {},
          beyond.slice(0, 60).map((entity) => [entityRef(words, entity), ' ']),
        ),
      ),
  ];
}
