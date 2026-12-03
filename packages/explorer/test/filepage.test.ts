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
    // Its own description only names the file, and is not said (the eighth interviews).
    const description = parts.find((element) => element.attrs['class'] === 'description');
    expect(description).toBeUndefined();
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

describe('the page of a file that says nothing of itself', () => {
  // The head of internal/cli/ask.go was the description of its package, with the lines of
  // another file; the list under it said nothing was recorded; and `atlas` in the sentence broke
  // the text into a column (the seventh interviews).
  const COMMAND = 'capability:kura/kura-validate';
  const role = `claim:${FILE}/role`;
  const fields = {
    status: 'inference' as const,
    evidenceIds: ['ev:packages/shared/src/validate.ts'],
    confidence: 0.6,
    assertedBy: { kind: 'extractor' as const, id: 'features' },
    createdAt: '2026-11-27T00:00:00Z',
    updatedAt: '2026-11-27T00:00:00Z',
  };
  let page: VElement;
  beforeAll(async () => {
    const data = await loadData('code');
    const withCommand: ExplorerData = {
      ...data,
      index: {
        ...data.index,
        entities: [
          ...data.index.entities,
          { ...fields, id: COMMAND, type: 'capability', name: 'kura validate', description: '' },
        ],
        relationships: [
          ...data.index.relationships,
          { ...fields, id: `rel:${FILE}/implements`, type: 'implements', from: FILE, to: COMMAND },
        ],
        claims: [
          ...data.index.claims,
          {
            ...fields,
            status: 'confirmed_fact',
            confidence: 1,
            assertedBy: { kind: 'extractor', id: 'code-structure' },
            id: role,
            subjectIds: [FILE],
            statement:
              'It is in packages/shared/src, whose package comment says: The `kura` rules.',
          },
        ],
      },
    };
    page = pageView(inLanguage(createLookup(withCommand), 'ja'), { page: 'entity', id: FILE });
  });

  it('says first what the file does, as an inference, then whose description the rest is', () => {
    const head = elementsOf(page).find((element) => element.attrs['data-section'] === 'entity');
    const parts = elementsOf(head as VElement);
    const own = parts.find((element) => element.attrs['data-file-role'] !== undefined);
    expect(textOf(own as VElement)).toContain('kura validate を実装するファイル（推定）');
    const of = parts.find(
      (element) =>
        element.attrs['class'] === 'sentence' &&
        textOf(element).includes('package packages/shared/src の説明です'),
    );
    expect(of).toBeDefined();
    expect(parts.indexOf(own as VElement)).toBeLessThan(parts.indexOf(of as VElement));
  });

  it('does not say that nothing is recorded of what the head says', () => {
    const claims = elementsOf(page).find((element) => element.attrs['data-section'] === 'claims');
    expect(textOf(claims as VElement)).not.toContain('記録されていません');
  });

  it('keeps a piece of code in the sentence it is in', () => {
    const of = elementsOf(page).find((element) => element.attrs['data-role'] === role);
    const code = elementsOf(of as VElement).find((element) => element.tag === 'code');
    const sentence = elementsOf(of as VElement).find((element) =>
      element.children.includes(code as VElement),
    );
    expect(sentence?.attrs['class']).toBe('sentence');
  });
});

describe('the description a file has of itself', () => {
  // The page of internal/cli/ask.go said 「ファイル internal/cli/ask.go。」: a sentence that says
  // nothing the heading does not (the eighth interviews). It is not said.
  it('is not said when it only names the file', () => {
    const page = pageView(lookup, { page: 'entity', id: FILE });
    expect(textOf(page)).not.toContain(`ファイル ${FILE.slice('file:'.length)}。`);
    const english = pageView(inLanguage(lookup, 'en'), { page: 'entity', id: FILE });
    expect(textOf(english)).not.toContain(`File ${FILE.slice('file:'.length)}.`);
  });
});

/**
 * The page of a file says what changing it breaks, as `atlas impact` counts it, why the counts are
 * a lower bound, and three tests to look at first with why (the ninth interviews).
 */
describe('what changing a file breaks', () => {
  it('is said with the counts, the reason they are a lower bound and the tests to look at first', async () => {
    const data = await loadData('code');
    const test = data.index.entities.find(
      (entity) => entity.id.startsWith('file:') && entity.id !== FILE,
    );
    expect(test).toBeDefined();
    const withImpact: ExplorerData = {
      ...data,
      impacts: {
        [FILE]: {
          counts: { code: 4, test: 2, document: 1 },
          complete: false,
          incomplete: ['gap', 'limit'],
          firstTests: [{ id: test?.id ?? '', why: 'uses', distance: 2, uses: 'validateSku' }],
        },
      },
    };
    const ja = inLanguage(createLookup(withImpact), 'ja');
    const page = pageView(ja, { page: 'entity', id: FILE });
    const section = elementsOf(page).find((element) => element.attrs['data-section'] === 'breaks');
    expect(section).toBeDefined();
    const said = textOf(section as VElement);
    expect(said).toContain('これを変えると何が壊れるか');
    expect(said).toContain(
      '変えると、コード 4 件・テスト 2 件・文書 1 件に影響します（atlas impact が数えたもの）。',
    );
    expect(said).toContain(
      '件数は下限です：届く先に不明・食い違い・未解析のものがある、上限で打ち切った。',
    );
    expect(said).toContain('（これが宣言する validateSku を使う）');
    const first = elementsOf(section as VElement).find(
      (element) => element.attrs['data-first-test'] !== undefined,
    );
    expect(first?.attrs['data-why']).toBe('uses');
    const en = createLookup(withImpact);
    expect(textOf(pageView(en, { page: 'entity', id: FILE }))).toContain(
      'Changing it affects 4 of code, 2 tests and 1 documents, as atlas impact counts them.',
    );
    // A page of what is not a file of code says nothing of it.
    const other = pageView(ja, { page: 'entity', id: test?.id ?? '' });
    expect(elementsOf(other).some((element) => element.attrs['data-section'] === 'breaks')).toBe(
      false,
    );
  });
});
