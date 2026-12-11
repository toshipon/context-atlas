import {
  CORE_ENTITY_TYPES,
  type AssertionRecord,
  type Availability,
  type ClaimRecord,
  type CoreEntityType,
  type DomainJson,
  type EntityRecord,
  type EvidenceRecord,
  type ExplorerData,
  type Gap,
  type GapKind,
  type IconShape,
  type Locator,
  type QuotedEvidence,
  type RelationshipRecord,
  type SourceRecord,
} from './data.ts';
import { wordsOf, type Language, type Words } from './i18n/index.ts';

/** Evidence as a reader needs it: where the original is and whether it can still be read. */
export interface EvidenceRef {
  readonly id: string;
  readonly locator: Locator;
  readonly revision: string;
  readonly summary?: string;
  /** Inaccessible when the source is; otherwise the evidence's own state. */
  readonly availability: Availability;
  /** A secret was detected in the lines: no hash says whether they changed (ADR 0189). */
  readonly unverifiable?: true;
}

export type EntityTypeInfo = DomainJson['entityTypes'][number];

/** The data document, arranged for the questions the views ask. Built once. */
export interface Lookup {
  readonly data: ExplorerData;
  /** The language the views speak in, and their words in it. */
  readonly language: Language;
  readonly words: Words;
  entity(id: string): EntityRecord | undefined;
  relationship(id: string): RelationshipRecord | undefined;
  claim(id: string): ClaimRecord | undefined;
  source(id: string): SourceRecord | undefined;
  evidenceRecord(id: string): EvidenceRecord | undefined;
  evidence(id: string): EvidenceRef | undefined;
  /** Edges that start or end at the entity, ordered by ID. */
  relationshipsOf(entityId: string): readonly RelationshipRecord[];
  /** Claims that name the entity as a subject, ordered by ID. */
  claimsAbout(entityId: string): readonly ClaimRecord[];
  /** The core type that `type` is or extends, if any. */
  coreTypeOf(type: string): CoreEntityType | undefined;
  /** What a domain says about one of its types. Nothing for a core type. */
  typeInfo(type: string): EntityTypeInfo | undefined;
  /** Entities whose type is, or extends, the given core type, ordered by ID. */
  entitiesOfCoreType(coreType: CoreEntityType): readonly EntityRecord[];
  hasGap(kind: GapKind, recordId: string): boolean;
  /** The text behind a piece of evidence, when the document was written with it. */
  quoted(evidenceId: string): QuotedEvidence | undefined;
  /** The records that cite a piece of evidence: entities, then relationships, then claims. */
  citing(evidenceId: string): readonly AssertionRecord[];
  /** The icon of an entity, when the page was written with a pack that has one. */
  iconOf(entityId: string): IconShape | undefined;
}

// Code-unit order, so that results do not depend on the browser's locale.
export function byId<T extends { readonly id: string }>(a: T, b: T): number {
  if (a.id < b.id) return -1;
  return a.id > b.id ? 1 : 0;
}

function pushTo<T>(lists: Map<string, T[]>, key: string, value: T): void {
  const list = lists.get(key);
  if (list) list.push(value);
  else lists.set(key, [value]);
}

const gapKey = (gap: Gap): string => `${gap.kind}\n${gap.recordId}`;

export function createLookup(data: ExplorerData, language: Language = 'en'): Lookup {
  const { index } = data;
  const sources = new Map(index.sources.map((record) => [record.id, record]));
  const evidenceRecords = new Map(index.evidence.map((record) => [record.id, record]));
  const entities = new Map([...index.entities].sort(byId).map((record) => [record.id, record]));

  const relationships = [...index.relationships].sort(byId);
  const claims = [...index.claims].sort(byId);
  const relationshipsById = new Map(relationships.map((record) => [record.id, record]));
  const claimsById = new Map(claims.map((record) => [record.id, record]));

  const relationshipsByEntity = new Map<string, RelationshipRecord[]>();
  for (const edge of relationships) {
    pushTo(relationshipsByEntity, edge.from, edge);
    pushTo(relationshipsByEntity, edge.to, edge);
  }
  const claimsByEntity = new Map<string, ClaimRecord[]>();
  for (const claim of claims) {
    for (const subjectId of claim.subjectIds) pushTo(claimsByEntity, subjectId, claim);
  }
  const citing = new Map<string, AssertionRecord[]>();
  for (const record of [...entities.values(), ...relationships, ...claims]) {
    for (const evidenceId of record.evidenceIds) pushTo(citing, evidenceId, record);
  }

  const typeInfo = new Map<string, EntityTypeInfo>();
  for (const domain of data.domains) {
    for (const type of domain.entityTypes) typeInfo.set(type.name, type);
  }
  const coreTypes: ReadonlySet<string> = new Set(CORE_ENTITY_TYPES);
  const coreTypeOf = (type: string): CoreEntityType | undefined =>
    coreTypes.has(type) ? (type as CoreEntityType) : typeInfo.get(type)?.extends;

  const gaps = new Set(data.gaps.map(gapKey));
  const quoted = new Map((data.evidenceText?.items ?? []).map((item) => [item.evidenceId, item]));

  return {
    data,
    language,
    words: wordsOf(language),
    entity: (id) => entities.get(id),
    relationship: (id) => relationshipsById.get(id),
    claim: (id) => claimsById.get(id),
    source: (id) => sources.get(id),
    evidenceRecord: (id) => evidenceRecords.get(id),
    evidence(id) {
      const record = evidenceRecords.get(id);
      if (!record) return undefined;
      const { locator, revision, summary } = record;
      const lost = sources.get(locator.sourceId)?.availability !== 'available';
      return {
        id,
        locator,
        revision,
        ...(summary === undefined ? {} : { summary }),
        availability: lost ? 'inaccessible' : record.availability,
        ...(record.unverifiable ? { unverifiable: true as const } : {}),
      };
    },
    relationshipsOf: (entityId) => relationshipsByEntity.get(entityId) ?? [],
    claimsAbout: (entityId) => claimsByEntity.get(entityId) ?? [],
    coreTypeOf,
    typeInfo: (type) => typeInfo.get(type),
    entitiesOfCoreType: (coreType) =>
      [...entities.values()].filter((entity) => coreTypeOf(entity.type) === coreType),
    hasGap: (kind, recordId) => gaps.has(gapKey({ kind, recordId })),
    quoted: (evidenceId) => quoted.get(evidenceId),
    iconOf: (entityId) => {
      // Own members only: an ID such as `constructor` names nothing here.
      const icons = data.icons;
      if (!icons || !Object.hasOwn(icons.entities, entityId)) return undefined;
      const key = icons.entities[entityId];
      return key !== undefined && Object.hasOwn(icons.shapes, key) ? icons.shapes[key] : undefined;
    },
    citing: (evidenceId) => citing.get(evidenceId) ?? [],
  };
}

/** The same document, arranged once, in another language. */
export function inLanguage(lookup: Lookup, language: Language): Lookup {
  return { ...lookup, language, words: wordsOf(language) };
}
