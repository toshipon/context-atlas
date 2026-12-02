/** The half-width katakana U+FF61..U+FF9D at full width, as `normalize('NFKC')` writes them. */
const FULL_WIDTH_KANA = Array.from(
  '。「」、・ヲァィゥェォャュョッーアイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワン',
);

const VOICED: Readonly<Record<string, string>> = {
  ウ: 'ヴ',
  ワ: 'ヷ',
  ヰ: 'ヸ',
  ヱ: 'ヹ',
  ヲ: 'ヺ',
  ヽ: 'ヾ',
};
/** Hiragana has no composed form of these with the voiced mark. */
const NOT_IN_HIRAGANA = new Set(['ワ', 'ヰ', 'ヱ', 'ヲ']);

/** The katakana a katakana and a following sound mark compose to. */
function katakanaWithMark(kana: string, mark: number): string | undefined {
  const point = kana.codePointAt(0) ?? 0;
  const ha = 0x30cf;
  const halfRow = point >= ha && point <= 0x30db && (point - ha) % 3 === 0;
  if (mark === 0x309a) return halfRow ? String.fromCodePoint(point + 2) : undefined;
  const ka = 0x30ab;
  const kaRow = point >= ka && point <= 0x30c1 && (point - ka) % 2 === 0;
  const tsuRow = kana === 'ツ' || kana === 'テ' || kana === 'ト';
  if (kaRow || tsuRow || halfRow) return String.fromCodePoint(point + 1);
  return VOICED[kana];
}

/**
 * What a kana and a following sound mark (U+3099 voiced, U+309A semi-voiced) compose to, as
 * canonical composition does. Hiragana composes as the katakana 0x60 above it.
 */
function withMark(kana: string, mark: number): string | undefined {
  const point = kana.codePointAt(0) ?? 0;
  if (point < 0x3041 || point > 0x309f) return katakanaWithMark(kana, mark);
  const katakana = String.fromCodePoint(point + 0x60);
  if (NOT_IN_HIRAGANA.has(katakana)) return undefined;
  const composed = katakanaWithMark(katakana, mark);
  return composed === undefined
    ? undefined
    : String.fromCodePoint((composed.codePointAt(0) ?? 0) - 0x60);
}

/**
 * Full-width ASCII and the ideographic space as ASCII, half-width katakana at full width with a
 * following sound mark composed into it where one exists: what `atlas search` folds
 * (`jstext.FoldWidth`). On these characters it is what `normalize('NFKC')` gives; it changes no
 * other character, so hiragana stays hiragana and `①` stays `①`.
 */
export function foldWidth(text: string): string {
  if (!/[\u3000\uff01-\uff5e\uff61-\uff9f]/u.test(text)) return text;
  const out: string[] = [];
  for (const character of text) {
    const point = character.codePointAt(0) ?? 0;
    if (point >= 0xff01 && point <= 0xff5e) out.push(String.fromCodePoint(point - 0xff01 + 0x21));
    else if (point === 0x3000) out.push(' ');
    else if (point >= 0xff61 && point <= 0xff9d) out.push(FULL_WIDTH_KANA[point - 0xff61] ?? '');
    else if (point === 0xff9e || point === 0xff9f) {
      const mark = point === 0xff9e ? 0x3099 : 0x309a;
      const composed = out.length > 0 ? withMark(out[out.length - 1] ?? '', mark) : undefined;
      if (composed === undefined) out.push(String.fromCodePoint(mark));
      else out[out.length - 1] = composed;
    } else out.push(character);
  }
  return out.join('');
}
