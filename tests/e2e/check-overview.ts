/**
 * Grade the Overview of any explorer file as a newcomer would use it (ADR 0029): open it in a
 * browser, write a picture of what a reader sees first and of the whole page, and, given a
 * rubric, say which of its questions the text a reader reaches first answers. It also checks the
 * layout (ADR 0030): how it is built starts within a screen below the summary, the summary holds
 * no terms of upkeep, the features a user reaches are the only cards shown unfolded (ADR 0031);
 * and (ADR 0037) at least three flows with every step cited, no rule of writing the documents
 * among the decisions of why, no English on a page in Japanese, no line of configuration
 * unfolded. For a
 * project whose answers are not written down, look at the picture and grade it by hand.
 *
 *   node tests/e2e/check-overview.ts <explorer.html> [rubric.json] [--out <directory>] [--lang ja|en]
 *
 * It reads the file and writes the pictures; it sends nothing anywhere.
 */
import { mkdir, writeFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from 'playwright';
import { checkLayout, grade, loadRubric, screenshotOverview, textOfOverview } from './overview.ts';

const args = process.argv.slice(2);
const option = (name: string, otherwise: string): string => {
  const at = args.indexOf(name);
  const value = at >= 0 ? args.splice(at, 2)[1] : undefined;
  return value ?? otherwise;
};
const out = resolve(option('--out', 'overview-check'));
const language = option('--lang', 'ja');
const [page, rubricFile] = args;
if (page === undefined) {
  console.error(
    'usage: node tests/e2e/check-overview.ts <explorer.html> [rubric.json] [--out <directory>] [--lang ja|en]',
  );
  process.exit(2);
}
await mkdir(out, { recursive: true });
const browser = await chromium.launch();
try {
  const context = await browser.newContext({
    viewport: { width: 1360, height: 900 },
    locale: language === 'ja' ? 'ja-JP' : 'en-US',
  });
  const tab = await context.newPage();
  await tab.goto(`${pathToFileURL(resolve(page)).href}#/overview`);
  await tab.locator('[data-section]').first().waitFor();
  await screenshotOverview(tab, join(out, 'overview.png'));
  await tab.screenshot({ path: join(out, 'overview-full.png'), fullPage: true });
  const text = await textOfOverview(tab);
  await writeFile(join(out, 'overview.txt'), text);
  console.log(`Wrote ${join(out, 'overview.png')}, overview-full.png and overview.txt`);
  const rubric = rubricFile === undefined ? undefined : await loadRubric(rubricFile);
  const layout = await checkLayout(tab, rubric);
  await writeFile(join(out, 'layout.json'), JSON.stringify(layout, null, 2) + '\n');
  const mark = (pass: boolean): string => (pass ? 'pass' : 'FAIL');
  console.log(
    `${mark(layout.architecture.pass)}  how it is built starts ${String(layout.architecture.below)} px below the summary (a screen is ${String(layout.architecture.screen)})`,
  );
  console.log(
    `${mark(layout.upkeep.pass)}  terms of upkeep in the summary: ${layout.upkeep.found.join(', ') || 'none'}`,
  );
  console.log(
    `${mark(layout.userFacingOnly.pass)}  ${String(layout.userFacingOnly.shown)} cards among the features a user reaches; of them a user does not reach: ${layout.userFacingOnly.wrong.join(', ') || 'none'}`,
  );
  console.log(
    `${mark(layout.gaps.pass)}  what could not be explained, listed between the summary and how it is built: ${layout.gaps.inHead.join(', ') || 'none'}; said near the end: ${String(layout.gaps.later)}`,
  );
  console.log(
    `${mark(layout.service.pass)}  the first sentences of the summary: ${layout.service.opening || 'no generated summary'}`,
  );
  console.log(
    `${mark(layout.central.pass)}  central features missing among the features of users: ${layout.central.missing.join(', ') || 'none'}`,
  );
  console.log(
    `${mark(layout.parents.pass)}  parts that are mechanisms of a feature: ${layout.parents.shown.join(', ') || 'none'}; wrong: ${layout.parents.wrong.join(', ') || 'none'}; missing: ${layout.parents.missing.join(', ') || 'none'}`,
  );
  console.log(
    `${mark(layout.flows.pass)}  ${String(layout.flows.shown)} flows shown, ${String(layout.flows.cited)} with every step cited (${String(layout.flows.need)} needed)`,
  );
  console.log(
    `${mark(layout.serviceFlows.pass)}  the first flows: ${layout.serviceFlows.first.join(', ') || 'none'}; not of a feature of users: ${layout.serviceFlows.notOfUsers.join(', ') || 'none'}; procedures of operations shown: ${layout.serviceFlows.operations.join(', ') || 'none'}; steps with marks: ${String(layout.serviceFlows.marked.length)}`,
  );
  console.log(
    `${mark(layout.decisions.pass)}  decisions shown of why: ${layout.decisions.shown.join(', ') || 'none'}; rules of writing among them: ${layout.decisions.writing.join(', ') || 'none'}`,
  );
  console.log(
    `${mark(layout.language.pass)}  lines in English on a page in Japanese: ${String(layout.language.english.length)}${layout.language.english
      .slice(0, 5)
      .map((line) => `\n      ${line.slice(0, 120)}`)
      .join('')}`,
  );
  console.log(
    `${mark(layout.raw.pass)}  lines of configuration and calls of modules shown unfolded: ${String(layout.raw.shown)}`,
  );
  if (rubric !== undefined) {
    const graded = grade(text, rubric);
    await writeFile(join(out, 'grade.json'), JSON.stringify(graded, null, 2) + '\n');
    for (const item of graded.graded) {
      console.log(
        `${item.answered ? 'answered' : 'not answered'}  ${item.id}: ${String(item.held)} of ${String(item.need)} facts`,
      );
    }
    console.log(
      `${String(graded.answered)} of ${String(graded.questions)} questions, from the first ${String(graded.read)} of ${String(graded.characters)} characters`,
    );
  }
} finally {
  await browser.close();
}
