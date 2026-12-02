import { CLAIM_STATUSES, type EntityRecord } from '../data.ts';
import { LANGUAGES, wordsOf, type Words } from '../i18n/index.ts';
import { EMPTY_PROGRESS } from '../learning.ts';
import type { Lookup } from '../lookup.ts';
import { placesOf } from '../places.ts';
import { hrefOf, type Route } from '../routes.ts';
import { searchEntities, type SearchHit } from '../search.ts';
import { h, textOf, type Child, type VElement } from '../vnode.ts';
import { freshnessView } from './freshness.ts';
import { badge, boundedList, claimLine, entityLine, headView } from './common.ts';
import { architectureView, componentView } from './architecture.ts';
import { compareView, environmentsView } from './compare.ts';
import { entityView } from './entity.ts';
import { icon } from './icons.ts';
import { learnView, questionView, type Learner } from './learn.ts';
import { decisionsView, gapsPageView, structureView, typeView } from './lists.ts';
import { auditView } from './audit.ts';
import { overviewView } from './overview.ts';
import { pageTitle, wikiNav, wikiOf, wikiPage, wikiView } from './wiki.ts';
import { projectSwitch } from './projects.ts';

/** Results a search page shows: each is one entity, with the same one in other environments. */
const SEARCH_LIMIT = 30;
/** Hits asked of search, before the same entity in several environments is shown once. */
const SEARCH_ASKED = 100;

/** A hit, with the hits that are the same declaration in other environments. */
interface HitGroup {
  readonly hit: SearchHit;
  readonly elsewhere: EntityRecord[];
}

/**
 * Hits in the order search ranked them, where the same declaration in several environments is
 * one result at the place of its best hit. Without this, four environments of one variable
 * fill the first four places.
 */
function groupHits(lookup: Lookup, hits: readonly SearchHit[]): HitGroup[] {
  const places = placesOf(lookup);
  const groups = new Map<string, HitGroup>();
  for (const hit of hits) {
    const key =
      [hit.entity.id, ...places.counterparts(hit.entity.id).map((other) => other.id)].sort()[0] ??
      hit.entity.id;
    const group = groups.get(key);
    if (group) group.elsewhere.push(hit.entity);
    else groups.set(key, { hit, elsewhere: [] });
  }
  return [...groups.values()];
}

function searchView(lookup: Lookup, query: string): VElement {
  const { words } = lookup;
  if (query.trim() === '') {
    return headView('search', words.search.title, h('p', { class: 'notice' }, words.search.hint));
  }
  const result = searchEntities(lookup, { query, limit: SEARCH_ASKED });
  const groups = groupHits(lookup, result.hits).slice(0, SEARCH_LIMIT);
  const places = placesOf(lookup);
  return headView(
    'search',
    words.search.title,
    h(
      'p',
      { class: 'notice' },
      result.hits.length === 0
        ? words.search.none
        : words.search.found(groups.length, result.total, result.terms),
    ),
    boundedList(words, groups, ({ hit, elsewhere }) =>
      h(
        'div',
        { class: 'hit', 'data-hit': hit.entity.id },
        entityLine(lookup, hit.entity),
        h(
          'p',
          { class: 'matched' },
          words.search.matchedIn,
          hit.matched.map((field) => [
            h('span', { class: 'chip' }, words.search.field[field]),
            ' ',
          ]),
        ),
        hit.why.length > 0 &&
          h(
            'p',
            { class: 'why', 'data-why': hit.why.map((reason) => reason.match).join(' ') },
            words.search.why,
            hit.why.map((reason, i) => [
              i > 0 && words.list(['', '']),
              words.search.reason(
                reason.term,
                reason.word,
                words.search.field[reason.field],
                words.search.match[reason.match],
              ),
            ]),
          ),
        hit.claimIds.flatMap((id) => {
          const claim = lookup.claim(id);
          return claim ? [claimLine(lookup, claim, hit.entity.id)] : [];
        }),
        hit.partClaimIds.length > 0 && [
          h('p', { class: 'matched' }, words.search.throughPart),
          hit.partClaimIds.flatMap((id) => {
            const claim = lookup.claim(id);
            return claim ? [claimLine(lookup, claim, hit.entity.id)] : [];
          }),
        ],
        elsewhere.length > 0 &&
          h(
            'p',
            { class: 'elsewhere', 'data-elsewhere': elsewhere.length },
            words.search.alsoIn,
            elsewhere.map((other, i) => [
              // The separator of a list in this language.
              i > 0 && words.list(['', '']),
              h(
                'a',
                { href: hrefOf({ page: 'entity', id: other.id }), 'data-ref': other.id },
                places.environmentOf(places.of(other.id)?.id ?? '')?.name ?? other.name,
              ),
            ]),
            ' ',
            h(
              'a',
              { href: hrefOf({ page: 'compare', id: hit.entity.id }) },
              words.search.compareThem,
            ),
          ),
      ),
    ),
  );
}

/**
 * The route a page shows: where the explorer opens is the overview of the wiki when there is
 * one (ADR 0039), else the Overview.
 */
function shown(lookup: Lookup, route: Route): Route {
  if (route.page !== 'home') return route;
  const first = wikiOf(lookup)?.pages[0];
  return first === undefined ? { page: 'overview' } : { page: 'wiki', id: first.id };
}

function main(lookup: Lookup, route: Route, learner: Learner): Child {
  if (route.page === 'wiki') return wikiView(lookup, route.id);
  if (route.page === 'entity') return entityView(lookup, route.id);
  if (route.page === 'search') return searchView(lookup, route.query);
  if (route.page === 'type') return typeView(lookup, route.type);
  if (route.page === 'learn') return learnView(lookup, learner);
  if (route.page === 'question') return questionView(lookup, learner, route.id);
  if (route.page === 'structure') return structureView(lookup);
  if (route.page === 'decisions') return decisionsView(lookup, route.from);
  if (route.page === 'gaps') return gapsPageView(lookup, route.kind, route.from);
  if (route.page === 'audit') return auditView(lookup, route.section);
  if (route.page === 'compare') return compareView(lookup, route.id);
  if (route.page === 'environments') return environmentsView(lookup, route.family);
  if (route.page === 'architecture') return architectureView(lookup, route.environment);
  if (route.page === 'component') return componentView(lookup, route.id);
  return overviewView(lookup);
}

/**
 * The name a project is shown by: the name it was registered under on a server of several, else
 * the project the documents describe, else the name of the product.
 */
function projectName(lookup: Lookup): string {
  const served = lookup.data.projects;
  const current = served?.list.find((project) => project.name === served.current);
  if (current !== undefined) return current.title ?? current.name;
  return projectRecord(lookup)?.name ?? lookup.words.page.product;
}

/** The project the documents describe, when the name in the bar is its name. */
function projectRecord(lookup: Lookup): EntityRecord | undefined {
  return lookup.data.projects === undefined ? lookup.entitiesOfCoreType('project')[0] : undefined;
}

/** The name of a page, for the title bar. */
export function titleOf(lookup: Lookup, asked: Route): string {
  const { words } = lookup;
  const route = shown(lookup, asked);
  const name = (): string => {
    if (route.page === 'entity') return lookup.entity(route.id)?.name ?? words.entity.notFound;
    if (route.page === 'search') return words.search.title;
    if (route.page === 'type') return words.type.title;
    if (route.page === 'learn') return words.learning.title;
    if (route.page === 'question') return words.learning.question;
    if (route.page === 'structure') return words.structure.title;
    if (route.page === 'decisions') return words.overview.decisions;
    if (route.page === 'gaps') return words.gapsPage.title(words.gap[route.kind]);
    if (route.page === 'audit') return words.audit.title;
    if (route.page === 'compare')
      return words.compare.title(lookup.entity(route.id)?.name ?? words.entity.notFound);
    if (route.page === 'environments') return words.compare.title(route.family);
    if (route.page === 'architecture' || route.page === 'component')
      return words.architecture.title;
    if (route.page === 'wiki') {
      const page = wikiPage(lookup, route.id);
      return page === undefined ? words.wiki.notFound : `${page.number} ${pageTitle(lookup, page)}`;
    }
    return words.overview.title;
  };
  return words.page.title(name());
}

/**
 * The sections of a page, as a list of jumps. A section is listed when it has a heading of its
 * own; the section a page opens with is the top of the page and needs no jump.
 */
function sectionList(words: Words, text: VElement): VElement | false {
  const sections = text.children.flatMap((section) => {
    if (typeof section === 'string') return [];
    const name = section.attrs['data-section'];
    const heading = section.children.find(
      (child): child is VElement => typeof child !== 'string' && child.tag === 'h2',
    );
    return name === undefined || heading === undefined ? [] : [{ name, title: textOf(heading) }];
  });
  return (
    sections.length > 1 &&
    h(
      'nav',
      { class: 'toc', 'aria-label': words.page.onThisPage },
      h('p', { class: 'label' }, words.page.onThisPage),
      h(
        'ol',
        {},
        sections.map(({ name, title }) =>
          h(
            'li',
            {},
            h('button', { type: 'button', 'data-action': 'jump', 'data-target': name }, title),
          ),
        ),
      ),
    )
  );
}

/** The key to the marks: each status as it is drawn, with what it means. */
function keyView(words: Words): VElement {
  return h(
    'ul',
    { class: 'key', 'aria-label': words.page.keyLabel },
    CLAIM_STATUSES.map((status) =>
      h(
        'li',
        { 'data-key': status },
        badge(words, status),
        h('span', {}, words.statusMeaning[status]),
      ),
    ),
  );
}

/**
 * The switch between the languages of the explorer. Each is named in its own language, so that
 * a reader who cannot read the page can still find theirs. A press (`data-action="language"`)
 * shows the page in the language its `data-language` names.
 */
function languageSwitch(lookup: Lookup): VElement {
  return h(
    'div',
    { class: 'languages', role: 'group', 'aria-label': lookup.words.page.languages },
    LANGUAGES.map((language) =>
      h(
        'button',
        {
          type: 'button',
          class: 'language',
          lang: language,
          'data-action': 'language',
          'data-language': language,
          'aria-pressed': language === lookup.language ? 'true' : 'false',
        },
        wordsOf(language).languageName,
      ),
    ),
  );
}

/**
 * A whole page: the bar every page has, the list of its sections, what the route names, and
 * what the page rests on. A press on a jump (`data-action="jump"`) moves to the section its
 * `data-target` names, or to the text when it names none. Only the pages of Learning read the
 * learner; without one, they show someone who has answered nothing, at the time the file was
 * written.
 */
export function pageView(lookup: Lookup, asked: Route, learner?: Learner): VElement {
  const { data, words } = lookup;
  const route = shown(lookup, asked);
  const text = h(
    'main',
    { tabindex: -1 },
    main(
      lookup,
      route,
      learner ?? { progress: EMPTY_PROGRESS, now: data.generatedAt, kept: false },
    ),
  );
  const learning = route.page === 'learn' || route.page === 'question';
  const wiki = route.page === 'wiki';
  const hasWiki = wikiOf(lookup) !== undefined;
  return h(
    'div',
    { class: 'page', 'data-page': route.page, lang: lookup.language },
    h(
      'button',
      { class: 'skip', type: 'button', 'data-action': 'jump', 'data-target': '' },
      words.page.skip,
    ),
    h(
      'header',
      { class: 'bar' },
      // The name of the project, once and whole, with the name of the product under it (the
      // interviews of 2026-11-30: three names side by side, one cut short).
      h(
        'a',
        { class: 'brand', href: '#/' },
        icon('atlas'),
        h(
          'span',
          { class: 'brand__words' },
          h(
            'span',
            {
              class: 'brand__name',
              'data-project-name': true,
              title: projectName(lookup),
              // The project the documents describe is a record, said with its status (M11).
              ...(projectRecord(lookup) !== undefined && {
                'data-ref': projectRecord(lookup)?.id,
                'data-status': projectRecord(lookup)?.status,
              }),
            },
            projectName(lookup),
          ),
          h('span', { class: 'brand__tagline' }, words.page.product),
        ),
      ),
      // The modes of the explorer. The pages of Learning belong to the second, every other
      // page to the first.
      h(
        'nav',
        { class: 'modes', 'aria-label': words.page.modes },
        hasWiki &&
          h(
            'a',
            {
              class: 'mode',
              href: hrefOf({ page: 'wiki', id: wikiOf(lookup)?.pages[0]?.id ?? 'overview' }),
              'data-mode': 'wiki',
              'aria-current': wiki && 'true',
            },
            words.page.wiki,
          ),
        h(
          'a',
          {
            class: 'mode',
            href: hrefOf({ page: 'overview' }),
            'data-mode': 'explore',
            'aria-current': !learning && !wiki && 'true',
          },
          words.page.explore,
        ),
        h(
          'a',
          {
            class: 'mode',
            href: hrefOf({ page: 'learn' }),
            'data-mode': 'learn',
            'aria-current': learning && 'true',
          },
          words.page.learn,
        ),
      ),
      // The projects of the server, when it serves several (ADR 0083).
      projectSwitch(lookup),
      h(
        'form',
        { class: 'search', role: 'search', 'data-action': 'search' },
        h('input', {
          type: 'search',
          name: 'q',
          'aria-label': words.page.searchLabel,
          placeholder: words.page.searchPlaceholder,
          value: route.page === 'search' ? route.query : '',
          autocomplete: 'off',
        }),
        h('button', { type: 'submit' }, icon('search'), words.page.searchButton),
      ),
      languageSwitch(lookup),
    ),
    freshnessView(lookup),
    h(
      'div',
      { class: wiki ? 'shell shell--wiki' : 'shell' },
      wiki ? wikiNav(lookup, route.id) : sectionList(words, text),
      h(
        'div',
        { class: 'column' },
        text,
        h(
          'footer',
          { 'data-section': 'footer' },
          !wiki && [h('p', { class: 'label' }, words.page.key), keyView(words)],
          h('p', {}, wiki ? words.wiki.footer : words.page.footer),
          h(
            'p',
            {},
            words.page.written(data.generatedAt),
            data.evidenceText === undefined ? words.page.metadataOnly : words.page.withEvidenceText,
          ),
        ),
      ),
    ),
  );
}
