import type { AssertionRecord } from '../data.ts';
import {
  INTRO_QUESTIONS,
  nextQuestions,
  reviewOf,
  stateOf,
  type AnswerOutcome,
  type LearningData,
  type Progress,
  type Question,
  type QuestionOption,
} from '../learning.ts';
import type { Words } from '../i18n/index.ts';
import type { Lookup } from '../lookup.ts';
import { hrefOf } from '../routes.ts';
import { h, type Child, type VElement } from '../vnode.ts';
import { boundedList, entityRef, headView, meter, recordLine, sectionView } from './common.ts';
import { icon } from './icons.ts';

/** A learner as a page sees one: their answers, and the time of looking. */
export interface Learner {
  readonly progress: Progress;
  /** An ISO 8601 timestamp in UTC. What is due is due at this time. */
  readonly now: string;
  /** False when the browser keeps nothing: the answers last as long as the page is open. */
  readonly kept: boolean;
}

/** Gaps of the learner listed on the Learning page. All are counted. */
const GAPS_SHOWN = 20;
/** Areas listed on the Learning page, those with the most questions first. */
const AREAS_SHOWN = 12;
/** Questions listed under one area. */
const AREA_QUESTIONS = 10;

/** A note beside the content: the mark of a note, and what it says. */
function note(attrs: Readonly<Record<string, string>>, ...text: Child[]): VElement {
  return h('p', { class: 'callout', ...attrs }, icon('note'), h('span', {}, text));
}

function unavailable(words: Words): VElement {
  return headView(
    'learning',
    words.learning.title,
    h('p', { class: 'notice', 'data-learning': 'unavailable' }, words.learning.unavailable),
  );
}

function recordOf(lookup: Lookup, id: string): AssertionRecord | undefined {
  return lookup.entity(id) ?? lookup.relationship(id) ?? lookup.claim(id);
}

/** The first question to ask now, at some levels or at all. */
function firstPick(
  learning: LearningData,
  learner: Learner,
  levels: readonly string[] = [],
): string | undefined {
  return nextQuestions(learning.questions, learner.progress, { now: learner.now, levels, limit: 1 })
    .picks[0]?.id;
}

/** Questions as a numbered list of links, each by its level and what it shows first. */
function questionList(lookup: Lookup, questions: readonly Question[], attr: string): VElement {
  const said = lookup.words.learning;
  return h(
    'ol',
    { class: 'list', [attr]: String(questions.length) },
    questions.map((question) =>
      h(
        'li',
        { 'data-question': question.id },
        h(
          'a',
          { href: hrefOf({ page: 'question', id: question.id }) },
          question.given[0]?.text ?? question.id,
        ),
        ' ',
        h('span', { class: 'chip' }, said.level[question.level]),
      ),
    ),
  );
}

/** The set to start with, and the questions of each area (ADR 0064). */
function setsView(lookup: Lookup, learning: LearningData, learner: Learner): VElement[] {
  const said = lookup.words.learning;
  const byId = new Map(learning.questions.map((question) => [question.id, question]));
  const picked = (request: { set?: 'intro'; area?: string; limit: number }): Question[] =>
    nextQuestions(learning.questions, learner.progress, {
      now: learner.now,
      ...request,
    }).picks.flatMap((pick) => byId.get(pick.id) ?? []);
  const intro = picked({ set: 'intro', limit: INTRO_QUESTIONS });
  const counts = new Map<string, number>();
  for (const question of learning.questions) {
    // The root holds every area, so it is not one to choose.
    for (const area of question.areas) {
      if (area !== '.') counts.set(area, (counts.get(area) ?? 0) + 1);
    }
  }
  const areas = [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0))
    .slice(0, AREAS_SHOWN);
  return [
    sectionView(
      'learning-intro',
      said.intro,
      h('p', { class: 'meaning' }, said.introMeaning),
      intro.length > 0
        ? questionList(lookup, intro, 'data-learning-intro')
        : h('p', { class: 'notice' }, said.nothing),
      introShort(lookup, learning, learner, intro.length),
    ),
    sectionView(
      'learning-areas',
      said.areas,
      h('p', { class: 'meaning' }, said.areasMeaning),
      areas.map(([area, count]) =>
        h(
          'details',
          { 'data-learning-area': area },
          h('summary', {}, said.areaQuestions(area, count)),
          questionList(lookup, picked({ area, limit: AREA_QUESTIONS }), 'data-area-questions'),
        ),
      ),
    ),
  ];
}

/**
 * Why the set to start with is short, when it is (ADR 0097): the project gives fewer questions, or
 * the rest are answered and not due yet.
 */
function introShort(
  lookup: Lookup,
  learning: LearningData,
  learner: Learner,
  given: number,
): Child {
  if (given >= INTRO_QUESTIONS || given === 0) return null;
  const said = lookup.words.learning;
  const covered = nextQuestions(learning.questions, learner.progress, {
    now: learner.now,
    limit: learning.questions.length,
  }).counts;
  const answered = covered.later;
  return h(
    'p',
    {
      class: 'notice',
      'data-intro-short': learning.total < INTRO_QUESTIONS ? 'project' : 'answered',
    },
    learning.total < INTRO_QUESTIONS
      ? said.introShortProject(INTRO_QUESTIONS, learning.total, learning.notAsked)
      : said.introShortAnswered(INTRO_QUESTIONS, given, answered),
  );
}

/** Where the learner stands, and where to go on. */
export function learnView(lookup: Lookup, learner: Learner): Child {
  const { learning } = lookup.data;
  const { words } = lookup;
  const said = words.learning;
  if (!learning) return unavailable(words);
  const review = reviewOf(learning.questions, learner.progress, {
    now: learner.now,
    maxGaps: GAPS_SHOWN,
  });
  const next = nextQuestions(learning.questions, learner.progress, { now: learner.now, limit: 1 });
  const first = next.picks[0];
  const { notAsked } = learning;
  const unconfirmed = notAsked.unknown + notAsked.conflict + notAsked.inference + notAsked.proposal;

  return [
    headView(
      'learning',
      said.title,
      h('p', { class: 'meaning' }, said.meaning),
      note(
        { 'data-learning-store': learner.kept ? 'browser' : 'memory' },
        learner.kept ? said.kept : said.notKept,
      ),
      learning.questions.length < learning.total &&
        note(
          { 'data-learning-partial': String(learning.total) },
          said.partial(learning.questions.length, learning.total),
        ),
      h(
        'div',
        { class: 'table-wrap' },
        h(
          'table',
          { class: 'levels', 'data-learning-levels': true },
          h(
            'thead',
            {},
            h(
              'tr',
              {},
              said.columns.map((title) => h('th', {}, title)),
              h('th', {}, said.shareMastered),
              h('th', {}, said.ask),
            ),
          ),
          h(
            'tbody',
            {},
            review.levels.map((level) => {
              const pick = firstPick(learning, learner, [level.level]);
              return h(
                'tr',
                { 'data-level': level.level },
                h('td', {}, said.level[level.level]),
                [
                  level.mastered,
                  level.learning,
                  level.missed,
                  level.changed,
                  level.new,
                  level.total,
                ].map((count) => h('td', {}, String(count))),
                h('td', {}, meter(level.total === 0 ? 0 : level.mastered / level.total)),
                h(
                  'td',
                  {},
                  pick !== undefined &&
                    h(
                      'a',
                      {
                        href: hrefOf({ page: 'question', id: pick }),
                        'data-ask-level': level.level,
                        'aria-label': said.askAt(said.level[level.level]),
                      },
                      said.askLink,
                    ),
                ),
              );
            }),
          ),
        ),
      ),
      h(
        'p',
        { 'data-learning-attempts': String(review.attempts) },
        said.attempts(
          review.attempts,
          review.correct,
          next.counts.changed,
          next.counts.due,
          next.counts.new,
        ),
      ),
      review.withdrawn > 0 &&
        note(
          { 'data-learning-withdrawn': String(review.withdrawn) },
          said.withdrawn(review.withdrawn),
        ),
      first
        ? h(
            'p',
            { class: 'actions' },
            h(
              'a',
              {
                class: 'button button--primary',
                href: hrefOf({ page: 'question', id: first.id }),
                'data-ask': first.id,
              },
              said.next,
            ),
            h('span', { class: 'chip' }, said.reason[first.reason]),
          )
        : h('p', { class: 'notice', 'data-ask': '' }, said.nothing),
    ),
    setsView(lookup, learning, learner),
    sectionView(
      'learning-gaps',
      said.gaps,
      review.gapsTotal === 0
        ? h('p', { class: 'notice' }, said.noGaps)
        : h('p', { class: 'notice' }, said.someGaps(review.gaps.length, review.gapsTotal)),
      boundedList(words, review.gaps, (gap) => {
        const entity = lookup.entity(gap.entityId);
        const question = gap.questionIds[0];
        return h(
          'div',
          {
            class: 'learning-gap',
            'data-learning-gap': gap.kind,
            'data-level': gap.level,
            'data-entity': gap.entityId,
          },
          h('span', { class: 'learning-gap__kind' }, said.gapKind[gap.kind]),
          h('span', { class: 'chip' }, said.level[gap.level]),
          entity ? entityRef(words, entity) : h('code', {}, gap.entityId),
          question !== undefined &&
            h(
              'a',
              { class: 'learning-gap__ask', href: hrefOf({ page: 'question', id: question }) },
              said.questions(gap.questionIds.length),
            ),
        );
      }),
    ),
    sectionView(
      'not-asked',
      said.notAsked,
      h('p', { 'data-not-asked': String(unconfirmed) }, said.notAskedCounts(notAsked)),
      h(
        'p',
        {},
        said.notAskedReason,
        h('a', { href: hrefOf({ page: 'overview' }) }, said.overviewLists),
      ),
    ),
  ];
}

/** The longest a text of a source in another language is shown on a Japanese page. */
const ORIGINAL_LENGTH = 100;

/** Whether a text is a sentence, not a name or a value: three words or more of letters alone. */
function isProse(text: string): boolean {
  return (
    text
      .split(/\s+/)
      .map((word) => word.replace(/^[.,;:!?()[\]"'`]+|[.,;:!?()[\]"'`]+$/g, ''))
      .filter((word) => /^\p{L}{2,}$/u.test(word)).length >= 3
  );
}

/**
 * An option or a thing given, as text (ADR 0097): the name of an entity, whose ID is listed with
 * the records after the answer, or a statement. A sentence the command line writes of a setting is
 * said in the language of the page; on a Japanese page a statement of a source in another
 * language is marked as the original and cut short. It is never translated.
 */
function shown(words: Words, text: string, entityId: string | undefined, alike = false): VElement {
  if (entityId !== undefined) return h('span', { class: 'shown', title: entityId }, text);
  const said = words.recordSentence({ record: 'claim', id: '', type: 'configuration' }, text);
  if (said !== text) return h('span', { class: 'shown' }, said);
  const original = words.learning.original;
  if (
    original === '' ||
    !(isProse(text) || (alike && /[A-Za-z]{2,}/.test(text))) ||
    /[\p{scx=Hiragana}\p{scx=Katakana}\p{scx=Han}]/u.test(text)
  ) {
    return h('span', { class: 'shown' }, text);
  }
  const cut =
    text.length > ORIGINAL_LENGTH
      ? `${text.slice(0, ORIGINAL_LENGTH).replace(/\s+\S*$/, '')}…`
      : text;
  return h(
    'span',
    { class: 'shown', 'data-original': true },
    h('span', { class: 'chip' }, original),
    ' ',
    cut,
  );
}

/**
 * One question, as it is before it is answered: what is asked, what is given and the options.
 * Nothing of the answer is in the tree, and nothing links to a page that would give it away.
 */
export function questionView(lookup: Lookup, learner: Learner, id: string): Child {
  const { learning } = lookup.data;
  const { words } = lookup;
  const said = words.learning;
  if (!learning) return unavailable(words);
  const question = learning.questions.find((candidate) => candidate.id === id);
  if (!question) {
    return headView(
      'question',
      said.question,
      h('p', { class: 'notice', 'data-question-missing': true }, said.missing),
      h('p', {}, h('a', { href: hrefOf({ page: 'learn' }) }, said.back)),
    );
  }
  const state = stateOf(
    question,
    learner.progress.questions.find((entry) => entry.questionId === id),
  );
  return h(
    'section',
    {
      class: 'section section--head section--question',
      'data-section': 'question',
      'data-question': question.id,
    },
    h('h1', { tabindex: -1 }, said.question),
    h(
      'p',
      { class: 'chips', 'data-question-state': state },
      h('span', { class: 'chip' }, said.level[question.level]),
      h(
        'span',
        { class: 'chip' },
        question.kind === 'true_false' ? said.trueFalse : said.multipleChoice,
      ),
      h('span', { class: 'chip' }, said.difficulty(question.difficulty)),
      state === 'changed' && h('span', { class: 'chip' }, said.changedChip),
    ),
    h(
      'p',
      { class: 'meaning', 'data-objective': true },
      h('strong', {}, said.objective),
      ' ',
      words.sentence(question.objective),
    ),
    h(
      'form',
      { class: 'card question', 'data-action': 'answer', 'data-question': question.id },
      h('p', { class: 'question__prompt' }, h('strong', {}, words.sentence(question.prompt))),
      h(
        'dl',
        { class: 'facts' },
        question.given.map((item) => [
          h('dt', {}, words.sentence(item.label)),
          h('dd', { 'data-given': item.label }, shown(words, item.text, item.entityId)),
        ]),
      ),
      h(
        'div',
        { class: 'options', role: 'radiogroup', 'aria-label': said.options },
        question.options.map((option) =>
          h(
            'label',
            { class: 'option', 'data-option': option.id },
            h('input', { type: 'radio', name: 'option', value: option.id, required: true }),
            optionText(words, question, option),
          ),
        ),
      ),
      h(
        'div',
        { class: 'confidence', role: 'radiogroup', 'aria-label': said.howSure },
        h('span', {}, said.howSure),
        (['low', 'medium', 'high'] as const).map((confidence) =>
          h(
            'label',
            {},
            h('input', {
              type: 'radio',
              name: 'confidence',
              value: confidence,
              checked: confidence === 'medium',
            }),
            said.confidence[confidence],
          ),
        ),
      ),
      h('button', { class: 'button--primary', type: 'submit' }, said.answer),
      h('div', { 'data-region': 'feedback', role: 'status' }),
    ),
    note({}, said.notAStatement),
  );
}

/**
 * An option as text. The two options of a question of true or false are the command line's own
 * words and are said in the language of the page; any other option is a name or a statement
 * from a source and is shown as it was written.
 */
function optionText(words: Words, question: Question, option: QuestionOption | undefined): Child {
  if (!option) return null;
  const own = question.kind === 'true_false' && option.entityId === undefined;
  return own
    ? shown(words, words.sentence(option.text), option.entityId)
    : shown(words, option.text, option.entityId, marksAlike(question));
}

/**
 * Whether the options of a question are marked as the original alike: when one of them is a
 * sentence of a source, every option in English is, so that no mark gives the answer away (the
 * interviews of 2026-11-30). The command line decides it the same way (`marksAlike` of
 * internal/cli/quiz.go).
 */
function marksAlike(question: Question): boolean {
  return (
    question.kind !== 'true_false' &&
    question.options.some((option) => option.entityId === undefined && isProse(option.text))
  );
}

/** Wiki pages linked after an answer, at most. */
const PAGES_LINKED = 3;

/**
 * Where to read more after an answer: the Deep Dive of what was asked about, and the pages of
 * the wiki that rest on a record the answer rests on or name an entity it is about (ADR 0086).
 */
function readMore(lookup: Lookup, question: Question): Child {
  const said = lookup.words.learning;
  const first = question.entityIds[0];
  const entity = first === undefined ? undefined : lookup.entity(first);
  const resting = new Set([...question.recordIds, ...question.entityIds]);
  const pages = (lookup.data.wiki?.pages ?? [])
    .filter((page) => page.records.some((id) => resting.has(id)))
    .slice(0, PAGES_LINKED);
  if (!entity && pages.length === 0) return null;
  return h(
    'p',
    { class: 'actions', 'data-read-more': true },
    h('span', {}, said.readMore, ' '),
    entity &&
      h(
        'a',
        { href: hrefOf({ page: 'entity', id: entity.id }), 'data-deep-dive': entity.id },
        said.deepDive(entity.name),
      ),
    pages.map((page) => [
      ' ',
      h(
        'a',
        { href: hrefOf({ page: 'wiki', id: page.id }), 'data-wiki-link': page.id },
        page.number,
        ' ',
        page.title ?? lookup.words.wiki.kind[page.kind],
      ),
    ]),
  );
}

/**
 * What a learner sees after answering: whether it was right, and the records the answer rests
 * on, each as a statement with its status and where its evidence is. Right and wrong are said
 * in words: they are not statuses of a record and have none of the colours of one.
 */
export function feedbackView(
  lookup: Lookup,
  question: Question,
  outcome: Extract<AnswerOutcome, { ok: true }>,
  nextId: string | undefined,
): VElement {
  const right = question.options.find((option) => option.id === question.answer);
  const records = question.recordIds.flatMap((id) => recordOf(lookup, id) ?? []);
  const caveats = question.caveats.flatMap((caveat) => recordOf(lookup, caveat.recordId) ?? []);
  const { words } = lookup;
  const said = words.learning;
  return h(
    'div',
    { class: 'feedback', 'data-feedback': outcome.correct ? 'right' : 'wrong' },
    h(
      'p',
      { class: 'verdict' },
      h('strong', {}, outcome.correct ? said.right : said.wrong),
      said.theAnswer,
      h('span', { 'data-answer': question.answer }, optionText(words, question, right)),
    ),
    h('p', { class: 'explanation' }, words.sentence(question.explanation)),
    question.matters !== '' &&
      h(
        'p',
        { class: 'explanation', 'data-matters': true },
        h('strong', {}, said.matters),
        ' ',
        words.sentence(question.matters),
      ),
    readMore(lookup, question),
    h('h3', {}, said.restsOn),
    boundedList(words, records, (record) => recordLine(lookup, record)),
    caveats.length > 0 && [
      h('h3', {}, said.caveats),
      boundedList(words, caveats, (record) => recordLine(lookup, record)),
    ],
    h(
      'p',
      { class: 'notice', 'data-due': outcome.dueAt },
      outcome.correct ? said.dueAt(outcome.dueAt, outcome.box) : said.atOnce,
    ),
    h(
      'p',
      { class: 'actions' },
      nextId !== undefined &&
        h(
          'a',
          {
            class: 'button button--primary',
            href: hrefOf({ page: 'question', id: nextId }),
            'data-next': nextId,
          },
          said.nextQuestion,
        ),
      h('a', { class: 'button', href: hrefOf({ page: 'learn' }) }, said.back),
    ),
  );
}
