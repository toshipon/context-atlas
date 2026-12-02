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
 * An explorer that stays up to date (ADR 0073), in a browser: `atlas serve` serves an invented
 * project; a document of it is changed on disk; the page that is open says so, is drawn again
 * with the new records where the reader is, without being opened again, and keeps what was typed
 * in the panel of questions. The page of a file written before the change says how many
 * documents changed since its index, and what brings it up to date.
 */
const run = promisify(execFile);
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const SCREENSHOTS = join(
  process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts'),
  'live',
);
const BILLING =
  '# Billing\n\n## Invoices\n\nInvoices are sent by `invoice-mailer` every night.\n\n## Retries\n\nThe mailer reads the queue `billing-events`.\n';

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
  project = await mkdtemp(join(tmpdir(), 'atlas-e2e-live-'));
  await mkdir(join(project, 'docs'), { recursive: true });
  await mkdir(join(project, '.atlas'));
  await writeFile(join(project, 'docs/billing.md'), BILLING);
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
  server = spawn(
    ATLAS,
    ['serve', '--dir', project, '--port', '0', '--provider', 'fake', '--watch', '200ms'],
    { stdio: ['ignore', 'pipe', 'pipe'] },
  );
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

describe('an explorer that stays up to date', () => {
  it('is drawn again with what changed on disk, without being opened again', async () => {
    const page = await context.newPage();
    const problems: string[] = [];
    const requests: string[] = [];
    page.on('pageerror', (error) => problems.push(error.message));
    page.on('request', (request) => requests.push(request.url()));
    await page.goto(`${address}#/search/Refunds`);
    await page.locator('main h1').first().waitFor();
    const freshness = page.locator('[data-region="freshness"]');
    await expect(freshness.innerText()).resolves.toContain('Index written');
    await expect(page.locator('main').innerText()).resolves.not.toContain('Refunds');
    await page.screenshot({ path: join(SCREENSHOTS, 'served-before.png') });
    // The page is not opened again: what it holds stays.
    await page.evaluate(() => {
      (window as unknown as { kept: string }).kept = 'still here';
    });
    const field = page.locator('aside[data-chat="served"] textarea');
    await field.fill('A question not sent yet');

    await writeFile(
      join(project, 'docs/billing.md'),
      `${BILLING}\n## Refunds\n\nRefunds are sent by \`refund-mailer\`.\n`,
    );
    await page.waitForFunction(
      () => document.querySelector('main')?.textContent.includes('Refunds') === true,
      undefined,
      { timeout: 20_000 },
    );
    await expect(page.evaluate(() => (window as unknown as { kept?: string }).kept)).resolves.toBe(
      'still here',
    );
    expect(page.url()).toContain('#/search/Refunds');
    await expect(field.inputValue()).resolves.toBe('A question not sent yet');
    // Once it is done, there is no band: the page is as new as its sources.
    await page.locator('.live-root:empty').waitFor({ state: 'attached' });
    await expect(page.locator('[data-region="freshness"] [data-changed]').count()).resolves.toBe(0);
    await page.screenshot({ path: join(SCREENSHOTS, 'served-after.png') });

    expect(problems).toEqual([]);
    const origin = new URL(address).origin;
    expect(requests.filter((url) => !url.startsWith(origin))).toEqual([]);
    expect(requests.some((url) => url.endsWith('/api/data'))).toBe(true);
  });

  it('says on the page of a file how many documents changed since its index', async () => {
    // The server would index the change at once: it is stopped first.
    const ended = new Promise((resolve) => server.once('exit', resolve));
    server.kill();
    await ended;
    await writeFile(join(project, 'docs/billing.md'), `${BILLING}\n## Disputes\n`);
    await run(ATLAS, ['explore', '--dir', project]);
    const page = await context.newPage();
    await page.goto(pathToFileURL(join(project, '.atlas/explorer.html')).href);
    await page.locator('main h1').first().waitFor();
    const band = page.locator('[data-region="freshness"] [data-changed]');
    await expect(band.innerText()).resolves.toContain('1 document has changed');
    await expect(band.innerText()).resolves.toContain('atlas index && atlas explore');
    await page.screenshot({ path: join(SCREENSHOTS, 'file-changed.png') });
  });
});
