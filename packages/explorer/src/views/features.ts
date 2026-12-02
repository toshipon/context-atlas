import type { EntityRecord, FeatureCategoryJson } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { componentHrefOfKey } from './architecture.ts';
import { badge, claimLine, entityRef, locatorView, projectLine, sectionView } from './common.ts';
import { explanationOf, explanationView, sentenceBody } from './explanations.ts';

/**
 * The map of features (ADR 0029): what a user can do with the system, as the names and the
 * headings of its documents give it, and its foundations apart. Every feature is a record of
 * the index, an inference; each card says where a user reaches it, which documents specify and
 * design it, which components its documents name and what is not known, and shows the
 * generated description of it when there is one. What is not recorded says so.
 */

export const FEATURE_TYPE = 'features:feature';
export const FOUNDATION_TYPE = 'features:foundation';
/** A feature operators of the service use (ADR 0032). */
const OPERATOR_TYPE = 'features:operator_feature';
/** What is not a feature a user reaches (ADR 0031), by its kind, in the order it is listed. */
const NOT_USER_FACING = {
  mechanism: 'features:mechanism',
  rule: 'features:rule',
  procedure: 'features:procedure',
  technical: FOUNDATION_TYPE,
} as const;
type OtherKind = keyof typeof NOT_USER_FACING;
const OTHER_KINDS = Object.keys(NOT_USER_FACING) as OtherKind[];
/** What a model is asked about (ADR 0032, 0033). */
const JUDGED_TYPES: ReadonlySet<string> = new Set([
  FEATURE_TYPE,
  OPERATOR_TYPE,
  NOT_USER_FACING.mechanism,
  NOT_USER_FACING.rule,
]);
/** The claim that says the rules could not decide what the documents of a feature are. */
const UNDECIDED_CLAIM = 'claim:features/kind/';
const CATEGORY_TYPE = 'features:category';
const SUB_FEATURE_TYPE = 'features:sub_feature';

/** Cards the Overview shows, at most, of each part of the map; the rest are on their own pages. */
const CARDS_SHOWN = 24;
/** The kinds of entry point, in the order a card counts them. */
const ENTRY_KINDS = ['screen', 'api', 'menu', 'command'] as const;

/** Whether the index records features. */
export function hasFeatures(lookup: Lookup): boolean {
  const types = new Set<string>([FEATURE_TYPE, OPERATOR_TYPE, ...Object.values(NOT_USER_FACING)]);
  return lookup.data.index.entities.some((entity) => types.has(entity.type));
}

/** Whether the rules could not decide what the documents of a feature are. */
function undecided(lookup: Lookup, feature: EntityRecord): boolean {
  return lookup
    .claimsAbout(feature.id)
    .some((claim) => claim.status === 'unknown' && claim.id.startsWith(UNDECIDED_CLAIM));
}

/** What a model said the documents of a candidate of the map are, if it was asked (ADR 0032). */
function verdictOf(lookup: Lookup, feature: EntityRecord): string | undefined {
  if (!JUDGED_TYPES.has(feature.type)) return undefined;
  return explanationOf(lookup, 'feature', feature.name)?.explanation.verdict;
}

/** Where the map puts a record: among the features of users, of operators, or under a kind. */
export type Place = 'user' | 'operator' | OtherKind;

export function placeOf(lookup: Lookup, entity: EntityRecord): Place | undefined {
  const verdict = verdictOf(lookup, entity);
  const ruled =
    entity.type === FEATURE_TYPE
      ? 'feature'
      : entity.type === OPERATOR_TYPE
        ? 'operator'
        : OTHER_KINDS.find((other) => NOT_USER_FACING[other] === entity.type);
  if (ruled === undefined) return undefined;
  const said = verdict ?? ruled;
  return said === 'feature' ? 'user' : (said as Place);
}

/** The features what a model judged to be a mechanism works for, by its ID (ADR 0033). */
function judgedParents(lookup: Lookup): ReadonlyMap<string, string> {
  return new Map((lookup.data.featureParents ?? []).map((parent) => [parent.id, parent.parentId]));
}

function related(lookup: Lookup, entity: EntityRecord, type: string): EntityRecord[] {
  return lookup
    .relationshipsOf(entity.id)
    .filter((edge) => edge.type === type && edge.from === entity.id)
    .flatMap((edge) => lookup.entity(edge.to) ?? []);
}

/** The category a feature is part of. */
function categoryOf(lookup: Lookup, feature: EntityRecord): EntityRecord | undefined {
  return related(lookup, feature, 'part_of').find((entity) => entity.type === CATEGORY_TYPE);
}

function subFeaturesOf(lookup: Lookup, feature: EntityRecord): EntityRecord[] {
  const recorded = lookup
    .relationshipsOf(feature.id)
    .filter((edge) => edge.type === 'part_of' && edge.to === feature.id)
    .flatMap((edge) => lookup.entity(edge.from) ?? [])
    .filter(
      (entity) =>
        entity.type === SUB_FEATURE_TYPE ||
        (entity.type === NOT_USER_FACING.mechanism && placeOf(lookup, entity) === 'mechanism'),
    );
  const judged = [...judgedParents(lookup)]
    .filter(([, parent]) => parent === feature.id)
    .flatMap(([id]) => lookup.entity(id) ?? [])
    .filter((entity) => placeOf(lookup, entity) === 'mechanism');
  return [...recorded, ...judged];
}

/** The feature a mechanism is part of, when one is recorded. */
export function featureOf(lookup: Lookup, mechanism: EntityRecord): EntityRecord | undefined {
  const judged = judgedParents(lookup).get(mechanism.id);
  return (
    related(lookup, mechanism, 'part_of').find(
      (entity) => entity.type === FEATURE_TYPE || entity.type === OPERATOR_TYPE,
    ) ?? (judged === undefined ? undefined : lookup.entity(judged))
  );
}

/** The component of the architecture a call of a module is part of, by its key. */
export function componentKeyOf(lookup: Lookup, entityId: string): string | undefined {
  for (const environment of lookup.data.architecture?.environments ?? []) {
    for (const component of environment.components) {
      if (component.instances.some((instance) => instance.id === entityId)) return component.key;
    }
  }
  return undefined;
}

const notRecorded = (lookup: Lookup): VElement =>
  h('span', { class: 'notice', 'data-not-recorded': true }, lookup.words.features.notRecorded);

/**
 * Whether a model confirmed what a card is (ADR 0032): confirmed, not yet asked, or not decided
 * by the rules and not yet asked.
 */
function confirmation(lookup: Lookup, feature: EntityRecord): VElement {
  const { words } = lookup;
  const verdict = verdictOf(lookup, feature);
  const state =
    verdict !== undefined ? 'confirmed' : undecided(lookup, feature) ? 'undecided' : 'unconfirmed';
  // Not yet confirmed is said on every card of a run without a model: a few words, and the
  // sentence of what it means on hovering (ADR 0037).
  return h(
    'p',
    {
      class: 'notice',
      'data-confirmation': state,
      ...(state === 'unconfirmed' ? { title: words.features.unconfirmed } : {}),
    },
    badge(words, state === 'confirmed' ? 'inference' : 'unknown'),
    ' ',
    state === 'confirmed'
      ? words.features.judged(
          words.features.kinds[placeOf(lookup, feature) === 'operator' ? 'operator' : 'feature'],
        )
      : state === 'undecided'
        ? words.features.undecided
        : words.features.unconfirmedShort,
  );
}

function row(name: string, label: string, ...value: Child[]): VElement {
  return h(
    'div',
    { class: 'feature-card__row', 'data-row': name },
    h('dt', {}, label),
    h('dd', {}, value),
  );
}

function card(lookup: Lookup, feature: EntityRecord): VElement {
  const { words } = lookup;
  const parts = subFeaturesOf(lookup, feature);
  const entries = related(lookup, feature, 'features:reached_by');
  const documents = [
    ...related(lookup, feature, 'features:specified_in').map((section) => ({
      section,
      role: words.features.requirements,
    })),
    ...related(lookup, feature, 'features:designed_in').map((section) => ({
      section,
      role: words.features.design,
    })),
  ];
  const keys = [
    ...new Set(
      related(lookup, feature, 'features:uses').map(
        (component) => componentKeyOf(lookup, component.id) ?? component.name,
      ),
    ),
  ].sort();
  const caveats = lookup.claimsAbout(feature.id);
  const found = explanationOf(lookup, 'feature', feature.name);
  // What the card has, on one line: only what it has some of (ADR 0030).
  const counted = [
    ...ENTRY_KINDS.map((kind) => {
      const count = entries.filter((entry) => entry.description === kind).length;
      return count > 0 && words.features.entryCount(words.features.entryKinds[kind] ?? kind, count);
    }),
    parts.length > 0 && words.features.partCount(parts.length),
  ].filter((item): item is string => typeof item === 'string');
  const first = found?.explanation.sentences[0];
  return h(
    'article',
    { class: 'feature-card', 'data-feature': feature.id, 'data-status': feature.status },
    h('h4', {}, entityRef(words, feature)),
    confirmation(lookup, feature),
    first !== undefined &&
      h(
        'p',
        { class: 'feature-card__description', 'data-status': 'inference' },
        sentenceBody(lookup, first),
      ),
    (counted.length > 0 || keys.length > 0) &&
      h('p', { class: 'feature-card__line' }, words.features.summaryLine(counted, keys.join(', '))),
    h(
      'details',
      { class: 'feature-card__details' },
      h('summary', {}, words.features.details),
      h('p', { class: 'type' }, feature.description),
      found
        ? explanationView(lookup, found)
        : h('p', { class: 'notice', 'data-no-description': true }, words.features.noExplanation),
      h(
        'dl',
        { class: 'feature-card__rows' },
        row(
          'entries',
          words.features.entries,
          entries.length === 0
            ? notRecorded(lookup)
            : h(
                'ul',
                {},
                entries.map((entry) =>
                  h(
                    'li',
                    { 'data-entry': entry.description },
                    h(
                      'span',
                      { class: 'chip' },
                      words.features.entryKinds[entry.description] ?? entry.description,
                    ),
                    ' ',
                    entityRef(words, entry),
                  ),
                ),
              ),
        ),
        row(
          'parts',
          words.features.subFeatures,
          parts.length === 0
            ? notRecorded(lookup)
            : h(
                'ul',
                {},
                parts.map((part) =>
                  h(
                    'li',
                    { 'data-part-kind': part.type === SUB_FEATURE_TYPE ? 'part' : 'mechanism' },
                    part.type !== SUB_FEATURE_TYPE && [
                      h('span', { class: 'chip' }, words.features.kinds.mechanism),
                      ' ',
                    ],
                    entityRef(words, part),
                  ),
                ),
              ),
        ),
        row(
          'documents',
          words.features.documents,
          h(
            'ul',
            {},
            documents.map(({ section, role }) => {
              const evidence = lookup.evidence(section.evidenceIds[0] ?? '');
              return h(
                'li',
                {},
                h('span', { class: 'chip' }, role),
                ' ',
                entityRef(words, section),
                evidence && [' ', locatorView(lookup, evidence)],
              );
            }),
          ),
        ),
        row(
          'components',
          words.features.components,
          keys.length === 0
            ? notRecorded(lookup)
            : [
                h(
                  'ul',
                  {},
                  keys.map((key) => {
                    const href = componentHrefOfKey(lookup, key);
                    return h(
                      'li',
                      { 'data-component-key': key },
                      href ? h('a', { href }, key) : key,
                    );
                  }),
                ),
                h(
                  'p',
                  { class: 'notice' },
                  badge(words, 'inference'),
                  ' ',
                  words.features.inferred,
                ),
              ],
        ),
        caveats.length > 0 &&
          row(
            'caveats',
            words.features.caveats,
            caveats.map((claim) => claimLine(lookup, claim, feature.id)),
          ),
      ),
    ),
  );
}

/**
 * What the READMEs at the top say the project is for, as records with their sources: with a
 * map of features the repositories come last, and this is what of them a reader needs first.
 */
export function purposeSection(lookup: Lookup): Child {
  const projects = lookup.data.index.entities.filter((entity) => entity.type === 'project');
  if (projects.length === 0) return null;
  return sectionView(
    'purpose',
    lookup.words.features.purposeTitle,
    projects.map((project) =>
      h('div', { 'data-project': project.id }, projectLine(lookup, project)),
    ),
  );
}

type Audience = FeatureCategoryJson['audience'];

interface Grouped {
  readonly category: EntityRecord | undefined;
  readonly audience: Audience;
  readonly features: EntityRecord[];
}

/**
 * The features by category, in the order the command line gives the categories (ADR 0030):
 * those a user reaches first, then those of neither, then those of how the system is built. A
 * document written before says no order: the categories of most features come first, and none
 * is taken for technical.
 */
function grouped(lookup: Lookup, features: readonly EntityRecord[]): Grouped[] {
  const byCategory = new Map<string, Grouped>();
  for (const feature of features) {
    const category = categoryOf(lookup, feature);
    const key = category?.id ?? '';
    const known = byCategory.get(key) ?? { category, audience: 'other', features: [] };
    known.features.push(feature);
    byCategory.set(key, known);
  }
  const order = new Map(
    (lookup.data.featureCategories ?? []).map((category, place) => [
      category.id,
      { category, place },
    ]),
  );
  const placed = [...byCategory.entries()].map(([key, group]) => ({
    ...group,
    audience: order.get(key)?.category.audience ?? group.audience,
    place: order.get(key)?.place,
  }));
  const rank: Readonly<Record<Audience, number>> = { user: 0, other: 1, technical: 2 };
  return placed.sort(
    (a, b) =>
      rank[a.audience] - rank[b.audience] ||
      (a.place ?? Infinity) - (b.place ?? Infinity) ||
      b.features.length - a.features.length,
  );
}

/** The features of users, then of operators, in the order the map shows them. */
export function featuresInMapOrder(lookup: Lookup): EntityRecord[] {
  const of = (place: Place): EntityRecord[] =>
    lookup.data.index.entities.filter((entity) => placeOf(lookup, entity) === place);
  return [...grouped(lookup, of('user')).flatMap((group) => group.features), ...of('operator')];
}

/** The cards of features, by category, as many as the Overview shows. */
function cards(lookup: Lookup, groups: readonly Grouped[]): Child {
  let shown = 0;
  return groups.map(({ category, audience, features }) =>
    h(
      'div',
      {
        class: 'feature-category',
        'data-category': category?.name ?? '',
        'data-audience': audience,
      },
      h('h3', {}, category ? entityRef(lookup.words, category) : lookup.words.features.notRecorded),
      features.map((feature) => (shown++ < CARDS_SHOWN ? card(lookup, feature) : null)),
    ),
  );
}

const countOf = (groups: readonly Grouped[]): number =>
  groups.reduce((sum, group) => sum + group.features.length, 0);

/**
 * What is not a feature a user reaches, by its kind (ADR 0031): mechanisms no feature is
 * recorded for, rules across features, procedures, and what is technical or non-functional,
 * with the undecided features a model judged to be one of them. Each says why where a model
 * said it; the rules' reason is a claim on its page.
 */
function othersOf(lookup: Lookup): Map<OtherKind, EntityRecord[]> {
  const out = new Map<OtherKind, EntityRecord[]>(OTHER_KINDS.map((kind) => [kind, []]));
  for (const entity of lookup.data.index.entities) {
    const place = placeOf(lookup, entity);
    if (place === undefined || place === 'user' || place === 'operator') continue;
    if (place === 'mechanism' && featureOf(lookup, entity)) continue;
    out.get(place)?.push(entity);
  }
  return out;
}

function otherLine(lookup: Lookup, entity: EntityRecord): VElement {
  const { words } = lookup;
  const judged = verdictOf(lookup, entity) !== undefined;
  const found = judged ? explanationOf(lookup, 'feature', entity.name) : undefined;
  return h(
    'li',
    { 'data-feature': entity.id, 'data-judged': judged },
    entityRef(words, entity),
    ' ',
    h('span', { class: 'type' }, entity.description),
    found && [
      ' ',
      h('span', { class: 'chip', 'data-status': 'inference' }, words.features.judgedChip),
      explanationView(lookup, found),
    ],
  );
}

/**
 * The map of features: only the features a user reaches, as cards by category, and folded under
 * a heading of its own, what is not one. Nothing when the index has none.
 */
export function featureMapSection(lookup: Lookup): Child {
  if (!hasFeatures(lookup)) return null;
  const { words } = lookup;
  const features = lookup.data.index.entities.filter(
    (entity) => placeOf(lookup, entity) === 'user',
  );
  const operators = lookup.data.index.entities.filter(
    (entity) => placeOf(lookup, entity) === 'operator',
  );
  const groups = grouped(lookup, features);
  const others = othersOf(lookup);
  const folded = [...others.values()].reduce((sum, list) => sum + list.length, 0);
  return sectionView(
    'feature-map',
    words.features.title,
    h('p', { class: 'meaning' }, words.features.meaning),
    h(
      'p',
      { class: 'label', 'data-features': features.length },
      words.features.count(features.length),
    ),
    cards(lookup, groups),
    countOf(groups) > CARDS_SHOWN &&
      h('p', { class: 'notice' }, words.features.more(countOf(groups) - CARDS_SHOWN)),
    operators.length > 0 &&
      h(
        'div',
        { class: 'feature-operators', 'data-operators': operators.length },
        h('h3', {}, words.features.operatorsTitle(operators.length)),
        h('p', { class: 'meaning' }, words.features.operatorsMeaning),
        h(
          'div',
          { class: 'feature-category' },
          operators.slice(0, CARDS_SHOWN).map((operator) => card(lookup, operator)),
        ),
      ),
    folded > 0 &&
      h(
        'details',
        { class: 'feature-technical', 'data-not-user-facing': folded },
        h('summary', {}, words.features.othersTitle(folded)),
        h('p', { class: 'meaning' }, words.features.othersMeaning),
        OTHER_KINDS.map((kind) => {
          const listed = others.get(kind) ?? [];
          return (
            listed.length > 0 &&
            h(
              'div',
              { class: 'feature-others', 'data-kind': kind, 'data-count': listed.length },
              h('h3', {}, words.features.kindsPlural[kind]),
              h('p', { class: 'meaning' }, words.features.kindsMeaning[kind]),
              h(
                'ul',
                {},
                listed.map((entity) => otherLine(lookup, entity)),
              ),
            )
          );
        }),
      ),
  );
}
