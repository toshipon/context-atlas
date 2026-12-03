import { beforeAll, describe, expect, it } from 'vitest';
import {
  chooseLanguage,
  createLookup,
  elementsOf,
  EMPTY_PROGRESS,
  feedbackView,
  inLanguage,
  pageView,
  promptOutput,
  recordAnswer,
  textOf,
  wordsOf,
  type ExplorerData,
  type Lookup,
  type Route,
  type VNode,
} from '../src/index.ts';
import { LATIN_NAMES } from './names.ts';
import {
  FIXTURE_NAMES,
  loadBuiltAws,
  loadData,
  loadWorkspace,
  type FixtureName,
} from './golden.ts';

describe('the language of the page', () => {
  it('is the one the address asks for, else the one chosen, else the browser’s, else English', () => {
    expect(chooseLanguage({})).toBe('en');
    expect(chooseLanguage({ preferred: ['ja-JP', 'en-US'] })).toBe('ja');
    expect(chooseLanguage({ preferred: ['fr-FR', 'ja', 'en'] })).toBe('ja');
    expect(chooseLanguage({ preferred: ['fr-FR', 'de'] })).toBe('en');
    expect(chooseLanguage({ kept: 'en', preferred: ['ja-JP'] })).toBe('en');
    expect(chooseLanguage({ requested: 'ja', kept: 'en', preferred: ['en'] })).toBe('ja');
    expect(chooseLanguage({ requested: 'JA_jp' })).toBe('ja');
    // What is not a language of the explorer is passed over, wherever it comes from.
    expect(chooseLanguage({ requested: 'xx', kept: 'jap', preferred: ['ja'] })).toBe('ja');
    expect(chooseLanguage({ requested: '', kept: null, preferred: [] })).toBe('en');
  });

  // `serve --lang ja` opened its pages in English, the browser's language (the eighth interviews).
  it('is the one the server was started with before the browser’s, after the viewer’s', () => {
    expect(chooseLanguage({ served: 'ja', preferred: ['en-US'] })).toBe('ja');
    expect(chooseLanguage({ served: 'ja', kept: 'en', preferred: ['en-US'] })).toBe('en');
    expect(chooseLanguage({ requested: 'en', served: 'ja' })).toBe('en');
    expect(chooseLanguage({ served: undefined, preferred: ['ja'] })).toBe('ja');
  });
});

const loaded = new Map<FixtureName, { data: ExplorerData; lookup: Lookup }>();
beforeAll(async () => {
  for (const name of FIXTURE_NAMES) {
    const data = await loadData(name);
    loaded.set(name, { data, lookup: createLookup(data, 'ja') });
  }
});

/** Everything a reader sees or hears of a tree: its text and the attributes that are read. */
function spoken(tree: VNode): string[] {
  const out: string[] = [];
  const walk = (node: VNode): void => {
    if (typeof node === 'string') {
      out.push(node);
      return;
    }
    for (const name of ['aria-label', 'title', 'placeholder']) {
      const value = node.attrs[name];
      if (value !== undefined) out.push(value);
    }
    node.children.forEach(walk);
  };
  walk(tree);
  return out;
}

/** The pages of a fixture a reader can reach, with a question answered. */
function everyPage(lookup: Lookup): VNode[] {
  const { data } = lookup;
  const routes: Route[] = [
    { page: 'overview' },
    { page: 'search', query: '' },
    { page: 'search', query: 'backup retention' },
    { page: 'search', query: 'ないもの' },
    { page: 'type', type: data.index.entities[0]?.type ?? 'project' },
    { page: 'type', type: 'ない種類' },
    { page: 'entity', id: 'ないエンティティ' },
    { page: 'learn' },
    { page: 'question', id: 'ない問題' },
    ...data.index.entities.map((entity): Route => ({ page: 'entity', id: entity.id })),
    ...(data.learning?.questions ?? []).map((question): Route => ({
      page: 'question',
      id: question.id,
    })),
  ];
  const pages: VNode[] = routes.map((route) => pageView(lookup, route));
  for (const question of data.learning?.questions.slice(0, 6) ?? []) {
    for (const option of question.options) {
      const outcome = recordAnswer(EMPTY_PROGRESS, question, {
        option: option.id,
        confidence: 'high',
        at: data.generatedAt,
        elapsedMs: 1000,
      });
      if (outcome.ok) pages.push(feedbackView(lookup, question, outcome, question.id));
    }
  }
  pages.push(promptOutput(lookup.words, 'x'));
  return pages;
}

const NAMES = LATIN_NAMES;

describe('the explorer in Japanese', () => {
  it('says nothing in English but what the document holds', () => {
    for (const name of FIXTURE_NAMES) {
      const { data, lookup } = loaded.get(name) ?? {};
      if (!data || !lookup) throw new Error('not loaded');
      const words = [...new Set(JSON.stringify(data).match(/[A-Za-z]+/g))];
      // A diagram shortens a long name: the start of a word of the document is from it too.
      const fromDocument = { has: (word: string) => words.some((known) => known.startsWith(word)) };
      const english = new Set<string>();
      for (const page of everyPage(lookup)) {
        for (const text of spoken(page)) {
          for (const word of text.match(/[A-Za-z]{2,}/g) ?? []) {
            if (!fromDocument.has(word) && !NAMES.has(word)) english.add(word);
          }
        }
      }
      expect([...english], name).toEqual([]);
    }
  });

  it('says in Japanese what a directory is, and quotes what its README says (ADR 0065)', async () => {
    const lookup = createLookup(await loadWorkspace(), 'ja');
    const said = 'README によると：Nagare の Azure 基盤を Terraform で管理するリポジトリです。';
    const page = textOf(pageView(lookup, { page: 'entity', id: 'dir:nagare-infra' }));
    expect(page).toContain(`ディレクトリ nagare-infra。${said}`);
    expect(page).not.toContain('Its README says');
  });

  it('marks the page as Japanese and offers the switch back, with the language pressed', () => {
    const { lookup } = loaded.get('aws') ?? {};
    if (!lookup) throw new Error('not loaded');
    const page = pageView(lookup, { page: 'overview' });
    expect(page.attrs['lang']).toBe('ja');
    const buttons = elementsOf(page).filter(
      (element) => element.attrs['data-action'] === 'language',
    );
    expect(
      buttons.map((button) => [
        button.attrs['data-language'],
        button.attrs['lang'],
        button.attrs['aria-pressed'],
        textOf(button),
      ]),
    ).toEqual([
      ['en', 'en', 'false', 'English'],
      ['ja', 'ja', 'true', '日本語'],
    ]);
    const english = pageView(inLanguage(lookup, 'en'), { page: 'overview' });
    expect(english.attrs['lang']).toBe('en');
    expect(textOf(english)).toContain('Known gaps');
    expect(textOf(page)).toContain('既知のギャップ');
    expect(textOf(page)).not.toContain('Known gaps');
  });

  it('keeps every data attribute, so that what a test or a script reads is the same', () => {
    const { lookup } = loaded.get('aws') ?? {};
    if (!lookup) throw new Error('not loaded');
    const attributes = (tree: VNode): string[] =>
      elementsOf(tree).flatMap((element) =>
        Object.entries(element.attrs)
          .filter(([key]) => key.startsWith('data-') || key === 'href' || key === 'class')
          .map(([key, value]) => `${key}=${value}`),
      );
    for (const route of [
      { page: 'overview' },
      { page: 'entity', id: 'decision:adr-0003' },
      { page: 'learn' },
    ] as const) {
      expect(attributes(pageView(lookup, route))).toEqual(
        attributes(pageView(inLanguage(lookup, 'en'), route)),
      );
    }
  });

  it('has a word for everything the English words say', () => {
    const shape = (value: unknown): unknown =>
      typeof value === 'function'
        ? `function/${String(value.length)}`
        : Array.isArray(value)
          ? value.length
          : value !== null && typeof value === 'object'
            ? Object.fromEntries(Object.entries(value).map(([key, inner]) => [key, shape(inner)]))
            : typeof value;
    expect(shape(wordsOf('ja'))).toEqual(shape(wordsOf('en')));
  });
});

describe('the words of the names of a record (ADR 0096)', () => {
  it('are those of the one table, on every list of a page in Japanese', async () => {
    const lookup = createLookup(await loadBuiltAws(), 'ja');
    const types = elementsOf(pageView(lookup, { page: 'overview' }))
      .filter((element) => element.attrs['class'] === 'type')
      .map((element) => textOf(element));
    expect(types).toContain('ファイル');
    expect(types).toContain('設定');
    expect(types).not.toContain('code:file');
    expect(types).not.toContain('configuration');
    const words = wordsOf('ja');
    expect(words.typeName('aws:db_instance')).toBe('aws:db_instance');
    expect(words.gap.insufficient_evidence).toBe('確かめられない根拠');
    expect(words.status.confirmed_fact).toBe('確定した事実');
    expect(words.relationship('part_of')).toBe('一部（part_of）');
    expect(wordsOf('en').typeName('code:file')).toBe('code:file');
  });
});

describe('what a source wrote in English, on a Japanese page (ADR 0096)', () => {
  it('is shown as it came, said to be English, and nothing in Japanese is', async () => {
    const lookup = createLookup(await loadBuiltAws(), 'ja');
    const page = pageView(lookup, { page: 'entity', id: 'decision:adr-0003' });
    const title = elementsOf(page).find((element) => element.tag === 'h1');
    // The title of a decision record is a name, said as it is (the eighth interviews).
    expect(title && textOf(title)).toBe('ADR 0003: Database backup retention');
    expect(title && elementsOf(title).some((element) => element.attrs['lang'] === 'en')).toBe(true);
    const words = wordsOf('ja');
    expect(words.sourceText('Set the backup retention period to 14 days.')).toBe(
      '原文（英語）「Set the backup retention period to 14 days.」',
    );
    expect(words.sourceText('受注データベースのバックアップ')).toBe(
      '受注データベースのバックアップ',
    );
    expect(words.sourceText('aws_db_instance.orders')).toBe('aws_db_instance.orders');
    expect(wordsOf('en').sourceText('Set the backup retention period.')).toBe(
      'Set the backup retention period.',
    );
    const english = pageView(inLanguage(lookup, 'en'), { page: 'entity', id: 'decision:adr-0003' });
    expect(textOf(english)).not.toContain('原文');
  });
});

describe('what the command line wrote, in Japanese', () => {
  it('has a Japanese sentence for every rule and every fixed sentence of every question', () => {
    const japanese = wordsOf('ja');
    for (const name of FIXTURE_NAMES) {
      const { data } = loaded.get(name) ?? {};
      if (!data) throw new Error('not loaded');
      const sentences = new Set<string>(data.answeringRules);
      for (const question of data.learning?.questions ?? []) {
        sentences.add(question.objective).add(question.prompt).add(question.explanation);
        for (const given of question.given) sentences.add(given.label);
        if (question.kind === 'true_false') {
          for (const option of question.options) sentences.add(option.text);
        }
      }
      const untranslated = [...sentences].filter((text) => japanese.sentence(text) === text);
      expect(untranslated, name).toEqual([]);
    }
  });

  it('never translates what a source wrote, even when it reads like a sentence of the table', () => {
    const japanese = wordsOf('ja');
    expect(japanese.sentence('Part')).toBe('部品');
    expect(japanese.sentence('part')).toBe('part');
    expect(japanese.sentence('constructor')).toBe('constructor');
    expect(japanese.sentence('__proto__')).toBe('__proto__');
    // An option of a question of choice is a name or a statement from a source.
    const { data, lookup } = loaded.get('aws') ?? {};
    if (!data || !lookup) throw new Error('not loaded');
    const question = data.learning?.questions.find((item) => item.kind === 'multiple_choice');
    if (!question) throw new Error('no question');
    const named = {
      ...data,
      learning: {
        ...(data.learning ?? { storeId: '', total: 0, notAsked: {}, questions: [] }),
        questions: [
          {
            ...question,
            options: question.options.map((option, index) =>
              index === 0 ? { id: option.id, text: 'True' } : option,
            ),
          },
        ],
      },
    } as ExplorerData;
    const page = pageView(createLookup(named, 'ja'), { page: 'question', id: question.id });
    expect(textOf(page)).toContain('True');
  });
});
