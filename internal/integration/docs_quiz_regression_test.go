package integration

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/learning"
	"github.com/toshipon/context-atlas/internal/storage"
	wikiplan "github.com/toshipon/context-atlas/internal/wiki"
)

// Docs + quiz regression fixtures after ADR 0153 (educational ranking) and wiki topic coverage
// (#119 / #120 on main). Pins lock current behaviour on existing synthetic fixtures: they are
// not a claim that quality improved, only that the measured shape does not drift without a
// deliberate change. Soft latency ceilings are logged; they fail only when wildly off so CI
// load does not flake.

// indexedRegressionFixture indexes a fixture with its config and builds a graph that knows the
// domains that configuration turns on (sections, guide, features).
func indexedRegressionFixture(t *testing.T, fixture, config string) (*core.Index, *core.Graph) {
	t.Helper()
	directory := copyFixture(t, fixture, config)
	code := cli.Main([]string{"index"}, cli.IO{
		Cwd: directory, Getenv: configHome(t), Stdout: func(string) {}, Stderr: func(string) {},
		Now: func() string { return generatedAt }, Catalog: cli.BuiltInDomains, Build: func() string { return "regression" },
	})
	if code != 0 {
		t.Fatalf("atlas index of %s exited %d", fixture, code)
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	var definitions []*core.DomainDefinition
	for _, entry := range cli.BuiltInDomains {
		if len(entry.ForAdapters) == 0 {
			definitions = append(definitions, entry.New().Domain.Definition)
		}
	}
	definitions = append(definitions,
		domaindocs.SectionsDomain(nil).Definition,
		domaindocs.GuideDomain(nil).Definition,
		domainfeatures.Domain().Definition,
	)
	registry, failure := core.NewTypeRegistry(definitions)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues[0].Message)
	}
	return index, graph
}

func topicStatuses(facts jsonx.Object, key string) map[string]string {
	value, _ := facts.Get(key)
	arr, _ := value.([]any)
	out := map[string]string{}
	for _, item := range arr {
		object, _ := item.(jsonx.Object)
		id, _ := object.Get("id")
		status, _ := object.Get("status")
		idText, _ := id.(string)
		statusText, _ := status.(string)
		if idText != "" {
			out[idText] = statusText
		}
	}
	return out
}

func factLen(facts jsonx.Object, key string) int {
	value, _ := facts.Get(key)
	arr, _ := value.([]any)
	return len(arr)
}

// Big-picture: quiz educational ranking (intro mix, levels, early distinct flows) and wiki
// topic coverage on overview/architecture without flooding overview records.
func TestDocsQuizRegressionBigPicture(t *testing.T) {
	start := time.Now()
	index, graph := indexedRegressionFixture(t, bigPictureFixture, bigPictureConfig)
	indexMs := time.Since(start).Milliseconds()

	start = time.Now()
	bank := learning.Generate(index, graph, learningKey)
	genMs := time.Since(start).Milliseconds()
	start = time.Now()
	intro := learning.NextQuestions(bank, &learning.Progress{}, learning.NextRequest{
		Limit: learning.IntroQuestions, Set: learning.SetIntro,
	})
	selMs := time.Since(start).Milliseconds()
	t.Logf("latency index=%dms generate=%dms select=%dms (soft ceilings 30s/500ms/50ms)", indexMs, genMs, selMs)
	if genMs > 500 {
		t.Errorf("learning.Generate took %dms; expected under 500ms on this fixture", genMs)
	}
	if selMs > 50 {
		t.Errorf("NextQuestions took %dms; expected under 50ms", selMs)
	}

	same(t, "bank total", bank.Total, 103)
	templates, levels := map[string]int{}, map[string]int{}
	for i := range bank.Questions {
		templates[bank.Questions[i].Template]++
		levels[bank.Questions[i].Level]++
	}
	same(t, "templates", templates, map[string]int{
		"flow-step": 52, "connection": 25, "term-meaning": 10,
		"change-reaches": 8, "decision-context": 5, "role-part": 3,
	})
	same(t, "levels", levels, map[string]int{
		learning.LevelRelationships: 80, learning.LevelRecognition: 10,
		learning.LevelImpact: 8, learning.LevelRationale: 5,
	})
	same(t, "notAsked", bank.NotAsked, learning.NotAsked{Unknown: 126, Inference: 318})

	var introTemplates []string
	var flowNames []string
	var flowImportance []int
	for _, pick := range intro.Picks {
		introTemplates = append(introTemplates, pick.Question.Template)
		if pick.Question.Template != "flow-step" {
			continue
		}
		flowImportance = append(flowImportance, pick.Question.Importance)
		for _, given := range pick.Question.Given {
			if given.Label == "Flow" {
				flowNames = append(flowNames, given.Text)
			}
		}
	}
	same(t, "intro templates", introTemplates, []string{
		"flow-step", "term-meaning", "role-part", "decision-context",
		"connection", "change-reaches",
		"flow-step", "term-meaning", "role-part", "decision-context",
	})
	// Interactions before troubleshooting (ADR 0153).
	if slices.Index(introTemplates, "connection") > slices.Index(introTemplates, "change-reaches") {
		t.Errorf("connection should come before change-reaches in intro: %v", introTemplates)
	}
	// Topic diversity: the first two flow-steps are distinct flows; early steps weigh above the
	// shared map weight of 6.
	if len(flowNames) < 2 || flowNames[0] == flowNames[1] {
		t.Errorf("first flow-steps should be distinct topics, got %v", flowNames)
	}
	if len(flowImportance) == 0 || flowImportance[0] < 9 {
		t.Errorf("first flow-step importance = %v, want early-step weight ≥ 9", flowImportance)
	}

	// Evidence correctness: every intro question rests on confirmed, readable evidence.
	for _, pick := range intro.Picks {
		question := pick.Question
		if len(question.RecordIDs) == 0 || len(question.EvidenceIDs) == 0 {
			t.Errorf("%s lacks records or evidence", question.ID)
		}
		for _, evidenceID := range question.EvidenceIDs {
			if resolved := graph.Evidence(evidenceID); resolved == nil || resolved.Availability != "available" {
				t.Errorf("%s cites unreadable %s", question.ID, evidenceID)
			}
		}
	}

	plan := wikiplan.Build(index, graph, components.Of(index, graph, components.Options{}), wikiplan.Options{})
	sources := map[string]bool{}
	for _, source := range index.Sources {
		sources[source.ID] = true
	}
	var overviewFacts, architectureFacts jsonx.Object
	for _, task := range wikiplan.Tasks(plan, nil, graph, sources) {
		switch task.Subject {
		case wikiplan.KindOverview:
			overviewFacts = task.Facts
		case wikiplan.KindArchitecture:
			architectureFacts = task.Facts
		}
	}
	if overviewFacts == nil || architectureFacts == nil {
		t.Fatal("missing overview or architecture summarize task")
	}
	same(t, "overview topics", topicStatuses(overviewFacts, "topics"), map[string]string{
		wikiplan.TopicPurpose: "covered", wikiplan.TopicUsers: "covered", wikiplan.TopicFeatures: "covered",
		wikiplan.TopicArchitecture: "covered", wikiplan.TopicRationale: "covered", wikiplan.TopicImplementation: "missing",
	})
	same(t, "architecture topics", topicStatuses(architectureFacts, "topics"), map[string]string{
		wikiplan.TopicArchitecture: "covered", wikiplan.TopicResponsibilities: "missing", wikiplan.TopicDependencies: "missing",
		wikiplan.TopicRationale: "covered", wikiplan.TopicImplementation: "missing",
	})
	// Big-picture has no decided_by chains into wiki facts yet (documented limitation).
	same(t, "overview traces", factLen(overviewFacts, "traces"), 0)
	same(t, "overview disputes", factLen(overviewFacts, "disputes"), 0)

	overviewRecords, overviewEvidence := 0, 0
	for _, page := range plan.Pages {
		if page.Kind == wikiplan.KindOverview {
			overviewRecords, overviewEvidence = len(page.Records), len(page.Evidence)
		}
	}
	// Lean overview: projects + feature pages + overview sections — not every requirement/decision.
	same(t, "overview page records", overviewRecords, 18)
	if overviewEvidence > 40 {
		t.Errorf("overview page evidence %d exceeds maxPageEvidence 40", overviewEvidence)
	}
	if len(plan.Pages) < 20 || len(plan.Pages) > 40 {
		t.Errorf("wiki pages = %d, want a multi-page plan around the golden 31", len(plan.Pages))
	}

	// Redundancy: intro must not stack multiple flow-steps of one flow.
	flowCounts := map[string]int{}
	for _, pick := range intro.Picks {
		if pick.Question.Template != "flow-step" {
			continue
		}
		for _, id := range pick.Question.EntityIDs {
			if strings.HasPrefix(id, "flow:") && !strings.Contains(id, "/step-") {
				flowCounts[id]++
			}
		}
	}
	for topic, n := range flowCounts {
		if n > 1 {
			t.Errorf("intro asks %d flow-steps about %s; topic diversity should interleave", n, topic)
		}
	}
}

// Azure: trivia filter shrinks comment-reason; intro puts connection before change-reaches.
func TestDocsQuizRegressionAzure(t *testing.T) {
	index, graph := indexedRegressionFixture(t, azureFixture, azureConfig)
	start := time.Now()
	bank := learning.Generate(index, graph, learningKey)
	genMs := time.Since(start).Milliseconds()
	t.Logf("azure generate=%dms", genMs)
	intro := learning.NextQuestions(bank, &learning.Progress{}, learning.NextRequest{
		Limit: learning.IntroQuestions, Set: learning.SetIntro,
	})

	same(t, "bank total", bank.Total, 19)
	templates := map[string]int{}
	levels := map[string]int{}
	for i := range bank.Questions {
		templates[bank.Questions[i].Template]++
		levels[bank.Questions[i].Level]++
	}
	same(t, "templates", templates, map[string]int{"connection": 11, "change-reaches": 5, "comment-reason": 3})
	same(t, "levels", levels, map[string]int{
		learning.LevelRelationships: 11, learning.LevelImpact: 5, learning.LevelRationale: 3,
	})

	var introTemplates []string
	for _, pick := range intro.Picks {
		introTemplates = append(introTemplates, pick.Question.Template)
	}
	same(t, "intro templates", introTemplates, []string{
		"comment-reason", "connection", "change-reaches",
		"comment-reason", "connection", "change-reaches",
		"comment-reason", "connection", "change-reaches", "connection",
	})
	if slices.Index(introTemplates, "connection") > slices.Index(introTemplates, "change-reaches") {
		t.Errorf("connection should precede change-reaches: %v", introTemplates)
	}

	// Quiz relevance: remaining comment-reason questions name resources with design/ops signal,
	// not a flood of bare configuration variables.
	for _, question := range questionsOfTemplates(bank, "comment-reason") {
		if len(question.EntityIDs) == 0 {
			t.Errorf("%s has no entity", question.ID)
			continue
		}
		entity := graph.Entity(question.EntityIDs[0])
		if entity != nil && graph.CoreTypeOf(entity.Type) == "configuration" {
			t.Errorf("%s still asks about bare configuration %s", question.ID, entity.ID)
		}
	}
}

// AWS built index: cross-source ADR/requirement/code links surface as traces; a conflict is a
// dispute; quiz keeps proposal/conflict with standing.
func TestDocsQuizRegressionAwsTracesAndStanding(t *testing.T) {
	index, graph := indexedRegressionFixture(t, awsFixture, initConfig)
	bank := learning.Generate(index, graph, learningKey)
	same(t, "bank total", bank.Total, 5)
	templates := map[string]int{}
	for i := range bank.Questions {
		templates[bank.Questions[i].Template]++
	}
	same(t, "templates", templates, map[string]int{
		"decision-context": 2, "setting-source": 1, "conflict-subject": 1, "proposal-change": 1,
	})
	intro := learning.NextQuestions(bank, &learning.Progress{}, learning.NextRequest{
		Limit: learning.IntroQuestions, Set: learning.SetIntro,
	})
	var introTemplates []string
	for _, pick := range intro.Picks {
		introTemplates = append(introTemplates, pick.Question.Template)
	}
	same(t, "intro templates", introTemplates, []string{
		"decision-context", "setting-source", "conflict-subject", "proposal-change", "decision-context",
	})

	plan := wikiplan.Build(index, graph, components.Of(index, graph, components.Options{}), wikiplan.Options{})
	sources := map[string]bool{}
	for _, source := range index.Sources {
		sources[source.ID] = true
	}
	tasks := wikiplan.Tasks(plan, nil, graph, sources)
	var overviewFacts jsonx.Object
	for i := range tasks {
		if tasks[i].Subject == wikiplan.KindOverview {
			overviewFacts = tasks[i].Facts
			break
		}
	}
	if overviewFacts == nil {
		t.Fatal("no overview task")
	}
	same(t, "overview topics", topicStatuses(overviewFacts, "topics"), map[string]string{
		wikiplan.TopicPurpose: "covered", wikiplan.TopicUsers: "missing", wikiplan.TopicFeatures: "missing",
		wikiplan.TopicArchitecture: "covered", wikiplan.TopicRationale: "covered", wikiplan.TopicImplementation: "covered",
	})
	if factLen(overviewFacts, "traces") < 1 {
		t.Error("aws overview should list requirement→decision→setting traces")
	}
	if factLen(overviewFacts, "disputes") < 1 {
		t.Error("aws overview should list unresolved disputes")
	}
}

// Variable-files: ADR/issue about a setting — traces and disputes without inventing a side.
func TestDocsQuizRegressionVariableFiles(t *testing.T) {
	index, graph := indexedRegressionFixture(t, variableFilesFixture, variableFilesConfig)
	bank := learning.Generate(index, graph, learningKey)
	same(t, "bank total", bank.Total, 2)
	templates := map[string]int{}
	levels := map[string]int{}
	for i := range bank.Questions {
		templates[bank.Questions[i].Template]++
		levels[bank.Questions[i].Level]++
	}
	same(t, "templates", templates, map[string]int{"conflict-subject": 1, "proposal-change": 1})
	same(t, "levels", levels, map[string]int{learning.LevelImpact: 1, learning.LevelRationale: 1})

	plan := wikiplan.Build(index, graph, components.Of(index, graph, components.Options{}), wikiplan.Options{})
	sources := map[string]bool{}
	for _, source := range index.Sources {
		sources[source.ID] = true
	}
	var overviewFacts jsonx.Object
	for _, task := range wikiplan.Tasks(plan, nil, graph, sources) {
		if task.Subject == wikiplan.KindOverview {
			overviewFacts = task.Facts
			break
		}
	}
	if factLen(overviewFacts, "traces") < 1 || factLen(overviewFacts, "disputes") < 1 {
		t.Errorf("variable-files overview traces=%d disputes=%d, want both ≥ 1",
			factLen(overviewFacts, "traces"), factLen(overviewFacts, "disputes"))
	}
}

func questionsOfTemplates(bank *learning.Bank, template string) []*learning.Question {
	var out []*learning.Question
	for i := range bank.Questions {
		if bank.Questions[i].Template == template {
			out = append(out, &bank.Questions[i])
		}
	}
	return out
}
