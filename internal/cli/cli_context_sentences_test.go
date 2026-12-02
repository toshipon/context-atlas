package cli

import (
	"strings"
	"testing"
)

// What a context answers is said in sentences, whatever the budget (ADR 0175): the value, the
// decision and the conflict each on a line of its own with where it is written, when reading the
// sources whole costs less too. The IDs are for --json.
func TestAContextSaysItsAnswerAndItsConflictsInSentences(t *testing.T) {
	p := awsFixtureProject(t)
	question := "バックアップの保持期間は何日"
	for _, budget := range []string{"1000", "1500", "2000", "3000"} {
		_, text, _ := p.atlas("--lang", "ja", "context", question, "--max-tokens", budget)
		// The summary: what comes before the records or the documents to read instead.
		head := text
		for _, end := range []string{"代わりに読む文書", "起点："} {
			if at := strings.Index(head, end); at >= 0 {
				head = head[:at]
			}
		}
		for _, want := range []string{
			"直接の答え：あり\n",
			"backup_retention_days",
			"（出典 infra/variables.tf:",
			"これについての矛盾（1 件）：\n  - docs/runbook.md の 5 行目は 7 days としていますが、設定は 14 です。（出典 docs/runbook.md:5",
		} {
			if !strings.Contains(head, want) {
				t.Errorf("%s: %q is not said:\n%s", budget, want, head)
			}
		}
		if strings.Contains(head, "claim:") || strings.Contains(head, "rel:") {
			t.Errorf("%s: an ID is said:\n%s", budget, head)
		}
		_, data := p.json("context", question, "--max-tokens", budget)
		if len(texts(at(data, "summary.conflicts"))) != 2 || len(texts(at(data, "summary.answerClaimIds"))) == 0 {
			t.Errorf("%s: --json names %v", budget, at(data, "summary"))
		}
	}
}
