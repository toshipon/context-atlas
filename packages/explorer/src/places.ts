import type { EntityRecord, WikiApartReason } from './data.ts';
import type { Lookup } from './lookup.ts';

/**
 * Where an entity is: the directory of the document its first evidence points into. Projects
 * that keep one directory per environment (or per stack, per account) have entities of the
 * same name in each, and a reader needs to tell them apart. The place is read from the
 * evidence, which every confirmed record has, and not from the form of an ID.
 */
export interface Place {
  /** The source and the directory, as one key. */
  readonly id: string;
  readonly sourceId: string;
  /** The directory, `.` for the root of the source. */
  readonly path: string;
}

/**
 * An environment is the root of what is applied on its own, beside others of its kind: a place
 * that holds configuration, that no other place calls into, that is not under a directory of
 * modules, that shows a sign of a root, and that shares most of what it declares with another
 * such place in the same directory (`environmentRule` says it in full, and ADR 0025). A shared
 * place is one a component of another place depends on, as an environment depends on the
 * modules it calls. Alike environments under one directory are a family (`azure/env`: dev,
 * stg, prod), and only within a family is one environment set against another. A project's
 * configuration (`environments` of the data document) can name the families instead.
 */
export interface Environment {
  readonly place: Place;
  /** The directory the environment is in, which names its family. */
  readonly family: string;
  /** The last part of its path: `prod`. */
  readonly name: string;
  /** Entities whose place this is. */
  readonly entities: number;
  /** Of them, resources and components. */
  readonly resources: number;
  /** Shared places this one calls into. */
  readonly uses: readonly Place[];
}

export interface SharedPlace {
  readonly place: Place;
  readonly entities: number;
  readonly resources: number;
  /** Environments that call into it, directly or through another shared place. */
  readonly usedBy: readonly Environment[];
}

export interface Family {
  /** What names the family: the directory its environments are in, or the configuration's name. */
  readonly path: string;
  readonly environments: readonly Environment[];
}

export interface Places {
  of(entityId: string): Place | undefined;
  /** The environment a place is, if it is one. */
  environmentOf(placeId: string): Environment | undefined;
  readonly environments: readonly Environment[];
  readonly shared: readonly SharedPlace[];
  readonly families: readonly Family[];
  /**
   * Roots beside a family of environments that share too little with any of them to be set
   * against one: applied on their own, as a CDN in front of every environment is.
   */
  readonly standalone: readonly Place[];
  /** Entities of the same kind and address in the other environments of the family. */
  counterparts(entityId: string): readonly EntityRecord[];
  /** The text that shows where an entity is: its path, with its source when there are many. */
  label(place: Place): string;
  /** True when more than one entity has this name, so that a name alone does not say which. */
  ambiguous(name: string): boolean;
  /** The entity that is the directory itself, when the index records one. */
  entityOf(place: Place): EntityRecord | undefined;
  /**
   * Why a directory of the source is not an environment, by the rule that left it out (ADR 0091):
   * the configuration of its source names others, it stands beside a family it shares too little
   * with, it is the root of its source, it is the only root of its directory, or it shows no sign
   * of a root. Nothing for an environment.
   */
  apartReason(sourceId: string, path: string): ApartReason | undefined;
}

/** Why a root is not an environment; `internal/wiki/environments.go` says the same. */
export type ApartReason = WikiApartReason;

const INFRASTRUCTURE = new Set(['resource', 'component', 'configuration']);
const CALLS = new Set(['component']);

/**
 * The rule for environments, as data. Names are compared in lower case, a segment of a path at a
 * time. None names a tool: they are how directories of a project are usually called.
 */
export const environmentRule = {
  /** A place with a segment of these names is a module, or in one: never an environment. */
  moduleDirectories: ['modules', 'module'],
  /** A place of one of these names is a stage, which is a sign of a root. */
  stageNames: [
    'dev',
    'develop',
    'development',
    'test',
    'testing',
    'qa',
    'int',
    'integration',
    'sit',
    'uat',
    'stg',
    'stage',
    'staging',
    'preprod',
    'pre-prod',
    'perf',
    'load',
    'prd',
    'prod',
    'production',
    'dr',
    'sandbox',
    'sbx',
    'demo',
  ],
  /** A place in a directory of one of these names is a sign of a root. */
  environmentDirectories: ['env', 'envs', 'environment', 'environments', 'live', 'stages'],
  /**
   * Two roots in one directory are alike when at least this share of the declarations of
   * either (its top-level records, by their address in the place) is declared by both.
   */
  alike: 0.5,
} as const;

const moduleDirectories = new Set<string>(environmentRule.moduleDirectories);
const stageNames = new Set<string>(environmentRule.stageNames);
const environmentDirectories = new Set<string>(environmentRule.environmentDirectories);

function directoryOf(path: string): string {
  const slash = path.lastIndexOf('/');
  return slash < 0 ? '.' : path.slice(0, slash);
}

const lastPart = (path: string): string => path.slice(path.lastIndexOf('/') + 1);

/**
 * Where an entity is in its place: its kind and its ID with the path of the place taken out,
 * when the ID names that path. The same entity in another environment has the same address.
 */
function addressIn(entity: EntityRecord, place: Place): string | undefined {
  const { path } = place;
  const colon = entity.id.indexOf(':');
  if (colon < 0) return undefined;
  const rest = entity.id.slice(colon + 1);
  if (rest !== path && !rest.startsWith(`${path}/`)) return undefined;
  return `${entity.id.slice(0, colon)}:${rest.slice(path.length)}`;
}

/**
 * The names of the environments of a family, from their paths: what is left when the segments
 * all of them begin and end with are taken out (`live/dev/app` and `live/prod/app` are dev and
 * prod), or the whole path when nothing would be left.
 */
export function environmentNames(paths: readonly string[]): string[] {
  const split = paths.map((path) => path.split('/'));
  const shortest = Math.min(...split.map((parts) => parts.length));
  const same = (at: (parts: string[]) => string | undefined): boolean =>
    split.every((parts) => at(parts) === at(split[0] ?? []));
  let start = 0;
  while (start < shortest - 1 && same((parts) => parts[start])) start += 1;
  let end = 0;
  while (end < shortest - 1 - start && same((parts) => parts[parts.length - 1 - end])) end += 1;
  return split.map((parts, i) => {
    const name = parts.slice(start, parts.length - end).join('/');
    return name === '' ? (paths[i] ?? '') : name;
  });
}

/** Groups of indices that are joined, directly or through others, by `joined`. */
function joinedGroups(count: number, joined: (i: number, j: number) => boolean): number[][] {
  const parent = Array.from({ length: count }, (_, i) => i);
  const find = (i: number): number => {
    let at = i;
    while (parent[at] !== at) at = parent[at] ?? at;
    return at;
  };
  for (let i = 0; i < count; i += 1) {
    for (let j = i + 1; j < count; j += 1) {
      if (!joined(i, j)) continue;
      const [first, second] = [find(i), find(j)].sort((x, y) => x - y);
      if (first !== undefined && second !== undefined && first !== second) parent[second] = first;
    }
  }
  const groups = new Map<number, number[]>();
  for (let i = 0; i < count; i += 1) groups.set(find(i), [...(groups.get(find(i)) ?? []), i]);
  return [...groups.values()];
}

// Keyed by the document, so that the lookups of one document in two languages share them.
const cache = new WeakMap<object, Places>();

/** The places of the document, worked out once per document. */
export function placesOf(lookup: Lookup): Places {
  const known = cache.get(lookup.data);
  if (known) return known;
  const built = buildPlaces(lookup);
  cache.set(lookup.data, built);
  return built;
}

function buildPlaces(lookup: Lookup): Places {
  const { index } = lookup.data;
  const manySources = index.sources.length > 1;
  const places = new Map<string, Place>();
  const placeOfEntity = new Map<string, Place>();
  const counts = new Map<string, { entities: number; resources: number; configuration: boolean }>();

  for (const entity of index.entities) {
    const evidenceId = entity.evidenceIds[0];
    const locator =
      evidenceId === undefined ? undefined : lookup.evidenceRecord(evidenceId)?.locator;
    if (!locator) continue;
    const path = directoryOf(locator.path);
    const id = `${locator.sourceId}\n${path}`;
    let place = places.get(id);
    if (!place) {
      place = { id, sourceId: locator.sourceId, path };
      places.set(id, place);
    }
    placeOfEntity.set(entity.id, place);
    const count = counts.get(id) ?? { entities: 0, resources: 0, configuration: false };
    const core = lookup.coreTypeOf(entity.type);
    count.entities += 1;
    if (core === 'resource' || core === 'component') count.resources += 1;
    if (core !== undefined && INFRASTRUCTURE.has(core)) count.configuration = true;
    counts.set(id, count);
  }

  // Which place calls into which: a component of one that depends on an entity of another.
  const calls = new Map<string, Set<string>>();
  for (const edge of index.relationships) {
    if (edge.type === 'part_of') continue;
    const from = lookup.entity(edge.from);
    const core = from && lookup.coreTypeOf(from.type);
    if (core === undefined || !CALLS.has(core)) continue;
    const source = placeOfEntity.get(edge.from);
    const target = placeOfEntity.get(edge.to);
    if (!source || !target || source.id === target.id) continue;
    const set = calls.get(source.id) ?? new Set<string>();
    set.add(target.id);
    calls.set(source.id, set);
  }
  const called = new Set([...calls.values()].flatMap((set) => [...set]));

  const byPath = (a: Place, b: Place): number => {
    if (a.sourceId !== b.sourceId) return a.sourceId < b.sourceId ? -1 : 1;
    if (a.path === b.path) return 0;
    return a.path < b.path ? -1 : 1;
  };
  const placeList = [...places.values()].sort(byPath);
  // Which places declare a component (a call, read or not), and which have values supplied to
  // their declarations from a document of their own (a variable file, a parameter file).
  const declaresCall = new Set<string>();
  const suppliesValues = new Set<string>();
  const documentOf = (entity: EntityRecord): string | undefined => {
    const evidenceId = entity.evidenceIds[0];
    return evidenceId === undefined ? undefined : lookup.evidenceRecord(evidenceId)?.locator.path;
  };
  for (const entity of index.entities) {
    const place = placeOfEntity.get(entity.id);
    if (place && lookup.coreTypeOf(entity.type) === 'component') declaresCall.add(place.id);
  }
  const contained = new Set<string>();
  for (const edge of index.relationships) {
    if (edge.type === 'part_of') {
      contained.add(edge.from);
      continue;
    }
    if (edge.type !== 'depends_on') continue;
    const from = lookup.entity(edge.from);
    const to = lookup.entity(edge.to);
    const place = placeOfEntity.get(edge.from);
    if (!from || !to || !place || placeOfEntity.get(edge.to)?.id !== place.id) continue;
    if (lookup.coreTypeOf(from.type) !== 'configuration') continue;
    if (lookup.coreTypeOf(to.type) !== 'configuration') continue;
    if (documentOf(from) !== documentOf(to)) suppliesValues.add(place.id);
  }
  const segments = (path: string): string[] => path.toLowerCase().split('/');
  const isRootLike = (place: Place): boolean => {
    const parts = segments(place.path);
    const name = parts[parts.length - 1] ?? '';
    const parent = parts[parts.length - 2];
    return (
      calls.has(place.id) ||
      declaresCall.has(place.id) ||
      suppliesValues.has(place.id) ||
      stageNames.has(name) ||
      (parent !== undefined && environmentDirectories.has(parent))
    );
  };
  // The families a configuration names. A source that names any has no other environment.
  const named = lookup.data.environments ?? {};
  const clusters: { path: string; places: Place[]; names: string[] }[] = [];
  for (const [sourceId, families] of Object.entries(named)) {
    for (const [name, paths] of Object.entries(families)) {
      const found = paths.flatMap((path) => places.get(`${sourceId}\n${path}`) ?? []);
      if (found.length < 2) continue;
      clusters.push({
        path: name,
        places: found,
        names: environmentNames(found.map((place) => place.path)),
      });
    }
  }
  // A root: configuration of its own, called by nothing, not in a directory of modules, and
  // with a sign of a root.
  const roots = placeList.filter(
    (place) =>
      !(place.sourceId in named) &&
      place.path !== '.' &&
      counts.get(place.id)?.configuration === true &&
      !called.has(place.id) &&
      !segments(place.path).some((part) => moduleDirectories.has(part)) &&
      isRootLike(place),
  );
  // What each root declares: its top-level records, by their address in the place.
  const declarations = new Map<string, Set<string>>();
  for (const entity of index.entities) {
    if (contained.has(entity.id)) continue;
    const place = placeOfEntity.get(entity.id);
    if (!place) continue;
    const key = addressIn(entity, place);
    if (key === undefined) continue;
    const set = declarations.get(place.id) ?? new Set<string>();
    set.add(key);
    declarations.set(place.id, set);
  }
  const alike = (a: Place, b: Place): boolean => {
    const first = declarations.get(a.id) ?? new Set<string>();
    const second = declarations.get(b.id) ?? new Set<string>();
    let both = 0;
    for (const key of first) if (second.has(key)) both += 1;
    const larger = Math.max(first.size, second.size);
    return larger > 0 && both / larger >= environmentRule.alike;
  };
  // Roots of one directory that are alike, directly or through another, are a family. A root
  // alike with none is applied on its own.
  const groups = new Map<string, Place[]>();
  for (const place of roots) {
    const key = `${place.sourceId}\n${directoryOf(place.path)}`;
    groups.set(key, [...(groups.get(key) ?? []), place]);
  }
  const standalone: Place[] = [];
  for (const members of groups.values()) {
    const found = joinedGroups(members.length, (i, j) => {
      const a = members[i];
      const b = members[j];
      return a !== undefined && b !== undefined && alike(a, b);
    }).map((indices) => indices.flatMap((i) => members[i] ?? []));
    const several = found.filter((group) => group.length > 1);
    for (const group of found) {
      if (group.length < 2) {
        // Named only beside environments, where a reader would look for it among them.
        if (several.length > 0) standalone.push(...group);
        continue;
      }
      const directory = directoryOf(group[0]?.path ?? '.');
      clusters.push({
        path:
          several.length > 1
            ? `${directory} (${group.map((place) => lastPart(place.path)).join(', ')})`
            : directory,
        places: group,
        names: group.map((place) => lastPart(place.path)),
      });
    }
  }
  const rootIds = new Set(roots.map((place) => place.id));
  const standaloneIds = new Set(standalone.map((place) => place.id));
  const apartReason = (sourceId: string, path: string): ApartReason | undefined => {
    const id = `${sourceId}\n${path}`;
    if (clusters.some((cluster) => cluster.places.some((place) => place.id === id)))
      return undefined;
    if (sourceId in named) return 'named';
    if (standaloneIds.has(id)) return 'standalone';
    if (path === '.') return 'source-root';
    if (rootIds.has(id)) return 'alone';
    return 'no-sign';
  };
  const environments: Environment[] = clusters.flatMap((cluster) =>
    cluster.places.map((place, i) => {
      const count = counts.get(place.id) ?? { entities: 0, resources: 0 };
      return {
        place,
        family: cluster.path,
        name: cluster.names[i] ?? lastPart(place.path),
        entities: count.entities,
        resources: count.resources,
        uses: [...(calls.get(place.id) ?? [])].flatMap((id) => places.get(id) ?? []).sort(byPath),
      };
    }),
  );
  const environmentByPlace = new Map(
    environments.map((environment) => [environment.place.id, environment]),
  );

  // What an environment reaches through the places it calls.
  const reachedBy = new Map<string, Environment[]>();
  for (const environment of environments) {
    const seen = new Set<string>();
    const queue = [...(calls.get(environment.place.id) ?? [])];
    while (queue.length > 0) {
      const id = queue.shift() ?? '';
      if (seen.has(id)) continue;
      seen.add(id);
      const list = reachedBy.get(id) ?? [];
      list.push(environment);
      reachedBy.set(id, list);
      queue.push(...(calls.get(id) ?? []));
    }
  }
  const shared: SharedPlace[] = placeList
    .filter((place) => reachedBy.has(place.id))
    .map((place) => {
      const count = counts.get(place.id) ?? { entities: 0, resources: 0 };
      return {
        place,
        entities: count.entities,
        resources: count.resources,
        usedBy: reachedBy.get(place.id) ?? [],
      };
    });

  const families: Family[] = clusters.map((cluster) => ({
    path: cluster.path,
    environments: environments.filter((environment) => cluster.places.includes(environment.place)),
  }));

  // The same entity in the other environments of its family: the same address.
  const byKey = new Map<string, EntityRecord[]>();
  const keyOf = new Map<string, string>();
  for (const entity of index.entities) {
    const place = placeOfEntity.get(entity.id);
    const environment = place && environmentByPlace.get(place.id);
    if (!environment) continue;
    const address = addressIn(entity, environment.place);
    if (address === undefined) continue;
    const key = `${environment.place.sourceId}\n${environment.family}\n${address}`;
    keyOf.set(entity.id, key);
    byKey.set(key, [...(byKey.get(key) ?? []), entity]);
  }

  const names = new Map<string, number>();
  const directories = new Map<string, EntityRecord>();
  for (const entity of index.entities) {
    names.set(entity.name, (names.get(entity.name) ?? 0) + 1);
    const place = placeOfEntity.get(entity.id);
    if (place && entity.name === place.path && !directories.has(place.id))
      directories.set(place.id, entity);
  }

  return {
    of: (entityId) => placeOfEntity.get(entityId),
    environmentOf: (placeId) => environmentByPlace.get(placeId),
    environments,
    shared,
    families,
    standalone,
    counterparts(entityId) {
      const key = keyOf.get(entityId);
      return key === undefined
        ? []
        : (byKey.get(key) ?? []).filter((entity) => entity.id !== entityId);
    },
    label: (place) => (manySources ? `${place.sourceId} ${place.path}` : place.path),
    ambiguous: (name) => (names.get(name) ?? 0) > 1,
    entityOf: (place) => directories.get(place.id),
    apartReason,
  };
}
