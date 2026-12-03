import { statusCards } from './audit.ts';
import type {
  CitationJson,
  ClaimRecord,
  EntityRecord,
  ExplanationJson,
  SentenceJson,
  WikiArchitectureJson,
  WikiEnvironmentsJson,
  WikiFlowJson,
  WikiJson,
  WikiPageJson,
} from '../data.ts';
import { CLAIM_STATUSES } from '../data.ts';
import type { Lookup } from '../lookup.ts';
import { placesOf } from '../places.ts';
import { hrefOf } from '../routes.ts';
import { h, isSafeHref, type Child, type VElement } from '../vnode.ts';
import { largestEnvironment } from './architecture.ts';
import { apartView, unreadValueFilesView } from './compare.ts';
import { entityRef, shownSentence, sourceHref, staleNote, withCode } from './common.ts';
import { recordSentenceInJapanese } from '../i18n/sentences.ts';
import { changedPaths, explanationOf, oneLineOf } from './explanations.ts';
import { icon, statusGlyph } from './icons.ts';
import { projectName } from './projects.ts';
import { serviceDecisions } from './why.ts';
import {
  architectureDiagram,
  contextDiagram,
  arrowWords,
  letThrough,
  ruleName,
  boxName,
  layerName,
  letsIn,
  shownDetail,
  sequenceDiagram,
  stepsDiagram,
} from './wikidiagram.ts';

/**
 * The wiki (ADR 0039): numbered pages that read top to bottom, as a newcomer reads about a
 * system. A page opens with its title and the files it cites, then prose under headings, then
 * what the records give of its subject (a diagram, the steps of a flow, the parts of a layer, the
 * entries of a feature), each sentence with the number of what it cites, and the pages to read
 * next. What a model wrote is said once, at the top of the page, to be generated and cited; each
 * of its sentences says so again when pointed at. No page shows the cards of records: those are
 * in the explorer.
 */

/** The wiki of the data document, when it has pages. */
export function wikiOf(lookup: Lookup): WikiJson | undefined {
  const wiki = lookup.data.wiki;
  return wiki !== undefined && wiki.pages.length > 0 ? wiki : undefined;
}

export function wikiPage(lookup: Lookup, id: string): WikiPageJson | undefined {
  return wikiOf(lookup)?.pages.find((page) => page.id === id);
}

/** The title of a page: the name of its record, or the name of its kind. */
export function pageTitle(lookup: Lookup, page: WikiPageJson): string {
  return page.title ?? lookup.words.wiki.kind[page.kind];
}

const pageHref = (id: string): string => hrefOf({ page: 'wiki', id });

/** A link to a page of the wiki, with its number. */
function pageLink(lookup: Lookup, page: WikiPageJson): VElement {
  return h(
    'a',
    { href: pageHref(page.id), 'data-wiki-link': page.id },
    h('span', { class: 'wiki-number' }, page.number),
    ' ',
    pageTitle(lookup, page),
  );
}

/** What a page cites, numbered in the order it first cites it. */
interface Cites {
  readonly list: {
    readonly n: number;
    readonly sourceId: string;
    readonly path: string;
    readonly start?: number;
    readonly end?: number;
    readonly quote?: string;
  }[];
  add(citation: {
    sourceId: string;
    path: string;
    start?: number;
    end?: number;
    quote?: string;
  }): number;
}

function newCites(): Cites {
  const list: Cites['list'] = [];
  return {
    list,
    add(citation) {
      const known = list.find(
        (item) =>
          item.sourceId === citation.sourceId &&
          item.path === citation.path &&
          item.start === citation.start &&
          item.end === citation.end,
      );
      if (known !== undefined) return known.n;
      const n = list.length + 1;
      list.push({ n, ...citation });
      return n;
    },
  };
}

const linesText = (start?: number, end?: number): string =>
  start === undefined
    ? ''
    : start === end || end === undefined
      ? String(start)
      : `${String(start)}-${String(end)}`;

/** The mark of what a sentence cites: its number, which opens the file. */
function citeMark(lookup: Lookup, cites: Cites, citation: Parameters<Cites['add']>[0]): VElement {
  const n = cites.add(citation);
  const at = linesText(citation.start, citation.end);
  const title = `${citation.path}${at === '' ? '' : `:${at}`}${citation.quote === undefined ? '' : ` — ${citation.quote}`}`;
  const href = sourceHref(lookup, { sourceId: citation.sourceId, path: citation.path });
  const attrs = { class: 'wiki-cite__mark', title, 'data-cite': n };
  return h(
    'sup',
    { class: 'wiki-cite' },
    href !== undefined && isSafeHref(href)
      ? h('a', { ...attrs, href }, `[${String(n)}]`)
      : h('span', attrs, `[${String(n)}]`),
  );
}

/** The marks of the evidence of records. */
function evidenceMarks(lookup: Lookup, cites: Cites, evidenceIds: readonly string[]): Child[] {
  return evidenceIds.slice(0, 3).flatMap((id) => {
    const record = lookup.evidenceRecord(id);
    if (record === undefined) return [];
    return [
      citeMark(lookup, cites, {
        sourceId: record.locator.sourceId,
        path: record.locator.path,
        ...(record.locator.lines && {
          start: record.locator.lines.start,
          end: record.locator.lines.end,
        }),
      }),
    ];
  });
}

/** A sentence a model wrote: its words and the numbers of what it cites; its mark on pointing. */
function sentenceView(lookup: Lookup, cites: Cites, sentence: SentenceJson): VElement {
  return h(
    'span',
    {
      class: 'wiki-sentence',
      'data-status': 'inference',
      title: lookup.words.wiki.sentenceTitle,
    },
    withCode(sentence.text),
    sentence.citations.map((citation: CitationJson) =>
      citeMark(lookup, cites, {
        sourceId: citation.sourceId,
        path: citation.path,
        start: citation.lines.start,
        end: citation.lines.end,
        ...(citation.quote !== undefined && { quote: citation.quote }),
      }),
    ),
    ' ',
  );
}

/** The sections a model wrote of a page, each its heading and its paragraphs, in their order. */
function generatedSections(lookup: Lookup, cites: Cites, explanation: ExplanationJson): VElement[] {
  const sections: { heading: string; paragraphs: Map<number, SentenceJson[]> }[] = [];
  for (const sentence of explanation.sentences) {
    const heading = sentence.heading ?? '';
    let section = sections.find((candidate) => candidate.heading === heading);
    if (section === undefined) {
      section = { heading, paragraphs: new Map() };
      sections.push(section);
    }
    const paragraph = sentence.paragraph ?? 1;
    section.paragraphs.set(paragraph, [...(section.paragraphs.get(paragraph) ?? []), sentence]);
  }
  return sections.map((section, n) =>
    h(
      'section',
      { class: 'wiki-section', 'data-generated': 'true', 'data-section': `generated-${String(n)}` },
      section.heading !== '' && h('h2', {}, section.heading),
      generatedTag(lookup),
      [...section.paragraphs.values()].map((sentences) =>
        h(
          'p',
          { class: 'wiki-paragraph' },
          sentences.map((sentence) => sentenceView(lookup, cites, sentence)),
        ),
      ),
    ),
  );
}

/** The one note of a page with generated text: that it is generated and cited, and its state. */
function generatedNote(lookup: Lookup, explanation: ExplanationJson): VElement {
  const { words } = lookup;
  // Said only when lines the page cites changed; a document written before changedSources says
  // it as it did (the eighth interviews).
  const stale =
    explanation.stale !== undefined &&
    (explanation.changedSources === undefined || explanation.changedSources.length > 0);
  return h(
    'details',
    {
      class: 'wiki-note',
      'data-generated-note': 'true',
      'data-stale': explanation.stale,
    },
    h(
      'summary',
      {},
      statusGlyph('inference'),
      words.wiki.generatedNote,
      stale && [
        ' ',
        h(
          'strong',
          { 'data-changed-sources': explanation.changedSources?.length ?? 0 },
          words.wiki.staleNote(changedPaths(explanation)),
        ),
      ],
    ),
    h('p', {}, words.explained.markMeaning),
    h('p', {}, words.explained.by(explanation.generatedBy.id, explanation.generatedAt)),
    explanation.dropped > 0 &&
      h('p', {}, words.explained.dropped(explanation.dropped, explanation.proposed)),
    stale &&
      h(
        'p',
        { 'data-explanation-stale': explanation.stale },
        words.explained.stale[explanation.stale],
      ),
  );
}

/** A section the records give, with its heading. */
function recordSection(name: string, title: string, ...children: Child[]): VElement {
  return h(
    'section',
    { class: 'wiki-section', 'data-section': name },
    h('h2', {}, title),
    children,
  );
}

const paragraph = (...children: Child[]): VElement => h('p', { class: 'wiki-paragraph' }, children);

/** The tag at the top of what a model wrote: the shape of an inference and what it is (ADR 0054). */
function generatedTag(lookup: Lookup): VElement {
  return h(
    'div',
    { class: 'generated-tag', 'data-status': 'inference' },
    statusGlyph('inference'),
    lookup.words.wiki.generatedTag,
  );
}

/** A section a model wrote, under a heading of the page: framed as generated (ADR 0053). */
function generatedSection(
  lookup: Lookup,
  name: string,
  title: string,
  ...children: Child[]
): VElement {
  return h(
    'section',
    { class: 'wiki-section', 'data-section': name, 'data-generated': 'true' },
    h('h2', {}, title),
    generatedTag(lookup),
    children,
  );
}

/** How many names a row of the legend gives: the rest are a page away. */
const LEGEND_NAMES = 12;
/** How many parts it names, two of each layer at most. */
const LEGEND_PARTS = 8;

/**
 * What a claim of what a directory is for says: the line a model said again in the language of
 * the page, marked as generated, with the source on hover; else the source as it is (ADR 0120).
 */
function roleSaid(lookup: Lookup, claim: ClaimRecord): Child[] {
  const subject = claim.subjectIds[0];
  const said = subject === undefined ? undefined : oneLineOf(lookup, 'role', subject);
  if (said === undefined) return [withCode(shownSentence(lookup, claim, claim.statement))];
  return [
    h(
      'span',
      { class: 'generated-line', 'data-generated': 'true', title: claim.statement },
      statusGlyph('inference'),
      ' ',
      withCode(said.text),
      ' ',
      h('span', { class: 'generated-line__tag' }, lookup.words.wiki.generatedLine),
    ),
  ];
}

/** Past how many packages the list of the parts is folded by layer. */
const PARTS_UNFOLDED = 12;

/**
 * The parts of a drawing of the code, every package one line each with what its directory says
 * it is for, or where that would be written (ADR 0115); folded by layer when there are many.
 */
function codeParts(lookup: Lookup, architecture: WikiArchitectureJson): VElement {
  const { words } = lookup;
  const line = (name: string, role: string | undefined): VElement => {
    const claim = role === undefined ? undefined : lookup.claim(role);
    return h(
      'li',
      {},
      h('strong', {}, name),
      words.wiki.dash,
      claim === undefined
        ? h('span', { class: 'atlas-legend__unknown' }, words.wiki.legendNoRole)
        : roleSaid(lookup, claim),
    );
  };
  const layers = architecture.layers
    .filter((layer) => layer.role !== 'users' && layer.role !== 'external')
    .map((layer) => ({
      layer,
      lines: architecture.boxes
        .filter((box) => box.layer === layer.id)
        .flatMap((box) => {
          const directories = box.records.flatMap((id) => {
            const found = lookup.entity(id);
            return found?.type === 'code:directory' ? [found] : [];
          });
          return directories.length === 0
            ? [line(boxName(lookup, box), box.role)]
            : directories.map((directory) => line(directory.name, `claim:${directory.id}/role`));
        }),
    }))
    .filter((one) => one.lines.length > 0);
  const total = layers.reduce((sum, one) => sum + one.lines.length, 0);
  return h(
    'div',
    { class: 'atlas-legend__parts', 'data-parts': 'true' },
    total <= PARTS_UNFOLDED
      ? h(
          'ul',
          {},
          layers.flatMap((one) => one.lines),
        )
      : layers.map((one) =>
          h(
            'details',
            {},
            h(
              'summary',
              {},
              words.wiki.legendLayer(layerName(lookup, one.layer), one.lines.length),
            ),
            h('ul', {}, one.lines),
          ),
        ),
  );
}

/**
 * The legend of the map, at the top of the overview (ADR 0054): what the service is in one line,
 * how much the wiki holds, counted from its records, and the key to the marks and to the band of
 * generated text. The marks are drawn as in the foot of every other page, without the badge of a
 * record: nothing in the band is a statement.
 */
function legendBand(lookup: Lookup, wiki: WikiJson): VElement {
  const { words } = lookup;
  const summary = explanationOf(lookup, 'project')?.explanation.sentences[0];
  const project = lookup.data.index.entities.find((candidate) => candidate.type === 'project');
  const heading =
    project === undefined && lookup.data.projects === undefined ? undefined : projectName(lookup);
  const outside = (wiki.context ?? wiki.architecture).boxes.filter((box) =>
    (wiki.context ?? wiki.architecture).layers.some(
      (layer) => layer.id === box.layer && layer.role === 'external',
    ),
  );
  const parts = wiki.architecture.boxes.filter((box) =>
    wiki.architecture.layers.some(
      (layer) => layer.id === box.layer && layer.role !== 'external' && layer.role !== 'users',
    ),
  );
  const files = new Set(lookup.data.index.evidence.map((evidence) => evidence.locator.path));
  const named = (box: WikiArchitectureJson['boxes'][number]): string =>
    box.detail !== undefined && box.detail !== ''
      ? `${boxName(lookup, box)}${words.wiki.inParentheses(shownDetail(lookup, box) ?? '')}`
      : boxName(lookup, box);
  // A part is named by its name alone: what it is made of is on the page of the architecture.
  // A box named by its kind whose parts are all one product is named by that product (Redis).
  const short = (box: WikiArchitectureJson['boxes'][number]): string => {
    const products = [
      ...new Set((box.detail ?? '').split(/[,、]/).map((part) => part.trim())),
    ].filter((part) => part !== '');
    return box.kind !== undefined && products.length === 1 && products[0] !== undefined
      ? products[0]
      : boxName(lookup, { ...box, members: 1 });
  };
  const architecturePage = wiki.pages.find((candidate) => candidate.kind === 'architecture');
  const ofUsers = wiki.pages.filter(
    (page) => page.kind === 'feature' && page.audience !== 'operator',
  ).length;
  const ofOperators = wiki.pages.filter(
    (page) => page.kind === 'feature' && page.audience === 'operator',
  ).length;
  const users = (wiki.context ?? wiki.architecture).boxes.filter((box) =>
    (wiki.context ?? wiki.architecture).layers.some(
      (layer) => layer.id === box.layer && layer.role === 'users',
    ),
  );
  const features = wiki.pages
    .filter((page) => page.kind === 'feature' && page.audience !== 'operator')
    .slice(0, LEGEND_NAMES);
  // Two parts of each layer, from where a request enters to where data is kept.
  const mainParts = wiki.architecture.layers
    .flatMap((layer) => parts.filter((box) => box.layer === layer.id).slice(0, 2))
    .slice(0, LEGEND_PARTS);
  const partNames = [...new Set(mainParts.map(short))];
  // What each part of a drawing of the code is for, as the claim of its directory says (ADR 0081).
  const roles = mainParts.flatMap((box) => {
    const claim = box.role === undefined ? undefined : lookup.claim(box.role);
    return claim === undefined ? [] : [{ name: short(box), claim }];
  });
  const facts: [string, Child[]][] = [
    [words.wiki.legendUsers, joined(lookup, users.map(named))],
    [
      words.wiki.legendFeatures,
      joined(
        lookup,
        features.map((page) => h('a', { href: pageHref(page.id) }, pageTitle(lookup, page))),
      ),
    ],
    [
      words.wiki.legendParts,
      [
        wiki.architecture.source === 'code'
          ? codeParts(lookup, wiki.architecture)
          : roles.length > 0
            ? h(
                'ul',
                { class: 'atlas-legend__parts', 'data-parts': 'true' },
                partNames.map((name) => {
                  const role = roles.find((candidate) => candidate.name === name)?.claim;
                  return h(
                    'li',
                    {},
                    h('strong', {}, name),
                    role !== undefined && [words.wiki.dash, roleSaid(lookup, role)],
                  );
                }),
              )
            : joined(lookup, partNames),
        architecturePage !== undefined && [
          roles.length > 0 || wiki.architecture.source === 'code' ? '' : words.wiki.period,
          ' ',
          words.wiki.readMore,
          ' ',
          pageLink(lookup, architecturePage),
        ],
      ],
    ],
  ];
  const counts: [number, string][] = [
    [
      ofUsers,
      ofOperators > 0
        ? `${words.wiki.legendCounts.features}${words.wiki.legendCounts.ofOperators(ofOperators)}`
        : words.wiki.legendCounts.features,
    ],
    [wiki.flows.length, words.wiki.legendCounts.flows],
    [parts.reduce((sum, box) => sum + (box.members ?? 1), 0), words.wiki.legendCounts.parts],
    [outside.reduce((sum, box) => sum + (box.members ?? 1), 0), words.wiki.legendCounts.outside],
    [files.size, words.wiki.legendCounts.files],
  ];
  const line =
    summary !== undefined
      ? h(
          'p',
          { class: 'atlas-legend__line', 'data-generated': 'true' },
          statusGlyph('inference'),
          ' ',
          withCode(summary.text),
        )
      : project !== undefined &&
        project.description !== '' &&
        !ownVoice(lookup, project) &&
        h('p', { class: 'atlas-legend__line' }, withCode(project.description));
  return h(
    'section',
    { class: 'atlas-legend', 'data-legend': 'true', 'aria-label': words.wiki.legendTitle },
    h(
      'div',
      { class: 'atlas-legend__head' },
      icon('north'),
      h('span', { class: 'atlas-legend__title' }, words.wiki.legendTitle),
      // Headed by the name of the bar; the name the documents give stands under it when it
      // differs (the interviews of 2026-12-03).
      heading !== undefined && h('span', { class: 'atlas-legend__name' }, heading),
      project !== undefined &&
        project.name !== heading &&
        h('span', { class: 'atlas-legend__subname' }, project.name),
    ),
    line,
    h(
      'dl',
      { class: 'atlas-legend__facts' },
      facts
        .filter(([, items]) => items.length > 0)
        .map(([label, items]) => h('div', {}, h('dt', {}, label), h('dd', {}, items))),
    ),
    h(
      'dl',
      { class: 'atlas-legend__counts' },
      counts
        .filter(([count]) => count > 0)
        .map(([count, label]) => h('div', {}, h('dt', {}, label), h('dd', {}, String(count)))),
    ),
    h(
      'div',
      { class: 'atlas-legend__key' },
      h('span', { class: 'atlas-legend__key-label' }, words.wiki.legendKey),
      h(
        'ul',
        {},
        CLAIM_STATUSES.map((status) =>
          h(
            'li',
            { class: 'legend-mark', 'data-status': status, title: words.statusMeaning[status] },
            statusGlyph(status),
            words.status[status],
          ),
        ),
        h('li', { class: 'legend-mark legend-mark--generated' }, words.wiki.legendGenerated),
      ),
    ),
  );
}

/** A paragraph whose words are a model's, after the link it is about (ADR 0053). */
const generatedParagraph = (...children: Child[]): VElement =>
  h('p', { class: 'wiki-paragraph', 'data-generated': 'true' }, children);

/** Items joined as a sentence lists them. */
function joined(lookup: Lookup, items: readonly Child[]): Child[] {
  return items.map((item, n) => [n > 0 && lookup.words.wiki.comma, item]);
}

function entity(lookup: Lookup, id: string): EntityRecord | undefined {
  return lookup.entity(id);
}

/** The explanation of a page, in the language of the page when there is one. */
function pageExplanation(lookup: Lookup, page: WikiPageJson): ExplanationJson | undefined {
  const kind = page.kind === 'flow' || page.kind === 'feature' ? 'wiki-section' : 'wiki-page';
  const found = explanationOf(lookup, kind, page.id);
  return found?.explanation.sentences.length ? found.explanation : undefined;
}

/** The first sentence of what a model wrote of a feature, if it wrote one. */
function featureSummary(lookup: Lookup, feature: EntityRecord): SentenceJson | undefined {
  return (
    explanationOf(lookup, 'wiki-section', `feature:${feature.id}`)?.explanation.sentences[0] ??
    explanationOf(lookup, 'feature', feature.name)?.explanation.sentences[0]
  );
}

function figure(caption: Child, ...diagram: Child[]): VElement {
  return h(
    'figure',
    { class: 'wiki-figure' },
    h('div', { class: 'wiki-figure__drawing' }, diagram),
    h('figcaption', {}, caption),
  );
}

/** The drawing of the system and what it is drawn from. */
function architectureFigure(
  lookup: Lookup,
  cites: Cites,
  architecture: WikiArchitectureJson,
  compact: boolean,
  id = compact ? 'wiki-architecture-brief' : 'wiki-architecture',
): VElement | null {
  const { words } = lookup;
  // The parts of operations are never on the way of a request (ADR 0045); a drawing by resource
  // draws every resource (ADR 0077).
  const shown: WikiArchitectureJson =
    compact && architecture.level !== 'resources'
      ? {
          ...architecture,
          layers: architecture.layers.filter(
            (layer) => layer.role !== 'support' && layer.role !== 'other',
          ),
        }
      : architecture;
  const drawing = architectureDiagram(lookup, shown, {
    id,
    // A drawing by resource is small: its lines say what they are on the Overview too (ADR 0079).
    compact: compact && architecture.level !== 'resources',
    system: words.wiki.theSystem,
  });
  if (drawing === null) return null;
  const diagram =
    architecture.diagram === undefined ? undefined : entity(lookup, architecture.diagram);
  return figure(
    [
      architecture.source === 'document'
        ? [
            words.wiki.drawnByDocument,
            diagram !== undefined && evidenceMarks(lookup, cites, diagram.evidenceIds),
          ]
        : architecture.source === 'code'
          ? words.wiki.drawnFromCode
          : words.wiki.drawnFromRecords,
      architecture.level === 'resources' && [' ', words.wiki.drawnByResource],
      architecture.arrows.some((arrow) => (arrow.relations ?? []).length > 0) && [
        ' ',
        words.wiki.relationsAreRecords,
      ],
      id === 'wiki-architecture' &&
        architecture.level !== 'resources' && [
          ' ',
          architecture.source === 'code'
            ? words.wiki.codeContainersCaption
            : words.wiki.containersCaption,
        ],
    ],
    drawing,
  );
}

/** The environments and the modules they call, each line a record of a call (ADR 0091). */
function modulesFigure(lookup: Lookup, wiki: WikiJson, where: string): VElement | null {
  const drawing = wiki.environments?.drawing;
  if (drawing === undefined) return null;
  const svg = architectureDiagram(lookup, drawing, {
    id: `wiki-environments-${where}`,
    diagram: 'modules',
    // The lines of an environment fork at one point whatever the order: the table says the calls.
    ordered: true,
    label: lookup.words.wiki.modulesLabel(
      drawing.boxes.filter((box) => box.layer === 'environments').length,
      drawing.boxes.filter((box) => box.layer === 'modules').length,
      drawing.arrows.length,
    ),
  });
  if (svg === null) return null;
  // The same calls as a table, where a line of the drawing is hard to follow.
  const environments = drawing.boxes.filter((box) => box.layer === 'environments');
  const modules = drawing.boxes.filter((box) => box.layer === 'modules');
  const calls = new Set(drawing.arrows.map((arrow) => `${arrow.from}\n${arrow.to}`));
  return h(
    'div',
    { id: `wiki-environments-${where}`, 'data-modules-drawing': where },
    figure(lookup.words.wiki.modulesCaption, svg),
    h(
      'table',
      { class: 'wiki-table', 'data-modules-table': where },
      h(
        'thead',
        {},
        h(
          'tr',
          {},
          h('th', {}, lookup.words.wiki.modulesColumn),
          environments.map((box) => h('th', {}, box.label)),
        ),
      ),
      h(
        'tbody',
        {},
        modules.map((module) =>
          h(
            'tr',
            { 'data-module': module.label },
            h('th', {}, module.label),
            environments.map((box) =>
              h(
                'td',
                { 'data-calls': calls.has(`${box.id}\n${module.id}`) ? 'true' : 'false' },
                calls.has(`${box.id}\n${module.id}`) ? '✓' : '',
              ),
            ),
          ),
        ),
      ),
    ),
  );
}

/**
 * The settings whose values differ between the environments of each family, as the command line
 * plans them (ADR 0091): the claims of each cell, and whether a record says why, by status.
 */
function differencesTables(lookup: Lookup, environments: WikiEnvironmentsJson): Child[] {
  const { words } = lookup;
  const placesOfFamily = (family: WikiEnvironmentsJson['families'][number]) =>
    family.environments.map((environment) => ({
      id: `${environment.sourceId}\n${environment.path}`,
      sourceId: environment.sourceId,
      path: environment.path,
    }));
  return environments.families.map((family) =>
    recordSection(
      'differences',
      words.wiki.differencesTitle(family.path),
      unreadValueFilesView(lookup, placesOfFamily(family)),
      family.rows.length === 0
        ? paragraph(words.wiki.differencesNone)
        : h(
            'table',
            { class: 'wiki-table', 'data-wiki-differences': family.path },
            h(
              'thead',
              {},
              h(
                'tr',
                {},
                h('th', {}, words.wiki.differencesSetting),
                family.environments.map((environment) => h('th', {}, environment.name)),
                h('th', {}, words.wiki.differencesWhy),
              ),
            ),
            h(
              'tbody',
              {},
              family.rows.map((row) => {
                const statuses = [...new Set(row.reasons.map((reason) => reason.status))];
                return h(
                  'tr',
                  { 'data-setting': row.entity },
                  h('th', {}, h('code', {}, row.label)),
                  row.cells.map((cell) => {
                    const said = cell.claims.flatMap((id) => lookup.claim(id)?.statement ?? []);
                    return h(
                      'td',
                      { 'data-state': cell.state },
                      cell.state === 'absent' || cell.state === 'unset'
                        ? words.wiki.cellState[cell.state]
                        : [
                            (cell.state === 'default' || cell.state === 'unknown') &&
                              words.wiki.cellState[cell.state],
                            said.map((statement, i) => [i > 0 && h('br', {}), statement]),
                          ],
                    );
                  }),
                  h(
                    'td',
                    { 'data-reasons': statuses.join(' ') },
                    statuses.length === 0
                      ? words.wiki.whyNone
                      : words.wiki.whySome(
                          statuses
                            .map(
                              (status) =>
                                `${words.status[status]} ${String(
                                  row.reasons
                                    .filter((reason) => reason.status === status)
                                    .reduce((sum, reason) => sum + reason.records.length, 0),
                                )}`,
                            )
                            .join(words.wiki.comma),
                        ),
                    row.reasons.flatMap((reason) =>
                      reason.records.map((id) => staleNote(lookup, id)),
                    ),
                  ),
                );
              }),
            ),
          ),
      paragraph(
        h(
          'a',
          { href: hrefOf({ page: 'environments', family: family.path }) },
          words.wiki.compareFamily,
        ),
      ),
    ),
  );
}

/** The system among those who use it and the systems outside (C4 level 1, ADR 0045). */
function contextFigure(lookup: Lookup, context: WikiArchitectureJson): VElement | null {
  const drawing = contextDiagram(lookup, context, {
    id: 'wiki-context',
    system: lookup.words.wiki.theSystem,
  });
  return drawing === null ? null : figure(lookup.words.wiki.contextCaption, drawing);
}

/** The parts of operations, by their layer, apart from the way of a request (ADR 0045). */
function operationsList(lookup: Lookup, cites: Cites, operations: WikiArchitectureJson): Child {
  return [
    paragraph(lookup.words.wiki.operationsLead),
    h(
      'ul',
      { class: 'wiki-operations' },
      operations.layers.map((layer) =>
        h(
          'li',
          { 'data-operations': layer.role },
          h('strong', {}, layerName(lookup, layer)),
          lookup.words.wiki.colon,
          joined(
            lookup,
            operations.boxes
              .filter((box) => box.layer === layer.id)
              .map((box) => [boxName(lookup, box), evidenceMarks(lookup, cites, box.evidence)]),
          ),
        ),
      ),
    ),
  ];
}

type Box = WikiArchitectureJson['boxes'][number];
type Arrow = WikiArchitectureJson['arrows'][number];

/**
 * What a box says under its label, when a sentence can hold it (ADR 0041): a short name of what
 * it runs on (Front Door, PostgreSQL), never a list or the lines of a note.
 */
function shortDetail(box: Box): string | undefined {
  const detail = box.detail?.trim();
  // A note that begins as a list (・DDoS 対策 ・…) names no part; else its first item may.
  if (detail === undefined || (box.members ?? 1) > 1 || /^[・•\-*]/.test(detail)) return undefined;
  const first = detail.split(/\s*[・•,、;；/]\s*|…/)[0]?.trim() ?? '';
  return first !== '' && first.length <= 24 && !DETAIL.test(first) ? first : undefined;
}

/** A host, an address or a link: a detail of the page of the architecture, not of a sentence of the overview. */
const DETAIL =
  /\b(?:\d{1,3}\.){3}\d{1,3}\b|[a-z0-9-]+\.[a-z0-9-]+\.[a-z]{2,}|https?:\/\/|:\d{2,5}\b/i;

/**
 * What a box is, in a sentence (ADR 0043): its name, or for a box of several what they are, never
 * with how many; for a layer grouped whole, the kinds of what it holds; for a part outside the
 * system, the kind it is.
 */
function sentenceName(lookup: Lookup, box: Box): string[] {
  const { words } = lookup;
  const kindWord = (kind: string): string | undefined =>
    kind in words.wiki.kindOfParts
      ? words.wiki.kindOfParts[kind as keyof typeof words.wiki.kindOfParts]
      : undefined;
  if (box.kind?.startsWith('layer:') === true) {
    const held = (box.kinds ?? []).flatMap((kind) => kindWord(kind) ?? []);
    return held.length > 0 ? held : [boxName(lookup, { ...box, members: 1 })];
  }
  if (box.kind !== undefined) return [kindWord(box.kind) ?? box.label];
  const kind = box.kinds?.[0];
  return [(kind === undefined ? undefined : kindWord(kind)) ?? box.label];
}

/** Two words joined by a word with no space of its own (や): a space beside a Latin letter. */
function glued(left: string, joiner: string, right: string): string {
  if (joiner.trim() !== joiner) return `${left}${joiner}${right}`;
  const latin = /[\x21-\x7e]/;
  return `${left}${latin.test(left.slice(-1)) ? ' ' : ''}${joiner}${latin.test(right.slice(0, 1)) ? ' ' : ''}${right}`;
}

/** Kinds a sentence lists of the systems outside, all of them, the last after `and`. */
const LISTED_KINDS = 5;

/**
 * Names of boxes as a sentence lists them: three at most, with what each runs on; or, with
 * `last`, up to five, the last after it.
 */
function names(lookup: Lookup, boxes: readonly Box[], withDetail = true, last?: string): string {
  const { words } = lookup;
  const all = boxes.flatMap((box) =>
    sentenceName(lookup, box).map((name, n) => {
      const detail = withDetail && n === 0 ? shortDetail(box) : undefined;
      return `${name}${detail === undefined ? '' : words.wiki.inParentheses(detail)}`;
    }),
  );
  const shown = [...new Set(all)];
  const most = last === undefined ? 3 : LISTED_KINDS;
  const listed = shown.slice(0, most);
  const joined =
    last === undefined || listed.length < 2
      ? listed.join(words.wiki.comma)
      : glued(listed.slice(0, -1).join(words.wiki.comma), last, listed[listed.length - 1] ?? '');
  return `${joined}${shown.length > most ? words.wiki.andMore(shown.length - most) : ''}`;
}

/**
 * How the system is built, layer by layer (ADR 0040): for each layer, what parts it has, what
 * comes into it from where and where it goes next, in two or three sentences, each citing the
 * lines of the drawing it rests on; what supports the rest last, in one.
 */
function layerProse(
  lookup: Lookup,
  cites: Cites,
  architecture: WikiArchitectureJson,
  brief = false,
): VElement[] {
  const { words } = lookup;
  const layerOf = new Map(architecture.boxes.map((box) => [box.id, box.layer]));
  const boxOf = new Map(architecture.boxes.map((box) => [box.id, box]));
  const roleOf = new Map(architecture.layers.map((layer) => [layer.id, layer.role]));
  return architecture.layers.flatMap((layer) => {
    const boxes = architecture.boxes.filter((box) => box.layer === layer.id);
    if (boxes.length === 0) return [];
    const name = layerName(lookup, layer);
    if (layer.role === 'support') {
      return [
        paragraph(
          h('strong', {}, name),
          words.wiki.colon,
          words.wiki.supportIs(names(lookup, boxes)),
          evidenceMarks(lookup, cites, boxes[0]?.evidence.slice(0, 1) ?? []),
        ),
      ];
    }
    // What a rule lets in is said once, by the layer it comes from (ADR 0119, ADR 0125).
    const into = architecture.arrows.filter(
      (arrow) =>
        layerOf.get(arrow.to) === layer.id &&
        layerOf.get(arrow.from) !== layer.id &&
        !(arrow.relations ?? []).some(letsIn),
    );
    const out = architecture.arrows.filter(
      (arrow) =>
        layerOf.get(arrow.from) === layer.id &&
        layerOf.get(arrow.to) !== layer.id &&
        roleOf.get(layerOf.get(arrow.to) ?? '') !== 'support' &&
        !(arrow.relations ?? []).some(letsIn),
    );
    // What a rule lets in from this layer: what it may connect to (ADR 0119). A brief drawing by
    // resource says it once, with what its lines join.
    const allowed = architecture.arrows.filter(
      (arrow) =>
        !(brief && architecture.level === 'resources') &&
        layerOf.get(arrow.from) === layer.id &&
        layerOf.get(arrow.to) !== layer.id &&
        (arrow.relations ?? []).some(letsIn),
    );
    const ends = (arrows: readonly Arrow[], side: 'from' | 'to'): Box[] => [
      ...new Map(
        arrows.flatMap((arrow) => {
          const box = boxOf.get(arrow[side]);
          return box === undefined ? [] : [[box.id, box] as const];
        }),
      ).values(),
    ];
    return [
      paragraph(
        h('strong', {}, name),
        words.wiki.colon,
        words.wiki.layerHas(names(lookup, boxes)),
        evidenceMarks(lookup, cites, boxes[0]?.evidence.slice(0, 1) ?? []),
        into.length > 0 && [
          words.wiki.layerReceives(names(lookup, ends(into, 'from'), false), ''),
          evidenceMarks(
            lookup,
            cites,
            into.flatMap((arrow) => arrow.evidence.slice(0, 1)).slice(0, 2),
          ),
        ],
        allowed.map((arrow) => connectsSaid(lookup, cites, architecture, arrow)),
        out.length > 0 && [
          words.wiki.layerSends(names(lookup, ends(out, 'to'), false), ''),
          evidenceMarks(
            lookup,
            cites,
            out.flatMap((arrow) => arrow.evidence.slice(0, 1)).slice(0, 2),
          ),
        ],
      ),
    ];
  });
}

/**
 * Each layer as a model wrote it from the drawing and the documents of the architecture (ADR
 * 0042), its heading the layer; else, when no model wrote it, the parts of each layer and where
 * it comes from and goes, in a fixed form that names no words of the arrows.
 */
/** Sentences of a layer the overview shows at most: its roles and its flows; the rest is on the page of the architecture. */
const BRIEF_SENTENCES = 2;

/**
 * What the layers are, as a model wrote them. On the overview (`brief`), a sentence that names a
 * host, an address or a link is left to the page of the architecture, and each layer says two at
 * most (ADR 0043).
 */
function layersSaid(
  lookup: Lookup,
  cites: Cites,
  architecture: WikiArchitectureJson,
  brief = false,
): Child {
  const written = explanationOf(lookup, 'wiki-section', 'layers')?.explanation;
  if (written === undefined || written.sentences.length === 0) {
    return layerProse(lookup, cites, architecture, brief);
  }
  const sections: { heading: string; sentences: SentenceJson[] }[] = [];
  for (const sentence of written.sentences) {
    if (brief && DETAIL.test(sentence.text)) continue;
    const heading = sentence.heading ?? '';
    const last = sections[sections.length - 1];
    if (last?.heading === heading) {
      if (!brief || last.sentences.length < BRIEF_SENTENCES) last.sentences.push(sentence);
    } else sections.push({ heading, sentences: [sentence] });
  }
  return h(
    'div',
    { class: 'wiki-layers', 'data-generated': 'true' },
    sections.map((section) =>
      paragraph(
        section.heading !== '' && [h('strong', {}, section.heading), lookup.words.wiki.colon],
        section.sentences.map((sentence) => sentenceView(lookup, cites, sentence)),
      ),
    ),
  );
}

/**
 * An arrow of a rule that lets in what it names, said as what may connect to what the rule is
 * attached to, on the ports its settings state (ADR 0119); else to the rule itself.
 */
function connectsSaid(
  lookup: Lookup,
  cites: Cites,
  architecture: WikiArchitectureJson,
  arrow: Arrow,
): Child[] {
  const { words } = lookup;
  const byId = new Map(architecture.boxes.map((box) => [box.id, box]));
  const from = byId.get(arrow.from);
  const to = byId.get(arrow.to);
  if (from === undefined || to === undefined) return [];
  // A rule said on the line: what it lets in may connect to what it is attached to (ADR 0125).
  if (arrow.rule !== undefined)
    return [
      words.wiki.connects(
        boxName(lookup, from),
        boxName(lookup, to),
        letThrough(arrow),
        ruleName(lookup, arrow),
        arrow.inferred === true,
      ),
      evidenceMarks(lookup, cites, arrow.evidence.slice(0, 2)),
    ];
  const guarded = architecture.arrows.flatMap((other) => {
    if (
      other === arrow ||
      !(other.relations ?? []).some((relation) => relation.endsWith('attached_to'))
    )
      return [];
    const end = other.from === to.id ? other.to : other.to === to.id ? other.from : undefined;
    const box = end === undefined ? undefined : byId.get(end);
    return box === undefined ? [] : [boxName(lookup, box)];
  });
  return [
    words.wiki.connects(
      boxName(lookup, from),
      guarded.length > 0 ? [...new Set(guarded)].join(words.wiki.comma) : boxName(lookup, to),
      letThrough(arrow),
      boxName(lookup, to),
      arrow.inferred === true,
    ),
    evidenceMarks(lookup, cites, arrow.evidence.slice(0, 2)),
  ];
}

/**
 * What the records join, of a drawing by resource (ADR 0079): a sentence for each line, with the
 * relationships it stands for, and one for the boxes no line joins. It says no path the lines do
 * not draw.
 */
function joinsSaid(lookup: Lookup, cites: Cites, architecture: WikiArchitectureJson): Child[] {
  const { words } = lookup;
  const byId = new Map(architecture.boxes.map((box) => [box.id, box]));
  const joined = new Set<string>();
  const out: Child[] = architecture.arrows.flatMap((arrow) => {
    const from = byId.get(arrow.from);
    const to = byId.get(arrow.to);
    if (from === undefined || to === undefined) return [];
    joined.add(from.id).add(to.id);
    if ((arrow.relations ?? []).some(letsIn))
      return [paragraph(connectsSaid(lookup, cites, architecture, arrow))];
    return [
      paragraph(
        (arrow.inferred === true ? words.wiki.joinsInferred : words.wiki.joins)(
          boxName(lookup, from),
          boxName(lookup, to),
          arrowWords(lookup, arrow) ?? '',
        ),
        evidenceMarks(lookup, cites, arrow.evidence.slice(0, 2)),
      ),
    ];
  });
  const alone = architecture.boxes.filter((box) => !joined.has(box.id));
  if (alone.length > 0)
    out.push(
      paragraph(
        words.wiki.joinsNone(alone.map((box) => boxName(lookup, box)).join(words.wiki.comma)),
      ),
    );
  return out;
}

/**
 * One sentence of the way through the system, from where requests enter to where data is kept; of
 * a drawing by resource, what its lines join instead (ADR 0079).
 */
function routeSentence(lookup: Lookup, cites: Cites, architecture: WikiArchitectureJson): Child {
  if (architecture.level === 'resources') return joinsSaid(lookup, cites, architecture);
  const of = (role: string): Box[] =>
    architecture.boxes.filter(
      (box) => architecture.layers.find((layer) => layer.id === box.layer)?.role === role,
    );
  const entry = [...of('edge'), ...of('gateway')];
  const apps = of('apps');
  const stores = [...of('messaging'), ...of('data')];
  if (entry.length + apps.length + stores.length === 0) return null;
  return paragraph(
    (architecture.source === 'code' ? lookup.words.wiki.codeRoute : lookup.words.wiki.route)(
      names(lookup, entry),
      names(lookup, apps, false),
      names(lookup, stores),
      names(lookup, of('external'), false, lookup.words.wiki.and),
    ),
    evidenceMarks(
      lookup,
      cites,
      [...entry, ...apps, ...stores].flatMap((box) => box.evidence.slice(0, 1)).slice(0, 3),
    ),
  );
}

/** Whether a record says what the command line writes in its own voice, where a source said nothing. */
function ownVoice(lookup: Lookup, record: EntityRecord): boolean {
  return (
    record.assertedBy.kind === 'extractor' &&
    recordSentenceInJapanese(
      {
        record: 'entity',
        id: record.id,
        type: record.type,
        coreType: lookup.coreTypeOf(record.type),
      },
      record.description,
    ) !== record.description
  );
}

/**
 * The summary of the project, beginning with a sentence that names the project (ADR 0055): its own
 * when one of its sentences does, else the first sentence of the overview that does, which the
 * overview then leaves out. A summary that names no project and an overview that does not either
 * are left as they are.
 */
export function namedFirst(
  names: readonly string[],
  summary: readonly SentenceJson[],
  overview: ExplanationJson | undefined,
): { lead: SentenceJson[]; page: ExplanationJson | undefined } {
  const names_ = names.filter((name) => name.length >= 2);
  const naming = (sentence: SentenceJson): boolean =>
    names_.some((name) => sentence.text.includes(name));
  if (summary.length === 0 || names_.length === 0 || naming(summary[0] as SentenceJson))
    return { lead: [...summary], page: overview };
  const own = summary.findIndex(naming);
  if (own > 0)
    return {
      lead: [summary[own] as SentenceJson, ...summary.filter((_, at) => at !== own)],
      page: overview,
    };
  const borrowed = overview?.sentences.find(naming);
  if (overview === undefined || borrowed === undefined)
    return { lead: [...summary], page: overview };
  return {
    lead: [{ text: borrowed.text, citations: borrowed.citations }, ...summary],
    page: {
      ...overview,
      sentences: overview.sentences.filter((sentence) => sentence !== borrowed),
    },
  };
}

function overviewBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const projects = page.records.flatMap((id) => {
    const found = entity(lookup, id);
    return found?.type === 'project' ? [found] : [];
  });
  // What the service is, as the summary of the project says it (ADR 0035, 0040): first, when a
  // model wrote one, beginning with a sentence that names it (ADR 0055).
  const { lead: leadSentences, page: explanation } = namedFirst(
    projects.map((project) => project.name),
    explanationOf(lookup, 'project')?.explanation.sentences ?? [],
    pageExplanation(lookup, page),
  );
  const generated = explanation === undefined ? [] : generatedSections(lookup, cites, explanation);
  const summary = leadSentences.length > 0 ? leadSentences : undefined;
  const lead =
    summary !== undefined
      ? generatedSection(
          lookup,
          'service',
          words.wiki.serviceTitle,
          paragraph(summary.map((sentence) => sentenceView(lookup, cites, sentence))),
        )
      : generated[0];
  // The features of users; those of operators are on the page of features, said apart (ADR 0041).
  const features = wiki.pages.filter(
    (candidate) => candidate.kind === 'feature' && candidate.audience !== 'operator',
  );
  const users = wiki.architecture.boxes.filter(
    (box) => wiki.architecture.layers.find((layer) => layer.id === box.layer)?.role === 'users',
  );
  // Without a summary, what a source says each project is; never what the command line wrote where
  // a source said nothing.
  const said = projects.filter((project) => !ownVoice(lookup, project));
  const about =
    lead === undefined &&
    said.length > 0 &&
    recordSection(
      'about',
      words.wiki.aboutTitle,
      said.map((project) =>
        paragraph(
          h('strong', {}, project.name),
          words.wiki.colon,
          shownSentence(lookup, project, project.description),
          evidenceMarks(lookup, cites, project.evidenceIds),
        ),
      ),
    );
  const main =
    features.length > 0 &&
    recordSection(
      'main-features',
      words.wiki.mainFeaturesTitle,
      paragraph(
        words.wiki.mainFeaturesLead(features.length),
        ' ',
        joined(
          lookup,
          features.slice(0, 12).map((feature) => pageLink(lookup, feature)),
        ),
        features.length > 12 && words.wiki.andMore(features.length - 12),
        words.wiki.period,
      ),
    );
  const summaries = features.slice(0, 5).flatMap((feature) => {
    const record = entity(lookup, feature.subject ?? '');
    const summary = record === undefined ? undefined : featureSummary(lookup, record);
    return summary === undefined
      ? []
      : [
          generatedParagraph(
            pageLink(lookup, feature),
            words.wiki.dash,
            sentenceView(lookup, cites, summary),
          ),
        ];
  });
  const inBrief =
    summaries.length > 0 &&
    recordSection('features-in-brief', words.wiki.featuresInBriefTitle, summaries);
  const who =
    users.length > 0 &&
    recordSection(
      'users',
      words.wiki.usersTitle,
      paragraph(
        words.wiki.usersLead,
        ' ',
        joined(
          lookup,
          users.map((box) => [
            h('strong', {}, boxName(lookup, box)),
            box.detail !== undefined && words.wiki.inParentheses(shownDetail(lookup, box) ?? ''),
            evidenceMarks(lookup, cites, box.evidence),
          ]),
        ),
        words.wiki.period,
      ),
    );
  const architecturePage = wiki.pages.find((candidate) => candidate.kind === 'architecture');
  const built =
    wiki.architecture.boxes.length > 0 &&
    recordSection(
      'built',
      words.wiki.builtTitle,
      routeSentence(lookup, cites, wiki.architecture),
      layersSaid(
        lookup,
        cites,
        {
          ...wiki.architecture,
          layers: wiki.architecture.layers.filter((layer) => layer.role !== 'support'),
        },
        true,
      ),
      // Who uses the system and what it connects to; without either, its containers.
      wiki.context !== undefined && wiki.context.boxes.length > 0
        ? contextFigure(lookup, wiki.context)
        : architectureFigure(lookup, cites, wiki.architecture, true),
      modulesFigure(lookup, wiki, 'overview'),
      wiki.operations !== undefined &&
        wiki.operations.boxes.length > 0 &&
        paragraph(
          wiki.architecture.source === 'code'
            ? words.wiki.sharedElsewhere
            : words.wiki.operationsElsewhere,
        ),
      architecturePage !== undefined &&
        h(
          'p',
          { class: 'wiki-more' },
          words.wiki.readMore,
          ' ',
          pageLink(lookup, architecturePage),
        ),
    );
  const reading = recordSection(
    'reading',
    words.wiki.readingTitle,
    // The order is said from the pages there are, so that it never names one the contents do
    // not hold (ADR 0084).
    paragraph(
      words.wiki.readingOrder(
        wiki.pages
          .filter((page) => page.parent === undefined)
          .map((page) => words.wiki.kind[page.kind]),
      ),
    ),
    words.wiki.reading.map((text) => paragraph(text)),
  );
  const rest = summary !== undefined ? generated : generated.slice(1);
  return [lead, about, main, built, who, inBrief, rest, reading];
}

function architectureBody(
  lookup: Lookup,
  cites: Cites,
  wiki: WikiJson,
  page: WikiPageJson,
): Child[] {
  const { words } = lookup;
  const explanation = pageExplanation(lookup, page);
  const architecture = wiki.architecture;
  const nameOf = (id: string): string => {
    const box = architecture.boxes.find((candidate) => candidate.id === id);
    return box === undefined ? id : boxName(lookup, box);
  };
  const decisions = serviceDecisions(lookup);
  const environment = largestEnvironment(lookup);
  // Every layer, the parts of operations among them, as a model wrote them or in a fixed form.
  const layers = layersSaid(lookup, cites, {
    ...architecture,
    layers: [...architecture.layers, ...(wiki.operations?.layers ?? [])],
    boxes: [...architecture.boxes, ...(wiki.operations?.boxes ?? [])],
  });
  const drawing = architectureFigure(lookup, cites, architecture, false);
  // A heading is shown only over what it heads (ADR 0055).
  return [
    !(Array.isArray(layers) && layers.length === 0) &&
      recordSection('layers', words.wiki.layersTitle, layers),
    drawing !== null &&
      recordSection(
        'drawing',
        words.wiki.drawingTitle,
        drawing,
        wiki.architectureDetail !== undefined &&
          h(
            'details',
            { class: 'wiki-detail', 'data-region': 'drawing-as-drawn' },
            h('summary', {}, words.wiki.asDrawn(wiki.architectureDetail.boxes.length)),
            architectureFigure(
              lookup,
              cites,
              wiki.architectureDetail,
              false,
              'wiki-architecture-detail',
            ),
          ),
      ),
    wiki.operations !== undefined &&
      wiki.operations.boxes.length > 0 &&
      recordSection(
        'operations',
        words.wiki.operationsTitle,
        operationsList(lookup, cites, wiki.operations),
      ),
    explanation !== undefined && generatedSections(lookup, cites, explanation),
    architecture.arrows.length > 0 &&
      recordSection(
        'connections',
        words.wiki.connectionsTitle,
        h(
          'details',
          { class: 'wiki-detail', 'data-region': 'connections' },
          h(
            'summary',
            {},
            architecture.source === 'document'
              ? words.wiki.connectionsLead
              : architecture.source === 'code'
                ? words.wiki.connectionsOfCode
                : words.wiki.connectionsInferred,
          ),
          h(
            'ul',
            { class: 'wiki-list' },
            architecture.arrows.map((arrow) => {
              const said = arrowWords(lookup, arrow);
              return h(
                'li',
                { 'data-connection': `${arrow.from} ${arrow.to}` },
                nameOf(arrow.from),
                ' → ',
                nameOf(arrow.to),
                said !== undefined && [words.wiki.colon, said],
                evidenceMarks(lookup, cites, arrow.evidence.slice(0, 1)),
              );
            }),
          ),
        ),
      ),
    decisions.length > 0 && decisionsSection(lookup, cites, decisions),
    environment !== undefined &&
      paragraph(
        words.wiki.componentsLink,
        ' ',
        h(
          'a',
          { href: hrefOf({ page: 'architecture', environment: environment.id }) },
          environment.path,
        ),
      ),
  ];
}

/** Decisions a page names one by one when no model said them, at most. */
const DECISIONS_LISTED = 8;

/** What a decision says as plain text: no Markdown, its first sentence. */
function plainDecision(text: string): string {
  const plain = text
    .replace(/[*`_#>]+/g, '')
    .replace(/\s+/g, ' ')
    .trim();
  const first = /^(.{20,}?[.!?])\s/.exec(plain)?.[1] ?? plain;
  return first.length > 200 ? `${first.slice(0, 199)}…` : first;
}

/**
 * The design decisions (ADR 0055): the main ones as a model said them, in a sentence or two each
 * in the language of the page, cited and checked; the others by their titles, folded. Without
 * what a model wrote, the titles, with what each decided in plain text where the page speaks the
 * language of the records.
 */
function decisionsSection(
  lookup: Lookup,
  cites: Cites,
  decisions: readonly EntityRecord[],
): VElement {
  const { words } = lookup;
  const written = explanationOf(lookup, 'wiki-section', 'decisions')?.explanation;
  const link = (decision: EntityRecord): VElement =>
    h('a', { href: hrefOf({ page: 'entity', id: decision.id }) }, decision.name);
  const all = (list: readonly EntityRecord[]): Child =>
    list.length > 0 &&
    h(
      'details',
      { class: 'wiki-detail', 'data-region': 'decisions-all' },
      h('summary', {}, words.wiki.decisionsAll(list.length)),
      h(
        'ul',
        { class: 'wiki-list' },
        list.map((decision) => h('li', {}, link(decision))),
      ),
    );
  if (written !== undefined && written.sentences.length > 0) {
    const sections: { heading: string; sentences: SentenceJson[] }[] = [];
    for (const sentence of written.sentences) {
      const heading = sentence.heading ?? '';
      const last = sections[sections.length - 1];
      if (last?.heading === heading) last.sentences.push(sentence);
      else sections.push({ heading, sentences: [sentence] });
    }
    return generatedSection(
      lookup,
      'decisions',
      words.wiki.decisionsTitle,
      sections.map((section) =>
        generatedParagraph(
          section.heading !== '' && [h('strong', {}, section.heading), words.wiki.colon],
          section.sentences.map((sentence) => sentenceView(lookup, cites, sentence)),
        ),
      ),
      all(decisions),
    );
  }
  const listed = decisions.slice(0, DECISIONS_LISTED);
  return recordSection(
    'decisions',
    words.wiki.decisionsTitle,
    paragraph(words.wiki.decisionsUnwritten),
    h(
      'ul',
      { class: 'wiki-list' },
      listed.map((decision) =>
        h(
          'li',
          { 'data-decision': decision.id },
          link(decision),
          // What a record says is never translated: a page of another language shows the title.
          lookup.language === 'en' && [words.wiki.colon, plainDecision(decision.description)],
          evidenceMarks(lookup, cites, decision.evidenceIds.slice(0, 1)),
        ),
      ),
    ),
    all(decisions.slice(DECISIONS_LISTED)),
  );
}

function flowOf(wiki: WikiJson, page: WikiPageJson): WikiFlowJson | undefined {
  return wiki.flows.find((flow) => flow.page === page.id);
}

function flowsBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const flows = page.children.flatMap(
    (id) => wiki.pages.find((candidate) => candidate.id === id) ?? [],
  );
  const operations = wiki.pages.find((candidate) => candidate.kind === 'operations');
  return [
    paragraph(words.wiki.flowsLead(flows.length)),
    flows.map((flowPage) => {
      const flow = flowOf(wiki, flowPage);
      const feature = entity(lookup, flow?.feature ?? '');
      const steps = flow?.steps ?? [];
      return paragraph(
        pageLink(lookup, flowPage),
        feature !== undefined && words.wiki.inParentheses(feature.name),
        words.wiki.dash,
        words.wiki.stepsCount(steps.length),
        words.wiki.colon,
        steps.slice(0, 3).map((step, n) => [n > 0 && ' → ', withCode(step.text)]),
        steps.length > 3 && ' → …',
        evidenceMarks(lookup, cites, entity(lookup, flow?.flow ?? '')?.evidenceIds ?? []),
      );
    }),
    wiki.procedures.length > 0 &&
      paragraph(
        words.wiki.proceduresLead(wiki.procedures.length),
        operations !== undefined && [' ', pageLink(lookup, operations)],
      ),
  ];
}

function flowBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const explanation = pageExplanation(lookup, page);
  const flow = flowOf(wiki, page);
  const record = entity(lookup, page.subject ?? '');
  const feature = entity(lookup, flow?.feature ?? '');
  const featurePage = feature === undefined ? undefined : wikiPage(lookup, `feature:${feature.id}`);
  return [
    feature !== undefined &&
      paragraph(
        words.wiki.flowOfFeature,
        ' ',
        featurePage === undefined ? h('strong', {}, feature.name) : pageLink(lookup, featurePage),
        words.wiki.period,
      ),
    explanation !== undefined && generatedSections(lookup, cites, explanation),
    flow !== undefined &&
      recordSection(
        'diagram',
        flow.kind === 'sequence' ? words.wiki.sequenceTitle : words.wiki.stepsTitle,
        figure(
          [
            words.wiki.flowDrawnFrom,
            record !== undefined && evidenceMarks(lookup, cites, record.evidenceIds),
          ],
          flow.kind === 'sequence'
            ? sequenceDiagram(lookup, flow, 'wiki-flow')
            : stepsDiagram(lookup, flow, 'wiki-flow'),
        ),
      ),
    flow !== undefined &&
      recordSection(
        'walkthrough',
        words.wiki.walkthroughTitle,
        h(
          'ol',
          { class: 'wiki-steps' },
          flow.steps.map((step) =>
            h(
              'li',
              {},
              flow.kind === 'sequence' && [
                h('strong', {}, flow.participants[step.from ?? 0] ?? ''),
                ' → ',
                h('strong', {}, flow.participants[step.to ?? 0] ?? ''),
                words.wiki.colon,
              ],
              withCode(step.text),
              evidenceMarks(lookup, cites, [step.evidenceId]),
            ),
          ),
        ),
      ),
  ];
}

function featuresBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const pages = page.children.flatMap(
    (id) => wiki.pages.find((candidate) => candidate.id === id) ?? [],
  );
  const group = (audience: string): WikiPageJson[] =>
    pages.filter((candidate) => (candidate.audience ?? 'user') === audience);
  const line = (featurePage: WikiPageJson): VElement => {
    const record = entity(lookup, featurePage.subject ?? '');
    const summary = record === undefined ? undefined : featureSummary(lookup, record);
    return (summary === undefined ? paragraph : generatedParagraph)(
      pageLink(lookup, featurePage),
      words.wiki.dash,
      summary === undefined
        ? [
            withCode(record === undefined ? '' : shownSentence(lookup, record, record.description)),
            evidenceMarks(lookup, cites, record?.evidenceIds ?? []),
          ]
        : sentenceView(lookup, cites, summary),
    );
  };
  return [
    paragraph(
      // Without documents of features, the commands of the README stand for them (ADR 0055).
      pages.length > 0 &&
        pages.every((candidate) => entity(lookup, candidate.subject ?? '')?.type === 'capability')
        ? words.wiki.commandsLead(pages.length)
        : words.wiki.featuresLead(pages.length),
    ),
    group('user').length > 0 &&
      recordSection('of-users', words.wiki.featuresOfUsers, group('user').map(line)),
    group('operator').length > 0 &&
      recordSection('of-operators', words.wiki.featuresOfOperators, group('operator').map(line)),
  ];
}

function featureBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const explanation = pageExplanation(lookup, page);
  const record = entity(lookup, page.subject ?? '');
  if (record === undefined) return [];
  const edges = lookup.relationshipsOf(record.id).filter((edge) => edge.from === record.id);
  const entries = edges
    .filter((edge) => edge.type === 'features:reached_by')
    .flatMap((edge) => entity(lookup, edge.to) ?? []);
  const uses = edges
    .filter((edge) => edge.type === 'features:uses')
    .flatMap((edge) => entity(lookup, edge.to) ?? []);
  const documents = edges
    .filter((edge) => edge.type === 'features:specified_in' || edge.type === 'features:designed_in')
    .flatMap((edge) => entity(lookup, edge.to) ?? []);
  // Of a command of the README: the code named for it, which implements it (ADR 0081).
  const code = lookup
    .relationshipsOf(record.id)
    .filter((edge) => edge.type === 'implements' && edge.to === record.id)
    .flatMap((edge) => entity(lookup, edge.from) ?? []);
  const flows = page.related.flatMap((id) => {
    const found = wiki.pages.find((candidate) => candidate.id === id);
    return found?.kind === 'flow' ? [found] : [];
  });
  const short = explanationOf(lookup, 'feature', record.name)?.explanation;
  const byKind = new Map<string, EntityRecord[]>();
  for (const entry of entries)
    byKind.set(entry.description, [...(byKind.get(entry.description) ?? []), entry]);
  const requirements = edges.filter((edge) => edge.type === 'features:specified_in').length;
  const designs = edges.filter((edge) => edge.type === 'features:designed_in').length;
  return [
    record.type === 'capability'
      ? paragraph(
          words.wiki.commandLead,
          ' ',
          shownSentence(lookup, record, record.description),
          evidenceMarks(lookup, cites, record.evidenceIds.slice(0, 1)),
        )
      : paragraph(
          words.wiki.featureLead(record.description, requirements, designs, entries.length),
          evidenceMarks(lookup, cites, record.evidenceIds.slice(0, 1)),
        ),
    explanation !== undefined
      ? generatedSections(lookup, cites, explanation)
      : short !== undefined &&
        short.sentences.length > 0 &&
        generatedSection(
          lookup,
          'summary',
          words.wiki.featureSummaryTitle,
          paragraph(short.sentences.map((sentence) => sentenceView(lookup, cites, sentence))),
        ),
    entries.length > 0 &&
      recordSection(
        'entries',
        words.wiki.entriesTitle,
        [...byKind.entries()].map(([kind, list]) =>
          paragraph(
            h('strong', {}, words.wiki.entryKind(kind)),
            words.wiki.colon,
            joined(
              lookup,
              list.map((entry) => [
                h('code', {}, entry.name),
                evidenceMarks(lookup, cites, entry.evidenceIds.slice(0, 1)),
              ]),
            ),
            words.wiki.period,
          ),
        ),
      ),
    uses.length > 0 &&
      recordSection(
        'uses',
        words.wiki.usesTitle,
        paragraph(
          words.wiki.usesLead,
          ' ',
          joined(
            lookup,
            [...new Set(uses.map((used) => used.name.replace(/^module\./, '')))].map((name) =>
              h('code', {}, name),
            ),
          ),
          words.wiki.period,
        ),
      ),
    // A command of the README: where it is implemented, tested and decided (ADR 0115).
    page.command !== undefined &&
      (
        [
          ['packages', words.wiki.commandParts.packages, page.command.packages],
          ['files', words.wiki.commandParts.files, page.command.files],
          ['tests', words.wiki.commandParts.tests, page.command.tests],
          ['decisions', words.wiki.commandParts.decisions, page.command.decisions],
        ] as const
      ).map(([name, title, ids]) => {
        const records = ids.flatMap((id) => entity(lookup, id) ?? []);
        return recordSection(
          name,
          title,
          paragraph(
            records.length === 0
              ? words.wiki.commandParts.none
              : [
                  joined(
                    lookup,
                    records.map((one) => {
                      const title =
                        name === 'decisions'
                          ? oneLineOf(lookup, 'decision-title', one.id)
                          : undefined;
                      return title === undefined
                        ? entityRef(words, one, lookup)
                        : [
                            entityRef(words, one, lookup),
                            ' ',
                            h(
                              'span',
                              { class: 'generated-line', 'data-generated': 'true' },
                              statusGlyph('inference'),
                              ' ',
                              withCode(title.text),
                              ' ',
                              h('span', { class: 'generated-line__tag' }, words.wiki.generatedLine),
                            ),
                          ];
                    }),
                  ),
                  words.wiki.period,
                ],
          ),
        );
      }),
    page.command === undefined &&
      code.length > 0 &&
      recordSection(
        'code',
        words.wiki.codeTitle,
        paragraph(
          words.wiki.codeLead,
          ' ',
          joined(
            lookup,
            code.map((implementing) => entityRef(words, implementing, lookup)),
          ),
          words.wiki.period,
        ),
      ),
    flows.length > 0 &&
      recordSection(
        'flows',
        words.wiki.relatedFlowsTitle,
        paragraph(
          joined(
            lookup,
            flows.map((flow) => pageLink(lookup, flow)),
          ),
        ),
      ),
    documents.length > 0 &&
      recordSection(
        'documents',
        words.wiki.documentsTitle,
        paragraph(
          words.wiki.documentsLead,
          ' ',
          joined(
            lookup,
            documents.map((document) => [
              document.name,
              evidenceMarks(lookup, cites, document.evidenceIds.slice(0, 1)),
            ]),
          ),
          words.wiki.period,
        ),
      ),
  ];
}

function dataBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const explanation = pageExplanation(lookup, page);
  const architecture = wiki.architecture;
  const ofRole = (role: string): WikiArchitectureJson['boxes'][number][] =>
    architecture.boxes.filter(
      (box) => architecture.layers.find((layer) => layer.id === box.layer)?.role === role,
    );
  const nameOf = (id: string): string =>
    architecture.boxes.find((box) => box.id === id)?.label ?? id;
  const box = (
    item: WikiArchitectureJson['boxes'][number],
    touching: 'into' | 'both',
  ): VElement => {
    const arrows = architecture.arrows.filter(
      (arrow) => arrow.to === item.id || (touching === 'both' && arrow.from === item.id),
    );
    return paragraph(
      h('strong', {}, item.label),
      item.detail !== undefined && words.wiki.inParentheses(item.detail),
      evidenceMarks(lookup, cites, item.evidence.slice(0, 1)),
      arrows.length > 0 && [
        words.wiki.colon,
        joined(
          lookup,
          arrows.map((arrow) => {
            const said = arrowWords(lookup, arrow);
            return [
              arrow.to === item.id
                ? words.wiki.from(nameOf(arrow.from))
                : words.wiki.to(nameOf(arrow.to)),
              said !== undefined && words.wiki.inParentheses(said),
            ];
          }),
        ),
      ],
      words.wiki.period,
    );
  };
  const sections = page.records.flatMap((id) => {
    const found = entity(lookup, id);
    return found?.type === 'sections:section' ? [found] : [];
  });
  return [
    explanation !== undefined && generatedSections(lookup, cites, explanation),
    ofRole('data').length > 0 &&
      recordSection(
        'stores',
        words.wiki.storesTitle,
        paragraph(words.wiki.storesLead),
        ofRole('data').map((item) => box(item, 'into')),
      ),
    ofRole('external').length > 0 &&
      recordSection(
        'external',
        words.wiki.externalTitle,
        paragraph(words.wiki.externalLead),
        ofRole('external').map((item) => box(item, 'both')),
      ),
    sections.length > 0 &&
      recordSection(
        'documents',
        words.wiki.dataDocumentsTitle,
        h(
          'ul',
          { class: 'wiki-list' },
          sections
            .slice(0, 20)
            .map((section) =>
              h(
                'li',
                {},
                section.description,
                evidenceMarks(lookup, cites, section.evidenceIds.slice(0, 1)),
              ),
            ),
        ),
      ),
  ];
}

function operationsBody(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const explanation = pageExplanation(lookup, page);
  // The environments are those the explorer recognizes, as on the page of the structure; the
  // other roots of the architecture are applied on their own and said apart (ADR 0084).
  const roots = lookup.data.architecture?.environments ?? [];
  const recognized = placesOf(lookup).environments;
  const isEnvironment = (path: string, sourceId: string) =>
    recognized.some(
      (environment) => environment.place.path === path && environment.place.sourceId === sourceId,
    );
  const environments = roots.filter((root) => isEnvironment(root.path, root.sourceId));
  const procedures = wiki.procedures.flatMap((id) => entity(lookup, id) ?? []);
  const stepsOf = (flow: EntityRecord): number =>
    lookup
      .relationshipsOf(flow.id)
      .filter(
        (edge) =>
          edge.type === 'part_of' &&
          edge.to === flow.id &&
          entity(lookup, edge.from)?.type === 'guide:step',
      ).length;
  return [
    explanation !== undefined && generatedSections(lookup, cites, explanation),
    environments.length > 0 &&
      recordSection(
        'environments',
        words.wiki.environmentsTitle,
        paragraph(words.wiki.environmentsLead(environments.length)),
        environments.map((environment) =>
          paragraph(
            h(
              'a',
              {
                href: hrefOf({ page: 'architecture', environment: environment.id }),
                'data-wiki-environment': environment.path,
              },
              h('code', {}, environment.path),
            ),
            words.wiki.colon,
            words.wiki.environmentParts(environment.components.length, environment.resources),
          ),
        ),
        paragraph(
          h(
            'a',
            { href: hrefOf({ page: 'environments', family: '' }) },
            words.wiki.compareEnvironments,
          ),
        ),
      ),
    modulesFigure(lookup, wiki, 'operations'),
    wiki.environments !== undefined && differencesTables(lookup, wiki.environments),
    apartView(lookup),
    procedures.length > 0 &&
      recordSection(
        'procedures',
        words.wiki.proceduresTitle,
        paragraph(words.wiki.proceduresMeaning),
        h(
          'ul',
          { class: 'wiki-list' },
          procedures.map((flow) =>
            h(
              'li',
              { 'data-procedure': flow.id },
              h('strong', {}, flow.name),
              words.wiki.inParentheses(flow.description),
              words.wiki.dash,
              words.wiki.stepsCount(stepsOf(flow)),
              evidenceMarks(lookup, cites, flow.evidenceIds),
            ),
          ),
        ),
      ),
  ];
}

function glossaryBody(lookup: Lookup, cites: Cites, page: WikiPageJson): Child[] {
  const { words } = lookup;
  const terms = page.records.flatMap((id) => entity(lookup, id) ?? []);
  return [
    paragraph(words.wiki.glossaryLead(terms.length)),
    terms.length > 0 &&
      h(
        'dl',
        { class: 'wiki-glossary' },
        terms.map((term) => [
          h('dt', { 'data-term': term.name }, term.name),
          h('dd', {}, withCode(term.description), evidenceMarks(lookup, cites, term.evidenceIds)),
        ]),
      ),
  ];
}

function bodyOf(lookup: Lookup, cites: Cites, wiki: WikiJson, page: WikiPageJson): Child[] {
  switch (page.kind) {
    case 'overview':
      return overviewBody(lookup, cites, wiki, page);
    case 'architecture':
      return architectureBody(lookup, cites, wiki, page);
    case 'flows':
      return flowsBody(lookup, cites, wiki, page);
    case 'flow':
      return flowBody(lookup, cites, wiki, page);
    case 'features':
      return featuresBody(lookup, cites, wiki, page);
    case 'feature':
      return featureBody(lookup, cites, wiki, page);
    case 'data':
      return dataBody(lookup, cites, wiki, page);
    case 'operations':
      return operationsBody(lookup, cites, wiki, page);
    case 'glossary':
      return glossaryBody(lookup, cites, page);
  }
}

/** The files a page cites, each with its lines and the numbers that cite them, and those it rests on. */
function sourcesBox(lookup: Lookup, cites: Cites, page: WikiPageJson): VElement | false {
  const { words } = lookup;
  const files = new Map<
    string,
    { sourceId: string; path: string; lines: string[]; marks: number[] }
  >();
  for (const item of cites.list) {
    const key = `${item.sourceId}\n${item.path}`;
    const file = files.get(key) ?? {
      sourceId: item.sourceId,
      path: item.path,
      lines: [],
      marks: [],
    };
    const at = linesText(item.start, item.end);
    if (at !== '' && !file.lines.includes(at)) file.lines.push(at);
    file.marks.push(item.n);
    files.set(key, file);
  }
  for (const id of page.evidence) {
    const record = lookup.evidenceRecord(id);
    if (record === undefined) continue;
    const key = `${record.locator.sourceId}\n${record.locator.path}`;
    if (!files.has(key))
      files.set(key, {
        sourceId: record.locator.sourceId,
        path: record.locator.path,
        lines: [],
        marks: [],
      });
  }
  // The lines of a file in their order, each range once (the interviews of 2026-11-30: "281,
  // 298, 105").
  const listed = [...files.values()].map((file) => ({
    ...file,
    lines: [...new Set(file.lines.filter((at) => at !== ''))].sort(
      (a, b) => Number.parseInt(a, 10) - Number.parseInt(b, 10) || a.localeCompare(b),
    ),
  }));
  // A page that cites no file says nothing of its sources, rather than "0 files".
  if (listed.length === 0) return false;
  return h(
    'details',
    { class: 'wiki-sources', 'data-region': 'sources' },
    h(
      'summary',
      {},
      words.wiki.sourcesTitle,
      ' ',
      h('span', { class: 'wiki-count' }, words.wiki.sourcesCount(listed.length)),
    ),
    h(
      'ul',
      {},
      listed.slice(0, 40).map((file) => {
        const href = sourceHref(lookup, { sourceId: file.sourceId, path: file.path });
        return h(
          'li',
          { 'data-source-file': file.path },
          href !== undefined && isSafeHref(href)
            ? h('a', { href }, file.path)
            : h('code', {}, file.path),
          file.lines.length > 0 && [
            ' ',
            h('span', { class: 'wiki-lines' }, words.wiki.lines(file.lines.slice(0, 6).join(', '))),
          ],
          file.marks.length > 0 && [
            ' ',
            h(
              'span',
              { class: 'wiki-marks' },
              file.marks
                .slice(0, 8)
                .map((n) => `[${String(n)}]`)
                .join(''),
            ),
          ],
        );
      }),
    ),
    listed.length > 40 && h('p', {}, words.wiki.andMore(listed.length - 40)),
  );
}

/** The table of contents of the wiki: its pages by number, the parts of the current one open. */
export function wikiNav(lookup: Lookup, current: string): VElement | null {
  const wiki = wikiOf(lookup);
  if (wiki === undefined) return null;
  const { words } = lookup;
  const top = wiki.pages.filter((page) => page.parent === undefined);
  const currentPage = wiki.pages.find((page) => page.id === current);
  const open = currentPage?.parent ?? current;
  return h(
    'nav',
    { class: 'wiki-nav', 'aria-label': words.wiki.contents },
    h('p', { class: 'label' }, words.wiki.contents),
    h(
      'ol',
      {},
      top.map((page) =>
        h(
          'li',
          { 'data-wiki-nav': page.id },
          h(
            'a',
            { href: pageHref(page.id), 'aria-current': page.id === current && 'page' },
            h('span', { class: 'wiki-number' }, page.number),
            ' ',
            pageTitle(lookup, page),
          ),
          page.children.length > 0 &&
            h(
              'ol',
              {
                class:
                  page.id === open
                    ? 'wiki-nav__children wiki-nav__children--open'
                    : 'wiki-nav__children',
              },
              page.children.flatMap((id, n) => {
                const child = wiki.pages.find((candidate) => candidate.id === id);
                const previous = wiki.pages.find(
                  (candidate) => candidate.id === page.children[n - 1],
                );
                // The features of operators under a heading of their own (ADR 0041).
                const apart =
                  child?.audience === 'operator' && previous?.audience !== 'operator'
                    ? [
                        h(
                          'li',
                          { class: 'wiki-nav__label', 'data-wiki-nav-label': 'operator' },
                          words.wiki.featuresOfOperators,
                        ),
                      ]
                    : [];
                return child === undefined
                  ? []
                  : [
                      ...apart,
                      h(
                        'li',
                        { 'data-wiki-nav': child.id },
                        h(
                          'a',
                          {
                            href: pageHref(child.id),
                            'aria-current': child.id === current && 'page',
                          },
                          h('span', { class: 'wiki-number' }, child.number),
                          ' ',
                          pageTitle(lookup, child),
                        ),
                      ),
                    ];
              }),
            ),
        ),
      ),
    ),
  );
}

/** A page of the wiki: its title, the files it cites, its text and the pages to read next. */
export function wikiView(lookup: Lookup, id: string): VElement {
  const { words } = lookup;
  const wiki = wikiOf(lookup);
  // An address names a page by its id, or by its number as the contents show it (#/wiki/6).
  const page =
    wiki?.pages.find((candidate) => candidate.id === id) ??
    wiki?.pages.find((candidate) => candidate.number === id);
  if (wiki === undefined || page === undefined) {
    return h(
      'article',
      { class: 'wiki-page', 'data-wiki-page': id },
      h('h1', { tabindex: -1 }, words.wiki.notFound),
      wiki !== undefined &&
        wiki.pages[0] !== undefined &&
        paragraph(pageLink(lookup, wiki.pages[0])),
    );
  }
  const cites = newCites();
  const body = bodyOf(lookup, cites, wiki, page);
  const explanation = pageExplanation(lookup, page);
  const parent =
    page.parent === undefined
      ? undefined
      : wiki.pages.find((candidate) => candidate.id === page.parent);
  const related = page.related.flatMap(
    (relatedId) => wiki.pages.find((candidate) => candidate.id === relatedId) ?? [],
  );
  const next = wiki.pages[wiki.pages.indexOf(page) + 1];
  return h(
    'article',
    { class: 'wiki-page', 'data-wiki-page': page.id, 'data-wiki-kind': page.kind },
    page.kind === 'overview' && legendBand(lookup, wiki),
    parent !== undefined && h('p', { class: 'wiki-crumbs' }, pageLink(lookup, parent)),
    h(
      'h1',
      { tabindex: -1 },
      h('span', { class: 'wiki-number' }, page.number),
      ' ',
      pageTitle(lookup, page),
    ),
    // Where things stand, before what the system is (ADR 0077).
    page.kind === 'overview' &&
      statusCards(lookup, (record) => [
        'statement' in record
          ? withCode(shownSentence(lookup, record, record.statement))
          : 'from' in record
            ? `${lookup.entity(record.from)?.name ?? record.from} ${record.type} ${lookup.entity(record.to)?.name ?? record.to}`
            : record.name,
        evidenceMarks(lookup, cites, record.evidenceIds),
      ]),
    sourcesBox(lookup, cites, page),
    explanation !== undefined && generatedNote(lookup, explanation),
    h('div', { class: 'wiki-body' }, body),
    (related.length > 0 || next !== undefined) &&
      h(
        'nav',
        { class: 'wiki-related', 'aria-label': words.wiki.relatedTitle },
        h('h2', {}, words.wiki.relatedTitle),
        h(
          'ul',
          {},
          related.map((other) => h('li', {}, pageLink(lookup, other))),
          next !== undefined &&
            !related.includes(next) &&
            h('li', {}, words.wiki.nextPage, ' ', pageLink(lookup, next)),
        ),
      ),
  );
}
