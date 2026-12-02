import { statusCards } from './audit.ts';
import { CLAIM_STATUSES, type EntityRecord } from '../data.ts';
import { diagramOf, overviewSeeds } from '../diagram.ts';
import type { Lookup } from '../lookup.ts';
import { containmentRoots, partsOf } from '../model.ts';
import { placesOf } from '../places.ts';
import { variableFileFamiliesOf } from '../compare.ts';
import { projectScopes, type ProjectScope } from '../projects.ts';
import { hrefOf } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import {
  badge,
  boundedList,
  claimLine,
  entityLine,
  entityRef,
  GAP_ORDER,
  gapView,
  headView,
  meter,
  sectionView,
} from './common.ts';
import {
  architectureBriefSection,
  architectureSection,
  componentHrefOfKey,
} from './architecture.ts';
import { diagramView } from './diagram.ts';
import {
  componentExplanationsSection,
  explained,
  explanationGapsSection,
  generatedSummarySection,
  pointersSection,
} from './explanations.ts';
import { featureMapSection, hasFeatures, purposeSection } from './features.ts';
import { flowsSection, glossarySection } from './flows.ts';
import { isUpkeepDecision, whySection } from './why.ts';
import { treeOf } from './lists.ts';

/**
 * The Overview is where a reader new to the project starts. Each section is a short list with
 * its count and a way to the rest, so that the page stays the same size however large the
 * project is: what the project is, its environments, the parts they share, the decisions, what
 * changed, what is not known, and where everything else is.
 */

/** Items a section of the Overview lists before it points to the rest. */
export const OVERVIEW_ITEMS = 8;
/** Levels of containment shown below a root when the project has few roots. */
const TREE_LEVELS = 2;

const stat = (name: string, label: string, count: number): VElement =>
  h('div', { 'data-stat': name }, h('dt', {}, label), h('dd', {}, count));

const more = (shown: number, total: number, href: string, text: string): Child =>
  total > shown &&
  h('p', { class: 'more-link' }, h('a', { href, 'data-more': total - shown }, text));

/** The head of the page: its title, and nothing a reader has to get past. */
// The counts a reader who comes back picks up from open the page (ADR 0077).
const headSection = (lookup: Lookup): VElement =>
  headView('summary', lookup.words.overview.title, statusCards(lookup));

/**
 * About the index (ADR 0030): its sources and how its records stand, near the end of the page,
 * not in front of what the project is.
 */
function aboutIndexSection(lookup: Lookup): VElement {
  const { index, gaps } = lookup.data;
  const records = [...index.entities, ...index.relationships, ...index.claims];
  const { words } = lookup;
  return sectionView(
    'about-index',
    words.overview.aboutIndex,
    h(
      'ul',
      { class: 'list', 'data-region': 'sources' },
      index.sources.map((source) =>
        h(
          'li',
          { 'data-source': source.id },
          h('strong', {}, source.description),
          ' ',
          h('code', {}, source.id),
          h(
            'span',
            { class: 'type' },
            words.overview.sourceLine(source.adapter, words.availability[source.availability]),
          ),
        ),
      ),
    ),
    h(
      'p',
      { class: 'meaning' },
      words.overview.summary(
        records.length,
        index.entities.length,
        index.relationships.length,
        index.claims.length,
      ),
    ),
    h(
      'ul',
      { class: 'standing-list' },
      CLAIM_STATUSES.map((status) => {
        const count = records.filter((record) => record.status === status).length;
        return h(
          'li',
          { 'data-count-status': status, 'data-count': count },
          badge(words, status),
          h('span', { class: 'count' }, count),
          meter(records.length === 0 ? 0 : count / records.length, status),
        );
      }),
    ),
    h(
      'dl',
      { class: 'stats' },
      stat('sources', words.overview.sources, index.sources.length),
      stat('evidence', words.overview.evidenceRecords, index.evidence.length),
      stat('gaps', words.overview.gaps, gaps.length),
    ),
  );
}

/** Capabilities listed under what the project can do, and decisions listed after them. */
const CAPABILITIES_SHOWN = 30;
const DECISIONS_SHOWN = 12;
/** Parts listed under a component and under each of its parts, and one level further down. */
const COMPONENT_PARTS_SHOWN = 20;
const INNER_PARTS_SHOWN = 50;

/**
 * The parts of an entity that have parts of their own, by name: what a reader of the main parts
 * looks for is where things are, not each thing.
 */
const containersIn = (lookup: Lookup, entityId: string): EntityRecord[] =>
  partsOf(lookup, entityId)
    .map((part) => part.other)
    .filter((part) => partsOf(lookup, part.id).length > 0)
    .sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));

/** One of the three things the project section says, under a heading of its own. */
const projectPart = (
  name: string,
  title: string,
  meaning: string,
  ...children: Child[]
): VElement =>
  h(
    'div',
    { class: 'project-part', 'data-part': name },
    h('h3', {}, title),
    h('p', { class: 'meaning' }, meaning),
    children,
  );

/** Directories of an infrastructure listed under what it provides, and names of no group. */
const PROVIDED_SHOWN = 20;
const UNGROUPED_NAMED = 3;

/** What a project's infrastructure provides, worked out from records (ADR 0026). */
function providedView(lookup: Lookup, scope: ProjectScope): Child {
  const { words } = lookup;
  const places = placesOf(lookup);
  return (
    scope.provided.length > 0 && [
      h('p', { class: 'label' }, words.overview.provided),
      h('p', { class: 'meaning' }, words.overview.providedMeaning),
      boundedList(
        words,
        scope.provided,
        (part) =>
          h(
            'div',
            { 'data-provided': part.shared.place.path },
            part.entity
              ? entityRef(words, part.entity)
              : h('code', {}, places.label(part.shared.place)),
            ' ',
            part.groups.map((group) => [
              h(
                'span',
                { class: 'type', 'data-group': group.group, 'data-count': group.resources.length },
                words.overview.providedGroup(group.group, group.resources.length),
              ),
              ' ',
            ]),
            part.ungrouped.length > 0 &&
              h(
                'span',
                { class: 'type', 'data-group': '', 'data-count': part.ungrouped.length },
                words.overview.ungrouped(
                  words.list(part.ungrouped.slice(0, UNGROUPED_NAMED).map((entity) => entity.name)),
                  part.ungrouped.length - UNGROUPED_NAMED,
                ),
              ),
            ' ',
            part.shared.usedBy.length > 0 &&
              h(
                'span',
                { class: 'description' },
                words.overview.usedByEnvironments(
                  words.list(part.shared.usedBy.map((environment) => environment.name)),
                ),
              ),
          ),
        PROVIDED_SHOWN,
      ),
    ]
  );
}

/** The environments of a project, by the directory they are in, with a way to compare them. */
function environmentsOfScope(lookup: Lookup, scope: ProjectScope): Child {
  const { words } = lookup;
  const families = new Map<string, string[]>();
  for (const environment of scope.environments) {
    families.set(environment.family, [
      ...(families.get(environment.family) ?? []),
      environment.name,
    ]);
  }
  return (
    families.size > 0 && [
      h('p', { class: 'label' }, words.overview.itsEnvironments),
      h(
        'ul',
        { class: 'list' },
        [...families.entries()].map(([family, names]) =>
          h(
            'li',
            { 'data-environments': family },
            words.overview.environmentsLine(family, words.list(names)),
            ' ',
            h(
              'a',
              { class: 'action-link', href: hrefOf({ page: 'environments', family }) },
              words.overview.compareFamily,
            ),
          ),
        ),
      ),
    ]
  );
}

/**
 * What one project can do: what its documents list, what its records show, what it decided.
 * With a map of features it is the work of the repository, and of its decisions those about how
 * its documents are written and kept (ADR 0037): the others are why the service is as it is.
 */
function capabilitiesOfScope(lookup: Lookup, scope: ProjectScope, repository: boolean): Child[] {
  const { words } = lookup;
  const decisions = repository ? scope.decisions.filter(isUpkeepDecision) : scope.decisions;
  return [
    scope.capabilities.length === 0 && h('p', { class: 'notice' }, words.overview.noCapability),
    scope.capabilities.length > 0 &&
      boundedList(
        words,
        scope.capabilities,
        (capability) => entityLine(lookup, capability),
        CAPABILITIES_SHOWN,
      ),
    providedView(lookup, scope),
    environmentsOfScope(lookup, scope),
    decisions.length > 0 && [
      h(
        'p',
        { class: 'label' },
        repository ? words.overview.repositoryDecisions : words.overview.decided,
      ),
      boundedList(
        words,
        decisions,
        (decision) => h('div', { 'data-decision': decision.id }, entityLine(lookup, decision)),
        DECISIONS_SHOWN,
      ),
    ],
  ];
}

/**
 * What a reader asks first (ADR 0021): what the project is for, what it can do, and what it is
 * made of. Each is drawn from records, and says so when none is recorded. An index of several
 * projects, a workspace of repositories side by side, says each of them apart (ADR 0026).
 */
function projectSection(lookup: Lookup): VElement {
  // With a map of features, what the READMEs list is the work of the repositories, not what
  // the service does (ADR 0029).
  const repositories = hasFeatures(lookup);
  const projects = lookup.entitiesOfCoreType('project');
  const scopes = projectScopes(lookup);
  const decisions = lookup.entitiesOfCoreType('decision');
  const components = lookup.entitiesOfCoreType('component');
  const { words } = lookup;
  const many = scopes.length > 1;
  return sectionView(
    'project',
    repositories ? words.features.repositories : words.overview.project,
    projectPart(
      'purpose',
      words.overview.purpose,
      words.overview.purposeMeaning,
      projects.length === 0 && h('p', { class: 'notice' }, words.overview.noProject),
      projects.length > 1 &&
        h(
          'p',
          { class: 'notice', 'data-workspace': projects.length },
          words.overview.workspace(projects.length),
        ),
      projects.map((project) => {
        const claims = lookup.claimsAbout(project.id);
        const unknown = claims.some((claim) => claim.status === 'unknown');
        return h(
          'div',
          { 'data-project': project.id },
          // What the command line wrote in place of a description is not shown: the notice
          // below says it in the language of the page.
          entityLine(lookup, project, unknown ? null : undefined),
          boundedList(words, claims, (claim) => claimLine(lookup, claim, project.id)),
          unknown &&
            h(
              'p',
              { class: 'notice', 'data-not-recorded': 'purpose' },
              words.overview.purposeNotRecorded,
            ),
        );
      }),
    ),
    projectPart(
      'capabilities',
      repositories ? words.features.repositoryUse : words.overview.capabilities,
      repositories ? words.features.repositoryUseMeaning : words.overview.capabilitiesMeaning,
      scopes.map((scope) =>
        h(
          'div',
          { class: 'project-scope', 'data-scope': scope.project?.id ?? '' },
          many &&
            h(
              'h4',
              {},
              scope.project ? entityRef(words, scope.project) : words.overview.outsideProjects,
            ),
          capabilitiesOfScope(lookup, scope, repositories),
        ),
      ),
      decisions.length > 0 &&
        h(
          'p',
          { class: 'notice' },
          h(
            'button',
            { type: 'button', 'data-action': 'jump', 'data-target': 'decisions' },
            words.overview.decisionsInLog(decisions.length),
          ),
        ),
    ),
    projectPart(
      'parts',
      words.overview.mainParts,
      words.overview.mainPartsMeaning,
      components.length === 0 && h('p', { class: 'notice' }, words.overview.noParts),
      boundedList(words, components.slice(0, OVERVIEW_ITEMS), (component) =>
        h(
          'div',
          { 'data-component': component.id },
          entityLine(lookup, component),
          boundedList(
            words,
            partsOf(lookup, component.id),
            (part) => [
              entityLine(lookup, part.other),
              boundedList(
                words,
                containersIn(lookup, part.other.id),
                (container) => [
                  entityLine(lookup, container),
                  boundedList(
                    words,
                    containersIn(lookup, container.id),
                    (inner) => entityLine(lookup, inner),
                    INNER_PARTS_SHOWN,
                  ),
                ],
                COMPONENT_PARTS_SHOWN,
              ),
            ],
            COMPONENT_PARTS_SHOWN,
          ),
        ),
      ),
      more(
        OVERVIEW_ITEMS,
        components.length,
        hrefOf({ page: 'type', type: components[0]?.type ?? 'component' }),
        words.overview.allComponents(components.length),
      ),
    ),
  );
}

function environmentsSection(lookup: Lookup): VElement {
  const places = placesOf(lookup);
  const { words } = lookup;
  return sectionView(
    'environments',
    words.overview.environments,
    h('p', { class: 'meaning' }, words.overview.environmentsMeaning),
    places.families.length === 0 &&
      variableFileFamiliesOf(lookup).length === 0 &&
      h('p', { class: 'notice' }, words.overview.noEnvironments),
    variableFileFamiliesOf(lookup).map((family) =>
      h(
        'p',
        { 'data-variable-family': family.path },
        words.compare.variableFamily(
          family.path,
          words.list(family.environments.map((environment) => environment.name)),
        ),
        ' ',
        h(
          'a',
          { class: 'action-link', href: hrefOf({ page: 'environments', family: family.path }) },
          words.overview.compareFamily,
        ),
      ),
    ),
    places.families.map((family) =>
      h(
        'div',
        { class: 'family', 'data-family': family.path },
        h(
          'h3',
          {},
          words.overview.family(family.path, family.environments.length),
          ' ',
          h(
            'a',
            { class: 'action-link', href: hrefOf({ page: 'environments', family: family.path }) },
            words.overview.compareFamily,
          ),
        ),
        h(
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
                h('th', {}, words.overview.environment),
                h('th', {}, words.overview.resources),
                h('th', {}, words.overview.records),
                h('th', {}, words.overview.usesShared),
              ),
            ),
            h(
              'tbody',
              {},
              family.environments.map((environment) => {
                const entity = places.entityOf(environment.place);
                return h(
                  'tr',
                  { 'data-environment': environment.place.path },
                  h(
                    'td',
                    {},
                    entity
                      ? entityRef(words, entity)
                      : h('code', {}, places.label(environment.place)),
                  ),
                  h('td', {}, environment.resources),
                  h('td', {}, environment.entities),
                  h('td', {}, environment.uses.length),
                );
              }),
            ),
          ),
        ),
      ),
    ),
    places.standalone.length > 0 &&
      h(
        'p',
        { class: 'notice' },
        words.overview.standalone(places.standalone.length),
        ' ',
        places.standalone.map((place, i) => [
          i > 0 && ', ',
          h('code', { class: 'place', 'data-standalone': place.path }, places.label(place)),
        ]),
      ),
  );
}

function sharedSection(lookup: Lookup): VElement {
  const places = placesOf(lookup);
  const { words } = lookup;
  const shared = [...places.shared].sort(
    (a, b) => b.usedBy.length - a.usedBy.length || b.resources - a.resources,
  );
  const components = lookup.entitiesOfCoreType('component');
  const listed = OVERVIEW_ITEMS * 3;
  return sectionView(
    'components',
    words.overview.components,
    h(
      'p',
      { class: 'meaning' },
      shared.length > 0 ? words.overview.sharedMeaning : words.overview.componentsMeaning,
    ),
    shared.length > 0 &&
      h(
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
              h('th', {}, words.overview.directory),
              h('th', {}, words.overview.resources),
              h('th', {}, words.overview.usedBy),
            ),
          ),
          h(
            'tbody',
            {},
            shared.slice(0, listed).map((part) => {
              const entity = places.entityOf(part.place);
              return h(
                'tr',
                { 'data-shared': part.place.path },
                h(
                  'td',
                  {},
                  entity ? entityRef(words, entity) : h('code', {}, places.label(part.place)),
                ),
                h('td', {}, part.resources),
                h(
                  'td',
                  {},
                  part.usedBy.length === 0
                    ? words.overview.noEnvironmentUses
                    : words.list(part.usedBy.map((environment) => environment.name)),
                ),
              );
            }),
          ),
        ),
      ),
    shared.length > listed &&
      h('p', { class: 'notice' }, words.overview.moreShared(shared.length - listed)),
    shared.length === 0 &&
      components.length === 0 &&
      h('p', { class: 'notice' }, words.overview.noComponent),
    shared.length === 0 && [
      h(
        'ul',
        { class: 'list' },
        components
          .slice(0, OVERVIEW_ITEMS)
          .map((component) => h('li', {}, entityLine(lookup, component))),
      ),
      more(
        OVERVIEW_ITEMS,
        components.length,
        hrefOf({ page: 'type', type: components[0]?.type ?? 'component' }),
        words.overview.allComponents(components.length),
      ),
    ],
  );
}

function decisionsSection(lookup: Lookup): VElement {
  const decisions = lookup.entitiesOfCoreType('decision');
  const { words } = lookup;
  return sectionView(
    'decisions',
    words.overview.keyDecisions,
    h('p', { class: 'meaning' }, words.overview.keyDecisionsMeaning),
    decisions.length === 0 && h('p', { class: 'notice' }, words.overview.noDecision),
    h(
      'ul',
      { class: 'list' },
      decisions
        .slice(0, OVERVIEW_ITEMS)
        .map((decision) => h('li', { 'data-decision': decision.id }, entityLine(lookup, decision))),
    ),
    more(
      OVERVIEW_ITEMS,
      decisions.length,
      hrefOf({ page: 'decisions', from: 0 }),
      words.overview.allDecisions(decisions.length),
    ),
  );
}

/** What changed: issues and proposed changes, when a tracker is a source. */
function changesSection(lookup: Lookup): VElement {
  const { words } = lookup;
  const changes = [...lookup.entitiesOfCoreType('issue')].sort((a, b) => {
    if (a.updatedAt !== b.updatedAt) return a.updatedAt < b.updatedAt ? 1 : -1;
    return a.id < b.id ? 1 : a.id > b.id ? -1 : 0;
  });
  return sectionView(
    'changes',
    words.overview.changes,
    changes.length === 0 && h('p', { class: 'notice' }, words.overview.noChanges),
    h(
      'ul',
      { class: 'list' },
      changes.slice(0, OVERVIEW_ITEMS).map((change) => h('li', {}, entityLine(lookup, change))),
    ),
    more(
      OVERVIEW_ITEMS,
      changes.length,
      hrefOf({ page: 'type', type: changes[0]?.type ?? 'issue' }),
      words.overview.allChanges(changes.length),
    ),
  );
}

function gapsSection(lookup: Lookup): VElement {
  const { gaps } = lookup.data;
  const { words } = lookup;
  return sectionView(
    'gaps',
    words.overview.knownGaps,
    h('p', { class: 'meaning' }, words.overview.knownGapsMeaning),
    gaps.length === 0 && h('p', { class: 'notice' }, words.overview.noGap),
    GAP_ORDER.map((kind) => {
      const ofKind = gaps.filter((gap) => gap.kind === kind);
      return (
        ofKind.length > 0 &&
        h(
          'div',
          { class: 'gap-group', 'data-gap-kind': kind, 'data-count': ofKind.length },
          h('h3', {}, words.gapHeading(ofKind.length, words.gap[kind])),
          h('p', { class: 'meaning' }, words.gapMeaning[kind]),
          h(
            'ul',
            { class: 'list' },
            ofKind.slice(0, OVERVIEW_ITEMS).map((gap) => h('li', {}, gapView(lookup, gap))),
          ),
          more(
            OVERVIEW_ITEMS,
            ofKind.length,
            hrefOf({ page: 'gaps', kind, from: 0 }),
            words.overview.allGaps(ofKind.length),
          ),
        )
      );
    }),
  );
}

function structureSection(lookup: Lookup): VElement {
  const roots = containmentRoots(lookup);
  // What the project is made of: the outline of a document, its sections, is on the page of the
  // structure and of the document, not here (ADR 0095).
  const shown = roots.filter((root) => root.type !== 'sections:section');
  const { words } = lookup;
  return sectionView(
    'structure',
    words.overview.structure,
    h('p', { class: 'meaning' }, words.overview.structureMeaning(roots.length)),
    roots.length === 0 && h('p', { class: 'notice' }, words.overview.noStructure),
    h(
      'ul',
      { class: 'list' },
      shown
        .slice(0, OVERVIEW_ITEMS)
        .map((root) =>
          h(
            'li',
            {},
            h(
              'div',
              { class: 'root', 'data-root': root.id },
              entityLine(lookup, root),
              shown.length <= OVERVIEW_ITEMS && treeOf(lookup, root, TREE_LEVELS),
            ),
          ),
        ),
    ),
    more(
      OVERVIEW_ITEMS,
      roots.length,
      hrefOf({ page: 'structure' }),
      words.overview.allStructure(roots.length),
    ),
  );
}

function kindsSection(lookup: Lookup): VElement {
  const counts = new Map<string, number>();
  for (const entity of lookup.data.index.entities) {
    counts.set(entity.type, (counts.get(entity.type) ?? 0) + 1);
  }
  const types = [...counts].sort(
    ([a, countA], [b, countB]) => countB - countA || (a < b ? -1 : a > b ? 1 : 0),
  );
  const { words } = lookup;
  const table = (rows: readonly [string, number][]): VElement =>
    h(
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
            h('th', {}, words.overview.kindsType),
            h('th', {}, words.overview.kindsIsA),
            h('th', {}, words.overview.kindsEntities),
          ),
        ),
        h(
          'tbody',
          {},
          rows.map(([type, count]) =>
            h(
              'tr',
              {},
              h('td', {}, h('a', { href: hrefOf({ page: 'type', type }) }, type)),
              h('td', {}, lookup.coreTypeOf(type) ?? ''),
              h('td', {}, count),
            ),
          ),
        ),
      ),
    );
  const shown = OVERVIEW_ITEMS * 2;
  return sectionView(
    'kinds',
    words.overview.kinds,
    h('p', { class: 'meaning' }, words.overview.kindsMeaning(types.length)),
    table(types.slice(0, shown)),
    types.length > shown &&
      h(
        'details',
        { class: 'rest' },
        h('summary', {}, words.overview.moreTypes(types.length - shown)),
        table(types.slice(shown)),
      ),
  );
}

/**
 * In the order a reader asks (ADR 0027): what the system is, what it is made of and how data
 * moves through it, what each part does, why things are as they are, then the environments,
 * the decisions, what changed and what is not known.
 */
export function overviewView(lookup: Lookup): Child {
  // With a map of features (ADR 0029): what the system is, roughly how it is built (ADR 0030),
  // how a request or money moves, what it does, why, where it runs, its words, where to look
  // and what the index is (ADR 0037). The records themselves are folded at the end.
  if (hasFeatures(lookup)) {
    return [
      headSection(lookup),
      generatedSummarySection(lookup),
      purposeSection(lookup),
      architectureBriefSection(lookup),
      flowsSection(lookup),
      featureMapSection(lookup),
      whySection(lookup),
      environmentsSection(lookup),
      differencesSection(lookup),
      glossarySection(lookup),
      pointersSection(lookup),
      explanationGapsSection(lookup),
      aboutIndexSection(lookup),
      recordsSection(lookup, [
        architectureSection(lookup),
        componentsExplained(lookup),
        projectSection(lookup),
        sharedSection(lookup),
        decisionsSection(lookup),
        changesSection(lookup),
        gapsSection(lookup),
        structureSection(lookup),
        diagramSection(lookup),
        kindsSection(lookup),
      ]),
    ];
  }
  return [
    headSection(lookup),
    generatedSummarySection(lookup),
    projectSection(lookup),
    architectureSection(lookup),
    flowsSection(lookup),
    componentsExplained(lookup),
    whySection(lookup),
    environmentsSection(lookup),
    differencesSection(lookup),
    sharedSection(lookup),
    decisionsSection(lookup),
    changesSection(lookup),
    gapsSection(lookup),
    glossarySection(lookup),
    pointersSection(lookup),
    structureSection(lookup),
    diagramSection(lookup),
    explanationGapsSection(lookup),
    aboutIndexSection(lookup),
    kindsSection(lookup),
  ];
}

/** What a model wrote of each component, when it wrote any. */
const componentsExplained = (lookup: Lookup): Child =>
  (lookup.data.explanations?.items ?? []).some((item) => item.kind === 'component') &&
  componentExplanationsSection(lookup, (key) => componentHrefOfKey(lookup, key));

/** What a model wrote of how the environments differ, when it wrote it. */
const differencesSection = (lookup: Lookup): Child =>
  explained(lookup, 'environments') &&
  sectionView(
    'environment-differences',
    lookup.words.explained.environmentsTitle,
    explained(lookup, 'environments'),
  );

const diagramSection = (lookup: Lookup): VElement =>
  sectionView(
    'diagram',
    lookup.words.overview.diagram,
    diagramView(lookup, diagramOf(lookup, { seedIds: overviewSeeds(lookup) })),
  );

/**
 * The records themselves, folded (ADR 0037): the components and their flows, the repositories
 * and what their READMEs list, every decision, what is not known, the structure. A newcomer
 * reads the sections above them first; a jump into one opens it.
 */
function recordsSection(lookup: Lookup, sections: readonly Child[]): VElement {
  const { words } = lookup;
  return h(
    'details',
    { class: 'records', 'data-section': 'records' },
    h('summary', {}, h('span', { class: 'records__title' }, words.overview.recordsTitle)),
    h('p', { class: 'meaning' }, words.overview.recordsMeaning),
    sections,
  );
}
