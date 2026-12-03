import type { AssertionRecord, ClaimRecord, EntityRecord } from './data.ts';
import type { Lookup } from './lookup.ts';
import { partsOf } from './model.ts';
import { environmentRule, placesOf, type Environment, type Family, type Place } from './places.ts';

/**
 * An entity set beside itself in the other environments of its family. Nothing here is worked
 * out from what a value means: a cell lists the records that say what sets the entity in one
 * environment, found by following what it refers to and what it depends on, each with its own
 * status and evidence. Where the records of two cells read differently, the row says so.
 */
export interface Setting {
  /** The entity whose claims these are: the one compared, or one it leads to. */
  readonly entity: EntityRecord;
  readonly claims: readonly ClaimRecord[];
  /** How many steps from the entity compared. */
  readonly depth: number;
  /** The relationship it was reached by: `depends_on` when what came before takes its value from it. */
  readonly reachedBy: 'references' | 'depends_on' | undefined;
  /** True when the walk goes no further from it. */
  readonly last: boolean;
}

/**
 * What the records of one environment come to, for a setting that something supplies a value to
 * in some environment of the family (a variable, what refers to one):
 *
 * - `set`: a record of this environment supplies it, and the walk ends there (the line of a
 *   variable file, an argument that is a value);
 * - `default`: nothing of this environment supplies it; what is left is what its declaration
 *   says (the default of a variable), shown with the declaration and its evidence;
 * - `unset`: nothing of this environment supplies it and its declaration states nothing;
 * - `unknown`: nothing supplies it, and a record on the way says what it leads to is not known;
 * - `absent`: the environment does not declare it.
 *
 * Any other setting is `records`: the records are shown as they are. None of this applies a rule
 * of precedence: it says which records of the environment the walk found, and which it did not.
 */
export type CellState = 'set' | 'default' | 'unset' | 'unknown' | 'absent' | 'records';

export interface Cell {
  readonly environment: Environment;
  /** The entity in this environment, or nothing when it is not declared there. */
  readonly entity: EntityRecord | undefined;
  readonly settings: readonly Setting[];
  readonly state: CellState;
  /** For `set`: the records of this environment that supply it. */
  readonly setBy: readonly Setting[];
  /** For `default`, `unset` and `unknown`: the declaration the walk ended at. */
  readonly declaration: Setting | undefined;
  /** True when the entity is a declaration of this environment that nothing of it refers to. */
  readonly unused: boolean;
  /**
   * Of a cell of an environment that calls the module and passes it nothing: the default of the
   * module's declaration applies, which `declaration` is (the eighth interviews).
   */
  readonly fromModule?: boolean;
}

/**
 * Records that say why a row is as it is (ADR 0060), grouped by the entity they come from or lead
 * to and by their status: a decision it is decided by, an issue that affects it, the comment next
 * to the line that sets it. Each keeps its own status: a proposal is not a decision.
 */
export interface Reason {
  readonly entity: EntityRecord;
  readonly status: ClaimRecord['status'];
  readonly records: readonly AssertionRecord[];
}

export interface Row {
  /** What the row is: the entity's configuration path or name. */
  readonly label: string;
  /** The entity the row is about. */
  readonly entityId: string;
  readonly reasons: readonly Reason[];
  readonly cells: readonly Cell[];
  /**
   * True when the cells of the environments that declare it do not read the same once the
   * environment is taken out. An environment that does not declare it is in `absentIn`, not a
   * difference.
   */
  readonly differs: boolean;
  /** The environments of the family that do not declare it. */
  readonly absentIn: readonly Environment[];
}

export interface Comparison {
  readonly entity: EntityRecord;
  readonly family: Family;
  /** True when the entity is in a shared place that the environments call. */
  readonly shared: boolean;
  readonly rows: readonly Row[];
}

/** Steps followed from an entity to what sets it. */
const MAX_DEPTH = 4;
/** Rows of one comparison: the entity and its parts. */
export const MAX_ROWS = 60;
const FOLLOWED = new Set(['references', 'depends_on']);

/**
 * What sets an entity in one environment: the entity, then what it refers to and depends on,
 * breadth first, through configuration only, never into another environment.
 */
function settingsOf(
  lookup: Lookup,
  start: EntityRecord,
  allowed: (place: Place | undefined) => boolean,
): Setting[] {
  const places = placesOf(lookup);
  const settings: Setting[] = [];
  const seen = new Set([start.id]);
  let level: { entity: EntityRecord; reachedBy: Setting['reachedBy'] }[] = [
    { entity: start, reachedBy: undefined },
  ];
  for (let depth = 0; depth <= MAX_DEPTH && level.length > 0; depth += 1) {
    const next: typeof level = [];
    for (const { entity, reachedBy } of level) {
      let onward = 0;
      for (const edge of lookup.relationshipsOf(entity.id)) {
        if (edge.from !== entity.id || !FOLLOWED.has(edge.type)) continue;
        const other = lookup.entity(edge.to);
        if (!other || lookup.coreTypeOf(other.type) !== 'configuration') continue;
        if (!allowed(places.of(other.id))) continue;
        onward += 1;
        if (seen.has(edge.to) || depth === MAX_DEPTH) continue;
        seen.add(other.id);
        next.push({ entity: other, reachedBy: edge.type as Setting['reachedBy'] });
      }
      settings.push({
        entity,
        claims: lookup.claimsAbout(entity.id),
        depth,
        reachedBy,
        last: onward === 0,
      });
    }
    level = next;
  }
  return settings;
}

/** The claims a record makes about itself, as the first of their subjects. */
const ownClaims = (setting: Setting): ClaimRecord[] =>
  setting.claims.filter((claim) => claim.subjectIds[0] === setting.entity.id);
const confirmed = (claims: readonly ClaimRecord[]): ClaimRecord[] =>
  claims.filter((claim) => claim.status.startsWith('confirmed_'));

/** What the records of one environment come to (`CellState`), for a setting that can be supplied. */
function stateOf(
  settings: readonly Setting[],
  environment: Environment,
  placeOf: (entityId: string) => Place | undefined,
): Pick<Cell, 'state' | 'setBy' | 'declaration'> {
  const here = (setting: Setting): boolean =>
    placeOf(setting.entity.id)?.id === environment.place.id;
  const setBy = settings.filter(
    (setting) => setting.reachedBy === 'depends_on' && setting.last && here(setting),
  );
  if (setBy.length > 0) return { state: 'set', setBy, declaration: undefined };
  // The declaration the walk ended at, the furthest: in this environment before a shared one.
  const ends = settings.filter((setting) => setting.last);
  const deepest = Math.max(...ends.map((setting) => setting.depth));
  const furthest = ends.filter((setting) => setting.depth === deepest);
  const declaration = furthest.find(here) ?? furthest[0];
  if (settings.some((setting) => ownClaims(setting).some((claim) => claim.status === 'unknown'))) {
    return { state: 'unknown', setBy: [], declaration };
  }
  const said = declaration !== undefined && confirmed(ownClaims(declaration)).length > 0;
  return { state: said ? 'default' : 'unset', setBy: [], declaration };
}

/** The claims that show what a cell comes to: of what sets it, or of its declaration. */
export function decisiveClaims(cell: Cell): { setting: Setting; claim: ClaimRecord }[] {
  const from = cell.state === 'set' ? cell.setBy : cell.declaration ? [cell.declaration] : [];
  return from.flatMap((setting) =>
    ownClaims(setting)
      .filter((claim) => cell.state === 'unknown' || claim.status.startsWith('confirmed_'))
      .map((claim) => ({ setting, claim })),
  );
}

const escapeForPattern = (text: string): string => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * What the confirmed records of a cell say, with the path and the name of its environment taken
 * out, to tell whether two cells differ. Comments and other inferences are shown, not compared.
 * A cell with a state reads as its state and the claims that show it.
 */
function readingOf(cell: Cell): string {
  const { path } = cell.environment.place;
  const pattern = new RegExp(
    `${escapeForPattern(path)}|\\b${escapeForPattern(cell.environment.name)}\\b`,
    'g',
  );
  const claims =
    cell.state === 'records'
      ? cell.settings.flatMap((setting) => confirmed(setting.claims))
      : decisiveClaims(cell).map(({ claim }) => claim);
  return [cell.state, ...claims.map((claim) => claim.statement.replace(pattern, '*')).sort()].join(
    '\n',
  );
}

function familyOf(
  lookup: Lookup,
  entity: EntityRecord,
): { family: Family; shared: boolean } | undefined {
  const places = placesOf(lookup);
  const place = places.of(entity.id);
  if (!place) return undefined;
  const environment = places.environmentOf(place.id);
  const family = (of: Environment): Family | undefined =>
    places.families.find((candidate) => candidate.environments.includes(of));
  if (environment) {
    const found = family(environment);
    return found && { family: found, shared: false };
  }
  const shared = places.shared.find((candidate) => candidate.place.id === place.id);
  const first = shared?.usedBy[0];
  const found = first && family(first);
  if (!shared || !found) return undefined;
  return {
    family: {
      path: found.path,
      environments: found.environments.filter((env) => shared.usedBy.includes(env)),
    },
    shared: true,
  };
}

/**
 * The declaration of a module whose default applies in an environment that does not declare a
 * setting: the setting is an argument of a call of the module in another environment, or what one
 * refers to, the module's declaration takes its value from that argument, and the environment
 * calls the same module without it (the eighth interviews). As `internal/wiki` works it out.
 */
function moduleDefault(
  lookup: Lookup,
  present: readonly EntityRecord[],
  environment: Environment,
  sharedPlaces: ReadonlySet<string>,
): Setting | undefined {
  const places = placesOf(lookup);
  for (const entity of present) {
    const argumentIds = [
      entity.id,
      ...lookup
        .relationshipsOf(entity.id)
        .filter((edge) => edge.type === 'references' && edge.to === entity.id)
        .map((edge) => edge.from),
    ];
    for (const argument of argumentIds) {
      const edges = lookup.relationshipsOf(argument);
      const callId = edges
        .filter((edge) => edge.type === 'part_of' && edge.from === argument)
        .at(-1)?.to;
      const call = callId === undefined ? undefined : lookup.entity(callId);
      if (call === undefined || inEnvironment(lookup, call, environment) === undefined) continue;
      for (const edge of edges) {
        const declaration = lookup.entity(edge.from);
        if (edge.type !== 'depends_on' || edge.to !== argument || declaration === undefined)
          continue;
        const place = places.of(declaration.id);
        if (place === undefined || !sharedPlaces.has(place.id)) continue;
        const found: Setting = {
          entity: declaration,
          claims: lookup.claimsAbout(declaration.id),
          depth: 0,
          reachedBy: undefined,
          last: true,
        };
        if (confirmed(ownClaims(found)).length > 0) return found;
      }
    }
  }
  return undefined;
}

/** The entity in another environment of the family: itself, its counterpart, or nothing. */
function inEnvironment(
  lookup: Lookup,
  entity: EntityRecord,
  environment: Environment,
): EntityRecord | undefined {
  const places = placesOf(lookup);
  if (places.of(entity.id)?.id === environment.place.id) return entity;
  return places
    .counterparts(entity.id)
    .find((other) => places.of(other.id)?.id === environment.place.id);
}

/**
 * Whether nothing of an environment refers to a declaration of it: no record of the environment,
 * or of a place it shares, names it. Only for what nothing contains (a variable, not an argument).
 */
function isUnused(
  lookup: Lookup,
  entity: EntityRecord,
  environment: Environment,
  sharedPlaces: ReadonlySet<string>,
): boolean {
  const places = placesOf(lookup);
  const edges = lookup.relationshipsOf(entity.id);
  if (edges.some((edge) => edge.type === 'part_of' && edge.from === entity.id)) return false;
  return !edges.some((edge) => {
    if (edge.to !== entity.id || edge.type !== 'references') return false;
    const place = places.of(edge.from);
    return place !== undefined && (place.id === environment.place.id || sharedPlaces.has(place.id));
  });
}

/** Whether an entity can be compared across environments at all. */
export function isComparable(lookup: Lookup, entityId: string): boolean {
  const entity = lookup.entity(entityId);
  return entity !== undefined && familyOf(lookup, entity) !== undefined;
}

export function compareOf(lookup: Lookup, entityId: string): Comparison | undefined {
  const entity = lookup.entity(entityId);
  if (!entity) return undefined;
  const found = familyOf(lookup, entity);
  if (!found) return undefined;
  const { family, shared } = found;
  const places = placesOf(lookup);
  const sharedPlaces = new Set(places.shared.map((candidate) => candidate.place.id));

  const subjects = [
    entity,
    ...partsOf(lookup, entity.id)
      .map((part) => part.other)
      .filter((part) => lookup.coreTypeOf(part.type) === 'configuration')
      .sort((a, b) => ((a.configPath ?? a.name) < (b.configPath ?? b.name) ? -1 : 1)),
  ].slice(0, MAX_ROWS);

  const rows = subjects.map((subject): Row => {
    const walked = family.environments.map((environment) => {
      const here = shared ? subject : inEnvironment(lookup, subject, environment);
      const allowed = (place: Place | undefined): boolean =>
        place !== undefined && (place.id === environment.place.id || sharedPlaces.has(place.id));
      return { environment, here, settings: here ? settingsOf(lookup, here, allowed) : [] };
    });
    // A setting that something supplies in some environment has a state in each.
    const supplied = walked.some(({ settings }) =>
      settings.some((setting) => setting.reachedBy === 'depends_on'),
    );
    const present = walked.flatMap(({ here }) => (here === undefined ? [] : [here]));
    const cells = walked.map(({ environment, here, settings }): Cell => {
      const declared =
        here || !supplied ? undefined : moduleDefault(lookup, present, environment, sharedPlaces);
      if (declared !== undefined) {
        return {
          environment,
          entity: undefined,
          settings,
          state: 'default',
          setBy: [],
          declaration: declared,
          unused: false,
          fromModule: true,
        };
      }
      if (!here) {
        return {
          environment,
          entity: undefined,
          settings,
          state: 'absent',
          setBy: [],
          declaration: undefined,
          unused: false,
        };
      }
      const state = supplied
        ? stateOf(settings, environment, (id) => places.of(id))
        : { state: 'records' as const, setBy: [], declaration: undefined };
      return {
        environment,
        entity: here,
        settings,
        ...state,
        unused: supplied && !shared && isUnused(lookup, here, environment, sharedPlaces),
      };
    });
    const readings = new Set(cells.filter((cell) => cell.entity !== undefined).map(readingOf));
    return {
      label: subject === entity ? entity.name : (subject.configPath ?? subject.name),
      entityId: subject.id,
      reasons: reasonsOf(lookup, cells),
      cells,
      differs: readings.size > 1,
      // Not declared there, whether the module's default applies or nothing does.
      absentIn: cells.filter((cell) => cell.entity === undefined).map((cell) => cell.environment),
    };
  });
  return { entity, family, shared, rows };
}

/**
 * The settings of a family: each entity of its environments that nothing contains and that no
 * other such entity leads to (a variable, but not the line of a variable file that sets it),
 * once for all the environments that declare it, with the comparison of it.
 */
export function settingsOfFamily(lookup: Lookup, family: Family): Comparison[] {
  const places = placesOf(lookup);
  const inFamily = new Set(family.environments.map((environment) => environment.place.id));
  const first = family.environments[0];
  if (!first) return [];
  const candidates = lookup.data.index.entities.filter((entity) => {
    if (lookup.coreTypeOf(entity.type) !== 'configuration') return false;
    const place = places.of(entity.id);
    if (!place || !inFamily.has(place.id)) return false;
    return !lookup
      .relationshipsOf(entity.id)
      .some((edge) => edge.type === 'part_of' && edge.from === entity.id);
  });
  // What another candidate leads to is shown in that candidate's row.
  const reached = new Set<string>();
  for (const entity of candidates) {
    for (const edge of lookup.relationshipsOf(entity.id)) {
      if (edge.from === entity.id && FOLLOWED.has(edge.type)) reached.add(edge.to);
    }
  }
  const once = new Set<string>();
  const comparisons: Comparison[] = [];
  for (const entity of candidates) {
    if (reached.has(entity.id)) continue;
    const key =
      [entity.id, ...places.counterparts(entity.id).map((other) => other.id)].sort()[0] ??
      entity.id;
    if (once.has(key)) continue;
    once.add(key);
    const comparison = compareOf(lookup, entity.id);
    if (comparison) comparisons.push({ ...comparison, rows: comparison.rows.slice(0, 1) });
  }
  return comparisons.sort((a, b) => {
    const partial =
      Number((a.rows[0]?.absentIn.length ?? 0) > 0) - Number((b.rows[0]?.absentIn.length ?? 0) > 0);
    if (partial !== 0) return partial;
    const differs = Number(b.rows[0]?.differs ?? false) - Number(a.rows[0]?.differs ?? false);
    if (differs !== 0) return differs;
    return a.entity.name < b.entity.name ? -1 : a.entity.name > b.entity.name ? 1 : 0;
  });
}

/** Relationships from what a row is about to what says why it is so. */
const REASON_FROM = new Set(['decided_by', 'justified_by', 'satisfies', 'constrained_by']);
/** Relationships to what a row is about from what says why, or asks to change it. */
const REASON_TO = new Set(['affects', 'contradicts']);
/** Kinds of entity whose `references` to a setting say something of why it is so. */
const REASON_KINDS = new Set(['decision', 'requirement', 'issue', 'risk', 'constraint']);
/** What an extractor writes before the text of a comment next to a value (ADR 0024). */
export const COMMENT_OPENING = 'A comment on ';

/**
 * The records that say why the cells of a row are as they are: of the entities of every cell,
 * and of what refers to them (the property that reads a variable), never worked out.
 */
export function reasonsOf(lookup: Lookup, cells: readonly Cell[]): Reason[] {
  const related: string[] = [];
  const setters: string[] = [];
  for (const cell of cells) {
    if (cell.entity) related.push(cell.entity.id);
    for (const setting of cell.settings) related.push(setting.entity.id);
    for (const setting of cell.setBy) setters.push(setting.entity.id);
    if (cell.declaration) related.push(cell.declaration.entity.id);
  }
  return reasonsAmong(lookup, related, setters);
}

/** The edges a value comes through, from a setting to what gives it its value (ADR 0105). */
const VALUE_EDGES = new Set(['references', 'depends_on']);

/**
 * A setting and the settings its value comes through (`references`, `depends_on`, between
 * configurations), apart from the setters: the ends of that chain a configuration depends on,
 * the lines that set a value. As `core.SettingChain` works it out (ADR 0171).
 */
export function settingChain(
  lookup: Lookup,
  id: string,
): { readonly related: string[]; readonly setters: string[] } {
  const isConfiguration = (entity: EntityRecord | undefined): boolean =>
    entity !== undefined && lookup.coreTypeOf(entity.type) === 'configuration';
  const chain = [id];
  const setters: string[] = [];
  for (let at = 0; at < chain.length; at += 1) {
    const current = chain[at] ?? '';
    let onward = false;
    let setBy = false;
    for (const edge of lookup.relationshipsOf(current)) {
      if (!VALUE_EDGES.has(edge.type)) continue;
      if (edge.from === current && isConfiguration(lookup.entity(edge.to))) {
        onward = true;
        if (!chain.includes(edge.to)) chain.push(edge.to);
      }
      if (
        edge.to === current &&
        edge.type === 'depends_on' &&
        isConfiguration(lookup.entity(edge.from))
      )
        setBy = true;
    }
    if (!onward && setBy && isConfiguration(lookup.entity(current))) setters.push(current);
  }
  return { related: chain.filter((member) => !setters.includes(member)), setters };
}

/**
 * The reasons of one setting (ADR 0171): of it and of the settings its value comes through, the
 * lines that set it as the setters. The command line says the same (`core.ReasonsOfSetting`):
 * a context, inspect and the wiki.
 */
export function reasonsOfSetting(lookup: Lookup, id: string): Reason[] {
  if (lookup.entity(id) === undefined) return [];
  const { related, setters } = settingChain(lookup, id);
  return reasonsAmong(lookup, related, setters);
}

/**
 * The records that say why some settings are as they are (`core.ReasonsOf`): of those entities
 * and of the configurations that refer to them. A comment counts only on a setter.
 */
function reasonsAmong(
  lookup: Lookup,
  relatedIds: readonly string[],
  setterIds: readonly string[],
): Reason[] {
  const related = new Set<string>(relatedIds);
  const setters = new Set<string>(setterIds);
  for (const id of [...related]) {
    for (const edge of lookup.relationshipsOf(id)) {
      if (edge.type !== 'references' || edge.to !== id) continue;
      const from = lookup.entity(edge.from);
      if (from && lookup.coreTypeOf(from.type) === 'configuration') related.add(from.id);
    }
  }
  for (const id of setters) related.add(id);
  const groups = new Map<
    string,
    { entity: EntityRecord; status: ClaimRecord['status']; records: AssertionRecord[] }
  >();
  const seen = new Set<string>();
  const add = (entity: EntityRecord | undefined, record: AssertionRecord): void => {
    if (!entity || seen.has(record.id)) return;
    seen.add(record.id);
    const key = `${entity.id}\n${record.status}`;
    const group = groups.get(key) ?? { entity, status: record.status, records: [] };
    group.records.push(record);
    groups.set(key, group);
  };
  for (const id of [...related].sort()) {
    for (const edge of lookup.relationshipsOf(id)) {
      if (edge.from === id && REASON_FROM.has(edge.type) && !related.has(edge.to)) {
        add(lookup.entity(edge.to), edge);
      } else if (edge.to === id && !related.has(edge.from)) {
        const from = lookup.entity(edge.from);
        const kind = from && lookup.coreTypeOf(from.type);
        if (
          REASON_TO.has(edge.type) ||
          (edge.type === 'references' && kind && REASON_KINDS.has(kind))
        ) {
          add(from, edge);
        }
      }
    }
    for (const claim of lookup.claimsAbout(id)) {
      const other = claim.subjectIds.find((subject) => !related.has(subject));
      if (other !== undefined) add(lookup.entity(other), claim);
      else if (setters.has(id) && claim.statement.startsWith(COMMENT_OPENING))
        add(lookup.entity(id), claim);
    }
  }
  return [...groups.values()];
}

/** A family of environments made of the variable files of one root (ADR 0060). */
export interface VariableFileFamily extends Family {
  readonly root: Place;
}

const variableFamilies = new WeakMap<object, VariableFileFamily[]>();

const lastSegment = (path: string): string => path.slice(path.lastIndexOf('/') + 1);
const directoryPart = (path: string): string => {
  const slash = path.lastIndexOf('/');
  return slash < 0 ? '.' : path.slice(0, slash);
};
const documentOf = (lookup: Lookup, entity: EntityRecord): string | undefined => {
  const evidenceId = entity.evidenceIds[0];
  return evidenceId === undefined ? undefined : lookup.evidenceRecord(evidenceId)?.locator.path;
};
const stageNames = new Set<string>(environmentRule.stageNames);
const environmentDirectories = new Set<string>(environmentRule.environmentDirectories);
/** The name of a file up to its first dot: `prod` of `prod.auto.values`. */
const stemOf = (file: string): string => lastSegment(file).split('.')[0] ?? file;
/** A document of values lies in the root, or in a directory directly under it. */
const besideOrUnder = (file: string, root: Place): boolean => {
  const directory = directoryPart(file);
  return directory === root.path || directoryPart(directory) === root.path;
};
/**
 * A document of values is the file of one environment when its name is a stage (`prod.*`) or it
 * lies in a directory of environments (`env/*`), by the rule of `environmentRule`. Any other
 * (one named for the tool, read in every run) is not.
 */
const ofAnEnvironment = (file: string): boolean =>
  stageNames.has(stemOf(file).toLowerCase()) ||
  environmentDirectories.has(lastSegment(directoryPart(file)).toLowerCase());

/**
 * The roots that a file of values per environment is applied to: a root whose declarations
 * depend on what two or more documents of their own set, documents that lie in the root or
 * directly under it and are each the file of an environment (ADR 0060). Nothing here names a
 * tool: a document of values is one that sets what a declaration of another document reads.
 */
export function variableFileFamiliesOf(lookup: Lookup): VariableFileFamily[] {
  const known = variableFamilies.get(lookup.data);
  if (known) return known;
  const places = placesOf(lookup);
  const byRoot = new Map<string, { root: Place; files: Map<string, number> }>();
  for (const edge of lookup.data.index.relationships) {
    if (edge.type !== 'depends_on') continue;
    const from = lookup.entity(edge.from);
    const to = lookup.entity(edge.to);
    if (!from || !to) continue;
    if (lookup.coreTypeOf(from.type) !== 'configuration') continue;
    if (lookup.coreTypeOf(to.type) !== 'configuration') continue;
    const file = documentOf(lookup, to);
    const root = places.of(from.id);
    if (file === undefined || !root || !besideOrUnder(file, root) || !ofAnEnvironment(file))
      continue;
    if (places.environmentOf(root.id) || documentOf(lookup, from) === file) continue;
    const entry = byRoot.get(root.id) ?? { root, files: new Map<string, number>() };
    entry.files.set(file, (entry.files.get(file) ?? 0) + 1);
    byRoot.set(root.id, entry);
  }
  const families: VariableFileFamily[] = [];
  for (const { root, files } of byRoot.values()) {
    if (files.size < 2) continue;
    const paths = [...files.keys()].sort();
    const directories = new Set(paths.map(directoryPart));
    const path =
      directories.size === 1 ? (paths[0] ? directoryPart(paths[0]) : root.path) : root.path;
    const stems = paths.map(stemOf);
    const names = new Set(stems).size === stems.length ? stems : paths;
    families.push({
      path,
      root,
      environments: paths.map((file, i) => ({
        place: { id: `${root.sourceId}\n${file}`, sourceId: root.sourceId, path: file },
        family: path,
        name: names[i] ?? file,
        entities: files.get(file) ?? 0,
        resources: 0,
        uses: [root],
      })),
    });
  }
  families.sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0));
  variableFamilies.set(lookup.data, families);
  return families;
}

/**
 * The settings of a family of variable files: each variable of the root that a file of the family
 * sets, with what sets it in each environment: the line of its file (`set`, with the line of a
 * file read in every run when there is one), or nothing, and what its declaration says.
 */
export function settingsOfVariableFamily(lookup: Lookup, family: VariableFileFamily): Comparison[] {
  const places = placesOf(lookup);
  const files = new Map(
    family.environments.map((environment) => [environment.place.path, environment]),
  );
  const variables = new Map<string, EntityRecord>();
  for (const edge of lookup.data.index.relationships) {
    if (edge.type !== 'depends_on') continue;
    const from = lookup.entity(edge.from);
    const to = lookup.entity(edge.to);
    if (!from || !to || places.of(from.id)?.id !== family.root.id) continue;
    const file = documentOf(lookup, to);
    if (file !== undefined && files.has(file)) variables.set(from.id, from);
  }
  const settingOf = (entity: EntityRecord, depth: number): Setting => ({
    entity,
    claims: lookup.claimsAbout(entity.id),
    depth,
    reachedBy: depth === 0 ? undefined : 'depends_on',
    last: depth > 0,
  });
  const comparisons = [...variables.values()].map((variable): Comparison => {
    const assignments = lookup
      .relationshipsOf(variable.id)
      .filter((edge) => edge.type === 'depends_on' && edge.from === variable.id)
      .flatMap((edge) => lookup.entity(edge.to) ?? []);
    const cells = family.environments.map((environment): Cell => {
      const own = assignments.filter(
        (entity) => documentOf(lookup, entity) === environment.place.path,
      );
      const always = assignments.filter((entity) => {
        const file = documentOf(lookup, entity);
        return (
          file !== undefined &&
          !files.has(file) &&
          besideOrUnder(file, family.root) &&
          !ofAnEnvironment(file)
        );
      });
      const setBy = [...own, ...always].map((entity) => settingOf(entity, 1));
      const declared = settingOf(variable, 0);
      const settings = [declared, ...setBy];
      if (setBy.length > 0) {
        return {
          environment,
          entity: variable,
          settings,
          state: 'set',
          setBy,
          declaration: undefined,
          unused: false,
        };
      }
      const said = confirmed(ownClaims(declared)).length > 0;
      return {
        environment,
        entity: variable,
        settings: [{ ...declared, last: true }],
        state: said ? 'default' : 'unset',
        setBy: [],
        declaration: { ...declared, last: true },
        unused: false,
      };
    });
    const readings = new Set(cells.map(readingOf));
    const row: Row = {
      label: variable.name,
      entityId: variable.id,
      reasons: reasonsOf(lookup, cells),
      cells,
      differs: readings.size > 1,
      absentIn: [],
    };
    return { entity: variable, family, shared: true, rows: [row] };
  });
  return comparisons.sort((a, b) => {
    const differs = Number(b.rows[0]?.differs ?? false) - Number(a.rows[0]?.differs ?? false);
    if (differs !== 0) return differs;
    return a.entity.name < b.entity.name ? -1 : a.entity.name > b.entity.name ? 1 : 0;
  });
}
