import { readFile, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { foldWidth } from '@context-atlas/explorer';

/**
 * `atlas search` and the explorer fold full-width letters and half-width kana the same way
 * before they split a text into words (`jstext.FoldWidth`, `foldWidth`), and both give what
 * `normalize('NFKC')` gives on those characters. The Go side cannot ask Node, so it reads the
 * vectors this test writes and checks: `internal/jstext/testdata/width-nfkc.json`.
 */
const VECTORS = fileURLToPath(
  new URL('../../internal/jstext/testdata/width-nfkc.json', import.meta.url),
);

const range = (from: number, to: number): string[] =>
  Array.from({ length: to - from + 1 }, (_, at) => String.fromCodePoint(from + at));

/** Every character the fold changes, and each half-width sound mark after every kana. */
function vectors(): Record<string, string> {
  const folded = [...range(0xff01, 0xff5e), ...range(0xff61, 0xff9f), '\u3000'];
  const kana = range(0x3041, 0x30ff).filter(
    (character) => character.normalize('NFKC') === character,
  );
  const out: Record<string, string> = {};
  for (const character of folded) out[character] = character.normalize('NFKC');
  for (const before of [...kana, ...folded]) {
    for (const mark of ['\uff9e', '\uff9f']) out[before + mark] = (before + mark).normalize('NFKC');
  }
  return out;
}

describe('folding width on both sides', () => {
  it('is what Node gives, in the vectors the command line is tested with', async () => {
    const expected = vectors();
    let recorded: unknown;
    try {
      recorded = JSON.parse(await readFile(VECTORS, 'utf8'));
    } catch {
      await writeFile(VECTORS, `${JSON.stringify(expected)}\n`);
      recorded = expected;
    }
    expect(recorded).toEqual(expected);
    for (const [given, want] of Object.entries(expected))
      expect(foldWidth(given), given).toBe(want);
  });

  it('changes nothing else: hiragana stays hiragana, katakana stays katakana', () => {
    for (const text of [
      'ひらがな',
      'カタカナ',
      '漢字\u2460\u2461',
      'plain ascii',
      '\u{1f600}',
      '\uff5f',
    ]) {
      expect(foldWidth(text)).toBe(text);
    }
  });
});
