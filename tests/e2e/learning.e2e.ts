import { execFile } from 'node:child_process';
import { cp, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { chromium, type Browser, type BrowserContext, type Page } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import type { ExplorerData, Question } from '@context-atlas/explorer';
import { ATLAS } from '../go-programs.ts';

/**
 * The Learning mode of the explorer in a real browser, on the synthetic Azure fixture as a reader
 * indexes it: its files give questions of every kind a newcomer is asked (ADR 0090). The page
 * is written by the command line and opened from disk. A learner answers questions, closes the
 * page and comes back; then the evidence under a question changes and the page is written
 * again. Run with `pnpm e2e`.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-azure-project');
const SCREENSHOTS = process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts');

const run = promisify(execFile);

let project: string;
let browser: Browser;
let context: BrowserContext;
let page: Page;
let explorer: string;
let questions: readonly Question[];
const requests: string[] = [];
const problems: string[] = [];

/** The questions as the file holds them: where a test, not a learner, looks the answers up. */
async function questionsIn(opened: Page): Promise<readonly Question[]> {
  const text = await opened.locator('#atlas-data').textContent();
  const data = JSON.parse(text ?? '') as ExplorerData;
  if (!data.learning) throw new Error('the file holds no questions');
  return data.learning.questions;
}

const byId = (id: string | null): Question => {
  const question = questions.find((candidate) => candidate.id === id);
  if (!question) throw new Error(`no question ${String(id)}`);
  return question;
};

/** Chooses an option and how sure the learner is, and answers. */
async function answer(option: string, confidence: 'low' | 'medium' | 'high'): Promise<void> {
  const form = page.locator('form[data-action="answer"]');
  await form.locator(`input[name="option"][value="${option}"]`).check();
  await form.locator(`input[name="confidence"][value="${confidence}"]`).check();
  await form.locator('button[type="submit"]').click();
  await form.locator('[data-feedback]').waitFor();
}

const shownQuestion = (): Promise<string | null> =>
  page.locator('[data-section="question"]').getAttribute('data-question');

/** What the browser keeps for this page: the name it is kept under, and the text. */
const kept = (): Promise<[string, string][]> =>
  page.evaluate(() =>
    Object.keys(localStorage).map((key): [string, string] => [
      key,
      localStorage.getItem(key) ?? '',
    ]),
  );

beforeAll(async () => {
  project = await mkdtemp(join(tmpdir(), 'atlas-e2e-learning-'));
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  for (const step of [['init'], ['index'], ['explore']]) {
    await run(ATLAS, [...step, '--dir', project]);
  }

  await mkdir(SCREENSHOTS, { recursive: true });
  browser = await chromium.launch();
  context = await browser.newContext({ viewport: { width: 1360, height: 900 }, locale: 'en-US' });
  explorer = pathToFileURL(join(project, '.atlas/explorer.html')).href;
  page = await context.newPage();
  page.on('request', (request) => requests.push(request.url()));
  page.on('console', (message) => {
    if (message.type() === 'error') problems.push(message.text());
  });
  page.on('pageerror', (error) => problems.push(error.message));
  page.on('dialog', (dialog) => {
    problems.push(`dialog: ${dialog.message()}`);
    void dialog.dismiss();
  });
  await page.goto(explorer);
  questions = await questionsIn(page);
});

afterAll(async () => {
  await browser.close();
  await rm(project, { recursive: true, force: true });
});

describe('Learning in a browser, on the Azure fixture', () => {
  let right: Question;
  let wrong: Question;

  it('leads from the Overview to a first question in two interactions', async () => {
    await page.locator('nav[aria-label="Modes"] [data-mode="learn"]').click();
    const learning = page.locator('[data-section="learning"]');
    await learning.waitFor();
    await expect(page.title()).resolves.toBe('Learning · Context Atlas');
    // Four levels, everything new, and the answers will be kept in this browser.
    const levels = await learning
      .locator('tr[data-level]')
      .evaluateAll((rows) =>
        rows.map((row) =>
          [...row.querySelectorAll('td')].slice(0, 7).map((cell) => cell.innerText),
        ),
      );
    expect(levels.map((row) => row[0])).toEqual([
      'recognition',
      'relationships',
      'rationale',
      'impact',
    ]);
    for (const row of levels) {
      expect(row.slice(1, 5)).toEqual(['0', '0', '0', '0']);
      expect(row[5]).toBe(row[6]);
    }
    expect(levels.reduce((sum, row) => sum + Number(row[6]), 0)).toBe(questions.length);
    // 27 before ADR 0153: comments on bare configuration variables are no longer asked.
    // 24 before ADR 0095: init reads the files of values and records the sections of documents
    // by default, which give questions too.
    expect(questions.length).toBe(19);
    await expect(
      learning.locator('[data-learning-store]').getAttribute('data-learning-store'),
    ).resolves.toBe('browser');
    // What the index does not hold as confirmed is not asked, and the page says how much that is.
    await expect(page.locator('[data-section="not-asked"]').innerText()).resolves.toContain(
      '23 unknown, 0 disputed, 24 inferred and 0 proposed',
    );
    await page.screenshot({ path: join(SCREENSHOTS, 'azure-learning.png'), fullPage: true });

    await learning.locator('a[data-ask]').click();
    await page.locator('[data-section="question"]').waitFor();
    await expect(page.title()).resolves.toBe('Question · Context Atlas');
  });

  it('shows a question without anything of its answer', async () => {
    right = byId(await shownQuestion());
    const section = page.locator('[data-section="question"]');
    await expect(section.locator('.question__prompt').innerText()).resolves.toBe(right.prompt);
    expect(await section.locator('[data-option]').count()).toBe(right.options.length);
    expect(
      await section.locator('[data-record], [data-locator], [data-ref], a[href]').count(),
    ).toBe(0);
    await expect(section.innerText()).resolves.not.toContain(right.explanation);
    expect(await section.locator('input[name="option"]:checked').count()).toBe(0);
    await section.screenshot({ path: join(SCREENSHOTS, 'azure-learning-question.png') });
  });

  it('grades a right answer and shows the records it rests on, with status and locator', async () => {
    await answer(right.answer, 'high');
    const feedback = page.locator('[data-feedback]');
    await expect(feedback.getAttribute('data-feedback')).resolves.toBe('right');
    await expect(feedback.innerText()).resolves.toContain(right.explanation);
    const statements = await feedback.locator('[data-record]').evaluateAll((items) =>
      items.map((item) => ({
        record: item.getAttribute('data-record'),
        status: item.getAttribute('data-status'),
        badge: item.querySelector('[data-badge]') !== null,
        located: item.querySelector('[data-locator], [data-no-evidence]') !== null,
      })),
    );
    for (const id of right.recordIds) {
      const statement = statements.find((item) => item.record === id);
      // The reason a comment gives rests on the comment, an inference (ADR 0024, ADR 0090).
      expect(statement?.status).toMatch(
        right.template === 'comment-reason' ? /^inference$/ : /^confirmed_/,
      );
      expect(statement?.badge && statement.located).toBe(true);
    }
    expect(statements.every((item) => item.badge && item.located)).toBe(true);
    // The same form takes no second answer.
    expect(await page.locator('form[data-action="answer"] input:not([disabled])').count()).toBe(0);
    await feedback.screenshot({ path: join(SCREENSHOTS, 'azure-learning-feedback.png') });
  });

  it('goes on to the next question, and grades a wrong answer given with confidence', async () => {
    await page.locator('[data-feedback] a[data-next]').click();
    await page.locator(`[data-section="question"]:not([data-question="${right.id}"])`).waitFor();
    wrong = byId(await shownQuestion());
    const option = wrong.options.find((candidate) => candidate.id !== wrong.answer);
    await answer(option?.id ?? '', 'high');
    const feedback = page.locator('[data-feedback]');
    await expect(feedback.getAttribute('data-feedback')).resolves.toBe('wrong');
    const expected = wrong.options.find((candidate) => candidate.id === wrong.answer);
    await expect(feedback.locator('[data-answer]').innerText()).resolves.toContain(
      expected?.text ?? 'none',
    );
    await expect(feedback.locator('[data-due]').innerText()).resolves.toBe('Asked again at once.');
  });

  it('keeps the answers in this browser, and nothing of a source with them', async () => {
    await page.goto(`${explorer}#/learn`);
    await page.reload();
    const learning = page.locator('[data-section="learning"]');
    await expect(learning.locator('[data-learning-attempts]').innerText()).resolves.toContain(
      'Answered 2 times, 1 right.',
    );
    // What was answered wrong with confidence is the first gap, and the first thing asked again.
    const gap = page.locator('[data-section="learning-gaps"] [data-learning-gap]').first();
    await expect(gap.getAttribute('data-learning-gap')).resolves.toBe('misconception');
    await expect(gap.getAttribute('data-entity')).resolves.toBe(wrong.entityIds[0]);
    await expect(learning.locator('a[data-ask]').getAttribute('data-ask')).resolves.toBe(wrong.id);

    const stored = await kept();
    expect(stored).toHaveLength(1);
    const [name, text] = stored[0] ?? ['', ''];
    expect(name).toMatch(/^context-atlas:learning:[0-9a-f]{16}$/);
    const progress = JSON.parse(text) as {
      questions: { questionId: string; evidenceIds: string[] }[];
    };
    expect(progress.questions.map((entry) => entry.questionId).sort()).toEqual(
      [right.id, wrong.id].sort(),
    );
    expect(progress.questions.every((entry) => entry.evidenceIds.length === 0)).toBe(true);
    // IDs of questions, fingerprints, times and answers: no name, no path, no statement.
    for (const fromSource of ['ev:', 'modules/', 'env/', 'azurerm', 'resource:', 'config:']) {
      expect(text).not.toContain(fromSource);
    }
  });

  it('asks a question again when the evidence under it changed', async () => {
    // The text behind one piece of evidence of the question answered right is another now:
    // an update of the index writes another hash for it. The page is then written again.
    const file = join(project, '.atlas/atlas-index.json');
    const index = JSON.parse(await readFile(file, 'utf8')) as {
      evidence: { id: string; contentHash: string }[];
    };
    const evidence = index.evidence.find((record) => record.id === right.evidenceIds[0]);
    if (!evidence) throw new Error('the evidence is not in the index');
    evidence.contentHash = `sha256:${'e'.repeat(64)}`;
    await writeFile(file, JSON.stringify(index));
    await run(ATLAS, ['explore', '--dir', project]);

    await page.goto(`${explorer}#/learn`);
    await page.reload();
    const again = await questionsIn(page);
    const changedIds = again
      .filter((question) => byId(question.id).fingerprint !== question.fingerprint)
      .map((question) => question.id);
    expect(changedIds).toContain(right.id);
    // Only questions that cite the evidence changed.
    for (const id of changedIds) expect(byId(id).evidenceIds).toContain(evidence.id);
    expect(changedIds.length).toBeLessThan(questions.length / 2);

    // The two answered questions may cite the same document (both ask about a decision): each
    // that cites it is asked again, the first by its ID first.
    const answered = [right, wrong].filter((question) =>
      question.evidenceIds.includes(evidence.id),
    );
    const learning = page.locator('[data-section="learning"]');
    await expect(learning.locator('[data-learning-attempts]').innerText()).resolves.toContain(
      `To ask now: ${String(answered.length)} changed since you answered`,
    );
    const row = learning.locator(`tr[data-level="${right.level}"] td`);
    await expect(row.nth(4).innerText()).resolves.toBe(
      String(answered.filter((question) => question.level === right.level).length),
    );
    const first = answered.map((question) => question.id).sort()[0];
    await expect(learning.locator('a[data-ask]').getAttribute('data-ask')).resolves.toBe(first);

    await page.goto(`${explorer}#/learn/${encodeURIComponent(right.id)}`);
    const state = page.locator('[data-question-state]');
    await expect(state.getAttribute('data-question-state')).resolves.toBe('changed');
    // Answered again, it is settled, and starts over.
    const now = again.find((question) => question.id === right.id);
    await answer(now?.answer ?? '', 'medium');
    await expect(page.locator('[data-feedback] [data-due]').innerText()).resolves.toContain(
      'box 1 of 5',
    );
    await page.goto(`${explorer}#/learn`);
    await expect(page.locator('[data-learning-attempts]').innerText()).resolves.toContain(
      `To ask now: ${String(answered.length - 1)} changed since you answered`,
    );
  });

  it('takes what the browser kept as input: what does not fit is not used', async () => {
    const [name] = (await kept())[0] ?? [''];
    await page.evaluate(
      ([key, value]) => {
        localStorage.setItem(key ?? '', value ?? '');
      },
      [
        name,
        JSON.stringify({
          format: 1,
          questions: [{ questionId: '<img src=x onerror="window.pwned = 1">', box: 99 }],
        }),
      ],
    );
    await page.reload();
    await expect(page.locator('[data-learning-attempts]').innerText()).resolves.toContain(
      'Answered 0 times, 0 right.',
    );
    const state = await page.evaluate(() => ({
      pwned: (window as unknown as { pwned?: number }).pwned ?? null,
      images: document.querySelectorAll('img').length,
    }));
    expect(state).toEqual({ pwned: null, images: 0 });
  });

  it('asked the network for nothing, and nothing went wrong on the page', () => {
    expect([...new Set(requests)]).toEqual([explorer]);
    expect(problems).toEqual([]);
  });
});
