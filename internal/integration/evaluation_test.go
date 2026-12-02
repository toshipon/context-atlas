package integration

import (
	"path/filepath"
	"testing"

	"github.com/toshipon/context-atlas/internal/evaluation"
	"github.com/toshipon/context-atlas/internal/evaluation/fixtures"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// M4 and the evaluation harness, on the AWS fixture: ten curated questions, each taken three
// ways. The questions and the evidence a right answer rests on were written by hand from the
// ground truth before this was measured (ground-truth/questions.json). They are measured on the
// index `atlas index` builds from the fixture's files (ADR 0056), where a piece of evidence of
// the truth is found by its path and lines.
//
// What is pinned here was measured of the material, without a model: its size, and how much of
// the evidence is in it. Nothing here says that an answer gets better or that anything is
// saved. On this fixture the opposite holds for size: the project is nine files, and reading
// all of it is about a fifth of a context.
func TestTheWaysToAnAnswerOnTheCuratedQuestions(t *testing.T) {
	project, tasks, err := fixtures.LoadBuilt(filepath.Join(examples, awsFixture))
	if err != nil {
		t.Fatal(err)
	}
	report, failure := evaluation.Run(project, tasks, evaluation.Options{})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "tasks", len(tasks), 10)
	same(t, "answers", report.AnswerState+" "+report.AnswerReason, "not_run no_provider")

	type measured struct {
		meanTokens, minTokens, maxTokens float64
		everyEvidence, atLeast90         int
		cut                              int
	}
	got := map[string]measured{}
	for _, arm := range report.Arms {
		entry := measured{minTokens: 1 << 30}
		for _, task := range arm.Tasks {
			tokens := float64(task.MaterialTokens)
			entry.meanTokens += tokens / float64(len(arm.Tasks))
			entry.minTokens, entry.maxTokens = min(entry.minTokens, tokens), max(entry.maxTokens, tokens)
			if task.EvidenceRecall == 1 {
				entry.everyEvidence++
			}
			if task.EvidenceRecall >= 0.9 {
				entry.atLeast90++
			}
			if task.Cut {
				entry.cut++
			}
		}
		entry.meanTokens = float64(int(entry.meanTokens*10+0.5)) / 10
		got[arm.Arm.Name] = entry
	}
	same(t, "measured", got, map[string]measured{
		// The whole project. One piece of evidence is in a source nobody can read any more.
		"manual_reading": {meanTokens: 1247, minTokens: 1247, maxTokens: 1247, everyEvidence: 9, atLeast90: 9},
		// One keyword pass. For one question it does not open the file that sets the value, and
		// it cannot read that source either.
		"unindexed_agent": {meanTokens: 1050.7, minTokens: 657, maxTokens: 1247, everyEvidence: 8, atLeast90: 8},
		// M4 asks for 90% of the evidence of each of the 10 questions, within the budget of
		// 16000. What the default context does not point at is listed in the known gaps. 7 of
		// 10, a mean of 8299 and at most 11508 before ADR 0057: the records of decisions, issues
		// and conflicts are more of the graph two steps from a seed, and bring the runbook and
		// the README into it.
		// A mean of 12003.8 and at most 14919 before ADR 0059: the risk and its edges are two
		// steps from the backup retention and from the database.
		// 13089.7 and 15165 before ADR 0074, which changed the seeds search finds; 12878.9 and
		// 14947 before ADR 0075 halved the default budget, with the same evidence in reach.
		// 7170.5, 4227 and 7948 before ADR 0095 recorded the sections of documents by default:
		// they are seeds and records of the context too, with the same evidence in reach.
		// 7291.5 and 7832 before ADR 0098: the headings of a document that is a seed give their
		// places to the records drawn from it, and the words of failures and of redundancy
		// change the seeds of a question, with the same evidence in reach. 7193.5, 4875 and 7948
		// before ADR 0091: the ECS service is one step from the security group of the database (an
		// inference), so the context of a question about it reaches the database too. 7488.6 and
		// 6775 before ADR 0105 walked decisions first and files last: every context is cut by the
		// budget, and a walk is a prefix, so the order decides how close to 8,000 the last record
		// that fits comes; the same evidence is in reach.
		"atlas": {meanTokens: 7678.4, minTokens: 7185, maxTokens: 7948, everyEvidence: 9, atLeast90: 9, cut: 10},
		// Quoted text is added to a context after its budget was spent. 9633.7 and 13325 before
		// ADR 0057, 13996 and 17512 before ADR 0059, 15282.6 and 17829 before ADR 0074, 15016.8 and 17604 before ADR 0075,
		// 8500, 4920 and 9427 before ADR 0095, 8665.1 and 9353 before ADR 0098,
		// 8526.9, 5806 and 9427 before ADR 0091, 8864.8 and 8108 before ADR 0105.
		"atlas_with_text": {meanTokens: 9077.4, minTokens: 8343, maxTokens: 9427, everyEvidence: 9, atLeast90: 9, cut: 10},
	})
	var gaps []string
	for _, task := range report.Arms[2].Tasks {
		if task.MaterialTokens > evaluation.TokenBudget {
			t.Errorf("M4: the context for %s is %d tokens, over the budget", task.TaskID, task.MaterialTokens)
		}
		for _, id := range task.Missing {
			gaps = append(gaps, task.TaskID+" "+id)
		}
	}
	ratchet(t, "M4 "+awsFixture, gaps)
	// The report says what it is.
	statement, _ := report.JSON().(jsonx.Object).Get("statement")
	t.Log(statement)
}
