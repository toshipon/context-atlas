import { execFile } from 'node:child_process';
import { cp, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { chromium, type Browser } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { ATLAS } from '../go-programs.ts';

/**
 * The Overview of a workspace in a real browser (ADR 0026): the synthetic workspace fixture, two
 * repositories side by side and no README at the top, indexed and written by the command line as
 * a reader would run it. What the project section says is read from the page in English and in
 * Japanese, and a picture of it is written for a person to look at
 * (`tests/e2e/artifacts/workspace/`, or where `ATLAS_E2E_SCREENSHOTS` says).
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-workspace-project');
const SCREENSHOTS = join(
  process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts'),
  'workspace',
);
const run = promisify(execFile);

const LANGUAGES = [
  {
    name: 'English',
    locale: 'en-US',
    suffix: '',
    notRecorded: 'Not recorded. Write a paragraph under the title of the README',
    provided: 'What its infrastructure provides',
    usedBy: 'used by dev, prod',
  },
  {
    name: 'Japanese',
    locale: 'ja-JP',
    suffix: '-ja',
    notRecorded: '記録なし。README のタイトルの下に段落を書くか',
    provided: 'インフラが提供するもの',
    usedBy: '使う環境: dev、prod',
  },
] as const;

let project: string;
let explorer: string;
let browser: Browser;

beforeAll(async () => {
  project = await mkdtemp(join(tmpdir(), 'atlas-e2e-workspace-'));
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  await mkdir(join(project, '.atlas'));
  await writeFile(
    join(project, '.atlas/config.json'),
    JSON.stringify({
      version: 1,
      sources: [
        { id: 'src:workspace', adapter: 'filesystem', root: '.', description: 'Nagare workspace' },
      ],
    }),
  );
  await run(ATLAS, ['index', '--dir', project]);
  await run(ATLAS, ['explore', '--dir', project]);
  explorer = pathToFileURL(join(project, '.atlas/explorer.html')).href;
  await mkdir(SCREENSHOTS, { recursive: true });
  browser = await chromium.launch();
});

afterAll(async () => {
  await browser.close();
  await rm(project, { recursive: true, force: true });
});

describe.each(LANGUAGES)('the Overview of a workspace in $name', (language) => {
  it('says what each repository is for and can do, with the records it rests on', async () => {
    const context = await browser.newContext({
      viewport: { width: 1360, height: 900 },
      locale: language.locale,
    });
    const page = await context.newPage();
    const problems: string[] = [];
    page.on('pageerror', (error) => problems.push(error.message));
    await page.goto(`${explorer}#/overview`);
    const section = page.locator('[data-section="project"]');
    await section.waitFor();

    const purpose = section.locator('[data-part="purpose"]');
    expect(await purpose.locator('[data-project]').count()).toBe(2);
    expect(await purpose.locator('[data-workspace="2"]').count()).toBe(1);
    const infra = purpose.locator('[data-project="project:nagare-infrastructure"]');
    expect(await infra.innerText()).toContain(
      'Nagare の Azure 基盤を Terraform で管理するリポジトリです',
    );
    const docs = purpose.locator('[data-project="project:nagare-docs"]');
    expect(await docs.locator('[data-not-recorded="purpose"]').innerText()).toContain(
      language.notRecorded,
    );

    const capabilities = section.locator('[data-part="capabilities"]');
    const scope = capabilities.locator('[data-scope="project:nagare-infrastructure"]');
    // A label is drawn in capitals; what it says is its text.
    expect(await scope.textContent()).toContain(language.provided);
    const provided = scope.locator('[data-provided]');
    expect(await provided.count()).toBe(4);
    for (const line of await provided.all()) {
      expect(await line.innerText()).toContain(language.usedBy);
      // Each directory is a link to its record, which shows its evidence.
      expect(await line.locator('a[data-ref]').count()).toBe(1);
    }
    const network = scope.locator('[data-provided="nagare-infra/modules/network"]');
    expect(await network.locator('[data-group="Network"]').getAttribute('data-count')).toBe('4');
    expect(await scope.locator('[data-environments="nagare-infra/env"]').count()).toBe(1);
    expect(await scope.locator('[data-decision]').count()).toBe(3);
    const docsScope = capabilities.locator('[data-scope="project:nagare-docs"]');
    expect(await docsScope.locator('[data-decision]').count()).toBe(4);
    expect(await docsScope.locator('[data-provided]').count()).toBe(0);

    // A directory leads to its record and the evidence of it.
    await network.locator('a[data-ref]').click();
    await page.locator('main h1').filter({ hasText: 'nagare-infra/modules/network' }).waitFor();
    expect(await page.locator('[data-locator]').count()).toBeGreaterThan(0);

    await page.goto(`${explorer}#/overview`);
    await section.waitFor();
    // What a reader asks first: what each repository is for and what it can do.
    // Taken from the whole page, so that the bar that stays at the top covers nothing.
    for (const [name, part] of [
      ['purpose', purpose],
      ['capabilities', capabilities],
    ] as const) {
      const box = await part.boundingBox();
      if (!box) throw new Error(`${name} is not drawn`);
      await page.screenshot({
        path: join(SCREENSHOTS, `overview-${name}${language.suffix}.png`),
        fullPage: true,
        clip: box,
      });
    }
    expect(problems).toEqual([]);
    await context.close();
  });
});
