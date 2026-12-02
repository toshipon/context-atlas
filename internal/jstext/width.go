package jstext

import "strings"

// The half-width katakana U+FF61..U+FF9D, written at full width: what `normalize('NFKC')` makes
// of each in JavaScript. The two sound marks that follow (U+FF9E, U+FF9F) are composed below.
const halfWidthKana = "。「」、・ヲァィゥェォャュョッーアイウエオカキクケコサシスセソタチツテトナニヌネノハヒフヘホマミムメモヤユヨラリルレロワン"

var fullWidthOf = []rune(halfWidthKana)

// FoldWidth writes the full-width forms of ASCII (U+FF01..U+FF5E) and the ideographic space as
// ASCII, and half-width katakana (U+FF61..U+FF9F) at full width, with a sound mark composed
// into the kana before it where one exists: `ＲＤＳ` is `RDS` and `ﾊﾞｯｸｱｯﾌﾟ` is `バックアップ`.
// On these characters it gives what `normalize('NFKC')` gives in JavaScript, and it changes no
// other character: hiragana stays hiragana, katakana stays katakana, `①` stays `①`. The
// explorer folds by the same table.
func FoldWidth(s string) string {
	if !strings.ContainsFunc(s, folds) {
		return s
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			out = append(out, r-0xFF01+0x21)
		case r == 0x3000:
			out = append(out, ' ')
		case r >= 0xFF61 && r <= 0xFF9D:
			out = append(out, fullWidthOf[r-0xFF61])
		case r == 0xFF9E || r == 0xFF9F:
			mark := rune(0x3099) + (r - 0xFF9E)
			if n := len(out); n > 0 {
				if composed, ok := withMark(out[n-1], mark); ok {
					out[n-1] = composed
					continue
				}
			}
			out = append(out, mark)
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

func folds(r rune) bool {
	return r == 0x3000 || (r >= 0xFF01 && r <= 0xFF5E) || (r >= 0xFF61 && r <= 0xFF9F)
}

// withMark is what a kana and a following sound mark (U+3099 voiced, U+309A semi-voiced)
// compose to, as canonical composition does. Hiragana composes as the katakana 0x60 above it,
// but for the four that have no composed hiragana.
func withMark(kana, mark rune) (rune, bool) {
	if kana < 0x3041 || kana > 0x309F {
		return katakanaWithMark(kana, mark)
	}
	katakana := kana + 0x60
	if katakana == 'ワ' || katakana == 'ヰ' || katakana == 'ヱ' || katakana == 'ヲ' {
		return 0, false
	}
	composed, ok := katakanaWithMark(katakana, mark)
	return composed - 0x60, ok
}

func katakanaWithMark(kana, mark rune) (rune, bool) {
	halfRow := kana >= 'ハ' && kana <= 'ホ' && (kana-'ハ')%3 == 0
	if mark == 0x309A {
		return kana + 2, halfRow
	}
	switch {
	case kana >= 'カ' && kana <= 'チ' && (kana-'カ')%2 == 0, kana == 'ツ', kana == 'テ', kana == 'ト', halfRow:
		return kana + 1, true
	}
	if composed, ok := voiced[kana]; ok {
		return composed, true
	}
	return 0, false
}

var voiced = map[rune]rune{'ウ': 'ヴ', 'ワ': 'ヷ', 'ヰ': 'ヸ', 'ヱ': 'ヹ', 'ヲ': 'ヺ', 'ヽ': 'ヾ'}
