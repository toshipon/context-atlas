import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { chromium, type Browser } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { writeAwsExplorer, type WrittenExplorer } from './aws-explorer.ts';

/**
 * ADR 0020. A page written with an icon pack draws the icons in the diagram under the page's
 * content security policy, which is the one of ADR 0009: nothing is refused, nothing is
 * fetched. The icon is made up for the test.
 */
const ICON = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 18 18">
  <defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="18"><stop offset="0" stop-color="#3b48cc"/><stop offset="1" style="stop-color:#5565d8"/></linearGradient></defs>
  <rect width="18" height="18" rx="3" fill="url(#g)"/><circle cx="9" cy="9" r="4" fill="#ffffff"/>
</svg>`;

const DATABASE = 'resource:infra/aws_db_instance.orders';

let pack: string;
let written: WrittenExplorer;
let browser: Browser;

beforeAll(async () => {
  pack = await mkdtemp(join(tmpdir(), 'atlas-icons-'));
  await writeFile(join(pack, 'database.svg'), ICON);
  await writeFile(join(pack, 'icons.json'), JSON.stringify({ aws_db_instance: 'database.svg' }));
  written = await writeAwsExplorer(['--icons', pack]);
  browser = await chromium.launch();
});

afterAll(async () => {
  await browser.close();
  await written.remove();
  await rm(pack, { recursive: true, force: true });
});

describe('icons of a local pack in a browser', () => {
  it('draws the icon in the box of its entity, under the policy, from nothing fetched', async () => {
    const page = await browser.newPage();
    const problems: string[] = [];
    const requests: string[] = [];
    page.on('console', (message) => {
      if (message.type() === 'error' || message.type() === 'warning') problems.push(message.text());
    });
    page.on('pageerror', (error) => problems.push(error.message));
    page.on('request', (request) => requests.push(request.url()));
    await page.goto(`${written.url}#/entity/${encodeURIComponent(DATABASE)}`);
    const icon = page.locator('[data-section="diagram"] svg.node__icon').first();
    await expect.poll(() => icon.count()).toBe(1);
    const drawn = await icon.evaluate((element) => ({
      box: element.getBoundingClientRect().width,
      shapes: [...element.querySelectorAll('rect, circle')].map((shape) => shape.tagName),
      gradient: element.querySelector('linearGradient')?.id,
      fill: element.querySelector('rect')?.getAttribute('fill'),
      owner: element.closest('[data-node]')?.getAttribute('data-node'),
    }));
    expect(drawn.box).toBeGreaterThan(0);
    expect(drawn.shapes).toEqual(['rect', 'circle']);
    expect(drawn.fill).toBe(`url(#${drawn.gradient ?? ''})`);
    expect(drawn.owner).toBe(DATABASE);
    expect(problems).toEqual([]);
    expect(requests.filter((url) => !url.startsWith('file:'))).toEqual([]);
    await page.close();
  });
});
