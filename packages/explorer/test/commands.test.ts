import { beforeAll, describe, expect, it } from 'vitest';
import {
  createLookup,
  elementsOf,
  inLanguage,
  pageView,
  textOf,
  type ExplorerData,
  type Lookup,
  type VElement,
} from '../src/index.ts';
import type {
  ClaimRecord,
  EntityRecord,
  RelationshipRecord,
  WikiJson,
  WikiPageJson,
} from '../src/data.ts';
import { loadBigPicture } from './golden.ts';

/**
 * The commands of a README stand for the features of a project of code (ADR 0055); the page of
 * one says what code implements it, and the card of the Overview what each main part is for
 * (ADR 0081). The records are added to the big-picture fixture's document.
 */

let lookup: Lookup;
const COMMAND = 'capability:kura/kura-serve';
const PAGE = `feature:${COMMAND}`;
beforeAll(async () => {
  const base = await loadBigPicture();
  const evidence = base.index.evidence[0]?.id ?? '';
  const asserted = {
    status: 'confirmed_fact' as const,
    evidenceIds: [evidence],
    confidence: 1,
    assertedBy: { kind: 'extractor' as const, id: 'test' },
    createdAt: '2026-11-29T00:00:00Z',
    updatedAt: '2026-11-29T00:00:00Z',
  };
  const entities: EntityRecord[] = [
    {
      ...asserted,
      id: COMMAND,
      type: 'capability',
      name: 'kura serve',
      description: 'A command of kura, as the README shows it.',
    },
    {
      ...asserted,
      id: 'file:internal/cli/serve.go',
      type: 'code:file',
      name: 'internal/cli/serve.go',
      description: 'File internal/cli/serve.go.',
    },
    {
      ...asserted,
      id: 'dir:internal/serve',
      type: 'code:directory',
      name: 'internal/serve',
      description: 'Directory internal/serve.',
    },
  ];
  const relationships: RelationshipRecord[] = [
    {
      ...asserted,
      status: 'inference',
      confidence: 0.6,
      id: 'rel:implements',
      type: 'implements',
      from: 'file:internal/cli/serve.go',
      to: COMMAND,
    },
  ];
  const box = base.wiki?.architecture.boxes.find((candidate) =>
    base.wiki?.architecture.layers.some(
      (layer) =>
        layer.id === candidate.layer && layer.role !== 'users' && layer.role !== 'external',
    ),
  );
  const claims: ClaimRecord[] = [
    {
      ...asserted,
      id: 'claim:role-of-the-part',
      subjectIds: ['dir:internal/serve'],
      statement: 'Its package comment says: Package serve answers on 127.0.0.1.',
    },
  ];
  const page: WikiPageJson = {
    id: PAGE,
    number: '4.9',
    kind: 'feature',
    title: 'kura serve',
    subject: COMMAND,
    parent: 'features',
    children: [],
    related: [],
    records: [COMMAND],
    evidence: [evidence],
    command: {
      packages: ['dir:internal/serve'],
      files: ['file:internal/cli/serve.go'],
      tests: [],
      decisions: [],
    },
  };
  const wiki = base.wiki;
  if (wiki === undefined || box === undefined) throw new Error('the fixture has a wiki');
  const data: ExplorerData = {
    ...base,
    index: {
      ...base.index,
      entities: [...base.index.entities, ...entities],
      relationships: [...base.index.relationships, ...relationships],
      claims: [...base.index.claims, ...claims],
    },
    wiki: {
      ...wiki,
      pages: [...wiki.pages, page],
      architecture: {
        ...wiki.architecture,
        boxes: wiki.architecture.boxes.map((candidate) =>
          candidate.id === box.id ? { ...candidate, role: 'claim:role-of-the-part' } : candidate,
        ),
      },
    },
  };
  lookup = inLanguage(createLookup(data), 'ja');
});

describe('the page of a command of the README', () => {
  it('lists the code that implements it, as an inference', () => {
    const page = pageView(lookup, { page: 'wiki', id: PAGE });
    const section = elementsOf(page).find((element) => element.attrs['data-section'] === 'files');
    expect(section, 'a section of the code').toBeDefined();
    expect(textOf(section as VElement)).toContain('主なファイル（推定）');
    const link = elementsOf(section as VElement).find(
      (element) => element.attrs['data-ref'] === 'file:internal/cli/serve.go',
    );
    expect(link?.attrs['href']).toBe('#/entity/file%3Ainternal%2Fcli%2Fserve.go');
  });
});

describe('the page of a command, as a feature (ADR 0115)', () => {
  it('says its package, its files, its tests and its decision records, or that none is recorded', () => {
    const page = pageView(lookup, { page: 'wiki', id: PAGE });
    const section = (name: string): string => {
      const found = elementsOf(page).find((element) => element.attrs['data-section'] === name);
      return found === undefined ? '' : textOf(found);
    };
    expect(section('packages')).toContain('実装している package（推定）');
    expect(section('packages')).toContain('internal/serve');
    expect(section('files')).toContain('internal/cli/serve.go');
    expect(section('tests')).toContain('テスト（推定）');
    expect(section('tests')).toContain('記録なし');
    expect(section('decisions')).toContain('関係する決定記録（推定）');
    expect(section('decisions')).toContain('記録なし');
  });
});

describe('the card of the Overview', () => {
  it('says what a main part is for, as the claim of its directory says', () => {
    const home = pageView(lookup, { page: 'wiki', id: 'overview' });
    const parts = elementsOf(home).find((element) => element.attrs['data-parts'] === 'true');
    expect(parts, 'the main parts are a list').toBeDefined();
    expect(textOf(parts as VElement)).toContain(
      'パッケージのコメントによると：原文（英語）「Package serve answers on 127.0.0.1.」',
    );
  });
});

describe('the main parts of a drawing of the code (ADR 0115)', () => {
  let code: Lookup;
  const PARTS = 14;
  beforeAll(async () => {
    const base = await loadBigPicture();
    if (base.wiki === undefined) throw new Error('the fixture has a wiki');
    // No drawing of the context: the parts are those of the drawing of the code.
    const wiki = Object.fromEntries(
      Object.entries(base.wiki).filter(([key]) => key !== 'context'),
    ) as Omit<WikiJson, 'context'>;
    const evidence = base.index.evidence[0]?.id ?? '';
    const asserted = {
      status: 'confirmed_fact' as const,
      evidenceIds: [evidence],
      confidence: 1,
      assertedBy: { kind: 'extractor' as const, id: 'test' },
      createdAt: '2026-11-29T00:00:00Z',
      updatedAt: '2026-11-29T00:00:00Z',
    };
    // Fourteen packages: two of them one box ("source"), only some saying what they are for.
    const names = Array.from({ length: PARTS }, (_, n) =>
      n < 2 ? `internal/source${n === 0 ? 'fs' : 'git'}` : `internal/part${String(n)}`,
    );
    const entities: EntityRecord[] = names.map((name) => ({
      ...asserted,
      id: `dir:${name}`,
      type: 'code:directory',
      name,
      description: `Directory ${name}.`,
    }));
    const claims: ClaimRecord[] = names
      .filter((_, n) => n % 2 === 0)
      .map((name) => ({
        ...asserted,
        id: `claim:dir:${name}/role`,
        subjectIds: [`dir:${name}`],
        statement: `Its package comment says: Package ${name.slice(9)} does one thing.`,
      }));
    const boxes = [
      {
        id: 'box:code:internal/sourcefs',
        label: 'source',
        detail: 'sourcefs, sourcegit',
        members: 2,
        layer: 'edge',
        records: ['dir:internal/sourcefs', 'dir:internal/sourcegit'],
        evidence: [evidence],
      },
      ...names.slice(2).map((name, n) => ({
        id: `box:code:${name}`,
        label: name.slice(9),
        layer: n < 6 ? 'apps' : 'data',
        records: [`dir:${name}`],
        evidence: [evidence],
        ...(n % 2 === 0 ? { role: `claim:dir:${name}/role` } : {}),
      })),
    ];
    const data: ExplorerData = {
      ...base,
      index: {
        ...base.index,
        entities: [...base.index.entities, ...entities],
        claims: [...base.index.claims, ...claims],
      },
      wiki: {
        ...wiki,
        architecture: {
          ...wiki.architecture,
          source: 'code',
          layers: [
            { id: 'edge', role: 'edge', named: 'commands' },
            { id: 'apps', role: 'apps', named: 'processing' },
            { id: 'data', role: 'data', named: 'storage' },
          ],
          boxes,
          arrows: [],
        },
      },
    };
    code = inLanguage(createLookup(data), 'ja');
  });

  it('lists every package one line each, by layer, and says where a missing role would be written', () => {
    const home = pageView(code, { page: 'wiki', id: 'overview' });
    const parts = elementsOf(home).find((element) => element.attrs['data-parts'] === 'true');
    expect(parts, 'the main parts are a list').toBeDefined();
    const lines = elementsOf(parts as VElement).filter((element) => element.tag === 'li');
    expect(lines).toHaveLength(PARTS);
    const text = textOf(parts as VElement);
    expect(text).toContain('internal/sourcefs');
    expect(text).toContain('Package sourcefs does one thing.');
    expect(text).toContain('internal/sourcegit');
    expect(text).toContain('説明の記録なし（書くなら package のコメントに）');
    // Many parts are folded by layer.
    const folds = elementsOf(parts as VElement).filter((element) => element.tag === 'details');
    expect(folds).toHaveLength(3);
  });
});

describe('a line of what a package is for and a title of a decision record in Japanese (ADR 0120)', () => {
  let said: Lookup;
  let decisionId = '';
  beforeAll(() => {
    const evidence = lookup.data.index.evidence[0];
    if (evidence === undefined) throw new Error('the fixture has evidence');
    const citation = {
      evidenceId: evidence.id,
      sourceId: evidence.locator.sourceId,
      path: evidence.locator.path,
      lines: { start: 1, end: 1 },
      quote: 'Package serve answers',
    };
    const item = (kind: 'role' | 'decision-title', subject: string, text: string) => ({
      kind,
      subject,
      title: subject,
      language: 'ja',
      status: 'inference' as const,
      generatedBy: { kind: 'agent' as const, id: 'fake:explainer' },
      generatedAt: '2026-11-30T00:00:00Z',
      sentences: [{ text, citations: [citation] }],
      proposed: 1,
      dropped: 0,
    });
    const decision = lookup.data.index.entities.find((one) => one.type === 'decision');
    if (decision === undefined) throw new Error('the fixture has a decision record');
    decisionId = decision.id;
    const wiki = lookup.data.wiki;
    if (wiki === undefined) throw new Error('the fixture has a wiki');
    said = inLanguage(
      createLookup({
        ...lookup.data,
        wiki: {
          ...wiki,
          pages: wiki.pages.map((page) =>
            page.id === PAGE && page.command !== undefined
              ? { ...page, command: { ...page.command, decisions: [decision.id] } }
              : page,
          ),
        },
        explanations: {
          notice: '',
          items: [
            item('role', 'dir:internal/serve', 'serve は 127.0.0.1 で答えるパッケージです。'),
            item('decision-title', decision.id, '決定記録の題名の日本語の要約です。'),
          ],
        },
      }),
      'ja',
    );
  });

  it('shows the summary as an inference, and the source as it is without one', () => {
    const parts = (view: Lookup): string => {
      const home = pageView(view, { page: 'wiki', id: 'overview' });
      const found = elementsOf(home).find((element) => element.attrs['data-parts'] === 'true');
      return found === undefined ? '' : textOf(found);
    };
    expect(parts(said)).toContain('serve は 127.0.0.1 で答えるパッケージです。');
    expect(parts(said)).toContain('生成した要約・推測');
    expect(parts(said)).not.toContain('原文（英語）「Package serve answers on 127.0.0.1.」');
    expect(parts(lookup)).toContain('原文（英語）「Package serve answers on 127.0.0.1.」');
  });

  it('says the title of a decision record on the page of a command, as an inference', () => {
    const page = pageView(said, { page: 'wiki', id: PAGE });
    const section = elementsOf(page).find(
      (element) => element.attrs['data-section'] === 'decisions',
    );
    expect(section, 'a section of the decision records').toBeDefined();
    const text = textOf(section as VElement);
    expect(text).toContain('決定記録の題名の日本語の要約です。');
    expect(text).toContain('生成した要約・推測');
    const link = elementsOf(section as VElement).find(
      (element) => element.attrs['data-ref'] === decisionId,
    );
    expect(link, 'the record is still linked').toBeDefined();
  });
});
