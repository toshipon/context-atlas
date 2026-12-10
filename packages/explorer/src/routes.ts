import type { GapKind } from './data.ts';

/** The pages of the explorer. A page is named by the part of the address after `#`. */
export type Route =
  /** Where the explorer opens: the wiki when there is one, else the Overview (ADR 0039). */
  | { readonly page: 'home' }
  | { readonly page: 'overview' }
  /** A page of the wiki, by its ID (ADR 0039). */
  | { readonly page: 'wiki'; readonly id: string }
  | { readonly page: 'entity'; readonly id: string }
  | { readonly page: 'search'; readonly query: string }
  | { readonly page: 'type'; readonly type: string }
  | { readonly page: 'learn' }
  | { readonly page: 'question'; readonly id: string }
  /** Everything that contains something, by place, a page at a time. */
  | { readonly page: 'structure' }
  /** Every decision, newest first, a page at a time; or those of one tag (ADR 0187). */
  | { readonly page: 'decisions'; readonly from: number; readonly tag?: string }
  /** What is open, with what bears on each: all of it, or one section (ADR 0077). */
  | { readonly page: 'audit'; readonly section?: AuditSection }
  /** The gaps of one kind, a page at a time. */
  | { readonly page: 'gaps'; readonly kind: GapKind; readonly from: number }
  /** One entity set beside the same entity in the other environments. */
  | { readonly page: 'compare'; readonly id: string }
  /** The variables of a family of environments, with the value each sets. */
  | { readonly page: 'environments'; readonly family: string }
  /** The components of one environment and the flows between them (ADR 0027). */
  | { readonly page: 'architecture'; readonly environment: string }
  /** One component: what it is made of, what it uses and what uses it. */
  | { readonly page: 'component'; readonly id: string };

const HOME: Route = { page: 'home' };

/** The sections of the page of what is open (ADR 0077). */
export const AUDIT_SECTIONS = ['conflicts', 'proposals', 'unknowns', 'changes'] as const;
export type AuditSection = (typeof AUDIT_SECTIONS)[number];

const GAP_KINDS: ReadonlySet<string> = new Set([
  'conflict',
  'unknown',
  'insufficient_evidence',
  'stale_evidence',
  'inaccessible_evidence',
]);

/** Reads an address. Anything that is not a page of the explorer is where it opens. */
export function parseRoute(hash: string): Route {
  if (hash === '#/learn') return { page: 'learn' };
  if (hash === '#/overview') return { page: 'overview' };
  if (hash === '#/wiki') return { page: 'wiki', id: 'overview' };
  if (hash === '#/structure') return { page: 'structure' };
  if (hash === '#/environments') return { page: 'environments', family: '' };
  if (hash === '#/gaps' || hash === '#/audit') return { page: 'audit' };
  const audit = /^#\/audit\/([a-z]+)$/.exec(hash);
  if (audit) {
    const section = AUDIT_SECTIONS.find((name) => name === audit[1]);
    return section === undefined ? { page: 'audit' } : { page: 'audit', section };
  }
  const decisions = /^#\/decisions(?:\/(\d{1,7}))?$/.exec(hash);
  if (decisions) return { page: 'decisions', from: Number(decisions[1] ?? 0) };
  const tagged = /^#\/decisions\/tag\/([^/]+)(?:\/(\d{1,7}))?$/.exec(hash);
  if (tagged) {
    try {
      return {
        page: 'decisions',
        from: Number(tagged[2] ?? 0),
        tag: decodeURIComponent(tagged[1] ?? ''),
      };
    } catch {
      return HOME;
    }
  }
  const gaps = /^#\/gaps\/([a-z_]+)(?:\/(\d{1,7}))?$/.exec(hash);
  if (gaps) {
    const kind = gaps[1] ?? '';
    return GAP_KINDS.has(kind)
      ? { page: 'gaps', kind: kind as GapKind, from: Number(gaps[2] ?? 0) }
      : HOME;
  }
  const match =
    /^#\/(entity|search|type|learn|compare|environments|architecture|component|wiki)\/(.*)$/s.exec(
      hash,
    );
  if (!match) return HOME;
  let value: string;
  try {
    value = decodeURIComponent(match[2] ?? '');
  } catch {
    return HOME;
  }
  if (match[1] === 'entity') return { page: 'entity', id: value };
  if (match[1] === 'search') return { page: 'search', query: value };
  if (match[1] === 'learn') return { page: 'question', id: value };
  if (match[1] === 'compare') return { page: 'compare', id: value };
  if (match[1] === 'environments') return { page: 'environments', family: value };
  if (match[1] === 'architecture') return { page: 'architecture', environment: value };
  if (match[1] === 'component') return { page: 'component', id: value };
  if (match[1] === 'wiki') return { page: 'wiki', id: value === '' ? 'overview' : value };
  return { page: 'type', type: value };
}

export function hrefOf(route: Route): string {
  if (route.page === 'entity') return `#/entity/${encodeURIComponent(route.id)}`;
  if (route.page === 'search') return `#/search/${encodeURIComponent(route.query)}`;
  if (route.page === 'type') return `#/type/${encodeURIComponent(route.type)}`;
  if (route.page === 'learn') return '#/learn';
  if (route.page === 'question') return `#/learn/${encodeURIComponent(route.id)}`;
  if (route.page === 'structure') return '#/structure';
  if (route.page === 'decisions')
    return route.tag === undefined
      ? `#/decisions/${String(route.from)}`
      : `#/decisions/tag/${encodeURIComponent(route.tag)}/${String(route.from)}`;
  if (route.page === 'audit')
    return route.section === undefined ? '#/gaps' : `#/audit/${route.section}`;
  if (route.page === 'gaps') return `#/gaps/${route.kind}/${String(route.from)}`;
  if (route.page === 'compare') return `#/compare/${encodeURIComponent(route.id)}`;
  if (route.page === 'environments')
    return route.family === ''
      ? '#/environments'
      : `#/environments/${encodeURIComponent(route.family)}`;
  if (route.page === 'architecture')
    return `#/architecture/${encodeURIComponent(route.environment)}`;
  if (route.page === 'component') return `#/component/${encodeURIComponent(route.id)}`;
  if (route.page === 'wiki') return `#/wiki/${encodeURIComponent(route.id)}`;
  if (route.page === 'overview') return '#/overview';
  return '#/';
}
