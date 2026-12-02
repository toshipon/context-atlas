import type { WikiArchitectureJson, WikiFlowJson, WikiLayerNamed, WikiRole } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { componentHrefOfKey } from './architecture.ts';
import { statusGlyph } from './icons.ts';
import { arrangeRows, pathsOfLines, standingOf } from './wikilayout.ts';

/**
 * The diagrams of the wiki (ADR 0039), drawn here from the records the data document holds: the
 * system by its layers, from those who use it down to what supports the rest; a flow as messages
 * between its participants; a flow as its steps. Nothing is drawn that a record does not name,
 * and nothing is loaded: each is an SVG element of the page.
 */

/** Characters of a label as they are measured: a wide one counts as one, a narrow one less. */
function widthOf(text: string, size: number): number {
  let width = 0;
  for (const character of text) {
    const code = character.codePointAt(0) ?? 0;
    width += code > 0x2e7f ? size : code === 0x20 ? size * 0.32 : size * 0.58;
  }
  return width;
}

/** A label cut to a width, with an ellipsis when it was cut. */
function fit(text: string, size: number, width: number): string {
  if (widthOf(text, size) <= width) return text;
  let out = '';
  for (const character of text) {
    if (widthOf(`${out}${character}…`, size) > width) break;
    out += character;
  }
  return `${out}…`;
}

const BOX_W = 150;
/**
 * The boxes of the containers and the gap between them: six to a row in the width a figure has
 * (ADR 0049), so that the drawing is not shrunk.
 */
const CBOX_W = 108;
const CGAP_X = 8;
/** Where the boxes of the containers begin, and the room over a row for the name of its layer. */
const CLEFT = 8;
const CAPTION = 18;
/** Room the words of a line keep from other words and from boxes. */
const WORDS_CLEAR = 6;
const BOX_H = 50;
const GAP_Y = 64;
const LABEL_SIZE = 13;
const DETAIL_SIZE = 11;
const ARROW_SIZE = 11;

interface Placed {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly row: number;
  readonly line: number;
}

/**
 * The name of a box on one line, or on two when it is too long for one (決済・カードの外部サービス
 * （2）): cut after の or ・ nearest the middle, else in the middle.
 */
function nameLines(name: string, boxWidth = BOX_W): string[] {
  if (widthOf(name, LABEL_SIZE) <= boxWidth - 12) return [name];
  // On one line a size smaller, rather than broken in a word (ADR 0049).
  if (widthOf(name, LABEL_SIZE - 2) <= boxWidth - 6) return [name];
  const characters = Array.from(name);
  let cut = Math.ceil(characters.length / 2);
  let best = Infinity;
  characters.forEach((character, at) => {
    if (
      (character === 'の' ||
        character === '・' ||
        character === ' ' ||
        character === '.' ||
        character === '_' ||
        character === '/') &&
      Math.abs(at + 1 - characters.length / 2) < best
    ) {
      best = Math.abs(at + 1 - characters.length / 2);
      cut = at + 1;
    }
  });
  const lines = [characters.slice(0, cut).join('').trim(), characters.slice(cut).join('').trim()];
  // A size smaller when a line does not fit at the size of two lines.
  const size = lines.every((line) => widthOf(line, LABEL_SIZE - 1) <= boxWidth - 10)
    ? LABEL_SIZE - 1
    : LABEL_SIZE - 2;
  return lines.map((line) => fit(line, size, boxWidth - 6));
}

/**
 * A detail cut to a width: a path keeps its end (…/envs/dev), where paths differ, rather than
 * its start, where they are the same.
 */
function fitDetail(text: string, size: number, width: number): string {
  if (!text.includes('/') || widthOf(text, size) <= width) return fit(text, size, width);
  const parts = text.split('/');
  for (let from = 1; from < parts.length; from++) {
    const tail = `…/${parts.slice(from).join('/')}`;
    if (widthOf(tail, size) <= width) return tail;
  }
  return fit(`…/${parts[parts.length - 1] ?? ''}`, size, width);
}

const ADDRESS = /^([A-Za-z][A-Za-z0-9]*_[A-Za-z0-9_]+)\.([A-Za-z0-9_-]+)$/;

/**
 * A kind too wide for a box loses its first words, never a part of one: `…firewall_policy` of
 * `web_application_firewall_policy` (ADR 0125).
 */
function fitWords(kind: string, size: number, width: number): string {
  if (widthOf(kind, size) <= width) return kind;
  const words = kind.split('_');
  for (let from = 1; from < words.length; from++) {
    const tail = `…${words.slice(from).join('_')}`;
    if (widthOf(tail, size) <= width) return tail;
  }
  return fit(`…${words[words.length - 1] ?? kind}`, size, width);
}

/**
 * The lines a box of a resource says in a drawing (2026-11-30 interviews): its type and its own
 * name in the order of its address (`aws_security_group` and `.db`; the seventh interviews), so
 * that a group named for the database is not read as the database (ADR 0125). A type too wide
 * loses its first words. Any other box says its name on one line or two. Its full name is its
 * title.
 */
function drawnLines(
  lookup: Lookup,
  box: WikiArchitectureJson['boxes'][number],
  boxWidth: number,
): string[] {
  const name = boxName(lookup, box);
  const address = box.kind === undefined ? ADDRESS.exec(name) : null;
  if (address === null) return nameLines(name, boxWidth);
  const type = address[1] ?? name;
  return [
    fitWords(type, LABEL_SIZE - 2, boxWidth - 4),
    fit(`.${address[2] ?? name}`, LABEL_SIZE - 1, boxWidth - 6),
  ];
}

/** The size the lines of a name are drawn at in a box of this width. */
function nameSize(lines: readonly string[], boxWidth: number): number {
  if (lines.length === 2) {
    return lines.every((line) => widthOf(line, LABEL_SIZE - 1) <= boxWidth - 10)
      ? LABEL_SIZE - 1
      : LABEL_SIZE - 2;
  }
  return widthOf(lines[0] ?? '', LABEL_SIZE) <= boxWidth - 12 ? LABEL_SIZE : LABEL_SIZE - 2;
}

const round = (value: number): string => String(Math.round(value * 10) / 10);

function marker(id: string): VElement {
  // The head at the end of a line, and one at its start for a line that goes both ways.
  const head = (markerId: string, orient: string): VElement =>
    h(
      'marker',
      {
        id: markerId,
        viewBox: '0 0 10 10',
        refX: 9,
        refY: 5,
        markerWidth: 7,
        markerHeight: 7,
        orient,
      },
      h('path', { d: 'M0,0 L10,5 L0,10 z', class: 'wiki-diagram__head' }),
    );
  return h('defs', {}, head(id, 'auto'), head(`${id}-start`, 'auto-start-reverse'));
}

/** Whether a role is of the system, inside its boundary: neither those who use it nor outside. */
const insideSystem = (role: WikiRole): boolean => role !== 'users' && role !== 'external';

/**
 * The systems outside that no part of the system reaches, only those who use it (an app store a
 * client pays through): drawn beside them, not below the system (ADR 0045).
 */
function reachedByUsersOnly(architecture: WikiArchitectureJson, only = true): Set<string> {
  const roleOf = new Map(
    architecture.boxes.map((box) => [
      box.id,
      architecture.layers.find((layer) => layer.id === box.layer)?.role ?? 'other',
    ]),
  );
  const reached = new Set<string>();
  const bySystem = new Set<string>();
  for (const arrow of architecture.arrows) {
    for (const [one, other] of [
      [arrow.from, arrow.to],
      [arrow.to, arrow.from],
    ] as const) {
      if (roleOf.get(one) !== 'external') continue;
      if (roleOf.get(other) === 'users') reached.add(one);
      else if (other === 'system' || insideSystem(roleOf.get(other) ?? 'other')) bySystem.add(one);
    }
  }
  return new Set([...reached].filter((id) => !only || !bySystem.has(id)));
}

/** What a layer is called: the title its document gives it, or the name of its role. */
export function layerName(
  lookup: Lookup,
  layer: { readonly role: WikiRole; readonly title?: string; readonly named?: WikiLayerNamed },
): string {
  if (layer.title !== undefined) return layer.title;
  return layer.named === undefined
    ? lookup.words.wiki.role[layer.role]
    : lookup.words.wiki.layerNamed[layer.named];
}

/** The name of a box: its label, with how many it stands for (ADR 0040). */
export function boxName(lookup: Lookup, box: WikiArchitectureJson['boxes'][number]): string {
  // A box of several of one kind is named by the kind, in the words of the page (ADR 0042).
  const label =
    box.kind === undefined
      ? box.label
      : box.kind.startsWith('layer:')
        ? lookup.words.wiki.role[box.kind.slice('layer:'.length) as WikiRole]
        : box.kind in lookup.words.wiki.kindOfParts
          ? lookup.words.wiki.kindOfParts[box.kind as keyof typeof lookup.words.wiki.kindOfParts]
          : box.label;
  return box.members !== undefined && box.members > 1
    ? lookup.words.wiki.grouped(label, box.members)
    : label;
}

/**
 * The words of a rule said on a line, on one line where they fit and otherwise on two, broken
 * before the name of the rule (`TCP 5432・` and `aws_security_group.db が許可`), each cut to the
 * width.
 */
function wordsOfARule(said: string, rule: string, width: number): string[] {
  if (widthOf(said, ARROW_SIZE) <= width) return [said];
  const at = rule === '' ? -1 : said.indexOf(rule);
  if (at <= 0) return [fit(said, ARROW_SIZE, width)];
  return [said.slice(0, at), said.slice(at)].map((text) => fit(text, ARROW_SIZE, width));
}

/**
 * Whether the sources contradict the record a box stands for, or one of its settings: a claim or
 * a relationship of status conflict about it or a part of it (the seventh interviews).
 */
function contradicted(lookup: Lookup, boxId: string): boolean {
  if (!boxId.startsWith('box:')) return false;
  const id = boxId.slice('box:'.length);
  const parts = lookup
    .relationshipsOf(id)
    .filter((edge) => edge.type === 'part_of' && edge.to === id)
    .map((edge) => edge.from);
  return [id, ...parts].some(
    (one) =>
      lookup.claimsAbout(one).some((claim) => claim.status === 'conflict') ||
      lookup.relationshipsOf(one).some((edge) => edge.status === 'conflict'),
  );
}

/** A rule that lets in what it names, of any vocabulary: a type ending in `allows` (ADR 0119). */
export const letsIn = (relation: string): boolean =>
  relation.slice(relation.lastIndexOf(':') + 1) === 'allows';

/** What a rule lets through, as its settings state it: `TCP 5432` (ADR 0125). */
export function letThrough(arrow: WikiArchitectureJson['arrows'][number]): string {
  const protocols = (arrow.protocols ?? []).map((protocol) => protocol.toUpperCase()).join('/');
  return `${protocols} ${(arrow.ports ?? []).join(', ')}`.trim();
}

/** The name of the rule an arrow is said with, as its record names it (ADR 0125). */
export function ruleName(lookup: Lookup, arrow: WikiArchitectureJson['arrows'][number]): string {
  return arrow.rule === undefined ? '' : (lookup.entity(arrow.rule)?.name ?? arrow.rule);
}

/**
 * The words on an arrow: those of the document or the message, the relationships recorded between
 * its ends (ADR 0079), or what it carries. Of a rule said on a line, what it lets through and the
 * rule; of a line of a rule, its word and what it lets through (ADR 0125).
 */
export function arrowWords(
  lookup: Lookup,
  arrow: WikiArchitectureJson['arrows'][number],
): string | undefined {
  if (arrow.label !== undefined) return arrow.label;
  if (arrow.relations !== undefined && arrow.relations.length > 0) {
    const through = letThrough(arrow);
    const said =
      arrow.rule !== undefined
        ? lookup.words.wiki.allowedBy(through, ruleName(lookup, arrow))
        : lookup.words.wiki.relationsSaid(arrow.relations) +
          (through !== '' && arrow.relations.some(letsIn) ? ` ${through}` : '');
    // A line of inferences says it is one, not only by its dash (ADR 0119).
    return said + (arrow.inferred === true ? lookup.words.wiki.inferredNote : '');
  }
  return arrow.carries === undefined ? undefined : lookup.words.wiki.carries[arrow.carries];
}

/**
 * The system by its layers, top to bottom: each layer a row with its name, its boxes side by
 * side (a few to a line), what supports the rest last, framed apart and drawn without arrows.
 * A box of a component opens its page. `compact` leaves out the words of the arrows.
 */
export function architectureDiagram(
  lookup: Lookup,
  architecture: WikiArchitectureJson,
  options: {
    readonly id: string;
    readonly compact?: boolean;
    readonly system?: string;
    /** What the drawing is, for a drawing that is not of the system: `modules` (ADR 0091). */
    readonly diagram?: string;
    /** What a reader of the screen is told the drawing is, for such a drawing. */
    readonly label?: string;
    /** Keep the boxes in the order given, with no search for fewer crossings. */
    readonly ordered?: boolean;
  },
): VElement | null {
  const { words } = lookup;
  if (architecture.boxes.length === 0) return null;
  // The systems outside only those who use the system reach are drawn in their row.
  // A system outside one who uses the system reaches stands beside them, though the system reach it
  // too: its line to them is then short, and the one to the system crosses less (ADR 0049).
  const besideUsers = reachedByUsersOnly(architecture, false);
  const usersLayer = architecture.layers.find((layer) => layer.role === 'users')?.id;
  const rowLayerOf = (box: WikiArchitectureJson['boxes'][number]): string =>
    besideUsers.has(box.id) && usersLayer !== undefined ? usersLayer : box.layer;
  const rows = architecture.layers.filter((layer) =>
    architecture.boxes.some((box) => rowLayerOf(box) === layer.id),
  );
  // As many columns as the longest row and one more, so that a box may stand aside from the lines
  // that pass its row; six at most, past which a row goes on to a further line.
  const rowBoxes = rows.map((layer) =>
    architecture.boxes.filter((box) => rowLayerOf(box) === layer.id).map((box) => box.id),
  );
  // Six columns at most, two more than the longest row, so that the drawing is no wider than a
  // figure (ADR 0049); a row of more boxes goes on to further lines.
  const columns = Math.min(6, Math.max(4, ...rowBoxes.map((row) => row.length + 2)));
  const width = 2 * CLEFT + columns * CBOX_W + (columns - 1) * CGAP_X;
  const shownIds = new Set(rowBoxes.flat());
  const arrows = architecture.arrows.filter(
    (arrow) => shownIds.has(arrow.from) && shownIds.has(arrow.to),
  );
  // The rows in the columns that cross least, as drawn (ADR 0045, 0046).
  const besideOf = new Map(
    [...besideUsers].map((id) => [
      id,
      architecture.arrows.flatMap((arrow) =>
        arrow.from === id ? [arrow.to] : arrow.to === id ? [arrow.from] : [],
      ),
    ]),
  );
  const toArrange = {
    rows: rowBoxes,
    lines: arrows,
    columns,
    besideOf,
    box: { width: CBOX_W, height: BOX_H },
    gap: { x: CGAP_X, y: GAP_Y },
    left: CLEFT,
    top: 16 + CAPTION,
    ...(options.ordered === true ? { searches: 0 } : {}),
  };
  const slots = arrangeRows(toArrange);
  const standing = standingOf(toArrange, slots);
  // Where each line leaves and reaches its boxes, as the arrangement weighed it.
  const paths = pathsOfLines(standing, arrows, { width: CBOX_W, height: BOX_H });
  const placed = new Map<string, Placed>();
  const rowTops: { id: string; top: number; bottom: number; role: WikiRole; title: string }[] = [];
  let y = 16 + CAPTION;
  rows.forEach((layer, row) => {
    const lines = Math.max(1, Math.ceil((slots[row]?.length ?? 0) / columns));
    for (const id of rowBoxes[row] ?? []) {
      const [x, top] = standing.get(id) ?? [0, y];
      placed.set(id, { id, x, y: top, row, line: Math.round((top - y) / (BOX_H + GAP_Y)) });
    }
    rowTops.push({
      id: layer.id,
      top: y,
      bottom: y + lines * (BOX_H + GAP_Y) - GAP_Y,
      role: layer.role,
      title: layerName(lookup, layer),
    });
    y += lines * (BOX_H + GAP_Y);
  });
  const height = y - GAP_Y + 20;
  const markerId = `${options.id}-head`;
  // A box by the name a reader is shown of it; the small drawing names no words of an arrow.
  const nameOfBox = (id: string): string => {
    const box = architecture.boxes.find((candidate) => candidate.id === id);
    return box === undefined ? '' : boxName(lookup, box);
  };
  // What words of a line must keep clear of: other words, the boxes, the names of the layers, by
  // WORDS_CLEAR at least, so that none reads as one with another (ADR 0049).
  const labels: { x: number; y: number; w: number }[] = rowTops.map((row) => ({
    x: CLEFT + 2 + widthOf(row.title, 11) / 2,
    y: row.top - 10,
    w: widthOf(row.title, 11) + 4,
  }));
  // The name of the boundary of the system, over its frame on the right.
  const firstInside = rowTops.find((row) => insideSystem(row.role) && row.role !== 'support');
  if (firstInside !== undefined && rowTops.some((row) => !insideSystem(row.role))) {
    const name = words.wiki.systemBoundary(options.system ?? words.wiki.theSystem);
    const w = widthOf(name, 11) + 4;
    labels.push({ x: width - 8 - w / 2, y: firstInside.top - CAPTION - 18, w });
  }
  const free = (x: number, y: number, w: number): boolean =>
    x - w / 2 >= 2 &&
    x + w / 2 <= width - 2 &&
    labels.every(
      (other) =>
        Math.abs(other.x - x) >= (other.w + w) / 2 + WORDS_CLEAR ||
        Math.abs(other.y - y) >= 15 + WORDS_CLEAR,
    ) &&
    [...placed.values()].every(
      (box) =>
        x + w / 2 <= box.x - WORDS_CLEAR ||
        x - w / 2 >= box.x + CBOX_W + WORDS_CLEAR ||
        y + 7 <= box.y - WORDS_CLEAR ||
        y - 8 >= box.y + BOX_H + WORDS_CLEAR,
    );
  const wordsOnArrows: VElement[] = [];
  const drawnArrows = arrows.map((arrow) => {
    const a = placed.get(arrow.from) as Placed;
    const b = placed.get(arrow.to) as Placed;
    // Straight, from the side of the box it leaves to the side of the box it reaches, as the
    // arrangement weighed it (ADR 0045, 0046).
    const points = paths[arrows.indexOf(arrow)] ?? [
      [a.x, a.y],
      [b.x, b.y],
    ];
    const from = points[0] as readonly [number, number];
    const to = points[points.length - 1] as readonly [number, number];
    const d = points
      .map((point, n) => `${n === 0 ? 'M' : 'L'}${round(point[0])},${round(point[1])}`)
      .join(' ');
    // The words on its last stretch: a trunk is shared, the stretch after the fork is its own.
    const last = points[points.length - 2] ?? from;
    const along = (t: number): readonly [number, number] => [
      last[0] + (to[0] - last[0]) * t,
      last[1] + (to[1] - last[1]) * t,
    ];
    const said = arrowWords(lookup, arrow);
    // The words on the line are those of its title and of the wiki (the seventh interviews): of
    // a rule, what it lets through and the rule, on two lines where one is too wide (ADR 0125).
    const shown =
      said === undefined
        ? undefined
        : arrow.rule === undefined
          ? [fit(said, ARROW_SIZE, CBOX_W - 10)]
          : wordsOfARule(said, ruleName(lookup, arrow), CBOX_W * 2 + 24);
    const labelWidth =
      shown === undefined ? 0 : Math.max(...shown.map((text) => widthOf(text, ARROW_SIZE))) + 8;
    const labelLines = shown?.length ?? 1;
    // Where on its line the words go: the nearest place to its middle that no other words and no
    // box take, on the line or just beside it; nowhere, when there is no such place: the words are
    // then in its title and in the list of connections (ADR 0047).
    const places: (readonly [number, number])[] =
      a.y === b.y
        ? [0.5, 0.3, 0.7].flatMap((t) => {
            const [x] = along(t);
            // Over the row, or under it, and a little to either side.
            return [0, -30, 30].flatMap((shift) =>
              [
                a.y - 8,
                a.y - 24,
                a.y + BOX_H + 10,
                a.y + BOX_H + 26,
                a.y - 40,
                a.y + BOX_H + 42,
              ].map((y) => [x + shift, y] as const),
            );
          })
        : [0.5, 0.35, 0.65, 0.25, 0.75, 0.15, 0.85, 0.1, 0.9].flatMap((t) => {
            const [x, y] = along(t);
            // On the line, or just beside it to either side, a little higher or lower.
            return [0, labelWidth / 2 + 4, -(labelWidth / 2 + 4)].flatMap((shift) =>
              [0, -12, 12].map((lift) => [x + shift, y + lift] as const),
            );
          });
    const place = places.find(
      ([x, y]) => free(x, y, labelWidth) && (labelLines === 1 || free(x, y + 13, labelWidth)),
    );
    const [mx, my] = place ?? [0, 0];
    const wordsShown = shown !== undefined && place !== undefined && !options.compact;
    if (wordsShown) {
      labels.push({ x: mx, y: my, w: labelWidth });
      if (labelLines > 1) labels.push({ x: mx, y: my + 13, w: labelWidth });
    }
    const line = h(
      'g',
      {
        class: 'wiki-diagram__arrow',
        'data-arrow': `${arrow.from} ${arrow.to}`,
        'data-from': arrow.from,
        'data-to': arrow.to,
        // Worked out by what it reaches, or standing for inferred relationships only (ADR 0091).
        'data-inferred':
          (arrow.inferred === true ||
            (arrow.carries !== undefined &&
              arrow.label === undefined &&
              (arrow.relations ?? []).length === 0)) &&
          'true',
        'data-relations': arrow.relations !== undefined && arrow.relations.join(' '),
      },
      h(
        'title',
        {},
        `${nameOfBox(arrow.from)} → ${nameOfBox(arrow.to)}${said === undefined || options.compact ? '' : `: ${said}`}`,
      ),
      h('path', {
        d,
        class: 'wiki-diagram__line',
        'marker-end': `url(#${markerId})`,
        'marker-start': arrow.both === true && `url(#${markerId}-start)`,
      }),
    );
    if (wordsShown) {
      wordsOnArrows.push(
        h(
          'g',
          { class: 'wiki-diagram__words', 'data-words': `${arrow.from} ${arrow.to}` },
          h('rect', {
            class: 'wiki-diagram__label-back',
            x: round(mx - labelWidth / 2),
            y: round(my - 8),
            width: round(labelWidth),
            height: 15 + 13 * (labelLines - 1),
            rx: 3,
          }),
          shown.map((text, n) =>
            h(
              'text',
              {
                class: 'wiki-diagram__label',
                x: round(mx),
                y: round(my + 3 + 13 * n),
                'text-anchor': 'middle',
                'font-size': ARROW_SIZE,
              },
              text,
            ),
          ),
        ),
      );
    }
    return line;
  });
  const boxes = architecture.boxes.flatMap((box) => {
    const at = placed.get(box.id);
    if (at === undefined) return [];
    const layer = architecture.layers.find((candidate) => candidate.id === box.layer);
    const href =
      box.component === undefined ? undefined : componentHrefOfKey(lookup, box.component);
    const disputed = contradicted(lookup, box.id);
    const body: Child[] = [
      h(
        'title',
        {},
        (box.detail === undefined
          ? boxName(lookup, box)
          : `${boxName(lookup, box)} (${box.detail})`) +
          (disputed ? lookup.words.wiki.contradictedBox : ''),
      ),
      h('rect', {
        class: 'wiki-diagram__box',
        x: round(at.x),
        y: round(at.y),
        width: CBOX_W,
        height: BOX_H,
        rx: 6,
      }),
      disputed && statusGlyph('conflict', { x: round(at.x + CBOX_W - 15), y: round(at.y + 3) }),
      drawnLines(lookup, box, CBOX_W).map((line, n, lines) =>
        h(
          'text',
          {
            class: 'wiki-diagram__name',
            x: round(at.x + CBOX_W / 2),
            y: round(
              at.y +
                (lines.length === 2 ? 16 + n * 14 : box.detail === undefined ? BOX_H / 2 + 5 : 21),
            ),
            'text-anchor': 'middle',
            'font-size': nameSize(lines, CBOX_W),
          },
          line,
        ),
      ),
      box.detail !== undefined &&
        h(
          'text',
          {
            class: 'wiki-diagram__detail',
            x: round(at.x + CBOX_W / 2),
            y: round(at.y + (drawnLines(lookup, box, CBOX_W).length === 2 ? 45 : 38)),
            'text-anchor': 'middle',
            'font-size': DETAIL_SIZE,
          },
          fitDetail(box.detail, DETAIL_SIZE, CBOX_W - 12),
        ),
    ];
    return [
      h(
        'g',
        {
          class: 'wiki-diagram__part',
          'data-box': box.id,
          'data-conflict': disputed && 'true',
          'data-role': layer?.role ?? 'other',
          'data-label': box.kind === undefined ? box.label : `kind:${box.kind}`,
        },
        href === undefined ? body : h('a', { href }, body),
      ),
    ];
  });
  // The boundary of the system around its rows, those who use it above, the systems outside below.
  const inside = rowTops.filter((row) => insideSystem(row.role) && row.role !== 'support');
  const first = inside[0];
  const last = inside[inside.length - 1];
  const boundary =
    first !== undefined &&
    last !== undefined &&
    rowTops.some((row) => !insideSystem(row.role)) &&
    h(
      'g',
      { class: 'wiki-diagram__boundary', 'data-boundary': 'system' },
      h('rect', {
        class: 'wiki-diagram__boundary-frame',
        x: 1,
        y: round(first.top - CAPTION - 10),
        width: width - 2,
        height: round(last.bottom - first.top + CAPTION + 16),
        rx: 10,
      }),
      h(
        'text',
        {
          class: 'wiki-diagram__boundary-name',
          // On the right, over the frame, as no words of a line are drawn there.
          x: width - 8,
          y: round(first.top - CAPTION - 14),
          'text-anchor': 'end',
          'font-size': 11,
        },
        words.wiki.systemBoundary(options.system ?? words.wiki.theSystem),
      ),
    );
  const frames = rowTops.map((row) =>
    h(
      'g',
      { class: 'wiki-diagram__layer', 'data-layer': row.role },
      h('rect', {
        class:
          row.role === 'support'
            ? 'wiki-diagram__band wiki-diagram__band--aside'
            : 'wiki-diagram__band',
        x: 4,
        y: round(row.top - CAPTION - 4),
        width: width - 8,
        height: round(row.bottom - row.top + CAPTION + 6),
        rx: 8,
      }),
      // The name of the layer over its boxes, at the left of its band.
      h(
        'text',
        {
          class: 'wiki-diagram__layer-name',
          x: CLEFT + 2,
          y: round(row.top - 6),
          'font-size': 11,
        },
        row.title,
      ),
    ),
  );
  return h(
    'svg',
    {
      class: `wiki-diagram wiki-diagram--architecture${options.compact ? ' wiki-diagram--compact' : ''}`,
      viewBox: `0 0 ${String(width)} ${round(height)}`,
      width,
      height: round(height),
      role: 'img',
      'aria-label':
        options.label ?? words.wiki.architectureLabel(architecture.boxes.length, arrows.length),
      'data-diagram': options.diagram ?? 'architecture',
      'data-source': architecture.source,
    },
    h(
      'title',
      {},
      options.label ?? words.wiki.architectureLabel(architecture.boxes.length, arrows.length),
    ),
    marker(markerId),
    frames,
    boundary,
    drawnArrows,
    boxes,
    wordsOnArrows,
  );
}

const CONTEXT_MARGIN = 16;
const CONTEXT_GAP_Y = 64;
const SYSTEM_H = 56;
/** Systems outside a row below the system holds, and the gap between them (ADR 0046). */
const CONTEXT_PER_ROW = 4;
const CONTEXT_GAP_X = 24;
const CONTEXT_ROW_GAP = 40;
/** Past a row below, systems outside stand beside the system: the gap to it, between them, and its
 * width at least (ADR 0047). */
const SIDE_GAP = 100;
const SIDE_ROW_GAP = 14;
const SYSTEM_MIN_W = 160;

/**
 * The system in its context (C4 level 1, ADR 0045): those who use it in a row above a box of the
 * system as wide as the drawing, the systems outside in a row below it, a line for each. A system
 * outside only those who use the system reach is drawn above the one who reaches it, in that one's
 * column. Every line is vertical, or a fan from one box into its own column: none crosses another.
 */
export function contextDiagram(
  lookup: Lookup,
  context: WikiArchitectureJson,
  options: { readonly id: string; readonly system: string },
): VElement | null {
  const { words } = lookup;
  if (context.boxes.length === 0) return null;
  const roleOf = (box: WikiArchitectureJson['boxes'][number]): WikiRole =>
    context.layers.find((layer) => layer.id === box.layer)?.role ?? 'other';
  const people = context.boxes.filter((box) => roleOf(box) === 'users');
  const besideUsers = reachedByUsersOnly(context);
  const above = new Map<string, WikiArchitectureJson['boxes']>();
  for (const box of context.boxes) {
    if (!besideUsers.has(box.id)) continue;
    const by = people.find((person) =>
      context.arrows.some(
        (arrow) =>
          (arrow.from === person.id && arrow.to === box.id) ||
          (arrow.to === person.id && arrow.from === box.id),
      ),
    );
    if (by !== undefined) above.set(by.id, [...(above.get(by.id) ?? []), box]);
  }
  const placedAbove = new Set([...above.values()].flat().map((box) => box.id));
  const below = context.boxes.filter((box) => roleOf(box) !== 'users' && !placedAbove.has(box.id));
  const column = BOX_W + CONTEXT_GAP_X;
  // Each person a group as wide as what it reaches above it.
  const groups = people.map((person) => ({
    person,
    above: above.get(person.id) ?? [],
    width: Math.max(1, (above.get(person.id) ?? []).length) * column - CONTEXT_GAP_X,
  }));
  const topWidth =
    groups.reduce((sum, group) => sum + group.width + CONTEXT_GAP_X, 0) - CONTEXT_GAP_X;
  // Below the system, a few to a row, so that the names read at 100%: a full row, then one under
  // its gaps, whose lines pass between the boxes of the row above (ADR 0046).
  const belowRows: WikiArchitectureJson['boxes'][number][][] = [];
  for (let n = 0; n < below.length;) {
    const take = belowRows.length % 2 === 0 ? CONTEXT_PER_ROW : CONTEXT_PER_ROW - 1;
    belowRows.push(below.slice(n, n + take));
    n += take;
  }
  const bottomWidth = Math.min(below.length, CONTEXT_PER_ROW) * column - CONTEXT_GAP_X;
  // More than a row: beside the system, half on each side, each joined to it by a line across
  // (ADR 0047). None of those lines can cross another.
  const beside = below.length > CONTEXT_PER_ROW;
  const leftSide = beside ? below.slice(0, Math.ceil(below.length / 2)) : [];
  const rightSide = beside ? below.slice(leftSide.length) : [];
  const width = beside
    ? Math.max(topWidth, 2 * (BOX_W + SIDE_GAP) + SYSTEM_MIN_W) + 2 * CONTEXT_MARGIN
    : Math.max(topWidth, bottomWidth, 2 * BOX_W) + 2 * CONTEXT_MARGIN;
  const systemX = beside ? CONTEXT_MARGIN + BOX_W + SIDE_GAP : CONTEXT_MARGIN;
  const systemW = width - 2 * systemX;
  const systemH = beside
    ? Math.max(SYSTEM_H, leftSide.length * (BOX_H + SIDE_ROW_GAP) - SIDE_ROW_GAP)
    : SYSTEM_H;
  const hasAbove = placedAbove.size > 0;
  const aboveY = CONTEXT_MARGIN;
  const peopleY = hasAbove ? aboveY + BOX_H + CONTEXT_GAP_Y : CONTEXT_MARGIN;
  const systemY =
    (people.length > 0 ? peopleY + BOX_H : CONTEXT_MARGIN - CONTEXT_GAP_Y) + CONTEXT_GAP_Y;
  const belowY = systemY + systemH + CONTEXT_GAP_Y;
  const height =
    (below.length > 0 && !beside
      ? belowY + belowRows.length * (BOX_H + CONTEXT_ROW_GAP) - CONTEXT_ROW_GAP
      : systemY + systemH) + CONTEXT_MARGIN;
  const at = new Map<string, { x: number; y: number }>();
  let x = (width - topWidth) / 2;
  for (const group of groups) {
    at.set(group.person.id, { x: x + group.width / 2 - BOX_W / 2, y: peopleY });
    group.above.forEach((box, n) => at.set(box.id, { x: x + n * column, y: aboveY }));
    x += group.width + CONTEXT_GAP_X;
  }
  const start = (width - bottomWidth) / 2;
  leftSide.forEach((box, n) =>
    at.set(box.id, { x: CONTEXT_MARGIN, y: systemY + n * (BOX_H + SIDE_ROW_GAP) }),
  );
  rightSide.forEach((box, n) =>
    at.set(box.id, { x: width - CONTEXT_MARGIN - BOX_W, y: systemY + n * (BOX_H + SIDE_ROW_GAP) }),
  );
  if (!beside)
    belowRows.forEach((row, r) => {
      // A full row in the columns; the next under the gaps between them.
      const shift = r % 2 === 0 ? 0 : column / 2;
      row.forEach((box, n) =>
        at.set(box.id, {
          x: start + shift + n * column,
          y: belowY + r * (BOX_H + CONTEXT_ROW_GAP),
        }),
      );
    });
  const markerId = `${options.id}-head`;
  const nameOf = (id: string): string => {
    const box = context.boxes.find((candidate) => candidate.id === id);
    return box === undefined ? options.system : boxName(lookup, box);
  };
  const lines = context.arrows.flatMap((arrow) => {
    const a = arrow.from === 'system' ? undefined : at.get(arrow.from);
    const b = arrow.to === 'system' ? undefined : at.get(arrow.to);
    const other = a ?? b;
    if (other === undefined || (arrow.from !== 'system' && a === undefined)) return [];
    if (arrow.to !== 'system' && b === undefined) return [];
    let from: readonly [number, number];
    let to: readonly [number, number];
    if (a !== undefined && b !== undefined) {
      // From one who uses the system up to what only they reach.
      const [low, high] = a.y > b.y ? [a, b] : [b, a];
      const ends: [readonly [number, number], readonly [number, number]] = [
        [low.x + BOX_W / 2, low.y],
        [high.x + BOX_W / 2, high.y + BOX_H],
      ];
      [from, to] = a.y > b.y ? ends : [ends[1], ends[0]];
    } else if (other.y >= systemY && other.y < systemY + systemH) {
      // Beside the system: across, from the side of the box to the side of the system.
      const left = other.x < systemX;
      const cy = other.y + BOX_H / 2;
      const edge: readonly [number, number] = [left ? other.x + BOX_W : other.x, cy];
      const side: readonly [number, number] = [left ? systemX : systemX + systemW, cy];
      [from, to] = a !== undefined ? [edge, side] : [side, edge];
    } else {
      const cx = other.x + BOX_W / 2;
      // Into the system where it is, straight down when the system is under the box.
      const sx = Math.min(systemX + systemW - 12, Math.max(systemX + 12, cx));
      const edge: readonly [number, number] =
        other.y < systemY ? [cx, other.y + BOX_H] : [cx, other.y];
      const side: readonly [number, number] =
        other.y < systemY ? [sx, systemY] : [sx, systemY + systemH];
      [from, to] = a !== undefined ? [edge, side] : [side, edge];
    }
    const said = arrowWords(lookup, arrow);
    const across = from[1] === to[1];
    const shown =
      said === undefined ? undefined : fit(said, ARROW_SIZE, across ? SIDE_GAP - 28 : BOX_W - 10);
    const mx = (from[0] + to[0]) / 2;
    // The words of a line to a row below the first, between the rows; else half way.
    const my = across
      ? from[1] - 10
      : (b ?? a ?? { y: 0 }).y > belowY && a === undefined
        ? (b?.y ?? 0) - CONTEXT_ROW_GAP / 2
        : (from[1] + to[1]) / 2;
    // The words on the outer side of a line that leans, on the right of one that does not.
    const [upper, lower] = from[1] < to[1] ? [from, to] : [to, from];
    const leftward = upper[0] < lower[0] - 1;
    const wordsWidth = shown === undefined ? 0 : widthOf(shown, ARROW_SIZE) + 8;
    // A line across: its words over it, in the middle.
    const wx = across ? mx - wordsWidth / 2 : leftward ? mx - 4 - wordsWidth : mx + 4;
    return [
      h(
        'g',
        {
          class: 'wiki-diagram__arrow',
          'data-arrow': `${arrow.from} ${arrow.to}`,
          'data-from': arrow.from,
          'data-to': arrow.to,
        },
        h(
          'title',
          {},
          `${nameOf(arrow.from)} → ${nameOf(arrow.to)}${said === undefined ? '' : `: ${said}`}`,
        ),
        h('path', {
          d: `M${round(from[0])},${round(from[1])} L${round(to[0])},${round(to[1])}`,
          class: 'wiki-diagram__line',
          'marker-end': `url(#${markerId})`,
          'marker-start': arrow.both === true && `url(#${markerId}-start)`,
        }),
        shown !== undefined &&
          h(
            'g',
            { class: 'wiki-diagram__words', 'data-words': `${arrow.from} ${arrow.to}` },
            h('rect', {
              class: 'wiki-diagram__label-back',
              x: round(wx),
              y: round(my - 8),
              width: round(wordsWidth),
              height: 15,
              rx: 3,
            }),
            h(
              'text',
              {
                class: 'wiki-diagram__label',
                x: round(wx + 4),
                y: round(my + 3),
                'font-size': ARROW_SIZE,
              },
              shown,
            ),
          ),
      ),
    ];
  });
  const boxOf = (box: WikiArchitectureJson['boxes'][number]): VElement => {
    const place = at.get(box.id) ?? { x: 0, y: 0 };
    const name = boxName(lookup, box);
    return h(
      'g',
      {
        class: 'wiki-diagram__part',
        'data-box': box.id,
        'data-role': roleOf(box),
        'data-label': box.kind === undefined ? box.label : `kind:${box.kind}`,
      },
      h('title', {}, box.detail === undefined ? name : `${name} (${box.detail})`),
      h('rect', {
        class: 'wiki-diagram__box',
        x: round(place.x),
        y: round(place.y),
        width: BOX_W,
        height: BOX_H,
        rx: 6,
      }),
      nameLines(name).map((line, n, all) =>
        h(
          'text',
          {
            class: 'wiki-diagram__name',
            x: round(place.x + BOX_W / 2),
            y: round(
              place.y +
                (all.length === 2 ? 16 + n * 14 : box.detail === undefined ? BOX_H / 2 + 5 : 21),
            ),
            'text-anchor': 'middle',
            'font-size': nameSize(all, BOX_W),
          },
          line,
        ),
      ),
      box.detail !== undefined &&
        h(
          'text',
          {
            class: 'wiki-diagram__detail',
            x: round(place.x + BOX_W / 2),
            y: round(place.y + (nameLines(name).length === 2 ? 45 : 38)),
            'text-anchor': 'middle',
            'font-size': DETAIL_SIZE,
          },
          fitDetail(box.detail, DETAIL_SIZE, BOX_W - 12),
        ),
    );
  };
  const outside = context.boxes.filter((box) => roleOf(box) === 'external').length;
  const label = words.wiki.contextLabel(people.length, outside);
  return h(
    'svg',
    {
      class: 'wiki-diagram wiki-diagram--context',
      viewBox: `0 0 ${round(width)} ${round(height)}`,
      width: round(width),
      height: round(height),
      role: 'img',
      'aria-label': label,
      'data-diagram': 'context',
      'data-source': context.source,
    },
    h('title', {}, label),
    marker(markerId),
    h(
      'g',
      {
        class: 'wiki-diagram__part wiki-diagram__system',
        'data-box': 'system',
        'data-role': 'system',
      },
      h('rect', {
        class: 'wiki-diagram__box wiki-diagram__system-box',
        x: round(systemX),
        y: round(systemY),
        width: round(systemW),
        height: round(systemH),
        rx: 8,
      }),
      h(
        'text',
        {
          class: 'wiki-diagram__name',
          x: round(width / 2),
          y: round(systemY + systemH / 2 + 5),
          'text-anchor': 'middle',
          'font-size': LABEL_SIZE + 2,
        },
        options.system,
      ),
    ),
    lines,
    context.boxes.map(boxOf),
  );
}

const SEQ_TOP = 12;
const SEQ_HEAD = 40;
const SEQ_ROW = 40;
const SEQ_MARGIN = 16;

/** A flow as messages between its participants, one row each, in order. */
export function sequenceDiagram(lookup: Lookup, flow: WikiFlowJson, id: string): VElement {
  const { words } = lookup;
  const count = Math.max(1, flow.participants.length);
  const spacing = Math.max(84, Math.min(160, 700 / count));
  const width = SEQ_MARGIN * 2 + count * spacing;
  const xOf = (at: number): number => SEQ_MARGIN + spacing * at + spacing / 2;
  const bottom = SEQ_TOP + SEQ_HEAD + 24 + flow.steps.length * SEQ_ROW;
  const markerId = `${id}-head`;
  return h(
    'svg',
    {
      class: 'wiki-diagram wiki-diagram--sequence',
      viewBox: `0 0 ${round(width)} ${round(bottom + 8)}`,
      width: round(width),
      height: round(bottom + 8),
      role: 'img',
      'aria-label': words.wiki.sequenceLabel(flow.participants.length, flow.steps.length),
      'data-diagram': 'sequence',
    },
    h('title', {}, words.wiki.sequenceLabel(flow.participants.length, flow.steps.length)),
    marker(markerId),
    flow.participants.map((name, at) =>
      h(
        'g',
        { class: 'wiki-diagram__participant', 'data-participant': name },
        h('title', {}, name),
        h('line', {
          class: 'wiki-diagram__lifeline',
          x1: round(xOf(at)),
          y1: SEQ_TOP + SEQ_HEAD,
          x2: round(xOf(at)),
          y2: round(bottom),
        }),
        h('rect', {
          class: 'wiki-diagram__box',
          x: round(xOf(at) - (spacing - 14) / 2),
          y: SEQ_TOP,
          width: round(spacing - 14),
          height: SEQ_HEAD,
          rx: 6,
        }),
        h(
          'text',
          {
            class: 'wiki-diagram__name',
            x: round(xOf(at)),
            y: SEQ_TOP + SEQ_HEAD / 2 + 5,
            'text-anchor': 'middle',
            'font-size': 12,
          },
          fit(name, 12, spacing - 22),
        ),
      ),
    ),
    flow.steps.map((step, n) => {
      const y = SEQ_TOP + SEQ_HEAD + 24 + n * SEQ_ROW + SEQ_ROW / 2;
      const from = xOf(step.from ?? 0);
      const to = xOf(step.to ?? 0);
      const self = step.from === step.to;
      const left = Math.min(from, to);
      const span = Math.max(Math.abs(to - from), spacing);
      const said = fit(`${String(n + 1)}. ${step.text}`, ARROW_SIZE, span + spacing * 0.6);
      return h(
        'g',
        { class: 'wiki-diagram__message', 'data-step': n + 1 },
        h('title', {}, `${String(n + 1)}. ${step.text}`),
        self
          ? h('path', {
              class: 'wiki-diagram__line',
              d: `M${round(from)},${round(y)} C${round(from + 40)},${round(y)} ${round(from + 40)},${round(y + 14)} ${round(from + 2)},${round(y + 14)}`,
              'marker-end': `url(#${markerId})`,
            })
          : h('line', {
              class: 'wiki-diagram__line',
              x1: round(from),
              y1: round(y),
              x2: round(to + (to > from ? -2 : 2)),
              y2: round(y),
              'marker-end': `url(#${markerId})`,
            }),
        h(
          'text',
          {
            class: 'wiki-diagram__label',
            x: round(self ? from + 6 : left + Math.abs(to - from) / 2),
            y: round(y - 6),
            'text-anchor': self ? 'start' : 'middle',
            'font-size': ARROW_SIZE,
          },
          said,
        ),
      );
    }),
  );
}

const STEP_W = 560;
const STEP_H = 34;
const STEP_GAP = 18;

/** A flow as its steps, one box each, top to bottom. */
export function stepsDiagram(lookup: Lookup, flow: WikiFlowJson, id: string): VElement {
  const { words } = lookup;
  const markerId = `${id}-head`;
  const height = flow.steps.length * (STEP_H + STEP_GAP) - STEP_GAP + 16;
  const width = STEP_W + 16;
  return h(
    'svg',
    {
      class: 'wiki-diagram wiki-diagram--steps',
      viewBox: `0 0 ${String(width)} ${String(height)}`,
      width,
      height,
      role: 'img',
      'aria-label': words.wiki.stepsLabel(flow.steps.length),
      'data-diagram': 'steps',
    },
    h('title', {}, words.wiki.stepsLabel(flow.steps.length)),
    marker(markerId),
    flow.steps.map((step, n) => {
      const y = 8 + n * (STEP_H + STEP_GAP);
      return h(
        'g',
        { class: 'wiki-diagram__step', 'data-step': n + 1 },
        h('title', {}, `${String(n + 1)}. ${step.text}`),
        h('rect', { class: 'wiki-diagram__box', x: 8, y, width: STEP_W, height: STEP_H, rx: 6 }),
        h(
          'text',
          { class: 'wiki-diagram__name', x: 20, y: y + STEP_H / 2 + 5, 'font-size': 13 },
          fit(`${String(n + 1)}. ${step.text}`, 13, STEP_W - 24),
        ),
        n < flow.steps.length - 1 &&
          h('line', {
            class: 'wiki-diagram__line',
            x1: 8 + STEP_W / 2,
            y1: y + STEP_H,
            x2: 8 + STEP_W / 2,
            y2: y + STEP_H + STEP_GAP - 2,
            'marker-end': `url(#${markerId})`,
          }),
      );
    }),
  );
}
