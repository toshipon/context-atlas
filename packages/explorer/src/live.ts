import type { FreshnessChangesJson } from './data.ts';

/**
 * What a page served by `atlas serve` hears of the server (ADR 0073): its state, and that a new
 * page was built. What the server sends is read here, once, and an event that does not have the
 * shape it must is not heard.
 */

/** Where the page hears what the server does, and where it reads the data of the new page. */
export const EVENTS_PATH = '/api/events';
export const DATA_PATH = '/api/data';

/** What the server is doing, as the page shows it. */
export type LiveState =
  | { readonly state: 'watching' | 'off' }
  | { readonly state: 'indexing'; readonly changed: number; readonly remote: boolean }
  | { readonly state: 'failed'; readonly code: string }
  /** The page hears nothing from the server. */
  | { readonly state: 'unreachable' };

export type ServerEvent =
  { readonly kind: 'status'; readonly live: LiveState } | { readonly kind: 'updated' };

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

const count = (value: unknown): number =>
  typeof value === 'number' && Number.isInteger(value) && value >= 0 ? value : 0;

/** The documents that changed, were added or were removed. */
export function changedDocuments(changes: Partial<FreshnessChangesJson> | undefined): number {
  return changes === undefined
    ? 0
    : count(changes.changed) + count(changes.added) + count(changes.removed);
}

/** An event of the stream, or undefined for anything else. */
export function readServerEvent(value: unknown): ServerEvent | undefined {
  if (!isObject(value)) return undefined;
  if (value['type'] === 'updated') return { kind: 'updated' };
  if (value['type'] !== 'status') return undefined;
  const state = value['state'];
  if (state === 'watching' || state === 'off') return { kind: 'status', live: { state } };
  if (state === 'indexing') {
    const changes = value['changes'];
    return {
      kind: 'status',
      live: {
        state,
        changed: isObject(changes) ? changedDocuments(changes) : 0,
        remote: value['remote'] === true,
      },
    };
  }
  if (state === 'failed') {
    const code = value['code'];
    return {
      kind: 'status',
      live: {
        state,
        code: typeof code === 'string' && /^[a-z_]{1,64}$/.test(code) ? code : 'failed',
      },
    };
  }
  return undefined;
}
