import { readdir, readFile } from 'node:fs/promises';
import { join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';
import { beforeAll, describe, expect, it } from 'vitest';
import {
  contextFor,
  createLookup,
  DEFAULT_LIMITS,
  searchEntities,
  type ContextRequest,
  type Lookup,
  type SearchRequest,
} from '@context-atlas/explorer';
import { FIXTURES, readPath, type ReadPathAnswer } from './read-path.ts';

/**
 * The explorer runs in a browser from a file. It cannot ask the command line for a context or a
 * search, so it works both out itself, from the data document alone. These tests hold its
 * answers to those of the read path, which is written in Go (`internal/query`): the same
 * context for every entity under several limits, and the same ranking for every curated query.
 * When retrieval or search changes there, these fail until `packages/explorer/src/context.ts`
 * and `search.ts` agree again.
 */
const EXAMPLES = fileURLToPath(new URL('../../examples/', import.meta.url));

const LIMITS = [
  {},
  { maxDepth: 0 },
  { maxDepth: 1, maxEntities: 5 },
  { maxEvidence: 3 },
  { maxTokens: 1 },
  { maxTokens: 300 },
  { maxTokens: 1500 },
  { maxDepth: 8, maxEntities: 500, maxEvidence: 200, maxTokens: 200_000 },
] as const;

interface Loaded {
  readonly lookup: Lookup;
  readonly entities: number;
  readonly queries: number;
  /** One per entity and limit. */
  readonly single: readonly ContextRequest[];
  readonly several: ContextRequest;
  readonly ranked: readonly SearchRequest[];
  readonly typed: readonly SearchRequest[];
  readonly answer: ReadPathAnswer;
}
const loaded = new Map<string, Loaded>();

beforeAll(async () => {
  for (const [name, fixture] of FIXTURES) {
    const { entities } = readPath({ fixture }).document.index;
    const curated = JSON.parse(
      await readFile(`${EXAMPLES}${fixture}/ground-truth/search-queries.json`, 'utf8'),
    ) as { query: string }[];
    const queries = curated.map((entry) => entry.query);
    const types = [...new Set(entities.map((entity) => entity.type))].slice(0, 2);

    const single = entities.flatMap((entity) =>
      LIMITS.map((limits) => ({ question: 'Why is this so?', seedIds: [entity.id], limits })),
    );
    const several = {
      question: 'What is around these?',
      seedIds: entities.slice(0, 3).map((entity) => entity.id),
    };
    // Words of the vocabulary (ADR 0074): another language, the name of a service, a phrase.
    const vocabulary = [
      'バックアップ',
      'RDS',
      'データベース の バックアップ',
      'Service Bus',
      'security group',
      'キュー',
      'key_vault',
      'セキュリティグループ',
    ];
    const ranked = [...queries, ...vocabulary, 'zzz-no-such-word', 'a the of'].flatMap((query) =>
      [5, 100].map((limit) => ({ query, limit })),
    );
    const typed = queries.map((query) => ({ query, types }));
    // The contexts and the searches are asked for in one run, and answered in the same order.
    const answer = readPath(
      { fixture },
      { contexts: [...single, several], searches: [...ranked, ...typed] },
    );
    loaded.set(name, {
      lookup: createLookup(answer.document),
      entities: entities.length,
      queries: queries.length,
      single,
      several,
      ranked,
      typed,
      answer,
    });
  }
});

const get = (name: string): Loaded => {
  const entry = loaded.get(name);
  if (!entry) throw new Error(`fixture ${name} not loaded`);
  return entry;
};

/** The context the read path gave for the request at a position. */
function contextAt(answer: ReadPathAnswer, position: number): unknown {
  const given = answer.contexts[position];
  if (!given?.ok) throw new Error(given?.error.message ?? `no answer at ${String(position)}`);
  return given.context;
}

describe('the explorer walks the graph as retrieval does', () => {
  it('has the same default limits', () => {
    expect(DEFAULT_LIMITS).toEqual(get('aws').answer.defaultLimits);
  });

  it.each(FIXTURES)('%s: the same context for every entity under every limit', (name) => {
    const { lookup, entities, single, answer } = get(name);
    expect(single).toHaveLength(entities * LIMITS.length);
    expect(entities).toBeGreaterThan(5);
    for (const [position, request] of single.entries()) {
      expect(contextFor(lookup, request)).toEqual(contextAt(answer, position));
    }
  });

  it.each(FIXTURES)('%s: the same context from several seeds', (name) => {
    const { lookup, single, several, answer } = get(name);
    expect(contextFor(lookup, several)).toEqual(contextAt(answer, single.length));
  });

  it('gives nothing for a seed the index does not hold', () => {
    const { lookup } = get('aws');
    expect(contextFor(lookup, { question: 'q', seedIds: ['ghost'] })).toBeUndefined();
  });
});

describe('the explorer searches as the command line does', () => {
  it.each(FIXTURES)('%s: the same hits, in the same order, for every curated query', (name) => {
    const { lookup, queries, ranked, answer } = get(name);
    expect(queries).toBe(20);
    expect(ranked).toHaveLength((queries + 10) * 2);
    for (const [position, request] of ranked.entries()) {
      expect({ ok: true, ...searchEntities(lookup, request) }).toEqual(answer.searches[position]);
    }
  });

  it('the same hits for text written without spaces, and for names joined by hyphens', () => {
    // Descriptions, a comment and a name of the kind a repository of Terraform holds. The
    // rule for such text is written out twice, here and in the command line.
    const project = {
      'modules/app/main.tf': [
        'variable "log_retention_days" {',
        '  description = "ログの保持日数"',
        '}',
        '',
        'variable "address_space" {',
        '  description = "仮想ネットワークのアドレス空間"',
        '}',
        '',
        'resource "azurerm_container_app" "main" {',
        '  name = "tsumiki-prod-ca"',
        '  # WI #4203: 夜間バッチの二重起動を防ぐため Single のままにする。',
        '  revision_mode = "Single"',
        '}',
        '',
        'resource "azurerm_container_app" "other" {',
        '  name = "tsumiki-dev-ca"',
        '}',
        '',
      ].join('\n'),
    };
    const requests = [
      '保持日数',
      'ログを保持する日数',
      '二重起動',
      '#4203',
      'アドレス空間',
      'tsumiki-prod-ca',
      'tsumiki-dev-ca',
      '夜間バッチ single',
      '鍵',
      '𠮷野',
    ].flatMap((query) => [5, 100].map((limit) => ({ query, limit })));
    const answer = readPath({ project }, { searches: requests });
    const lookup = createLookup(answer.document);
    for (const [position, request] of requests.entries()) {
      expect({ ok: true, ...searchEntities(lookup, request) }).toEqual(answer.searches[position]);
    }
    // Not passed because nothing is found: each of the first seven finds what it asks for.
    const first = (query: string) => searchEntities(lookup, { query }).hits[0]?.entity.id;
    expect(first('保持日数')).toBe('config:modules/app/var.log_retention_days');
    expect(first('二重起動')).toBe('config:modules/app/azurerm_container_app.main/revision_mode');
    expect(first('tsumiki-dev-ca')).toBe('config:modules/app/azurerm_container_app.other/name');
    expect(searchEntities(lookup, { query: 'tsumiki-prod-ca' }).terms).toEqual([
      'tsumiki',
      'prod',
      'ca',
      'tsumiki-prod-ca',
    ]);
  });

  it('the same hits for the Japanese fixture, in every width a query is written in', async () => {
    // The fixture of ADR 0019, indexed from its files: decision records, requirements and
    // Terraform in Japanese, and queries written in full-width letters and half-width kana.
    const root = `${EXAMPLES}synthetic-japanese-project/`;
    const files = await readdir(`${root}source`, { recursive: true, withFileTypes: true });
    const project: Record<string, string> = {};
    for (const file of files.filter((entry) => entry.isFile())) {
      const path = join(file.parentPath, file.name);
      project[relative(`${root}source`, path).split(sep).join('/')] = await readFile(path, 'utf8');
    }
    const curated = JSON.parse(
      await readFile(`${root}ground-truth/search-queries.json`, 'utf8'),
    ) as { query: string; expect: string }[];
    const requests = [...curated.map((entry) => entry.query), 'ばっくあっぷ'].flatMap((query) =>
      [5, 100].map((limit) => ({ query, limit })),
    );
    const answer = readPath({ project }, { searches: requests });
    const lookup = createLookup(answer.document);
    for (const [position, request] of requests.entries()) {
      expect({ ok: true, ...searchEntities(lookup, request) }).toEqual(answer.searches[position]);
    }
    // Not passed because nothing is found: every query finds its entity in the first five,
    // and hiragana is not taken for katakana.
    for (const { query, expect: wanted } of curated) {
      const ids = searchEntities(lookup, { query, limit: 5 }).hits.map((hit) => hit.entity.id);
      expect(ids, query).toContain(wanted);
    }
    // A hiragana word may share a pair of characters with other hiragana (があった), but it never
    // finds what is written in katakana (バックアップ).
    const inKatakana = searchEntities(lookup, { query: 'バックアップ', limit: 100 }).hits;
    const inHiragana = searchEntities(lookup, { query: 'ばっくあっぷ', limit: 100 }).hits;
    expect(inKatakana.map((hit) => hit.entity.id)).toContain('requirement:REQ-001');
    expect(inHiragana.map((hit) => hit.entity.id)).not.toContain('requirement:REQ-001');
    expect(inHiragana.map((hit) => hit.entity.id)).not.toContain('decision:adr-0002');
  });

  it.each(FIXTURES)('%s: the same hits when only some types are wanted', (name) => {
    const { lookup, ranked, typed, answer } = get(name);
    expect(typed).toHaveLength(20);
    for (const [position, request] of typed.entries()) {
      expect({ ok: true, ...searchEntities(lookup, request) }).toEqual(
        answer.searches[ranked.length + position],
      );
    }
  });
});
