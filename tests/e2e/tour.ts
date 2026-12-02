/**
 * Pictures of every screen of the explorer, for a person to look at (ADR 0053, 0054): the wiki (its
 * overview, the drawing of the system in its context, the page of the architecture and its
 * containers, a flow), the Overview, an entity, search, Learning and the panel of questions with
 * an answer, in English and Japanese, in the light and the dark scheme, at 1440 and 390 px.
 *
 * The big-picture fixture is indexed and summarized with the fake in a directory of its own and
 * served by `atlas serve --provider fake` on 127.0.0.1. Nothing else is asked of anything.
 *
 *   node tests/e2e/tour.ts <out directory> [atlas binary]
 *
 * The binary is the one the browser tests build (`node_modules/.cache/context-atlas/atlas`)
 * unless another is named; build it first with `go build -o <that path> ./cmd/atlas`. `ONLY=chat`
 * writes the screens whose name holds the word. `TOUR_PROJECT=<dir>` pictures a project that is
 * already indexed and summarized instead (its explorer is written again by the binary), such as a
 * copy of this repository; `TOUR_QUESTION` is what the panel is asked.
 */
import { execFile, spawn } from 'node:child_process';
import { cp, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { promisify } from 'node:util';
import { chromium, type Page } from 'playwright';
import { ATLAS } from '../go-programs.ts';

const run = promisify(execFile);
const REPOSITORY = resolve(import.meta.dirname, '../..');
const FIXTURE = join(REPOSITORY, 'examples/synthetic-big-picture-project/source');
const [outArgument, atlasArgument] = process.argv.slice(2);
if (outArgument === undefined) throw new Error('usage: node tests/e2e/tour.ts <out> [atlas]');
const out = resolve(outArgument);
const atlas = atlasArgument ?? ATLAS;
const only = process.env['ONLY'];
const given = process.env['TOUR_PROJECT'];
const question = process.env['TOUR_QUESTION'] ?? '決済はどこで行われますか';

const project = given === undefined ? await mkdtemp(join(tmpdir(), 'atlas-tour-')) : resolve(given);
if (given === undefined) await indexTheFixture();
await run(atlas, ['explore', '--dir', project]);
await mkdir(out, { recursive: true });

async function indexTheFixture(): Promise<void> {
  await cp(FIXTURE, project, { recursive: true });
  await mkdir(join(project, '.atlas'));
  await writeFile(
    join(project, '.atlas/config.json'),
    JSON.stringify({
      version: 1,
      sources: [
        {
          id: 'src:mirai',
          adapter: 'filesystem',
          root: '.',
          description: 'Mirai workspace (synthetic)',
          sections: true,
          features: true,
          agentExtraction: true,
        },
      ],
    }),
  );
  await run(atlas, ['index', '--dir', project]);
  await run(atlas, ['summarize', '--dir', project, '--provider', 'fake', '--lang', 'ja']);
}

const server = spawn(atlas, ['serve', '--dir', project, '--port', '0', '--provider', 'fake'], {
  stdio: ['ignore', 'pipe', 'pipe'],
});
const address = await new Promise<string>((done, fail) => {
  let printed = '';
  server.stdout.on('data', (chunk: Buffer) => {
    printed += chunk.toString('utf8');
    const found = /http:\/\/127\.0\.0\.1:\d+\//.exec(printed);
    if (found) done(found[0]);
  });
  server.on('exit', () => {
    fail(new Error(`atlas serve ended: ${printed}`));
  });
});

interface Screen {
  readonly name: string;
  readonly hash: string;
  readonly prepare?: (page: Page) => Promise<void>;
}

async function scrollTo(page: Page, selector: string): Promise<void> {
  const found = page.locator(selector).first();
  if ((await found.count()) === 0) return;
  await found.evaluate((element) => {
    element.scrollIntoView({ block: 'start', behavior: 'instant' });
  });
}

async function ask(page: Page): Promise<void> {
  const panel = page.locator('aside[data-chat="served"]');
  await panel.locator('textarea').fill(question);
  await panel.locator('button[type="submit"]').click();
  await panel.locator('[data-turn="1"] [data-found]').first().waitFor({ timeout: 20_000 });
}

const SCREENS: readonly Screen[] = [
  { name: 'wiki-overview', hash: '#/wiki/overview' },
  {
    name: 'wiki-context',
    hash: '#/wiki/overview',
    prepare: (page) => scrollTo(page, 'main figure'),
  },
  { name: 'wiki-architecture', hash: '#/wiki/architecture' },
  {
    name: 'wiki-containers',
    hash: '#/wiki/architecture',
    prepare: (page) => scrollTo(page, 'main figure'),
  },
  {
    name: 'wiki-flow',
    hash: '#/wiki/overview',
    prepare: async (page) => {
      await page.locator('a[href^="#/wiki/flow"]').first().click();
      await page.locator('main h1').first().waitFor();
      await scrollTo(page, 'main figure');
    },
  },
  { name: 'explore-overview', hash: '#/overview' },
  {
    name: 'entity',
    hash: '#/overview',
    prepare: async (page) => {
      await page.locator('main a[href^="#/entity/"]').first().click();
      await page.locator('main h1').first().waitFor();
    },
  },
  { name: 'search', hash: `#/search/${encodeURIComponent(process.env['TOUR_SEARCH'] ?? '決済')}` },
  { name: 'learn', hash: '#/learn' },
  { name: 'chat', hash: '#/wiki/overview', prepare: ask },
];
const LANGUAGES = ['en', 'ja'] as const;
const SCHEMES = ['light', 'dark'] as const;
const WIDTHS = [
  { name: 'wide', viewport: { width: 1440, height: 900 } },
  { name: 'narrow', viewport: { width: 390, height: 844 } },
] as const;

const browser = await chromium.launch();
// The server keeps the threads of every page it serves: the panel is asked last, so that no
// other picture shows an answer.
const passes = [
  SCREENS.filter((screen) => screen.prepare !== ask),
  SCREENS.filter((screen) => screen.prepare === ask),
];
try {
  for (const pass of passes)
    for (const language of LANGUAGES)
      for (const scheme of SCHEMES)
        for (const width of WIDTHS) {
          const context = await browser.newContext({
            viewport: width.viewport,
            colorScheme: scheme,
            locale: language === 'ja' ? 'ja-JP' : 'en-US',
          });
          for (const screen of pass) {
            if (only !== undefined && !screen.name.includes(only)) continue;
            const page = await context.newPage();
            await page.goto(`${address}?lang=${language}${screen.hash}`);
            await page.locator('main h1').first().waitFor();
            await screen.prepare?.(page);
            await page.screenshot({
              path: join(out, `${screen.name}-${language}-${scheme}-${width.name}.png`),
            });
            await page.close();
          }
          await context.close();
        }
} finally {
  await browser.close();
  server.kill();
  if (given === undefined) await rm(project, { recursive: true, force: true });
}
console.log(`Wrote the pictures to ${out}`);
