package jstext

import (
	"encoding/json"
	"os"
	"testing"
)

func TestFoldWidth(t *testing.T) {
	for given, want := range map[string]string{
		"":            "",
		"plain ascii": "plain ascii",
		"ＲＤＳ　バックアップ":  "RDS バックアップ",
		"ＲＥＱ－００１：保持":  "REQ-001:保持",
		"（１）背景":       "(1)背景",
		"ｶﾞｲﾄﾞ":       "ガイド",
		"ﾊﾞｯｸｱｯﾌﾟ":    "バックアップ",
		"ﾊﾟﾗﾒｰﾀ":      "パラメータ",
		"ｳﾞ":          "ヴ",
		"ｦｧｨｩｪｫｬｭｮｯｰ": "ヲァィゥェォャュョッー",
		"｡｢｣､･":       "。「」、・",
		"カﾞ":          "ガ",
		"ｱﾞ":          "ア゙",
		"ひらがな と カタカナ は そのまま": "ひらがな と カタカナ は そのまま",
		"漢字①②":        "漢字①②",
		"\U0001F600ｱ": "\U0001F600ア",
		"ｹﾟ":          "ケ゚",
		"Ｃａｍｅｌ－Ｃａｓｅ／ｐａｔｈ．ｔｆ": "Camel-Case/path.tf",
	} {
		if got := FoldWidth(given); got != want {
			t.Errorf("FoldWidth(%q) = %q, want %q", given, got, want)
		}
	}
}

// Every half-width kana with each sound mark folds as Node 24 normalizes it to NFKC; the
// expected strings were printed by `s.normalize('NFKC')`.
func TestFoldWidthComposesAsNFKC(t *testing.T) {
	for given, want := range map[string]string{
		"ｶﾞｷﾞｸﾞｹﾞｺﾞｻﾞｼﾞｽﾞｾﾞｿﾞﾀﾞﾁﾞﾂﾞﾃﾞﾄﾞ": "ガギグゲゴザジズゼゾダヂヅデド",
		"ﾊﾞﾋﾞﾌﾞﾍﾞﾎﾞﾊﾟﾋﾟﾌﾟﾍﾟﾎﾟ":           "バビブベボパピプペポ",
		"ﾜﾞｦﾞｯﾞﾅﾞ": "ヷヺッ゙ナ゙",
		"ﾞ":        "゙",
	} {
		if got := FoldWidth(given); got != want {
			t.Errorf("FoldWidth(%q) = %q, want %q", given, got, want)
		}
	}
}

// testdata/width-nfkc.json is what Node 24 gives for `s.normalize('NFKC')` on every character
// FoldWidth folds, and on each half-width sound mark after every kana and every such character.
// tests/integration/width-conformance.test.ts holds the file to Node and to the explorer's fold;
// to write it again, delete it and run that test.
func TestFoldWidthAgainstNode(t *testing.T) {
	data, err := os.ReadFile("testdata/width-nfkc.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors map[string]string
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) < 600 {
		t.Fatalf("only %d vectors", len(vectors))
	}
	for given, want := range vectors {
		if got := FoldWidth(given); got != want {
			t.Errorf("FoldWidth(%q) = %q, want %q", given, got, want)
		}
	}
}
