package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a context says first is what its own records say (ADR 0098): a confirmed record about what
// was asked is a direct answer, a conflict about it is a conflict about it, and nothing a seed is
// stands for reference only. An agent reads the first lines alone.
func TestTheSummaryOfAContextIsWhatItsRecordsSay(t *testing.T) {
	p := awsFixtureProject(t)
	questions := []string{
		"RDS のバックアップ保持期間はなぜ決まった?",
		"RDS backup retention",
		"why is backup retention 14 days",
		"backup retention", "how long are database backups kept", "REQ-001", "ADR 0003", "why 14 days",
		"deletion protection", "why is deletion protection off", "multi az", "availability zone requirement",
		"security group for the database", "orders database instance", "disaster recovery policy",
		"ORD-57", "raise retention to 35 days", "accidental deletion risk", "desired count", "postgres port",
	}
	for _, question := range questions {
		for _, budget := range []string{"1500", "8000"} {
			code, data := p.json("context", question, "--full", "--max-tokens", budget)
			if code != 0 {
				t.Fatalf("%s: exit %d", question, code)
			}
			seeds := map[string]bool{}
			for _, seed := range at(data, "seeds").([]any) {
				seeds[at(seed, "id").(string)] = true
			}
			why := strings.Contains(strings.ToLower(question), "why") || strings.Contains(question, "なぜ")
			answering := map[string]bool{}
			conflicting := map[string]bool{}
			for _, claim := range at(data, "claims").([]any) {
				about := false
				for _, subject := range at(claim, "subjectIds").([]any) {
					about = about || seeds[subject.(string)]
				}
				status := at(claim, "status")
				if about && (status == "confirmed_decision" || (!why && status == "confirmed_fact")) {
					answering[at(claim, "id").(string)] = true
				}
				if about && status == "conflict" {
					conflicting[at(claim, "id").(string)] = true
				}
			}
			label := question + " (" + budget + ")"
			// What the budget did not hold was judged on the whole walk (ADR 0151).
			leftOut := map[string]bool{}
			for _, id := range texts(at(data, "summary.leftOut")) {
				leftOut[id] = true
			}
			said := map[string]bool{}
			for _, id := range at(data, "summary.answerClaimIds").([]any) {
				said[id.(string)] = true
			}
			answeringLeftOut := false
			for id := range said {
				answeringLeftOut = answeringLeftOut || leftOut[id]
			}
			if (len(answering) > 0 || answeringLeftOut) != (at(data, "summary.answer") == "found") {
				t.Errorf("%s: the answer is %v, the claims about it that answer are %v", label, at(data, "summary.answer"), answering)
			}
			for id := range said {
				if !answering[id] && !leftOut[id] {
					t.Errorf("%s: %s is said to answer and is not a confirmed record about it", label, id)
				}
			}
			conflicts := map[string]bool{}
			for _, id := range at(data, "summary.conflicts").([]any) {
				conflicts[id.(string)] = true
			}
			for id := range conflicting {
				if !conflicts[id] {
					t.Errorf("%s: %s is a conflict about it and the summary says conflicts %v", label, id, at(data, "summary.conflicts"))
				}
			}
			for _, id := range at(data, "summary.reference").([]any) {
				if seeds[id.(string)] {
					t.Errorf("%s: %s is what was asked and is put for reference", label, id)
				}
			}
		}
	}
}

// The tool of the server says what the command says (ADR 0098).
func TestTheServerSaysOfAContextWhatTheCommandSays(t *testing.T) {
	p := awsFixtureProject(t)
	_, data := p.json("context", "RDS backup retention", "--full")
	server := p.mcp(BuiltInDomains)
	result := server.call("context", jsonx.Object{{Key: "question", Value: "RDS backup retention"}, {Key: "full", Value: true}})
	server.end()
	if got, want := at(result.data, "summary.answer"), at(data, "summary.answer"); got != want || want != "found" {
		t.Errorf("the server says %v, the command %v", got, want)
	}
}

// A small budget still returns the first seed and where it comes from; a budget that cannot
// hold even that says what it needs (ADR 0098).
func TestASmallBudgetStillReturnsTheFirstSeed(t *testing.T) {
	p := awsFixtureProject(t)
	_, data := p.json("context", "RDS backup retention", "--full", "--max-tokens", "300")
	entities, _ := at(data, "entities").([]any)
	evidence, _ := at(data, "evidence").([]any)
	if len(entities) != 1 || len(evidence) == 0 {
		t.Errorf("entities %v, evidence %v", entities, evidence)
	}
	_, none := p.json("context", "RDS backup retention", "--full", "--max-tokens", "1")
	least, _ := at(none, "truncation.minimumTokens").(float64)
	if least <= 1 {
		t.Errorf("the least it needs: %v", at(none, "truncation"))
	}
	_, text, _ := p.atlas("--lang", "ja", "context", "RDS backup retention", "--full", "--max-tokens", "1")
	if !strings.Contains(text, "予算 1 トークンでは何も返せません。") {
		t.Errorf("does not say what it needs:\n%s", text)
	}
}

// With the headings of documents recorded, the headings of a document that is already a seed say
// nothing more of it: they do not take the places of the records drawn from it (ADR 0098).
func TestTheHeadingsOfASeedDoNotTakeThePlacesOfItsRecords(t *testing.T) {
	p := awsFixtureProject(t)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Orders (synthetic)","sections":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	_, data := p.json("context", "RDS のバックアップ保持期間はなぜ決まった?", "--full", "--max-tokens", "1500")
	if at(data, "summary.answer") != "found" {
		t.Errorf("seeds %v, summary %v", at(data, "seeds"), at(data, "summary"))
	}
}
