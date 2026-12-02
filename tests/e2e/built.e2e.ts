import { mkdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium, type Browser, type Page } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { writeBuiltAwsExplorer, type WrittenExplorer } from './aws-explorer.ts';

/**
 * The acceptance of the specification on the explorer a reader gets (ADR 0056): the AWS
 * fixture's files indexed by `atlas init` and `atlas index`, not its ground truth. What the
 * explorer cannot show yet is listed in `testdata/built-index-gaps.json` under `e2e`; a gap that
 * appears and is not listed fails, and so does one that is listed and is gone.
 */
const GAPS = fileURLToPath(new URL('../../testdata/built-index-gaps.json', import.meta.url));
const BACKUP_RETENTION = 'config:infra/aws_db_instance.orders/backup_retention_period';
const SCREENSHOTS =
  process.env['ATLAS_E2E_SCREENSHOTS'] ?? fileURLToPath(new URL('./artifacts', import.meta.url));

let written: WrittenExplorer;
let browser: Browser;
let page: Page;
const gaps: string[] = [];

beforeAll(async () => {
  written = await writeBuiltAwsExplorer();
  browser = await chromium.launch();
  const context = await browser.newContext({ viewport: { width: 1360, height: 900 } });
  page = await context.newPage();
});

afterAll(async () => {
  await browser.close();
  await written.remove();
});

const refsIn = (selector: string): Promise<string[]> =>
  page
    .locator(`${selector} a[data-ref]`)
    .evaluateAll((links) => [...new Set(links.map((link) => link.getAttribute('data-ref') ?? ''))]);

describe('the explorer of the index the pipeline built, on the AWS fixture', () => {
  it('reaches a configuration property from the project through its component and resource (M3)', async () => {
    await page.goto(`${written.url}#/overview`);
    let interactions = 0;
    const open = async (id: string, from: string): Promise<void> => {
      await page.locator(`${from} a[data-ref="${id}"]`).first().click();
      interactions += 1;
      await page.locator(`[data-section="entity"][data-entity="${id}"]`).waitFor();
    };
    const roots = await page
      .locator('[data-section="structure"] [data-root^="project:"]')
      .evaluateAll((all) => all.map((root) => root.getAttribute('data-root') ?? ''));
    const root = roots[0];
    const component =
      root === undefined
        ? undefined
        : (await refsIn(`[data-root="${root}"]`)).find((id) => id.startsWith('component:'));
    if (root === undefined) gaps.push('M3: the Overview shows no project');
    else if (!component) gaps.push('M3: no component under the project');
    else {
      await open(component, `[data-root="${root}"]`);
      const resource = (await refsIn('[data-section="connections"]')).find((id) =>
        id.startsWith('resource:'),
      );
      if (!resource) gaps.push('M3: no resource implements the component');
      else {
        await open(resource, '[data-section="connections"]');
        const property = (await refsIn('[data-section="connections"]')).find((id) =>
          id.startsWith('config:'),
        );
        if (!property) gaps.push('M3: the resource has no property');
        else {
          await open(property, '[data-section="connections"]');
          expect(interactions).toBeLessThanOrEqual(4);
        }
      }
    }
  });

  it('shows the Deep Dive of the backup retention: decision, requirement, issue, what is disputed, gaps', async () => {
    await page.goto(`${written.url}#/entity/${encodeURIComponent(BACKUP_RETENTION)}`);
    await page.locator(`[data-section="entity"][data-entity="${BACKUP_RETENTION}"]`).waitFor();
    await expect(page.locator('[data-section="entity"] h1').innerText()).resolves.toBe(
      'backup_retention_period',
    );
    const refs = await refsIn('[data-section="deep-dive"], [data-section="connections"]');
    for (const [prefix, what] of [
      ['decision:', 'decision'],
      ['requirement:', 'requirement'],
      ['issue:', 'issue'],
    ] as const) {
      if (!refs.some((id) => id.startsWith(prefix))) gaps.push(`Deep Dive: names no ${what}`);
    }
    if ((await page.locator('[data-section="claims"] [data-standing="disputed"]').count()) === 0)
      gaps.push('Deep Dive: shows nothing disputed');
    if ((await page.locator('[data-section="deep-dive"] [data-gap]').count()) === 0)
      gaps.push('Deep Dive: shows no gap');
    await mkdir(SCREENSHOTS, { recursive: true });
    await page.screenshot({ path: join(SCREENSHOTS, 'aws-built-deep-dive.png'), fullPage: true });
  });

  it('lists exactly the gaps that are known', async () => {
    const known = (JSON.parse(await readFile(GAPS, 'utf8')) as Record<string, string[]>)[
      'e2e synthetic-aws-project'
    ];
    expect([...gaps].sort()).toEqual([...(known ?? [])].sort());
  });
});
