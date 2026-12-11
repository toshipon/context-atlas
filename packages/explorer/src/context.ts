import type {
  AssertionRecord,
  ClaimRecord,
  EntityRecord,
  EvidenceRecord,
  EvidenceText,
  Gap,
  RelationshipRecord,
} from './data.ts';
import type { EvidenceRef, Lookup } from './lookup.ts';
import { REPLACED_RULE, replacedIn } from './decisions.ts';

export interface WalkLimits {
  /** How many edges away from a seed the walk may go. */
  readonly maxDepth: number;
  readonly maxEntities: number;
  readonly maxEvidence: number;
  /** Budget for the whole result, in estimated tokens. */
  readonly maxTokens: number;
}
export type LimitName = keyof WalkLimits;
export type WalkDirection = 'both' | 'outgoing' | 'incoming';

/** The limits of a walk when none are given, and the range each must stay in. */
export const DEFAULT_LIMITS: WalkLimits = {
  maxDepth: 2,
  maxEntities: 50,
  maxEvidence: 60,
  maxTokens: 8_000,
};
const LIMIT_RANGE: Readonly<Record<LimitName, readonly [min: number, max: number]>> = {
  maxDepth: [0, 8],
  maxEntities: [1, 500],
  maxEvidence: [0, 200],
  maxTokens: [1, 200_000],
};
const MAX_QUESTION_LENGTH = 500;

export interface ContextRequest {
  readonly question: string;
  /** Entities to start from. */
  readonly seedIds: readonly string[];
  /** Each is brought into its range. */
  readonly limits?: Partial<WalkLimits>;
  readonly direction?: WalkDirection;
}

/**
 * A bounded context for a question: the JSON that `atlas context --json` prints, without `ok`
 * (`docs/explorer-contract.md`). The explorer builds it in the browser, and the Context Bridge
 * prompt is written from it.
 */
export interface AtlasContext {
  readonly question: string;
  readonly seeds: readonly {
    readonly id: string;
    readonly origin: 'given' | 'search';
    readonly score?: number;
  }[];
  readonly limits: WalkLimits;
  readonly direction: WalkDirection;
  /** Nearest to the seeds first. */
  readonly entities: readonly EntityRecord[];
  /** Edges whose two ends are both included. */
  readonly relationships: readonly RelationshipRecord[];
  readonly claims: readonly ClaimRecord[];
  readonly evidence: readonly EvidenceRef[];
  readonly gaps: readonly Gap[];
  /** Empty `limitsHit` means the result is complete for the reachable neighbourhood. */
  readonly truncation: {
    readonly limitsHit: readonly LimitName[];
    /** Entities that would have come next. */
    readonly frontier: readonly string[];
    readonly omittedEvidenceIds: readonly string[];
    /** When the budget does not hold even the first seed with its evidence: what that costs. */
    readonly minimumTokens?: number;
  };
  readonly usage: {
    readonly depth: number;
    readonly entities: number;
    readonly evidence: number;
    readonly estimatedTokens: number;
  };
  /** The decisions of the context another supersedes (ADR 0187); only when there is one. */
  readonly replaced?: readonly ReplacedDecision[];
  readonly answeringRules: readonly string[];
  /** Only when evidence text was asked for. */
  readonly evidenceText?: EvidenceText;
}

/** Serialized length divided by four. Not a tokenizer; the budget is approximate. */
function estimateTokens(serializedLength: number): number {
  return Math.ceil(serializedLength / 4);
}

const costOf = (record: AssertionRecord): number => estimateTokens(JSON.stringify(record).length);

// An evidence record is costed as the index stores it. The document leaves the content hash
// out, so its length is added back: the field name, `sha256:` and 64 hex digits. One without a
// hash says so in the document and not in the index.
const CONTENT_HASH_LENGTH = ',"contentHash":"sha256:"'.length + 64;
const NO_HASH_LENGTH = ',"unverifiable":true'.length;
const costOfEvidence = (record: EvidenceRecord): number =>
  estimateTokens(
    JSON.stringify(record).length + (record.unverifiable ? -NO_HASH_LENGTH : CONTENT_HASH_LENGTH),
  );

function withinRange(limits: Partial<WalkLimits> = {}): WalkLimits {
  const bounded = (name: LimitName): number => {
    const [min, max] = LIMIT_RANGE[name];
    const value = limits[name];
    if (value === undefined || !Number.isInteger(value)) return DEFAULT_LIMITS[name];
    return Math.min(Math.max(value, min), max);
  };
  return {
    maxDepth: bounded('maxDepth'),
    maxEntities: bounded('maxEntities'),
    maxEvidence: bounded('maxEvidence'),
    maxTokens: bounded('maxTokens'),
  };
}

const RECORD_GAPS = ['unknown', 'conflict', 'insufficient_evidence'] as const;

/**
 * Collects the context around some entities, breadth-first, within explicit limits. Seeds the
 * index does not hold are left out; with none left there is no context.
 */
export function contextFor(lookup: Lookup, request: ContextRequest): AtlasContext | undefined {
  const limits = withinRange(request.limits);
  const direction = request.direction ?? 'both';
  const seedIds = [...new Set(request.seedIds)].filter((id) => lookup.entity(id));
  if (seedIds.length === 0) return undefined;

  const entities = new Map<string, EntityRecord>();
  const relationships = new Map<string, RelationshipRecord>();
  const claims = new Map<string, ClaimRecord>();
  /** Everything included, in the order it was included; evidence is taken in this order. */
  const assertions: AssertionRecord[] = [];
  const limitsHit = new Set<LimitName>();
  const frontier = new Set<string>();
  let estimatedTokens = 0;
  let depthReached = 0;
  let minimumTokens = 0;

  const queue = seedIds.map((id) => ({ id, depth: 0 }));
  const queued = new Set(seedIds);
  // Once one entity is refused, later ones are too: the result is a prefix of the walk order.
  let closed = false;

  // A record is taken in together with the evidence it cites, at one cost: a context that was
  // cut for size still says where everything it holds comes from. The count of evidence is a
  // limit of its own; beyond it records are still taken in, and what was left out is named.
  const evidence: EvidenceRef[] = [];
  const omittedEvidenceIds: string[] = [];
  const seenEvidence = new Set<string>();
  let evidenceLimitHit = false;

  for (const { id, depth } of queue) {
    const entity = lookup.entity(id);
    if (!entity) continue;
    const edges = lookup.relationshipsOf(id);

    if (!closed && entities.size >= limits.maxEntities) {
      limitsHit.add('maxEntities');
      closed = true;
    }
    const newClaims = lookup.claimsAbout(id).filter((claim) => !claims.has(claim.id));
    const newEdges = edges.filter((edge) => entities.has(edge.from === id ? edge.to : edge.from));
    const additions: AssertionRecord[] = [entity, ...newClaims, ...newEdges];
    let cost = 0;
    // The evidence these records cite and nothing so far does: what has room, and what the
    // count leaves out.
    const cited: EvidenceRef[] = [];
    const beyond: string[] = [];
    const pending = new Set<string>();
    for (const record of additions) {
      cost += costOf(record);
      for (const evidenceId of record.evidenceIds) {
        const stored = lookup.evidenceRecord(evidenceId);
        const reference = lookup.evidence(evidenceId);
        if (!stored || !reference || seenEvidence.has(evidenceId) || pending.has(evidenceId)) {
          continue;
        }
        pending.add(evidenceId);
        if (evidence.length + cited.length >= limits.maxEvidence) {
          beyond.push(evidenceId);
          continue;
        }
        cited.push(reference);
        cost += costOfEvidence(stored);
      }
    }
    let alone = false;
    let taken: AssertionRecord[] = additions;
    let takenClaims = newClaims;
    let takenEdges = newEdges;
    if (!closed && estimatedTokens + cost > limits.maxTokens) {
      limitsHit.add('maxTokens');
      closed = true;
      // The least a context holds is its first seed and where that comes from, then as many
      // of its claims, its decisions and facts first, as the budget still holds; its edges are left out, and
      // it stays in the frontier for the rest. When even the seed does not fit, the context
      // says what it would cost (ADR 0098).
      if (entities.size === 0) {
        cited.length = 0;
        beyond.length = 0;
        pending.clear();
        const costWith = (record: AssertionRecord): number => {
          let more = costOf(record);
          for (const evidenceId of record.evidenceIds) {
            const stored = lookup.evidenceRecord(evidenceId);
            if (
              stored &&
              lookup.evidence(evidenceId) &&
              !pending.has(evidenceId) &&
              cited.length < limits.maxEvidence
            ) {
              more += costOfEvidence(stored);
            }
          }
          return more;
        };
        const take = (record: AssertionRecord): void => {
          for (const evidenceId of record.evidenceIds) {
            const reference = lookup.evidence(evidenceId);
            if (!lookup.evidenceRecord(evidenceId) || !reference || pending.has(evidenceId))
              continue;
            pending.add(evidenceId);
            if (cited.length >= limits.maxEvidence) beyond.push(evidenceId);
            else cited.push(reference);
          }
        };
        const least = costWith(entity);
        if (least > limits.maxTokens) {
          minimumTokens = least;
        } else {
          alone = true;
          cost = least;
          take(entity);
          taken = [entity];
          takenClaims = [];
          takenEdges = [];
          // Decisions are tried first, then facts, then the other claims, each in their order
          // (ADR 0105).
          const answering = ['confirmed_decision', 'confirmed_fact'];
          const decisionsFirst = [
            ...newClaims.filter((claim) => claim.status === 'confirmed_decision'),
            ...newClaims.filter((claim) => claim.status === 'confirmed_fact'),
            ...newClaims.filter((claim) => !answering.includes(claim.status)),
          ];
          for (const claim of decisionsFirst) {
            const more = costWith(claim);
            if (cost + more > limits.maxTokens) continue;
            cost += more;
            take(claim);
            takenClaims.push(claim);
            taken.push(claim);
          }
        }
      }
    }
    if (closed) {
      frontier.add(id);
      if (!alone) continue;
    }

    entities.set(id, entity);
    evidence.push(...cited);
    for (const evidenceId of pending) seenEvidence.add(evidenceId);
    if (beyond.length > 0) {
      omittedEvidenceIds.push(...beyond);
      evidenceLimitHit = true;
    }
    for (const claim of takenClaims) claims.set(claim.id, claim);
    for (const edge of takenEdges) relationships.set(edge.id, edge);
    assertions.push(...taken);
    estimatedTokens += cost;
    depthReached = Math.max(depthReached, depth);
    if (alone) continue;

    for (const edge of edges) {
      const leaves = edge.from === id;
      if (direction !== 'both' && leaves !== (direction === 'outgoing')) continue;
      const neighbour = leaves ? edge.to : edge.from;
      if (queued.has(neighbour)) continue;
      queued.add(neighbour);
      if (depth + 1 > limits.maxDepth) {
        limitsHit.add('maxDepth');
        frontier.add(neighbour);
      } else {
        queue.push({ id: neighbour, depth: depth + 1 });
      }
    }
  }

  if (evidenceLimitHit) limitsHit.add('maxEvidence');

  const gaps: Gap[] = [];
  const evidenceGaps: Gap[] = [];
  const judged = new Set<string>();
  for (const record of assertions) {
    // Whether a record is a gap was decided by whoever wrote the document.
    for (const kind of RECORD_GAPS) {
      if (lookup.hasGap(kind, record.id)) gaps.push({ kind, recordId: record.id });
    }
    for (const evidenceId of record.evidenceIds) {
      const reference = lookup.evidence(evidenceId);
      if (!lookup.evidenceRecord(evidenceId) || !reference || judged.has(evidenceId)) continue;
      judged.add(evidenceId);
      if (reference.availability !== 'available') {
        evidenceGaps.push({ kind: `${reference.availability}_evidence`, recordId: evidenceId });
      }
    }
  }

  return {
    question: request.question.trim().slice(0, MAX_QUESTION_LENGTH),
    seeds: seedIds.map((id) => ({ id, origin: 'given' })),
    limits,
    direction,
    entities: [...entities.values()],
    relationships: [...relationships.values()],
    claims: [...claims.values()],
    evidence,
    gaps: [...gaps, ...evidenceGaps],
    truncation: {
      limitsHit: [...limitsHit],
      frontier: [...frontier],
      omittedEvidenceIds,
      ...(minimumTokens > 0 ? { minimumTokens } : {}),
    },
    usage: {
      depth: depthReached,
      entities: entities.size,
      evidence: evidence.length,
      estimatedTokens,
    },
    ...replacedOf(lookup, [...entities.keys()]),
  };
}

/** A decision of a context that another supersedes, as `atlas context --json` writes it. */
export interface ReplacedDecision {
  readonly id: string;
  readonly name: string;
  readonly status: string;
  readonly date: string | null;
  readonly tags: readonly string[];
  readonly supersedes: readonly string[];
  readonly supersededBy: readonly string[];
  readonly current: string | null;
}

/** The replaced decisions of a context and its rules, the first only when there is one. */
function replacedOf(
  lookup: Lookup,
  ids: readonly string[],
): { replaced?: readonly ReplacedDecision[]; answeringRules: readonly string[] } {
  const replaced = replacedIn(lookup, ids);
  if (replaced.length === 0) return { answeringRules: lookup.data.answeringRules };
  return {
    replaced: replaced.map((facts) => {
      const entity = lookup.entity(facts.id);
      return {
        id: facts.id,
        name: entity?.name ?? facts.id,
        status: entity?.status ?? '',
        date: facts.date === '' ? null : facts.date,
        tags: facts.tags,
        supersedes: facts.supersedes,
        supersededBy: facts.supersededBy,
        current: facts.current === '' ? null : facts.current,
      };
    }),
    answeringRules: [...lookup.data.answeringRules, REPLACED_RULE],
  };
}
