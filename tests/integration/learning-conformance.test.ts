import { readdirSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { beforeAll, describe, expect, it } from 'vitest';
import {
  EMPTY_PROGRESS,
  LEVELS,
  nextQuestions,
  parseProgress,
  recordAnswer,
  reviewOf,
  staleOf,
  type Progress,
  type Question,
} from '@context-atlas/explorer';
import {
  LEARNING_KEY,
  readPath,
  type LearningStep,
  type LearningStepAnswer,
  type Subject,
} from './read-path.ts';

/**
 * The questions are written by the command line and come in the data document. What a reader
 * does with them in a browser is worked out by the explorer itself: grading an answer, when a
 * question is due again, what to ask next, what the learner does not know yet, and what of
 * their progress no longer stands. These tests take a learner through the same steps on both
 * sides and hold the explorer to what `internal/learning` answers. When a rule changes there,
 * they fail until `packages/explorer/src/learning.ts` agrees again.
 */
const CONFIDENCES = ['high', 'low', 'medium'] as const;

/** A time on a day of the script, as a timestamp. */
const at = (day: number, minute = 0): string =>
  new Date(Date.UTC(2026, 5, 1 + day, 9, minute)).toISOString();

const wrongOf = (question: Question): string =>
  question.options.find((option) => option.id !== question.answer)?.id ?? '';

function questionsOf(subject: Subject): readonly Question[] {
  const learning = readPath(subject, { learning: { key: LEARNING_KEY } }).document.learning;
  if (!learning) throw new Error('the document holds no questions');
  return learning.questions;
}

/** What the explorer answers for some steps, and the progress after the last. */
function explorerSays(
  questions: readonly Question[],
  start: Progress,
  steps: readonly LearningStep[],
): { steps: unknown[]; progress: Progress } {
  let progress = start;
  const answers = steps.map((step): unknown => {
    if ('answer' in step) {
      const question = questions.find((candidate) => candidate.id === step.answer.questionId);
      if (!question) return { ok: false, code: 'unknown_question' };
      const outcome = recordAnswer(progress, question, step.answer);
      if (!outcome.ok) return { ok: false, code: outcome.error.code };
      progress = outcome.progress;
      const { correct, box, dueAt, state } = outcome;
      return { ok: true, correct, box, dueAt, state };
    }
    if ('next' in step) return nextQuestions(questions, progress, step.next);
    if ('review' in step) return reviewOf(questions, progress, step.review);
    return staleOf(questions, progress);
  });
  return { steps: answers, progress };
}

/** A refusal is compared by its code. The words are each side's own. */
const comparable = (answer: LearningStepAnswer): unknown =>
  'ok' in answer && !answer.ok ? { ok: false, code: answer.error.code } : answer;

function commandLineSays(
  subject: Subject,
  start: Progress,
  steps: readonly LearningStep[],
): { steps: unknown[]; progress: Progress } {
  const answer = readPath(subject, { learning: { key: LEARNING_KEY, progress: start, steps } });
  if (!answer.learning) throw new Error('no answer about learning');
  return { steps: answer.learning.steps.map(comparable), progress: answer.learning.progress };
}

/** A learner over four months: some answered right, some wrong, some again and again. */
function script(questions: readonly Question[]): LearningStep[] {
  const steps: LearningStep[] = [
    { next: { now: at(0), limit: 10 } },
    { review: { now: at(0), maxGaps: 5 } },
    { stale: {} },
  ];
  questions.forEach((question, index) => {
    if (index % 3 === 2) return;
    steps.push({
      answer: {
        questionId: question.id,
        option: index % 2 === 0 ? question.answer : wrongOf(question),
        confidence: CONFIDENCES[index % 3] ?? 'medium',
        at: at(0, index % 50),
        ...(index % 4 === 0 ? { elapsedMs: 1000 + index } : {}),
      },
    });
  });
  const entity = questions[0]?.entityIds[0] ?? '';
  steps.push(
    { next: { now: at(0, 55), limit: 1000 } },
    { next: { now: at(1), limit: 7, levels: ['rationale', 'impact'] } },
    { next: { now: at(1), limit: 1000, entityId: entity } },
    { next: { now: at(1), limit: 1000, set: 'intro' } },
    { next: { now: at(1), limit: 1000, area: 'infra' } },
    { next: { now: at(1), limit: 1000, area: 'docs', set: 'intro' } },
    { review: { now: at(1), maxGaps: 1000 } },
  );
  // The ones answered right are answered again when due, and climb; one is then missed.
  for (const day of [1, 4, 11, 25, 40, 80]) {
    questions.forEach((question, index) => {
      if (index % 6 !== 0) return;
      steps.push({
        answer: {
          questionId: question.id,
          option: day === 25 && index % 12 === 0 ? wrongOf(question) : question.answer,
          confidence: day === 11 ? 'low' : 'high',
          at: at(day, index % 50),
        },
      });
    });
    steps.push(
      { next: { now: at(day, 59), limit: 5 } },
      { review: { now: at(day, 59), maxGaps: 3 } },
    );
  }
  const first = questions[0];
  if (first) {
    // Answers that cannot be graded are refused, and change nothing.
    const good = { questionId: first.id, option: first.answer, confidence: 'high', at: at(26) };
    steps.push(
      { answer: { ...good, questionId: 'q:describe:0000000000000000' } },
      { answer: { ...good, option: 'zz' } },
      { answer: { ...good, confidence: 'certain' } },
      { answer: { ...good, at: 'yesterday' } },
      { answer: { ...good, elapsedMs: -1 } },
    );
  }
  steps.push(
    { next: { now: at(120), limit: 1000 } },
    { review: { now: at(120), maxGaps: 1000 } },
    { stale: {} },
  );
  return steps;
}

/** The files of a fixture's `source/`, to be indexed as a reader indexes them (ADR 0056). */
function sourceOf(fixture: string): Record<string, string> {
  const root = fileURLToPath(new URL(`../../examples/${fixture}/source/`, import.meta.url));
  const files: Record<string, string> = {};
  for (const entry of readdirSync(root, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue;
    const path = `${entry.parentPath}/${entry.name}`.slice(root.length).replace(/^\//, '');
    files[path] = readFileSync(`${root}${path}`, 'utf8');
  }
  return files;
}

/**
 * The fixtures whose files give questions enough to compare (ADR 0086): the ground truth of the
 * AWS and the research fixtures gives one and none.
 */
const ASKED = [
  ['azure', 'synthetic-azure-project'],
  ['big-picture', 'synthetic-big-picture-project'],
] as const;

describe('learning in the explorer is learning on the command line', () => {
  const counted = { questions: 0, steps: 0, answers: 0 };

  it.each(ASKED)('%s: the same answers to the same steps', (_name, fixture) => {
    const subject = { project: sourceOf(fixture) };
    const questions = questionsOf(subject);
    expect(questions.length).toBeGreaterThan(3);
    const steps = script(questions);
    const theirs = commandLineSays(subject, EMPTY_PROGRESS, steps);
    const ours = explorerSays(questions, EMPTY_PROGRESS, steps);
    expect(ours.steps).toHaveLength(theirs.steps.length);
    ours.steps.forEach((answer, index) => {
      expect(answer, `step ${String(index)}: ${JSON.stringify(steps[index])}`).toEqual(
        theirs.steps[index],
      );
    });
    expect(ours.progress).toEqual(theirs.progress);
    // What one side writes, the other reads.
    expect(parseProgress(JSON.parse(JSON.stringify(theirs.progress)))).toEqual(ours.progress);
    counted.questions += questions.length;
    counted.steps += steps.length;
    counted.answers += steps.filter((step) => 'answer' in step).length;
  });

  it('counted what it compared', () => {
    expect(counted).toEqual({ questions: 48, steps: 147, answers: 97 });
  });
});

const decision = (number: string, title: string, context: string, decided: string): string =>
  `# ADR ${number}: ${title}\n\nStatus: accepted\n\n## Context\n\n${context}\n\n## Decision\n\n${decided}\n`;

const BEFORE = {
  'docs/adr/0001-cache.md': decision(
    '0001',
    'Add a cache',
    'Reads were slow.',
    'Put a cache in front of the store.',
  ),
  'docs/adr/0002-queue.md': decision(
    '0002',
    'Use a queue',
    'Uploads timed out.',
    'Process uploads from a queue.',
  ),
  'docs/adr/0003-region.md': decision(
    '0003',
    'Stay in one region',
    'Two regions cost twice.',
    'Run in one region.',
  ),
  'docs/adr/0004-logs.md': decision(
    '0004',
    'Keep logs a month',
    'Storage is paid by the day.',
    'Delete logs after 30 days.',
  ),
  'docs/adr/0005-backups.md': decision(
    '0005',
    'Back up every night',
    'A lost day of orders costs more than the copies.',
    'Copy the store every night.',
  ),
  'docs/adr/0006-alerts.md': decision(
    '0006',
    'Page on errors only',
    'Alerts that fired every hour were ignored.',
    'Send a page only when requests fail.',
  ),
};

/** The first decision reads otherwise, and the third record is gone. The others are as before. */
const AFTER = {
  ...BEFORE,
  'docs/adr/0001-cache.md': decision(
    '0001',
    'Add a cache',
    'Reads were slow.',
    'Put a cache in front of the store, for an hour at most.',
  ),
  'docs/adr/0003-region.md': undefined,
};

describe('progress is invalidated when the evidence changes, on both sides alike', () => {
  let before: readonly Question[];
  let after: readonly Question[];
  let learned: Progress;
  const afterFiles = Object.fromEntries(
    Object.entries(AFTER).filter((entry): entry is [string, string] => entry[1] !== undefined),
  );

  beforeAll(() => {
    before = questionsOf({ project: BEFORE });
    after = questionsOf({ project: afterFiles });
    // Everything answered right, twice: nothing is new and nothing is due.
    const steps = [0, 1].flatMap((day) =>
      before.map((question): LearningStep => ({
        answer: {
          questionId: question.id,
          option: question.answer,
          confidence: 'high',
          at: at(day),
        },
      })),
    );
    learned = commandLineSays({ project: BEFORE }, EMPTY_PROGRESS, steps).progress;
    expect(explorerSays(before, EMPTY_PROGRESS, steps).progress).toEqual(learned);
  });

  it('nothing is stale while the index is as it was', () => {
    expect(staleOf(before, learned)).toEqual({ changed: [], withdrawn: [] });
    expect(nextQuestions(before, learned, { now: at(2), limit: 10 }).picks).toEqual([]);
  });

  it('what changed is asked again first, and what is gone is not asked', () => {
    const steps: LearningStep[] = [
      { stale: {} },
      { next: { now: at(2), limit: 1000 } },
      { review: { now: at(2), maxGaps: 1000 } },
    ];
    const theirs = commandLineSays({ project: afterFiles }, learned, steps);
    const ours = explorerSays(after, learned, steps);
    expect(ours.steps).toEqual(theirs.steps);

    const stale = staleOf(after, learned);
    const byId = new Map(before.map((question) => [question.id, question]));
    expect(stale.changed.length).toBeGreaterThan(0);
    expect(stale.withdrawn.length).toBeGreaterThan(0);
    // Changed: every one rested on the record that was rewritten, or asked for something of the
    // record that is gone and asks for something else now.
    for (const id of stale.changed) {
      expect(JSON.stringify(byId.get(id)?.evidenceIds)).toMatch(/0001-cache\.md|0003-region\.md/);
    }
    expect(stale.changed.some((id) => JSON.stringify(byId.get(id)).includes('0001-cache.md'))).toBe(
      true,
    );
    // Withdrawn: every one was about the record that was removed.
    for (const id of stale.withdrawn) {
      expect(JSON.stringify(byId.get(id))).toContain('0003');
    }
    // What rested, and rests, on the decisions nobody touched stands as it was.
    const onlyUntouched = (question: Question | undefined): boolean =>
      question?.evidenceIds.every(
        (id) =>
          id.includes('0002-queue.md') ||
          id.includes('0004-logs.md') ||
          id.includes('0005-backups.md') ||
          id.includes('0006-alerts.md'),
      ) === true;
    const untouched = after.filter(
      (question) => onlyUntouched(question) && onlyUntouched(byId.get(question.id)),
    );
    expect(untouched.length).toBeGreaterThan(3);
    for (const question of untouched) {
      expect(stale.changed).not.toContain(question.id);
    }
    const next = nextQuestions(after, learned, { now: at(2), limit: 1000 });
    expect(next.picks.filter((pick) => pick.reason === 'changed').map((pick) => pick.id)).toEqual(
      stale.changed,
    );
    expect(
      next.picks.slice(0, stale.changed.length).every((pick) => pick.reason === 'changed'),
    ).toBe(true);
  });

  it('answering what changed settles it', () => {
    const changed = staleOf(after, learned).changed;
    const steps: LearningStep[] = [
      ...changed.map((id): LearningStep => {
        const question = after.find((candidate) => candidate.id === id);
        return {
          answer: { questionId: id, option: question?.answer ?? '', confidence: 'high', at: at(3) },
        };
      }),
      { stale: {} },
      { review: { now: at(3), maxGaps: 1000 } },
    ];
    const theirs = commandLineSays({ project: afterFiles }, learned, steps);
    const ours = explorerSays(after, learned, steps);
    expect(ours).toEqual(theirs);
    expect(staleOf(after, ours.progress).changed).toEqual([]);
    // Each starts over: one right answer, the first box.
    for (const id of changed) {
      expect(ours.progress.questions.find((entry) => entry.questionId === id)?.box).toBe(1);
    }
  });

  it('asks why each decision was made (ADR 0086)', () => {
    expect(before.map((question) => question.template)).toEqual(
      Object.keys(BEFORE).map(() => 'decision-context'),
    );
    expect(before.every((question) => LEVELS.includes(question.level))).toBe(true);
  });
});
