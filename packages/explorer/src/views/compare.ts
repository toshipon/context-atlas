import {
  compareOf,
  decisiveClaims,
  settingsOfFamily,
  settingsOfVariableFamily,
  variableFileFamiliesOf,
  type Cell,
  type Comparison,
  type Row,
} from '../compare.ts';
import type { Words } from '../i18n/index.ts';
import type { Lookup } from '../lookup.ts';
import { placesOf, type Place } from '../places.ts';
import { hrefOf } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import {
  boundedList,
  claimLine,
  entityRef,
  headView,
  recordLine,
  sectionView,
  staleNote,
  statementView,
} from './common.ts';

/**
 * The value a statement of a setting states, as `internal/wiki` reads it: `1` of "replicas is 1 in
 * envs/dev/values." and `false` of "var.enabled defaults to false.".
 */
const VALUE_STATED = /^\S+ (?:is|defaults to) (.+?)(?: in \S+)?\.$/;

/**
 * A claim of a cell said by its value, the file and the lines it is set at beside it as for every
 * statement (2026-11-30 interview); a claim of another form as it is.
 */
function valueLine(
  lookup: Lookup,
  claim: Cell['settings'][number]['claims'][number],
  aboutId: string,
): VElement {
  const value = VALUE_STATED.exec(claim.statement)?.[1];
  if (value === undefined) return claimLine(lookup, claim, aboutId);
  return statementView(
    lookup,
    claim,
    h('code', { class: 'setting-value', 'data-value': true }, value),
  );
}

/** Claims shown in one cell of the table of a family. Its row's page shows all of them. */
const CLAIMS_IN_A_CELL = 3;
/** Settings listed on the page of a family. */
const SETTINGS_LISTED = 200;

/**
 * A cell: what the records of this environment come to, when the setting is one that something
 * supplies (set here, or not set here and what its declaration says, with the declaration), then
 * what the entity in this environment leads to and the entity itself, each with the claims about
 * it as statements, with their status and where their evidence is. In brief, only what shows the
 * state, or the first confirmed claims.
 */
function cellView(lookup: Lookup, cell: Cell, brief: boolean): Child {
  const { words } = lookup;
  if (cell.fromModule === true && cell.declaration !== undefined) {
    const declaration = cell.declaration;
    return [
      h(
        'p',
        { class: 'state', 'data-cell-state': cell.state, 'data-from-module': true },
        words.compare.moduleDefault,
        ' ',
        entityRef(words, declaration.entity, lookup),
      ),
      decisiveClaims(cell).map(({ claim }) =>
        h('div', { class: 'setting' }, valueLine(lookup, claim, declaration.entity.id)),
      ),
    ];
  }
  if (!cell.entity) return h('p', { class: 'notice', 'data-absent': true }, words.compare.absent);
  const line = (
    setting: Cell['settings'][number],
    claim: Cell['settings'][number]['claims'][number],
  ) =>
    h(
      'div',
      { class: 'setting', 'data-depth': setting.depth },
      setting.depth > 0 &&
        !brief &&
        h('span', { class: 'via' }, words.compare.via, entityRef(words, setting.entity)),
      valueLine(lookup, claim, setting.entity.id),
    );
  const stated = cell.state !== 'records';
  const decisive = stated ? decisiveClaims(cell) : [];
  const head = stated && [
    h(
      'p',
      { class: 'state', 'data-cell-state': cell.state },
      cell.state === 'set' && words.compare.setHere,
      cell.state === 'default' && words.compare.notSetDefault,
      cell.state === 'unset' && words.compare.notSetNothing,
      cell.state === 'unknown' && words.compare.notKnown,
      (cell.state === 'default' || cell.state === 'unset' || cell.state === 'unknown') &&
        cell.declaration && [' ', entityRef(words, cell.declaration.entity, lookup)],
    ),
    decisive.map(({ setting, claim }) => line(setting, claim)),
    cell.unused && h('p', { class: 'notice', 'data-unused': true }, words.compare.unused),
  ];
  // What the walk reached last first: the line of a variable file before the default of the
  // variable it sets. No rule of precedence is applied; the order only puts it in view.
  const settings = [...cell.settings].sort((a, b) => b.depth - a.depth);
  const claims = settings.flatMap((setting) =>
    setting.claims
      .filter((claim) => !brief || claim.status.startsWith('confirmed_'))
      .map((claim) => ({ setting, claim })),
  );
  if (brief && stated) return head;
  const shown = brief ? claims.slice(0, CLAIMS_IN_A_CELL) : claims;
  return [
    !brief && h('p', {}, entityRef(words, cell.entity)),
    head,
    stated && shown.length > 0 && h('p', { class: 'meaning' }, words.compare.allRecords),
    !stated && shown.length === 0 && h('p', { class: 'notice' }, words.compare.noClaim),
    shown.map(({ setting, claim }) => line(setting, claim)),
    brief &&
      claims.length > shown.length &&
      h('p', { class: 'notice' }, words.compare.moreOnPage(claims.length - shown.length)),
  ];
}

/** The records that say why a row is as it is, each with its status; or that none does. */
function reasonsView(lookup: Lookup, row: Row): Child {
  const { words } = lookup;
  if (row.reasons.length === 0) {
    return (
      row.differs && h('p', { class: 'notice', 'data-no-reason': true }, words.compare.noReason)
    );
  }
  return h(
    'div',
    { class: 'reasons', 'data-reasons': row.reasons.length },
    h('p', { class: 'label' }, words.compare.reasons),
    row.reasons.map((reason) =>
      h(
        'div',
        { class: 'reason', 'data-reason': reason.entity.id, 'data-status': reason.status },
        reason.records.map((record) => [recordLine(lookup, record), staleNote(lookup, record.id)]),
      ),
    ),
  );
}

function rowView(lookup: Lookup, row: Row, brief: boolean, link?: string): VElement {
  return h(
    'tr',
    {
      'data-row': row.label,
      'data-row-entity': row.entityId,
      'data-differs': String(row.differs),
    },
    h(
      'th',
      { class: 'setting-name' },
      link !== undefined ? h('a', { href: link }, row.label) : row.label,
      row.differs && [
        ' ',
        h('span', { class: 'chip', 'data-differs-mark': true }, lookup.words.compare.differs),
      ],
      row.absentIn.length > 0 && [
        ' ',
        h(
          'span',
          { class: 'chip', 'data-only-in': true },
          lookup.words.compare.onlyIn(
            row.cells
              .filter((cell) => cell.entity !== undefined)
              .map((cell) => cell.environment.name),
          ),
        ),
      ],
      reasonsView(lookup, row),
    ),
    row.cells.map((cell) =>
      h(
        'td',
        { 'data-environment': cell.environment.place.path, 'data-state': cell.state },
        cellView(lookup, cell, brief),
      ),
    ),
  );
}

function tableView(
  lookup: Lookup,
  comparison: Comparison,
  rows: readonly { row: Row; link?: string }[],
  brief: boolean,
): VElement {
  const places = placesOf(lookup);
  return h(
    'div',
    { class: 'table-wrap' },
    h(
      'table',
      { class: 'compare' },
      h(
        'thead',
        {},
        h(
          'tr',
          {},
          h('th', {}, lookup.words.compare.setting),
          comparison.family.environments.map((environment) =>
            h(
              'th',
              { 'data-environment': environment.place.path },
              environment.name,
              ' ',
              h('code', { class: 'place' }, places.label(environment.place)),
            ),
          ),
        ),
      ),
      h(
        'tbody',
        {},
        rows.map(({ row, link }) => rowView(lookup, row, brief, link)),
      ),
    ),
  );
}

/**
 * The files of values in the directories of these environments that no source reads (ADR 0084),
 * said above a table whose cells would otherwise say "not set" of what they may set.
 */
export function unreadValueFilesView(lookup: Lookup, places: readonly Place[]): Child {
  const files = (lookup.data.unreadValueFiles ?? []).filter((file) =>
    places.some(
      (place) =>
        place.sourceId === file.sourceId &&
        (place.path === '.' || file.path.startsWith(`${place.path}/`)),
    ),
  );
  if (files.length === 0) return null;
  return h(
    'div',
    { class: 'callout', role: 'alert', 'data-unread-value-files': files.length },
    h(
      'div',
      {},
      h('p', {}, h('strong', {}, lookup.words.compare.unreadValueFiles(files.length))),
      h(
        'ul',
        { class: 'list' },
        files.map((file) => h('li', {}, h('code', {}, file.path))),
      ),
    ),
  );
}

export function compareView(lookup: Lookup, entityId: string): VElement {
  const { words } = lookup;
  const entity = lookup.entity(entityId);
  const comparison = entity && compareOf(lookup, entityId);
  if (!entity || !comparison) {
    return headView(
      'compare',
      words.compare.titleOnly,
      h('p', { class: 'notice' }, words.compare.nothing),
      entity && h('p', {}, entityRef(words, entity, lookup)),
    );
  }
  const differing = comparison.rows.filter((row) => row.differs).length;
  const partial = comparison.rows.filter((row) => row.absentIn.length > 0).length;
  return headView(
    'compare',
    words.compare.title(entity.name),
    h(
      'p',
      {},
      entityRef(words, entity, lookup),
      comparison.shared
        ? words.compare.shared(comparison.family.path)
        : words.compare.inEach(comparison.family.path),
    ),
    unreadValueFilesView(
      lookup,
      comparison.family.environments.map((environment) => environment.place),
    ),
    explainedView(words),
    h(
      'p',
      { class: 'notice', 'data-differing': differing },
      words.compare.differing(differing, comparison.rows.length),
      partial > 0 && [' ', words.compare.partialRows(partial)],
    ),
    tableView(
      lookup,
      comparison,
      comparison.rows.map((row) => ({ row })),
      false,
    ),
  );
}

/**
 * How to read the cells, folded: it is long, and a reader needs it once (the interviews of
 * 2026-11-30: a paragraph of 400 characters above every table).
 */
function explainedView(words: Words): VElement {
  return h(
    'details',
    { class: 'explained', 'data-explained': true },
    h('summary', {}, words.compare.howToRead),
    words.compare.explained
      .split(/(?<=[。.])\s*/u)
      .filter((sentence) => sentence !== '')
      .reduce<string[][]>((paragraphs, sentence, at) => {
        if (at % 3 === 0) paragraphs.push([]);
        paragraphs[paragraphs.length - 1]?.push(sentence);
        return paragraphs;
      }, [])
      .map((sentences) => h('p', { class: 'meaning' }, sentences.join(' ').replace(/。 /gu, '。'))),
  );
}

/** The settings of a family of environments: every variable once, those that differ first. */
export function environmentsView(lookup: Lookup, path: string): VElement {
  const { words } = lookup;
  const places = placesOf(lookup);
  // `#/environments` with one family is that family's comparison (ADR 0084).
  const named = path === '' ? onlyFamily(lookup) : path;
  const family = places.families.find((candidate) => candidate.path === named);
  if (!family) {
    const files = variableFileFamiliesOf(lookup).find((candidate) => candidate.path === named);
    return files ? variableFamilyView(lookup, files) : guidanceView(lookup, path);
  }
  const settings = settingsOfFamily(lookup, family);
  const inEvery = settings.filter((comparison) => comparison.rows[0]?.absentIn.length === 0);
  const inSome = settings.filter((comparison) => (comparison.rows[0]?.absentIn.length ?? 0) > 0);
  const differing = inEvery.filter((comparison) => comparison.rows[0]?.differs === true).length;
  const first = settings[0];
  const listed = (comparisons: readonly Comparison[]) =>
    comparisons.slice(0, SETTINGS_LISTED).flatMap((comparison) => {
      const row = comparison.rows[0];
      return row ? [{ row, link: hrefOf({ page: 'compare', id: comparison.entity.id }) }] : [];
    });
  return headView(
    'environments',
    words.compare.title(family.path),
    h(
      'p',
      { class: 'meaning' },
      words.compare.familyMeaning(family.environments.map((environment) => environment.name)),
    ),
    unreadValueFilesView(
      lookup,
      family.environments.map((environment) => environment.place),
    ),
    explainedView(words),
    h(
      'p',
      { class: 'notice', 'data-differing': differing },
      words.compare.settingsCount(inEvery.length, differing, inSome.length),
    ),
    !first && h('p', { class: 'notice' }, words.compare.noSettings),
    first &&
      sectionView(
        'in-every',
        words.compare.inEvery,
        inEvery.length > 0
          ? tableView(lookup, first, listed(inEvery), true)
          : h('p', { class: 'notice' }, words.compare.noneInEvery),
        inEvery.length > SETTINGS_LISTED &&
          h('p', { class: 'notice' }, words.compare.moreSettings(inEvery.length - SETTINGS_LISTED)),
      ),
    inSome.length > 0 &&
      first &&
      sectionView(
        'only-in-some',
        words.compare.onlyInSome,
        h('p', { class: 'meaning' }, words.compare.onlyInSomeMeaning),
        tableView(lookup, first, listed(inSome), true),
        inSome.length > SETTINGS_LISTED &&
          h('p', { class: 'notice' }, words.compare.moreSettings(inSome.length - SETTINGS_LISTED)),
      ),
    apartView(lookup),
  );
}

/**
 * The roots of the architecture that are not environments, each with the rule that left it out
 * (ADR 0091): the reason is the rule, never what the directory is for.
 */
export function apartView(lookup: Lookup): VElement | null {
  const places = placesOf(lookup);
  const apart = (lookup.data.architecture?.environments ?? []).flatMap((root) => {
    const reason = places.apartReason(root.sourceId, root.path);
    return reason === undefined ? [] : [{ root, reason }];
  });
  if (apart.length === 0) return null;
  const { words } = lookup;
  return sectionView(
    'apart',
    words.compare.apartTitle,
    h(
      'ul',
      { class: 'list' },
      apart.map(({ root, reason }) =>
        h(
          'li',
          { 'data-apart': root.path, 'data-reason': reason },
          h(
            'a',
            {
              href: hrefOf({ page: 'architecture', environment: root.id }),
              'data-wiki-root': root.path,
            },
            h('code', {}, root.path),
          ),
          words.wiki.colon,
          words.compare.apartReason[reason],
        ),
      ),
    ),
  );
}

/** The variables of a root applied with a variable file per environment (ADR 0060). */
function variableFamilyView(
  lookup: Lookup,
  family: ReturnType<typeof variableFileFamiliesOf>[number],
): VElement {
  const { words } = lookup;
  const settings = settingsOfVariableFamily(lookup, family);
  const differing = settings.filter((comparison) => comparison.rows[0]?.differs === true).length;
  const first = settings[0];
  return headView(
    'environments',
    words.compare.title(family.path),
    h(
      'p',
      { class: 'meaning' },
      words.compare.variableFamilyMeaning(
        family.environments.map((environment) => environment.name),
        placesOf(lookup).label(family.root),
      ),
    ),
    explainedView(words),
    h(
      'p',
      { class: 'notice', 'data-differing': differing },
      words.compare.variableSettingsCount(settings.length, differing),
    ),
    first
      ? tableView(
          lookup,
          first,
          settings.slice(0, SETTINGS_LISTED).flatMap((comparison) => {
            const row = comparison.rows[0];
            return row ? [{ row, link: hrefOf({ page: 'entity', id: comparison.entity.id }) }] : [];
          }),
          true,
        )
      : h('p', { class: 'notice' }, words.compare.noSettings),
  );
}

/** The families of environments of the project, by directories and by files of values. */
function familyPaths(lookup: Lookup): string[] {
  return [
    ...placesOf(lookup).families.map((family) => family.path),
    ...variableFileFamiliesOf(lookup).map((family) => family.path),
  ];
}

/** The one family of the project, or '' when there are none or several. */
function onlyFamily(lookup: Lookup): string {
  const families = familyPaths(lookup);
  return families.length === 1 ? (families[0] ?? '') : '';
}

/**
 * A page of environments with no family to show: what the explorer takes for environments, how
 * to lay out files or name them to get a comparison, and the families there are (ADR 0060).
 */
function guidanceView(lookup: Lookup, path: string): VElement {
  const { words } = lookup;
  const families = familyPaths(lookup);
  return headView(
    'environments',
    words.compare.titleOnly,
    path !== '' && h('p', { class: 'notice' }, words.compare.noFamily),
    families.length === 0 && h('p', { class: 'notice' }, words.compare.noFamilies),
    families.length > 0 &&
      h(
        'div',
        {},
        h('p', { class: 'label' }, words.compare.familiesHere),
        h(
          'ul',
          { class: 'list' },
          families.map((family) =>
            h(
              'li',
              {},
              h(
                'a',
                { href: hrefOf({ page: 'environments', family }), 'data-family-link': family },
                family,
              ),
            ),
          ),
        ),
      ),
    sectionView(
      'guidance',
      words.compare.howTitle,
      h(
        'ul',
        { class: 'list', 'data-guidance': true },
        h('li', {}, words.compare.howDirectories),
        h('li', {}, words.compare.howVariableFiles),
        h('li', {}, words.compare.howConfiguration),
      ),
    ),
  );
}

/** On the page of an entity: the same entity in the other environments, and the way to compare. */
export function otherEnvironmentsSection(lookup: Lookup, entityId: string): VElement | null {
  const comparison = compareOf(lookup, entityId);
  if (!comparison) return null;
  const { words } = lookup;
  const row = comparison.rows[0];
  return sectionView(
    'environments',
    words.compare.otherEnvironments,
    h(
      'p',
      { class: 'meaning' },
      comparison.shared
        ? words.compare.sharedSection(comparison.family.environments.length, comparison.family.path)
        : words.compare.sameSection(comparison.family.path),
    ),
    row &&
      boundedList(words, row.cells, (cell) =>
        h(
          'div',
          { class: 'counterpart', 'data-environment': cell.environment.place.path },
          h('strong', {}, cell.environment.name),
          ' ',
          cell.entity
            ? entityRef(words, cell.entity)
            : cell.fromModule === true && cell.declaration !== undefined
              ? [
                  h(
                    'span',
                    { class: 'notice', 'data-from-module': true },
                    words.compare.moduleDefaultHere,
                  ),
                  ' ',
                  decisiveClaims(cell).map(({ claim }) =>
                    valueLine(lookup, claim, cell.declaration?.entity.id ?? ''),
                  ),
                ]
              : h('span', { class: 'notice' }, words.compare.notHere),
        ),
      ),
    h(
      'p',
      { class: 'more-link' },
      h(
        'a',
        { href: hrefOf({ page: 'compare', id: entityId }) },
        words.compare.compareRows(comparison.rows.length),
      ),
      row?.differs === true && [' ', h('span', { class: 'chip' }, words.compare.differs)],
    ),
  );
}

/**
 * On the page of a variable: its value in each environment, as `atlas impact` says it
 * (`environmentValues` of the data document, the ninth interviews): what sets it there, the
 * default it is set over, and the version an environment fetches the module at.
 */
export function environmentValuesSection(lookup: Lookup, entityId: string): VElement | null {
  const values = lookup.data.environmentValues?.[entityId];
  if (!values || values.length === 0) return null;
  const { words } = lookup;
  return sectionView(
    'environment-values',
    words.compare.valuesByEnvironment,
    h('p', { class: 'meaning' }, words.compare.valuesMeaning),
    h(
      'ul',
      { class: 'environment-values' },
      values.map((one) => {
        const shown = one.value === '' ? words.compare.valueNotShown : one.value;
        const notes = [
          one.overrides !== undefined && words.compare.overridesDefault(one.overrides),
          one.state === 'default' && one.ref !== undefined && words.compare.declaredHere,
          one.ref !== undefined && words.compare.fetches(one.ref),
        ].filter((note): note is string => typeof note === 'string');
        const setter = one.by === undefined ? undefined : lookup.entity(one.by);
        return h(
          'li',
          { 'data-environment': one.environment, 'data-state': one.state },
          h('strong', {}, one.environment),
          ' ',
          one.state === 'set'
            ? words.compare.setValue(shown)
            : one.state === 'default'
              ? words.compare.defaultValue(shown)
              : words.compare.valueNotKnown,
          setter !== undefined && [
            ' ',
            one.state === 'set' ? words.compare.setBy : words.compare.defaultOf,
            ' ',
            entityRef(words, setter, lookup),
          ],
          notes.length > 0 && words.compare.valueNotes(notes),
        );
      }),
    ),
  );
}
