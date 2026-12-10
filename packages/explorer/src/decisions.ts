import type { Lookup } from './lookup.ts';

/**
 * What the front matter of a decision record gave (ADR 0186), read back from the claims the
 * extractor wrote, and what replaced it: the same rules as `internal/query/decisions.go`
 * (ADR 0187).
 */
export interface DecisionFacts {
  readonly id: string;
  /** Empty when no date is recorded. */
  readonly date: string;
  readonly tags: readonly string[];
  readonly supersedes: readonly string[];
  readonly supersededBy: readonly string[];
  /**
   * When it is superseded: the decision that is the rule now, at the end of the chain of
   * replacements. Empty when it is not superseded, or when the chain forks or turns in a circle.
   */
  readonly current: string;
}

/** The rule a context holds when a decision of it is replaced; `query.ReplacedRule` in Go. */
export const REPLACED_RULE =
  'A decision listed in replaced is superseded and is no longer the rule: do not present it as the rule, and name the decision that replaced it (current, or supersededBy).';

const ISO_DAY = /^\d{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12]\d|3[01])$/;

function claimText(lookup: Lookup, id: string, suffix: string, prefix: string): string {
  const claim = lookup.claimsAbout(id).find((one) => one.id === `claim:${id}${suffix}`);
  if (!claim?.statement.startsWith(prefix)) return '';
  const text = claim.statement.slice(prefix.length);
  return text.endsWith('.') ? text.slice(0, -1) : text;
}

function supersession(lookup: Lookup, id: string): [string[], string[]] {
  const supersedes: string[] = [];
  const supersededBy: string[] = [];
  for (const edge of lookup.relationshipsOf(id)) {
    if (edge.type !== 'supersedes') continue;
    if (edge.from === id) supersedes.push(edge.to);
    else if (edge.to === id) supersededBy.push(edge.from);
  }
  return [supersedes.sort(), supersededBy.sort()];
}

export function decisionFacts(lookup: Lookup, id: string): DecisionFacts {
  const day = claimText(lookup, id, '/date', 'Recorded date: ');
  const tagged = claimText(lookup, id, '/tags', 'Tags: ');
  const [supersedes, supersededBy] = supersession(lookup, id);
  let current = '';
  if (supersededBy.length === 1) {
    const seen = new Set([id]);
    let at = supersededBy[0] ?? '';
    for (;;) {
      if (seen.has(at)) {
        at = '';
        break;
      }
      seen.add(at);
      const next = supersession(lookup, at)[1];
      if (next.length === 0) break;
      if (next.length > 1) {
        at = '';
        break;
      }
      at = next[0] ?? '';
    }
    current = at;
  }
  return {
    id,
    date: ISO_DAY.test(day) ? day : '',
    tags: tagged === '' ? [] : tagged.split(', '),
    supersedes,
    supersededBy,
    current,
  };
}

/** The decisions newest first; those without a date last, in the order of their IDs. */
export function newestFirst(all: readonly DecisionFacts[]): DecisionFacts[] {
  return [...all].sort((a, b) => {
    if ((a.date === '') !== (b.date === '')) return a.date === '' ? 1 : -1;
    if (a.date !== b.date) return a.date > b.date ? -1 : 1;
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });
}

/** The decisions among ids that another supersedes, in the order of ids. */
export function replacedIn(lookup: Lookup, ids: readonly string[]): DecisionFacts[] {
  const out: DecisionFacts[] = [];
  for (const id of ids) {
    const entity = lookup.entity(id);
    if (!entity || lookup.coreTypeOf(entity.type) !== 'decision') continue;
    const facts = decisionFacts(lookup, id);
    if (facts.supersededBy.length > 0) out.push(facts);
  }
  return out;
}
