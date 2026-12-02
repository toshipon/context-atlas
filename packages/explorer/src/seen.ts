import type { ProjectCardsJson } from './data.ts';

/**
 * What changed in a project since this browser last showed it (ADR 0083): its five counts
 * (ADR 0077) as they were then and as they are now, and whether its index was written again. What
 * was shown is kept by the page, in the browser only; this works it out from what was kept.
 */

/** The counts compared, in the order the cards show them. */
export const SEEN_COUNTS = ['decisions', 'proposals', 'conflicts', 'changed', 'fillable'] as const;
export type SeenCount = (typeof SEEN_COUNTS)[number];

export type SeenChange =
  | { readonly kind: 'first' }
  | { readonly kind: 'same' }
  | {
      readonly kind: 'changed';
      readonly indexedAgain: boolean;
      readonly counts: readonly {
        readonly name: SeenCount;
        readonly before: number;
        readonly after: number;
      }[];
    };

/** The key under which what a page of a project showed is kept. */
export const seenKey = (project: string): string => `atlas-seen:${project}`;

/** What is kept of the cards shown. */
export function keptCards(cards: ProjectCardsJson): string {
  const kept: Record<string, number | string> = {};
  for (const name of SEEN_COUNTS) kept[name] = cards[name];
  if (cards.indexedAt !== undefined) kept['indexedAt'] = cards.indexedAt;
  return JSON.stringify(kept);
}

function read(kept: string | null): Partial<Record<SeenCount | 'indexedAt', unknown>> | undefined {
  if (kept === null) return undefined;
  try {
    const value: unknown = JSON.parse(kept);
    if (typeof value !== 'object' || value === null) return undefined;
    const record = value as Record<string, unknown>;
    return SEEN_COUNTS.every((name) => typeof record[name] === 'number') ? record : undefined;
  } catch {
    return undefined;
  }
}

/** How the cards now differ from what was kept, if anything readable was. */
export function sinceSeen(kept: string | null, now: ProjectCardsJson): SeenChange {
  const before = read(kept);
  if (before === undefined) return { kind: 'first' };
  const counts = SEEN_COUNTS.flatMap((name) =>
    before[name] === now[name] ? [] : [{ name, before: before[name] as number, after: now[name] }],
  );
  const indexedAgain = before['indexedAt'] !== now.indexedAt;
  return counts.length === 0 && !indexedAgain
    ? { kind: 'same' }
    : { kind: 'changed', indexedAgain, counts };
}
