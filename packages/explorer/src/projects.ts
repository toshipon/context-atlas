import type { EntityRecord } from './data.ts';
import type { Lookup } from './lookup.ts';
import { placesOf, type Environment, type Place, type SharedPlace } from './places.ts';

/**
 * The projects of an index and what belongs to each (ADR 0026). A project is where its README
 * is: the directory of its first evidence. A record belongs to the project whose directory holds
 * the record's place most closely, in the same source, and a project at the root of a source
 * holds all of it. A workspace of repositories side by side has one project per repository.
 *
 * What a project's infrastructure provides is worked out from records the index already holds,
 * and is shown as such: each directory its environments call into, with the resources it
 * declares by the group the vocabulary gives their type. Nothing is said about a purpose that no
 * record states.
 */

/** A directory the environments call into, and what it declares. */
export interface ProvidedPart {
  readonly shared: SharedPlace;
  /** The entity that is the directory, when the index records one. */
  readonly entity: EntityRecord | undefined;
  /** Resources by the group of their type, the largest group first. */
  readonly groups: readonly {
    readonly group: string;
    readonly resources: readonly EntityRecord[];
  }[];
  /** Resources whose type the vocabulary gives no group. */
  readonly ungrouped: readonly EntityRecord[];
}

export interface ProjectScope {
  /** Nothing for what lies outside every project, or for an index that records none. */
  readonly project: EntityRecord | undefined;
  readonly capabilities: readonly EntityRecord[];
  readonly decisions: readonly EntityRecord[];
  readonly provided: readonly ProvidedPart[];
  readonly environments: readonly Environment[];
}

const holds = (home: Place, place: Place): boolean =>
  home.sourceId === place.sourceId &&
  (home.path === '.' || place.path === home.path || place.path.startsWith(`${home.path}/`));

const byName = (a: EntityRecord, b: EntityRecord): number =>
  a.name < b.name ? -1 : a.name > b.name ? 1 : 0;

/**
 * One scope per project, in the order of their IDs, then one for what no project holds when
 * there is any. An index with no project has one scope, of no project, that holds everything.
 */
export function projectScopes(lookup: Lookup): readonly ProjectScope[] {
  const places = placesOf(lookup);
  const homes = lookup
    .entitiesOfCoreType('project')
    .map((project) => ({ project, place: places.of(project.id) }));
  /** The project whose directory holds a place most closely. */
  const ownerOf = (place: Place | undefined): EntityRecord | undefined => {
    if (!place) return homes.length === 1 ? homes[0]?.project : undefined;
    let best: { project: EntityRecord; place: Place } | undefined;
    for (const home of homes) {
      if (!home.place || !holds(home.place, place)) continue;
      if (!best || home.place.path.length > best.place.path.length) {
        best = { project: home.project, place: home.place };
      }
    }
    return best?.project;
  };
  const keyOf = (project: EntityRecord | undefined): string => project?.id ?? '';
  const scopes = new Map<
    string,
    {
      project: EntityRecord | undefined;
      capabilities: EntityRecord[];
      decisions: EntityRecord[];
      provided: ProvidedPart[];
      environments: Environment[];
    }
  >();
  for (const home of homes) {
    scopes.set(home.project.id, {
      project: home.project,
      capabilities: [],
      decisions: [],
      provided: [],
      environments: [],
    });
  }
  if (homes.length === 0) {
    scopes.set('', {
      project: undefined,
      capabilities: [],
      decisions: [],
      provided: [],
      environments: [],
    });
  }
  const scopeOf = (place: Place | undefined) => {
    const project = ownerOf(place);
    const key = keyOf(project);
    let scope = scopes.get(key);
    if (!scope) {
      scope = { project, capabilities: [], decisions: [], provided: [], environments: [] };
      scopes.set(key, scope);
    }
    return scope;
  };

  for (const capability of lookup.entitiesOfCoreType('capability')) {
    scopeOf(places.of(capability.id)).capabilities.push(capability);
  }
  for (const decision of lookup.entitiesOfCoreType('decision')) {
    scopeOf(places.of(decision.id)).decisions.push(decision);
  }
  for (const environment of places.environments) {
    scopeOf(environment.place).environments.push(environment);
  }

  const resourcesByPlace = new Map<string, EntityRecord[]>();
  for (const resource of lookup.entitiesOfCoreType('resource')) {
    const place = places.of(resource.id);
    if (!place) continue;
    resourcesByPlace.set(place.id, [...(resourcesByPlace.get(place.id) ?? []), resource]);
  }
  for (const shared of places.shared) {
    const resources = resourcesByPlace.get(shared.place.id) ?? [];
    if (resources.length === 0) continue;
    const grouped = new Map<string, EntityRecord[]>();
    const ungrouped: EntityRecord[] = [];
    for (const resource of resources) {
      const group = lookup.typeInfo(resource.type)?.visualization?.group;
      if (group === undefined) ungrouped.push(resource);
      else grouped.set(group, [...(grouped.get(group) ?? []), resource]);
    }
    const groups = [...grouped.entries()]
      .map(([group, members]) => ({ group, resources: members.sort(byName) }))
      .sort(
        (a, b) =>
          b.resources.length - a.resources.length ||
          (a.group < b.group ? -1 : a.group > b.group ? 1 : 0),
      );
    scopeOf(shared.place).provided.push({
      shared,
      entity: places.entityOf(shared.place),
      groups,
      ungrouped: ungrouped.sort(byName),
    });
  }

  const ordered = [...scopes.values()];
  // What no project holds comes last.
  ordered.sort((a, b) => (a.project ? 0 : 1) - (b.project ? 0 : 1));
  return ordered.filter(
    (scope) =>
      scope.project !== undefined ||
      homes.length === 0 ||
      scope.capabilities.length + scope.decisions.length + scope.provided.length > 0 ||
      scope.environments.length > 0,
  );
}
