import {
  PART_OF,
  type AssertionRecord,
  type ClaimRecord,
  type EntityRecord,
  type RelationshipRecord,
} from './data.ts';
import type { EvidenceRef, Lookup } from './lookup.ts';

export type RecordKind = 'entity' | 'relationship' | 'claim';

/** A record as a view states it: what it is, how it stands and where its evidence is. */
export interface Statement {
  readonly record: AssertionRecord;
  readonly kind: RecordKind;
  /** Where the evidence is. Empty when none is recorded. */
  readonly evidence: readonly EvidenceRef[];
  /** True when too little of the evidence can be read right now to back the status. */
  readonly insufficient: boolean;
}

export function kindOf(record: AssertionRecord): RecordKind {
  if ('statement' in record) return 'claim';
  return 'from' in record ? 'relationship' : 'entity';
}

export function statementOf(lookup: Lookup, record: AssertionRecord): Statement {
  return {
    record,
    kind: kindOf(record),
    evidence: record.evidenceIds.flatMap((id) => lookup.evidence(id) ?? []),
    insufficient: lookup.hasGap('insufficient_evidence', record.id),
  };
}

/** One edge of an entity, with the entity at its other end. */
export interface Connection {
  readonly edge: RelationshipRecord;
  readonly other: EntityRecord;
  /** `out` when the edge starts at the entity asked about. */
  readonly direction: 'out' | 'in';
}

function connections(lookup: Lookup, entityId: string): Connection[] {
  return lookup.relationshipsOf(entityId).flatMap((edge): Connection[] => {
    const direction = edge.from === entityId ? 'out' : 'in';
    const other = lookup.entity(direction === 'out' ? edge.to : edge.from);
    return other ? [{ edge, other, direction }] : [];
  });
}

/** What the entity is part of. */
export const containersOf = (lookup: Lookup, entityId: string): Connection[] =>
  connections(lookup, entityId).filter(
    (item) => item.edge.type === PART_OF && item.direction === 'out',
  );

/** What is part of the entity. */
export const partsOf = (lookup: Lookup, entityId: string): Connection[] =>
  connections(lookup, entityId).filter(
    (item) => item.edge.type === PART_OF && item.direction === 'in',
  );

/** Every edge of the entity that is not containment. */
export const linksOf = (lookup: Lookup, entityId: string): Connection[] =>
  connections(lookup, entityId).filter((item) => item.edge.type !== PART_OF);

/**
 * Where a reader starts: the projects, then everything else that contains something and is
 * contained in nothing. Ordered by ID within each group.
 */
export function containmentRoots(lookup: Lookup): EntityRecord[] {
  const projects = lookup.entitiesOfCoreType('project');
  const projectIds = new Set(projects.map((entity) => entity.id));
  const others = lookup.data.index.entities
    .filter((entity) => !projectIds.has(entity.id))
    .filter(
      (entity) =>
        partsOf(lookup, entity.id).length > 0 && containersOf(lookup, entity.id).length === 0,
    );
  return [...projects, ...others];
}

/** The claims about an entity, by how they stand. */
export function claimsByStanding(
  claims: readonly ClaimRecord[],
): { readonly standing: Standing; readonly claims: readonly ClaimRecord[] }[] {
  return STANDINGS.map((standing) => ({
    standing,
    claims: claims.filter((claim) => standing.statuses.includes(claim.status)),
  })).filter((group) => group.claims.length > 0);
}

export type StandingId = 'confirmed' | 'disputed' | 'unknown' | 'proposed' | 'inferred';

/** A group of claims by how they stand. Its title is in the words of a language. */
export interface Standing {
  readonly id: StandingId;
  readonly statuses: readonly string[];
}

/** The order a reader needs: what is established, then what is not. */
export const STANDINGS: readonly Standing[] = [
  { id: 'confirmed', statuses: ['confirmed_fact', 'confirmed_decision'] },
  { id: 'disputed', statuses: ['conflict'] },
  { id: 'unknown', statuses: ['unknown'] },
  { id: 'proposed', statuses: ['proposal'] },
  { id: 'inferred', statuses: ['inference'] },
];
