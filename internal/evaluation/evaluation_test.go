package evaluation

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

const stamp = "2026-01-01T00:00:00Z"

func confirmed(evidenceIDs ...string) core.Assertion {
	return core.Assertion{Status: core.ConfirmedFact, EvidenceIDs: evidenceIDs, Confidence: 1, AssertedBy: core.Asserter{Kind: "extractor", ID: "test"}, CreatedAt: stamp, UpdatedAt: stamp}
}

func evidenceAt(id, path string, start, end int, text string) core.Evidence {
	return core.Evidence{
		ID: id, Locator: core.Locator{SourceID: "src:a", Path: path, Lines: &core.Lines{Start: start, End: end}}, Revision: "r1",
		ContentHash: core.ContentHashOf(text), CapturedAt: stamp, Availability: "available",
	}
}

var documents = map[string]string{
	"docs/retention.md": "# Retention\n\nBackups are kept for 14 days.\n",
	"docs/queue.md":     "# Queue\n\nThe worker reads the queue.\n",
	"notes/other.md":    "# Other\n\nNothing about the subject.\n",
}

// A project of three documents, of which the index knows two.
func project(t *testing.T) *Project {
	t.Helper()
	index := &core.Index{
		Sources: []core.Source{{ID: "src:a", Adapter: "memory", Description: "A", Availability: "available"}},
		Evidence: []core.Evidence{
			evidenceAt("ev:retention", "docs/retention.md", 3, 3, "Backups are kept for 14 days."),
			evidenceAt("ev:queue", "docs/queue.md", 3, 3, "The worker reads the queue."),
		},
		Entities: []core.Entity{
			{ID: "component:backups", Type: "component", Name: "Backups", Description: "Backup retention of the database.", Assertion: confirmed("ev:retention")},
			{ID: "component:worker", Type: "component", Name: "Worker", Description: "Reads the queue.", Assertion: confirmed("ev:queue")},
		},
		Claims: []core.Claim{
			{ID: "claim:retention", SubjectIDs: []string{"component:backups"}, Statement: "Backups are kept for 14 days.", Assertion: confirmed("ev:retention")},
		},
	}
	registry, _ := core.NewTypeRegistry(nil)
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	return &Project{Index: index, Graph: graph, Documents: map[string]map[string]string{"src:a": documents}}
}

var retention = Task{ID: "t1", Question: "How long is the retention of backups?", EvidenceIDs: []string{"ev:retention"}, RecordIDs: []string{"claim:retention"}}

func arm(t *testing.T, name string) Arm {
	t.Helper()
	for _, candidate := range Arms {
		if candidate.Name == name {
			return candidate
		}
	}
	t.Fatalf("no arm %q", name)
	return Arm{}
}

func prepared(t *testing.T, name string, task Task) Material {
	t.Helper()
	material, failure := arm(t, name).Prepare(project(t), task)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	return material
}

func TestThereAreThreeWaysToAnAnswerAndAtlasWithAndWithoutText(t *testing.T) {
	var names []string
	for _, candidate := range Arms {
		names = append(names, candidate.Name)
		if candidate.Description == "" {
			t.Errorf("%s does not say what it is", candidate.Name)
		}
	}
	same(t, "arms", names, []string{"manual_reading", "unindexed_agent", "atlas", "atlas_with_text"})
}

func TestAReaderIsGivenEveryDocument(t *testing.T) {
	material := prepared(t, "manual_reading", retention)
	for path, text := range documents {
		if !strings.Contains(material.Text, path) || !strings.Contains(material.Text, strings.TrimSpace(text)) {
			t.Errorf("%s is not in what a reader is given", path)
		}
	}
	same(t, "held", material.Held, map[string]string{"ev:retention": "text", "ev:queue": "text"})
	same(t, "tokens", material.EstimatedTokens, (len(material.Text)+3)/4)
}

func TestAnAgentWithoutAnIndexIsGivenTheDocumentsThatHoldAWordOfTheQuestion(t *testing.T) {
	material := prepared(t, "unindexed_agent", retention)
	if !strings.Contains(material.Text, "docs/retention.md") || strings.Contains(material.Text, "docs/queue.md") || strings.Contains(material.Text, "notes/other.md") {
		t.Errorf("the documents given:\n%s", material.Text)
	}
	same(t, "held", material.Held, map[string]string{"ev:retention": "text"})

	// Within the budget of a context, and it says when that cut it.
	big := project(t)
	for i := 0; i < 40; i++ {
		big.Documents["src:a"]["docs/retention-"+string(rune('a'+i%26))+string(rune('a'+i/26))+".md"] = "retention " + strings.Repeat("word ", 400)
	}
	cut, failure := arm(t, "unindexed_agent").Prepare(big, retention)
	if failure != nil || !cut.Cut || cut.EstimatedTokens > TokenBudget {
		t.Errorf("%d tokens, cut %v, %v", cut.EstimatedTokens, cut.Cut, failure)
	}
}

func TestAtlasGivesAContextThatPointsAtTheEvidenceOrQuotesIt(t *testing.T) {
	located := prepared(t, "atlas", retention)
	same(t, "held", located.Held, map[string]string{"ev:retention": "locator"})
	if strings.Contains(located.Text, "# Retention") || !strings.Contains(located.Text, `"path":"docs/retention.md"`) {
		t.Errorf("the context:\n%s", located.Text)
	}
	quoted := prepared(t, "atlas_with_text", retention)
	same(t, "held", quoted.Held, map[string]string{"ev:retention": "text"})
	// The lines the evidence cites, and not the rest of the document.
	if !strings.Contains(quoted.Text, `"untrustedText":"Backups are kept for 14 days."`) || strings.Contains(quoted.Text, "# Retention") {
		t.Errorf("the context:\n%s", quoted.Text)
	}
	if quoted.EstimatedTokens <= located.EstimatedTokens {
		t.Errorf("%d tokens with text, %d without", quoted.EstimatedTokens, located.EstimatedTokens)
	}
	// A question nothing in the index matches gets no material, and that is a result.
	nothing, failure := arm(t, "atlas").Prepare(project(t), Task{ID: "t2", Question: "zzzz", EvidenceIDs: []string{"ev:retention"}})
	if failure != nil || nothing.Text != "" || len(nothing.Held) != 0 || nothing.Note != "no_match" {
		t.Errorf("%+v, %v", nothing, failure)
	}
}

func TestAReportSaysWhatWasMeasuredAndClaimsNothingElse(t *testing.T) {
	report, failure := Run(project(t), []Task{retention, {ID: "t2", Question: "What reads the queue?", EvidenceIDs: []string{"ev:queue", "ev:retention"}}}, Options{})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	document := report.JSON().(jsonx.Object)
	same(t, "tasks", at(document, "tasks"), 2.0)
	same(t, "answers", jsonx.Stringify(at(document, "answers"), 0), `{"state":"not_run","reason":"no_provider"}`)
	statement, _ := at(document, "statement").(string)
	for _, said := range []string{"material", "No answer was written", "not a measurement of answer quality"} {
		if !strings.Contains(statement, said) {
			t.Errorf("the statement does not say %q: %s", said, statement)
		}
	}
	arms := at(document, "arms").([]any)
	same(t, "arms", len(arms), 4)
	manual := arms[0]
	same(t, "manual: full recall", at(manual, "summary.tasksWithEveryEvidence"), 2.0)
	same(t, "manual: mean recall", at(manual, "summary.meanEvidenceRecall"), 1.0)
	atlas := arms[2]
	// The second question is about the queue; the retention evidence is not near it.
	same(t, "atlas: recall of the second task", at(atlas, "tasks.1.evidenceRecall"), 0.5)
	same(t, "atlas: what is missing", jsonx.Stringify(at(atlas, "tasks.1.missing"), 0), `["ev:retention"]`)
	same(t, "atlas: tasks with every evidence", at(atlas, "summary.tasksWithEveryEvidence"), 1.0)
	if at(atlas, "tasks.0.answers") != nil {
		t.Error("an answer without a provider")
	}
}

func citing(path string, start, end int) func(agent.Request) (string, error) {
	return func(agent.Request) (string, error) {
		return jsonx.Stringify(jsonx.Object{
			{Key: "answer", Value: "Fourteen days."},
			{Key: "citations", Value: []any{jsonx.Object{{Key: "path", Value: path}, {Key: "start", Value: start}, {Key: "end", Value: end}}}},
		}, 0), nil
	}
}

func TestAnswersAreScoredOnlyWhenAModelIsGivenAndTheReportSaysWhichOne(t *testing.T) {
	fake := &agent.Fake{ID: "fake:scripted", Answer: citing("docs/retention.md", 3, 3)}
	report, failure := Run(project(t), []Task{retention}, Options{Provider: fake, Runs: 3})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	document := report.JSON().(jsonx.Object)
	same(t, "answers", jsonx.Stringify(at(document, "answers"), 0), `{"state":"ran","provider":"fake:scripted","runs":3}`)
	if statement, _ := at(document, "statement").(string); !strings.Contains(statement, "fake:scripted") || !strings.Contains(statement, "3 run") {
		t.Errorf("the statement: %s", statement)
	}
	same(t, "requests", len(fake.Requests), 3*len(Arms))
	for _, entry := range at(document, "arms").([]any) {
		answers := at(entry, "tasks.0.answers")
		same(t, "runs", at(answers, "runs"), 3.0)
		same(t, "cited recall", jsonx.Stringify(at(answers, "citedEvidenceRecall"), 0), `{"mean":1,"min":1,"max":1}`)
		same(t, "citations outside the material", jsonx.Stringify(at(answers, "citationsOutsideMaterial"), 0), `{"mean":0,"min":0,"max":0}`)
		same(t, "unusable", at(answers, "unusable"), 0.0)
	}

	// A citation of a document the answerer was never given counts against the answer.
	fake = &agent.Fake{ID: "fake:scripted", Answer: citing("docs/invented.md", 1, 2)}
	report, _ = Run(project(t), []Task{retention}, Options{Provider: fake})
	answers := at(report.JSON(), "arms.2.tasks.0.answers")
	same(t, "cited recall", at(answers, "citedEvidenceRecall.mean"), 0.0)
	same(t, "outside", at(answers, "citationsOutsideMaterial.mean"), 1.0)

	// An answer that is not what was asked for is counted, not scored.
	fake = &agent.Fake{ID: "fake:scripted", Answer: func(agent.Request) (string, error) { return "Fourteen days, I think.", nil }}
	report, _ = Run(project(t), []Task{retention}, Options{Provider: fake, Runs: 2})
	same(t, "unusable", at(report.JSON(), "arms.0.tasks.0.answers.unusable"), 2.0)

	// The question and the material are inside one data block of the prompt.
	prompt := fake.Requests[0].Prompt
	data, err := query.DataOfBlock(prompt)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the question, as data", at(data, "question"), retention.Question)
	if outside := prompt[:strings.Index(prompt, query.DataOpen)]; strings.Contains(outside, "14 days") || strings.Contains(outside, retention.Question) {
		t.Errorf("text of the project stands outside the data:\n%s", outside)
	}
}

func TestAProviderOnTheNetworkIsNotAskedUnlessAllowed(t *testing.T) {
	fake := &agent.Fake{ID: "fake:remote", Network: true, Answer: citing("docs/retention.md", 3, 3)}
	report, failure := Run(project(t), []Task{retention}, Options{Provider: fake})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	same(t, "answers", jsonx.Stringify(at(report.JSON(), "answers"), 0), `{"state":"not_run","reason":"network_not_allowed"}`)
	same(t, "requests", len(fake.Requests), 0)
}

func TestTasksAreChecked(t *testing.T) {
	parse := func(text string) ([]Task, *core.Failure) {
		value, err := jsonx.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return ParseTasks(value)
	}
	tasks, failure := parse(`[{"id":"q1","question":"Why?","evidenceIds":["ev:a"],"recordIds":["claim:a"]}]`)
	if failure != nil || !reflect.DeepEqual(tasks, []Task{{ID: "q1", Question: "Why?", EvidenceIDs: []string{"ev:a"}, RecordIDs: []string{"claim:a"}}}) {
		t.Errorf("%v, %v", tasks, failure)
	}
	for name, text := range map[string]string{
		"no evidence":    `[{"id":"q1","question":"Why?","evidenceIds":[],"recordIds":[]}]`,
		"no question":    `[{"id":"q1","evidenceIds":["ev:a"],"recordIds":[]}]`,
		"an ID twice":    `[{"id":"q1","question":"Why?","evidenceIds":["ev:a"],"recordIds":[]},{"id":"q1","question":"How?","evidenceIds":["ev:a"],"recordIds":[]}]`,
		"not a list":     `{"id":"q1"}`,
		"something else": `[{"id":"q1","question":"Why?","evidenceIds":["ev:a"],"recordIds":[],"answer":"x"}]`,
	} {
		if _, failure := parse(text); failure == nil || failure.Code != "invalid_tasks" {
			t.Errorf("%s: %v", name, failure)
		}
	}
	// Evidence the index does not hold cannot be found by any arm: the run refuses the task.
	if _, failure := Run(project(t), []Task{{ID: "t", Question: "Why?", EvidenceIDs: []string{"ev:nowhere"}}}, Options{}); failure == nil || failure.Code != "unknown_evidence" {
		t.Errorf("%v", failure)
	}
}

func at(value any, path string) any {
	if marshaler, ok := value.(jsonx.Marshaler); ok {
		value = marshaler.JSON()
	}
	for _, key := range strings.Split(path, ".") {
		switch v := value.(type) {
		case jsonx.Object:
			value, _ = v.Get(key)
		case []any:
			position := int(key[0] - '0')
			if len(key) != 1 || position >= len(v) {
				return nil
			}
			value = v[position]
		default:
			return nil
		}
		if marshaler, ok := value.(jsonx.Marshaler); ok {
			value = marshaler.JSON()
		}
	}
	switch number := value.(type) {
	case int:
		return float64(number)
	}
	return value
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

// The questions of a fixture are written against its ground truth, and measured on the index the
// pipeline built (ADR 0056), whose evidence has IDs of its own. A piece of the truth is held when
// the material holds its document whole, or evidence on the same path whose lines overlap it.
func TestEvidenceOfTheTruthIsFoundByWhereItIsInAnotherIndex(t *testing.T) {
	built := project(t)
	truthIndex := &core.Index{
		Sources: []core.Source{{ID: "src:truth", Adapter: "memory", Description: "T", Availability: "available"}},
		Evidence: []core.Evidence{
			{ID: "ev:truth-retention", Locator: core.Locator{SourceID: "src:truth", Path: "docs/retention.md", Lines: &core.Lines{Start: 2, End: 3}},
				Revision: "r1", ContentHash: core.ContentHashOf("x"), CapturedAt: stamp, Availability: "available"},
			{ID: "ev:truth-elsewhere", Locator: core.Locator{SourceID: "src:truth", Path: "wiki/policy.md"},
				Revision: "r1", ContentHash: core.ContentHashOf("x"), CapturedAt: stamp, Availability: "inaccessible"},
		},
	}
	registry, _ := core.NewTypeRegistry(nil)
	truth, issues := core.BuildGraph(truthIndex, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	built.Truth = truth
	task := Task{ID: "t1", Question: "How long is the retention of backups?", EvidenceIDs: []string{"ev:truth-retention", "ev:truth-elsewhere"}}
	report, failure := Run(built, []Task{task}, Options{})
	if failure != nil {
		t.Fatal(failure.Message)
	}
	held := map[string][][2]string{}
	for _, result := range report.Arms {
		held[result.Arm.Name] = result.Tasks[0].Held
		same(t, result.Arm.Name+": missing", result.Tasks[0].Missing, []string{"ev:truth-elsewhere"})
	}
	same(t, "held", held, map[string][][2]string{
		"manual_reading":  {{"ev:truth-retention", "text"}},
		"unindexed_agent": {{"ev:truth-retention", "text"}},
		"atlas":           {{"ev:truth-retention", "locator"}},
		"atlas_with_text": {{"ev:truth-retention", "text"}},
	})
	// Evidence the truth does not hold is refused, as before.
	if _, failure := Run(built, []Task{{ID: "t", Question: "Why?", EvidenceIDs: []string{"ev:retention"}}}, Options{}); failure == nil || failure.Code != "unknown_evidence" {
		t.Errorf("%v", failure)
	}
}
