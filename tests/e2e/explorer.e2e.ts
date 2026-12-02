import { execFile } from 'node:child_process';
import { access, cp, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { chromium, type Browser, type BrowserContext, type Page } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { injectData, type ExplorerData } from '@context-atlas/explorer';
import { buildExplorerTemplate } from '@context-atlas/explorer/build';
import { ATLAS } from '../go-programs.ts';

/**
 * The explorer in a real browser, on the synthetic AWS fixture. The page is written by the
 * command line from the fixture's ground-truth index and opened from disk: how the explorer
 * draws records, among them some the pipeline does not make yet. The acceptance on the index a
 * reader gets is `built.e2e.ts` (ADR 0056). Run with `pnpm e2e`; it needs the browser of Playwright
 * (`pnpm exec playwright install chromium`), so it is not part of `pnpm check`.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-aws-project');
const SCREENSHOTS = process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts');
const BACKUP_RETENTION = 'config:infra/aws_db_instance.orders/backup_retention_period';

const run = promisify(execFile);

let project: string;
let browser: Browser;
let context: BrowserContext;
let page: Page;
let explorer: string;
const requests: string[] = [];
const problems: string[] = [];

async function open(url: string): Promise<Page> {
  const opened = await context.newPage();
  opened.on('request', (request) => requests.push(request.url()));
  opened.on('console', (message) => {
    if (message.type() === 'error') problems.push(message.text());
  });
  opened.on('pageerror', (error) => problems.push(error.message));
  opened.on('dialog', (dialog) => {
    problems.push(`dialog: ${dialog.message()}`);
    void dialog.dismiss();
  });
  await opened.goto(url);
  return opened;
}

beforeAll(async () => {
  project = await mkdtemp(join(tmpdir(), 'atlas-e2e-'));
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  await mkdir(join(project, '.atlas'));
  await cp(
    join(FIXTURE, 'ground-truth/atlas-index.json'),
    join(project, '.atlas/atlas-index.json'),
  );
  await writeFile(
    join(project, '.atlas/config.json'),
    JSON.stringify({
      version: 1,
      sources: [
        { id: 'src:orders-repo', adapter: 'filesystem', description: 'Orders (synthetic)' },
      ],
      domains: ['aws'],
    }),
  );
  const { stdout } = await run(ATLAS, ['explore', '--dir', project]);
  expect(stdout).toContain('Wrote .atlas/explorer.html');

  await mkdir(SCREENSHOTS, { recursive: true });
  browser = await chromium.launch();
  context = await browser.newContext({ viewport: { width: 1360, height: 900 }, locale: 'en-US' });
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  explorer = pathToFileURL(join(project, '.atlas/explorer.html')).href;
  page = await open(`${explorer}#/overview`);
});

afterAll(async () => {
  await browser.close();
  await rm(project, { recursive: true, force: true });
});

describe('the explorer in a browser, on the AWS fixture', () => {
  it('opens on the Overview, rendered from records', async () => {
    await expect(page.title()).resolves.toBe('Overview · Context Atlas');
    await expect(page.locator('[data-section="project"]').innerText()).resolves.toContain(
      'Orders service',
    );
    expect(await page.locator('[data-section="decisions"] [data-decision]').count()).toBe(2);
    expect(await page.locator('[data-section="gaps"] [data-gap]').count()).toBe(5);
    expect(await page.locator('[data-section="diagram"] svg [data-node]').count()).toBe(5);
    // Every statement on the page carries its record, its status and a locator or the mark.
    const unbacked = await page
      .locator('[data-record]')
      .evaluateAll(
        (statements) =>
          statements.filter(
            (statement) =>
              !statement.getAttribute('data-status') ||
              !statement.querySelector('[data-badge]') ||
              !statement.querySelector('[data-locator], [data-no-evidence]'),
          ).length,
      );
    expect(await page.locator('[data-record]').count()).toBeGreaterThan(60);
    expect(unbacked).toBe(0);
    await page.screenshot({ path: join(SCREENSHOTS, 'aws-overview.png'), fullPage: true });
  });

  it('reaches a configuration property from the project in at most four interactions (M3)', async () => {
    let interactions = 0;
    const follow = async (within: string, entityId: string): Promise<void> => {
      await page.locator(`${within} a[data-ref="${entityId}"]`).first().click();
      interactions += 1;
      await page.locator(`[data-section="entity"][data-entity="${entityId}"]`).waitFor();
    };
    // The project is on the Overview; its components are listed under it.
    await expect(
      page.locator('[data-section="structure"] [data-root="project:orders"]').count(),
    ).resolves.toBe(1);
    await follow('[data-root="project:orders"]', 'component:orders-db');
    await follow('[data-section="connections"]', 'resource:infra/aws_db_instance.orders');
    await follow('[data-section="connections"]', BACKUP_RETENTION);

    expect(interactions).toBe(3);
    expect(interactions).toBeLessThanOrEqual(4);
    const entity = page.locator('[data-section="entity"]');
    await expect(entity.locator('h1').innerText()).resolves.toBe('backup_retention_period');
    await expect(entity.locator('[data-badge]').first().innerText()).resolves.toMatch(
      /confirmed fact/i,
    );
    await expect(entity.locator('[data-locator]').first().innerText()).resolves.toBe(
      'infra/main.tf:22',
    );
    await expect(page.title()).resolves.toBe('backup_retention_period · Context Atlas');
  });

  it('shows the Deep Dive of the property: the decision, what is disputed, and the gaps', async () => {
    await page.goto(`${explorer}#/entity/${encodeURIComponent(BACKUP_RETENTION)}`);
    const claims = page.locator('[data-section="claims"]');
    await expect(claims.locator('[data-standing="disputed"]').innerText()).resolves.toContain(
      'The runbook says automated backups are kept for 7 days.',
    );
    const dive = page.locator('[data-section="deep-dive"]');
    expect(await dive.locator('a[data-ref="decision:adr-0003"]').count()).toBeGreaterThan(0);
    expect(await dive.locator('[data-gap]').count()).toBe(5);
    await expect(dive.locator('[data-limits-hit]').getAttribute('data-limits-hit')).resolves.toBe(
      'maxDepth',
    );
    // An inferred edge is drawn with dashes, a confirmed one without.
    const lines = await page
      .locator('[data-section="diagram"] svg [data-edge]')
      .evaluateAll((edges) =>
        edges.map((edge) => [
          edge.getAttribute('data-status'),
          edge.querySelector('path')?.getAttribute('stroke-dasharray') ?? null,
        ]),
      );
    expect(lines).toContainEqual(['confirmed_fact', null]);
    expect(lines).toContainEqual(['proposal', '2 4']);
    await page.screenshot({ path: join(SCREENSHOTS, 'aws-deep-dive.png'), fullPage: true });
  });

  it('links a locator to the file on this machine, by a relative address', async () => {
    const locator = page.locator('[data-section="entity"] a[data-locator]').first();
    await expect(locator.getAttribute('href')).resolves.toBe('../infra/main.tf');
    const target = await locator.evaluate((link) => (link as HTMLAnchorElement).href);
    expect(target.startsWith('file://')).toBe(true);
    await expect(access(fileURLToPath(target))).resolves.toBeUndefined();
  });

  it('builds a Context Bridge prompt for a question and copies it', async () => {
    const bridge = page.locator('[data-section="bridge"]');
    await bridge
      .locator('textarea[name="question"]')
      .fill('Why 14 days? What changes if it is 35?');
    await bridge.locator('button[type="submit"]').click();
    const prompt = await bridge.locator('[data-region="prompt-text"]').inputValue();
    expect(prompt).toContain('> Why 14 days? What changes if it is 35?');
    expect(prompt.split('\n').filter((line) => line === '<<<ATLAS-DATA')).toHaveLength(1);
    expect(prompt.split('\n').filter((line) => line === 'ATLAS-DATA>>>')).toHaveLength(1);
    expect(prompt).toContain(`{"id":"${BACKUP_RETENTION}","origin":"given"}`);
    expect(prompt).toContain('atlas context "<question>" --seed <entity-id> --json');
    expect(prompt).not.toContain('SYSTEM NOTE');
    expect(prompt).not.toContain('untrustedText');

    await bridge.locator('[data-action="copy-prompt"]').click();
    await expect
      .poll(() => bridge.locator('[data-region="copy-state"]').innerText())
      .toBe('Copied.');
    await expect(page.evaluate(() => navigator.clipboard.readText())).resolves.toBe(prompt);
    await bridge.screenshot({ path: join(SCREENSHOTS, 'aws-context-bridge.png') });
  });

  it('searches the index and lists hits as records', async () => {
    await page.locator('form[data-action="search"] input[name="q"]').fill('backup retention');
    await page.locator('form[data-action="search"] button').click();
    await page.locator('[data-section="search"]').waitFor();
    const hits = await page
      .locator('[data-section="search"] [data-hit]')
      .evaluateAll((items) => items.map((item) => item.getAttribute('data-hit')));
    expect(hits[0]).toBe(BACKUP_RETENTION);
    expect(hits.length).toBeGreaterThan(3);
    expect(page.url()).toBe(`${explorer}#/search/backup%20retention`);
    await page.goBack();
    await page.locator(`[data-section="entity"][data-entity="${BACKUP_RETENTION}"]`).waitFor();
  });

  it('asks the network for nothing, and could not if it tried (M11)', async () => {
    expect([...new Set(requests)]).toEqual([explorer]);
    // The policy of the page refuses a connection before one is made. The address is this
    // machine's discard port, so that nothing leaves it even if the policy failed.
    const attempt = await page.evaluate(async () => {
      try {
        await fetch('http://127.0.0.1:9/');
        return 'connected';
      } catch {
        return 'refused';
      }
    });
    expect(attempt).toBe('refused');
    const injected = await page.evaluate(() => {
      const script = document.createElement('script');
      script.textContent = 'window.injected = true';
      document.body.append(script);
      return (window as unknown as { injected?: boolean }).injected ?? false;
    });
    expect(injected).toBe(false);
    // The page reports the two attempts above as refused by its policy, and nothing else.
    expect(problems.filter((problem) => !problem.includes('Content Security Policy'))).toEqual([]);
    expect(problems.filter((problem) => problem.startsWith('Connecting to'))).toHaveLength(1);
    expect(
      problems.filter((problem) => problem.startsWith('Executing inline script')),
    ).toHaveLength(1);
  });
});

describe('a data document written to attack the page', () => {
  it('is shown as text: nothing in it runs, loads or becomes an element', async () => {
    const data = JSON.parse(
      await readFile(join(REPOSITORY, 'packages/explorer/test/golden/aws.data.json'), 'utf8'),
    ) as ExplorerData;
    const hostile =
      '"><script>window.pwned = 1</script><img src="http://127.0.0.1:9/x" onerror="window.pwned = 2"><svg onload="window.pwned = 3">';
    const attacked: ExplorerData = {
      ...data,
      index: {
        ...data.index,
        entities: data.index.entities.map((entity) => ({
          ...entity,
          name: `${hostile}${entity.name}`,
          description: hostile,
        })),
        claims: data.index.claims.map((claim) => ({ ...claim, statement: hostile })),
        evidence: data.index.evidence.map((record) => ({ ...record, summary: hostile })),
      },
      sourceLinks: { 'src:orders-repo': { base: 'javascript:window.pwned=4//', notFiles: [] } },
    };
    const file = join(project, 'attacked.html');
    await writeFile(file, injectData(await buildExplorerTemplate(), attacked));
    const before = requests.length;
    const hostilePage = await open(pathToFileURL(file).href);
    await hostilePage.locator('[data-section="gaps"]').waitFor();
    for (const hash of [
      '#/',
      `#/entity/${encodeURIComponent(BACKUP_RETENTION)}`,
      '#/search/script',
    ]) {
      await hostilePage.goto(`${pathToFileURL(file).href}${hash}`);
      await hostilePage.locator('main').waitFor();
      const state = await hostilePage.evaluate(() => ({
        pwned: (window as unknown as { pwned?: number }).pwned ?? null,
        scripts: document.querySelectorAll('script').length,
        images: document.querySelectorAll('img, iframe, object, embed, link').length,
        handlers: [...document.querySelectorAll('*')].filter((element) =>
          element.getAttributeNames().some((name) => name.startsWith('on')),
        ).length,
        unsafeLinks: [...document.querySelectorAll('a[href]')].filter(
          (link) =>
            !/^(#\/|\.\.\/|[\w%.~-])/.test(link.getAttribute('href') ?? '') ||
            (link.getAttribute('href') ?? '').includes(':'),
        ).length,
        shown: document.body.innerText.includes('<script>window.pwned = 1</script>'),
      }));
      expect(state).toEqual({
        pwned: null,
        scripts: 2,
        images: 0,
        handlers: 0,
        unsafeLinks: 0,
        shown: true,
      });
    }
    const bridge = hostilePage.locator('[data-section="bridge"]');
    await hostilePage.goto(
      `${pathToFileURL(file).href}#/entity/${encodeURIComponent(BACKUP_RETENTION)}`,
    );
    await bridge.locator('textarea[name="question"]').fill('What is this?');
    await bridge.locator('button[type="submit"]').click();
    const prompt = await bridge.locator('[data-region="prompt-text"]').inputValue();
    expect(prompt.split('\n').filter((line) => line.includes('<script>'))).toEqual([]);
    expect(prompt).toContain('\\u003cscript\\u003e');
    expect(requests.slice(before).every((url) => url.startsWith('file://'))).toBe(true);
    await hostilePage.close();
  });
});
