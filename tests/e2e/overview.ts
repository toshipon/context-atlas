import { readFile } from 'node:fs/promises';
import type { Page } from 'playwright';

/**
 * Whether someone new to a project can answer, from the Overview, what the service is, who
 * uses it, its main features and roughly how it is built (ADR 0029). A rubric written by hand
 * says the facts each answer needs; the page is read as a reader reads it, from the top, as far
 * as the budget of characters goes, and each question is answered when that text holds as many
 * of its facts as it needs.
 */
export interface Rubric {
  readonly budgetCharacters: number;
  /** Words of how a repository is built and kept: the summary of the service holds none. */
  readonly upkeepTerms?: readonly string[];
  /**
   * Documents of features that a user does not reach, by name: how one works inside, a rule
   * across features, a procedure, a technical document (ADR 0031). None is a card among the
   * features a user reaches.
   */
  readonly notUserFacing?: readonly string[];
  /**
   * Features that handle what the service is about (its accounts, its holdings), by name: each is
   * a card among the features of users (ADR 0033).
   */
  readonly centralFeatures?: readonly string[];
  /**
   * The name of the service and the words of what it is: the first or second sentence of the
   * generated summary holds the name and one of the words (ADR 0035).
   */
  readonly service?: { readonly name: string; readonly describes: readonly string[] };
  /** The feature each mechanism is part of, by name (ADR 0032); one not here has none. */
  readonly parents?: Readonly<Record<string, string>>;
  /** How many flows the Overview shows at least, each step of each citing its line (ADR 0037). */
  readonly flowsAtLeast?: number;
  /**
   * The flows of the service of the features a user reaches, as `<file> › <heading>`: the first
   * three flows shown are among them (ADR 0038).
   */
  readonly userFlows?: readonly string[];
  /** The procedures of operations, the same way: none is among the flows shown (ADR 0038). */
  readonly operationsFlows?: readonly string[];
  /**
   * Decisions about how the documents are written and kept, by name: none is among the decisions
   * the Overview shows of why (ADR 0037).
   */
  readonly writingRules?: readonly string[];
  /**
   * Parts the documents draw among their clients that people do not use (services outside,
   * containers of storage, a service of the server): none is a user of the drawing (ADR 0043).
   */
  readonly notUsers?: readonly string[];
  /**
   * Host names and addresses the documents give: the Overview's section of how the system is
   * built says none of them; the page of the architecture keeps them (ADR 0043).
   */
  readonly overviewDetails?: readonly string[];
  /** Parts the documents draw inside the system: none is among the systems outside (ADR 0044). */
  readonly notOutside?: readonly string[];
  /** A job the documents draw among the data: it is an app (ADR 0044). */
  readonly notData?: readonly string[];
  /**
   * Stores of a system outside the documents draw among the data: never inside the boundary of the
   * system, nor among what the apps use (ADR 0046).
   */
  readonly notInside?: readonly string[];
  readonly questions: readonly {
    readonly id: string;
    readonly question: string;
    readonly need: number;
    readonly facts: readonly (readonly string[])[];
  }[];
}

export interface Graded {
  readonly id: string;
  readonly need: number;
  readonly held: number;
  readonly answered: boolean;
}

export interface Grade {
  /** Questions answered, of how many. */
  readonly answered: number;
  readonly questions: number;
  readonly graded: readonly Graded[];
  /** Characters of the page read, and of the page. */
  readonly read: number;
  readonly characters: number;
}

export async function loadRubric(file: string): Promise<Rubric> {
  return JSON.parse(await readFile(file, 'utf8')) as Rubric;
}

const normal = (text: string): string => text.normalize('NFKC').toLowerCase();

/** The text of the page as a reader meets it, from the top. */
export async function textOfOverview(page: Page): Promise<string> {
  return page.locator('main').innerText();
}

export function grade(text: string, rubric: Rubric): Grade {
  const read = normal(text.slice(0, rubric.budgetCharacters));
  const graded = rubric.questions.map((question) => {
    const held = question.facts.filter((terms) =>
      terms.some((term) => read.includes(normal(term))),
    ).length;
    return { id: question.id, need: question.need, held, answered: held >= question.need };
  });
  return {
    answered: graded.filter((item) => item.answered).length,
    questions: graded.length,
    graded,
    read: Math.min(text.length, rubric.budgetCharacters),
    characters: text.length,
  };
}

/** A picture of the top of the Overview, as far as a reader reads in the budget. */
export async function screenshotOverview(page: Page, file: string): Promise<void> {
  await page.screenshot({ path: file, fullPage: false });
}

/** What the layout of the Overview is checked for (ADR 0030), each with what it measured. */
export interface Layout {
  /**
   * Roughly how it is built starts within one screen below the summary: how far below, in
   * pixels, and the height of the screen.
   */
  readonly architecture: {
    readonly below: number;
    readonly screen: number;
    readonly pass: boolean;
  };
  /** The terms of upkeep the summary of the service holds: what a model wrote and the READMEs. */
  readonly upkeep: { readonly found: readonly string[]; readonly pass: boolean };
  /**
   * The cards among the features a user reaches (not folded), and those of them the rubric
   * says a user does not reach.
   */
  readonly userFacingOnly: {
    readonly shown: number;
    readonly wrong: readonly string[];
    readonly pass: boolean;
  };
  /**
   * The first two sentences of the generated summary, and whether one names the service and says
   * what it is; with no generated summary, it fails.
   */
  readonly service: { readonly opening: string; readonly pass: boolean };
  /**
   * What could not be explained listed between the summary and how it is built (ADR 0036): only
   * the summary or the architecture may be; the rest is one line near the end, counted here.
   */
  readonly gaps: {
    readonly inHead: readonly string[];
    readonly later: number;
    readonly pass: boolean;
  };
  /** The features the rubric calls central that are not cards among the features of users. */
  readonly central: { readonly missing: readonly string[]; readonly pass: boolean };
  /**
   * The mechanisms shown as parts of a feature's card, as `mechanism → feature`, and those the
   * rubric does not say (wrong) or says and the page does not show (missing).
   */
  readonly parents: {
    readonly shown: readonly string[];
    readonly wrong: readonly string[];
    readonly missing: readonly string[];
    readonly pass: boolean;
  };
  /** The flows shown, those every step of which cites its line, and how many are needed. */
  readonly flows: {
    readonly shown: number;
    readonly cited: number;
    readonly need: number;
    readonly pass: boolean;
  };
  /**
   * The first three flows of the service shown, and whether each is a flow of a feature a user
   * reaches; the procedures of operations among the flows shown; the steps that show a mark of
   * Markdown or a tag of HTML (ADR 0038).
   */
  readonly serviceFlows: {
    readonly first: readonly string[];
    readonly notOfUsers: readonly string[];
    readonly operations: readonly string[];
    readonly marked: readonly string[];
    readonly pass: boolean;
  };
  /** The decisions shown of why, and those of them that are rules of writing the documents. */
  readonly decisions: {
    readonly shown: readonly string[];
    readonly writing: readonly string[];
    readonly pass: boolean;
  };
  /**
   * Lines of the page as drawn, outside code and citations, that run four or more words of
   * Latin letters in a row (a list of names by commas is not one): English, on a page in
   * Japanese. Checked when the page is in Japanese.
   */
  readonly language: { readonly english: readonly string[]; readonly pass: boolean };
  /** Lines of configuration and calls of modules drawn without opening anything. */
  readonly raw: { readonly shown: number; readonly pass: boolean };
}

/** Words of upkeep when a rubric says none: how documents are rendered and where they go. */
export const UPKEEP_TERMS = [
  'make all',
  'make render',
  'make lint',
  'make pdf',
  'pandoc',
  'SharePoint',
];

/** Checks the layout of the Overview a page shows, as a browser draws it. */
export async function checkLayout(page: Page, rubric?: Rubric): Promise<Layout> {
  const upkeepTerms = rubric?.upkeepTerms ?? UPKEEP_TERMS;
  const notUserFacing = rubric?.notUserFacing ?? [];
  const screen = page.viewportSize()?.height ?? 0;
  const box = async (selector: string): Promise<{ top: number; bottom: number } | undefined> => {
    const found = page.locator(selector).first();
    if ((await found.count()) === 0) return undefined;
    const drawn = await found.boundingBox();
    return drawn ? { top: drawn.y, bottom: drawn.y + drawn.height } : undefined;
  };
  const summary = await box('[data-section="generated-summary"]');
  const architecture =
    (await box('[data-section="architecture-brief"]')) ??
    (await box('[data-section="architecture"]'));
  const below =
    summary && architecture
      ? Math.max(0, architecture.top - summary.bottom)
      : Number.POSITIVE_INFINITY;
  let summaryText = '';
  for (const selector of ['[data-section="generated-summary"]', '[data-section="purpose"]']) {
    const section = page.locator(selector);
    if ((await section.count()) > 0) summaryText += `${await section.first().innerText()}\n`;
  }
  const found = upkeepTerms.filter((term) => normal(summaryText).includes(normal(term)));
  const shown = await page.evaluate(() =>
    [...document.querySelectorAll('[data-section="feature-map"] .feature-card')]
      .filter(
        (card) =>
          card.closest('[data-not-user-facing]') === null &&
          card.closest('[data-operators]') === null,
      )
      .map((card) => card.querySelector('h4 > a')?.textContent.trim() ?? ''),
  );
  const wrong = shown.filter((name) => notUserFacing.includes(name));
  const gapsInHead = await page.evaluate(() =>
    [
      ...document.querySelectorAll(
        '[data-section="generated-summary"] [data-gap], [data-section="purpose"] [data-gap], [data-section="architecture-brief"] [data-gap]',
      ),
    ]
      .map((item) => item.getAttribute('data-gap') ?? '')
      .filter((gap) => !gap.startsWith('project:') && !gap.startsWith('architecture:')),
  );
  const summaryLine = page.locator('[data-gaps-summary]');
  const later =
    (await summaryLine.count()) > 0
      ? Number(await summaryLine.first().getAttribute('data-gaps-summary'))
      : 0;
  const opening = (
    await page
      .locator('[data-section="generated-summary"] .sentence .sentence__text')
      .allInnerTexts()
  )
    .slice(0, 2)
    .join(' ');
  const service = rubric?.service;
  const named = (words: readonly string[]): boolean =>
    words.some((word) => normal(opening).includes(normal(word)));
  const attached = await page.evaluate(() =>
    [...document.querySelectorAll('[data-section="feature-map"] .feature-card')].flatMap((card) => {
      const feature = card.querySelector('h4 > a')?.textContent.trim() ?? '';
      return [...card.querySelectorAll('[data-part-kind="mechanism"] a')].map(
        (part) => `${part.textContent.trim()} → ${feature}`,
      );
    }),
  );
  const flows = await page.evaluate(() => {
    const shown = [
      ...document.querySelectorAll('[data-section="flows"] [data-flow-list="service"] [data-flow]'),
    ];
    return {
      shown: shown.length,
      cited: shown.filter((flow) => {
        const steps = [...flow.querySelectorAll('[data-step]')];
        return steps.length > 0 && steps.every((step) => step.querySelector('[data-citation]'));
      }).length,
    };
  });
  const decisionsShown = await page.evaluate(() =>
    [...document.querySelectorAll('[data-section="why"] [data-why-decision] .ref')].map((ref) =>
      ref.textContent.trim(),
    ),
  );
  const writing = decisionsShown.filter((name) => (rubric?.writingRules ?? []).includes(name));
  const japanese = (await page.evaluate(() => document.documentElement.lang)) === 'ja';
  const english = japanese
    ? await page.evaluate(() => {
        const main = document.querySelector('main');
        if (!main) return [];
        const lines = new Map<Element, string>();
        const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
        for (let node = walker.nextNode(); node; node = walker.nextNode()) {
          const parent = node.parentElement;
          if (!parent || parent.closest('code, pre, .locator, .type, [data-citation]')) continue;
          if (!parent.checkVisibility()) continue;
          const block = parent.closest('li, p, dd, dt, h1, h2, h3, h4, td, th, summary') ?? parent;
          lines.set(block, (lines.get(block) ?? '') + (node.textContent ?? ''));
        }
        // Four words in a row; a list of names a source gives, by commas, is not a sentence.
        return [...lines.values()].filter((line) => /[A-Za-z]+(?: +[A-Za-z]+){3,}/.test(line));
      })
    : [];
  const raw = await page.evaluate(
    () =>
      [...document.querySelectorAll('main .statement')].filter((statement) => {
        const type = statement.querySelector(':scope > .statement__body > .type')?.textContent;
        return (type === 'configuration' || type === 'component') && statement.checkVisibility();
      }).length,
  );
  const serviceShown = await page.evaluate(() => {
    const shown = [
      ...document.querySelectorAll('[data-section="flows"] [data-flow-list="service"] [data-flow]'),
    ];
    return {
      keys: shown.map(
        (flow) =>
          `${flow.getAttribute('data-flow-document') ?? ''} › ${flow.getAttribute('data-flow-name') ?? ''}`,
      ),
      steps: shown.flatMap((flow) =>
        [...flow.querySelectorAll('.flow-step__box')].map((box) => box.textContent),
      ),
    };
  });
  const first = serviceShown.keys.slice(0, 3);
  const notOfUsers = first.filter((key) => !(rubric?.userFlows ?? []).includes(key));
  const operationsShown = serviceShown.keys.filter((key) =>
    (rubric?.operationsFlows ?? []).includes(key),
  );
  const marked = serviceShown.steps.filter((step) => /\*\*|<br|__/i.test(step));
  const need = rubric?.flowsAtLeast ?? 3;
  const truth = Object.entries(rubric?.parents ?? {}).map(
    ([part, feature]) => `${part} → ${feature}`,
  );
  return {
    architecture: { below, screen, pass: below <= screen },
    upkeep: { found, pass: found.length === 0 },
    userFacingOnly: { shown: shown.length, wrong, pass: wrong.length === 0 },
    gaps: { inHead: gapsInHead, later, pass: gapsInHead.length === 0 },
    service: {
      opening,
      pass:
        opening !== '' &&
        (service === undefined || (named([service.name]) && named(service.describes))),
    },
    central: {
      missing: (rubric?.centralFeatures ?? []).filter((name) => !shown.includes(name)),
      pass: (rubric?.centralFeatures ?? []).every((name) => shown.includes(name)),
    },
    flows: { ...flows, need, pass: flows.cited >= need },
    serviceFlows: {
      first,
      notOfUsers,
      operations: operationsShown,
      marked,
      pass:
        first.length >= 3 &&
        notOfUsers.length === 0 &&
        operationsShown.length === 0 &&
        marked.length === 0,
    },
    decisions: { shown: decisionsShown, writing, pass: writing.length === 0 },
    language: { english, pass: english.length === 0 },
    raw: { shown: raw, pass: raw === 0 },
    parents: {
      shown: attached,
      wrong: rubric?.parents === undefined ? [] : attached.filter((pair) => !truth.includes(pair)),
      missing: truth.filter((pair) => !attached.includes(pair)),
      pass:
        rubric?.parents === undefined ||
        (attached.every((pair) => truth.includes(pair)) &&
          truth.every((pair) => attached.includes(pair))),
    },
  };
}
