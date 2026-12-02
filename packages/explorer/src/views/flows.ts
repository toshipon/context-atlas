import type { EntityRecord, EvidenceRecord } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { hrefOf } from '../routes.ts';
import { h, isSafeHref, type Child, type VElement } from '../vnode.ts';
import { COLUMN, componentHrefOfKey } from './architecture.ts';
import { badge, entityRef, locatorText, sectionView, sourceHref } from './common.ts';
import { explanationOf } from './explanations.ts';
import {
  componentKeyOf,
  featureOf as featureOfMechanism,
  featuresInMapOrder,
  placeOf,
} from './features.ts';

/**
 * How a request or money moves, and what the words of the service mean (ADR 0037), as the
 * documents say them: the flows a document lists step by step, each step citing its line, and
 * the terms of the list of terms. What the page works out of them, which components a flow
 * passes by the names its steps use, is said as an inference.
 *
 * A flow is how the service works or a procedure of operations (ADR 0038). The Overview shows
 * the flows of the service, those of the features a user reaches first, in the order the map
 * shows the features, and folds the procedures under a heading of their own. When the documents
 * list fewer than three flows of the service, a flow is worked out from the components a feature
 * of users names, as an inference.
 */

export const FLOW_TYPE = 'guide:flow';
export const STEP_TYPE = 'guide:step';
export const TERM_TYPE = 'guide:term';

/** Flows of the service the Overview shows, at most, and at least, worked out if need be. */
const FLOWS_SHOWN = 6;
const FLOWS_WANTED = 3;
/** Steps of a flow shown before the rest is folded. */
const STEPS_SHOWN = 8;
/** A step longer than this is shown to its first clause, the whole of it when opened. */
const STEP_CHARACTERS = 28;
/** The first clause is cut where a clause ends from this many characters, at most at the second. */
const CLAUSE_FROM = 10;
const CLAUSE_TO = 40;
const TERMS_SHOWN = 8;
/** Characters of a component's key a name must hold to be taken for it. */
const KEY_LENGTH = 4;

/**
 * Words of a procedure of operations (ADR 0038): incidents, alerts, setting up, backup and
 * restore, tests, deployment. In the name of a flow they decide it; in the title of its document,
 * only for a flow no feature of the map holds.
 */
const OPERATIONS =
  /障害|インシデント|アラート|監視|設定手順|設定の手順|構築手順|バックアップ|リストア|復旧|復元|テスト|試験|デプロイ|配備|リリース|切り戻し|負荷|運用|保守|メンテナンス|オンコール|当番|(?:^|[^a-z])(?:backup|restore|deploy(?:ment)?|release|incident|alerts?|monitoring|tests?|rollback|runbook|maintenance|setup)(?:$|[^a-z])/i;
/** A flow named for a sequence first, then for a flow, then the rest (手順). */
const SEQUENCE = /シーケンス|sequence/i;
const FLOWING = /流れ|フロー|flow/i;

export type FlowKind = 'service' | 'operations';

/** A step as it is shown: its words, what more it says, and the evidence its number opens. */
interface Step {
  readonly name: string;
  readonly description: string;
  readonly evidenceId: string;
}

export interface Flow {
  /** The flow, or the feature an inferred flow is worked out from. */
  readonly entity: EntityRecord;
  readonly steps: readonly Step[];
  /** The keys of the components its steps name, in the order they first name them. */
  readonly components: readonly string[];
  /** The feature of the map whose documents hold it, or whose name it bears. */
  readonly feature: EntityRecord | undefined;
  readonly kind: FlowKind;
  readonly inferred: boolean;
}

const evidenceOf = (lookup: Lookup, entity: EntityRecord): EvidenceRecord | undefined =>
  lookup.evidenceRecord(entity.evidenceIds[0] ?? '');

const startOf = (lookup: Lookup, entity: EntityRecord): number =>
  evidenceOf(lookup, entity)?.locator.lines?.start ?? 0;

const pathOf = (lookup: Lookup, entity: EntityRecord): string =>
  evidenceOf(lookup, entity)?.locator.path ?? '';

/** Letters as a name is compared: width folded, lower case, no space, `_` or `-`. */
const folded = (text: string): string =>
  text
    .normalize('NFKC')
    .toLowerCase()
    .replace(/[\s_-]+/g, '');

/** The keys of the components of every environment, the longest first. */
function componentKeys(lookup: Lookup): string[] {
  const keys = new Set(
    (lookup.data.architecture?.environments ?? []).flatMap((environment) =>
      environment.components.map((component) => component.key),
    ),
  );
  return [...keys]
    .filter((key) => folded(key).length >= KEY_LENGTH)
    .sort((a, b) => folded(b).length - folded(a).length || (a < b ? -1 : 1));
}

/** The components a text names, by their keys: a name a longer one holds is not named. */
function namedIn(text: string, keys: readonly string[]): { key: string; at: number }[] {
  let left = folded(text);
  const found: { key: string; at: number }[] = [];
  for (const key of keys) {
    const at = left.indexOf(folded(key));
    if (at < 0) continue;
    found.push({ key, at });
    left = left.slice(0, at) + ' '.repeat(folded(key).length) + left.slice(at + folded(key).length);
  }
  return found.sort((a, b) => a.at - b.at);
}

/**
 * The feature of the map a flow is of: the one whose requirements or design hold it (for a
 * mechanism, the feature it is part of), else the one whose name its name or its file bears.
 */
function featureOfFlow(
  lookup: Lookup,
  flow: EntityRecord,
  mapped: readonly EntityRecord[],
): EntityRecord | undefined {
  const path = pathOf(lookup, flow);
  for (const edge of lookup.data.index.relationships) {
    if (edge.type !== 'features:specified_in' && edge.type !== 'features:designed_in') continue;
    const section = lookup.entity(edge.to);
    if (section === undefined || pathOf(lookup, section) !== path) continue;
    const owner = lookup.entity(edge.from);
    if (owner === undefined) continue;
    if (mapped.includes(owner)) return owner;
    return featureOfMechanism(lookup, owner) ?? owner;
  }
  const file = path.slice(path.lastIndexOf('/') + 1);
  return [...mapped]
    .sort((a, b) => b.name.length - a.name.length)
    .find((feature) => flow.name.includes(feature.name) || file.includes(feature.name));
}

/** Whether a flow is how the service works or a procedure of operations. */
function kindOf(lookup: Lookup, flow: EntityRecord, feature: EntityRecord | undefined): FlowKind {
  const place = feature && placeOf(lookup, feature);
  if (place === 'procedure' || OPERATIONS.test(flow.name)) return 'operations';
  if (place === 'user' || place === 'operator') return 'service';
  return OPERATIONS.test(`${flow.description} ${pathOf(lookup, flow)}`) ? 'operations' : 'service';
}

/** Every flow the documents list, with its steps in the order of their lines. */
export function flowsOf(lookup: Lookup): Flow[] {
  const keys = componentKeys(lookup);
  const mapped = featuresInMapOrder(lookup);
  return lookup.data.index.entities
    .filter((entity) => entity.type === FLOW_TYPE)
    .map((entity) => {
      const steps = lookup
        .relationshipsOf(entity.id)
        .filter((edge) => edge.type === 'part_of' && edge.to === entity.id)
        .flatMap((edge) => lookup.entity(edge.from) ?? [])
        .filter((step) => step.type === STEP_TYPE)
        .sort((a, b) => startOf(lookup, a) - startOf(lookup, b));
      const components: string[] = [];
      for (const step of steps) {
        for (const { key } of namedIn(`${step.name} ${step.description}`, keys)) {
          if (!components.includes(key)) components.push(key);
        }
      }
      const feature = featureOfFlow(lookup, entity, mapped);
      return {
        entity,
        steps: steps.map((step) => ({
          name: step.name,
          description: step.description,
          evidenceId: step.evidenceIds[0] ?? '',
        })),
        components,
        feature,
        kind: kindOf(lookup, entity, feature),
        inferred: false,
      };
    });
}

/** The family of a component, by its key, in the largest environment that has it. */
function familyOf(lookup: Lookup, key: string): string {
  for (const environment of lookup.data.architecture?.environments ?? []) {
    const found = environment.components.find((component) => component.key === key);
    if (found) return found.family;
  }
  return 'other';
}

/**
 * A flow worked out from what a feature's documents name (ADR 0038): the feature, then each
 * component they name, from where a request enters to what stores; an inference, each step
 * citing the line its name is on.
 */
function inferredOf(lookup: Lookup, feature: EntityRecord): Flow | undefined {
  const named = new Map<string, string>();
  for (const edge of lookup.relationshipsOf(feature.id)) {
    if (edge.type !== 'features:uses' || edge.from !== feature.id) continue;
    const key = componentKeyOf(lookup, edge.to);
    if (key !== undefined && !named.has(key)) named.set(key, edge.evidenceIds[0] ?? '');
  }
  if (named.size === 0) return undefined;
  const column = (key: string): number => COLUMN[familyOf(lookup, key)] ?? 5;
  const keys = [...named.keys()].sort((a, b) => column(a) - column(b) || (a < b ? -1 : 1));
  return {
    entity: feature,
    steps: [
      {
        name: feature.name,
        description: feature.description,
        evidenceId: feature.evidenceIds[0] ?? '',
      },
      ...keys.map((key) => ({
        name: key,
        description: familyOf(lookup, key),
        evidenceId: named.get(key) ?? '',
      })),
    ],
    components: keys,
    feature,
    kind: 'service',
    inferred: true,
  };
}

/**
 * The flows of the service a newcomer reads first (ADR 0038): those of the features a user
 * reaches, then of operators, then of no feature; by feature in the order of the map; within a
 * feature its sequences first, then its flows, those of its requirements and design first. One
 * of each feature before a second, at most six; fewer than three are made up with flows worked
 * out from what the features of users name.
 */
export function mainFlows(lookup: Lookup): {
  shown: Flow[];
  rest: number;
  operations: Flow[];
} {
  const flows = flowsOf(lookup);
  const mapped = featuresInMapOrder(lookup);
  const order = (flow: Flow): number[] => {
    const place = flow.feature && placeOf(lookup, flow.feature);
    const at = flow.feature ? mapped.indexOf(flow.feature) : -1;
    const own =
      flow.feature !== undefined &&
      /要件|設計|requirement|design/i.test(pathOf(lookup, flow.entity));
    return [
      place === 'user' ? 0 : place === 'operator' ? 1 : 2,
      at < 0 ? mapped.length : at,
      SEQUENCE.test(flow.entity.name) ? 0 : FLOWING.test(flow.entity.name) ? 1 : 2,
      own ? 0 : 1,
    ];
  };
  const compare = (a: Flow, b: Flow): number => {
    const [x, y] = [order(a), order(b)];
    for (let i = 0; i < x.length; i++) if (x[i] !== y[i]) return (x[i] ?? 0) - (y[i] ?? 0);
    return pathOf(lookup, a.entity) < pathOf(lookup, b.entity)
      ? -1
      : startOf(lookup, a.entity) - startOf(lookup, b.entity);
  };
  const service = flows.filter((flow) => flow.kind === 'service').sort(compare);
  const first = new Set<string>();
  const once = service.filter((flow) => {
    const key = flow.feature?.id ?? flow.entity.id;
    if (first.has(key)) return false;
    first.add(key);
    return true;
  });
  const shown = [...once, ...service.filter((flow) => !once.includes(flow))].slice(0, FLOWS_SHOWN);
  if (shown.length < FLOWS_WANTED) {
    const covered = new Set(shown.flatMap((flow) => flow.feature?.id ?? []));
    for (const feature of mapped) {
      if (shown.length >= FLOWS_WANTED) break;
      if (covered.has(feature.id) || placeOf(lookup, feature) !== 'user') continue;
      const inferred = inferredOf(lookup, feature);
      if (inferred) shown.push(inferred);
    }
  }
  return {
    shown,
    rest: service.length - shown.filter((flow) => !flow.inferred).length,
    operations: flows.filter((flow) => flow.kind === 'operations').sort(compare),
  };
}

/** The terms of the lists of terms, by their IDs. */
function termsOf(lookup: Lookup): EntityRecord[] {
  return lookup.data.index.entities.filter((entity) => entity.type === TERM_TYPE);
}

/**
 * A text with what it quotes in backticks shown as code, and each term the rest uses linked to
 * the term, once: what the term is, on hovering.
 */
export function withTerms(lookup: Lookup, text: string): Child[] {
  const used = new Set<string>();
  return text
    .split('`')
    .flatMap((part, position) =>
      position % 2 === 1 ? [h('code', {}, part)] : termsIn(lookup, part, used),
    );
}

function termsIn(lookup: Lookup, text: string, used: Set<string>): Child[] {
  const terms = [...termsOf(lookup)]
    .filter((term) => term.name.length >= 2)
    .sort((a, b) => b.name.length - a.name.length);
  if (terms.length === 0) return [text];
  const out: Child[] = [];
  let plain = '';
  for (let at = 0; at < text.length;) {
    const term = terms.find(
      (candidate) => !used.has(candidate.id) && text.startsWith(candidate.name, at),
    );
    if (term === undefined) {
      plain += text[at] ?? '';
      at++;
      continue;
    }
    if (plain !== '') out.push(plain);
    plain = '';
    used.add(term.id);
    out.push(
      h(
        'a',
        {
          class: 'term-link',
          href: hrefOf({ page: 'entity', id: term.id }),
          title: term.description,
          'data-term-ref': term.id,
        },
        term.name,
      ),
    );
    at += term.name.length;
  }
  if (plain !== '') out.push(plain);
  return out;
}

/** Where a record says it: its file and line, linked when the file can be opened. */
function citation(lookup: Lookup, evidenceId: string, text: string): VElement {
  const evidence = lookup.evidenceRecord(evidenceId);
  const attrs = {
    class: 'locator',
    'data-citation': evidence?.id ?? '',
    title:
      evidence === undefined ? '' : `${evidence.locator.sourceId} ${locatorText(evidence.locator)}`,
  };
  const href = evidence && sourceHref(lookup, evidence.locator);
  return href !== undefined && isSafeHref(href)
    ? h('a', { ...attrs, href }, text)
    : h('span', attrs, text);
}

/** The first clause of a long step, or nothing when the step is short enough to show whole. */
export function firstClause(text: string): string | undefined {
  if (text.length <= STEP_CHARACTERS) return undefined;
  const ends = /[、。，,：:；;]/g;
  for (let found = ends.exec(text); found; found = ends.exec(text)) {
    if (found.index < CLAUSE_FROM) continue;
    if (found.index <= CLAUSE_TO) return `${text.slice(0, found.index)}…`;
    break;
  }
  return `${text.slice(0, STEP_CHARACTERS)}…`;
}

function stepView(lookup: Lookup, step: Step, position: number, hidden: boolean): VElement {
  const short = firstClause(step.name);
  return h(
    'li',
    {
      class: 'flow-step',
      'data-step': position + 1,
      ...(hidden ? { 'data-step-hidden': true } : {}),
      title: step.description,
    },
    h(
      'span',
      { class: 'flow-step__box' },
      // The number of a step is where it is written.
      citation(lookup, step.evidenceId, String(position + 1)),
      ' ',
      short === undefined
        ? h('span', { class: 'flow-step__name' }, withTerms(lookup, step.name))
        : h(
            'details',
            { class: 'flow-step__more', 'data-step-more': true },
            h('summary', {}, h('span', { class: 'flow-step__name' }, withTerms(lookup, short))),
            h('span', { class: 'flow-step__whole' }, withTerms(lookup, step.name)),
          ),
    ),
  );
}

/**
 * The name of a flow as a reader reads it (ADR 0040): the title of its page of the wiki, which says
 * what it is about and not the name of its file, leading to that page; else the record.
 */
function flowName(lookup: Lookup, flow: EntityRecord): VElement {
  const page = lookup.data.wiki?.pages.find((candidate) => candidate.subject === flow.id);
  return page?.title === undefined
    ? entityRef(lookup.words, flow)
    : h('a', { href: hrefOf({ page: 'wiki', id: page.id }), 'data-ref': flow.id }, page.title);
}

function flowView(lookup: Lookup, flow: Flow): VElement {
  const { words } = lookup;
  const document = pathOf(lookup, flow.entity);
  const status = flow.inferred ? 'inference' : flow.entity.status;
  const rest = flow.steps.length - STEPS_SHOWN;
  return h(
    'div',
    {
      class: 'flow',
      'data-flow': flow.entity.id,
      'data-flow-name': flow.entity.name,
      'data-flow-document': document,
      'data-flow-feature': flow.feature?.name ?? '',
      'data-status': status,
      ...(flow.inferred ? { 'data-flow-inferred': true } : {}),
    },
    h(
      'h3',
      { class: 'flow__name' },
      flow.feature !== undefined && [entityRef(words, flow.feature), ' › '],
      flow.inferred ? words.flows.inferredName : flowName(lookup, flow.entity),
      ' ',
      badge(words, status),
    ),
    h(
      'p',
      { class: 'flow__where' },
      flow.inferred
        ? words.flows.inferredMeaning
        : [
            h('span', { class: 'label' }, words.flows.from),
            ' ',
            citation(
              lookup,
              flow.entity.evidenceIds[0] ?? '',
              document.slice(document.lastIndexOf('/') + 1),
            ),
          ],
    ),
    h(
      'ol',
      { class: 'flow-steps' },
      flow.steps
        .slice(0, STEPS_SHOWN)
        .map((step, position) => stepView(lookup, step, position, false)),
    ),
    rest > 0 &&
      h(
        'details',
        { class: 'flow-steps__more', 'data-steps-more': rest },
        h('summary', {}, words.flows.moreSteps(rest)),
        h(
          'ol',
          { class: 'flow-steps' },
          flow.steps
            .slice(STEPS_SHOWN)
            .map((step, position) => stepView(lookup, step, STEPS_SHOWN + position, true)),
        ),
      ),
    !flow.inferred &&
      flow.components.length > 0 &&
      h(
        'p',
        {
          class: 'flow__components',
          'data-flow-components': flow.components.join(' '),
        },
        badge(words, 'inference'),
        ' ',
        h('span', { class: 'label', title: words.flows.passesMeaning }, words.flows.passes),
        ' ',
        flow.components.map((key, i) => {
          const href = componentHrefOfKey(lookup, key);
          return [
            i > 0 && ' → ',
            href === undefined ? h('code', {}, key) : h('a', { href }, h('code', {}, key)),
          ];
        }),
      ),
  );
}

/** A procedure of operations on one line: its name, its file and how many steps it has. */
function operationLine(lookup: Lookup, flow: Flow): VElement {
  const document = pathOf(lookup, flow.entity);
  return h(
    'li',
    {
      'data-flow': flow.entity.id,
      'data-flow-name': flow.entity.name,
      'data-flow-document': document,
    },
    entityRef(lookup.words, flow.entity),
    ' ',
    citation(
      lookup,
      flow.entity.evidenceIds[0] ?? '',
      document.slice(document.lastIndexOf('/') + 1),
    ),
    ' ',
    h('span', { class: 'type' }, lookup.words.flows.stepCount(flow.steps.length)),
  );
}

/**
 * The flows of the service, right after roughly how the system is built, and the procedures of
 * operations folded under them; none when no document lists a flow and none can be worked out.
 */
export function flowsSection(lookup: Lookup): Child {
  const { words } = lookup;
  const { shown, rest, operations } = mainFlows(lookup);
  if (shown.length === 0 && operations.length === 0) return null;
  return sectionView(
    'flows',
    words.flows.title,
    h('p', { class: 'meaning' }, words.flows.meaning),
    shown.length === 0 && h('p', { class: 'notice' }, words.flows.none),
    h(
      'div',
      { class: 'flow-list', 'data-flow-list': 'service' },
      shown.map((flow) => flowView(lookup, flow)),
    ),
    rest > 0 &&
      h(
        'p',
        { class: 'more-link' },
        h(
          'a',
          { href: hrefOf({ page: 'type', type: FLOW_TYPE }), 'data-more': rest },
          words.flows.more(rest),
        ),
      ),
    operations.length > 0 &&
      h(
        'details',
        { class: 'flow-operations', 'data-flow-list': 'operations' },
        h('summary', {}, words.flows.operations(operations.length)),
        h(
          'ul',
          { class: 'list' },
          operations.map((flow) => operationLine(lookup, flow)),
        ),
      ),
  );
}

/** What a newcomer reads before the terms: the summary, what the READMEs say, the features, the flows. */
function readFirst(lookup: Lookup): string {
  const summary = explanationOf(lookup, 'project')?.explanation.sentences.map((s) => s.text) ?? [];
  const projects = lookup.entitiesOfCoreType('project').map((project) => project.description);
  const features = lookup.data.index.entities
    .filter((entity) => entity.type.startsWith('features:') && entity.type.endsWith('feature'))
    .map((entity) => entity.name);
  const steps = mainFlows(lookup).shown.flatMap((flow) => flow.steps.map((step) => step.name));
  return [...summary, ...projects, ...features, ...steps].join('\n').normalize('NFKC');
}

/** The terms the text a newcomer reads first uses most, with their definitions. */
export function glossarySection(lookup: Lookup): Child {
  const { words } = lookup;
  const terms = termsOf(lookup);
  if (terms.length === 0) return null;
  const text = readFirst(lookup);
  const uses = (term: EntityRecord): number => text.split(term.name.normalize('NFKC')).length - 1;
  const used = terms
    .map((term, position) => ({ term, position, count: uses(term) }))
    .filter((item) => item.count > 0)
    .sort((a, b) => b.count - a.count || a.position - b.position)
    .map((item) => item.term);
  const shown = (used.length > 0 ? used : terms).slice(0, TERMS_SHOWN);
  return sectionView(
    'glossary',
    words.glossary.title,
    h('p', { class: 'meaning' }, words.glossary.meaning),
    h(
      'dl',
      { class: 'glossary' },
      shown.map((term) =>
        h(
          'div',
          { class: 'glossary__term', 'data-term': term.name },
          h('dt', {}, entityRef(words, term)),
          h(
            'dd',
            {},
            term.description,
            ' ',
            citation(
              lookup,
              term.evidenceIds[0] ?? '',
              words.flows.citeLine(startOf(lookup, term)),
            ),
          ),
        ),
      ),
    ),
    terms.length > shown.length &&
      h(
        'p',
        { class: 'more-link' },
        h(
          'a',
          {
            href: hrefOf({ page: 'type', type: TERM_TYPE }),
            'data-more': terms.length - shown.length,
          },
          words.glossary.all(terms.length),
        ),
      ),
  );
}
