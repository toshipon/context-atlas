import { contextFor } from '../context.ts';
import { CORE_ENTITY_TYPES, type ClaimRecord, type EntityRecord } from '../data.ts';
import { diagramOf } from '../diagram.ts';
import type { Lookup } from '../lookup.ts';
import { claimsByStanding, containersOf, linksOf, partsOf } from '../model.ts';
import { placesOf } from '../places.ts';
import { hrefOf } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { bridgePanel } from './bridge.ts';
import {
  boundedList,
  claimLine,
  connectionLine,
  decisionSaid,
  entityLine,
  entityRef,
  gapsView,
  locatorText,
  sectionView,
  shownSentence,
  staleNote,
  statementView,
  withCode,
} from './common.ts';
import { COMMENT_OPENING, reasonsOfSetting } from '../compare.ts';
import { environmentValuesSection, otherEnvironmentsSection } from './compare.ts';
import { diagramView } from './diagram.ts';
import { icon } from './icons.ts';

/** Steps of containment a trail shows. A chain longer than this starts in the middle. */
const TRAIL_LENGTH = 8;

/**
 * Where the entity is: from the Overview through what contains it, outermost first. It follows
 * the records that say one thing is part of another, and stops where they stop or come round.
 */
function trail(lookup: Lookup, entity: EntityRecord): VElement {
  const chain: EntityRecord[] = [];
  const seen = new Set([entity.id]);
  let current = entity;
  while (chain.length < TRAIL_LENGTH) {
    const container = containersOf(lookup, current.id)
      .map((item) => item.other)
      .find((other) => !seen.has(other.id));
    if (!container) break;
    chain.unshift(container);
    seen.add(container.id);
    current = container;
  }
  return h(
    'nav',
    { class: 'crumbs', 'aria-label': lookup.words.entity.where },
    h(
      'ol',
      {},
      h('li', {}, h('a', { href: hrefOf({ page: 'overview' }) }, lookup.words.overview.title)),
      chain.map((container) =>
        h('li', {}, icon('next'), entityRef(lookup.words, container, lookup)),
      ),
    ),
  );
}

/**
 * The claims that say what an entity is for, shown at the head of its page (ADR 0081, 0106): the
 * first comment of a file, or the role of its directory and the names the file declares.
 */
const ROLE_CLAIMS = ['role', 'declares'];

/** What a commit says of a record: its history, not a fact about what it is (ADR 0106). */
const isHistory = (claim: ClaimRecord): boolean => claim.id.includes('/named-in/');

function roleOf(lookup: Lookup, entity: EntityRecord): Child {
  const claims = ROLE_CLAIMS.flatMap(
    (name) =>
      lookup.claimsAbout(entity.id).find((claim) => claim.id === `claim:${entity.id}/${name}`) ??
      [],
  );
  const own = ownRoleOf(lookup, entity, claims);
  if (claims.length === 0 && own === null) return null;
  return h(
    'div',
    { class: 'role', 'data-role': claims[0]?.id },
    own,
    claims.map((claim) =>
      statementView(
        lookup,
        claim,
        h('span', { class: 'sentence' }, withCode(shownSentence(lookup, claim, claim.statement))),
      ),
    ),
  );
}

/**
 * What a file does, said before what its directory is for when the file says nothing of itself
 * (the seventh interviews): the commands it implements, an inference.
 */
function ownRoleOf(lookup: Lookup, entity: EntityRecord, claims: readonly ClaimRecord[]): Child {
  if (
    claims.some((claim) => claim.id.endsWith('/role') && !claim.statement.startsWith('It is in '))
  )
    return null;
  const implemented = lookup
    .relationshipsOf(entity.id)
    .filter((edge) => edge.type === 'implements' && edge.from === entity.id);
  const commands = implemented.flatMap((edge) => {
    const command = lookup.entity(edge.to);
    return command !== undefined && lookup.coreTypeOf(command.type) === 'capability'
      ? [command.name]
      : [];
  });
  const first = implemented[0];
  if (commands.length === 0 || first === undefined) return null;
  return statementView(
    lookup,
    first,
    h(
      'span',
      { class: 'sentence', 'data-file-role': 'implements' },
      lookup.words.entity.implementsCommands(commands),
    ),
  );
}

/**
 * Whether a description says nothing but the name the heading says: 「ファイル internal/cli/ask.go。」
 * under internal/cli/ask.go (the eighth interviews).
 */
function namesItselfOnly(entity: EntityRecord): boolean {
  const named = /^File (\S+)\.$/.exec(entity.description)?.[1];
  return named !== undefined && (named === entity.name || entity.id.endsWith(`:${named}`));
}

function identity(lookup: Lookup, entity: EntityRecord): VElement {
  const coreType = lookup.coreTypeOf(entity.type);
  const typeInfo = lookup.typeInfo(entity.type);
  const { words } = lookup;
  const places = placesOf(lookup);
  const place = places.of(entity.id);
  const environment = place && places.environmentOf(place.id);
  const directory = place && places.entityOf(place);
  const kindName = coreType === undefined ? words.typeName(entity.type) : words.coreType[coreType];
  return h(
    'section',
    { class: 'section section--entity', 'data-section': 'entity', 'data-entity': entity.id },
    statementView(
      lookup,
      entity,
      h('p', { class: 'kind' }, kindName),
      h(
        'h1',
        { class: 'entity-name', tabindex: -1 },
        words.sourceText(entity.name) === entity.name
          ? entity.name
          : // The title of a decision record is a name: said as it is (the eighth interviews).
            lookup.coreTypeOf(entity.type) === 'decision'
            ? h('span', { lang: 'en' }, entity.name)
            : [`${words.englishQuote}「`, h('span', { lang: 'en' }, entity.name), '」'],
      ),
      roleOf(lookup, entity),
      !namesItselfOnly(entity) &&
        h(
          'p',
          { class: 'description' },
          lookup.coreTypeOf(entity.type) === 'decision'
            ? decisionSaid(lookup, entity)
            : withCode(shownSentence(lookup, entity, entity.description)),
        ),
      h(
        'dl',
        { class: 'facts' },
        h('dt', {}, words.entity.id),
        h('dd', {}, h('code', {}, entity.id)),
        h('dt', {}, words.entity.type),
        h(
          'dd',
          {},
          h(
            'a',
            { href: hrefOf({ page: 'type', type: entity.type }) },
            words.typeName(entity.type),
          ),
          coreType !== undefined &&
            coreType !== entity.type &&
            words.entity.isA(words.coreType[coreType]),
          typeInfo !== undefined && `: ${typeInfo.description}`,
        ),
        entity.configPath !== undefined && [
          h('dt', {}, words.entity.path),
          h('dd', {}, h('code', {}, entity.configPath)),
        ],
        // The top folder is where everything is: it is not said (ADR 0081).
        place !== undefined &&
          place.path !== '.' && [
            h('dt', {}, words.entity.place),
            h(
              'dd',
              { 'data-place': place.path },
              directory && directory.id !== entity.id
                ? entityRef(words, directory)
                : h('code', {}, places.label(place)),
              environment !== undefined &&
                words.entity.environmentOf(environment.name, environment.family),
            ),
          ],
        h('dt', {}, words.entity.assertedBy),
        h(
          'dd',
          {},
          `${words.assertedBy[entity.assertedBy.kind]} `,
          h('code', {}, entity.assertedBy.id),
        ),
      ),
    ),
  );
}

/** What an extractor writes before the text of a comment, after its name (ADR 0024). */
const SAYS = ' says: ';
/** The core types whose Deep Dive says first whether a reason is recorded (ADR 0081). */
const REASONED = new Set(['configuration', 'resource']);
/** The edges a value comes through, and how many settings the lines of one are followed to. */
const VALUE_EDGES = new Set(['references', 'depends_on']);
const MAX_SETTING_LINES = 4;

/**
 * Whether a reason is recorded for a setting or a resource, as a context says for a question of
 * why (ADR 0075): a confirmed decision about it. Without one, where it would be written: where
 * the project keeps its decision records, or next to the line that sets it (ADR 0081).
 */
function reasonSection(lookup: Lookup, entity: EntityRecord): VElement | null {
  const coreType = lookup.coreTypeOf(entity.type) ?? entity.type;
  if (!REASONED.has(coreType)) return null;
  const { words } = lookup;
  const decided = lookup
    .claimsAbout(entity.id)
    .filter((claim) => claim.status === 'confirmed_decision');
  if (decided.length > 0) {
    const decisions = [
      ...new Set(decided.flatMap((claim) => claim.subjectIds.filter((id) => id !== entity.id))),
    ].flatMap((id) => lookup.entity(id) ?? []);
    return h(
      'p',
      { class: 'notice reason', 'data-reason': 'recorded' },
      words.entity.reasonRecorded,
      ' ',
      decisions.length > 0
        ? decisions.map((decision, at) => [at > 0 && ' ', entityRef(words, decision, lookup)])
        : decided.map((claim) => withCode(shownSentence(lookup, claim, claim.statement))),
    );
  }
  // A reason that is not decided, by the rule every surface says it by (ADR 0171): a comment
  // next to the line that sets the value, an issue that affects it.
  const reasons = coreType === 'configuration' ? reasonsOfSetting(lookup, entity.id) : [];
  if (reasons.length > 0) {
    return h(
      'div',
      { class: 'notice reason', 'data-reason': 'inferred' },
      reasons.flatMap((reason) =>
        reason.records.map((record) =>
          statementView(
            lookup,
            record,
            words.entity.reasonStated(words.status[reason.status]),
            'statement' in record
              ? record.statement.startsWith(COMMENT_OPENING) && record.statement.includes(SAYS)
                ? record.statement.slice(record.statement.indexOf(SAYS) + SAYS.length)
                : withCode(shownSentence(lookup, record, record.statement))
              : entityRef(words, reason.entity, lookup),
            staleNote(lookup, record.id),
          ),
        ),
      ),
    );
  }
  // Where the decision records are: the directory most of them are in.
  const folders = new Map<string, number>();
  for (const decision of lookup.data.index.entities) {
    if (lookup.coreTypeOf(decision.type) !== 'decision') continue;
    const path = lookup.evidence(decision.evidenceIds[0] ?? '')?.locator.path;
    if (path === undefined || !path.includes('/')) continue;
    const folder = path.slice(0, path.lastIndexOf('/'));
    folders.set(folder, (folders.get(folder) ?? 0) + 1);
  }
  const folder = [...folders.entries()].sort((a, b) => b[1] - a[1])[0]?.[0];
  // The lines that set it: its own, then those of the settings its value comes through.
  const chain = [entity];
  for (let at = 0; at < chain.length && chain.length < MAX_SETTING_LINES; at += 1) {
    for (const edge of lookup.relationshipsOf(chain[at]?.id ?? '')) {
      const next = edge.from === chain[at]?.id ? lookup.entity(edge.to) : undefined;
      if (
        next !== undefined &&
        VALUE_EDGES.has(edge.type) &&
        lookup.coreTypeOf(next.type) === 'configuration' &&
        !chain.includes(next) &&
        chain.length < MAX_SETTING_LINES
      )
        chain.push(next);
    }
  }
  const lines = [
    ...new Set(
      chain.flatMap((setting) => {
        const evidence = lookup.evidence(setting.evidenceIds[0] ?? '');
        return evidence === undefined ? [] : [locatorText(evidence.locator)];
      }),
    ),
  ];
  return h(
    'p',
    { class: 'notice reason', 'data-reason': 'none' },
    words.entity.reasonNone,
    ' ',
    words.entity.reasonWhere,
    folder === undefined
      ? words.entity.reasonDecisionsAnywhere
      : words.entity.reasonDecisions(folder),
    lines.length > 0 && [
      words.entity.reasonOr,
      (coreType === 'resource' ? words.entity.reasonDeclared : words.entity.reasonComment)(
        lines.join(', '),
      ),
    ],
    words.entity.reasonEnd,
  );
}

/**
 * The value of a setting, apart from its reason, as a context says it for a question of why (ADR
 * 0105): the confirmed facts of the settings its value comes through to (`references`,
 * `depends_on`), where nothing further is referenced: a call refers to a variable, and the
 * variable to the line of a file of values that sets it. A setting of which nothing is followed
 * says its own facts.
 */
function valueSection(lookup: Lookup, entity: EntityRecord): VElement | null {
  if ((lookup.coreTypeOf(entity.type) ?? entity.type) !== 'configuration') return null;
  const { words } = lookup;
  const ends: EntityRecord[] = [];
  const seen = new Set<string>();
  const follow = (setting: EntityRecord): void => {
    if (seen.has(setting.id)) return;
    seen.add(setting.id);
    const next = lookup
      .relationshipsOf(setting.id)
      .filter((edge) => edge.from === setting.id && VALUE_EDGES.has(edge.type))
      .flatMap((edge) => lookup.entity(edge.to) ?? [])
      .filter((other) => lookup.coreTypeOf(other.type) === 'configuration');
    if (next.length === 0) ends.push(setting);
    for (const other of next) follow(other);
  };
  follow(entity);
  const facts = ends.flatMap((end) =>
    lookup
      .claimsAbout(end.id)
      .filter((claim) => claim.status === 'confirmed_fact')
      .map((claim) => ({ claim, end })),
  );
  if (facts.length === 0)
    return h('p', { class: 'notice value', 'data-value': 'not_found' }, words.entity.valueNone);
  return h(
    'p',
    { class: 'notice value', 'data-value': 'found' },
    words.entity.valueRecorded,
    facts.map(({ claim, end }, at) => [
      at > 0 && ' ',
      // The sentence leads to the setting it is about, where its evidence is.
      h(
        'a',
        {
          href: hrefOf({ page: 'entity', id: end.id }),
          'data-ref': end.id,
          'data-status': end.status,
        },
        withCode(shownSentence(lookup, claim, claim.statement)),
      ),
    ]),
  );
}

function claimsSection(lookup: Lookup, entity: EntityRecord): VElement {
  const about = lookup.claimsAbout(entity.id);
  const history = about.filter(isHistory);
  // What the head of the page says is not said again (the interviews of 2026-11-30).
  const atTheHead = new Set(ROLE_CLAIMS.map((name) => `claim:${entity.id}/${name}`));
  // Of a decision record, what restates the decision its head says: its own claim of it and the
  // claim of a setting that it decided it (the eighth interviews). The setting stays among the
  // connections.
  const restates = (claim: ClaimRecord): boolean =>
    lookup.coreTypeOf(entity.type) === 'decision' &&
    entity.description !== '' &&
    (claim.statement === entity.description ||
      claim.statement === `${entity.name} decided: ${entity.description}`);
  const groups = claimsByStanding(
    about.filter((claim) => !isHistory(claim) && !atTheHead.has(claim.id) && !restates(claim)),
  );
  const { words } = lookup;
  return sectionView(
    'claims',
    words.entity.claims,
    // Nothing is said to be missing that the head of the page says.
    groups.length + history.length === 0 &&
      !about.some((claim) => atTheHead.has(claim.id)) &&
      h('p', { class: 'notice' }, words.entity.noClaim),
    groups.map((group) =>
      h(
        'div',
        { class: `standing standing--${group.standing.id}`, 'data-standing': group.standing.id },
        h('h3', {}, words.standing[group.standing.id]),
        boundedList(words, group.claims, (claim) => claimLine(lookup, claim, entity.id)),
      ),
    ),
    history.length > 0 &&
      h(
        'div',
        { class: 'standing standing--history', 'data-history': history.length },
        h('h3', {}, words.entity.history),
        boundedList(words, history, (claim) => claimLine(lookup, claim, entity.id)),
      ),
  );
}

/**
 * What changing a file of code breaks, as `atlas impact` counts it, and the tests to look at
 * first, each with why (the ninth interviews). Null for what is not a file of code.
 */
function breaksSection(lookup: Lookup, entity: EntityRecord): VElement | null {
  const impact = lookup.data.impacts?.[entity.id];
  if (impact === undefined) return null;
  const { words } = lookup;
  const reasons = [
    ...new Set(impact.incomplete.map((reason) => words.entity.breaksReason(reason))),
  ];
  return sectionView(
    'breaks',
    words.entity.breaks,
    h(
      'p',
      { 'data-impact': entity.id },
      words.entity.breaksCounts(impact.counts.code, impact.counts.test, impact.counts.document),
      ' ',
      impact.complete
        ? words.entity.breaksComplete
        : words.entity.breaksLowerBound(
            reasons.length > 0 ? reasons : [words.entity.breaksReason('')],
          ),
      ' ',
      withCode(words.entity.breaksCommand(entity.id)),
    ),
    impact.firstTests.length > 0 && [
      h('h3', {}, words.entity.breaksFirstTests),
      h(
        'ul',
        { class: 'list' },
        impact.firstTests.map((test) => {
          const found = lookup.entity(test.id);
          const through =
            test.through === undefined ? '' : (lookup.entity(test.through)?.name ?? test.through);
          return h(
            'li',
            { 'data-first-test': test.id, 'data-why': test.why },
            found ? entityRef(words, found, lookup) : h('code', {}, test.id),
            ' ',
            h(
              'span',
              { class: 'meaning' },
              words.entity.breaksWhy(test.why, test.uses ?? '', test.distance, through),
            ),
          );
        }),
      ),
    ],
  );
}

function connectionsSection(lookup: Lookup, entity: EntityRecord): VElement {
  const containers = containersOf(lookup, entity.id);
  const parts = partsOf(lookup, entity.id);
  const links = linksOf(lookup, entity.id);
  const { words } = lookup;
  return sectionView(
    'connections',
    words.entity.connections,
    containers.length + parts.length + links.length === 0 &&
      h('p', { class: 'notice' }, words.entity.noConnection),
    containers.length > 0 && [
      h('h3', {}, words.entity.partOf),
      boundedList(words, containers, (item) => connectionLine(lookup, item)),
    ],
    links.length > 0 && [
      h('h3', {}, words.entity.related),
      boundedList(words, links, (item) => connectionLine(lookup, item)),
    ],
    parts.length > 0 && [
      h('h3', {}, words.entity.parts(parts.length)),
      boundedList(words, parts, (item) => [
        statementView(
          lookup,
          item.edge,
          h('span', { class: 'edge-type' }, words.overview.partOfThis),
        ),
        entityLine(lookup, item.other),
      ]),
    ],
  );
}

/** What the bounded walk finds around the entity: the same context a prompt would carry. */
function deepDiveSection(lookup: Lookup, entity: EntityRecord): VElement {
  const context = contextFor(lookup, { question: '', seedIds: [entity.id] });
  const { words } = lookup;
  if (!context) return sectionView('deep-dive', words.entity.deepDive);
  const { truncation, limits } = context;
  const around = context.entities.filter((other) => other.id !== entity.id);
  const kinds = [...CORE_ENTITY_TYPES, undefined].map((coreType) => ({
    coreType,
    entities: around.filter((other) => lookup.coreTypeOf(other.type) === coreType),
  }));
  // Nor what its directory is for, when the head says it as what the file is in.
  const saidAtTheHead = lookup
    .claimsAbout(entity.id)
    .some(
      (claim) => claim.id === `claim:${entity.id}/role` && claim.statement.startsWith('It is in '),
    );
  const directoryRole = `claim:dir:${entity.name.slice(0, Math.max(0, entity.name.lastIndexOf('/')))}/role`;
  const nearby = context.claims.filter(
    (claim) =>
      !claim.subjectIds.includes(entity.id) && !(saidAtTheHead && claim.id === directoryRole),
  );
  const frontier = truncation.frontier.flatMap((id) => lookup.entity(id) ?? []);
  return sectionView(
    'deep-dive',
    words.entity.deepDive,
    h(
      'p',
      { class: 'meaning' },
      words.entity.deepDiveMeaning(
        limits.maxDepth,
        limits.maxEntities,
        around.length,
        context.claims.length,
        context.gaps.length,
      ),
    ),
    kinds.map(
      ({ coreType, entities }) =>
        entities.length > 0 && [
          h(
            'h3',
            {},
            words.entity.group(
              coreType === undefined ? words.otherType : words.coreType[coreType],
              entities.length,
            ),
          ),
          boundedList(words, entities, (other) => entityLine(lookup, other), 30),
        ],
    ),
    nearby.length > 0 && [
      h('h3', {}, words.entity.nearby),
      claimsByStanding(nearby).map((group) =>
        h(
          'div',
          { class: `standing standing--${group.standing.id}` },
          h('h4', {}, words.standing[group.standing.id]),
          boundedList(words, group.claims, (claim) => claimLine(lookup, claim), 30),
        ),
      ),
    ],
    h('h3', {}, words.entity.gapsHere),
    context.gaps.length === 0 && h('p', { class: 'notice' }, words.entity.noGapHere),
    gapsView(lookup, context.gaps),
    h('h3', {}, words.entity.ends),
    h(
      'p',
      { class: 'notice', 'data-limits-hit': truncation.limitsHit.join(' ') },
      truncation.limitsHit.length === 0
        ? words.entity.complete
        : words.entity.cut(
            words.list(truncation.limitsHit.map((limit) => words.limit[limit])),
            frontier.length,
          ),
    ),
    frontier.length > 0 &&
      h(
        'p',
        { class: 'frontier' },
        frontier.map((other) => [
          h('span', { 'data-frontier': other.id }, entityRef(words, other, lookup)),
          ' ',
        ]),
      ),
  );
}

export function entityView(lookup: Lookup, entityId: string): Child {
  const entity = lookup.entity(entityId);
  const { words } = lookup;
  if (!entity) {
    return h(
      'section',
      { class: 'section section--head', 'data-section': 'missing' },
      h('h1', { tabindex: -1 }, words.entity.notFound),
      h('p', {}, words.entity.notInIndex),
      h('p', {}, h('code', {}, entityId)),
    );
  }
  return [
    trail(lookup, entity),
    identity(lookup, entity),
    valueSection(lookup, entity),
    reasonSection(lookup, entity),
    claimsSection(lookup, entity),
    breaksSection(lookup, entity),
    environmentValuesSection(lookup, entity.id),
    otherEnvironmentsSection(lookup, entity.id),
    connectionsSection(lookup, entity),
    sectionView(
      'diagram',
      words.entity.around,
      diagramView(
        lookup,
        diagramOf(lookup, { seedIds: [entity.id], maxDepth: 1, maxEntities: 30 }),
      ),
    ),
    deepDiveSection(lookup, entity),
    sectionView('bridge', words.entity.bridge, bridgePanel(lookup, entity.id)),
  ];
}
