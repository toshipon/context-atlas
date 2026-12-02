package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

const validAnswer = `{"sentences":[{"text":"` + "`orders`" + ` を使う。","citations":[{"excerpt":"e1","start":12,"end":12}]}]}`

// A model that talks to a person wraps its JSON in a fence or in sentences (ADR 0029). The JSON
// is taken out of what surrounds it and checked as strictly as before; what does not pass is
// never taken, and why is said by a category.
func TestAnAnswerIsTakenOutOfWhatSurroundsIt(t *testing.T) {
	for name, text := range map[string]string{
		"bare":                                   validAnswer,
		"in a fence":                             "```json\n" + validAnswer + "\n```",
		"after a preamble":                       "以下が回答です。\n\n" + validAnswer + "\n\n以上です。",
		"in a fence after a preface":             "Here is the JSON:\n```\n" + validAnswer + "\n```\nLet me know.",
		"after an object that is not the answer": `{"note":"draft"} ` + validAnswer,
		"with braces inside a string":            `{"sentences":[{"text":"` + "`a{b}`" + ` は {} を含む。","citations":[{"excerpt":"e1","start":12,"end":12}]}]}`,
	} {
		answer, reason := ParseAnswer(text, 30_000, explanationSchema)
		if reason != "" || answer == nil {
			t.Errorf("%s: %q", name, reason)
			continue
		}
		if listed, _ := answer.Get("sentences"); len(listed.([]any)) != 1 {
			t.Errorf("%s: %v", name, jsonx.Stringify(answer, 0))
		}
	}
	for name, check := range map[string]struct{ text, reason string }{
		"nothing":                  {"  \n", ReasonEmpty},
		"prose":                    {"Sure! The system orders things.", ReasonNotJSON},
		"a broken object":          {`{"sentences":[{"text":"x",`, ReasonNotJSON},
		"too long":                 {strings.Repeat("x", 40), ReasonTooLong},
		"more sentences than kept": {`{"sentences":[` + strings.TrimSuffix(strings.Repeat(`{"text":"x","citations":[]},`, 13), ",") + `]}`, ReasonSchema},
		"a status of its own":      {`{"sentences":[],"status":"confirmed_fact"}`, ReasonSchema},
	} {
		limit := 30_000
		if check.reason == ReasonTooLong {
			limit = 20
		}
		if answer, reason := ParseAnswer(check.text, limit, explanationSchema); answer != nil || reason != check.reason {
			t.Errorf("%s: %v %q, want %q", name, answer, reason, check.reason)
		}
	}
}

// An answer that cannot be used is asked for once more, with what was wrong and a stricter
// instruction; never a third time, and never after the provider itself failed.
func TestAnUnusableAnswerIsAskedForOnceMore(t *testing.T) {
	task := ExplanationTask{Kind: ExplainComponent, Subject: "app", Title: "app"}
	answers := []string{"I think the component handles orders.", validAnswer}
	fake := &Fake{ID: "fake:twice", Answer: func(request Request) (string, error) {
		return answers[min(len(answers)-1, strings.Count(request.Prompt, retryHeading))], nil
	}}
	explanation, outcome := Explain(context.Background(), fake, task, excerptsForTest(), ExplainOptions{Language: "ja"})
	if outcome.Why != "" || explanation == nil || len(explanation.Sentences) != 1 || len(fake.Requests) != 2 {
		t.Fatalf("%+v, %d requests", outcome, len(fake.Requests))
	}
	if len(outcome.Attempts) != 2 || outcome.Attempts[0].Reason != ReasonNotJSON || outcome.Attempts[1].Reason != "" {
		t.Errorf("attempts %+v", outcome.Attempts)
	}
	second := fake.Requests[1].Prompt
	if !strings.HasPrefix(second, fake.Requests[0].Prompt) || !strings.Contains(second, retryHeading) || !strings.Contains(second, ReasonNotJSON) {
		t.Errorf("the second prompt does not say what was wrong:\n%s", second[len(fake.Requests[0].Prompt):])
	}

	never := &Fake{ID: "fake:never", Answer: func(Request) (string, error) { return `{"sentences":"none"}`, nil }}
	if explanation, outcome := Explain(context.Background(), never, task, excerptsForTest(), ExplainOptions{Language: "ja"}); explanation != nil || outcome.Why != "invalid_response" || outcome.Reason != ReasonSchema || len(never.Requests) != 2 {
		t.Errorf("%+v, %d requests", outcome, len(never.Requests))
	}
	// A provider that fails is asked once more (ADR 0040); what it said of the failure, which
	// repeats nothing of the service, is kept for the log, and why it failed for the gap.
	failing := &Fake{ID: "fake:failing", Answer: func(Request) (string, error) { return "", errors.New("down") }}
	if _, outcome := Explain(context.Background(), failing, task, excerptsForTest(), ExplainOptions{Language: "ja"}); outcome.Why != "provider_error" || outcome.Reason != ProviderFailed ||
		len(failing.Requests) != 2 || len(outcome.Attempts) != 2 || outcome.Attempts[1].Error != "down" {
		t.Errorf("%+v, %d requests", outcome, len(failing.Requests))
	}
}

// A provider that fails once and then answers gives its explanation in the same run.
func TestAProviderThatFailsOnceIsAskedAgain(t *testing.T) {
	task := ExplanationTask{Kind: ExplainComponent, Subject: "app", Title: "app"}
	calls := 0
	once := &Fake{ID: "fake:once", Answer: func(Request) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("the program failed or was stopped")
		}
		return `{"sentences":[{"text":"` + "`orders`" + ` に送る。","citations":[{"excerpt":"e1","start":12,"end":12}]}]}`, nil
	}}
	explanation, outcome := Explain(context.Background(), once, task, excerptsForTest(), ExplainOptions{Language: "ja"})
	if outcome.Why != "" || explanation == nil || len(explanation.Sentences) != 1 || len(outcome.Attempts) != 2 || outcome.Attempts[0].Error == "" {
		t.Errorf("%+v %+v", outcome, explanation)
	}
}

// A provider that does not answer in time fails as a timeout, said apart from other failures.
func TestAProviderThatTakesTooLongTimesOut(t *testing.T) {
	slow := &Fake{ID: "fake:slow", Answer: func(Request) (string, error) {
		time.Sleep(30 * time.Millisecond)
		return "", errors.New("the program failed or was stopped")
	}}
	_, outcome := Explain(context.Background(), slow, ExplanationTask{Kind: ExplainComponent, Subject: "app"}, excerptsForTest(), ExplainOptions{Language: "ja", Timeout: 10 * time.Millisecond})
	if outcome.Why != "provider_error" || outcome.Reason != ProviderTimeout {
		t.Errorf("%+v", outcome)
	}
}
