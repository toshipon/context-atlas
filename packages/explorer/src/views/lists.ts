import type { EntityRecord, GapKind } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { decisionFacts, newestFirst, type DecisionFacts } from '../decisions.ts';
import { containmentRoots, linksOf, partsOf } from '../model.ts';
import { placesOf, type Place } from '../places.ts';
import { hrefOf } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import {
  boundedList,
  claimLine,
  connectionLine,
  entityLine,
  gapView,
  headView,
  lazyDetails,
  pagedList,
  statementView,
} from './common.ts';

/**
 * The pages a long list goes to from the Overview: the structure, the decisions, the gaps of
 * one kind and the entities of one type. Each holds a page of its list, or one closed part per
 * place that is drawn when it is opened.
 */

/** Levels of containment shown below a root on the page of the structure. */
const TREE_DEPTH = 1;
/** Parts listed under one entity. */
const PARTS_SHOWN = 10;
/** Roots or entities drawn when one place is opened. */
const OPENED = 100;
/** Decisions on one page of the decision log. */
const DECISIONS_PER_PAGE = 20;

const NOT_LOCATED = '';

function tree(
  lookup: Lookup,
  entity: EntityRecord,
  depth: number,
  seen: ReadonlySet<string>,
  levels: number,
): Child {
  const parts = partsOf(lookup, entity.id).filter((part) => !seen.has(part.other.id));
  const { words } = lookup;
  if (parts.length === 0) return null;
  if (depth >= levels) {
    return h(
      'p',
      { class: 'notice' },
      h(
        'a',
        { href: hrefOf({ page: 'entity', id: entity.id }) },
        words.overview.parts(parts.length),
      ),
    );
  }
  const within = new Set([...seen, entity.id]);
  return boundedList(
    words,
    parts,
    (part) => [
      statementView(
        lookup,
        part.edge,
        h('span', { class: 'edge-type' }, words.overview.partOfThis),
      ),
      entityLine(lookup, part.other),
      tree(lookup, part.other, depth + 1, within, levels),
    ],
    PARTS_SHOWN,
  );
}

/** What is part of an entity, to some levels, each part under the edge that says so. */
export const treeOf = (lookup: Lookup, entity: EntityRecord, levels: number): Child =>
  tree(lookup, entity, 0, new Set(), levels);

/** Entities grouped by where they are: environments first, then shared places, then the rest. */
function byPlace(
  lookup: Lookup,
  entities: readonly EntityRecord[],
): { place: Place | undefined; entities: EntityRecord[] }[] {
  const places = placesOf(lookup);
  const order = new Map<string, number>();
  for (const family of places.families) {
    for (const environment of family.environments) order.set(environment.place.id, order.size);
  }
  for (const shared of places.shared) order.set(shared.place.id, order.size);
  const groups = new Map<string, { place: Place | undefined; entities: EntityRecord[] }>();
  for (const entity of entities) {
    const place = places.of(entity.id);
    const key = place?.id ?? NOT_LOCATED;
    const group = groups.get(key) ?? { place, entities: [] };
    group.entities.push(entity);
    groups.set(key, group);
  }
  const rank = (place: Place | undefined): number =>
    place === undefined ? Number.MAX_SAFE_INTEGER : (order.get(place.id) ?? order.size);
  return [...groups.values()].sort((a, b) => {
    const difference = rank(a.place) - rank(b.place);
    if (difference !== 0) return difference;
    const pathA = a.place?.id ?? '';
    const pathB = b.place?.id ?? '';
    return pathA < pathB ? -1 : pathA > pathB ? 1 : 0;
  });
}

function placeTitle(lookup: Lookup, place: Place | undefined): string {
  const { words } = lookup;
  if (!place) return words.place.notLocated;
  const places = placesOf(lookup);
  const label = places.label(place);
  if (places.environmentOf(place.id)) return words.place.environment(label);
  if (places.shared.some((shared) => shared.place.id === place.id))
    return words.place.shared(label);
  return label;
}

export function structureView(lookup: Lookup): VElement {
  const roots = containmentRoots(lookup);
  const groups = byPlace(lookup, roots);
  const { words } = lookup;
  return headView(
    'structure',
    words.structure.title,
    h('p', { class: 'meaning' }, words.structure.meaning(roots.length)),
    roots.length === 0 && h('p', { class: 'notice' }, words.overview.noStructure),
    h(
      'ul',
      { class: 'list' },
      groups.map((group) =>
        h(
          'li',
          { 'data-place': group.place?.path ?? NOT_LOCATED },
          lazyDetails(
            words,
            'roots',
            group.place?.id ?? NOT_LOCATED,
            words.place.group(placeTitle(lookup, group.place), group.entities.length),
          ),
        ),
      ),
    ),
  );
}

function rootsIn(lookup: Lookup, placeId: string): Child {
  const places = placesOf(lookup);
  const roots = containmentRoots(lookup).filter(
    (root) => (places.of(root.id)?.id ?? NOT_LOCATED) === placeId,
  );
  return boundedList(
    lookup.words,
    roots,
    (root) =>
      h(
        'div',
        { class: 'root', 'data-root': root.id },
        entityLine(lookup, root),
        tree(lookup, root, 0, new Set(), TREE_DEPTH),
      ),
    OPENED,
  );
}

/** The day, the tags and what replaced a decision, on a line of its own (ADR 0187). */
function timelineLine(lookup: Lookup, facts: DecisionFacts): Child {
  const { words } = lookup;
  const link = (id: string): VElement =>
    h('a', { href: hrefOf({ page: 'entity', id }) }, lookup.entity(id)?.name ?? id);
  const parts: Child[] = [
    h('span', { class: 'date' }, facts.date === '' ? words.decisionLog.undated : facts.date),
  ];
  if (facts.tags.length > 0) parts.push(' · ', words.decisionLog.tags(facts.tags.join(', ')));
  const line = h('p', { class: 'meaning timeline' }, ...parts);
  if (facts.supersededBy.length === 0) return line;
  const now = facts.current === '' ? facts.supersededBy : [facts.current];
  return [
    line,
    h(
      'p',
      { class: 'notice replaced' },
      facts.current === '' ? words.decisionLog.replacedBy : words.decisionLog.ruleNow,
      ...now.flatMap((id, at) => (at === 0 ? [link(id)] : [', ', link(id)])),
    ),
  ];
}

export function decisionsView(lookup: Lookup, from: number, tag?: string): VElement {
  const every = newestFirst(
    lookup.entitiesOfCoreType('decision').map((decision) => decisionFacts(lookup, decision.id)),
  );
  const facts = tag === undefined ? every : every.filter((one) => one.tags.includes(tag));
  const decisions = facts.flatMap((one) => lookup.entity(one.id) ?? []);
  const factsOf = new Map(facts.map((one) => [one.id, one]));
  const tags = [...new Set(every.flatMap((one) => one.tags))].sort();
  const { words } = lookup;
  return headView(
    'decisions',
    words.overview.decisions,
    h('p', { class: 'meaning' }, words.overview.decisionsMeaning),
    tags.length > 0 &&
      h(
        'p',
        { class: 'tags' },
        words.decisionLog.byTag,
        ' ',
        h('a', { href: hrefOf({ page: 'decisions', from: 0 }) }, words.decisionLog.all),
        ...tags.flatMap((one) => [
          ' · ',
          h('a', { href: hrefOf({ page: 'decisions', from: 0, tag: one }) }, one),
        ]),
      ),
    decisions.length === 0 && h('p', { class: 'notice' }, words.overview.noDecision),
    pagedList(
      words,
      decisions,
      (decision) =>
        h(
          'article',
          { class: 'decision', 'data-decision': decision.id },
          entityLine(lookup, decision),
          timelineLine(lookup, factsOf.get(decision.id) ?? decisionFacts(lookup, decision.id)),
          boundedList(
            words,
            linksOf(lookup, decision.id),
            (link) => connectionLine(lookup, link),
            20,
          ),
          boundedList(
            words,
            lookup.claimsAbout(decision.id),
            (claim) => claimLine(lookup, claim, decision.id),
            20,
          ),
        ),
      from,
      (at) =>
        hrefOf(
          tag === undefined
            ? { page: 'decisions', from: at }
            : { page: 'decisions', from: at, tag },
        ),
      DECISIONS_PER_PAGE,
    ),
  );
}

export function gapsPageView(lookup: Lookup, kind: GapKind, from: number): VElement {
  const gaps = lookup.data.gaps.filter((gap) => gap.kind === kind);
  const { words } = lookup;
  return headView(
    'gaps',
    words.gapsPage.title(words.gap[kind]),
    h('p', { class: 'meaning' }, words.gapMeaning[kind]),
    gaps.length === 0 && h('p', { class: 'notice' }, words.gapsPage.none),
    h(
      'div',
      { class: 'gap-group', 'data-gap-kind': kind },
      pagedList(
        words,
        gaps,
        (gap) => gapView(lookup, gap),
        from,
        (at) => hrefOf({ page: 'gaps', kind, from: at }),
      ),
    ),
  );
}

/** The entities of one type: listed when they are few, by place when they are many. */
export function typeView(lookup: Lookup, type: string): VElement {
  const entities = lookup.data.index.entities.filter((entity) => entity.type === type);
  const info = lookup.typeInfo(type);
  const { words } = lookup;
  return headView(
    'type',
    words.type.title,
    h(
      'p',
      {},
      h('code', {}, type),
      info !== undefined && `: ${info.description}`,
      words.type.count(entities.length),
    ),
    entities.length === 0 && h('p', { class: 'notice' }, words.type.none),
    entities.length > 0 && entities.length <= OPENED / 2
      ? boundedList(words, entities, (entity) => entityLine(lookup, entity))
      : h(
          'ul',
          { class: 'list' },
          byPlace(lookup, entities).map((group) =>
            h(
              'li',
              { 'data-place': group.place?.path ?? NOT_LOCATED },
              lazyDetails(
                words,
                'type',
                `${type}\n${group.place?.id ?? NOT_LOCATED}`,
                words.place.group(placeTitle(lookup, group.place), group.entities.length),
              ),
            ),
          ),
        ),
  );
}

function ofTypeIn(lookup: Lookup, key: string): Child {
  const cut = key.indexOf('\n');
  const type = key.slice(0, cut);
  const placeId = key.slice(cut + 1);
  const places = placesOf(lookup);
  const entities = lookup.data.index.entities.filter(
    (entity) => entity.type === type && (places.of(entity.id)?.id ?? NOT_LOCATED) === placeId,
  );
  return boundedList(lookup.words, entities, (entity) => entityLine(lookup, entity), OPENED * 2);
}

/** What a closed part of a page holds once it is opened, by its kind and its key. */
export function lazyView(lookup: Lookup, kind: string, key: string): Child {
  if (kind === 'roots') return rootsIn(lookup, key);
  if (kind === 'type') return ofTypeIn(lookup, key);
  return h('p', { class: 'notice' }, lookup.words.paging.nothing);
}
