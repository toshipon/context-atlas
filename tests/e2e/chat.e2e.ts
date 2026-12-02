import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { chromium, type Browser, type BrowserContext } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { ATLAS } from '../go-programs.ts';

/**
 * The panel of questions in a browser (ADR 0048): `atlas serve` serves the explorer of an
 * invented project, with the fake of `--provider fake` as the model; a question typed in the
 * panel is answered with the mark of an inference, `[1]`, and its sources, which lead to the
 * record of the lines they cite; the second question of the conversation is answered too; and
 * nothing is asked of anything but the server. The page of a file says that `atlas serve`
 * answers questions, and asks nothing.
 */
const run = promisify(execFile);
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const SCREENSHOTS = join(
  process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts'),
  'chat',
);

let project: string;
let server: ChildProcess;
let address: string;
let browser: Browser;
let context: BrowserContext;

async function started(child: ChildProcess): Promise<string> {
  return new Promise((resolve, reject) => {
    let printed = '';
    const timer = setTimeout(() => {
      reject(new Error(`atlas serve did not start: ${printed}`));
    }, 20_000);
    child.stdout?.on('data', (chunk: Buffer) => {
      printed += chunk.toString('utf8');
      const found = /http:\/\/127\.0\.0\.1:\d+\//.exec(printed);
      if (found) {
        clearTimeout(timer);
        resolve(found[0]);
      }
    });
    child.on('exit', (code) => {
      clearTimeout(timer);
      reject(new Error(`atlas serve ended with ${String(code)}: ${printed}`));
    });
  });
}

beforeAll(async () => {
  project = await mkdtemp(join(tmpdir(), 'atlas-e2e-chat-'));
  await mkdir(join(project, 'docs'), { recursive: true });
  await mkdir(join(project, '.atlas'));
  await writeFile(
    join(project, 'docs/billing.md'),
    '# Billing\n\n## Invoices\n\nInvoices are sent by `invoice-mailer` every night.\n\n## Retries\n\nThe mailer reads the queue `billing-events`.\n',
  );
  await writeFile(
    join(project, '.atlas/config.json'),
    JSON.stringify({
      version: 1,
      sources: [
        {
          id: 'src:docs',
          adapter: 'filesystem',
          root: 'docs',
          description: 'Billing documents (synthetic)',
          sections: true,
          agentExtraction: true,
        },
      ],
    }),
  );
  await run(ATLAS, ['index', '--dir', project]);
  await run(ATLAS, ['explore', '--dir', project]);
  server = spawn(ATLAS, ['serve', '--dir', project, '--port', '0', '--provider', 'fake'], {
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  address = await started(server);
  await mkdir(SCREENSHOTS, { recursive: true });
  browser = await chromium.launch();
  context = await browser.newContext({ viewport: { width: 1440, height: 900 }, locale: 'en-US' });
});

afterAll(async () => {
  await browser.close();
  server.kill();
  await rm(project, { recursive: true, force: true });
});

describe('the panel of questions', () => {
  it('answers a question with its sources, and the second question of the conversation', async () => {
    const page = await context.newPage();
    const requests: string[] = [];
    const problems: string[] = [];
    page.on('request', (request) => requests.push(request.url()));
    page.on('pageerror', (error) => problems.push(error.message));
    await page.goto(address);
    await page.locator('main h1').first().waitFor();
    const panel = page.locator('aside[data-chat="served"]');
    await expect(panel.isVisible()).resolves.toBe(true);
    // Beside the page on a wide screen.
    const box = await panel.boundingBox();
    expect(box?.x ?? 0).toBeGreaterThan(900);

    await panel.locator('textarea').fill('What are invoices?');
    await panel.locator('button[type="submit"]').click();
    const first = panel.locator('[data-turn="1"] [data-found="true"]');
    await first.waitFor();
    await expect(first.locator('[data-badge="inference"]').count()).resolves.toBe(1);
    await expect(first.locator('.chat__mark').first().innerText()).resolves.toBe('[1]');
    await expect(first.locator('.chat__sources').innerText()).resolves.toContain('billing.md:');
    // A sentence the check dropped is said to be left out, and is not shown.
    await expect(first.innerText()).resolves.toContain('not shown');
    await expect(first.innerText()).resolves.not.toContain('made-up-term');
    // The fake loses those sentences again when it writes the answer again: the answer says that
    // only part of it could be checked (ADR 0050).
    await expect(first.locator('[data-partial]').count()).resolves.toBe(1);

    // A citation leads to the record of the lines it cites; the panel stays.
    await first.locator('.chat__mark').first().click();
    await page.waitForURL(/#\/entity\//);
    await expect(page.locator('main h1').first().innerText()).resolves.not.toBe('');
    await expect(panel.locator('[data-turn="1"]').count()).resolves.toBe(1);

    await panel.locator('textarea').fill('And when?');
    await panel.locator('textarea').press('Enter');
    await panel.locator('[data-turn="2"] [data-found="true"]').waitFor();
    await page.screenshot({ path: join(SCREENSHOTS, 'chat.png') });

    const origin = new URL(address).origin;
    expect(requests.filter((url) => !url.startsWith(origin))).toEqual([]);
    expect(problems).toEqual([]);
    await page.close();
  });

  it('offers nothing a question does not match, only where to write, and examples in the field (ADR 0076, 0173)', async () => {
    const page = await context.newPage();
    await page.goto(address);
    await page.locator('main h1').first().waitFor();
    const panel = page.locator('aside[data-chat="served"]');
    await expect(panel.locator('textarea').getAttribute('placeholder')).resolves.toMatch(
      /^e\.g\. /,
    );
    // A thread of its own: the server keeps the threads of the tests before.
    await panel.locator('[data-action="chat-new"]').click();
    await panel.locator('textarea').fill('zebracorn');
    await panel.locator('button[type="submit"]').click();
    const answer = panel.locator('[data-found="false"]').last();
    await answer.waitFor();
    await expect(answer.locator('[data-not-connected] p').count()).resolves.toBe(4);
    // Nothing matched its words: no record unrelated to it is offered, and no heading is said
    // with nothing under it; where to write what would answer it is (ADR 0173).
    await expect(answer.locator('[data-action="chat-suggest"]').count()).resolves.toBe(0);
    await expect(answer.locator('[data-near]').count()).resolves.toBe(0);
    const said = await answer.innerText();
    expect(said).toContain('Nothing recorded is near the question');
    expect(said).not.toMatch(/to start from/);
    // Where to connect what was not consulted (ADR 0087).
    expect(said).toContain('to .atlas/config.json');
    await page.screenshot({ path: join(SCREENSHOTS, 'chat-not-found.png') });
    await page.close();
  });

  it('sets the width of the panel by dragging its edge or with the keys, and keeps it', async () => {
    const page = await context.newPage();
    const problems: string[] = [];
    page.on('pageerror', (error) => problems.push(error.message));
    await page.goto(address);
    await page.locator('main h1').first().waitFor();
    const panel = page.locator('.chat-root');
    const edge = page.locator('[data-action="chat-width"]');
    const before = (await panel.boundingBox())?.width ?? 0;
    const grip = await edge.boundingBox();
    if (!grip) throw new Error('no edge');
    await page.mouse.move(grip.x + grip.width / 2, grip.y + 200);
    await page.mouse.down();
    await page.mouse.move(grip.x + grip.width / 2 - 100, grip.y + 200, { steps: 5 });
    await page.mouse.move(grip.x + grip.width / 2 - 200, grip.y + 200, { steps: 5 });
    await page.mouse.up();
    const dragged = (await panel.boundingBox())?.width ?? 0;
    expect(dragged).toBeGreaterThan(before + 150);
    // The keys move the edge too: the right arrow narrows the panel on the right.
    await edge.focus();
    const valued = Number(await edge.getAttribute('aria-valuenow'));
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowRight');
    await expect(edge.getAttribute('aria-valuenow')).resolves.toBe(String(valued - 32));
    // Past the bounds it goes no further.
    await page.keyboard.press('End');
    const most = Number(await edge.getAttribute('aria-valuemax'));
    await expect(edge.getAttribute('aria-valuenow')).resolves.toBe(String(most));
    await page.keyboard.press('Home');
    await expect(edge.getAttribute('aria-valuenow')).resolves.toBe('288');
    await page.keyboard.press('Shift+ArrowLeft');
    // The browser keeps it: the page opened again has the same width.
    await page.reload();
    await page.locator('main h1').first().waitFor();
    await expect(edge.getAttribute('aria-valuenow')).resolves.toBe('352');
    expect(Math.round((await panel.boundingBox())?.width ?? 0)).toBe(352);
    await page.screenshot({ path: join(SCREENSHOTS, 'chat-width.png') });

    // On a narrow screen the panel is under the page, the edge is not there, and nothing
    // scrolls sideways.
    await page.setViewportSize({ width: 900, height: 900 });
    await expect(edge.isVisible()).resolves.toBe(false);
    const narrow = await panel.boundingBox();
    expect(narrow?.width ?? 0).toBeGreaterThan(800);
    await expect(
      page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).resolves.toBe(true);
    expect(problems).toEqual([]);
    await page.close();
  });

  it('keeps questions in threads, and an answer goes to its thread while another is shown', async () => {
    const page = await context.newPage();
    const problems: string[] = [];
    page.on('pageerror', (error) => problems.push(error.message));
    await page.goto(address);
    await page.locator('main h1').first().waitFor();
    const panel = page.locator('aside[data-chat="served"]');
    const names = panel.locator('[data-action="chat-show"]');
    const before = await names.count();

    await panel.locator('[data-action="chat-new"]').click();
    await panel.locator('textarea').fill('Who sends the invoices?');
    await panel.locator('textarea').press('Enter');
    await panel.locator('[data-turn="1"] [data-found="true"]').waitFor();
    await expect(names.count()).resolves.toBe(before + 1);

    // The next answer is held back on its way, so that it is still being asked for while the
    // other thread is shown.
    let release = (): void => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route('**/api/ask', async (route) => {
      await held;
      await route.continue();
    });
    await panel.locator('[data-action="chat-new"]').click();
    await panel.locator('textarea').fill('What are the retries?');
    await panel.locator('textarea').press('Enter');
    await panel.locator('[data-waiting]').waitFor();
    const waiting = panel.locator('.chat__thread-waiting');
    await expect(waiting.count()).resolves.toBe(1);
    // The first thread, shown while the second waits: its own question and answer only.
    await names.filter({ hasText: 'Who sends the invoices?' }).click();
    await expect(panel.locator('.chat__question').allTextContents()).resolves.toEqual([
      'Question Who sends the invoices?',
    ]);
    await expect(panel.locator('textarea').isDisabled()).resolves.toBe(false);
    release();
    await waiting.waitFor({ state: 'detached' });
    // The answer went to the thread it was asked in, not to the one shown.
    await expect(panel.locator('[data-turn]').count()).resolves.toBe(1);
    await names.filter({ hasText: 'What are the retries?' }).click();
    await panel.locator('[data-turn="1"] [data-found="true"]').waitFor();
    await expect(panel.locator('.chat__question').innerText()).resolves.toContain(
      'What are the retries?',
    );
    await page.unroute('**/api/ask');
    await page.screenshot({ path: join(SCREENSHOTS, 'chat-threads.png') });

    // A thread deleted is forgotten by the server: the page opened again lists the others.
    await panel
      .locator('[data-action="chat-remove"][aria-label*="Who sends the invoices?"]')
      .click();
    await expect(names.filter({ hasText: 'Who sends the invoices?' }).count()).resolves.toBe(0);
    await page.reload();
    await page.locator('main h1').first().waitFor();
    await names.filter({ hasText: 'What are the retries?' }).waitFor();
    await expect(names.filter({ hasText: 'Who sends the invoices?' }).count()).resolves.toBe(0);
    await expect(panel.locator('[data-turn="1"] [data-found="true"]').count()).resolves.toBe(1);
    expect(problems).toEqual([]);
    await page.close();
  });

  it('says in the page of a file that atlas serve answers questions, and asks nothing', async () => {
    const page = await context.newPage();
    const requests: string[] = [];
    page.on('request', (request) => requests.push(request.url()));
    await page.goto(pathToFileURL(join(project, '.atlas/explorer.html')).href);
    await page.locator('main h1').first().waitFor();
    const panel = page.locator('aside[data-chat="file"]');
    await panel.locator('summary').click();
    await expect(panel.innerText()).resolves.toContain('atlas serve');
    await expect(panel.locator('textarea').count()).resolves.toBe(0);
    expect(requests.filter((url) => !url.startsWith('file:'))).toEqual([]);
    await page.close();
  });
});
