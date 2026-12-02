import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium, type Browser, type BrowserContext, type Page } from 'playwright';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import {
  EMPTY_PROGRESS,
  recordAnswer,
  type ExplorerData,
  type Progress,
} from '@context-atlas/explorer';
import { writeAwsExplorer, writeLearningExplorer, type WrittenExplorer } from './aws-explorer.ts';

/**
 * How the explorer looks, on the synthetic AWS fixture: every screen in the light and the dark
 * scheme, at a wide and at a narrow width. The pictures are written for a person to look at
 * (`docs/design.md` says where the kept ones are and how to write them again). They are not
 * compared pixel by pixel: text is drawn differently on every machine.
 *
 * What can be measured is: the contrast of every piece of text as it is drawn, that nothing
 * scrolls sideways, that the keyboard reaches everything and shows where it is, that a status
 * is told by more than its colour, and that nothing moves for a reader who asked for that.
 */
const REPOSITORY = fileURLToPath(new URL('../../', import.meta.url));
const SCREENSHOTS =
  process.env['ATLAS_VISUAL_SCREENSHOTS'] ?? join(REPOSITORY, 'tests/e2e/artifacts/visual');
const BACKUP_RETENTION = 'config:infra/aws_db_instance.orders/backup_retention_period';
const ENTITY = `#/entity/${encodeURIComponent(BACKUP_RETENTION)}`;

const SCHEMES = ['light', 'dark'] as const;
/**
 * The languages of the explorer, as the browser asks for them. The pictures in English keep
 * the names they had; those in Japanese end in `-ja`.
 */
const LANGUAGES = [
  {
    name: 'English',
    locale: 'en-US',
    suffix: '',
    words: ['confirmed fact', 'confirmed decision', 'proposal', 'inference', 'conflict', 'unknown'],
  },
  {
    name: 'Japanese',
    locale: 'ja-JP',
    suffix: '-ja',
    words: ['確定した事実', '確定した決定', '提案', '推測', '矛盾', '不明'],
  },
] as const;
const WIDTHS = [
  { name: 'wide', viewport: { width: 1360, height: 900 } },
  { name: 'narrow', viewport: { width: 390, height: 844 } },
] as const;

interface Screen {
  readonly name: string;
  readonly hash: string;
  /** The section the picture starts at. The top of the page when absent. */
  readonly section?: string;
  readonly prepare?: (page: Page) => Promise<void>;
  /** Drawn from the explorer of the Azure fixture, which holds questions enough (ADR 0086). */
  readonly learning?: true;
  /** Fewest pieces of text the screen draws, so that a check of them is not a check of nothing. 100 when absent. */
  readonly texts?: number;
}

const DAY = 24 * 60 * 60 * 1000;

/**
 * Gives the page a learner who has been at it for a few days: some questions mastered, one
 * answered wrong with confidence, one right by a guess. What a page of Learning shows then does
 * not depend on the screens drawn before it.
 */
async function withALearner(page: Page): Promise<void> {
  const text = await page.locator('#atlas-data').textContent();
  const { learning } = JSON.parse(text ?? '') as ExplorerData;
  if (!learning) throw new Error('the page holds no questions');
  const now = Date.now();
  let progress: Progress = EMPTY_PROGRESS;
  const answer = (index: number, right: boolean, confidence: string, ago: number): void => {
    const question = learning.questions[index];
    if (!question) return;
    const wrong = question.options.find((option) => option.id !== question.answer)?.id ?? '';
    const outcome = recordAnswer(progress, question, {
      option: right ? question.answer : wrong,
      confidence,
      at: new Date(now - ago).toISOString(),
    });
    if (outcome.ok) progress = outcome.progress;
  };
  // Every third question, right on three days running: mastered, and not due yet.
  learning.questions.forEach((_question, index) => {
    if (index % 3 === 0) for (const days of [3, 2, 1]) answer(index, true, 'high', days * DAY);
  });
  answer(1, false, 'high', 60_000);
  answer(2, true, 'low', 60_000);
  await page.evaluate(
    ([key, value]) => {
      localStorage.clear();
      localStorage.setItem(key ?? '', value ?? '');
    },
    [`context-atlas:learning:${learning.storeId}`, JSON.stringify(progress)],
  );
  await page.reload();
  await page.locator('main').waitFor();
}

/** Opens the first question that is new to the learner. */
async function askANewQuestion(page: Page): Promise<void> {
  await withALearner(page);
  await page.locator('a[data-ask-level="impact"]').click();
  await page.locator('[data-section="question"] form').waitFor();
}

const SCREENS: readonly Screen[] = [
  { name: 'overview', hash: '#/overview' },
  { name: 'structure-diagram', hash: '#/overview', section: 'diagram' },
  { name: 'entity', hash: ENTITY },
  { name: 'deep-dive', hash: ENTITY, section: 'deep-dive' },
  { name: 'search', hash: '#/search/backup%20retention' },
  {
    name: 'context-bridge',
    hash: ENTITY,
    section: 'bridge',
    prepare: async (page) => {
      const bridge = page.locator('[data-section="bridge"]');
      await bridge.locator('textarea[name="question"]').fill('Why 14 days?');
      await bridge.locator('button[type="submit"]').click();
      await bridge.locator('[data-region="prompt-text"]').waitFor();
    },
  },
  { name: 'learning', hash: '#/learn', prepare: withALearner, learning: true },
  // One question is a short page: the bar, the question with its options, the foot.
  {
    name: 'learning-question',
    hash: '#/learn',
    prepare: askANewQuestion,
    texts: 40,
    learning: true,
  },
  {
    name: 'learning-answer',
    hash: '#/learn',
    learning: true,
    texts: 50,
    prepare: async (page) => {
      await askANewQuestion(page);
      const form = page.locator('form[data-action="answer"]');
      await form.locator('input[name="option"]').first().check();
      await form.locator('button[type="submit"]').click();
      await form.locator('[data-feedback]').evaluate((feedback) => {
        feedback.scrollIntoView({ block: 'center', behavior: 'instant' });
      });
    },
  },
];

let browser: Browser;
let written: WrittenExplorer;
let learning: WrittenExplorer;

beforeAll(async () => {
  written = await writeAwsExplorer();
  learning = await writeLearningExplorer();
  await mkdir(SCREENSHOTS, { recursive: true });
  browser = await chromium.launch();
});

afterAll(async () => {
  await browser.close();
  await written.remove();
  await learning.remove();
});

const problems: string[] = [];

/** A page that notes what the browser complains about: an error, or a refusal by the policy. */
async function newPage(context: BrowserContext): Promise<Page> {
  const page = await context.newPage();
  page.on('console', (message) => {
    if (message.type() === 'error') problems.push(message.text());
  });
  page.on('pageerror', (error) => problems.push(error.message));
  return page;
}

interface Drawn {
  readonly checked: number;
  /** Text drawn with less contrast than WCAG 2.2 AA asks for. */
  readonly low: readonly string[];
  /** How far the page is wider than the window. */
  readonly overflow: number;
}

/**
 * Every piece of text on the page as the browser draws it: its colour against the ground
 * behind it. 4.5:1, or 3:1 for large text (WCAG 1.4.3). Runs in the page.
 */
function measure(): Drawn {
  const parse = (colour: string): [number, number, number, number] | undefined => {
    const parts = /^rgba?\(([^)]+)\)$/
      .exec(colour)?.[1]
      ?.split(/[\s,/]+/)
      .map(Number);
    if (!parts || parts.length < 3) return undefined;
    return [parts[0] ?? 0, parts[1] ?? 0, parts[2] ?? 0, parts[3] ?? 1];
  };
  const luminance = ([red, green, blue]: readonly number[]): number => {
    const linear = (value = 0): number => {
      const channel = value / 255;
      return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * linear(red) + 0.7152 * linear(green) + 0.0722 * linear(blue);
  };
  /** The first ground behind an element that is not see-through. */
  const groundOf = (element: Element | null): [number, number, number, number] | undefined => {
    for (let at = element; at; at = at.parentElement) {
      // The box of an entity in a diagram is the ground of the text drawn on it.
      const box = at.matches('a[data-node]') ? at.querySelector('.node') : null;
      const colour = parse(box ? getComputedStyle(box).fill : getComputedStyle(at).backgroundColor);
      if (colour && colour[3] === 1) return colour;
      if (colour && colour[3] > 0) return undefined;
    }
    return undefined;
  };
  const low: string[] = [];
  let checked = 0;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const element = node.parentElement;
    const text = (node.textContent ?? '').trim();
    if (!element || text === '' || element.closest('script, title')) continue;
    if (element.getClientRects().length === 0) continue;
    const style = getComputedStyle(element);
    if (style.visibility !== 'visible') continue;
    const inDrawing = element instanceof SVGElement;
    const ink = parse(inDrawing ? style.fill : style.color);
    const ground = groundOf(element);
    const where = `${element.tagName.toLowerCase()}.${element.getAttribute('class') ?? ''} "${text.slice(0, 30)}"`;
    checked += 1;
    if (!ink || !ground || ink[3] !== 1) {
      low.push(`${where}: no plain colour (${style.color} on unknown ground)`);
      continue;
    }
    const [high, dim] = [luminance(ink), luminance(ground)].sort((a, b) => b - a);
    const ratio = ((high ?? 0) + 0.05) / ((dim ?? 0) + 0.05);
    const size = parseFloat(style.fontSize);
    const large = size >= 24 || (size >= 18.66 && Number(style.fontWeight) >= 700);
    if (ratio < (large ? 3 : 4.5)) low.push(`${where}: ${ratio.toFixed(2)}`);
  }
  return {
    checked,
    low,
    overflow: document.documentElement.scrollWidth - document.documentElement.clientWidth,
  };
}

async function show(page: Page, screen: Screen): Promise<void> {
  // A page of its own for each screen: an address that differs only after `#` would not load.
  await page.goto('about:blank');
  await page.goto(`${(screen.learning ? learning : written).url}${screen.hash}`);
  await page.locator('main').waitFor();
  await screen.prepare?.(page);
  if (screen.section !== undefined) {
    await page
      .locator(`[data-section="${screen.section}"]`)
      .first()
      .evaluate((section) => {
        section.scrollIntoView({ block: 'start', behavior: 'instant' });
      });
  }
}

describe.each(LANGUAGES)('the explorer in $name', ({ locale, suffix, words }) => {
  describe.each(SCHEMES)('in the %s scheme', (scheme) => {
    describe.each(WIDTHS)('at the $name width', ({ name, viewport }) => {
      let context: BrowserContext;
      let page: Page;

      beforeAll(async () => {
        context = await browser.newContext({ viewport, colorScheme: scheme, locale });
        page = await newPage(context);
      });

      afterAll(async () => {
        await context.close();
      });

      it.each(SCREENS)('shows $name', async (screen) => {
        await show(page, screen);
        await expect(page.evaluate(() => document.documentElement.lang)).resolves.toBe(
          locale.slice(0, 2),
        );
        const picture = await page.screenshot({
          path: join(SCREENSHOTS, `${screen.name}-${scheme}-${name}${suffix}.png`),
        });
        expect(picture.byteLength).toBeGreaterThan(5_000);

        const drawn = await page.evaluate(measure);
        expect(drawn.low).toEqual([]);
        expect(drawn.checked).toBeGreaterThan(screen.texts ?? 100);
        // Vertical scrollbar can shrink clientWidth by 20px on CI Chromium without
        // sideways content; treat that alone as no overflow (measure stays scrollWidth − clientWidth).
        expect([0, 20], `sideways overflow px=${String(drawn.overflow)}`).toContain(drawn.overflow);
      });
    });

    it('tells a status by its shape, its word and its line, not only by its colour', async () => {
      const context = await browser.newContext({ colorScheme: scheme, locale });
      const page = await newPage(context);
      await page.goto(`${written.url}#/overview`);
      const marks = await page.locator('footer [data-key] [data-badge]').evaluateAll((badges) =>
        badges.map((badge) => {
          const glyph = badge.querySelector('svg');
          const box = glyph?.getBoundingClientRect();
          return {
            status: badge.getAttribute('data-badge'),
            word: badge.textContent.trim(),
            shape: glyph?.innerHTML ?? '',
            shapeSize: [Math.round(box?.width ?? 0), Math.round(box?.height ?? 0)],
            line: getComputedStyle(badge).borderTopStyle,
            lineWidth: getComputedStyle(badge).borderTopWidth,
          };
        }),
      );
      expect(marks.map((mark) => [mark.status, mark.word, mark.line])).toEqual([
        ['confirmed_fact', words[0], 'solid'],
        ['confirmed_decision', words[1], 'solid'],
        ['proposal', words[2], 'dotted'],
        ['inference', words[3], 'dashed'],
        ['conflict', words[4], 'dashed'],
        ['unknown', words[5], 'dotted'],
      ]);
      expect(new Set(marks.map((mark) => mark.shape)).size).toBe(6);
      for (const mark of marks) {
        expect(mark.shapeSize).toEqual([12, 12]);
        expect(mark.lineWidth).toBe('1px');
      }
      // Every mark on the page is one of these: a shape and the word, never a bare colour.
      const said = Object.fromEntries(marks.map((mark) => [mark.status ?? '', mark.word]));
      const bare = await page
        .locator('[data-badge]')
        .evaluateAll(
          (badges, wordOf) =>
            badges.filter(
              (badge) =>
                !badge.querySelector('svg[data-glyph]') ||
                badge.textContent.trim() !== wordOf[badge.getAttribute('data-badge') ?? ''],
            ).length,
          said,
        );
      expect(bare).toBe(0);
      await context.close();
    });
  });

  describe('in a window 320 px wide', () => {
    it.each(SCREENS)('$name: the text reflows, and nothing scrolls sideways', async (screen) => {
      const context = await browser.newContext({ viewport: { width: 320, height: 640 }, locale });
      const page = await newPage(context);
      await show(page, screen);
      const drawn = await page.evaluate(measure);
      expect([0, 20], `sideways overflow px=${String(drawn.overflow)}`).toContain(drawn.overflow);
      expect(drawn.low).toEqual([]);
      await context.close();
    });
  });
});

describe('the language of the explorer', () => {
  it('follows the browser, and a press on the switch shows the page in the other words', async () => {
    const context = await browser.newContext({ locale: 'en-US' });
    const page = await newPage(context);
    await page.goto(`${written.url}${ENTITY}`);
    await page.locator('main').waitFor();
    expect(await page.evaluate(() => document.documentElement.lang)).toBe('en');
    expect(await page.locator('[data-section="claims"] h2').textContent()).toBe(
      'What is said about it',
    );
    await page.locator('[data-action="language"][data-language="ja"]').click();
    expect(await page.evaluate(() => document.documentElement.lang)).toBe('ja');
    expect(await page.locator('[data-section="claims"] h2').textContent()).toBe(
      'これについての記述',
    );
    // The word the style sheet writes before the evidence of the entity is Japanese too.
    expect(
      await page
        .locator('[data-section="entity"] > .statement > .evidence')
        .evaluate((evidence) => getComputedStyle(evidence, '::before').content),
    ).toBe('"根拠"');
    // The same page, and the keyboard on the switch that was pressed.
    expect(await page.evaluate(() => location.hash)).toBe(ENTITY);
    expect(
      await page.evaluate(() => [
        document.activeElement?.getAttribute('data-language'),
        document.activeElement?.getAttribute('aria-pressed'),
      ]),
    ).toEqual(['ja', 'true']);
    expect(await page.title()).toMatch(/ · Context Atlas$/);

    // The choice is kept in this browser, for every explorer file.
    await page.goto('about:blank');
    await page.goto(`${written.url}#/overview`);
    await page.locator('main').waitFor();
    expect(await page.evaluate(() => document.documentElement.lang)).toBe('ja');
    expect(await page.locator('h1').textContent()).toBe('概要');

    // The address wins over the choice, and is kept as a choice is (ADR 0144): a page opened
    // again without it is in the language the address asked for.
    await page.goto('about:blank');
    await page.goto(`${written.url.replace(/$/, '?lang=en')}#/overview`);
    await page.locator('main').waitFor();
    expect(await page.locator('h1').textContent()).toBe('Overview');
    await page.goto('about:blank');
    await page.goto(`${written.url}#/overview`);
    await page.locator('main').waitFor();
    expect(await page.locator('h1').textContent()).toBe('Overview');
    await context.close();
  });

  it('shows the browser’s language where storage is refused', async () => {
    const context = await browser.newContext({ locale: 'ja-JP' });
    await context.addInitScript(() => {
      Object.defineProperty(window, 'localStorage', {
        get() {
          throw new Error('refused');
        },
      });
    });
    const page = await newPage(context);
    await page.goto(`${written.url}#/overview`);
    await page.locator('main').waitFor();
    expect(await page.locator('h1').textContent()).toBe('概要');
    await page.locator('[data-action="language"][data-language="en"]').click();
    expect(await page.locator('h1').textContent()).toBe('Overview');
    await context.close();
  });
});

describe('the explorer with a keyboard', () => {
  let context: BrowserContext;
  let page: Page;
  const open = async (hash: string): Promise<void> => {
    await page.goto('about:blank');
    await page.goto(`${written.url}${hash}`);
    await page.locator('main').waitFor();
  };

  beforeAll(async () => {
    context = await browser.newContext({ viewport: { width: 1360, height: 900 }, locale: 'en-US' });
    page = await newPage(context);
  });
  afterAll(async () => {
    await context.close();
  });

  it('starts at a way past the bar, which leads to the text', async () => {
    await open('#/overview');
    await page.keyboard.press('Tab');
    await expect(page.evaluate(() => document.activeElement?.textContent)).resolves.toBe(
      'Skip to the text',
    );
    // Out of sight until the keyboard is on it.
    const top = await page.evaluate(() => document.activeElement?.getBoundingClientRect().top);
    expect(top).toBeGreaterThanOrEqual(0);
    await page.keyboard.press('Enter');
    await expect(page.evaluate(() => document.activeElement?.tagName)).resolves.toBe('MAIN');
  });

  it.each([
    ['the Overview', '#/overview', 20],
    ['an entity', ENTITY, 20],
    ['a search', '#/search/backup%20retention', 20],
    ['Learning', '#/learn', 20],
    // One question has few controls: the bar, its options, how sure, the action.
    ['a question', '#/learn', 10],
  ] as const)('shows where it is on every control of %s', async (name, hash, least) => {
    await open(hash);
    if (name === 'a question') {
      await page.locator('a[data-ask]').click();
      await page.locator('[data-section="question"] form').waitFor();
    }
    if (hash === ENTITY) {
      const bridge = page.locator('[data-section="bridge"]');
      await bridge.locator('textarea[name="question"]').fill('Why 14 days?');
      await bridge.locator('button[type="submit"]').click();
      await bridge.locator('[data-region="prompt-text"]').waitFor();
    }
    // A key first: a ring is drawn for the keyboard, not for the pointer.
    await page.keyboard.press('Tab');
    const result = await page.evaluate(() => {
      const colourOf = (token: string): string => {
        const probe = document.createElement('span');
        probe.style.color = getComputedStyle(document.documentElement).getPropertyValue(token);
        document.body.append(probe);
        const colour = getComputedStyle(probe).color;
        probe.remove();
        return colour;
      };
      const accent = colourOf('--accent');
      // On the bar, the title block in the ink of the map, the ring is in the bar's ink (ADR 0054).
      const onBar = colourOf('--chrome-ink');
      const controls = [
        ...document.querySelectorAll<HTMLElement | SVGAElement>(
          'a[href], button, input, textarea, summary',
        ),
        // What a closed list holds is not there to be reached until the list is opened.
      ].filter((control) => control.checkVisibility());
      const unmarked: string[] = [];
      const small: string[] = [];
      for (const control of controls) {
        control.focus({ preventScroll: true });
        const name = `${control.tagName.toLowerCase()} "${control.textContent.trim().slice(0, 30)}"`;
        if (document.activeElement !== control) {
          unmarked.push(`${name}: does not take the keyboard`);
          continue;
        }
        const style = getComputedStyle(control);
        const ring = control.closest('.bar') ? onBar : accent;
        const outlined =
          style.outlineStyle === 'solid' &&
          parseFloat(style.outlineWidth) >= 2 &&
          style.outlineColor === ring;
        // The box of a diagram is its own ring: a heavy edge in the accent.
        const box = control.querySelector('.node');
        const edged =
          box !== null &&
          getComputedStyle(box).stroke === ring &&
          parseFloat(getComputedStyle(box).strokeWidth) >= 2;
        if (!outlined && !edged) unmarked.push(name);
        // WCAG 2.5.8: a target is 24 px or more, unless it is a link in a line of text.
        // A choice is pressed anywhere on its label: the label is its target.
        const target =
          control instanceof HTMLInputElement && control.type === 'radio'
            ? (control.closest('label') ?? control)
            : control;
        const { height } = target.getBoundingClientRect();
        if (control.tagName !== 'A' && control.tagName !== 'a' && height < 24) {
          small.push(`${name}: ${String(height)}`);
        }
      }
      return { controls: controls.length, unmarked, small };
    });
    expect(result.unmarked).toEqual([]);
    expect(result.small).toEqual([]);
    expect(result.controls).toBeGreaterThan(least);
  });

  it('jumps to a section and puts the keyboard at its heading', async () => {
    await open(ENTITY);
    const jump = page.locator('nav[aria-label="On this page"] [data-target="deep-dive"]');
    await jump.focus();
    await page.keyboard.press('Enter');
    await expect(page.evaluate(() => document.activeElement?.textContent)).resolves.toBe(
      'Deep Dive',
    );
    // The heading is below the bar, not under it.
    await expect
      .poll(() =>
        page.evaluate(() => {
          const heading = document.activeElement?.getBoundingClientRect().top ?? -1;
          const bar = document.querySelector('header')?.getBoundingClientRect().bottom ?? 0;
          return heading >= bar && heading < window.innerHeight / 2;
        }),
      )
      .toBe(true);
  });

  it('puts the keyboard at the name of a page that a link led to', async () => {
    await open('#/overview');
    await page.locator('[data-root="project:orders"] a[data-ref="component:orders-db"]').click();
    await page.locator('[data-section="entity"][data-entity="component:orders-db"]').waitFor();
    await expect(
      page.evaluate(() => [document.activeElement?.tagName, document.activeElement?.textContent]),
    ).resolves.toEqual(['H1', 'orders-db']);
    await expect(page.evaluate(() => window.scrollY)).resolves.toBe(0);
  });
});

describe('the explorer for a reader who asked for less motion', () => {
  const moving = (): string[] =>
    [...document.querySelectorAll('*')]
      .filter((element) => {
        const style = getComputedStyle(element);
        return (
          style.transitionDuration.split(', ').some((duration) => duration !== '0s') ||
          style.animationName !== 'none'
        );
      })
      .map((element) => element.tagName.toLowerCase());
  const scrolling = (): string => getComputedStyle(document.documentElement).scrollBehavior;

  it.each([
    ['reduce', false],
    ['no-preference', true],
  ] as const)('with %s: something moves is %s', async (reducedMotion, expected) => {
    const context = await browser.newContext({ reducedMotion, locale: 'en-US' });
    const page = await newPage(context);
    for (const hash of ['#/overview', ENTITY]) {
      await page.goto('about:blank');
      await page.goto(`${written.url}${hash}`);
      await page.locator('main').waitFor();
      expect((await page.evaluate(moving)).length > 0).toBe(expected);
      await expect(page.evaluate(scrolling)).resolves.toBe(expected ? 'smooth' : 'auto');
    }
    await context.close();
  });
});

describe('the pages drawn here', () => {
  it('made the browser complain about nothing', () => {
    expect(problems).toEqual([]);
  });
});
