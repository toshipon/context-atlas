/**
 * Where to pick up, and what is open (ADR 0077): the counts a page opens with, and the page that
 * lists every conflict, proposal and unknown with what bears on it. What bears on a record is
 * worked out by the command line (`audit` of the data document); this only shows it.
 */
import type { AssertionRecord, AuditItemJson, AuditJson, RevisitJson } from '../data.ts';
import { sentencePatternOf } from '../i18n/sentences.ts';
import type { Lookup } from '../lookup.ts';
import { placesOf } from '../places.ts';
import { hrefOf, type AuditSection } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import {
  boundedList,
  entityRef,
  headView,
  locatorView,
  recordLine,
  sectionView,
} from './common.ts';

const KIND_OF: Readonly<Record<Exclude<AuditSection, 'changes'>, AuditItemJson['kind']>> = {
  conflicts: 'conflict',
  proposals: 'proposal',
  unknowns: 'unknown',
};

/**
 * The unknowns of the modules and the stacks that are not read, said once for each kind with the
 * names and the places that call them (ADR 0096), and the other items as they are. A record is
 * one of them when its sentence is the one the reader writes of it.
 */
export interface UnreadGroup {
  readonly kind: 'module' | 'stack';
  readonly names: readonly string[];
  readonly places: readonly string[];
  readonly items: readonly AuditItemJson[];
  /** Where those fetched from another repository come from, once for each name and source. */
  readonly remote: readonly RemoteSource[];
}

/**
 * Where a module call fetches its module from when that is another repository, as the command
 * line works it out (`remoteModules` of the data document): its name and that source.
 */
export interface RemoteSource {
  readonly name: string;
  readonly repository: string;
  readonly path: string;
  readonly ref: string;
}

/** Where the module a call names is fetched from, when the data document says it is remote. */
export function remoteSourceOf(lookup: Lookup, moduleId: string): RemoteSource | undefined {
  const found = lookup.data.remoteModules?.find((entry) => entry.id === moduleId);
  if (found === undefined) return undefined;
  const { repository, path, ref } = found;
  return { name: moduleId.slice(moduleId.lastIndexOf('/') + 1), repository, path, ref };
}

const UNREAD: Readonly<Record<string, UnreadGroup['kind']>> = {
  'module-not-read': 'module',
  'stack-not-read': 'stack',
};

export function unreadOf(
  lookup: Lookup,
  items: readonly AuditItemJson[],
): { readonly groups: readonly UnreadGroup[]; readonly rest: readonly AuditItemJson[] } {
  const places = placesOf(lookup);
  const found = new Map<
    UnreadGroup['kind'],
    {
      names: Set<string>;
      places: Set<string>;
      items: AuditItemJson[];
      remote: Map<string, RemoteSource>;
    }
  >();
  const rest: AuditItemJson[] = [];
  for (const item of items) {
    const claim = lookup.claim(item.recordId);
    const subject = claim && lookup.entity(claim.subjectIds[0] ?? '');
    const pattern =
      claim &&
      subject &&
      claim.assertedBy.kind === 'extractor' &&
      sentencePatternOf(
        {
          record: 'claim',
          id: claim.id,
          type: subject.type,
          coreType: lookup.coreTypeOf(subject.type),
        },
        claim.statement,
      );
    const kind = pattern ? UNREAD[pattern.id] : undefined;
    if (!pattern || kind === undefined) {
      rest.push(item);
      continue;
    }
    const items: AuditItemJson[] = [];
    const group = found.get(kind) ?? {
      names: new Set<string>(),
      places: new Set<string>(),
      items,
      remote: new Map<string, RemoteSource>(),
    };
    found.set(kind, group);
    const address = pattern.parts[0] ?? '';
    group.names.add(address.slice(address.lastIndexOf('.') + 1));
    const place = places.of(subject.id)?.path;
    if (place !== undefined && place !== '') group.places.add(place);
    group.items.push(item);
    const remote = remoteSourceOf(lookup, subject.id);
    if (remote !== undefined) group.remote.set(JSON.stringify(remote), remote);
  }
  const groups = [...found.entries()].map(([kind, group]) => ({
    kind,
    names: [...group.names].sort(),
    places: [...group.places].sort(),
    items: group.items,
    remote: [...group.remote.values()].sort((a, b) =>
      a.name < b.name ? -1 : a.name > b.name ? 1 : 0,
    ),
  }));
  return { groups, rest };
}

/** The records the last run made or changed: those whose time is the time of the run. */
function changedOf(lookup: Lookup, audit: AuditJson): AssertionRecord[] {
  const at = audit.lastRun?.at;
  if (at === undefined) return [];
  const { entities, relationships, claims } = lookup.data.index;
  return [...entities, ...relationships, ...claims].filter((record) => record.updatedAt === at);
}

/** Whether the last run made every record: a first index, with nothing before to differ from. */
function firstIndex(
  lookup: Lookup,
  changed: readonly AssertionRecord[],
  audit: AuditJson,
): boolean {
  const { entities, relationships, claims } = lookup.data.index;
  return (
    changed.length === entities.length + relationships.length + claims.length &&
    changed.every((record) => record.createdAt === audit.lastRun?.at)
  );
}

/**
 * The disagreements and proposals about the same decisions and the same open tickets, said in one
 * card (ADR 0112): each group of two or more, by the ID of each of its records. What bears on
 * nothing is said on its own.
 */
export function sharedOf(
  items: readonly AuditItemJson[],
): ReadonlyMap<string, readonly AuditItemJson[]> {
  const groups = new Map<string, AuditItemJson[]>();
  for (const item of items) {
    if (item.kind === 'unknown' || item.decisions.length + item.openIssues.length === 0) continue;
    const key = `${[...item.decisions].sort().join(' ')}|${[...item.openIssues].sort().join(' ')}`;
    groups.set(key, [...(groups.get(key) ?? []), item]);
  }
  const out = new Map<string, readonly AuditItemJson[]>();
  for (const group of groups.values()) {
    if (group.length < 2) continue;
    for (const item of group) out.set(item.recordId, group);
  }
  return out;
}

/** The decisions that bear on a disagreement or a proposal. */
function bearingOf(audit: AuditJson): number {
  return new Set(
    audit.items.filter((item) => item.kind !== 'unknown').flatMap((item) => item.decisions),
  ).size;
}

function decisionsOf(lookup: Lookup): number {
  return lookup.data.index.entities.filter(
    (entity) =>
      lookup.coreTypeOf(entity.type) === 'decision' && entity.status === 'confirmed_decision',
  ).length;
}

// How many open records of each kind are said in a line under the cards.
const CARD_LINES = 3;

function card(name: string, count: string, label: string, href: string, note?: string): VElement {
  return h(
    'a',
    { class: 'status-card', 'data-status-card': name, href },
    h('span', { class: 'status-card__count' }, count),
    h('span', { class: 'status-card__label' }, label),
    note !== undefined && h('span', { class: 'status-card__note' }, note),
  );
}

/**
 * Where a reader who comes back picks up (ADR 0077, ADR 0084): five cards, each a link to where
 * its records are listed, and under them what the disagreements, the proposals and the unknowns
 * a person can fill say, a line each.
 */
export function statusCards(
  lookup: Lookup,
  lineOf: (record: AssertionRecord) => Child = (record) => recordLine(lookup, record),
  withLines = true,
): Child {
  const audit = lookup.data.audit;
  if (audit === undefined) return null;
  const { words } = lookup;
  const of = (kind: AuditItemJson['kind']) => audit.items.filter((item) => item.kind === kind);
  const unknowns = of('unknown');
  const fillable = unknowns.filter((item) => item.fillable === true);
  const run = audit.lastRun;
  const changed = changedOf(lookup, audit);
  const first = run !== undefined && firstIndex(lookup, changed, audit);
  const made = changed.filter((record) => record.createdAt === run?.at).length;
  // Each line is the record itself, with its status and its lines, as every statement is (M11);
  // the wiki says it as a sentence with the marks of its lines.
  const said = (
    kind: string,
    label: string,
    items: readonly AuditItemJson[],
    section: AuditSection,
  ): VElement[] =>
    items.slice(0, CARD_LINES).flatMap((item) => {
      const record = recordOf(lookup, item.recordId);
      return record === undefined
        ? []
        : [
            h(
              'li',
              { 'data-status-line': kind },
              h('a', { class: 'label', href: hrefOf({ page: 'audit', section }) }, label),
              h('span', {}, lineOf(record)),
            ),
          ];
    });
  const unread = unreadOf(lookup, fillable);
  const unreadLines = unread.groups.map((group) =>
    h(
      'li',
      { 'data-status-line': 'unknown', 'data-unread': group.kind },
      h(
        'a',
        { class: 'label', href: hrefOf({ page: 'audit', section: 'unknowns' }) },
        words.audit.unknownLine,
      ),
      h('span', {}, words.audit.unread(group.kind, group.names, group.places)),
    ),
  );
  const lines = [
    ...said('conflict', words.audit.conflicts, of('conflict'), 'conflicts'),
    ...said('proposal', words.audit.proposals, of('proposal'), 'proposals'),
    ...unreadLines,
    ...said(
      'unknown',
      words.audit.unknownLine,
      unread.rest.slice(0, Math.max(0, CARD_LINES - unreadLines.length)),
      'unknowns',
    ),
  ];
  return [
    h(
      'nav',
      { class: 'status-cards', 'data-status-cards': true, 'aria-label': words.audit.cardsLabel },
      card(
        'decisions',
        String(decisionsOf(lookup)),
        words.audit.decisions,
        hrefOf({ page: 'decisions', from: 0 }),
        words.audit.decisionsNote(bearingOf(audit)),
      ),
      card(
        'proposals',
        String(of('proposal').length),
        words.audit.proposals,
        hrefOf({ page: 'audit', section: 'proposals' }),
        words.audit.countedOnce,
      ),
      card(
        'conflicts',
        String(of('conflict').length),
        words.audit.conflicts,
        hrefOf({ page: 'audit', section: 'conflicts' }),
        words.audit.countedOnce,
      ),
      card(
        'changes',
        first ? words.audit.first : String(changed.length),
        words.audit.changes,
        hrefOf({ page: 'audit', section: 'changes' }),
        run === undefined
          ? words.audit.noLastRun
          : first
            ? words.audit.firstIndex
            : words.audit.difference(made, changed.length - made, run.at, run.mode),
      ),
      card(
        'unknowns',
        String(fillable.length),
        words.audit.unknowns,
        hrefOf({ page: 'audit', section: 'unknowns' }),
        words.audit.unknownsOf(unknowns.length, fillable.length),
      ),
    ),
    withLines &&
      lines.length > 0 &&
      h('ul', { class: 'status-lines', 'data-status-lines': true }, lines),
  ];
}

function recordOf(lookup: Lookup, id: string): AssertionRecord | undefined {
  return lookup.entity(id) ?? lookup.relationship(id) ?? lookup.claim(id);
}

function bearing(lookup: Lookup, label: string, ids: readonly string[], none: string): VElement {
  const entities = ids.flatMap((id) => lookup.entity(id) ?? []);
  return h(
    'div',
    { class: 'audit-row__bearing' },
    h('span', { class: 'label' }, label),
    entities.length === 0
      ? h('span', { class: 'audit-row__none' }, none)
      : h(
          'ul',
          { class: 'audit-row__list' },
          entities.map((entity) =>
            h(
              'li',
              {},
              entityRef(lookup.words, entity, lookup),
              ' ',
              entity.description !== '' && h('span', { class: 'description' }, entity.description),
            ),
          ),
        ),
  );
}

/** What bears on one or more records: the decisions, the open tickets and the lines, once. */
function bearings(
  lookup: Lookup,
  items: readonly AuditItemJson[],
  common: ReadonlySet<string> = new Set(),
): VElement[] {
  const { words } = lookup;
  const first = items[0];
  const evidence = [...new Set(items.flatMap((item) => item.evidence))].flatMap(
    (id) => lookup.evidence(id) ?? [],
  );
  // What every record of the section shares is said at its head, not again here.
  const decisions = (first?.decisions ?? []).filter((id) => !common.has(id));
  const onlyCommon = decisions.length === 0 && (first?.decisions.length ?? 0) > 0;
  return [
    bearing(
      lookup,
      words.audit.decided,
      decisions,
      onlyCommon ? words.audit.onlyCommon : words.audit.noDecision,
    ),
    bearing(lookup, words.audit.openTickets, first?.openIssues ?? [], words.audit.noTicket),
    h(
      'div',
      { class: 'audit-row__bearing' },
      h('span', { class: 'label' }, words.audit.lines),
      evidence.length === 0
        ? h('span', { class: 'audit-row__none' }, words.audit.noLines)
        : evidence.map((found) => locatorView(lookup, found)),
    ),
  ];
}

/**
 * The decisions that bear on every disagreement or proposal of a section of two or more: said
 * once at its head (the eighth interviews).
 */
function commonDecisions(items: readonly AuditItemJson[]): ReadonlySet<string> {
  const [first, ...rest] = items;
  if (first === undefined || rest.length === 0 || first.kind === 'unknown') return new Set();
  return new Set(first.decisions.filter((id) => rest.every((item) => item.decisions.includes(id))));
}

function row(
  lookup: Lookup,
  item: AuditItemJson,
  common: ReadonlySet<string> = new Set(),
): VElement | null {
  const record = recordOf(lookup, item.recordId);
  if (record === undefined) return null;
  return h(
    'div',
    {
      class: `audit-row audit-row--${item.kind}`,
      'data-audit-record': item.recordId,
      'data-audit-kind': item.kind,
      'data-fillable': item.fillable === undefined ? undefined : String(item.fillable),
    },
    recordLine(lookup, record),
    bearings(lookup, [item], common),
  );
}

function sharedTitle(lookup: Lookup, items: readonly AuditItemJson[]): string {
  const count = (kind: AuditItemJson['kind']) => items.filter((item) => item.kind === kind).length;
  return lookup.words.audit.shared(count('conflict'), count('proposal'));
}

/** The records that share their decisions and tickets, in one card, with what bears on them once. */
function sharedRow(
  lookup: Lookup,
  items: readonly AuditItemJson[],
  common: ReadonlySet<string> = new Set(),
): VElement {
  const title = sharedTitle(lookup, items);
  return h(
    'div',
    { class: 'audit-row audit-row--shared', 'data-audit-shared': items.length },
    h('p', { class: 'label' }, title),
    h('p', { class: 'meaning' }, lookup.words.audit.sharedLead(items.length)),
    items.flatMap((item) => {
      const record = recordOf(lookup, item.recordId);
      return record === undefined
        ? []
        : [
            h(
              'div',
              {
                class: `audit-row__record audit-row--${item.kind}`,
                'data-audit-record': item.recordId,
                'data-audit-kind': item.kind,
              },
              recordLine(lookup, record),
            ),
          ];
    }),
    bearings(lookup, items, common),
  );
}

function kindSection(
  lookup: Lookup,
  audit: AuditJson,
  section: keyof typeof KIND_OF,
  whole: boolean,
): VElement {
  const { words } = lookup;
  const items = audit.items.filter((item) => item.kind === KIND_OF[section]);
  // A card of records that share their decisions and tickets is said where its first record is,
  // and pointed to from the other sections of the whole page (ADR 0112).
  const shared = sharedOf(audit.items);
  const common = commonDecisions(items);
  const said = new Set<readonly AuditItemJson[]>();
  const rowOrShared = (item: AuditItemJson): Child => {
    const group = shared.get(item.recordId);
    if (group === undefined) return row(lookup, item, common) ?? h('code', {}, item.recordId);
    if (said.has(group)) return null;
    said.add(group);
    if (whole && group[0]?.kind !== item.kind)
      return h(
        'p',
        { class: 'audit-row audit-row--pointer', 'data-audit-shared-at': group[0]?.recordId },
        h(
          'a',
          { href: hrefOf({ page: 'audit', section: 'conflicts' }) },
          words.audit.sharedAbove(sharedTitle(lookup, group)),
        ),
      );
    return sharedRow(
      lookup,
      group,
      group.every((one) => one.kind === items[0]?.kind) ? common : new Set(),
    );
  };
  // Those a document could fill first; those about what the tool did not read folded after them.
  const fillable = items.filter((item) => item.fillable !== false);
  const coverage = items.filter((item) => item.fillable === false);
  const rowOf = (item: AuditItemJson) => row(lookup, item) ?? h('code', {}, item.recordId);
  // The unknowns of what is not read, once a kind, with their records folded under the sentence.
  const listed = (list: readonly AuditItemJson[]): Child => {
    const unread = unreadOf(lookup, list);
    return [
      unread.groups.map((group) =>
        h(
          'div',
          { class: 'audit-row audit-row--unknown', 'data-unread': group.kind },
          h('p', {}, words.audit.unread(group.kind, group.names, group.places)),
          group.remote.length > 0 &&
            h(
              'ul',
              { class: 'audit-row__list' },
              group.remote.map((source) =>
                h(
                  'li',
                  { 'data-remote-source': source.name },
                  words.audit.fetchedFrom(source.name, source.repository, source.path, source.ref),
                ),
              ),
            ),
          h(
            'details',
            { class: 'more' },
            h('summary', {}, words.audit.unreadRecords(group.items.length)),
            group.items.map(rowOf),
          ),
        ),
      ),
      boundedList(words, unread.rest, rowOf, 100),
    ];
  };
  return sectionView(
    `audit-${section}`,
    section === 'unknowns'
      ? words.audit.section.unknowns(fillable.length, coverage.length)
      : words.audit.section[section](items.length),
    items.length === 0 && h('p', { class: 'notice' }, words.audit.none),
    section === 'unknowns' &&
      items.length > 0 &&
      h(
        'p',
        { class: 'meaning', 'data-unknowns-lead': true },
        words.audit.unknownsLead(items.length, fillable.length, coverage.length),
      ),
    common.size > 0 &&
      h(
        'div',
        { class: 'audit-row__bearing', 'data-common-decisions': common.size },
        h('span', { class: 'label' }, words.audit.commonDecisions(items.length)),
        h(
          'ul',
          { class: 'audit-row__list' },
          [...common].flatMap((id) => {
            const entity = lookup.entity(id);
            return entity === undefined ? [] : [h('li', {}, entityRef(words, entity, lookup))];
          }),
        ),
      ),
    section === 'unknowns' ? listed(fillable) : fillable.map(rowOrShared),
    coverage.length > 0 &&
      h(
        'details',
        { class: 'more', 'data-audit-coverage': coverage.length },
        h('summary', {}, words.audit.coverageFolded(coverage.length)),
        h('p', { class: 'meaning' }, words.audit.coverage),
        listed(coverage),
      ),
  );
}

function changesSection(lookup: Lookup, audit: AuditJson): VElement {
  const { words } = lookup;
  const changed = changedOf(lookup, audit);
  const run = audit.lastRun;
  // A first index made every record; it is said, and they are not listed as changes (ADR 0084).
  const first = run !== undefined && firstIndex(lookup, changed, audit);
  return sectionView(
    'audit-changes',
    first ? words.audit.section.first : words.audit.section.changes(changed.length),
    h(
      'p',
      { class: 'meaning' },
      run === undefined
        ? words.audit.noLastRun
        : first
          ? words.audit.everything(run.at)
          : words.audit.changesLead(run.at),
    ),
    !first &&
      boundedList(
        words,
        changed,
        (record) => {
          const value = run?.values?.find((change) => change.claimId === record.id);
          return h(
            'div',
            { 'data-changed': record.id },
            value !== undefined &&
              h(
                'p',
                { class: 'value-change', 'data-value-change': value.at },
                h('code', {}, value.at),
                ' ',
                h('code', {}, value.setting),
                ' ',
                value.withheld === true
                  ? words.audit.valueWithheld
                  : words.audit.valueChanged(value.from ?? '', value.to ?? ''),
              ),
            recordLine(lookup, record),
          );
        },
        50,
      ),
  );
}

/**
 * The reasons that may be out of date (ADR 0176) and the comments at odds with their value, to be
 * checked (the eighth interviews), in one section; nothing when there is neither.
 */
function reasonsSection(lookup: Lookup, audit: AuditJson): Child {
  const { words } = lookup;
  const stale = audit.lastRun?.staleReasons ?? [];
  const odds = audit.atOdds ?? [];
  const unread = audit.commentsNotRead ?? 0;
  if (stale.length + odds.length === 0 && unread === 0) return null;
  const reasonRow = (claimId: string, said: string): Child => {
    const record = recordOf(lookup, claimId);
    return h(
      'div',
      { class: 'audit-row', 'data-reason-record': claimId },
      h('p', { class: 'notice' }, said),
      record === undefined ? h('code', {}, claimId) : recordLine(lookup, record),
    );
  };
  return sectionView(
    'audit-reasons',
    words.audit.section.reasons(stale.length + odds.length),
    h('p', { class: 'meaning' }, words.audit.reasonsLead),
    stale.map((reason) =>
      reasonRow(reason.claimId, words.audit.staleReasonRow(reason.setting, reason.from, reason.to)),
    ),
    odds.map((odd) => reasonRow(odd.claimId, words.audit.atOddsRow(odd.setting, odd.from, odd.to))),
    unread > 0 &&
      h(
        'p',
        { class: 'notice', 'data-comments-not-read': unread },
        words.audit.commentsNotRead(unread),
      ),
  );
}

/**
 * What changed under the conditions to look at a decision again (ADR 0192), each condition once
 * with its changes; nothing when nothing did.
 */
function revisitSection(lookup: Lookup, audit: AuditJson): Child {
  const { words } = lookup;
  const changes = audit.lastRun?.revisit ?? [];
  if (changes.length === 0) return null;
  const said = (one: RevisitJson): string => {
    if (one.kind === 'gone') return words.audit.revisitGone;
    if (one.kind === 'replaced') return words.audit.revisitReplaced(one.to ?? '');
    if (one.kind === 'lines') return words.audit.revisitLines;
    return one.withheld === true
      ? words.audit.revisitWithheld(one.setting ?? '')
      : words.audit.revisitValue(one.setting ?? '', one.from ?? '', one.to ?? '');
  };
  return sectionView(
    'audit-revisit',
    words.audit.section.revisit(changes.length),
    h('p', { class: 'meaning' }, words.audit.revisitLead),
    [...new Set(changes.map((one) => one.claimId))].map((claimId) => {
      const record = recordOf(lookup, claimId);
      return h(
        'div',
        { class: 'audit-row', 'data-revisit-record': claimId },
        record === undefined ? h('code', {}, claimId) : recordLine(lookup, record),
        changes
          .filter((one) => one.claimId === claimId)
          .map((one) =>
            h(
              'p',
              { class: 'notice' },
              h('code', {}, one.about),
              ' ',
              said(one),
              one.at !== undefined && [' ', h('code', {}, one.at)],
            ),
          ),
      );
    }),
  );
}

/** Every conflict, proposal and unknown with what bears on it, or one section of them. */
export function auditView(lookup: Lookup, section?: AuditSection): VElement {
  const { words } = lookup;
  const audit = lookup.data.audit;
  const sections: readonly AuditSection[] =
    section === undefined ? ['conflicts', 'proposals', 'unknowns', 'changes'] : [section];
  return h(
    'div',
    { class: 'audit', 'data-audit': section ?? 'all' },
    headView(
      'audit',
      words.audit.title,
      h('p', { class: 'meaning' }, words.audit.lead),
      section !== undefined &&
        h('p', {}, h('a', { href: hrefOf({ page: 'audit' }) }, words.audit.showAll)),
    ),
    audit === undefined
      ? h('p', { class: 'notice' }, words.audit.absent)
      : [
          // The cards count and link; what each record says is in its row below, once (Y4).
          statusCards(lookup, undefined, false),
          section === undefined && revisitSection(lookup, audit),
          section === undefined && reasonsSection(lookup, audit),
          sections.map((name) =>
            name === 'changes'
              ? changesSection(lookup, audit)
              : kindSection(lookup, audit, name, section === undefined),
          ),
        ],
  );
}
