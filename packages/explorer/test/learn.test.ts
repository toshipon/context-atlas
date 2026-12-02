import { beforeAll, describe, expect, it } from 'vitest';
import {
  CLAIM_STATUSES,
  createLookup,
  elementsOf,
  EMPTY_PROGRESS,
  feedbackView,
  hrefOf,
  LEVELS,
  pageView,
  parseProgress,
  parseRoute,
  recordAnswer,
  textOf,
  titleOf,
  type AnswerOutcome,
  type ExplorerData,
  type Learner,
  type LearningData,
  type Lookup,
  type Progress,
  type Question,
  type Route,
  type VElement,
  type VNode,
} from '../src/index.ts';
import {
  loadBigPicture,
  loadBuiltAws,
  loadData,
  loadEnvironments,
  type FixtureName,
} from './golden.ts';

/**
 * The pages of Learning, built and read as trees. A question shows nothing of its answer before
 * it is answered. Once it is, what the answer rests on is shown as every other page shows a
 * record: with its status, and with where its evidence is.
 */
const NOW = '2026-11-28T09:00:00.000Z';
/**
 * The documents questions are asked from (ADR 0086): the AWS fixture as its files are indexed,
 * the Azure fixture and the code fixture. The research fixture holds no question a newcomer
 * would learn from (two decisions a disagreement ties together, and nothing else to offer), and
 * stands for a document of no questions.
 */
const ASKED = ['aws', 'azure', 'code'] as const;
type Name = (typeof ASKED)[number] | 'research';
const loaders: Record<Name, () => Promise<ExplorerData>> = {
  aws: loadBuiltAws,
  azure: loadEnvironments,
  code: () => loadData('code' satisfies FixtureName),
  research: () => loadData('research' satisfies FixtureName),
};
const loaded = new Map<Name, { data: ExplorerData; lookup: Lookup; learning: LearningData }>();
beforeAll(async () => {
  for (const [name, load] of Object.entries(loaders) as [Name, () => Promise<ExplorerData>][]) {
    const data = await load();
    if (!data.learning) throw new Error(`${name}: the document holds no questions`);
    loaded.set(name, { data, lookup: createLookup(data), learning: data.learning });
  }
});
const get = (name: Name) => {
  const entry = loaded.get(name);
  if (!entry) throw new Error('not loaded');
  return entry;
};

const learnerWith = (progress: Progress, kept = true): Learner => ({ progress, now: NOW, kept });
const withAttr = (tree: VNode, name: string): VElement[] =>
  elementsOf(tree).filter((element) => name in element.attrs);
const section = (tree: VNode, name: string): VElement => {
  const found = elementsOf(tree).find((element) => element.attrs['data-section'] === name);
  if (!found) throw new Error(`no section ${name}`);
  return found;
};

function answered(question: Question, right: boolean, progress: Progress = EMPTY_PROGRESS) {
  const wrong = question.options.find((option) => option.id !== question.answer)?.id ?? '';
  const outcome = recordAnswer(progress, question, {
    option: right ? question.answer : wrong,
    confidence: 'high',
    at: NOW,
  });
  if (!outcome.ok) throw new Error('the answer was refused');
  return outcome;
}

describe('routes of Learning', () => {
  it('reads and writes the two addresses', () => {
    expect(parseRoute('#/learn')).toEqual({ page: 'learn' });
    expect(hrefOf({ page: 'learn' })).toBe('#/learn');
    const id = 'q:edge-target:236c280f78c30488';
    expect(hrefOf({ page: 'question', id })).toBe('#/learn/q%3Aedge-target%3A236c280f78c30488');
    expect(parseRoute(hrefOf({ page: 'question', id }))).toEqual({ page: 'question', id });
    expect(parseRoute('#/learn/%E0%A4%A')).toEqual({ page: 'home' });
  });

  it('every page leads to Learning, the last mode of the bar', async () => {
    const { lookup } = get('research');
    const modes = (shown: Lookup, route: Route) =>
      elementsOf(pageView(shown, route))
        .filter((element) => 'data-mode' in element.attrs)
        .map((mode) => [textOf(mode), mode.attrs['href'], mode.attrs['aria-current'] ?? 'no']);
    // A document without a wiki opens on the Overview.
    expect(modes(lookup, { page: 'home' })).toEqual([
      ['Explore', '#/overview', 'true'],
      ['Learn', '#/learn', 'no'],
    ]);
    // On a page of Learning, that mode is the current one.
    for (const route of [{ page: 'learn' }, { page: 'question', id: 'q:x' }] as const) {
      expect(modes(lookup, route)).toEqual([
        ['Explore', '#/overview', 'no'],
        ['Learn', '#/learn', 'true'],
      ]);
    }
    // With a wiki, the explorer opens on its overview, the first mode (ADR 0039).
    const wiki = createLookup(await loadBigPicture(), 'en');
    expect(modes(wiki, { page: 'home' })).toEqual([
      ['Wiki', '#/wiki/overview', 'true'],
      ['Explore', '#/overview', 'no'],
      ['Learn', '#/learn', 'no'],
    ]);
    expect(modes(wiki, { page: 'overview' })[1]).toEqual(['Explore', '#/overview', 'true']);
    expect(titleOf(lookup, { page: 'learn' })).toBe('Learning · Context Atlas');
    expect(titleOf(lookup, { page: 'question', id: 'q:x' })).toBe('Question · Context Atlas');
  });
});

describe('the Learning page', () => {
  it.each(ASKED)('%s: counts every question at its level, all of them new', (name) => {
    const { lookup, learning } = get(name);
    const tree = section(
      pageView(lookup, { page: 'learn' }, learnerWith(EMPTY_PROGRESS)),
      'learning',
    );
    const rows = withAttr(tree, 'data-level');
    expect(rows.map((row) => row.attrs['data-level'])).toEqual([...LEVELS]);
    for (const row of rows) {
      const cells = row.children.map((cell) => textOf(cell));
      const total = learning.questions.filter((question) => question.level === cells[0]).length;
      // Level, mastered, learning, missed, changed, new, total, and where to start.
      expect(cells.slice(0, 7)).toEqual([
        cells[0],
        '0',
        '0',
        '0',
        '0',
        String(total),
        String(total),
      ]);
    }
    // The first question to ask is one click away.
    const start = withAttr(tree, 'data-ask')[0];
    const first = start?.attrs['data-ask'] ?? '';
    expect(learning.questions.map((question) => question.id)).toContain(first);
    expect(start?.attrs['href']).toBe(hrefOf({ page: 'question', id: first }));
    expect(withAttr(tree, 'data-learning-store')[0]?.attrs['data-learning-store']).toBe('browser');
  });

  it.each([...ASKED, 'research' as const])('%s: says what is not asked, and why', (name) => {
    const { lookup, learning, data } = get(name);
    const tree = section(pageView(lookup, { page: 'learn' }), 'not-asked');
    const { notAsked } = learning;
    const records = [...data.index.entities, ...data.index.relationships, ...data.index.claims];
    const count = (status: string) => records.filter((record) => record.status === status).length;
    expect([notAsked.unknown, notAsked.conflict, notAsked.inference, notAsked.proposal]).toEqual([
      count('unknown'),
      count('conflict'),
      count('inference'),
      count('proposal'),
    ]);
    expect(textOf(tree)).toContain(
      `${String(notAsked.unknown)} unknown, ${String(notAsked.conflict)} disputed, ${String(notAsked.inference)} inferred and ${String(notAsked.proposal)} proposed`,
    );
    expect(textOf(tree)).toContain('A reason nobody wrote down is not asked for.');
  });

  it('azure: lists what the learner does not know yet, the worst first', () => {
    const { lookup, learning } = get('azure');
    const [first, second, third] = learning.questions;
    if (!first || !second || !third) throw new Error('too few questions');
    let progress = answered(first, false).progress;
    progress = answered(second, true, progress).progress;
    const tree = pageView(lookup, { page: 'learn' }, learnerWith(progress));
    const gaps = withAttr(section(tree, 'learning-gaps'), 'data-learning-gap');
    expect(gaps[0]?.attrs).toMatchObject({
      'data-learning-gap': 'misconception',
      'data-level': first.level,
      'data-entity': first.entityIds[0],
    });
    expect(gaps.slice(1).every((gap) => gap.attrs['data-learning-gap'] === 'unseen')).toBe(true);
    // Bounded: at most 20 are listed (one row per entity and level), and the page says of how many.
    expect(gaps).toHaveLength(16);
    expect(textOf(section(tree, 'learning-gaps'))).toMatch(/^What you do not know yet16 of \d+,/);
    const row = withAttr(section(tree, 'learning'), 'data-level').find(
      (level) => level.attrs['data-level'] === first.level,
    );
    expect(second.level).toBe(first.level);
    expect(row?.children.slice(1, 6).map((cell) => textOf(cell))).toEqual([
      '0',
      '1',
      '1',
      '0',
      String(learning.questions.filter((question) => question.level === first.level).length - 2),
    ]);
    expect(textOf(section(tree, 'learning'))).toContain('Answered 2 times, 1 right.');
    // The missed one is due at once, and asked first.
    expect(withAttr(tree, 'data-ask')[0]?.attrs['data-ask']).toBe(first.id);
  });

  it('says so when the browser keeps nothing, and when the file holds no questions', () => {
    const { lookup, data } = get('research');
    const forgetful = pageView(lookup, { page: 'learn' }, learnerWith(EMPTY_PROGRESS, false));
    expect(withAttr(forgetful, 'data-learning-store')[0]?.attrs['data-learning-store']).toBe(
      'memory',
    );
    expect(textOf(forgetful)).toContain('Your answers last until the page is closed.');

    // A document as it was written before there were questions.
    const older = Object.fromEntries(
      Object.entries(data).filter(([key]) => key !== 'learning'),
    ) as unknown as ExplorerData;
    const without = createLookup(older);
    for (const route of [{ page: 'learn' }, { page: 'question', id: 'q:x' }] as const) {
      const tree = pageView(without, route);
      expect(withAttr(tree, 'data-learning')[0]?.attrs['data-learning']).toBe('unavailable');
      expect(withAttr(tree, 'data-option')).toHaveLength(0);
    }
  });

  it('says how many questions the file leaves out', () => {
    const { data, learning } = get('research');
    const partial = createLookup({
      ...data,
      learning: { ...learning, total: learning.total + 40 },
    });
    const tree = pageView(partial, { page: 'learn' });
    expect(withAttr(tree, 'data-learning-partial')[0]?.attrs['data-learning-partial']).toBe(
      String(learning.total + 40),
    );
    expect(
      withAttr(pageView(get('research').lookup, { page: 'learn' }), 'data-learning-partial'),
    ).toEqual([]);
  });
});

describe('a question, before it is answered', () => {
  const counted = { questions: 0, options: 0 };

  it.each(ASKED)('%s: shows what is asked and nothing of the answer', (name) => {
    const { lookup, learning } = get(name);
    for (const question of learning.questions) {
      const tree = section(
        pageView(lookup, { page: 'question', id: question.id }, learnerWith(EMPTY_PROGRESS)),
        'question',
      );
      const text = textOf(tree);
      expect(text).toContain(question.prompt);
      for (const given of question.given) expect(text).toContain(given.text);
      const options = withAttr(tree, 'data-option');
      expect(options.map((option) => option.attrs['data-option'])).toEqual(
        question.options.map((option) => option.id),
      );
      // One answer can be chosen, and the page says a question is not a statement.
      const radios = elementsOf(tree).filter((element) => element.attrs['name'] === 'option');
      expect(radios.map((radio) => radio.attrs['value'])).toEqual(
        question.options.map((option) => option.id),
      );
      expect(radios.some((radio) => 'checked' in radio.attrs)).toBe(false);
      expect(text).toContain('A question is not a statement about the project');

      // Nothing of the answer: no record, no locator, no explanation, no link that leads away.
      expect(withAttr(tree, 'data-record')).toEqual([]);
      expect(withAttr(tree, 'data-locator')).toEqual([]);
      expect(withAttr(tree, 'data-ref')).toEqual([]);
      expect(withAttr(tree, 'href')).toEqual([]);
      expect(text).not.toContain(question.explanation);
      const attributes = elementsOf(tree).flatMap((element) => Object.entries(element.attrs));
      for (const [attribute, value] of attributes) {
        expect(attribute).not.toMatch(/answer|correct|right/);
        if (attribute !== 'data-action') expect(value).not.toMatch(/correct|right/);
        for (const id of [...question.recordIds, ...question.evidenceIds, question.fingerprint]) {
          // An entity that is given or offered is shown; nothing else the answer rests on is.
          const offered =
            question.options.some((option) => option.entityId === id) ||
            question.given.some((given) => given.entityId === id);
          if (!offered) expect(value).not.toBe(id);
        }
      }
      counted.questions += 1;
      counted.options += options.length;
    }
  });

  it('counted what it checked', () => {
    expect(counted).toEqual({ questions: 27, options: 106 });
  });

  it('says that a question does not exist, and that one changed', () => {
    const { lookup, learning } = get('aws');
    const missing = pageView(lookup, { page: 'question', id: 'q:describe:0000000000000000' });
    expect(withAttr(missing, 'data-question-missing')).toHaveLength(1);
    expect(withAttr(missing, 'data-option')).toHaveLength(0);

    const question = learning.questions[0];
    if (!question) throw new Error('no question');
    const { progress } = answered(question, true);
    const moved: Progress = {
      format: 1,
      questions: progress.questions.map((entry) => ({ ...entry, fingerprint: 'f'.repeat(32) })),
    };
    const state = (given: Progress) =>
      withAttr(
        pageView(lookup, { page: 'question', id: question.id }, learnerWith(given)),
        'data-question-state',
      )[0];
    expect(state(progress)?.attrs['data-question-state']).toBe('learning');
    expect(state(moved)?.attrs['data-question-state']).toBe('changed');
    expect(textOf(state(moved) ?? '')).toContain('changed since you answered it');
  });
});

describe('a question, once it is answered', () => {
  const counted = { questions: 0, statements: 0, caveats: 0 };

  it.each(ASKED)(
    '%s: shows the records the answer rests on, each with its status and a locator',
    (name) => {
      const { lookup, learning, data } = get(name);
      const records = new Map(
        [...data.index.entities, ...data.index.relationships, ...data.index.claims].map(
          (record) => [record.id, record],
        ),
      );
      learning.questions.forEach((question, index) => {
        const outcome = answered(question, index % 2 === 0);
        const tree = feedbackView(lookup, question, outcome, learning.questions[index + 1]?.id);
        expect(tree.attrs['data-feedback']).toBe(index % 2 === 0 ? 'right' : 'wrong');
        expect(textOf(tree)).toContain(index % 2 === 0 ? 'Right.' : 'Wrong.');
        expect(textOf(tree)).toContain(question.explanation);
        const right = question.options.find((option) => option.id === question.answer);
        expect(textOf(withAttr(tree, 'data-answer')[0] ?? '')).toContain(
          right?.text ?? 'no option',
        );

        const statements = withAttr(tree, 'data-record');
        const shown = statements.map((statement) => statement.attrs['data-record']);
        for (const id of question.recordIds) expect(shown).toContain(id);
        for (const caveat of question.caveats) expect(shown).toContain(caveat.recordId);
        for (const statement of statements) {
          const record = records.get(statement.attrs['data-record'] ?? '');
          if (!record) throw new Error('a statement without a record');
          expect(CLAIM_STATUSES).toContain(statement.attrs['data-status']);
          expect(statement.attrs['data-status']).toBe(record.status);
          expect(withAttr(statement, 'data-badge').length).toBeGreaterThan(0);
          const located =
            withAttr(statement, 'data-locator').length +
            withAttr(statement, 'data-no-evidence').length;
          expect(located).toBeGreaterThan(0);
          // What the answer rests on is confirmed, but for a question about a proposal or a
          // disagreement, which rests on records of that standing and shows it (ADR 0066), and
          // one about the reason a comment gives, which rests on the comment (ADR 0024, ADR
          // 0078). What is unknown or disputed is shown as that.
          if (question.recordIds.includes(record.id)) {
            // A proposed record is asked why it is proposed, resting on what it proposes, and a
            // setting which of the values records name it follows, resting on them (ADR 0097).
            const allowed =
              question.template === 'proposal-change'
                ? ['proposal']
                : question.template === 'conflict-subject'
                  ? ['conflict']
                  : question.template === 'comment-reason'
                    ? ['inference']
                    : question.template === 'proposal-reason'
                      ? ['confirmed_fact', 'proposal']
                      : question.template === 'setting-source'
                        ? ['confirmed_decision', 'proposal', 'conflict']
                        : ['confirmed_fact', 'confirmed_decision'];
            expect(allowed).toContain(record.status);
            expect(withAttr(statement, 'data-locator').length).toBeGreaterThan(0);
          } else {
            expect(['unknown', 'conflict']).toContain(record.status);
            counted.caveats += 1;
          }
          counted.statements += 1;
        }
        const next = withAttr(tree, 'data-next')[0];
        expect(next?.attrs['data-next']).toBe(learning.questions[index + 1]?.id);
        counted.questions += 1;
      });
    },
  );

  it('counted what it checked', () => {
    expect(counted).toEqual({ questions: 27, statements: 40, caveats: 6 });
  });

  it('aws: the rationale nobody wrote down is never asked for, and never an answer', () => {
    const { lookup, learning } = get('aws');
    const unknown = 'No indexed document explains why deletion protection is disabled.';
    const property = 'config:infra/aws_db_instance.orders/deletion_protection';
    for (const question of learning.questions) {
      const before = pageView(lookup, { page: 'question', id: question.id });
      expect(textOf(section(before, 'question'))).not.toContain(unknown);
      // A setting nothing gives a reason for is a leaf: it is not asked about (ADR 0086).
      expect(question.entityIds).not.toContain(property);
      expect(question.options.map((option) => option.entityId)).not.toContain(property);
    }
  });

  it('says why it matters, and where to read more', () => {
    const { lookup, learning } = get('azure');
    for (const question of learning.questions) {
      const after = feedbackView(lookup, question, answered(question, true), undefined);
      expect(textOf(withAttr(after, 'data-matters')[0] ?? '')).toContain(question.matters);
      const deep = withAttr(after, 'data-deep-dive')[0];
      expect(deep?.attrs['href']).toBe(hrefOf({ page: 'entity', id: question.entityIds[0] ?? '' }));
    }
    const page = pageView(lookup, { page: 'question', id: learning.questions[0]?.id ?? '' });
    expect(textOf(withAttr(page, 'data-objective')[0] ?? '')).toContain('Learning objective');
  });
});

describe('progress that a browser kept', () => {
  it('is read back as it was written, and refused whole when it does not fit', () => {
    const { learning } = get('aws');
    const question = learning.questions[0];
    if (!question) throw new Error('no question');
    const outcome: AnswerOutcome = recordAnswer(EMPTY_PROGRESS, question, {
      option: question.answer,
      confidence: 'low',
      at: NOW,
      elapsedMs: 4200,
    });
    if (!outcome.ok) throw new Error('refused');
    const stored: unknown = JSON.parse(JSON.stringify(outcome.progress));
    expect(parseProgress(stored)).toEqual(outcome.progress);

    const entry = outcome.progress.questions[0];
    const attempt = entry?.attempts[0];
    const broken: unknown[] = [
      null,
      'text',
      [],
      { format: 2, questions: [] },
      { format: 1 },
      { format: 1, questions: [], extra: true },
      { format: 1, questions: [{ ...entry, box: 9 }] },
      { format: 1, questions: [{ ...entry, questionId: '<img src=x>' }] },
      { format: 1, questions: [{ ...entry, fingerprint: 'short' }] },
      { format: 1, questions: [{ ...entry, dueAt: 'tomorrow' }] },
      { format: 1, questions: [{ ...entry, attempts: [] }] },
      { format: 1, questions: [{ ...entry, attempts: [{ ...attempt, answer: '<b>' }] }] },
      { format: 1, questions: [{ ...entry, attempts: [{ ...attempt, confidence: 'total' }] }] },
      { format: 1, questions: [{ ...entry, attempts: [{ ...attempt, correct: 'yes' }] }] },
      { format: 1, questions: [{ ...entry, attempts: [{ ...attempt, elapsedMs: -5 }] }] },
      { format: 1, questions: [{ ...entry, evidenceIds: ['a b'] }] },
      { format: 1, questions: [{ ...entry, more: 1 }] },
      { format: 1, questions: [entry, entry] },
    ];
    for (const value of broken) {
      expect(parseProgress(value), JSON.stringify(value)).toBeUndefined();
    }
  });
});

describe('the set to start with, and the questions of an area (ADR 0064)', () => {
  it('lists ten questions about reasons, impact and relationships, reasons first', () => {
    const intro = (name: Name) => {
      const { lookup, learning } = get(name);
      const questions = new Map(learning.questions.map((q) => [q.id, q]));
      const page = pageView(lookup, { page: 'learn' }, learnerWith(EMPTY_PROGRESS));
      return withAttr(section(page, 'learning-intro'), 'data-question').map((item) =>
        questions.get(String(item.attrs['data-question'])),
      );
    };
    const azure = intro('azure');
    expect(azure.length).toBe(10);
    for (const question of azure) expect(question?.level).not.toBe('recognition');
    expect(['decision-context', 'decision-why', 'comment-reason']).toContain(azure[0]?.template);
    // The AWS fixture holds five questions: why its two decisions were made, a proposal and a
    // disagreement, with their standing (ADR 0066), and which of the values records name its
    // retention follows (ADR 0097).
    const templates = intro('aws').map((question) => question?.template);
    expect(templates.sort()).toEqual([
      'conflict-subject',
      'decision-context',
      'decision-context',
      'proposal-change',
      'setting-source',
    ]);
  });

  it('says why the set to start with is short (ADR 0097)', () => {
    const { data, lookup } = get('aws');
    for (const [language, words] of [
      ['en', 'this project gives 5 in all'],
      ['ja', 'このプロジェクトから出せるのは全部で 5 問です'],
    ] as const) {
      const page = pageView(
        createLookup(data, language),
        { page: 'learn' },
        learnerWith(EMPTY_PROGRESS),
      );
      const short = withAttr(section(page, 'learning-intro'), 'data-intro-short');
      expect(short.map((item) => item.attrs['data-intro-short'])).toEqual(['project']);
      expect(textOf(short[0] ?? '')).toContain(words);
    }
    // Ten or more say nothing.
    const azure = pageView(get('azure').lookup, { page: 'learn' }, learnerWith(EMPTY_PROGRESS));
    expect(withAttr(section(azure, 'learning-intro'), 'data-intro-short')).toEqual([]);
    expect(lookup.language).toBe('en');
  });

  it('shows names without their IDs, and a text of a source as the original on a Japanese page (ADR 0097)', () => {
    const { data, learning } = get('aws');
    const ja = createLookup(data, 'ja');
    const reason = learning.questions.find((question) => question.template === 'decision-context');
    const proposal = learning.questions.find((question) => question.template === 'proposal-change');
    if (!reason || !proposal) throw new Error('no question to look at');
    const asked = pageView(ja, { page: 'question', id: reason.id }, learnerWith(EMPTY_PROGRESS));
    const originals = withAttr(section(asked, 'question'), 'data-original');
    expect(originals.length).toBeGreaterThan(0);
    for (const original of originals) expect(textOf(original)).toContain('原文（英語）');
    const changed = section(
      pageView(ja, { page: 'question', id: proposal.id }, learnerWith(EMPTY_PROGRESS)),
      'question',
    );
    // A sentence the command line wrote of a setting is said in Japanese, not marked.
    expect(textOf(changed)).toContain('は 35 days を求めていて、閉じていません。設定は 14 です。');
    for (const option of proposal.options) {
      if (option.entityId !== undefined) expect(textOf(changed)).not.toContain(option.entityId);
    }
    // The English page marks nothing.
    const en = pageView(
      createLookup(data),
      { page: 'question', id: reason.id },
      learnerWith(EMPTY_PROGRESS),
    );
    expect(withAttr(section(en, 'question'), 'data-original')).toEqual([]);
  });

  it('marks every English option of a question alike, so that no mark gives the answer away', () => {
    // On this repository one option of four was not marked: "writes .atlas/config.json there"
    // has two words of letters only (the interviews of 2026-11-30).
    const { data, learning } = get('aws');
    const reason = learning.questions.find((question) => question.template === 'decision-context');
    if (!reason) throw new Error('no question to look at');
    const texts = [
      'questions to answer now; no answers shown',
      'writes .atlas/config.json there',
      'builds .atlas/atlas-index.json; later runs update it',
    ];
    const changed = {
      ...reason,
      options: reason.options.map((option, at) =>
        at < texts.length ? { id: option.id, text: texts[at] ?? '' } : option,
      ),
    };
    const ja = createLookup(
      {
        ...data,
        learning: {
          ...learning,
          questions: learning.questions.map((question) =>
            question === reason ? changed : question,
          ),
        },
      },
      'ja',
    );
    const asked = section(
      pageView(ja, { page: 'question', id: reason.id }, learnerWith(EMPTY_PROGRESS)),
      'question',
    );
    const marked = withAttr(asked, 'data-original').map((item) => textOf(item));
    for (const text of texts) expect(marked.some((item) => item.includes(text))).toBe(true);
  });

  it('lists the areas, each with questions whose evidence is in it', async () => {
    const { loadBuiltAws } = await import('./golden.ts');
    const data = await loadBuiltAws();
    const lookup = createLookup(data);
    const questions = new Map((data.learning?.questions ?? []).map((q) => [q.id, q]));
    const page = pageView(lookup, { page: 'learn' }, learnerWith(EMPTY_PROGRESS));
    const areas = withAttr(section(page, 'learning-areas'), 'data-learning-area');
    expect(areas.map((area) => area.attrs['data-learning-area'])).toContain('infra');
    for (const area of areas) {
      const name = String(area.attrs['data-learning-area']);
      const listed = withAttr(area, 'data-question');
      expect(listed.length).toBeGreaterThan(0);
      for (const item of listed) {
        const question = questions.get(String(item.attrs['data-question']));
        expect(question?.areas.some((at) => at === name || at.startsWith(`${name}/`))).toBe(true);
      }
    }
  });
});
