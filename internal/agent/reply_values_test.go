package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The default block of an invented settings variable, aligned as Terraform is written.
func valueExcerpts() []Excerpt {
	return []Excerpt{{
		ID: "e1", EvidenceID: "ev:v", SourceID: "src:infra", Path: "env/prod/variables.tf", ContentHash: "h", Start: 40, End: 43,
		Lines: []string{"    ledger_api = {", "      cpu    = 0.5", "      memory = \"1Gi\"", "    }"}, Label: "var.apps.ledger_api",
	}}
}

func checked(t *testing.T, sentences ...string) ([]Sentence, map[string]int) {
	t.Helper()
	listed := make([]any, len(sentences))
	for i, sentence := range sentences {
		value, err := jsonx.Parse(sentence)
		if err != nil {
			t.Fatal(err)
		}
		listed[i] = value
	}
	kept, _, dropped := VerifySentences(jsonx.Object{{Key: "sentences", Value: listed}}, valueExcerpts())
	return kept, dropped
}

// A quote or a term copied from aligned lines with other spaces is still what the lines say
// (ADR 0051).
func TestAQuoteIsFoundWhateverItsSpaces(t *testing.T) {
	kept, dropped := checked(t,
		`{"text":"本番の ledger api の CPU は 0.5 です。","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"cpu = 0.5"}]}`,
		`{"text":"メモリは `+"`memory = \\\"1Gi\\\"`"+` です。","citations":[{"excerpt":"e1","start":42,"end":42}]}`,
	)
	if len(kept) != 2 {
		t.Errorf("kept %d, dropped %v", len(kept), dropped)
	}
}

// A sentence whose quote is not in its lines is kept when it carries a number or an identifier
// and every number and identifier it writes is in those lines; the quote is not kept with it.
func TestASentenceIsAnchoredByTheNumbersOfItsLines(t *testing.T) {
	kept, dropped := checked(t,
		`{"text":"本番の CPU は 0.5 です。","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"CPU は 0.5"}]}`,
		// A number the lines do not hold.
		`{"text":"本番の CPU は 2 です。","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"CPU は 2"}]}`,
		// Nothing to anchor it: no number, no identifier, a quote the lines do not hold.
		`{"text":"本番は小さく保つ方針です。","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"小さく保つ"}]}`,
	)
	if len(kept) != 1 || !strings.Contains(kept[0].Text, "0.5") || kept[0].Citations[0].Quote != "" {
		t.Errorf("kept %+v", kept)
	}
	if dropped[DroppedNumberNotCited] != 1 || dropped[DroppedQuoteNotCited] != 1 {
		t.Errorf("dropped %v", dropped)
	}
}

// When excerpts were sent and none of the sentences written from them passed, the answer says
// that nothing could be checked, not that no record answers the question.
func TestAnAnswerOfWhichNothingPassedIsUnverifiedNotNotFound(t *testing.T) {
	bad := `{"text":"It is large.","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"large"}]}`
	reply, _ := Answer(context.Background(), answers(`{"sentences":[`+bad+`,`+bad+`]}`), Asked{Text: "q"}, valueExcerpts(), ExplainOptions{Language: "en"})
	if reply == nil || reply.Found || !reply.Unverified || count(reply.Dropped) != 2 {
		t.Fatalf("reply %+v", reply)
	}
	if got := jsonx.Stringify(reply.JSON(), 0); !strings.Contains(got, `"unverified":true`) {
		t.Errorf("JSON %s", got)
	}
	// With no excerpt, it is not found, and not unverified.
	reply, _ = Answer(context.Background(), answers(`{"sentences":[]}`), Asked{Text: "q"}, nil, ExplainOptions{Language: "en"})
	if reply.Found || reply.Unverified {
		t.Errorf("reply %+v", reply)
	}
}

// Every sentence is written to stand on its own, so that it can be checked alone; a reader is
// shown them as prose, the subject said once (ADR 0051).
func TestARepeatedSubjectIsSaidOnceToAReader(t *testing.T) {
	shown := ShownSentences([]string{
		"定期おこづかいのジョブは、毎日 `02:00` に動く。",
		"定期おこづかいのジョブは、`wallet-batch` で動く。",
		"定期おこづかいのジョブは、失敗すると 3 回まで再実行する。",
		"通知のジョブは、その後に動く。",
		"通知のジョブは、メールを送る。",
	})
	want := []string{
		"定期おこづかいのジョブは、毎日 `02:00` に動く。",
		"`wallet-batch` で動く。",
		"失敗すると 3 回まで再実行する。",
		"通知のジョブは、その後に動く。",
		"メールを送る。",
	}
	for i := range want {
		if shown[i] != want[i] {
			t.Errorf("%d: %q, want %q", i, shown[i], want[i])
		}
	}
	english := ShownSentences([]string{
		"The allowance job runs at `02:00`.",
		"The allowance job runs on `wallet-batch`.",
		"The allowance jobs are retried 3 times.",
		"The notice job sends mail.",
	})
	if english[1] != "It runs on `wallet-batch`." || english[2] != "The allowance jobs are retried 3 times." || english[3] != "The notice job sends mail." {
		t.Errorf("%q", english)
	}
}

// What an answer shows a reader is in its JSON, next to the sentence that was checked.
func TestAnAnswerCarriesWhatAReaderIsShown(t *testing.T) {
	first := `{"text":"定期おこづかいのジョブは、毎日 ` + "`02:00`" + ` に動く。","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"cpu = 0.5"}]}`
	second := `{"text":"定期おこづかいのジョブは、0.5 で動く。","citations":[{"excerpt":"e1","start":41,"end":41,"quote":"cpu = 0.5"}]}`
	excerpts := valueExcerpts()
	excerpts[0].Lines[1] = "      cpu    = 0.5 # 02:00"
	reply, _ := Answer(context.Background(), answers(`{"sentences":[`+first+`,`+second+`]}`), Asked{Text: "q"}, excerpts, ExplainOptions{Language: "ja"})
	got := jsonx.Stringify(reply.JSON(), 0)
	if len(reply.Sentences) != 2 || !strings.Contains(got, `"shown":"0.5 で動く。"`) || !strings.Contains(got, `"text":"定期おこづかいのジョブは、0.5 で動く。"`) {
		t.Errorf("JSON %s", got)
	}
}
