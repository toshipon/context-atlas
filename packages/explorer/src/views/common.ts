import type {
  AssertionRecord,
  ClaimRecord,
  ClaimStatus,
  EntityRecord,
  Gap,
  GapKind,
  Locator,
} from '../data.ts';
import type { Words } from '../i18n/index.ts';
import type { EvidenceRef, Lookup } from '../lookup.ts';
import { statementOf, type Connection } from '../model.ts';
import { placesOf } from '../places.ts';
import { hrefOf } from '../routes.ts';
import { isEnglishQuote } from '../i18n/sentences.ts';
import { h, isSafeHref, type Child, type VElement } from '../vnode.ts';
import { oneLineOf } from './explanations.ts';
import { statusGlyph } from './icons.ts';

/** Lists longer than this are cut, and say so. Search reaches the rest. */
export const MAX_LISTED = 200;
/** Locators shown at once for one statement. The rest are one step away. */
const EVIDENCE_SHOWN = 2;

/**
 * The mark of a status: its shape, then the status in words. The colour and the line of its
 * edge come from the style sheet, and neither is needed to tell one mark from another.
 */
export function badge(words: Words, status: ClaimStatus): VElement {
  return h(
    'span',
    { class: `badge badge--${status}`, 'data-badge': status, title: words.statusMeaning[status] },
    statusGlyph(status),
    words.status[status],
  );
}

const METER_WIDTH = 160;
const METER_HEIGHT = 6;

/** A share of a whole as a bar, in the colour of a status when it is the share of one. */
export function meter(share: number, status?: ClaimStatus): VElement {
  const filled = Math.round(Math.min(1, Math.max(0, share)) * METER_WIDTH * 10) / 10;
  return h(
    'svg',
    {
      class: 'meter',
      viewBox: `0 0 ${String(METER_WIDTH)} ${String(METER_HEIGHT)}`,
      width: METER_WIDTH,
      height: METER_HEIGHT,
      'aria-hidden': 'true',
      'data-share': share.toFixed(4),
      'data-status': status,
    },
    h('rect', { class: 'meter__track', width: METER_WIDTH, height: METER_HEIGHT, rx: 3 }),
    filled > 0 && h('rect', { class: 'meter__fill', width: filled, height: METER_HEIGHT, rx: 3 }),
  );
}

export function locatorText(locator: Locator): string {
  const { lines } = locator;
  if (!lines) return locator.path;
  const range =
    lines.start === lines.end ? String(lines.start) : `${String(lines.start)}-${String(lines.end)}`;
  return `${locator.path}:${range}`;
}

/** A relative link to the file, when the document says where the source is on this machine. */
export function sourceHref(lookup: Lookup, locator: Locator): string | undefined {
  const link = lookup.data.sourceLinks[locator.sourceId];
  if (!link || link.notFiles.some((prefix) => locator.path.startsWith(prefix))) return undefined;
  return `${link.base}${locator.path.split('/').map(encodeURIComponent).join('/')}`;
}

export function locatorView(lookup: Lookup, evidence: EvidenceRef): VElement {
  const text = locatorText(evidence.locator);
  const href = sourceHref(lookup, evidence.locator);
  const attrs = {
    class: 'locator',
    'data-locator': `${evidence.locator.sourceId} ${text}`,
    'data-evidence': evidence.id,
    title: lookup.words.evidence.locatorTitle(
      evidence.locator.sourceId,
      evidence.revision,
      evidence.summary,
    ),
  };
  const pointer =
    href !== undefined && isSafeHref(href)
      ? h('a', { ...attrs, href }, text)
      : h('span', attrs, text);
  const quoted = lookup.quoted(evidence.id);
  const { words } = lookup;
  // Lines in English on a Japanese page are said to be the original (ADR 0096).
  const english =
    (quoted?.outcome === 'fetched' || quoted?.outcome === 'stale') &&
    words.sourceText(quoted.untrustedText) !== quoted.untrustedText;
  return h(
    'span',
    { class: 'evidence-item' },
    pointer,
    evidence.availability !== 'available' &&
      h(
        'span',
        { class: `availability availability--${evidence.availability}` },
        words.availability[evidence.availability],
      ),
    evidence.unverifiable === true &&
      h(
        'span',
        { class: 'availability availability--insufficient', 'data-unverifiable': evidence.id },
        words.evidence.unverifiable,
      ),
    quoted !== undefined &&
      (quoted.outcome === 'fetched' || quoted.outcome === 'stale') &&
      h(
        'details',
        { class: 'quote' },
        h(
          'summary',
          {},
          quoted.outcome === 'stale' ? words.evidence.quotedChanged : words.evidence.quoted,
          english && ` ${words.englishQuote}`,
        ),
        h(
          'pre',
          { 'data-quoted': evidence.id, lang: english ? 'en' : undefined },
          quoted.untrustedText,
        ),
      ),
  );
}

function evidenceView(lookup: Lookup, record: AssertionRecord): VElement {
  const { evidence, insufficient } = statementOf(lookup, record);
  const { words } = lookup;
  if (evidence.length === 0) {
    return h(
      'span',
      { class: 'evidence evidence--none', 'data-no-evidence': true },
      record.status === 'unknown' ? words.evidence.noneUnknown : words.evidence.none,
    );
  }
  const rest = evidence.slice(EVIDENCE_SHOWN);
  return h(
    'span',
    { class: 'evidence' },
    evidence.slice(0, EVIDENCE_SHOWN).map((item) => locatorView(lookup, item)),
    rest.length > 0 &&
      h(
        'details',
        { class: 'more' },
        h('summary', {}, words.evidence.more(rest.length)),
        rest.map((item) => locatorView(lookup, item)),
      ),
    insufficient &&
      h(
        'span',
        { class: 'availability availability--insufficient', 'data-evidence-state': 'insufficient' },
        words.evidence.insufficient,
      ),
  );
}

/**
 * One record as a reader sees it: its status in words, what it says, and where the evidence is.
 * Everything a page states about the project goes through here.
 */
export function statementView(lookup: Lookup, record: AssertionRecord, ...body: Child[]): VElement {
  const { kind } = statementOf(lookup, record);
  return h(
    'div',
    {
      class: `statement statement--${kind}`,
      'data-record': record.id,
      'data-kind': kind,
      'data-status': record.status,
    },
    badge(lookup.words, record.status),
    h('div', { class: 'statement__body' }, body),
    evidenceView(lookup, record),
  );
}

/**
 * Where an entity is, when that says something its name does not: the directory of the
 * document that records it, such as the environment it belongs to.
 */
export function placeView(lookup: Lookup, entity: EntityRecord): Child {
  const places = placesOf(lookup);
  const place = places.of(entity.id);
  // The top folder is where everything is: it says nothing of where one is (ADR 0081).
  if (
    !place ||
    place.path === '.' ||
    entity.name === place.path ||
    entity.name.startsWith(`${place.path}/`)
  )
    return null;
  const label = places.label(place);
  return h(
    'span',
    { class: 'place', 'data-place': place.path, title: lookup.words.place.recordedIn(label) },
    label,
  );
}

/**
 * A link to an entity by its name, with a mark for how the entity stands. Given the lookup, a
 * link to an entity whose name others share also says where it is.
 */
export function entityRef(words: Words, entity: EntityRecord, lookup?: Lookup): VElement {
  const where =
    lookup !== undefined && placesOf(lookup).ambiguous(entity.name)
      ? placeView(lookup, entity)
      : null;
  return h(
    'a',
    {
      class: `ref ref--${entity.status}`,
      href: hrefOf({ page: 'entity', id: entity.id }),
      'data-ref': entity.id,
      'data-status': entity.status,
      title: words.entityTitle(entity.type, words.status[entity.status]),
    },
    // The top directory of a source is named "." in the records: said in words (ADR 0077).
    entity.name === '.' ? words.entity.topFolder : entity.name,
    where !== null && [' ', where],
  );
}

/**
 * What a record says, in the language of the page where an extractor wrote it in its own voice
 * (ADR 0037); what a source says is shown as it came.
 */
/**
 * Text with what is quoted in backticks shown as code: an identifier in a sentence, whether a
 * model or a source wrote it (ADR 0054), and what is marked strong shown so. A backquote without
 * its pair stays as it was written.
 */
export function withCode(text: string): Child[] {
  const parts = text.split('`');
  if (parts.length % 2 === 0) {
    const last = parts.pop() ?? '';
    parts[parts.length - 1] = `${parts[parts.length - 1] ?? ''}\`${last}`;
  }
  return parts.flatMap((part, position) =>
    position % 2 === 1 ? [h('code', {}, part)] : withStrong(part),
  );
}

/**
 * Text with what is marked by a pair of double asterisks shown as strong, as Markdown draws it
 * (ADR 0087): a page shows `**set**` as a word, not as its marks. Marks without their pair stay
 * as they were written.
 */
function withStrong(text: string): Child[] {
  const parts = text.split('**');
  if (parts.length < 3) return [text];
  if (parts.length % 2 === 0) {
    const last = parts.pop() ?? '';
    parts[parts.length - 1] = `${parts[parts.length - 1] ?? ''}**${last}`;
  }
  return parts.map((part, position) => (position % 2 === 1 ? h('strong', {}, part) : part));
}

export function shownSentence(
  lookup: Lookup,
  record: EntityRecord | ClaimRecord,
  text: string,
): string {
  if (record.assertedBy.kind !== 'extractor') return lookup.words.sourceText(text);
  const about = 'subjectIds' in record ? lookup.entity(record.subjectIds[0] ?? '') : record;
  const type = about?.type ?? '';
  const said = lookup.words.recordSentence(
    {
      record: 'subjectIds' in record ? 'claim' : 'entity',
      id: record.id,
      type,
      coreType: lookup.coreTypeOf(type),
    },
    text,
  );
  // A sentence no pattern says is the extractor's quote of a source: shown as it came.
  return said === text ? lookup.words.sourceText(text) : said;
}

/** An entity with its description, or with what is shown in place of it when one is given. */
/**
 * What a decision record decides, said first by the line `atlas summarize --kind decision-line`
 * wrote in the language of the page, as an inference, with the source folded under it (the
 * interviews of 2026-12-03); undefined when there is no such line, and the source is shown once.
 */
function decisionLine(
  lookup: Lookup,
  decisionId: string,
  source: Child,
  english: boolean,
): Child[] | undefined {
  const line = oneLineOf(lookup, 'decision-line', decisionId);
  const { words } = lookup;
  if (line === undefined) {
    // Without a summary, what the heading and the recorded state give, in the language of the
    // page, before the source in another (the eighth interviews).
    const decision = lookup.entity(decisionId);
    if (!english || decision === undefined) return undefined;
    const state = lookup
      .claimsAbout(decisionId)
      // The first word of the line of its state: "proposed. It is implemented, …" is proposed.
      .map((claim) => /^Recorded status: ([A-Za-z][\w-]*)/.exec(claim.statement)?.[1])
      .find((found) => found !== undefined);
    return [
      h('span', { class: 'decision-headline' }, words.wiki.decisionHeadline(decision.name, state)),
      ' ',
      // Open on a page in the language of the source: there it is what the reader reads.
      h(
        'details',
        { class: 'more', 'data-source-folded': 'true', open: lookup.language === 'en' },
        h('summary', {}, words.wiki.sourceFolded),
        source,
      ),
    ];
  }
  return [
    h(
      'span',
      { class: 'generated-line', 'data-generated': 'true' },
      statusGlyph('inference'),
      ' ',
      withCode(line.text),
      ' ',
      h('span', { class: 'generated-line__tag' }, words.wiki.generatedLine),
    ),
    ' ',
    h(
      'details',
      { class: 'more', 'data-source-folded': 'true' },
      h('summary', {}, words.wiki.sourceFolded),
      source,
    ),
  ];
}

/**
 * What a decision record decides, as its page says it under its name: the summary or, on a page
 * of another language than its source, its heading and state, the source folded; else the source.
 */
export function decisionSaid(lookup: Lookup, entity: EntityRecord): Child {
  const source = withCode(shownSentence(lookup, entity, entity.description));
  return decisionLine(lookup, entity.id, source, isEnglishQuote(entity.description)) ?? source;
}

export function entityLine(lookup: Lookup, entity: EntityRecord, description?: Child): VElement {
  const said =
    description === undefined && lookup.coreTypeOf(entity.type) === 'decision'
      ? decisionLine(
          lookup,
          entity.id,
          withCode(shownSentence(lookup, entity, entity.description)),
          isEnglishQuote(entity.description),
        )
      : undefined;
  if (said !== undefined) description = h('span', { class: 'description' }, said);
  return statementView(
    lookup,
    entity,
    entityRef(lookup.words, entity),
    placeView(lookup, entity),
    h('span', { class: 'type' }, lookup.words.typeName(entity.type)),
    entity.configPath !== undefined && h('code', { class: 'config-path' }, entity.configPath),
    description === undefined
      ? h(
          'span',
          { class: 'description' },
          withCode(shownSentence(lookup, entity, entity.description)),
        )
      : description,
  );
}

/**
 * A project, and when its README says nothing of what it is for, that it is not recorded, in
 * the language of the page: the description the command line wrote in its place is not shown.
 */
export function projectLine(lookup: Lookup, project: EntityRecord): VElement {
  const unknown = lookup.claimsAbout(project.id).some((claim) => claim.status === 'unknown');
  return unknown
    ? entityLine(
        lookup,
        project,
        h(
          'span',
          { class: 'notice', 'data-not-recorded': 'purpose' },
          lookup.words.overview.purposeNotRecorded,
        ),
      )
    : entityLine(lookup, project);
}

export function claimLine(lookup: Lookup, claim: ClaimRecord, aboutId?: string): VElement {
  const others = claim.subjectIds
    .filter((id) => id !== aboutId)
    .flatMap((id) => lookup.entity(id) ?? []);
  const source = withCode(shownSentence(lookup, claim, claim.statement));
  // A setting's decision, "<record> decided: <what>", said by the record's line when there is one.
  const decision = lookup
    .entitiesOfCoreType('decision')
    .find((entity) => claim.statement.startsWith(`${entity.name} decided: `));
  const line =
    decision === undefined
      ? undefined
      : decisionLine(
          lookup,
          decision.id,
          source,
          isEnglishQuote(claim.statement.slice(`${decision.name} decided: `.length)),
        );
  return statementView(
    lookup,
    claim,
    h(
      'span',
      { class: 'claim-text' },
      line === undefined || decision === undefined
        ? source
        : [lookup.words.wiki.decidedBy(decision.name), ...line],
    ),
    others.length > 0 &&
      h(
        'span',
        { class: 'about' },
        lookup.words.about,
        others.map((entity) => [entityRef(lookup.words, entity, lookup), ' ']),
      ),
  );
}

/** An edge, read from the side of one of its ends. */
export function connectionLine(lookup: Lookup, connection: Connection): VElement {
  const { edge, other, direction } = connection;
  return statementView(
    lookup,
    edge,
    h(
      'span',
      { class: 'edge-type' },
      direction === 'out'
        ? `${lookup.words.relationship(edge.type)} →`
        : `← ${lookup.words.relationship(edge.type)}`,
    ),
    entityRef(lookup.words, other, lookup),
    h('span', { class: 'type' }, lookup.words.typeName(other.type)),
  );
}

/** A list that is cut at `MAX_LISTED` and says how much it left out. */
export function boundedList<T>(
  words: Words,
  items: readonly T[],
  render: (item: T) => Child,
  limit: number = MAX_LISTED,
): VElement {
  return h(
    'ul',
    { class: 'list' },
    items.slice(0, limit).map((item) => h('li', {}, render(item))),
    items.length > limit &&
      h(
        'li',
        { class: 'notice', 'data-truncated': String(items.length - limit) },
        words.moreNotShown(items.length - limit),
      ),
  );
}

/** Items on one page of a list that is shown a page at a time. */
export const PAGE_SIZE = 50;

/**
 * One page of a long list: where it is in the list, the items, and the way to the pages before
 * and after it. `at` is the address of the page that starts at an item.
 */
export function pagedList<T>(
  words: Words,
  items: readonly T[],
  render: (item: T) => Child,
  from: number,
  at: (from: number) => string,
  size: number = PAGE_SIZE,
): VElement {
  const last = Math.max(0, items.length - 1);
  const start = Math.min(
    Math.max(0, Math.floor(from / size) * size),
    Math.floor(last / size) * size,
  );
  const end = Math.min(items.length, start + size);
  return h(
    'div',
    { class: 'paged', 'data-from': start, 'data-total': items.length },
    items.length > size &&
      h('p', { class: 'notice' }, words.paging.range(start + 1, end, items.length)),
    h(
      'ul',
      { class: 'list' },
      items.slice(start, end).map((item) => h('li', {}, render(item))),
    ),
    items.length > size &&
      h(
        'nav',
        { class: 'pager', 'aria-label': words.paging.label },
        start > 0 &&
          h(
            'a',
            { href: at(start - size), 'data-page-to': start - size },
            words.paging.previous(size),
          ),
        end < items.length &&
          h(
            'a',
            { href: at(end), 'data-page-to': end },
            words.paging.next(Math.min(size, items.length - end)),
          ),
      ),
  );
}

/**
 * A part of a page that is drawn only when the reader opens it, so that a page of a large
 * project holds what is in view and not everything it could show. The client draws it with
 * `lazyView` (`views/lists.ts`), from its kind and its key.
 */
export function lazyDetails(words: Words, kind: string, key: string, summary: Child): VElement {
  return h(
    'details',
    { class: 'lazy', 'data-lazy': kind, 'data-key': key },
    h('summary', {}, summary),
    h('p', { class: 'notice', 'data-lazy-pending': true }, words.paging.pending),
  );
}

/** A section of a page. Its heading takes the keyboard when the section is jumped to. */
export function sectionView(name: string, title: string, ...children: Child[]): VElement {
  return h(
    'section',
    { class: `section section--${name}`, 'data-section': name },
    h('h2', { tabindex: -1 }, title),
    children,
  );
}

/** The section a page opens with, when the page is not about one record: it names the page. */
export function headView(name: string, title: string, ...children: Child[]): VElement {
  return h(
    'section',
    { class: `section section--head section--${name}`, 'data-section': name },
    h('h1', { tabindex: -1 }, title),
    children,
  );
}

export const GAP_ORDER: readonly GapKind[] = [
  'conflict',
  'unknown',
  'insufficient_evidence',
  'stale_evidence',
  'inaccessible_evidence',
];

/** One gap: the record it is about, or the evidence that cannot be relied on and who cites it. */
export function gapView(lookup: Lookup, gap: Gap): VElement {
  const attrs = {
    class: `gap gap--${gap.kind}`,
    'data-gap': gap.kind,
    'data-gap-record': gap.recordId,
  };
  const entity = lookup.entity(gap.recordId);
  if (entity) return h('div', attrs, entityLine(lookup, entity));
  const claim = lookup.claim(gap.recordId);
  if (claim) return h('div', attrs, claimLine(lookup, claim));
  const edge = lookup.relationship(gap.recordId);
  const from = edge && lookup.entity(edge.from);
  if (edge && from) {
    const other = lookup.entity(edge.to);
    return h(
      'div',
      attrs,
      other
        ? statementView(
            lookup,
            edge,
            entityRef(lookup.words, from, lookup),
            h('span', { class: 'edge-type' }, `${lookup.words.relationship(edge.type)} →`),
            entityRef(lookup.words, other, lookup),
          )
        : statementView(
            lookup,
            edge,
            entityRef(lookup.words, from),
            h('span', { class: 'edge-type' }, lookup.words.relationship(edge.type)),
          ),
    );
  }
  const evidence = lookup.evidence(gap.recordId);
  if (evidence) {
    const citing = lookup.citing(evidence.id);
    return h(
      'div',
      attrs,
      locatorView(lookup, evidence),
      h('span', { class: 'cited-by' }, lookup.words.citedBy(citing.length)),
      boundedList(lookup.words, citing, (record) => recordLine(lookup, record), 5),
    );
  }
  return h('div', attrs, h('code', {}, gap.recordId));
}

/**
 * That a reason may be out of date, when the value next to it changed while it did not (ADR
 * 0176): "(may be out of date: the value changed 30 → 60)"; nothing for any other record.
 */
export function staleNote(lookup: Lookup, recordId: string): Child {
  const stale = lookup.data.audit?.lastRun?.staleReasons?.find(
    (reason) => reason.claimId === recordId,
  );
  return (
    stale !== undefined &&
    h(
      'span',
      { class: 'notice', 'data-stale': recordId },
      lookup.words.entity.staleReason(stale.from, stale.to),
    )
  );
}

export function recordLine(lookup: Lookup, record: AssertionRecord): VElement {
  if ('statement' in record) return claimLine(lookup, record);
  if ('from' in record) {
    const from = lookup.entity(record.from);
    const to = lookup.entity(record.to);
    return statementView(
      lookup,
      record,
      from && entityRef(lookup.words, from, lookup),
      h('span', { class: 'edge-type' }, `${lookup.words.relationship(record.type)} →`),
      to && entityRef(lookup.words, to, lookup),
    );
  }
  return entityLine(lookup, record);
}

/** Gaps grouped by kind, each kind with what it means. */
export function gapsView(lookup: Lookup, gaps: readonly Gap[]): Child {
  return GAP_ORDER.map((kind) => {
    const ofKind = gaps.filter((gap) => gap.kind === kind);
    if (ofKind.length === 0) return null;
    return h(
      'div',
      { class: 'gap-group', 'data-gap-kind': kind },
      h('h3', {}, lookup.words.gapHeading(ofKind.length, lookup.words.gap[kind])),
      h('p', { class: 'meaning' }, lookup.words.gapMeaning[kind]),
      boundedList(lookup.words, ofKind, (gap) => gapView(lookup, gap)),
    );
  });
}
