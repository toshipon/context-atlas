import { beforeAll, describe, expect, it } from 'vitest';
import {
  numberCitations,
  readAnswer,
  readAnswerEvent,
  readKeptThreads,
  type ChatTurn,
} from '../src/chat.ts';
import { createLookup, elementsOf, textOf, type ExplorerData, type Lookup } from '../src/index.ts';
import { chatReducer, NO_THREADS, shownThread, type ChatState } from '../src/threads.ts';
import { chatView } from '../src/views/chat.ts';
import { loadData } from './golden.ts';

/** One thread, shown, of these turns. */
function one(turns: readonly ChatTurn[]): ChatState {
  return { threads: [{ key: 't1', conversation: 'c0ffee', turns }], shown: 't1', made: 1 };
}

/** An answer as the server sends it, of an invented project. */
function sent(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    conversation: 'c0ffee',
    question: 'Who sends invoices?',
    found: true,
    status: 'inference',
    generatedBy: { kind: 'agent', id: 'fake:explainer' },
    language: 'en',
    sentences: [
      {
        text: 'Invoices are sent by `invoice-mailer`.',
        citations: [
          {
            evidenceId: 'ev:one',
            sourceId: 'src:docs',
            path: 'billing.md',
            lines: { start: 3, end: 5 },
            quote: 'sent by',
          },
        ],
      },
      {
        text: 'It reads `billing-events`.',
        citations: [
          {
            evidenceId: 'ev:two',
            sourceId: 'src:docs',
            path: 'queue.md',
            lines: { start: 2, end: 2 },
          },
          {
            evidenceId: 'ev:one',
            sourceId: 'src:docs',
            path: 'billing.md',
            lines: { start: 3, end: 5 },
          },
        ],
      },
    ],
    proposed: 4,
    dropped: { quote_not_in_cited_lines: 1, unknown_excerpt: 1 },
    notice: 'An inference, not a record.',
    excerpts: [],
    notOptedIn: {},
    ...overrides,
  };
}

describe('what the server answers', () => {
  it('is read once, and refused whole when it is not an answer', () => {
    const answer = readAnswer(sent());
    expect(answer?.found).toBe(true);
    expect(answer?.dropped).toBe(2);
    expect(answer?.sentences).toHaveLength(2);
    for (const broken of [
      null,
      'text',
      sent({ status: 'confirmed_fact' }),
      sent({ sentences: [{ text: 'x', citations: [] }] }),
      sent({
        sentences: [
          {
            text: 'x',
            citations: [{ evidenceId: 'e', sourceId: 's', path: 'p', lines: { start: 5, end: 2 } }],
          },
        ],
      }),
      sent({ conversation: 7 }),
      sent({ dropped: { a: -1 } }),
    ]) {
      expect(readAnswer(broken)).toBeUndefined();
    }
  });

  it('numbers its citations in the order they are first cited', () => {
    const answer = readAnswer(sent());
    if (!answer) throw new Error('no answer');
    const { sentences, citations } = numberCitations(answer.sentences);
    expect(sentences.map((sentence) => sentence.numbers)).toEqual([[1], [2, 1]]);
    expect(citations.map(({ citation }) => citation.path)).toEqual(['billing.md', 'queue.md']);
  });
});

describe('the panel', () => {
  let data: ExplorerData;
  let lookup: Lookup;
  beforeAll(async () => {
    data = await loadData('aws');
    lookup = createLookup(data, 'en');
  });

  it('says in the page of a file that atlas serve answers questions, and has no field', () => {
    const panel = chatView(lookup, NO_THREADS);
    expect(panel.attrs['data-chat']).toBe('file');
    expect(textOf(panel)).toContain('atlas serve');
    expect(elementsOf(panel).some((element) => element.tag === 'form')).toBe(false);
  });

  it('in a served page, marks an answer an inference and lists its citations by number', () => {
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'en');
    // A piece of evidence of the fixture, so that its citation leads to the record.
    const evidence = data.index.evidence[0];
    if (!evidence) throw new Error('no evidence');
    const answer = readAnswer(
      sent({
        sentences: [
          {
            text: 'It is `kept`.',
            citations: [
              {
                evidenceId: evidence.id,
                sourceId: 'src:docs',
                path: 'billing.md',
                lines: { start: 3, end: 5 },
              },
            ],
          },
        ],
      }),
    );
    const turns: ChatTurn[] = [{ question: 'Who sends invoices?', ...(answer ? { answer } : {}) }];
    const panel = chatView(served, one(turns));
    const text = textOf(panel);
    expect(panel.attrs['data-chat']).toBe('served');
    expect(text).toContain('Inferred by fake:explainer');
    expect(text).toContain('[1]');
    expect(text).toContain('billing.md:3-5');
    expect(text).toContain('2 sentences were not shown');
    const links = elementsOf(panel).filter((element) => element.tag === 'a');
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) expect(link.attrs['href']).toMatch(/^#\/entity\//);
    expect(elementsOf(panel).some((element) => element.attrs['data-badge'] === 'inference')).toBe(
      true,
    );
  });

  it('says that no record answers a question, and waits while one is asked', () => {
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'ja');
    const notFound = readAnswer(sent({ found: false, sentences: [], dropped: {} }));
    const panel = chatView(
      served,
      one([
        { question: 'ロゴの色は？', ...(notFound ? { answer: notFound } : {}) },
        { question: '次は？' },
      ]),
    );
    expect(textOf(panel)).toContain('この質問に答える記録は見つかりませんでした。');
    expect(textOf(panel)).toContain('問い合わせています');
    const disabled = elementsOf(panel).filter((element) => element.attrs['disabled'] !== undefined);
    expect(disabled.map((element) => element.tag).sort()).toEqual(['button', 'button', 'textarea']);
  });
});

describe('what an answer says of itself (ADR 0050)', () => {
  it('says what the document of each citation is, and that only part could be checked', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'ja');
    const answer = readAnswer(
      sent({
        partial: true,
        sentences: [
          {
            text: 'It is `kept`.',
            citations: [
              {
                evidenceId: 'ev:one',
                sourceId: 'src:docs',
                path: '事前調査/billing.md',
                lines: { start: 3, end: 5 },
                kind: 'research',
              },
            ],
          },
        ],
      }),
    );
    expect(answer?.partial).toBe(true);
    const panel = chatView(served, one([{ question: 'q', ...(answer ? { answer } : {}) }]));
    const text = textOf(panel);
    expect(text).toContain('事前調査');
    expect(text).toContain('回答の一部しか確かめられませんでした');
    expect(elementsOf(panel).some((element) => element.attrs['data-kind'] === 'research')).toBe(
      true,
    );
    expect(readAnswer(sent({ partial: 'yes' }))).toBeUndefined();
    expect(
      readAnswer(
        sent({
          sentences: [
            {
              text: 'x',
              citations: [
                {
                  evidenceId: 'e',
                  sourceId: 's',
                  path: 'p',
                  lines: { start: 1, end: 1 },
                  kind: 'rumour',
                },
              ],
            },
          ],
        }),
      ),
    ).toBeUndefined();
  });
});

describe('an answer as a reader reads it (ADR 0051)', () => {
  it('is one paragraph, each sentence as it is shown, the subject said once', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'ja');
    const citation = {
      evidenceId: 'ev:one',
      sourceId: 'src:docs',
      path: 'jobs.md',
      lines: { start: 3, end: 3 },
    };
    const answer = readAnswer(
      sent({
        sentences: [
          { text: '定期のジョブは、毎日動く。', citations: [citation] },
          {
            text: '定期のジョブは、3 回まで再実行する。',
            shown: '3 回まで再実行する。',
            citations: [citation],
          },
        ],
        dropped: {},
      }),
    );
    const panel = chatView(served, one([{ question: 'q', ...(answer ? { answer } : {}) }]));
    const paragraphs = elementsOf(panel).filter(
      (element) => element.attrs['class'] === 'chat__sentence',
    );
    expect(paragraphs).toHaveLength(1);
    expect(textOf(paragraphs[0] ?? panel)).toBe(
      '定期のジョブは、毎日動く。 [1] 3 回まで再実行する。 [1]',
    );
  });

  it('says that nothing could be checked, apart from finding no record', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'ja');
    const answer = readAnswer(
      sent({
        found: false,
        unverified: true,
        sentences: [],
        dropped: { quote_not_in_cited_lines: 6 },
      }),
    );
    expect(answer?.unverified).toBe(true);
    const text = textOf(chatView(served, one([{ question: 'q', ...(answer ? { answer } : {}) }])));
    expect(text).toContain('確かめられた文がありません');
    expect(text).toContain('6');
    expect(text).not.toContain('この質問に答える記録は見つかりませんでした');
  });
});

describe('the threads of questions (ADR 0052)', () => {
  const answerOf = (question: string, conversation: string) => {
    const answer = readAnswer(sent({ question, conversation }));
    if (!answer) throw new Error('no answer');
    return answer;
  };

  it('makes a thread of the first question, and asks the next in the thread shown', () => {
    let state = chatReducer(NO_THREADS, { kind: 'ask', question: 'Who sends invoices?' });
    expect(state.threads).toHaveLength(1);
    expect(state.shown).toBe('t1');
    // A question cannot be asked while the one before it waits.
    expect(chatReducer(state, { kind: 'ask', question: 'And?' })).toBe(state);
    state = chatReducer(state, { kind: 'started', key: 't1', conversation: 'c1' });
    state = chatReducer(state, {
      kind: 'answered',
      key: 't1',
      answer: answerOf('Who sends invoices?', 'c1'),
    });
    state = chatReducer(state, { kind: 'ask', question: 'And when?' });
    expect(shownThread(state)?.turns.map((turn) => turn.question)).toEqual([
      'Who sends invoices?',
      'And when?',
    ]);
    expect(shownThread(state)?.conversation).toBe('c1');
  });

  it('puts an answer in the thread it was asked in, whichever thread is shown', () => {
    let state = chatReducer(NO_THREADS, { kind: 'ask', question: 'first' });
    state = chatReducer(state, { kind: 'new' });
    expect(shownThread(state)).toBeUndefined();
    state = chatReducer(state, { kind: 'ask', question: 'second' });
    expect(state.shown).toBe('t2');
    const sentence = readAnswer(sent())?.sentences[0];
    if (!sentence) throw new Error('no sentence');
    state = chatReducer(state, { kind: 'written', key: 't1', sentence });
    state = chatReducer(state, { kind: 'answered', key: 't1', answer: answerOf('first', 'c1') });
    const first = state.threads.find((thread) => thread.key === 't1');
    expect(first?.turns[0]?.answer?.conversation).toBe('c1');
    expect(shownThread(state)?.turns[0]?.answer).toBeUndefined();
    // The list puts the thread asked last first.
    expect(state.threads.map((thread) => thread.key)).toEqual(['t2', 't1']);
  });

  it('removes a thread, and lists the threads the server kept after the ones it shows', () => {
    let state = chatReducer(NO_THREADS, {
      kind: 'kept',
      threads: [
        { conversation: 'c7', answers: [answerOf('kept one', 'c7')] },
        { conversation: 'c8', answers: [answerOf('kept two', 'c8')] },
      ],
    });
    // A page opened again shows the thread asked last.
    expect(state.shown).toBe('t1');
    expect(shownThread(state)?.turns[0]?.question).toBe('kept one');
    state = chatReducer(state, { kind: 'remove', key: 't1' });
    expect(state.shown).toBe('');
    expect(state.threads.map((thread) => thread.conversation)).toEqual(['c8']);
    // Listed again, a thread the page shows is not added twice.
    state = chatReducer(state, {
      kind: 'kept',
      threads: [{ conversation: 'c8', answers: [answerOf('kept two', 'c8')] }],
    });
    expect(state.threads).toHaveLength(1);
  });

  it('reads the lines the server sends while it answers, and refuses what is not one', () => {
    expect(readAnswerEvent({ type: 'start', conversation: 'c1' })).toEqual({
      kind: 'started',
      conversation: 'c1',
    });
    const written = readAnswerEvent({
      type: 'sentence',
      sentence: sent()['sentences'] && (sent()['sentences'] as unknown[])[0],
    });
    expect(written?.kind).toBe('written');
    expect(readAnswerEvent({ type: 'answer', ...sent() })?.kind).toBe('answered');
    for (const broken of [
      null,
      { type: 'start' },
      { type: 'sentence', sentence: { text: 'x', citations: [] } },
      { type: 'answer', ...sent({ status: 'confirmed_fact' }) },
      { type: 'other' },
    ]) {
      expect(readAnswerEvent(broken)).toBeUndefined();
    }
    expect(readKeptThreads({ threads: [{ conversation: 'c1', answers: [sent()] }] })).toHaveLength(
      1,
    );
    expect(
      readKeptThreads({ threads: [{ conversation: 'c1', answers: [sent({ status: 'x' })] }] }),
    ).toBeUndefined();
    expect(readKeptThreads({ threads: 'none' })).toBeUndefined();
  });

  it('lists the threads, marks the one shown and the one waiting, and shows what was checked so far', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'en');
    const sentence = readAnswer(sent())?.sentences[0];
    if (!sentence) throw new Error('no sentence');
    let state = chatReducer(NO_THREADS, { kind: 'ask', question: 'Who sends invoices?' });
    state = chatReducer(state, { kind: 'written', key: 't1', sentence });
    state = chatReducer(state, { kind: 'new' });
    state = chatReducer(state, { kind: 'ask', question: 'What are retries?' });
    state = chatReducer(state, { kind: 'show', key: 't1' });
    const panel = chatView(served, state);
    const elements = elementsOf(panel);
    const names = elements.filter((element) => element.attrs['data-action'] === 'chat-show');
    expect(names.map((element) => textOf(element))).toEqual([
      'What are retries? (waiting for its answer)',
      'Who sends invoices? (waiting for its answer)',
    ]);
    expect(names.map((element) => element.attrs['aria-current'])).toEqual([undefined, 'true']);
    const removes = elements.filter((element) => element.attrs['data-action'] === 'chat-remove');
    expect(removes.every((element) => element.attrs['disabled'] !== undefined)).toBe(true);
    const writing = elements.find((element) => element.attrs['data-writing'] !== undefined);
    expect(writing && textOf(writing)).toContain('Invoices are sent by');
    expect(writing && textOf(writing)).toContain('each sentence shown has been checked');
  });
});

describe('what the panel offers while and after it answers (ADR 0076)', () => {
  it('says what the server is doing while the reader waits', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'ja');
    expect(readAnswerEvent({ type: 'progress', conversation: 'c1', step: 'asking' })).toEqual({
      kind: 'progress',
      step: 'asking',
    });
    expect(readAnswerEvent({ type: 'progress', conversation: 'c1', step: 'dancing' })).toBe(
      undefined,
    );
    let state = chatReducer(NO_THREADS, { kind: 'ask', question: 'なぜ 14 日なのか' });
    state = chatReducer(state, { kind: 'progress', key: 't1', step: 'searching' });
    expect(textOf(chatView(served, state))).toContain('インデックスを検索しています');
    state = chatReducer(state, { kind: 'progress', key: 't1', step: 'asking' });
    expect(textOf(chatView(served, state))).toContain('モデルに尋ねています');
  });

  it('offers other questions and the documents near one it could not answer, and what it did not consult', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'en');
    const answer = readAnswer(
      sent({
        found: false,
        sentences: [],
        dropped: {},
        suggestions: {
          rephrasings: ['Tell me about invoice-mailer.', 'Tell me about Retries.'],
          documents: [{ sourceId: 'src:docs', path: 'billing.md' }],
        },
        notConnected: [{ adapter: 'x', name: 'Tracker', holds: 'issues' }],
      }),
    );
    expect(answer?.suggestions?.rephrasings).toHaveLength(2);
    expect(answer?.suggestions?.near).toBe(true);
    const panel = chatView(
      served,
      one([{ question: 'Who retries?', ...(answer ? { answer } : {}) }]),
    );
    const offered = elementsOf(panel).filter(
      (element) => element.attrs['data-action'] === 'chat-suggest',
    );
    expect(offered.map((element) => element.attrs['data-question'])).toEqual([
      'Tell me about invoice-mailer.',
      'Tell me about Retries.',
    ]);
    expect(textOf(panel)).toContain('billing.md');
    expect(textOf(panel)).toContain('Not consulted, as it is not connected: Tracker (issues)');
    // And where to connect it (ADR 0087).
    expect(textOf(panel)).toContain(
      'To connect Tracker, add a source with "adapter": "x" to .atlas/config.json.',
    );
    // A suggestion that is not text is no answer.
    expect(readAnswer(sent({ suggestions: { rephrasings: [3], documents: [] } }))).toBeUndefined();
  });

  // A question that asks for every one of a kind of record is told how many the records hold and
  // where they are all listed, as ask says it (the interviews of 2026-12-03).
  it('says how many the records hold when a question asks for every one of them', async () => {
    const data = await loadData('aws');
    const answer = readAnswer(
      sent({
        whole: [
          { kind: 'proposal', count: 192 },
          { kind: 'decision', count: 37 },
        ],
      }),
    );
    expect(answer?.whole).toHaveLength(2);
    const turns = one([{ question: 'Which?', ...(answer ? { answer } : {}) }]);
    expect(textOf(chatView(createLookup({ ...data, chat: { key: 'k' } }, 'ja'), turns))).toContain(
      'この答えは一部かもしれません。記録には未決の提案が 192 件、確定した決定が 37 件あります。すべては #/gaps と #/decisions にあります。',
    );
    expect(textOf(chatView(createLookup({ ...data, chat: { key: 'k' } }, 'en'), turns))).toContain(
      'This answer may name only some of them: the records hold 192 proposals not decided and 37 decisions. Every one is listed on #/gaps and #/decisions.',
    );
    expect(readAnswer(sent({ whole: [{ kind: 'dance', count: 1 }] }))).toBeUndefined();
  });

  it('says what an answer did not cite and where a reason would be written, as ask does (ADR 0098)', async () => {
    const data = await loadData('aws');
    const answer = readAnswer(
      sent({
        found: false,
        sentences: [],
        dropped: {},
        offSubject: ['deletion_protection'],
        suggestions: {
          near: false,
          rephrasings: [],
          documents: [{ sourceId: 'src:docs', path: 'infra/main.tf' }],
          writeIn: { decisions: 'docs/adr', lines: ['infra/main.tf:21'] },
        },
      }),
    );
    expect(answer?.offSubject).toEqual(['deletion_protection']);
    expect(answer?.suggestions?.writeIn).toEqual({
      decisions: 'docs/adr',
      lines: ['infra/main.tf:21'],
    });
    for (const [language, said, where] of [
      [
        'en',
        'Nothing the answer cites names deletion_protection.',
        'To write it down: a decision record (docs/adr), or a comment next to the line that sets it (infra/main.tf:21).',
      ],
      [
        'ja',
        '回答が引用した行に deletion_protection が出てきません。',
        '書き足すなら、決定の記録（docs/adr）、または値を設定している行（infra/main.tf:21）のコメントに書きます。',
      ],
    ] as const) {
      const served = createLookup({ ...data, chat: { key: 'k' } }, language);
      const panel = chatView(served, one([{ question: 'q', ...(answer ? { answer } : {}) }]));
      expect(textOf(panel)).toContain(said);
      expect(textOf(panel)).toContain(where);
      // Where to write takes the place of the general advice.
      expect(textOf(panel)).not.toContain(served.words.chat.notNear);
    }
    // No folder of decisions is said as an ADR anywhere.
    const anywhere = readAnswer(
      sent({
        found: false,
        sentences: [],
        dropped: {},
        suggestions: { rephrasings: [], documents: [], writeIn: { decisions: null, lines: [] } },
      }),
    );
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'en');
    expect(
      textOf(chatView(served, one([{ question: 'q', ...(anywhere ? { answer: anywhere } : {}) }]))),
    ).toContain('To write it down: a decision record (an ADR).');
    // What is not of that shape is no answer.
    expect(readAnswer(sent({ offSubject: [3] }))).toBeUndefined();
    expect(
      readAnswer(
        sent({ suggestions: { rephrasings: [], documents: [], writeIn: { lines: [3] } } }),
      ),
    ).toBeUndefined();
  });

  it('offers nothing for a question nothing matches, only where to write, and no empty heading (ADR 0173)', async () => {
    const data = await loadData('aws');
    const answer = readAnswer(
      sent({
        found: false,
        sentences: [],
        dropped: {},
        suggestions: { near: false, rephrasings: [], documents: [] },
      }),
    );
    for (const language of ['en', 'ja'] as const) {
      const served = createLookup({ ...data, chat: { key: 'k' } }, language);
      const text = textOf(
        chatView(served, one([{ question: 'q', ...(answer ? { answer } : {}) }])),
      );
      expect(text).toContain(served.words.chat.notNear);
      expect(served.words.chat.notNear).not.toMatch(/[:：]$/);
      expect(text).not.toContain(served.words.chat.youCouldAsk);
    }
  });

  it('sets the sentences of an answer apart, in Japanese too (ADR 0085)', async () => {
    const cited = {
      evidenceId: 'ev:one',
      sourceId: 'src:docs',
      path: 'billing.md',
      lines: { start: 3, end: 5 },
    };
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'ja');
    const answer = readAnswer(
      sent({
        sentences: [
          { text: '保持期間は 14 日である。', citations: [cited] },
          { text: '提案中の変更がある。', citations: [cited] },
        ],
      }),
    );
    const panel = chatView(served, one([{ question: 'なぜ', ...(answer ? { answer } : {}) }]));
    expect(textOf(panel)).toContain('14 日である。 [1] 提案中');
  });

  it('shows examples of questions about this project in the field', async () => {
    const data = await loadData('aws');
    const served = createLookup({ ...data, chat: { key: 'k' } }, 'en');
    const field = elementsOf(chatView(served, NO_THREADS)).find(
      (element) => element.tag === 'textarea',
    );
    const placeholder = String(field?.attrs['placeholder']);
    expect(placeholder).toMatch(/^e\.g\. /);
    // A decision by its title, without its number (ADR 0077).
    expect(placeholder).toContain('"Why was Database backup retention decided?"');
  });

  const placeholderIn = (data: ExplorerData, language: 'en' | 'ja'): string => {
    const served = createLookup({ ...data, chat: { key: 'k' } }, language);
    const field = elementsOf(chatView(served, NO_THREADS)).find(
      (element) => element.tag === 'textarea',
    );
    return String(field?.attrs['placeholder']);
  };

  it('asks in Japanese, a title in English quoted short without its number', async () => {
    const placeholder = placeholderIn(await loadData('code'), 'ja');
    expect(placeholder).toMatch(/^例：/);
    // Not the title as it is, number and all.
    expect(placeholder).not.toContain('ADR 0001:');
    expect(placeholder).toMatch(/「『[^』]{1,40}』はなぜ決まったのか」/);
  });

  it('asks what a part does, and why a decision of Japanese words was made, in its own words', async () => {
    const base = await loadData('aws');
    const template = base.index.entities[0];
    if (template === undefined) throw new Error('no entity');
    const made = (id: string, type: string, name: string) => ({ ...template, id, type, name });
    const data: ExplorerData = {
      ...base,
      index: {
        ...base.index,
        entities: [
          ...base.index.entities.filter(
            (entity) => !['decision', 'configuration', 'component'].includes(entity.type),
          ),
          made('capability:index', 'capability', 'atlas index'),
          made('capability:long', 'capability', 'A provider interface for a model that may…'),
          made('decision:adr-0003', 'decision', 'ADR 0003: インデックスを JSON 1 ファイルにする'),
        ],
      },
    };
    const ja = placeholderIn(data, 'ja');
    expect(ja).toContain('「atlas index は何をするか」');
    expect(ja).toContain('「インデックスを JSON 1 ファイルにするのはなぜか」');
    expect(ja).not.toContain('A provider interface');
    const en = placeholderIn(data, 'en');
    expect(en).toContain('"What does atlas index do?"');
    // A title of one or two words says too little to ask about.
    const terse = {
      ...data,
      index: {
        ...data.index,
        entities: [
          made('decision:adr-0019', 'decision', 'ADR 0019: Japanese'),
          made('decision:x-json', 'decision', 'ADR 0003: JSON storage as a single canonical file'),
        ],
      },
    };
    expect(placeholderIn(terse, 'ja')).toContain(
      '「『JSON storage as a single canonical file』はなぜ決まったのか」',
    );
  });
});
