import type { ArchitectureEnvironment, ComponentJson, FlowJson } from '../data.ts';
import { diagramOf } from '../diagram.ts';
import type { Lookup } from '../lookup.ts';
import { hrefOf } from '../routes.ts';
import { architectureDiagram } from './wikidiagram.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { boundedList, entityLine, headView, recordLine, sectionView } from './common.ts';
import { diagramView } from './diagram.ts';
import { explained } from './explanations.ts';

/**
 * The architecture at the level a reader starts from (ADR 0027): the components of an
 * environment as boxes, the flows between them as lines with their counts. Every box is a link
 * to the component, which lists the resources it was made of; every line is a link to the
 * component it leaves, which lists the relationships it stands for, each with its evidence.
 */

/** Where a family is drawn: from where a request enters to what watches over the rest. */
export const COLUMN: Readonly<Record<string, number>> = {
  edge: 0,
  compute: 1,
  containers: 1,
  messaging: 2,
  database: 3,
  storage: 3,
  secrets: 4,
  identity: 4,
  monitoring: 4,
  networking: 5,
  management: 5,
  cost: 5,
  other: 5,
};
const BOX_WIDTH = 176;
const BOX_HEIGHT = 50;
const COLUMN_GAP = 84;
const ROW_GAP = 22;
const MARGIN = 16;
const NAME_LENGTH = 24;

const shorten = (text: string, length: number): string =>
  text.length > length ? `${text.slice(0, length - 1)}…` : text;

/** A box of the drawing: a component, or a family of an environment drawn by family. */
interface Box {
  readonly id: string;
  readonly name: string;
  readonly family: string;
  readonly resources: number;
  readonly href: string;
  /** The entity a box is declared by, when there is one: its name is a record. */
  readonly entityId: string;
  x: number;
  y: number;
}

function familyOf(lookup: Lookup, family: string): string {
  return lookup.words.architecture.family[family] ?? family;
}

/** The boxes and lines of an environment. */
function layout(
  lookup: Lookup,
  environment: ArchitectureEnvironment,
): { boxes: Box[]; flows: readonly FlowJson[] } {
  const boxes: Box[] = environment.byFamily
    ? environment.groups.map((group) => ({
        id: group.family,
        name: familyOf(lookup, group.family),
        family: group.family,
        resources: group.resources,
        href: hrefOf({ page: 'architecture', environment: environment.id }),
        entityId: '',
        x: 0,
        y: 0,
      }))
    : environment.components.map((component) => ({
        id: component.id,
        name: component.key,
        family: component.family,
        resources: component.resources.length,
        href: hrefOf({ page: 'component', id: component.id }),
        entityId: component.instances.length === 1 ? (component.instances[0]?.id ?? '') : '',
        x: 0,
        y: 0,
      }));
  const columns = new Map<number, Box[]>();
  for (const box of boxes) {
    const column = COLUMN[box.family] ?? 5;
    const list = columns.get(column) ?? [];
    list.push(box);
    columns.set(column, list);
  }
  [...columns.keys()]
    .sort((a, b) => a - b)
    .forEach((column, position) => {
      const list = columns.get(column) ?? [];
      list.sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
      list.forEach((box, row) => {
        box.x = MARGIN + position * (BOX_WIDTH + COLUMN_GAP);
        box.y = MARGIN + row * (BOX_HEIGHT + ROW_GAP);
      });
    });
  return { boxes, flows: environment.byFamily ? environment.groupFlows : environment.flows };
}

function statusWord(lookup: Lookup, status: string): string {
  const words: Readonly<Record<string, string>> = lookup.words.status;
  return words[status] ?? status;
}

/** The status most of a flow's relationships have. */
const mainStatus = (flow: FlowJson): string => flow.statuses[0]?.name ?? 'unknown';

function lineView(lookup: Lookup, from: Box, to: Box, flow: FlowJson, marker: string): VElement {
  const { words } = lookup;
  const status = mainStatus(flow);
  const dashed = flow.statuses.some((count) => !count.name.startsWith('confirmed'));
  let d: string;
  let labelX: number;
  let labelY: number;
  if (from.x === to.x) {
    // Within one column the line swings out to the right.
    const x = from.x + BOX_WIDTH;
    const y1 = from.y + BOX_HEIGHT / 2;
    const y2 = to.y + BOX_HEIGHT / 2;
    d = `M ${String(x)} ${String(y1)} C ${String(x + 40)} ${String(y1)} ${String(x + 40)} ${String(y2)} ${String(x)} ${String(y2)}`;
    labelX = x + 34;
    labelY = (y1 + y2) / 2;
  } else {
    const forward = to.x > from.x;
    const x1 = forward ? from.x + BOX_WIDTH : from.x;
    const x2 = forward ? to.x : to.x + BOX_WIDTH;
    const y1 = from.y + BOX_HEIGHT / 2;
    const y2 = to.y + BOX_HEIGHT / 2;
    const middle = (x1 + x2) / 2;
    d = `M ${String(x1)} ${String(y1)} C ${String(middle)} ${String(y1)} ${String(middle)} ${String(y2)} ${String(x2)} ${String(y2)}`;
    labelX = middle;
    labelY = (y1 + y2) / 2 - 4;
  }
  const label = words.architecture.line(from.name, to.name, flow.count);
  return h(
    'a',
    {
      href: from.href,
      'data-flow': `${flow.from} ${flow.to}`,
      'data-status': status,
      'aria-label': label,
    },
    h('title', {}, label),
    h('path', {
      class: `edge edge--${dashed ? 'dashed' : 'solid'}`,
      d,
      fill: 'none',
      'stroke-width': Math.min(4, 1.25 + Math.log2(flow.count)),
      'stroke-dasharray': dashed ? '7 4' : undefined,
      'marker-end': `url(#${marker})`,
    }),
    h(
      'text',
      { x: labelX, y: labelY, 'text-anchor': 'middle', 'font-size': 10, class: 'edge__label' },
      `×${String(flow.count)}`,
    ),
  );
}

function boxView(lookup: Lookup, box: Box): VElement {
  const { words } = lookup;
  const label = words.architecture.box(box.name, familyOf(lookup, box.family), box.resources);
  const entity = box.entityId ? lookup.entity(box.entityId) : undefined;
  return h(
    'a',
    {
      href: box.href,
      'data-box': box.id,
      'data-family': box.family,
      'aria-label': label,
      // The name of a module call is a record: the box says whose it is.
      'data-ref': entity?.id,
      'data-status': entity?.status,
    },
    h('title', {}, label),
    h('rect', { class: 'node', x: box.x, y: box.y, width: BOX_WIDTH, height: BOX_HEIGHT, rx: 6 }),
    h(
      'text',
      { x: box.x + 10, y: box.y + 20, 'font-size': 13, class: 'node__name' },
      shorten(box.name, NAME_LENGTH),
    ),
    h(
      'text',
      { x: box.x + 10, y: box.y + 37, 'font-size': 11, class: 'node__type' },
      shorten(`${familyOf(lookup, box.family)} · ${String(box.resources)}`, NAME_LENGTH + 4),
    ),
  );
}

/**
 * The drawing of an environment's components. Two drawings on one page are given markers of
 * their own names.
 */
export function componentDiagram(
  lookup: Lookup,
  environment: ArchitectureEnvironment,
  marker = 'component-arrow',
): Child {
  const { words } = lookup;
  const { boxes, flows } = layout(lookup, environment);
  if (boxes.length === 0) return h('p', { class: 'notice' }, words.architecture.none);
  const byId = new Map(boxes.map((box) => [box.id, box]));
  const width = Math.max(...boxes.map((box) => box.x + BOX_WIDTH)) + MARGIN + 48;
  const height = Math.max(...boxes.map((box) => box.y + BOX_HEIGHT)) + MARGIN;
  return h(
    'div',
    { class: 'diagram', 'data-architecture': environment.id },
    h(
      'svg',
      {
        viewBox: `0 0 ${String(width)} ${String(height)}`,
        width,
        height,
        role: 'group',
        'aria-label': words.architecture.label(environment.path),
      },
      h(
        'defs',
        {},
        h(
          'marker',
          {
            id: marker,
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
      flows.map((flow) => {
        const from = byId.get(flow.from);
        const to = byId.get(flow.to);
        return from && to && lineView(lookup, from, to, flow, marker);
      }),
      boxes.map((box) => boxView(lookup, box)),
    ),
  );
}

/** An environment by its ID, or by its path when one environment alone has it (ADR 0084). */
function environmentOf(lookup: Lookup, id: string): ArchitectureEnvironment | undefined {
  const environments = lookup.data.architecture?.environments ?? [];
  const byId = environments.find((environment) => environment.id === id);
  if (byId) return byId;
  const byPath = environments.filter((environment) => environment.path === id);
  return byPath.length === 1 ? byPath[0] : undefined;
}

function componentOf(
  lookup: Lookup,
  id: string,
): { environment: ArchitectureEnvironment; component: ComponentJson } | undefined {
  for (const environment of lookup.data.architecture?.environments ?? []) {
    const component = environment.components.find((candidate) => candidate.id === id);
    if (component) return { environment, component };
  }
  return undefined;
}

/** A page of the components of the first environment that has a component of this key. */
export function componentHrefOfKey(lookup: Lookup, key: string): string | undefined {
  for (const environment of lookup.data.architecture?.environments ?? []) {
    const component = environment.components.find((candidate) => candidate.key === key);
    if (component) return hrefOf({ page: 'component', id: component.id });
  }
  return undefined;
}

function keyOf(environment: ArchitectureEnvironment, id: string): string {
  return environment.components.find((component) => component.id === id)?.key ?? id;
}

function flowsTable(lookup: Lookup, environment: ArchitectureEnvironment): VElement {
  const { words } = lookup;
  const flows = environment.byFamily ? environment.groupFlows : environment.flows;
  const name = (id: string): string =>
    environment.byFamily ? familyOf(lookup, id) : keyOf(environment, id);
  const link = (id: string): Child =>
    environment.byFamily ? name(id) : h('a', { href: hrefOf({ page: 'component', id }) }, name(id));
  return h(
    'div',
    { class: 'flows', 'data-flows': flows.length },
    h('h3', {}, words.architecture.flows),
    h('p', { class: 'meaning' }, words.architecture.flowsMeaning),
    flows.length === 0
      ? h('p', { class: 'notice' }, words.architecture.noFlows)
      : h(
          'div',
          { class: 'table-wrap' },
          h(
            'table',
            {},
            h(
              'thead',
              {},
              h(
                'tr',
                {},
                h('th', {}, words.architecture.from),
                h('th', {}, words.architecture.to),
                h('th', {}, words.architecture.relationships),
                h('th', {}, words.architecture.types),
                h('th', {}, words.architecture.statuses),
              ),
            ),
            h(
              'tbody',
              {},
              flows.map((flow) =>
                h(
                  'tr',
                  { 'data-flow-row': `${flow.from} ${flow.to}` },
                  h('td', {}, link(flow.from)),
                  h('td', {}, link(flow.to)),
                  h('td', {}, flow.count),
                  h(
                    'td',
                    {},
                    flow.types.map((count) =>
                      h('span', { class: 'chip' }, `${count.name} ×${String(count.count)}`),
                    ),
                  ),
                  h(
                    'td',
                    {},
                    flow.statuses.map((count) =>
                      h(
                        'span',
                        { class: 'chip', 'data-status': count.name },
                        `${statusWord(lookup, count.name)} ×${String(count.count)}`,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
  );
}

function environmentLinks(lookup: Lookup, current: ArchitectureEnvironment): Child {
  const others = (lookup.data.architecture?.environments ?? []).filter(
    (environment) => environment.id !== current.id,
  );
  return (
    others.length > 0 &&
    h(
      'details',
      { class: 'environment-links' },
      h('summary', {}, lookup.words.architecture.otherEnvironments, ' ', others.length),
      h(
        'p',
        {},
        others.map((environment) => [
          h(
            'a',
            {
              href: hrefOf({ page: 'architecture', environment: environment.id }),
              'data-environment-link': environment.id,
            },
            environment.path,
          ),
          ' ',
        ]),
      ),
    )
  );
}

function environmentBody(
  lookup: Lookup,
  environment: ArchitectureEnvironment,
  withFlows = true,
): Child {
  const { words } = lookup;
  const architecture = lookup.data.architecture;
  return [
    h(
      'p',
      { class: 'notice' },
      words.architecture.asOf(environment.revision, lookup.data.generatedAt),
    ),
    environment.byFamily &&
      h(
        'p',
        { class: 'notice' },
        words.architecture.byFamily(environment.components.length, architecture?.maxBoxes ?? 30),
      ),
    componentDiagram(lookup, environment),
    environmentLinks(lookup, environment),
    withFlows
      ? flowsTable(lookup, environment)
      : h(
          'p',
          { class: 'more-link' },
          h(
            'a',
            { href: hrefOf({ page: 'architecture', environment: environment.id }) },
            lookup.words.architecture.allFlows(environment.flows.length),
          ),
        ),
  ];
}

/** The environment with the most components, the first on a tie. */
export function largestEnvironment(lookup: Lookup): ArchitectureEnvironment | undefined {
  const environments = lookup.data.architecture?.environments ?? [];
  return [...environments].sort((a, b) => b.components.length - a.components.length)[0];
}

/**
 * The lines of the brief, from where a request enters to what supports the rest: the columns
 * of the drawing, the last two as one.
 */
const BRIEF_LINE_OF_COLUMN: readonly number[] = [0, 1, 2, 3, 4, 4];
/** Components a line of the brief names, at most. */
const BRIEF_KEYS = 6;

/**
 * Roughly how the system is built (ADR 0030), right after what it is: a line for each part of
 * the largest environment, from where a request enters to what supports the rest, naming its
 * components, and a small drawing of them. Drawn from the records; nothing when no environment
 * has components.
 */
export function architectureBriefSection(lookup: Lookup): Child {
  const { words } = lookup;
  const largest = largestEnvironment(lookup);
  if (largest === undefined || largest.components.length === 0) return null;
  const lines: string[][] = [[], [], [], [], []];
  const sorted = [...largest.components].sort((a, b) =>
    a.key < b.key ? -1 : a.key > b.key ? 1 : 0,
  );
  for (const component of sorted) {
    lines[BRIEF_LINE_OF_COLUMN[COLUMN[component.family] ?? 5] ?? 4]?.push(component.key);
  }
  const wiki = lookup.data.wiki;
  const logical = wiki !== undefined && wiki.architecture.boxes.length > 0 ? wiki : undefined;
  return sectionView(
    'architecture-brief',
    words.architecture.briefTitle,
    h(
      'p',
      { class: 'meaning' },
      words.architecture.briefLead(largest.path, largest.components.length),
    ),
    // The lines of the families of resources, only when the system is not drawn by its parts.
    !logical &&
      h(
        'ul',
        { class: 'architecture-brief__lines' },
        lines.map(
          (keys, line) =>
            keys.length > 0 &&
            h(
              'li',
              { 'data-brief-line': line },
              h('strong', {}, words.architecture.briefLine[line]),
              ' ',
              keys.slice(0, BRIEF_KEYS).map((key, i) => [i > 0 && ', ', h('code', {}, key)]),
              keys.length > BRIEF_KEYS && [
                ' ',
                words.architecture.briefMore(keys.length - BRIEF_KEYS),
              ],
            ),
        ),
      ),
    // The system by its parts (ADR 0039) when the wiki draws it, else its components: the way of a
    // request and who sends it; the systems outside are in the context of the wiki (ADR 0047).
    logical !== undefined
      ? h(
          'div',
          { class: 'diagram-thumbnail diagram-thumbnail--logical' },
          architectureDiagram(
            lookup,
            {
              ...logical.architecture,
              layers: logical.architecture.layers.filter(
                (layer) =>
                  layer.role !== 'support' && layer.role !== 'other' && layer.role !== 'external',
              ),
            },
            { id: 'overview-architecture', compact: true },
          ),
          h(
            'p',
            { class: 'meaning' },
            logical.architecture.source === 'document'
              ? words.wiki.drawnByDocument
              : words.wiki.drawnFromRecords,
            ' ',
            h(
              'a',
              { href: hrefOf({ page: 'wiki', id: 'architecture' }) },
              words.wiki.kind.architecture,
            ),
          ),
        )
      : h(
          'div',
          { class: 'diagram-thumbnail' },
          componentDiagram(lookup, largest, 'component-arrow-brief'),
        ),
    h(
      'p',
      { class: 'more-link' },
      h(
        'a',
        { href: hrefOf({ page: 'architecture', environment: largest.id }) },
        words.architecture.briefMoreLink,
      ),
    ),
  );
}

/** The architecture on the Overview: the environment with the most components. */
export function architectureSection(lookup: Lookup): VElement {
  const { words } = lookup;
  const largest = largestEnvironment(lookup);
  return sectionView(
    'architecture',
    words.architecture.title,
    h('p', { class: 'meaning' }, words.architecture.meaning),
    largest === undefined
      ? h('p', { class: 'notice' }, words.architecture.none)
      : [
          h('h3', {}, words.architecture.environment, ' ', h('code', {}, largest.path)),
          environmentBody(lookup, largest, false),
        ],
    explained(lookup, 'architecture'),
  );
}

/** One environment: its drawing, the flows and the components. */
export function architectureView(lookup: Lookup, id: string): VElement {
  const { words } = lookup;
  const environment = environmentOf(lookup, id);
  if (!environment) {
    const environments = lookup.data.architecture?.environments ?? [];
    return headView(
      'architecture',
      words.architecture.title,
      environments.length === 0
        ? h('p', { class: 'notice' }, words.architecture.none)
        : [
            h('p', { class: 'notice' }, words.architecture.notThere),
            h(
              'ul',
              { class: 'list' },
              environments.map((candidate) =>
                h(
                  'li',
                  {},
                  h(
                    'a',
                    {
                      href: hrefOf({ page: 'architecture', environment: candidate.id }),
                      'data-architecture-link': candidate.path,
                    },
                    h('code', {}, candidate.path),
                  ),
                ),
              ),
            ),
          ],
    );
  }
  return headView(
    'architecture',
    `${words.architecture.title}: ${environment.path}`,
    h('p', { class: 'meaning' }, words.architecture.meaning),
    h('p', { class: 'notice' }, words.architecture.rule),
    environmentBody(lookup, environment),
    resourceSwitch(lookup, environment),
    environment.byFamily &&
      environment.groups.map((group) =>
        h(
          'div',
          { class: 'family', 'data-group': group.family },
          h('h3', {}, familyOf(lookup, group.family)),
          h(
            'ul',
            { class: 'list' },
            group.components.map((componentId) =>
              h(
                'li',
                {},
                h(
                  'a',
                  { href: hrefOf({ page: 'component', id: componentId }) },
                  keyOf(environment, componentId),
                ),
              ),
            ),
          ),
        ),
      ),
  );
}

/** Resources of one environment the drawing by resource starts from, at most. */
const SWITCH_SEEDS = 24;

/**
 * The drawing of an environment by resource, folded under the drawing by part (ADR 0077): a
 * system of many parts is drawn by part, and a reader switches to its resources here.
 */
function resourceSwitch(lookup: Lookup, environment: ArchitectureEnvironment): VElement | null {
  const seeds = environment.components
    .flatMap((component) => component.resources.slice(0, 4))
    .slice(0, SWITCH_SEEDS);
  if (seeds.length === 0) return null;
  return h(
    'details',
    { class: 'more', 'data-level': 'resources' },
    h('summary', {}, lookup.words.architecture.byResource),
    diagramView(lookup, diagramOf(lookup, { seedIds: seeds, maxDepth: 1 })),
  );
}

/** The relationships a flow stands for, as statements. */
function flowList(
  lookup: Lookup,
  environment: ArchitectureEnvironment,
  flows: readonly FlowJson[],
  other: (flow: FlowJson) => string,
): Child {
  return boundedList(lookup.words, flows, (flow) =>
    h(
      'div',
      { class: 'flow', 'data-flow': `${flow.from} ${flow.to}` },
      h(
        'p',
        {},
        h(
          'a',
          { href: hrefOf({ page: 'component', id: other(flow) }) },
          keyOf(environment, other(flow)),
        ),
        ' ',
        h('span', { class: 'chip' }, `×${String(flow.count)}`),
        ' ',
        flow.types.map((count) => h('span', { class: 'chip' }, count.name)),
      ),
      boundedList(
        lookup.words,
        flow.relationshipIds.flatMap((id) => lookup.relationship(id) ?? []),
        (relationship) => recordLine(lookup, relationship),
      ),
    ),
  );
}

/** The resources of a component drawn as a resource diagram, at most. */
const DIAGRAM_SEEDS = 12;

/** One component: its explanation, what declares it, its resources and its flows. */
export function componentView(lookup: Lookup, id: string): VElement {
  const { words } = lookup;
  const found = componentOf(lookup, id);
  if (!found)
    return headView(
      'component',
      words.architecture.title,
      h('p', { class: 'notice' }, words.architecture.notFound),
    );
  const { environment, component } = found;
  const instances = component.instances.flatMap((instance) => lookup.entity(instance.id) ?? []);
  const out = environment.flows.filter((flow) => flow.from === component.id);
  const into = environment.flows.filter((flow) => flow.to === component.id);
  const elsewhere = (lookup.data.architecture?.environments ?? []).flatMap((other) =>
    other.id === environment.id
      ? []
      : other.components
          .filter((candidate) => candidate.key === component.key)
          .map((candidate) => ({ other, candidate })),
  );
  return headView(
    'component',
    words.architecture.component(component.key, environment.path),
    h('p', { class: 'meaning' }, words.architecture.componentMeaning),
    h('p', { class: 'notice' }, words.architecture.rule),
    h(
      'p',
      {},
      h(
        'span',
        { class: 'chip', 'data-family': component.family },
        familyOf(lookup, component.family),
      ),
    ),
    explained(lookup, 'component', component.key),
    sectionView(
      'declared',
      instances.length > 1
        ? words.architecture.instances(instances.length)
        : words.architecture.declaredBy,
      instances.length > 0
        ? boundedList(words, instances, (entity) => entityLine(lookup, entity))
        : h('p', { class: 'notice' }, words.architecture.declaredHere),
    ),
    sectionView(
      'resources',
      words.architecture.resources(component.resources.length),
      boundedList(
        words,
        component.resources.flatMap((resourceId) => lookup.entity(resourceId) ?? []),
        (entity) => entityLine(lookup, entity),
      ),
    ),
    sectionView(
      'uses',
      words.architecture.uses,
      out.length === 0
        ? h('p', { class: 'notice' }, words.architecture.usesNothing)
        : flowList(lookup, environment, out, (flow) => flow.to),
    ),
    sectionView(
      'used-by',
      words.architecture.usedBy,
      into.length === 0
        ? h('p', { class: 'notice' }, words.architecture.nothingUses)
        : flowList(lookup, environment, into, (flow) => flow.from),
    ),
    elsewhere.length > 0 &&
      h(
        'p',
        { class: 'environment-links' },
        h('span', { class: 'label' }, words.architecture.inEnvironments),
        ' ',
        elsewhere.map(({ other, candidate }) => [
          h('a', { href: hrefOf({ page: 'component', id: candidate.id }) }, other.path),
          ' ',
        ]),
      ),
    h(
      'p',
      {},
      h(
        'a',
        { href: hrefOf({ page: 'architecture', environment: environment.id }) },
        words.architecture.openEnvironment,
      ),
    ),
    sectionView(
      'resource-diagram',
      words.architecture.resourceLevel,
      diagramView(
        lookup,
        diagramOf(lookup, { seedIds: component.resources.slice(0, DIAGRAM_SEEDS), maxDepth: 1 }),
      ),
    ),
  );
}
