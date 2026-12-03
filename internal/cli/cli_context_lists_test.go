package cli

import (
	"strings"
	"testing"
)

// From a budget of 1500 tokens, where reading the sources whole costs less, the context said
// only that and listed the documents: the relationships, the claims and the gaps were gone, so a
// smaller budget said more (the eighth interviews). The lists are said with the documents to read
// instead; a disagreement among the gaps is said by what it says, not by its ID; and of where the
// walk would go on, the first five are named and the rest counted.
func TestAContextCheaperToReadWholeKeepsItsLists(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	_, text, _ := p.atlas("--lang", "ja", "context", "バックアップの保持期間は何日", "--max-tokens", "1500")
	for _, want := range []string{
		"全部読む方が安上がりです。",
		"\n関係（", "\n主張（", "\nギャップ（1）：\n  矛盾：docs/runbook.md の 5 行目は 7 days としていますが、設定は 14 です。 [docs/runbook.md:5",
		"\n代わりに読む文書（10 件）：",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the context does not say %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "記録は省きました") {
		t.Errorf("the records are left out:\n%s", text)
	}
	_, gaps, _ := strings.Cut(text, "\nギャップ（")
	gaps, _, _ = strings.Cut(gaps, "\n一部だけ")
	if strings.Contains(gaps, "claim:") || strings.Contains(gaps, "rel:") {
		t.Errorf("a disagreement is said by its ID:\n%s", gaps)
	}
	for _, line := range strings.Split(text, "\n") {
		if next, found := strings.CutPrefix(line, "一部だけ：maxTokens で打ち切りました。次："); found {
			named, _, _ := strings.Cut(next, " ほか ")
			if strings.Count(named, ", ") > 4 || !strings.Contains(next, " ほか ") {
				t.Errorf("where the walk goes on: %s", line)
			}
		}
	}
}
