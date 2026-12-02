import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  inLanguage,
  pageView,
  textOf,
  type ClaimRecord,
  type ExplorerData,
  type Lookup,
  type VElement,
} from '../src/index.ts';
import { loadData } from './golden.ts';

/**
 * The page of a file says first what the file is for (ADR 0081, ADR 0106): its first comment, or
 * the role of its directory and the names it declares, before its own description. What a
 * commit says of it is its history, not a confirmed fact about what it is.
 */
const FILE = 'file:packages/shared/src/validate.ts';
let lookup: Lookup;
beforeAll(async () => {
  const data = await loadData('code');
  const claim = (id: string, statement: string): ClaimRecord => ({
    id,
    subjectIds: [FILE],
    statement,
    status: 'confirmed_fact',
    evidenceIds: ['ev:packages/shared/src/validate.ts'],
    confidence: 1,
    assertedBy: { kind: 'extractor', id: 'code-structure' },
    createdAt: '2026-11-27T00:00:00Z',
    updatedAt: '2026-11-27T00:00:00Z',
  });
  const withFile: ExplorerData = {
    ...data,
    index: {
      ...data.index,
      claims: [
        ...data.index.claims,
        claim(
          `claim:${FILE}/named-in/.git/commit/0123456789abcdef`,
          'Named in commit 0123456: "feat: validate a SKU".',
        ),
        claim(`claim:${FILE}/role`, 'Its file comment says: Checks that a SKU is well formed.'),
        claim(`claim:${FILE}/declares`, 'It declares: validateSku (1 in all).'),
      ],
    },
  };
  lookup = inLanguage(createLookup(withFile), 'ja');
});

describe('the page of a file', () => {
  it('says what the file is for before its description', () => {
    const page = pageView(lookup, { page: 'entity', id: FILE });
    const head = elementsOf(page).find((element) => element.attrs['data-section'] === 'entity');
    const parts = elementsOf(head as VElement);
    const role = parts.find((element) => element.attrs['data-role'] !== undefined);
    expect(role?.attrs['data-role']).toBe(`claim:${FILE}/role`);
    expect(textOf(role as VElement)).toContain('ファイルの先頭のコメントによると');
    expect(textOf(role as VElement)).toContain('Checks that a SKU is well formed.');
    const description = parts.find((element) => element.attrs['class'] === 'description');
    expect(parts.indexOf(role as VElement)).toBeLessThan(parts.indexOf(description as VElement));
  });

  it('puts what a commit says under its history, not among the confirmed facts', () => {
    const page = pageView(lookup, { page: 'entity', id: FILE });
    const elements = elementsOf(page);
    const confirmed = elements.find((element) => element.attrs['data-standing'] === 'confirmed');
    // What the head says is not listed again, so the confirmed group may hold nothing else.
    expect(confirmed === undefined ? '' : textOf(confirmed)).not.toContain('Named in commit');
    const history = elements.find((element) => element.attrs['data-history'] !== undefined);
    expect(textOf(history as VElement)).toContain('履歴');
    expect(textOf(history as VElement)).toContain('0123456');
  });
});

describe('the page of a file said by what its package is for', () => {
  // The head said "internal/query にあります。パッケージのコメントによると：…" as though it were the
  // file's own, and the list of what is said of the file said it again (the interviews of
  // 2026-11-30).
  it('says whose description it is, and says it once', async () => {
    const data = await loadData('code');
    const role = `claim:${FILE}/role`;
    const withRole: ExplorerData = {
      ...data,
      index: {
        ...data.index,
        claims: [
          ...data.index.claims,
          {
            id: role,
            subjectIds: [FILE],
            statement: 'It is in packages/shared/src, whose package comment says: Shared rules.',
            status: 'confirmed_fact',
            evidenceIds: ['ev:packages/shared/src/validate.ts'],
            confidence: 1,
            assertedBy: { kind: 'extractor', id: 'code-structure' },
            createdAt: '2026-11-27T00:00:00Z',
            updatedAt: '2026-11-27T00:00:00Z',
          },
        ],
      },
    };
    const page = pageView(inLanguage(createLookup(withRole), 'ja'), { page: 'entity', id: FILE });
    const elements = elementsOf(page);
    const head = elements.find((element) => element.attrs['data-role'] === role);
    expect(textOf(head as VElement)).toContain(
      'package packages/shared/src の説明です：原文（英語）「Shared rules.」',
    );
    const claims = elements.find((element) => element.attrs['data-section'] === 'claims');
    expect(textOf(claims as VElement)).not.toContain('Shared rules.');
  });
});
