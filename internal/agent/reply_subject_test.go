package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// An answer to a question that names something is shown only when what it cites names it
// (ADR 0098, decision 3): lines about the queue do not answer a question about the mailer, even
// when each sentence is found in the lines it cites.
func TestAnAnswerNamesWhatWasAsked(t *testing.T) {
	queue := `{"text":"The queue ` + "`billing-events`" + ` holds what the mailer reads.","citations":[{"excerpt":"e2","start":2,"end":2,"quote":"holds what the mailer reads"}]}`
	asked := Asked{Text: "What does invoice-mailer do?", Subjects: []string{"invoice-mailer"}}

	var seen shownWhileWritten
	provider := answers(`{"sentences":[` + queue + `]}`)
	provider.Pieces = 5
	reply, outcome := Answer(context.Background(), provider, asked, replyExcerpts(), ExplainOptions{Language: "en", Checked: seen.checked})
	if outcome.Why != "" || reply == nil {
		t.Fatalf("no reply: %+v", outcome)
	}
	if reply.Found || len(reply.Sentences) != 0 || strings.Join(reply.OffSubject, ",") != "invoice-mailer" || reply.Unverified {
		t.Errorf("an answer that does not cite the subject is shown: %+v", reply)
	}
	if len(seen.texts) != 0 {
		t.Errorf("handed over before the subject was cited: %q", seen.texts)
	}
	if !strings.Contains(jsonx.Stringify(reply.JSON(), 0), `"offSubject":["invoice-mailer"]`) {
		t.Errorf("the JSON does not say what it did not cite: %s", jsonx.Stringify(reply.JSON(), 0))
	}

	// Held until the subject is cited, then shown together, in their order.
	seen = shownWhileWritten{}
	provider = answers(`{"sentences":[` + queue + `,` + goodSentence + `]}`)
	provider.Pieces = 5
	reply, _ = Answer(context.Background(), provider, asked, replyExcerpts(), ExplainOptions{Language: "en", Checked: seen.checked})
	if !reply.Found || len(reply.Sentences) != 2 || len(reply.OffSubject) != 0 {
		t.Errorf("an answer that cites the subject: %+v", reply)
	}
	if len(seen.texts) != 2 || !strings.Contains(seen.texts[0], "billing-events") {
		t.Errorf("handed over %q", seen.texts)
	}

	// A question with no subject is answered as before.
	reply, _ = Answer(context.Background(), answers(`{"sentences":[`+queue+`]}`), Asked{Text: "What is there?"}, replyExcerpts(), ExplainOptions{Language: "en"})
	if !reply.Found {
		t.Errorf("a question with no subject: %+v", reply)
	}
}

// The path of what an answer cites names a subject as its lines do: a question about the file
// of the billing documents is answered from it.
func TestThePathOfAnExcerptNamesASubject(t *testing.T) {
	reply, _ := Answer(context.Background(), answers(`{"sentences":[`+goodSentence+`]}`), Asked{Text: "What does billing.md say?", Subjects: []string{"billing.md"}}, replyExcerpts(), ExplainOptions{Language: "en"})
	if !reply.Found {
		t.Errorf("the path names it: %+v", reply)
	}
}
