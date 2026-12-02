package cli

import (
	"strings"
	"testing"
)

// status and the list of projects count a disagreement and a proposal once each, as the page of
// what is open lists them, and say so (ADR 0112).
func TestStatusCountsWhatIsOpenAsThePageListsIt(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	_, data := p.printed("status")
	if at(data, "gaps.conflict") != float64(1) {
		t.Errorf("one disagreement: %v", at(data, "gaps"))
	}
	_, text, _ := p.builtIn("status", "--lang", "ja")
	for _, want := range []string{"矛盾 1 件", "矛盾と提案は、言っている記録の数ではなく、エクスプローラーの一覧の 1 項目を 1 件と数えます。"} {
		if !strings.Contains(text, want) {
			t.Errorf("status says %q:\n%s", want, text)
		}
	}
}
