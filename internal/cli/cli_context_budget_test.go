package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a context says about conflicts, the value and the reason is judged before the budget
// cuts the records (ADR 0151): a small budget never says "no conflict" where a larger one finds
// the runbook that contradicts the setting, and never leaves the value out. The records it
// names are taken in while the budget holds them; the ones it cannot hold are named as left out.
func TestTheVerdictOfAContextDoesNotDependOnTheBudget(t *testing.T) {
	p := awsFixtureProject(t)
	question := "RDS のバックアップ保持期間はなぜ 14 日か"
	_, reference := p.json("context", question, "--full", "--max-tokens", "8000")
	wantConflicts := strings.Join(texts(at(reference, "summary.conflicts")), ",")
	wantValue := strings.Join(texts(at(reference, "summary.value.claimIds")), ",")
	if wantConflicts == "" || wantValue == "" {
		t.Fatalf("the reference finds no conflict or no value: %v", at(reference, "summary"))
	}
	server := p.mcp(BuiltInDomains)
	defer server.end()
	for budget := 300; budget <= 3000; budget += 100 {
		label := strconv.Itoa(budget)
		_, data := p.json("context", question, "--full", "--max-tokens", label)
		served := server.call("context", jsonx.Object{{Key: "question", Value: question}, {Key: "full", Value: true}, {Key: "limits", Value: jsonx.Object{{Key: "maxTokens", Value: float64(budget)}}}}).data
		for _, summary := range []any{at(data, "summary"), at(served, "summary")} {
			if got := strings.Join(texts(at(summary, "conflicts")), ","); got != wantConflicts {
				t.Errorf("%s: conflicts %q, at 8000 %q", label, got, wantConflicts)
			}
			if got := strings.Join(texts(at(summary, "value.claimIds")), ","); got != wantValue || at(summary, "value.answer") != "found" {
				t.Errorf("%s: value %v, at 8000 %q", label, at(summary, "value"), wantValue)
			}
			if at(summary, "answer") != "found" {
				t.Errorf("%s: reason %v", label, summary)
			}
		}
		// Every record the summary names is in the context or named as left out.
		inContext := map[string]bool{}
		for _, record := range append(at(data, "claims").([]any), at(data, "relationships").([]any)...) {
			inContext[at(record, "id").(string)] = true
		}
		leftOut := texts(at(data, "summary.leftOut"))
		for _, id := range append(texts(at(data, "summary.conflicts")), texts(at(data, "summary.value.claimIds"))...) {
			if !inContext[id] && !slices.Contains(leftOut, id) {
				t.Errorf("%s: %s is named and neither in the context nor left out", label, id)
			}
		}
		if used, _ := at(data, "usage.estimatedTokens").(float64); int(used) > budget {
			t.Errorf("%s: the context costs %v", label, used)
		}
		_, text, _ := p.atlas("--lang", "ja", "context", question, "--full", "--max-tokens", label)
		if strings.Contains(text, "これについての矛盾：なし") || strings.Contains(text, "値（事実）：予算不足") {
			t.Errorf("%s says:\n%s", label, text)
		}
	}
}

func texts(value any) []string {
	list, _ := value.([]any)
	out := []string{}
	for _, item := range list {
		out = append(out, item.(string))
	}
	return out
}

// A question that asks what a change breaks is answered by what depends on what it names, as
// atlas impact counts it (ADR 0151), and the server says the same.
func TestAQuestionOfWhatAChangeBreaksIsAnsweredByItsImpact(t *testing.T) {
	p := awsFixtureProject(t)
	_, impact := p.json("impact", "resource:infra/aws_db_instance.orders")
	server := p.mcp(BuiltInDomains)
	defer server.end()
	for _, question := range []string{"aws_db_instance.orders を変更すると何が壊れるか", "what breaks if I change resource:infra/aws_db_instance.orders"} {
		_, data := p.json("context", question, "--full")
		served := server.call("context", jsonx.Object{{Key: "question", Value: question}, {Key: "full", Value: true}}).data
		for _, summary := range []any{at(data, "summary"), at(served, "summary")} {
			if at(summary, "answer") != "found" || at(summary, "changeImpact.targetId") != "resource:infra/aws_db_instance.orders" {
				t.Errorf("%s: %v", question, summary)
			}
			for _, kind := range []string{"code", "test", "document"} {
				key := map[string]string{"code": "code", "test": "tests", "document": "documents"}[kind]
				if got, want := at(summary, "changeImpact."+key), float64(len(at(impact, "groups."+kind).([]any))); got != want {
					t.Errorf("%s: %s %v, impact %v", question, key, got, want)
				}
			}
		}
		_, text, _ := p.atlas("--lang", "ja", "context", question, "--full")
		if !strings.Contains(text, "直接の答え：aws_db_instance.orders を変えると、コード ") {
			t.Errorf("%s says:\n%s", question, text)
		}
	}
}
