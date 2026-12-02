import { execFile } from 'node:child_process';
import { cp, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { chromium, type Browser, type BrowserContext, type Page } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { ATLAS } from '../go-programs.ts';
import { grade, loadRubric } from './overview.ts';

/**
 * The wiki of the big-picture fixture in a browser (ADR 0039), graded as "readable like a wiki":
 * the explorer opens on its overview; the contents list at least six pages; the first screen of
 * the overview answers what the service is, who uses it, its main features and how it is built;
 * the page of the charge shows a sequence drawn; every diagram of every page is drawn, every page
 * has three paragraphs or a diagram and no card of a record; the drawing of the system shows its
 * users, the systems outside, the apps and the data, from the drawing of the documents and, when
 * there is none, from the records; and nothing is asked of the network. The fixture is summarized
 * with the fake, in Japanese. Pictures of four pages are written to `tests/e2e/artifacts/wiki/`
 * (or where `ATLAS_E2E_SCREENSHOTS` says), with what was measured in `wiki.json`.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-big-picture-project');
const SCREENSHOTS = join(
  process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts'),
  'wiki',
);
const run = promisify(execFile);

let browser: Browser;
let context: BrowserContext;
let explorer: string;
let withoutDrawing: string;
const workspaces: string[] = [];
const requests: string[] = [];
const problems: string[] = [];
const measured: Record<string, unknown> = {};

async function explorerOf(without?: string): Promise<string> {
  const project = await mkdtemp(join(tmpdir(), 'atlas-e2e-wiki-'));
  workspaces.push(project);
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
  if (without !== undefined) await rm(join(project, without));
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
  await run(ATLAS, ['index', '--dir', project]);
  await run(ATLAS, ['summarize', '--dir', project, '--provider', 'fake', '--lang', 'ja']);
  await run(ATLAS, ['explore', '--dir', project]);
  return pathToFileURL(join(project, '.atlas/explorer.html')).href;
}

async function open(hash: string): Promise<Page> {
  const page = await context.newPage();
  page.on('request', (request) => requests.push(request.url()));
  page.on('pageerror', (error) => problems.push(error.message));
  await page.goto(`${explorer}?lang=ja${hash}`);
  await page.locator('main h1').first().waitFor();
  return page;
}

beforeAll(async () => {
  await mkdir(SCREENSHOTS, { recursive: true });
  [explorer, withoutDrawing] = await Promise.all([
    explorerOf(),
    explorerOf('mirai-docs/03_設計/図/システム構成図.mmd'),
  ]);
  browser = await chromium.launch();
  context = await browser.newContext({ viewport: { width: 1360, height: 900 }, locale: 'ja-JP' });
}, 120_000);

afterAll(async () => {
  await browser.close();
  await writeFile(join(SCREENSHOTS, 'wiki.json'), JSON.stringify(measured, null, 2) + '\n');
  for (const project of workspaces) await rm(project, { recursive: true, force: true });
});

/** The text a reader sees on the first screen, without scrolling. */
async function firstScreen(page: Page): Promise<string> {
  return page.evaluate(() => {
    const out: string[] = [];
    const walker = document.createTreeWalker(
      document.querySelector('main') ?? document.body,
      NodeFilter.SHOW_TEXT,
    );
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const parent = node.parentElement;
      if (!parent || parent.closest('details:not([open]) > :not(summary)')) continue;
      const box = parent.getBoundingClientRect();
      if (box.height > 0 && box.top < window.innerHeight && box.bottom > 0)
        out.push(node.textContent ?? '');
    }
    return out.join(' ');
  });
}

describe('the wiki of the big-picture fixture, in a browser', () => {
  it('opens on the overview, with the contents of at least six pages on the left', async () => {
    const page = await open('');
    expect(await page.locator('[data-wiki-page]').getAttribute('data-wiki-page')).toBe('overview');
    const pages = await page.locator('.wiki-nav > ol > li').count();
    expect(pages).toBeGreaterThanOrEqual(6);
    await expect(page.locator('.wiki-nav').isVisible()).resolves.toBe(true);
    measured['contents'] = pages;
    await page.screenshot({ path: join(SCREENSHOTS, 'overview.png') });
    await page.close();
  });

  it('answers on the first screen of the overview what it is, who uses it, its features and how it is built', async () => {
    const page = await open('');
    const text = await firstScreen(page);
    const rubric = await loadRubric(join(FIXTURE, 'ground-truth/overview-rubric.json'));
    const graded = grade(text, { ...rubric, budgetCharacters: text.length });
    measured['firstScreen'] = { characters: text.length, graded: graded.graded };
    expect(graded.graded.filter((item) => !item.answered)).toEqual([]);
    await page.close();
  });

  it('draws the system by its users, the systems outside, the apps and the data, as the documents draw it', async () => {
    const page = await open('#/wiki/architecture');
    const drawing = page.locator(
      '[data-section="drawing"] > figure svg[data-diagram="architecture"]',
    );
    await expect(drawing.getAttribute('data-source')).resolves.toBe('document');
    const roles = await drawing
      .locator('[data-role]')
      .evaluateAll((parts) => [...new Set(parts.map((part) => part.getAttribute('data-role')))]);
    for (const role of ['users', 'external', 'apps', 'data']) expect(roles).toContain(role);
    const box = await drawing.boundingBox();
    expect(box?.width ?? 0).toBeGreaterThan(400);
    measured['architecture'] = { roles, boxes: await drawing.locator('[data-box]').count() };
    await page.screenshot({ path: join(SCREENSHOTS, 'architecture.png'), fullPage: true });
    await page.close();
  });

  it('draws the system from the records when the documents draw none, by its parts, not its kinds of resource', async () => {
    const page = await context.newPage();
    page.on('request', (request) => requests.push(request.url()));
    await page.goto(`${withoutDrawing}?lang=ja#/wiki/architecture`);
    const drawing = page.locator(
      '[data-section="drawing"] > figure svg[data-diagram="architecture"]',
    );
    await expect(drawing.getAttribute('data-source')).resolves.toBe('records');
    const roles = await drawing
      .locator('[data-role]')
      .evaluateAll((parts) => [...new Set(parts.map((part) => part.getAttribute('data-role')))]);
    for (const role of ['users', 'external', 'apps', 'data']) expect(roles).toContain(role);
    // A box of the main layers is a part of the system, never a kind of resource.
    const labels = await drawing
      .locator('[data-box]:not([data-role="support"])')
      .evaluateAll((parts) => parts.map((part) => part.getAttribute('data-label')));
    const families = [
      'edge',
      'networking',
      'compute',
      'containers',
      'messaging',
      'database',
      'storage',
      'secrets',
      'identity',
      'monitoring',
      'management',
      'cost',
      'other',
    ];
    expect(labels.filter((label) => families.includes(label ?? ''))).toEqual([]);
    measured['architectureFromRecords'] = { roles, boxes: labels.length };
    await page.screenshot({ path: join(SCREENSHOTS, 'architecture-records.png'), fullPage: true });
    await page.close();
  });

  it('shows the sequence of the charge drawn on its page', async () => {
    const page = await open('#/wiki/overview');
    await page
      .locator('.wiki-nav a[href^="#/wiki/flow"]', { hasText: 'プレミアムプラン課金の申込' })
      .click();
    const sequence = page.locator('svg[data-diagram="sequence"]');
    await sequence.waitFor();
    expect(await sequence.locator('[data-participant]').count()).toBe(7);
    expect(await sequence.locator('[data-step]').count()).toBe(8);
    expect((await sequence.boundingBox())?.height ?? 0).toBeGreaterThan(200);
    await page.screenshot({ path: join(SCREENSHOTS, 'flow.png'), fullPage: true });
    await page.close();
  });

  it('draws every diagram of every page, with three paragraphs or a diagram and no card of a record on each', async () => {
    const page = await open('');
    const ids = await page
      .locator('.wiki-nav a')
      .evaluateAll((links) =>
        links.map((link) =>
          decodeURIComponent((link.getAttribute('href') ?? '').replace('#/wiki/', '')),
        ),
      );
    const pages: Record<
      string,
      { paragraphs: number; diagrams: number; drawn: number; cards: number }
    > = {};
    for (const id of ids) {
      await page.goto(`${explorer}?lang=ja#/wiki/${encodeURIComponent(id)}`);
      await page.locator(`[data-wiki-page="${id}"]`).waitFor();
      pages[id] = await page.evaluate(() => {
        const article = document.querySelector('.wiki-page');
        const diagrams = [...(article?.querySelectorAll('svg[data-diagram]') ?? [])];
        return {
          paragraphs:
            article?.querySelectorAll('.wiki-paragraph, .wiki-steps li, .wiki-list li, dd')
              .length ?? 0,
          diagrams: diagrams.length,
          drawn: diagrams.filter((svg) => {
            const box = svg.getBoundingClientRect();
            return (
              box.width > 0 && box.height > 0 && svg.querySelector('rect, line, path') !== null
            );
          }).length,
          cards: article?.querySelectorAll('.statement, [data-badge]').length ?? 0,
        };
      });
    }
    measured['pages'] = pages;
    const failing = Object.entries(pages).filter(
      ([, found]) =>
        (found.paragraphs < 3 && found.diagrams === 0) ||
        found.drawn !== found.diagrams ||
        found.cards > 0,
    );
    expect(failing).toEqual([]);
    expect(ids.length).toBe(31);
    await page.close();
  });

  it('shows the page of a feature, with its prose, where it is reached and its flow', async () => {
    const page = await open('#/wiki/overview');
    await page
      .locator('.wiki-nav a[href^="#/wiki/feature"]', { hasText: 'ポートフォリオ登録' })
      .click();
    await page.locator('[data-wiki-kind="feature"]').waitFor();
    expect(await page.locator('[data-section="entries"]').count()).toBe(1);
    expect(await page.locator('[data-section="flows"] a').count()).toBeGreaterThan(0);
    await page.screenshot({ path: join(SCREENSHOTS, 'feature.png'), fullPage: true });
    await page.close();
  });

  it('names the service and says what it is on the first screen of the overview', async () => {
    const page = await open('');
    const text = await firstScreen(page);
    const rubric = (await loadRubric(
      join(FIXTURE, 'ground-truth/overview-rubric.json'),
    )) as unknown as {
      service: { name: string; describes: string[] };
    };
    expect(text).toContain(rubric.service.name);
    expect(rubric.service.describes.some((words) => text.includes(words))).toBe(true);
    // The summary of the project leads, under its own heading.
    expect(await page.locator('[data-section="service"]').count()).toBe(1);
    await page.close();
  });

  it('lays the counts of the legend out evenly, wide and narrow, in both schemes (ADR 0054)', async () => {
    const rows: Record<string, number[]> = {};
    for (const colorScheme of ['light', 'dark'] as const) {
      for (const [name, width] of [
        ['wide', 1360],
        ['narrow', 390],
      ] as const) {
        const other = await browser.newContext({
          viewport: { width, height: 900 },
          colorScheme,
          locale: 'ja-JP',
        });
        const page = await other.newPage();
        await page.goto(`${explorer}?lang=ja#/wiki/overview`);
        const cards = page.locator('.atlas-legend__counts > div');
        await cards.first().waitFor();
        const boxes = await cards.evaluateAll((all) =>
          all.map((card) => {
            const box = card.getBoundingClientRect();
            return { top: Math.round(box.top), width: Math.round(box.width) };
          }),
        );
        const tops = [...new Set(boxes.map((box) => box.top))];
        rows[`${colorScheme}-${name}`] = tops.map(
          (top) => boxes.filter((box) => box.top === top).length,
        );
        // Every card of a row is as wide as the others, and nothing scrolls sideways.
        expect(new Set(boxes.map((box) => box.width)).size).toBe(1);
        await expect(
          page.evaluate(
            () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
          ),
        ).resolves.toBe(0);
        await other.close();
      }
    }
    expect(rows).toEqual({
      'light-wide': [5],
      'light-narrow': [3, 2],
      'dark-wide': [5],
      'dark-narrow': [3, 2],
    });
  });

  it('lays the cards of where things stand out as the counts of the legend, wide and narrow (ADR 0077)', async () => {
    const rows: Record<string, number[]> = {};
    for (const [name, width] of [
      ['wide', 1360],
      ['narrow', 390],
    ] as const) {
      const other = await browser.newContext({ viewport: { width, height: 900 }, locale: 'ja-JP' });
      const page = await other.newPage();
      await page.goto(`${explorer}?lang=ja#/wiki/overview`);
      const cards = page.locator('.status-cards > .status-card');
      await cards.first().waitFor();
      const boxes = await cards.evaluateAll((all) =>
        all.map((card) => {
          const box = card.getBoundingClientRect();
          return { top: Math.round(box.top), width: Math.round(box.width) };
        }),
      );
      const tops = [...new Set(boxes.map((box) => box.top))];
      rows[name] = tops.map((top) => boxes.filter((box) => box.top === top).length);
      // Every card is as wide as the others, and nothing scrolls sideways.
      expect(new Set(boxes.map((box) => box.width)).size).toBe(1);
      await expect(
        page.evaluate(
          () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
        ),
      ).resolves.toBe(0);
      await other.close();
    }
    expect(rows).toEqual({ wide: [5], narrow: [3, 2] });
  });

  it('says nothing in English on a page in Japanese, but names and code', async () => {
    const page = await open('');
    const ids = await page
      .locator('.wiki-nav a')
      .evaluateAll((links) =>
        links.map((link) =>
          decodeURIComponent((link.getAttribute('href') ?? '').replace('#/wiki/', '')),
        ),
      );
    const english: string[] = [];
    for (const id of ids) {
      await page.goto(`${explorer}?lang=ja#/wiki/${encodeURIComponent(id)}`);
      await page.locator(`[data-wiki-page="${id}"]`).waitFor();
      english.push(
        ...(await page.evaluate(() => {
          const out: string[] = [];
          // A word of a name, a path or a label of the data document is a name of a source; a
          // word of what a record says (its description, a statement) is not, since the command
          // line writes some of those in its own voice in English.
          const named = new Set<string>();
          const collect = (value: unknown, key: string): void => {
            if (typeof value === 'string') {
              if (key !== 'description' && key !== 'statement' && key !== 'notice')
                for (const word of value.match(/[A-Za-z]+/g) ?? []) named.add(word);
            } else if (Array.isArray(value)) {
              for (const item of value) collect(item, key);
            } else if (value !== null && typeof value === 'object')
              for (const [name, item] of Object.entries(value)) collect(item, name);
          };
          collect(JSON.parse(document.getElementById('atlas-data')?.textContent ?? '{}'), '');
          const walker = document.createTreeWalker(
            document.querySelector('.wiki-page') ?? document.body,
            NodeFilter.SHOW_TEXT,
          );
          for (let node = walker.nextNode(); node; node = walker.nextNode()) {
            if (node.parentElement?.closest('code, svg, sup, .wiki-sources') !== null) continue;
            const text = node.textContent ?? '';
            for (const run of text.match(/[A-Za-z]+(?:[ ,]+[A-Za-z]+){3,}/g) ?? []) {
              if ((run.match(/[A-Za-z]+/g) ?? []).some((word) => !named.has(word))) out.push(run);
            }
          }
          return out;
        })),
      );
    }
    measured['english'] = english;
    expect(english).toEqual([]);
    expect(english.join(' ')).not.toMatch(/Project described by|is not recorded|declared in/);
    await page.close();
  });

  it('lists the features the map shows, those of users and then those of operators', async () => {
    const page = await open('#/overview');
    const map = await page.evaluate(() => {
      const cards = [
        ...document.querySelectorAll('[data-section="feature-map"] .feature-card'),
      ].filter((card) => card.closest('[data-not-user-facing]') === null);
      return {
        users: cards
          .filter((card) => card.closest('[data-operators]') === null)
          .map((card) => card.getAttribute('data-feature')),
        operators: cards
          .filter((card) => card.closest('[data-operators]') !== null)
          .map((card) => card.getAttribute('data-feature')),
      };
    });
    await page.goto(`${explorer}?lang=ja#/wiki/features`);
    await page.locator('[data-wiki-page="features"]').waitFor();
    const listed = await page
      .locator('.wiki-nav a[href^="#/wiki/feature%3A"]')
      .evaluateAll((links) =>
        links.map((link) =>
          decodeURIComponent(link.getAttribute('href') ?? '').replace('#/wiki/feature:', ''),
        ),
      );
    measured['features'] = { map: map.users.length + map.operators.length, wiki: listed.length };
    expect(listed).toEqual([...map.users, ...map.operators]);
    await page.close();
  });

  it('shows the parts grouped by kind, never a layer whole, the drawing as drawn a press away', async () => {
    for (const url of [explorer, withoutDrawing]) {
      const page = await context.newPage();
      page.on('request', (request) => requests.push(request.url()));
      await page.goto(`${url}?lang=ja#/wiki/architecture`);
      const shown = page.locator(
        '[data-section="drawing"] > figure svg[data-diagram="architecture"]',
      );
      const boxes = await shown.locator('[data-box]:not([data-role="support"])').count();
      // Drawn at its size, not shrunk to the column: its names and words read at 100% (ADR 0049).
      const scale = await shown.evaluate(
        (svg) => svg.getBoundingClientRect().width / Number(svg.getAttribute('width')),
      );
      measured[url === explorer ? 'containersScale' : 'containersScaleFromRecords'] = scale;
      expect(scale).toBeGreaterThanOrEqual(0.99);
      // A box of 外部システム (10) or データ (14) says nothing of what it holds (ADR 0047).
      expect(await shown.locator('[data-label^="kind:layer:"]').count()).toBe(0);
      expect(boxes).toBeLessThanOrEqual(20);
      measured[url === explorer ? 'boxesShown' : 'boxesShownFromRecords'] = boxes;
      if (url === explorer) {
        const asDrawn = page.locator('[data-region="drawing-as-drawn"]');
        await asDrawn.locator('summary').click();
        expect(await asDrawn.locator('[data-box]').count()).toBe(50);
        // The containers inside the boundary of the system; what runs it listed apart (ADR 0045).
        expect(await shown.locator('[data-boundary="system"]').count()).toBe(1);
        expect(await shown.locator('[data-role="support"], [data-role="other"]').count()).toBe(0);
        const operations = await page
          .locator('[data-section="operations"] [data-operations]')
          .allInnerTexts();
        measured['operations'] = operations;
        expect(operations.length).toBe(3);
        expect(operations.join(' ')).toContain('Key Vault');
      }
      await page.close();
    }
  });

  it('draws on the overview who uses the system and what it connects to, no line across another', async () => {
    const page = await open('');
    const drawing = page.locator('[data-section="built"] svg[data-diagram="context"]');
    const parts = await drawing.locator('[data-box]').evaluateAll((boxes) =>
      boxes.map((box) => ({
        role: box.getAttribute('data-role'),
        label: box.getAttribute('data-label'),
      })),
    );
    // Lines as drawn: a straight line each, from its two ends.
    const lines = await drawing.locator('[data-from]').evaluateAll((all) =>
      all.map((line) => {
        const numbers = (
          line
            .querySelector('path')
            ?.getAttribute('d')
            ?.match(/-?\d+(?:\.\d+)?/g) ?? []
        ).map(Number);
        return {
          ends: [line.getAttribute('data-from'), line.getAttribute('data-to')],
          points: numbers,
        };
      }),
    );
    const side = (a: number[], b: number[], c: number[]): number =>
      ((b[0] ?? 0) - (a[0] ?? 0)) * ((c[1] ?? 0) - (a[1] ?? 0)) -
      ((b[1] ?? 0) - (a[1] ?? 0)) * ((c[0] ?? 0) - (a[0] ?? 0));
    let crossings = 0;
    lines.forEach((one, i) => {
      for (const other of lines.slice(i + 1)) {
        if (one.ends.some((end) => other.ends.includes(end))) continue;
        const [p, q] = [one.points.slice(0, 2), one.points.slice(2, 4)];
        const [r, t] = [other.points.slice(0, 2), other.points.slice(2, 4)];
        if (side(r, t, p) * side(r, t, q) < 0 && side(p, q, r) * side(p, q, t) < 0) crossings++;
      }
    });
    measured['context'] = { parts, lines: lines.length, crossings };
    expect(parts.filter((part) => part.role === 'users').map((part) => part.label)).toEqual([
      '個人投資家のアプリ',
      '運営画面',
    ]);
    expect(parts.filter((part) => part.role === 'external').map((part) => part.label)).toEqual([
      'App Store',
      'Google Play',
      'Zカード 決済 API',
      'Firebase Cloud Messaging',
      'Apple Push Notification',
      'SendGrid',
      'Twilio',
      'Sentry',
      'ZipLookup',
      'Zカード API',
    ]);
    await drawing.screenshot({ path: join(SCREENSHOTS, 'context.png') });
    // Drawn at its size, not shrunk to the column: its names read at 100% (ADR 0046).
    const scale = await drawing.evaluate(
      (svg) => svg.getBoundingClientRect().width / Number(svg.getAttribute('width')),
    );
    measured['contextScale'] = scale;
    expect(scale).toBeGreaterThanOrEqual(0.99);
    expect(parts.length).toBeLessThanOrEqual(14);
    expect(lines.length).toBe(12);
    expect(crossings).toBe(0);
    // The overview draws no container: those are on the page of the architecture.
    expect(
      await page.locator('[data-section="built"] svg[data-diagram="architecture"]').count(),
    ).toBe(0);
    await page.close();
  });

  it('names no page for its file', async () => {
    const page = await open('');
    const names = await page
      .locator('.wiki-nav a')
      .evaluateAll((links) => links.map((link) => link.textContent.trim()));
    measured['names'] = names;
    expect(
      names.filter((name) => /_|シーケンス図|\.mmd|\.md|(?:設計|要件)書?$/.test(name)),
    ).toEqual([]);
    await page.close();
  });

  it('says how it is built layer by layer, with no empty parentheses and no note of a label', async () => {
    const page = await open('');
    const built = await page.locator('[data-section="built"] .wiki-paragraph').allInnerTexts();
    measured['built'] = built;
    // The way through and each layer: a model is asked for two or three sentences of each layer,
    // which the fake gives where its excerpts name the parts of a layer.
    expect(built.length).toBeGreaterThanOrEqual(4);
    const sentences = built.map((text) => (text.match(/。/g) ?? []).length);
    expect(sentences.filter((count) => count < 1)).toEqual([]);
    expect(sentences.filter((count) => count >= 2).length).toBeGreaterThanOrEqual(3);
    const ids = await page
      .locator('.wiki-nav a')
      .evaluateAll((links) =>
        links.map((link) =>
          decodeURIComponent((link.getAttribute('href') ?? '').replace('#/wiki/', '')),
        ),
      );
    const marked: string[] = [];
    for (const id of ids) {
      await page.goto(`${explorer}?lang=ja#/wiki/${encodeURIComponent(id)}`);
      const text = await page.locator(`[data-wiki-page="${id}"] .wiki-body`).innerText();
      for (const found of text.match(/[（(]\s*[）)]|[（(]・/g) ?? [])
        marked.push(`${id}: ${found}`);
    }
    expect(marked).toEqual([]);
    await page.close();
  });

  it('says on the overview what each layer does and where requests go, not their hosts and not how many', async () => {
    const rubric = await loadRubric(join(FIXTURE, 'ground-truth/overview-rubric.json'));
    const page = await open('');
    const built = (
      await page.locator('[data-section="built"] .wiki-paragraph').allInnerTexts()
    ).join('\n');
    // Hosts and addresses are on the page of the architecture, not here (ADR 0043).
    const details = rubric.overviewDetails ?? [];
    expect(details.length).toBeGreaterThan(0);
    expect(details.filter((detail) => built.includes(detail))).toEqual([]);
    expect(
      built.match(/\b(?:\d{1,3}\.){3}\d{1,3}\b|[a-z0-9-]+\.[a-z0-9-]+\.[a-z]{2,}/gi) ?? [],
    ).toEqual([]);
    // A sentence names what the parts are, never a box by how many it stands for.
    expect(built.match(/[^\s、。]+\s*（\d+）/g) ?? []).toEqual([]);
    const route = await page.locator('[data-section="built"] .wiki-paragraph').first().innerText();
    measured['route'] = route;
    expect(route).toContain('決済・カードの外部サービス');
    expect(route).not.toContain('外部システム');
    await page.goto(`${explorer}?lang=ja#/wiki/architecture`);
    const page2 = await page.locator('[data-wiki-page="architecture"] .wiki-body').innerText();
    expect(details.filter((detail) => page2.includes(detail)).length).toBeGreaterThan(0);
    await page.close();
  });

  it('draws those who use the service apart from the systems outside, every arrow with what goes along it', async () => {
    const page = await open('#/wiki/architecture');
    const drawing = page.locator(
      '[data-section="drawing"] > figure svg[data-diagram="architecture"]',
    );
    const parts = await drawing.locator('[data-box]').evaluateAll((boxes) =>
      boxes.map((box) => ({
        role: box.getAttribute('data-role'),
        label: box.getAttribute('data-label'),
      })),
    );
    const users = parts.filter((part) => part.role === 'users').map((part) => part.label);
    const external = parts.filter((part) => part.role === 'external').map((part) => part.label);
    measured['usersAndOutside'] = { users, external };
    // Only what people use is a user: the document draws services outside beside the clients and
    // containers of storage, with arrows from the CDN, in a group of the system (ADR 0042-0044).
    expect(users).toEqual(['個人投資家のアプリ', '運営画面']);
    expect(users.filter((label) => /API|Service|Server/i.test(label ?? ''))).toEqual([]);
    const rubric = await loadRubric(join(FIXTURE, 'ground-truth/overview-rubric.json'));
    const notUsers = rubric.notUsers ?? [];
    expect(notUsers.length).toBeGreaterThan(0);
    const inUsers = (
      await drawing
        .locator('[data-role="users"]')
        .evaluateAll((boxes) => boxes.map((box) => box.textContent))
    ).join(' ');
    expect(notUsers.filter((name) => inUsers.includes(name))).toEqual([]);
    const textOfRole = async (role: string): Promise<string> =>
      (
        await drawing
          .locator(`[data-role="${role}"]`)
          .evaluateAll((boxes) => boxes.map((box) => box.textContent))
      ).join(' ');
    const outside = await textOfRole('external');
    const stores = await textOfRole('data');
    measured['notOutsideNotData'] = { outside, stores };
    expect((rubric.notOutside ?? []).filter((name) => outside.includes(name))).toEqual([]);
    expect((rubric.notData ?? []).filter((name) => stores.includes(name))).toEqual([]);
    expect(await textOfRole('apps')).toContain('Migration Job');
    // Each role is drawn once.
    const layers = await drawing
      .locator('[data-layer]')
      .evaluateAll((all) => all.map((layer) => layer.getAttribute('data-layer')));
    expect(layers.length).toBe(new Set(layers).size);
    // A box of several of one kind is named by the kind.
    expect(external).toEqual([
      'kind:store',
      'kind:payment',
      'kind:notification',
      'Sentry',
      'ZipLookup',
    ]);
    // A store of a system outside drawn among the data is outside, not inside (ADR 0046).
    const notInside = rubric.notInside ?? [];
    expect(notInside.length).toBeGreaterThan(0);
    const inside = (
      await Promise.all(['edge', 'gateway', 'apps', 'messaging', 'data'].map(textOfRole))
    ).join(' ');
    expect(notInside.filter((name) => inside.includes(name))).toEqual([]);
    expect(notInside.filter((name) => outside.includes(name))).toEqual(notInside);
    const names = await drawing
      .locator('[data-role="external"]')
      .evaluateAll((boxes) =>
        boxes.map((box) =>
          [...box.querySelectorAll('.wiki-diagram__name')].map((line) => line.textContent).join(''),
        ),
      );
    expect(names.map((name) => name.replace(/\s/g, ''))).toEqual([
      'アプリストア（2）',
      '決済・カードの外部サービス（2）',
      'プッシュ通知（4）',
      'Sentry',
      'ZipLookup',
    ]);
    // Who uses the service, on the overview, by the same reading.
    await page.goto(`${explorer}?lang=ja`);
    const who = await page.locator('[data-section="users"]').innerText();
    measured['who'] = who;
    expect(who).toContain('個人投資家のアプリ');
    expect(notUsers.filter((name) => who.includes(name))).toEqual([]);
    // What the apps use, as the overview says it, holds no store of a system outside.
    const route = await page.locator('[data-section="built"] .wiki-paragraph').first().innerText();
    const used = route.split('ともつながります')[0]?.split('アプリは')[1] ?? '';
    expect(notInside.filter((name) => used.includes(name))).toEqual([]);
    expect(parts.some((part) => part.label === 'Internet')).toBe(false);
    const arrows = await drawing.locator('[data-arrow]').count();
    const words = await drawing.locator('[data-words]').count();
    measured['arrowsWithWords'] = { arrows, words };
    expect(words).toBe(arrows);
    await page.close();
  });

  it('lists the features of operators apart, in the contents and on the overview', async () => {
    const page = await open('');
    const children = await page
      .locator('[data-wiki-nav="features"] > ol > li')
      .evaluateAll((items) =>
        items.map((item) => item.getAttribute('data-wiki-nav-label') ?? item.textContent.trim()),
      );
    const at = children.indexOf('operator');
    measured['featuresInContents'] = children;
    expect(at).toBeGreaterThan(0);
    expect(children.slice(at + 1).map((name) => name.replace(/^[\d.]+\s*/, ''))).toEqual([
      '運営画面',
      '重複口座検知',
      '問い合わせ対応',
      '運営画面のお知らせ一斉送信',
    ]);
    const listed = await page.locator('[data-section="main-features"] a').allInnerTexts();
    for (const name of ['運営画面', '重複口座検知', '問い合わせ対応']) {
      expect(listed.some((text) => text.endsWith(` ${name}`))).toBe(false);
    }
    // No heading twice on the overview.
    const headings = await page.locator('.wiki-page h2').allInnerTexts();
    expect(headings.length).toBe(new Set(headings).size);
    await page.close();
  });

  it('shows every page of a flow with its diagram, its steps cited and a readable name', async () => {
    const page = await open('');
    const flows = await page.locator('.wiki-nav a[href^="#/wiki/flow%3A"]').evaluateAll((links) =>
      links.map((link) => ({
        id: decodeURIComponent(link.getAttribute('href') ?? '').replace('#/wiki/', ''),
        name: link.textContent.trim(),
      })),
    );
    expect(flows.length).toBe(8);
    const checked: Record<string, unknown> = {};
    for (const flow of flows) {
      await page.goto(`${explorer}?lang=ja#/wiki/${encodeURIComponent(flow.id)}`);
      await page.locator('[data-wiki-kind="flow"]').waitFor();
      const found = await page.evaluate(() => {
        const article = document.querySelector('.wiki-page');
        const svg = article?.querySelector('svg[data-diagram]');
        const box = svg?.getBoundingClientRect();
        const steps = [...(article?.querySelectorAll('.wiki-steps li') ?? [])];
        return {
          title: article?.querySelector('h1')?.textContent ?? '',
          diagram: svg?.getAttribute('data-diagram') ?? '',
          drawn: box !== undefined && box.width > 0 && box.height > 0,
          steps: steps.length,
          cited: steps.filter((step) => step.querySelector('[data-cite]') !== null).length,
          sources: article?.querySelectorAll('[data-source-file]').length ?? 0,
        };
      });
      checked[flow.name] = found;
      expect(found.drawn, flow.name).toBe(true);
      expect(found.steps, flow.name).toBeGreaterThanOrEqual(2);
      expect(found.cited, flow.name).toBe(found.steps);
      expect(found.sources, flow.name).toBeGreaterThan(0);
      expect(found.title, flow.name).not.toMatch(/_|シーケンス図/);
    }
    measured['flowPages'] = checked;
    await page.goto(
      `${explorer}?lang=ja#/wiki/${encodeURIComponent(flows.find((flow) => flow.name.endsWith('価格アラートの処理'))?.id ?? '')}`,
    );
    await page.locator('svg[data-diagram="steps"]').waitFor();
    await page.screenshot({ path: join(SCREENSHOTS, 'flow-steps.png'), fullPage: true });
    await page.close();
  });

  it('shows every page of a feature with what it is filed under, where it is reached or documented, and prose', async () => {
    const page = await open('');
    const features = await page
      .locator('.wiki-nav a[href^="#/wiki/feature%3A"]')
      .evaluateAll((links) =>
        links.map((link) => ({
          id: decodeURIComponent(link.getAttribute('href') ?? '').replace('#/wiki/', ''),
          name: link.textContent.trim(),
        })),
      );
    expect(features.length).toBe(16);
    const checked: Record<string, unknown> = {};
    for (const feature of features) {
      await page.goto(`${explorer}?lang=ja#/wiki/${encodeURIComponent(feature.id)}`);
      await page.locator('[data-wiki-kind="feature"]').waitFor();
      const found = await page.evaluate(() => {
        const article = document.querySelector('.wiki-page');
        return {
          lead: article?.querySelector('.wiki-body > .wiki-paragraph')?.textContent ?? '',
          paragraphs: article?.querySelectorAll('.wiki-paragraph').length ?? 0,
          sections: [...(article?.querySelectorAll('.wiki-section') ?? [])].map(
            (section) => section.getAttribute('data-section') ?? '',
          ),
          cards: article?.querySelectorAll('.statement, [data-badge]').length ?? 0,
        };
      });
      checked[feature.name] = found;
      expect(found.lead, feature.name).toContain('分類');
      expect(found.paragraphs, feature.name).toBeGreaterThanOrEqual(3);
      expect(
        found.sections.some((name) => name === 'entries' || name === 'documents'),
        feature.name,
      ).toBe(true);
      expect(found.cards, feature.name).toBe(0);
    }
    measured['featurePages'] = checked;
    await page.goto(
      `${explorer}?lang=ja#/wiki/${encodeURIComponent(features.find((feature) => feature.name.endsWith('問い合わせ対応'))?.id ?? '')}`,
    );
    await page.locator('[data-wiki-kind="feature"]').waitFor();
    await page.screenshot({ path: join(SCREENSHOTS, 'feature-operator.png'), fullPage: true });
    await page.close();
  });

  it('says each layer in words, never a name of a group nobody gave or the words of arrows strung together', async () => {
    const page = await open('');
    const labels = await page.evaluate(() => {
      const data = JSON.parse(document.getElementById('atlas-data')?.textContent ?? '{}') as {
        wiki?: { architectureDetail?: { arrows: { label?: string }[] } };
      };
      return (data.wiki?.architectureDetail?.arrows ?? [])
        .flatMap((arrow) => arrow.label ?? [])
        .filter((label) => /[A-Za-z]+ [A-Za-z]+/.test(label));
    });
    expect(labels.length).toBeGreaterThan(3);
    const texts: Record<string, string> = {
      // What the section says in sentences; its drawing names a box of several with how many.
      overview: (await page.locator('[data-section="built"] .wiki-paragraph').allInnerTexts()).join(
        '\n',
      ),
    };
    await page.goto(`${explorer}?lang=ja#/wiki/architecture`);
    texts['architecture'] = await page.locator('[data-section="layers"]').innerText();
    for (const [where, text] of Object.entries(texts)) {
      expect(text.match(/[A-Za-z]+\s*[（(]\d+[）)]/g) ?? [], where).toEqual([]);
      expect(
        labels.filter((label) => text.includes(label)),
        where,
      ).toEqual([]);
    }
    measured['layersText'] = texts;
    await page.close();
  });

  it('asks nothing of the network and throws nothing', () => {
    expect(requests.filter((url) => !url.startsWith('file:'))).toEqual([]);
    expect(problems).toEqual([]);
  });
});
