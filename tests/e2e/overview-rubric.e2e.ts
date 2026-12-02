import { execFile } from 'node:child_process';
import { cp, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';
import { chromium, type Browser } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { ATLAS } from '../go-programs.ts';
import {
  checkLayout,
  grade,
  loadRubric,
  screenshotOverview,
  textOfOverview,
  type Grade,
  type Layout,
} from './overview.ts';

/**
 * The Overview of the big-picture fixture graded as a newcomer would use it (ADR 0029): before,
 * as an index without features shows it, and after, with the map of features. Neither has a
 * generated summary: what is measured is what the records alone give. (The fake's sentences say
 * nothing a reader can use, and their citations name the files, which would answer for them.) The pictures are written for a person to look at
 * (`tests/e2e/artifacts/overview/`, or where `ATLAS_E2E_SCREENSHOTS` says), with the grades in
 * `grades.json`.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const FIXTURE = join(REPOSITORY, 'examples/synthetic-big-picture-project');
const SCREENSHOTS = join(
  process.env['ATLAS_E2E_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts'),
  'overview',
);
const run = promisify(execFile);

let browser: Browser;
const workspaces: string[] = [];
const grades: Record<string, Grade> = {};
const layouts: Record<string, Layout> = {};

async function explorerOf(features: boolean, summarized = false, maxRequests = 0): Promise<string> {
  const project = await mkdtemp(join(tmpdir(), 'atlas-e2e-overview-'));
  workspaces.push(project);
  await cp(join(FIXTURE, 'source'), project, { recursive: true });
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
          features,
          agentExtraction: true,
        },
      ],
    }),
  );
  await run(ATLAS, ['index', '--dir', project]);
  if (summarized) {
    await run(ATLAS, [
      'summarize',
      '--dir',
      project,
      '--provider',
      'fake',
      '--lang',
      'ja',
      ...(maxRequests > 0 ? ['--max-requests', String(maxRequests)] : []),
    ]);
  }
  await run(ATLAS, ['explore', '--dir', project]);
  return `${pathToFileURL(join(project, '.atlas/explorer.html')).href}#/overview`;
}

beforeAll(async () => {
  await mkdir(SCREENSHOTS, { recursive: true });
  browser = await chromium.launch();
});

afterAll(async () => {
  await browser.close();
  await writeFile(join(SCREENSHOTS, 'grades.json'), JSON.stringify(grades, null, 2) + '\n');
  await writeFile(join(SCREENSHOTS, 'layouts.json'), JSON.stringify(layouts, null, 2) + '\n');
  for (const project of workspaces) await rm(project, { recursive: true, force: true });
});

describe('the Overview of the big-picture fixture, graded', () => {
  it('answers what a newcomer asks first with the map of features, and did not before', async () => {
    const rubric = await loadRubric(join(FIXTURE, 'ground-truth/overview-rubric.json'));
    for (const [name, features] of [
      ['before', false],
      ['after', true],
    ] as const) {
      const context = await browser.newContext({
        viewport: { width: 1360, height: 900 },
        locale: 'ja-JP',
      });
      const page = await context.newPage();
      await page.goto(await explorerOf(features));
      await page.locator('[data-section="generated-summary"]').waitFor();
      await screenshotOverview(page, join(SCREENSHOTS, `${name}-ja.png`));
      await page.screenshot({ path: join(SCREENSHOTS, `${name}-ja-full.png`), fullPage: true });
      const text = await textOfOverview(page);
      await writeFile(join(SCREENSHOTS, `${name}-ja.txt`), text);
      grades[name] = grade(text, rubric);
      layouts[name] = await checkLayout(page, rubric);
      await context.close();
    }
    console.log(JSON.stringify(grades));
    const answered = (name: string): string[] =>
      (grades[name]?.graded ?? []).filter((item) => item.answered).map((item) => item.id);
    // Before, the records said what the service is, who uses it and what it is built of, and
    // named no feature of it in what a reader reaches first.
    expect({ before: answered('before'), after: answered('after') }).toEqual({
      before: ['what', 'who', 'architecture'],
      after: ['what', 'who', 'features', 'architecture'],
    });
  });

  it('lists nothing a limit left out between the summary and how it is built', async () => {
    const rubric = await loadRubric(join(FIXTURE, 'ground-truth/overview-rubric.json'));
    const context = await browser.newContext({
      viewport: { width: 1360, height: 900 },
      locale: 'ja-JP',
    });
    const page = await context.newPage();
    // A run that leaves most explanations for the next one (ADR 0036).
    await page.goto(await explorerOf(true, true, 8));
    await page.locator('[data-section="generated-summary"]').waitFor();
    await screenshotOverview(page, join(SCREENSHOTS, 'layout-limited-ja.png'));
    const limited = await checkLayout(page, rubric);
    layouts['layout-limited'] = limited;
    await context.close();
    expect(limited.gaps.inHead).toEqual([]);
    expect(limited.gaps.later).toBeGreaterThan(10);
    expect(limited.architecture.pass).toBe(true);
  });

  it('says roughly how it is built right after the summary, no upkeep in it, and only features a user reaches among them', async () => {
    const rubric = await loadRubric(join(FIXTURE, 'ground-truth/overview-rubric.json'));
    // With the fake's explanations too: its sentences quote what the plan gave it, so a part
    // of a README about how the documents are rendered would show in the summary.
    for (const [name, summarized] of [
      ['layout', false],
      ['layout-summarized', true],
    ] as const) {
      const context = await browser.newContext({
        viewport: { width: 1360, height: 900 },
        locale: 'ja-JP',
      });
      const page = await context.newPage();
      await page.goto(await explorerOf(true, summarized));
      await page.locator('[data-section="generated-summary"]').waitFor();
      await screenshotOverview(page, join(SCREENSHOTS, `${name}-ja.png`));
      layouts[name] = await checkLayout(page, rubric);
      await context.close();
    }
    console.log(JSON.stringify(layouts));
    for (const name of ['layout', 'layout-summarized']) {
      const layout = layouts[name];
      expect({ name, architecture: layout?.architecture.pass }).toEqual({
        name,
        architecture: true,
      });
      expect({ name, upkeep: layout?.upkeep.found }).toEqual({ name, upkeep: [] });
      expect(layout?.userFacingOnly.shown).toBe(12);
      // How a request or money moves, the decisions about the service, the page in one
      // language and no record listed for its own sake (ADR 0037).
      expect({
        name,
        flows: layout?.flows,
        writing: layout?.decisions.writing,
        english: layout?.language.english,
        raw: layout?.raw.shown,
      }).toEqual({
        name,
        flows: { shown: 6, cited: 6, need: 3, pass: true },
        writing: [],
        english: [],
        raw: 0,
      });
      expect(layout?.decisions.shown).toHaveLength(6);
      // The first flows are of features a user reaches, none a procedure of operations, and no
      // step shows a mark of Markdown or a tag of HTML (ADR 0038).
      expect({ name, serviceFlows: layout?.serviceFlows.pass }).toEqual({
        name,
        serviceFlows: true,
      });
    }
    // Among the features a user reaches, nothing that is not one (ADR 0031): only 損益計算,
    // which neither its name nor its headings decide, until a model judges it (the fake says
    // it is a mechanism). Without a model 口座開設フロー is a mechanism by its name, so a central
    // feature is missing; a model puts it back (ADR 0033).
    expect({
      layout: [layouts['layout']?.userFacingOnly.wrong, layouts['layout']?.central.missing],
      summarized: [
        layouts['layout-summarized']?.userFacingOnly.wrong,
        layouts['layout-summarized']?.central.missing,
      ],
    }).toEqual({ layout: [['損益計算'], ['口座開設フロー']], summarized: [[], []] });
    // The summary opens with the name of the service and what it is (ADR 0035): without a
    // generated summary there is none, and the check fails.
    expect({
      layout: layouts['layout']?.service.pass,
      summarized: layouts['layout-summarized']?.service,
    }).toEqual({
      layout: false,
      summarized: { opening: expect.stringContaining('資産管理サービス') as unknown, pass: true },
    });
    // A mechanism is under its feature only on strong evidence (ADR 0032): 為替取込 under
    // 模擬売買, by a heading of its own; none under a feature a heading merely mentions. 損益計算,
    // which only a model takes for a mechanism, goes under the feature the model named in a line
    // it cites (ADR 0033).
    expect({
      layout: layouts['layout']?.parents,
      summarized: layouts['layout-summarized']?.parents,
    }).toEqual({
      layout: {
        shown: ['為替取込 → 模擬売買'],
        wrong: [],
        missing: ['損益計算 → 評価額表示'],
        pass: false,
      },
      summarized: {
        shown: expect.arrayContaining(['為替取込 → 模擬売買', '損益計算 → 評価額表示']) as unknown,
        wrong: [],
        missing: [],
        pass: true,
      },
    });
  });
});
