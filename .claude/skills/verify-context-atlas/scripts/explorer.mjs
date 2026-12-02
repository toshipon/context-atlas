#!/usr/bin/env node
// Drives the explorer in Chromium (Playwright, from the repository's devDependencies) as a
// reader would, and writes screenshots and a JSON report of every step to the evidence dir.
// Each step passes or fails on what the page shows; a failing step is reported, not skipped.
//
//   node scripts/explorer.mjs file   <project-dir> <name> [entity-id] [question]
//   node scripts/explorer.mjs served <url>         <name> [question]
//   node scripts/explorer.mjs shots  <project-dir> <name> [route ...]   e.g. '?lang=ja#/wiki/architecture'
//
// `file` opens <project>/.atlas/explorer.html from disk (run `atlas explore` first) and walks:
// Overview -> the structure toward a property -> search -> Deep Dive -> Context Bridge ->
// Learning (one question answered). `served` opens the page of `atlas serve` and asks one
// question in the chat panel. Run it from anywhere inside the repository.
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from 'playwright';

const [mode, target, name, ...rest] = process.argv.slice(2);
if (!mode || !target || !name) {
  console.error(
    'usage: explorer.mjs file <project-dir> <name> [entity-id] [question] | served <url> <name> [question]',
  );
  process.exit(2);
}
const env = Object.fromEntries(
  readFileSync(
    join(
      process.env.VERIFY_RUN ??
        readFileSync(
          join(process.env.TMPDIR ?? '/tmp', 'verify-context-atlas.current'),
          'utf8',
        ).trim(),
      'env',
    ),
    'utf8',
  )
    .split('\n')
    .filter((line) => line.includes('='))
    .map((line) => [
      line.slice(0, line.indexOf('=')),
      line.slice(line.indexOf('=') + 1).replace(/^'|'$/g, ''),
    ]),
);
const out = env.VERIFY_EVIDENCE;
mkdirSync(out, { recursive: true });
const report = { mode, target, name, steps: [], requests: [], consoleErrors: [] };
const shot = (page, step) =>
  page.screenshot({ path: join(out, `${name}-${step}.png`), fullPage: true });

async function step(title, fn) {
  const entry = { step: title, ok: false };
  report.steps.push(entry);
  try {
    Object.assign(entry, (await fn()) ?? {});
    entry.ok = entry.fail === undefined;
  } catch (error) {
    entry.fail = String(error?.message ?? error).split('\n')[0];
  }
  console.log(`${entry.ok ? 'PASS' : 'FAIL'}  ${title}${entry.fail ? `: ${entry.fail}` : ''}`);
}

const browser = await chromium.launch();
const context = await browser.newContext({
  viewport: { width: 1440, height: 900 },
  locale: 'en-US',
});
await context.grantPermissions(['clipboard-read', 'clipboard-write']);
const page = await context.newPage();
page.on('request', (request) =>
  report.requests.push(
    `${request.method()} ${request.url().replace(/^file:\/\/.*\/\.atlas\//, 'file://<project>/.atlas/')}`,
  ),
);
page.on(
  'console',
  (message) => message.type() === 'error' && report.consoleErrors.push(message.text()),
);
page.on('pageerror', (error) => report.consoleErrors.push(error.message));
page.on('dialog', (dialog) => void dialog.dismiss());

try {
  if (mode === 'file') {
    const [
      entity = 'config:infra/aws_db_instance.orders/backup_retention_period',
      question = 'Why is this value what it is, and what changes if it changes?',
    ] = rest;
    const url = pathToFileURL(join(target, '.atlas/explorer.html')).href;
    await step('Overview opens from disk', async () => {
      await page.goto(`${url}#/overview`);
      await page.locator('main h1').first().waitFor();
      await shot(page, 'overview');
      const statements = await page.locator('[data-record]').count();
      const unbacked = await page
        .locator('[data-record]')
        .evaluateAll(
          (all) =>
            all.filter(
              (s) =>
                !s.getAttribute('data-status') ||
                !s.querySelector('[data-locator], [data-no-evidence]'),
            ).length,
        );
      const sections = await page
        .locator('main [data-section]')
        .evaluateAll((all) => [...new Set(all.map((s) => s.getAttribute('data-section')))]);
      return {
        title: await page.title(),
        statements,
        unbacked,
        sections,
        ...(unbacked ? { fail: `${unbacked} statements without status or locator` } : {}),
      };
    });
    await step('Wiki / Overview text names the system (what a newcomer reads first)', async () => {
      const text = (await page.locator('main').innerText()).slice(0, 1500);
      writeFileSync(join(out, `${name}-overview.txt`), await page.locator('main').innerText());
      return { firstChars: text.slice(0, 400) };
    });
    await step(
      `Reach ${entity} by following links from the Overview (M3: at most 4 interactions)`,
      async () => {
        await page.goto(`${url}#/overview`);
        await page.locator('main h1').first().waitFor();
        const path = [];
        for (let interactions = 0; interactions < 4; interactions += 1) {
          const here = await page
            .locator('[data-section="entity"]')
            .getAttribute('data-entity')
            .catch(() => null);
          if (here === entity) return { interactions, path };
          // Follow the link to the entity itself if shown, else the first link toward it by id prefix.
          const direct = page.locator(`main a[data-ref="${entity}"]`).first();
          const candidates = [
            'resource:infra/aws_db_instance.orders',
            'component:orders-db',
            'project:orders',
          ];
          let link = (await direct.count()) ? direct : null;
          for (const id of candidates) {
            if (link) break;
            const found = page.locator(`main a[data-ref="${id}"]`).first();
            if ((await found.count()) && !path.includes(id)) link = found;
          }
          if (!link)
            return {
              interactions,
              path,
              fail: `no link toward ${entity} on ${await page.title()}`,
            };
          const ref = await link.getAttribute('data-ref');
          path.push(ref);
          await link.click();
          await page
            .locator(`[data-section="entity"][data-entity="${ref}"]`)
            .waitFor({ timeout: 5000 });
        }
        const here = await page
          .locator('[data-section="entity"]')
          .getAttribute('data-entity')
          .catch(() => null);
        return here === entity
          ? { interactions: 4, path }
          : { interactions: 4, path, fail: 'not reached in 4' };
      },
    );
    await step('Search finds it', async () => {
      await page.goto(`${url}#/overview`);
      await page.locator('form[data-action="search"] input[name="q"]').fill('backup retention');
      await page.locator('form[data-action="search"] button').click();
      await page.locator('[data-section="search"]').waitFor();
      const hits = await page
        .locator('[data-section="search"] [data-hit]')
        .evaluateAll((all) => all.map((h) => h.getAttribute('data-hit')));
      await shot(page, 'search');
      return { hits, ...(hits.includes(entity) ? {} : { fail: 'entity not among hits' }) };
    });
    await step('Deep Dive of the property: status, evidence, connections, gaps', async () => {
      await page.goto(`${url}#/entity/${encodeURIComponent(entity)}`);
      await page.locator(`[data-section="entity"][data-entity="${entity}"]`).waitFor();
      await shot(page, 'deep-dive');
      const section = (s) => page.locator(`[data-section="${s}"]`);
      const refs = await page
        .locator('[data-section="deep-dive"] a[data-ref], [data-section="connections"] a[data-ref]')
        .evaluateAll((all) => [...new Set(all.map((a) => a.getAttribute('data-ref')))]);
      return {
        heading: await page.locator('[data-section="entity"] h1').innerText(),
        badge: await page.locator('[data-section="entity"] [data-badge]').first().innerText(),
        locator: await page.locator('[data-section="entity"] [data-locator]').first().innerText(),
        disputed: await section('claims').locator('[data-standing="disputed"]').count(),
        gaps: await section('deep-dive').locator('[data-gap]').count(),
        linkedRecords: refs,
        reachesADecision: refs.some((r) => r.startsWith('decision:')),
        reachesARequirement: refs.some((r) => r.startsWith('requirement:')),
        // The specification's Deep Dive: the property with its related requirements and decisions.
        ...(refs.some((r) => r.startsWith('decision:'))
          ? {}
          : { fail: 'the Deep Dive names no decision' }),
      };
    });
    await step('Context Bridge builds a prompt and copies it', async () => {
      const bridge = page.locator('[data-section="bridge"]');
      await bridge.locator('textarea[name="question"]').fill(question);
      await bridge.locator('button[type="submit"]').click();
      const prompt = await bridge.locator('[data-region="prompt-text"]').inputValue();
      writeFileSync(join(out, `${name}-context-bridge-prompt.txt`), prompt);
      await bridge.locator('[data-action="copy-prompt"]').click();
      const copied = await page.evaluate(() => navigator.clipboard.readText());
      await bridge.screenshot({ path: join(out, `${name}-context-bridge.png`) });
      const lines = prompt.split('\n');
      return {
        chars: prompt.length,
        hasQuestion: prompt.includes(question),
        fenced:
          lines.filter((l) => l === '<<<ATLAS-DATA').length === 1 &&
          lines.filter((l) => l === 'ATLAS-DATA>>>').length === 1,
        hasRetrievalCommand: prompt.includes('atlas context'),
        copiedEqualsPrompt: copied === prompt,
        ...(copied === prompt ? {} : { fail: 'clipboard differs' }),
      };
    });
    await step(
      'Learning: open the mode, answer one question, see the records it rests on',
      async () => {
        await page.goto(`${url}#/overview`);
        await page.locator('nav[aria-label="Modes"] [data-mode="learn"]').click();
        await page.locator('[data-section="learning"]').waitFor();
        await shot(page, 'learning');
        await page.locator('[data-section="learning"] a[data-ask]').first().click();
        const q = page.locator('[data-section="question"]');
        await q.waitFor();
        const before = await q.locator('[data-record], [data-locator]').count();
        const prompt = await q.locator('.question__prompt').innerText();
        const form = page.locator('form[data-action="answer"]');
        await form.locator('input[name="option"]').first().check();
        await form.locator('input[name="confidence"]').first().check();
        await form.locator('button[type="submit"]').click();
        await form.locator('[data-feedback]').waitFor();
        await shot(page, 'quiz-answered');
        const feedback = page.locator('[data-feedback]');
        const after = await feedback.locator('[data-record]').evaluateAll((all) =>
          all.map((r) => ({
            record: r.getAttribute('data-record'),
            status: r.getAttribute('data-status'),
            located: !!r.querySelector('[data-locator], [data-no-evidence]'),
          })),
        );
        return {
          question: prompt,
          recordsShownBeforeAnswer: before,
          verdict: await feedback.getAttribute('data-feedback'),
          restsOn: after,
          ...(before ? { fail: 'records shown before the answer' } : {}),
        };
      },
    );
    await step('The page asked the network for nothing', async () => {
      const outside = report.requests.filter((r) => !r.includes('file://'));
      return {
        distinct: [...new Set(report.requests)],
        ...(outside.length ? { fail: `requests: ${outside.join(', ')}` } : {}),
      };
    });
  } else if (mode === 'served') {
    const [question = 'How long are database backups kept, and why?'] = rest;
    await step('atlas serve page opens with the chat panel', async () => {
      await page.goto(target);
      await page.locator('main h1').first().waitFor();
      await page.locator('aside[data-chat="served"]').waitFor();
      await shot(page, 'served');
      return { title: await page.title() };
    });
    await step(`Ask: ${question}`, async () => {
      const panel = page.locator('aside[data-chat="served"]');
      // The server keeps earlier threads and the panel reopens the last one: start a new one.
      const fresh = panel.locator('[data-action="chat-new"]');
      if ((await fresh.count()) && (await panel.locator('[data-turn]').count()))
        await fresh.first().click();
      const started = Date.now();
      await panel.locator('textarea').fill(question);
      await panel.locator('button[type="submit"]').click();
      const turn = panel.locator('[data-turn="1"]');
      await turn.locator('[data-found]').first().waitFor({ timeout: 240_000 });
      // Wait until the answer stops growing.
      let last = '';
      for (let i = 0; i < 600; i += 1) {
        const now = await turn.innerText();
        if (now === last && !(await panel.locator('[data-waiting]').count())) break;
        last = now;
        await page.waitForTimeout(500);
      }
      await shot(page, 'chat-answer');
      const text = await turn.innerText();
      writeFileSync(join(out, `${name}-chat-answer.txt`), text);
      return {
        seconds: (Date.now() - started) / 1000,
        found: await turn.locator('[data-found]').first().getAttribute('data-found'),
        inferenceBadges: await turn.locator('[data-badge="inference"]').count(),
        marks: await turn.locator('.chat__mark').count(),
        partial: await turn.locator('[data-partial]').count(),
        sources: (await turn.locator('.chat__sources').allInnerTexts()).join(' | ').slice(0, 500),
        answer: text.slice(0, 1200),
      };
    });
    await step('The page asked nothing but its own server', async () => {
      const origin = new URL(target).origin;
      const outside = report.requests.filter((r) => !r.split(' ')[1].startsWith(origin));
      return {
        distinct: [...new Set(report.requests)],
        ...(outside.length ? { fail: outside.join(', ') } : {}),
      };
    });
  } else if (mode === 'shots') {
    // Full-page screenshots of the routes given, e.g. '#/overview' '?lang=ja#/wiki/architecture'.
    const url = pathToFileURL(join(target, '.atlas/explorer.html')).href;
    for (const route of rest.length ? rest : ['#/overview']) {
      await step(`screenshot ${route}`, async () => {
        await page.goto(
          `${url}${route.startsWith('?') || route.startsWith('#') ? route : `#${route}`}`,
        );
        await page.locator('main h1').first().waitFor();
        const file = route.replace(/[^A-Za-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'page';
        await shot(page, file);
        return {
          title: await page.title(),
          h1: await page.locator('main h1').first().innerText(),
          svgs: await page.locator('main svg').count(),
        };
      });
    }
  } else {
    throw new Error(`unknown mode ${mode}`);
  }
} finally {
  await browser.close();
  writeFileSync(join(out, `${name}-report.json`), JSON.stringify(report, null, 2));
  const failed = report.steps.filter((s) => !s.ok).length;
  console.log(
    `${report.steps.length - failed} of ${report.steps.length} steps passed; report ${join(out, `${name}-report.json`)}`,
  );
  process.exitCode = failed ? 1 : 0;
}
