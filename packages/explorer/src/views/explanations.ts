import type { ExplanationJson, ExplanationKind, SentenceJson } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { h, isSafeHref, type Child, type VElement } from '../vnode.ts';
import { badge, sectionView, sourceHref, withCode } from './common.ts';

/**
 * What a model wrote (ADR 0027). Every sentence carries the mark of an inference and the lines
 * it cites; an explanation says who wrote it and when, how many of its sentences the check
 * dropped, and whether it still stands for the index. It is never shown as a fact.
 */

/** The command that writes explanations, as a reader types it. */
const SUMMARIZE_COMMAND = 'atlas summarize --provider command --allow-network';

export interface Found {
  readonly explanation: ExplanationJson;
  /** True when it is not in the language of the page. */
  readonly otherLanguage: boolean;
}

/** The explanation of a kind and a subject, in the language of the page when there is one. */
export function explanationOf(
  lookup: Lookup,
  kind: ExplanationKind,
  subject = '',
): Found | undefined {
  const items = lookup.data.explanations?.items ?? [];
  const matching = items.filter((item) => item.kind === kind && item.subject === subject);
  const own = matching.find((item) => item.language === lookup.language);
  if (own) return { explanation: own, otherLanguage: false };
  const other = matching[0];
  return other && { explanation: other, otherLanguage: true };
}

/**
 * A line of the source said again in the language of the page (ADR 0120): what a directory is
 * for, or the title of a decision record. Only one in that language and not stale; undefined
 * otherwise, and the source is shown as it is.
 */
export function oneLineOf(
  lookup: Lookup,
  kind: 'role' | 'decision-title' | 'decision-line',
  subject: string,
): SentenceJson | undefined {
  const found = explanationOf(lookup, kind, subject);
  if (found === undefined || found.otherLanguage || found.explanation.stale !== undefined) {
    return undefined;
  }
  return found.explanation.sentences[0];
}

/** The explanations of one kind, in the language of the page where there is one. */
export function explanationsOfKind(lookup: Lookup, kind: ExplanationKind): Found[] {
  const subjects = new Set(
    (lookup.data.explanations?.items ?? [])
      .filter((item) => item.kind === kind)
      .map((item) => item.subject),
  );
  return [...subjects].sort().flatMap((subject) => explanationOf(lookup, kind, subject) ?? []);
}

/** A sentence a model wrote: the mark of an inference, its text and the lines it cites. */
export function sentenceBody(lookup: Lookup, sentence: SentenceJson): Child[] {
  const { words } = lookup;
  return [
    badge(words, 'inference'),
    ' ',
    h('span', { class: 'sentence__text' }, withCode(sentence.text)),
    ' ',
    h(
      'span',
      { class: 'evidence', 'data-citations': sentence.citations.length },
      h('span', { class: 'label' }, words.explained.cites),
      ' ',
      sentence.citations.map((citation) => {
        const lines =
          citation.lines.start === citation.lines.end
            ? String(citation.lines.start)
            : `${String(citation.lines.start)}-${String(citation.lines.end)}`;
        const text = `${citation.path}:${lines}`;
        const href = sourceHref(lookup, { sourceId: citation.sourceId, path: citation.path });
        const attrs = {
          class: 'locator',
          'data-citation': citation.evidenceId,
          title:
            citation.quote === undefined
              ? `${citation.sourceId} ${text}`
              : `${citation.sourceId} ${text}: ${citation.quote}`,
        };
        return [
          href !== undefined && isSafeHref(href)
            ? h('a', { ...attrs, href }, text)
            : h('span', attrs, text),
          ' ',
        ];
      }),
    ),
  ];
}

/** The paths of the sources a stale explanation was written from that changed. */
export function changedPaths(explanation: ExplanationJson): readonly string[] {
  return [...new Set((explanation.changedSources ?? []).map((source) => source.path))];
}

export function explanationView(lookup: Lookup, found: Found): VElement {
  const { explanation, otherLanguage } = found;
  const { words } = lookup;
  const dropped = explanation.dropped;
  return h(
    'div',
    {
      class: 'explanation',
      'data-explanation': `${explanation.kind}:${explanation.subject}`,
      'data-status': 'inference',
      'data-stale': explanation.stale,
      lang: explanation.language,
    },
    h(
      'p',
      { class: 'explanation__head' },
      h('span', { class: 'label' }, words.explained.generated),
      ' ',
      h('span', { class: 'chip', title: words.explained.markMeaning }, words.explained.mark),
      ' ',
      h(
        'span',
        { class: 'type' },
        words.explained.by(explanation.generatedBy.id, explanation.generatedAt),
      ),
    ),
    explanation.stale !== undefined &&
      h(
        'p',
        { class: 'notice', 'data-explanation-stale': explanation.stale },
        words.explained.stale[explanation.stale],
        changedPaths(explanation).length > 0 && [
          ' ',
          h(
            'span',
            { 'data-changed-sources': changedPaths(explanation).length },
            words.explained.changedSources(changedPaths(explanation)),
          ),
        ],
        explanation.stale === 'changed' && [' ', h('code', {}, SUMMARIZE_COMMAND)],
      ),
    otherLanguage && h('p', { class: 'notice' }, words.explained.otherLanguage),
    h(
      'ol',
      { class: 'sentences' },
      explanation.sentences.map((sentence, position) =>
        h(
          'li',
          { class: 'sentence', 'data-sentence': position, 'data-status': 'inference' },
          sentenceBody(lookup, sentence),
        ),
      ),
    ),
    dropped > 0 &&
      h(
        'p',
        { class: 'notice', 'data-dropped': dropped },
        words.explained.dropped(dropped, explanation.proposed),
      ),
  );
}

/** The explanation of a kind, or nothing, as part of a section. */
export function explained(lookup: Lookup, kind: ExplanationKind, subject = ''): Child {
  const found = explanationOf(lookup, kind, subject);
  return found && explanationView(lookup, found);
}

/** The explanations a reader starts from: when one could not be written, it says so where it is. */
const HEAD_KINDS: ReadonlySet<string> = new Set(['project', 'architecture']);
/** Why an explanation was left for the next run: a limit of the run. */
const LIMITS: ReadonlySet<string> = new Set(['max_tokens', 'max_requests', 'max_files']);

type GapJson = NonNullable<NonNullable<Lookup['data']['explanations']>['gaps']>[number];

/** What the last run could not explain, in the language of the page. */
function gapsOfPage(lookup: Lookup): GapJson[] {
  return (lookup.data.explanations?.gaps ?? []).filter((gap) => gap.language === lookup.language);
}

/** A list of what could not be explained, by kind and subject, with why (ADR 0029). */
function gapList(lookup: Lookup, gaps: readonly GapJson[]): VElement {
  const { words } = lookup;
  return h(
    'ul',
    {},
    gaps.map((gap) =>
      h(
        'li',
        { 'data-gap': `${gap.kind}:${gap.subject}`, 'data-reason': gap.reason },
        h('span', { class: 'chip' }, words.explained.kindName[gap.kind]),
        gap.subject !== '' && [' ', h('code', {}, gap.subject)],
        ' ',
        words.explained.gapReason[gap.reason],
        gap.detail !== undefined &&
          words.explained.withDetail(words.explained.gapDetail[gap.detail]),
      ),
    ),
  );
}

/**
 * Where the summary is: only that the summary or the architecture could not be written in the
 * last run (ADR 0036). Everything else that could not be explained is said near the end.
 */
export function explanationGapsView(lookup: Lookup): Child {
  const { words } = lookup;
  const gaps = gapsOfPage(lookup).filter((gap) => HEAD_KINDS.has(gap.kind));
  if (gaps.length === 0) return null;
  return h(
    'div',
    { class: 'explanation-gaps', 'data-explanation-gaps': gaps.length },
    h('h3', {}, words.explained.gapsTitle),
    h('p', { class: 'meaning' }, words.explained.gapsMeaning),
    gapList(lookup, gaps),
  );
}

/**
 * What the last run could not explain, besides the summary and the architecture (ADR 0036): one
 * line that says how many were left for the next run by its limits and how many failed, and the
 * list folded. Nothing when there is none.
 */
export function explanationGapsSection(lookup: Lookup): Child {
  const { words } = lookup;
  const gaps = gapsOfPage(lookup).filter((gap) => !HEAD_KINDS.has(gap.kind));
  if (gaps.length === 0) return null;
  const left = gaps.filter((gap) => LIMITS.has(gap.reason)).length;
  return sectionView(
    'explanation-gaps',
    words.explained.gapsTitle,
    h(
      'p',
      { class: 'notice', 'data-gaps-summary': gaps.length, 'data-left': left },
      words.explained.gapsSummary(left, gaps.length - left),
      ' ',
      h('code', {}, SUMMARIZE_COMMAND),
    ),
    h(
      'details',
      { class: 'explanation-gaps', 'data-explanation-gaps-list': gaps.length },
      h('summary', {}, words.explained.gapsDetails(gaps.length)),
      h('p', { class: 'meaning' }, words.explained.gapsMeaning),
      gapList(lookup, gaps),
    ),
  );
}

/** What the system is, as a model wrote it, or how to have it written. */
export function generatedSummarySection(lookup: Lookup): VElement {
  const { words } = lookup;
  const found = explanationOf(lookup, 'project');
  return sectionView(
    'generated-summary',
    words.explained.summaryTitle,
    h('p', { class: 'meaning' }, words.explained.summaryMeaning),
    found
      ? explanationView(lookup, found)
      : [
          h('p', { class: 'notice', 'data-no-summary': true }, words.explained.noSummary),
          h('pre', { class: 'command' }, SUMMARIZE_COMMAND),
        ],
    h('p', { class: 'notice' }, words.explained.marks),
    explanationGapsView(lookup),
  );
}

/** Explanations of components shown on the Overview, at most. */
const COMPONENTS_SHOWN = 6;

export function componentExplanationsSection(
  lookup: Lookup,
  hrefOfKey: (key: string) => string | undefined,
): VElement {
  const { words } = lookup;
  const found = explanationsOfKind(lookup, 'component');
  return sectionView(
    'component-explanations',
    words.explained.componentsTitle,
    h('p', { class: 'meaning' }, words.explained.componentsMeaning),
    found.length === 0 && h('p', { class: 'notice' }, words.explained.noComponents),
    found.slice(0, COMPONENTS_SHOWN).map((item) => {
      const href = hrefOfKey(item.explanation.subject);
      return h(
        'div',
        { class: 'component-explanation', 'data-component-key': item.explanation.subject },
        h('h3', {}, href ? h('a', { href }, item.explanation.subject) : item.explanation.subject),
        explanationView(lookup, item),
      );
    }),
    found.length > COMPONENTS_SHOWN &&
      h('p', { class: 'notice' }, words.explained.moreComponents(found.length - COMPONENTS_SHOWN)),
  );
}

/** Where to look, as a model wrote it, when it did. */
export function pointersSection(lookup: Lookup): Child {
  const found = explanationOf(lookup, 'pointers');
  const { words } = lookup;
  return (
    found &&
    sectionView(
      'pointers',
      words.explained.pointersTitle,
      h('p', { class: 'meaning' }, words.explained.pointersMeaning),
      explanationView(lookup, found),
    )
  );
}
