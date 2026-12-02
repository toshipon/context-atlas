import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { beforeAll, describe, expect, it } from 'vitest';
import { CLAIM_STATUSES, elementsOf, LINE_BY_STATUS, textOf, wordsOf } from '../src/index.ts';
import { badge } from '../src/views/common.ts';

/**
 * The colours of the explorer, held to WCAG 2.2 AA and to the document that describes them
 * (`docs/design.md`). What is tested here is the style sheet's own numbers; what a browser
 * draws from them is tested in `tests/e2e/visual.e2e.ts`.
 */
const STYLE = fileURLToPath(new URL('../client/style.css', import.meta.url));
const DESIGN = fileURLToPath(new URL('../../../docs/design.md', import.meta.url));

type Scheme = 'light' | 'dark';
type Tokens = ReadonlyMap<string, string>;

/** The custom properties of a block that are colours, by name. */
function coloursOf(block: string): Map<string, string> {
  return new Map(
    [...block.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-f]{6})\s*;/g)].map((match) => [
      match[1] ?? '',
      match[2] ?? '',
    ]),
  );
}

function tokensOfStyle(style: string): Record<Scheme, Tokens> {
  const light = /:root\s*\{([^}]*)\}/.exec(style)?.[1];
  const dark = /@media \(prefers-color-scheme: dark\)\s*\{\s*:root\s*\{([^}]*)\}/.exec(style)?.[1];
  if (light === undefined || dark === undefined) throw new Error('no tokens in the style sheet');
  return { light: coloursOf(light), dark: coloursOf(dark) };
}

function tokensOfDocument(text: string): Record<Scheme, Tokens> {
  const table = /<!-- tokens:start -->([\s\S]*?)<!-- tokens:end -->/.exec(text)?.[1] ?? '';
  const rows = [
    ...table.matchAll(/^\| `(--[a-z0-9-]+)`\s*\| `(#[0-9a-f]{6})` \| `(#[0-9a-f]{6})` \|/gm),
  ];
  return {
    light: new Map(rows.map((row) => [row[1] ?? '', row[2] ?? ''])),
    dark: new Map(rows.map((row) => [row[1] ?? '', row[3] ?? ''])),
  };
}

/** The contrast ratio of WCAG 2: 1 for the same colour, 21 for black on white. */
function contrast(a: string, b: string): number {
  const luminance = (colour: string): number => {
    const [red, green, blue] = [1, 3, 5].map((at) => {
      const channel = parseInt(colour.slice(at, at + 2), 16) / 255;
      return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * (red ?? 0) + 0.7152 * (green ?? 0) + 0.0722 * (blue ?? 0);
  };
  const [high, low] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return ((high ?? 0) + 0.05) / ((low ?? 0) + 0.05);
}

const STANDINGS = ['confirmed', 'proposed', 'inferred', 'disputed', 'unknown'] as const;
const GROUNDS = ['--paper', '--surface', '--sunken'] as const;

/** Text needs 4.5:1 (WCAG 1.4.3). Each colour of text with every ground it is set on. */
const TEXT: readonly (readonly [text: string, grounds: readonly string[]])[] = [
  [
    '--ink',
    [...GROUNDS, '--accent-soft', '--generated', ...STANDINGS.map((name) => `--${name}-soft`)],
  ],
  ['--ink-muted', [...GROUNDS, '--accent-soft', '--generated']],
  ['--ink-faint', ['--paper', '--surface']],
  ['--accent', [...GROUNDS, '--accent-soft', '--generated']],
  ['--accent-ink', ['--accent']],
  // The title block of the page (ADR 0054).
  ['--chrome-ink', ['--chrome', '--chrome-line']],
  ['--chrome-muted', ['--chrome']],
];

/** What is not text but must be seen needs 3:1 (WCAG 1.4.11): marks, edges, the focus ring. */
const MARKS: readonly (readonly [mark: string, grounds: readonly string[]])[] = [
  ...STANDINGS.map((name) => [`--${name}`, [...GROUNDS, `--${name}-soft`]] as const),
  ['--line-strong', ['--paper', '--surface']],
  ['--accent', [...GROUNDS]],
];

let style: Record<Scheme, Tokens>;
let documented: Record<Scheme, Tokens>;
beforeAll(async () => {
  style = tokensOfStyle(await readFile(STYLE, 'utf8'));
  documented = tokensOfDocument(await readFile(DESIGN, 'utf8'));
});

describe('the colours of the explorer', () => {
  it('are the ones the design document lists, in both schemes', () => {
    expect(style.light.size).toBeGreaterThan(20);
    expect([...style.dark.keys()]).toEqual([...style.light.keys()]);
    expect(Object.fromEntries(style.light)).toEqual(Object.fromEntries(documented.light));
    expect(Object.fromEntries(style.dark)).toEqual(Object.fromEntries(documented.dark));
  });

  it.each(['light', 'dark'] as const)('%s: text has a contrast of 4.5:1 or more', (scheme) => {
    const tokens = style[scheme];
    const low: string[] = [];
    let checked = 0;
    for (const [text, grounds] of TEXT) {
      for (const ground of grounds) {
        const ratio = contrast(tokens.get(text) ?? '', tokens.get(ground) ?? '');
        checked += 1;
        if (!(ratio >= 4.5)) low.push(`${text} on ${ground}: ${ratio.toFixed(2)}`);
      }
    }
    expect(low).toEqual([]);
    expect(checked).toBe(26);
  });

  it.each(['light', 'dark'] as const)('%s: marks and edges have 3:1 or more', (scheme) => {
    const tokens = style[scheme];
    const low: string[] = [];
    let checked = 0;
    for (const [mark, grounds] of MARKS) {
      for (const ground of grounds) {
        const ratio = contrast(tokens.get(mark) ?? '', tokens.get(ground) ?? '');
        checked += 1;
        if (!(ratio >= 3)) low.push(`${mark} on ${ground}: ${ratio.toFixed(2)}`);
      }
    }
    expect(low).toEqual([]);
    expect(checked).toBe(25);
  });
});

describe('the mark of a status', () => {
  it('has a shape of its own and the status in words, so that colour is not needed', () => {
    const shapes = new Map<string, string>();
    for (const status of CLAIM_STATUSES) {
      const mark = badge(wordsOf('en'), status);
      const glyphs = elementsOf(mark).filter((element) => 'data-glyph' in element.attrs);
      expect(glyphs).toHaveLength(1);
      // The shape is a drawing in the page, hidden from a screen reader, which reads the word.
      expect(glyphs[0]).toMatchObject({
        tag: 'svg',
        attrs: { 'data-glyph': status, 'aria-hidden': 'true' },
      });
      expect(textOf(mark)).toBe(status.replaceAll('_', ' '));
      expect(mark.attrs['title']).toMatch(/\.$/);
      shapes.set(status, JSON.stringify(glyphs[0]?.children));
    }
    expect(new Set(shapes.values()).size).toBe(CLAIM_STATUSES.length);
  });

  it('says the status in Japanese in words that cannot be read as one another', () => {
    const japanese = wordsOf('ja');
    const said = CLAIM_STATUSES.map((status) => {
      const mark = badge(japanese, status);
      expect(mark.attrs['data-badge']).toBe(status);
      expect(mark.attrs['title']).toMatch(/。$/);
      return textOf(mark);
    });
    expect(said).toEqual(['確定した事実', '確定した決定', '提案', '推測', '矛盾', '不明']);
    // No word is part of another, so that none is taken for another at a glance.
    for (const word of said) {
      expect(said.filter((other) => other !== word && other.includes(word))).toEqual([]);
    }
  });

  it('has the line of its status in the style sheet: only what is confirmed is solid', async () => {
    const sheet = await readFile(STYLE, 'utf8');
    const lineOf = (status: string): string | undefined =>
      new RegExp(`\\[data-badge='${status}'\\][^{]*\\{[^}]*--status-line:\\s*(\\w+);`).exec(
        sheet,
      )?.[1];
    expect(Object.fromEntries(CLAIM_STATUSES.map((status) => [status, lineOf(status)]))).toEqual(
      LINE_BY_STATUS,
    );
  });
});

/** The rules of the style sheet whose selector names `selector`, as their declarations. */
function rulesOf(sheet: string, selector: string): string[] {
  const plain = sheet.replace(/\/\*[\s\S]*?\*\//g, '');
  return [...plain.matchAll(/([^{}]+)\{([^}]*)\}/g)]
    .filter((rule) => (rule[1] ?? '').split(',').some((one) => one.trim() === selector))
    .map((rule) => rule[2] ?? '');
}

describe('the marks the style sheet draws itself (ADR 0053)', () => {
  it('slants nothing: Japanese has no italic, and a status is told by its line', async () => {
    const sheet = await readFile(STYLE, 'utf8');
    expect(sheet).not.toMatch(/font-style:\s*(italic|oblique)/);
  });

  it('underlines a link to an entity in the line of its status', async () => {
    const sheet = await readFile(STYLE, 'utf8');
    const lines = Object.fromEntries(
      CLAIM_STATUSES.map((status) => [
        status,
        /text-decoration-style:\s*(\w+)/.exec(rulesOf(sheet, `.ref--${status}`).join(''))?.[1] ??
          'none',
      ]),
    );
    expect(lines).toEqual({
      confirmed_fact: 'none',
      confirmed_decision: 'none',
      proposal: LINE_BY_STATUS.proposal,
      inference: LINE_BY_STATUS.inference,
      conflict: LINE_BY_STATUS.conflict,
      unknown: LINE_BY_STATUS.unknown,
    });
  });

  it('frames generated text the same way wherever it is shown', async () => {
    const sheet = await readFile(STYLE, 'utf8');
    for (const selector of [
      '.explanation',
      ".wiki-body [data-generated='true']",
      ".chat__answer[data-found='true']",
    ]) {
      expect(rulesOf(sheet, selector).join(''), selector).toMatch(
        /border-left:\s*var\(--generated-edge\)/,
      );
    }
    expect(sheet).toMatch(/--generated-edge:\s*3px dashed var\(--inferred\);/);
  });

  it('shows where the keyboard is in a drawing of the wiki', async () => {
    const sheet = await readFile(STYLE, 'utf8');
    expect(rulesOf(sheet, '.wiki-diagram__part a:focus-visible .wiki-diagram__box')).not.toEqual(
      [],
    );
  });
});
