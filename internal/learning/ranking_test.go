package learning

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// New questions of one template take turns across topics when importance ties, instead of
// stacking by record ID (educational ranking).
func TestNewQuestionsOfEqualImportancePreferDistinctTopics(t *testing.T) {
	bank := &Bank{}
	bank.hold([]Question{
		{ID: "q:flow-step:aaa", Template: "flow-step", Level: LevelRelationships, Importance: 6, Difficulty: 2,
			EntityIDs: []string{"step:alpha-2", "flow:alpha", "step:alpha-1"}, Areas: []string{"."}},
		{ID: "q:flow-step:aab", Template: "flow-step", Level: LevelRelationships, Importance: 6, Difficulty: 2,
			EntityIDs: []string{"step:alpha-3", "flow:alpha", "step:alpha-2"}, Areas: []string{"."}},
		{ID: "q:flow-step:zzz", Template: "flow-step", Level: LevelRelationships, Importance: 6, Difficulty: 2,
			EntityIDs: []string{"step:beta-2", "flow:beta", "step:beta-1"}, Areas: []string{"."}},
		{ID: "q:term-meaning:t1", Template: "term-meaning", Level: LevelRecognition, Importance: 6, Difficulty: 1,
			EntityIDs: []string{"term:one"}, Areas: []string{"."}},
	})
	next := NextQuestions(bank, &Progress{}, NextRequest{Limit: 4})
	if len(next.Picks) != 4 {
		t.Fatalf("%d picks", len(next.Picks))
	}
	var flowTopics []string
	for _, pick := range next.Picks {
		if pick.Question.Template != "flow-step" {
			continue
		}
		flowTopics = append(flowTopics, topicOf(pick.Question))
	}
	if len(flowTopics) < 2 {
		t.Fatalf("flow topics: %v", flowTopics)
	}
	if flowTopics[0] == flowTopics[1] {
		t.Errorf("the first two flow-step questions are both about %s; topics should take turns when importance ties", flowTopics[0])
	}
	// Importance still comes before diversity: a higher-importance question of a repeated topic
	// is asked before a lower-importance one of a new topic.
	bank.hold([]Question{
		{ID: "q:flow-step:high", Template: "flow-step", Level: LevelRelationships, Importance: 9, Difficulty: 2,
			EntityIDs: []string{"step:alpha-2", "flow:alpha", "step:alpha-1"}, Areas: []string{"."}},
		{ID: "q:flow-step:low", Template: "flow-step", Level: LevelRelationships, Importance: 5, Difficulty: 2,
			EntityIDs: []string{"step:beta-2", "flow:beta", "step:beta-1"}, Areas: []string{"."}},
		{ID: "q:flow-step:mid", Template: "flow-step", Level: LevelRelationships, Importance: 7, Difficulty: 2,
			EntityIDs: []string{"step:alpha-3", "flow:alpha", "step:alpha-2"}, Areas: []string{"."}},
	})
	ranked := NextQuestions(bank, &Progress{}, NextRequest{Limit: 3})
	same(t, "importance before diversity", []string{
		ranked.Picks[0].Question.ID, ranked.Picks[1].Question.ID, ranked.Picks[2].Question.ID,
	}, []string{"q:flow-step:high", "q:flow-step:mid", "q:flow-step:low"})
}

// Interactions (connection) come before impact (change-reaches) so a newcomer traces the map
// before troubleshooting what a change reaches.
func TestAskOrderPutsInteractionsBeforeImpact(t *testing.T) {
	if orderOf("connection") >= orderOf("change-reaches") {
		t.Errorf("connection is at %d, change-reaches at %d; interactions should come first",
			orderOf("connection"), orderOf("change-reaches"))
	}
	if orderOf("flow-step") >= orderOf("connection") {
		t.Errorf("flow-step (%d) should stay ahead of connection (%d)", orderOf("flow-step"), orderOf("connection"))
	}
}

// Earlier steps of a flow weigh more: they are prerequisites for later ones.
func TestEarlierFlowStepsWeighMoreThanLaterOnes(t *testing.T) {
	bank := bankOf(t, mapWorld())
	importance := map[string]int{}
	for _, question := range questionsOf(bank, "flow-step") {
		step := ""
		for _, given := range question.Given {
			if given.Label == "Step" {
				step = given.EntityID
			}
		}
		if step == "" {
			t.Fatalf("%s has no step", question.ID)
		}
		importance[step] = question.Importance
	}
	if importance["step:order-1"] <= importance["step:order-4"] {
		t.Errorf("the first step weighs no more than a late one: %v", importance)
	}
}

// A part a confirmed risk affects weighs more than one of the same shape with no ops signal.
func TestARiskSubjectWeighsMoreThanAPeer(t *testing.T) {
	index := world()
	index.Evidence = append(index.Evidence, evidence("ev:risk-api", "src:repo"))
	index.Relationships = append(index.Relationships,
		edge("rel:risk-api", "affects", "risk:leak", "svc:api", core.ConfirmedFact, "ev:risk-api"))
	bank := bankOf(t, index)
	importance := map[string]int{}
	for _, question := range questionsOf(bank, "connection") {
		if len(question.EntityIDs) > 0 {
			importance[question.EntityIDs[0]] = question.Importance
		}
	}
	// Billing and search both depend on the store; API is named by a risk. The connection
	// importance is from+to, so compare questions that start from each.
	fromImportance := map[string]int{}
	for _, question := range questionsOf(bank, "connection") {
		fromImportance[question.EntityIDs[0]] = max(fromImportance[question.EntityIDs[0]], question.Importance)
	}
	if fromImportance["svc:api"] <= fromImportance["svc:billing"] {
		t.Errorf("API named by a risk weighs no more than billing: %v", fromImportance)
	}
}

// A Terraform variable (configuration) with only a comment is trivia unless a decision, proposal
// or disagreement also names it.
func TestABareConfigurationCommentIsNotAsked(t *testing.T) {
	index := commentWorld()
	index.Evidence = append(index.Evidence,
		evidence("ev:cfg", "src:repo"), evidence("ev:c-cfg", "src:repo"),
		evidence("ev:cfg2", "src:repo"), evidence("ev:c-cfg2", "src:repo"), evidence("ev:dec-cfg2", "src:repo"))
	extractor := core.Asserter{Kind: "extractor", ID: "terraform"}
	comment := func(id, subject, statement, evidenceID string) core.Claim {
		c := claim(id, core.Inference, statement, []string{subject}, evidenceID)
		c.AssertedBy = extractor
		return c
	}
	index.Entities = append(index.Entities,
		entity("cfg:idle", "configuration", "idle_timeout", "idle_timeout of the gateway.", core.ConfirmedFact, "ev:cfg"),
		entity("cfg:kept", "configuration", "retention_period", "retention_period of the database.", core.ConfirmedFact, "ev:cfg2"),
		entity("dec:retention-period", "decision", "Retention period", "Keep backups for two weeks.", core.ConfirmedDecision, "ev:dec-cfg2"),
	)
	index.Claims = append(index.Claims,
		comment("claim:cfg:idle/comment", "cfg:idle", "A comment on idle_timeout says: Leave it at 30 because the probe retries twice.", "ev:c-cfg"),
		comment("claim:cfg:kept/comment", "cfg:kept", "A comment on retention_period says: Two weeks because REQ-1 requires a restore window.", "ev:c-cfg2"),
		claim("claim:cfg-kept-decided", core.ConfirmedDecision, "Keep backups for two weeks.", []string{"cfg:kept", "dec:retention-period"}, "ev:dec-cfg2", "ev:cfg2"),
	)
	bank := bankOf(t, index)
	about := map[string]bool{}
	for _, question := range questionsOf(bank, "comment-reason") {
		about[question.EntityIDs[0]] = true
	}
	if about["cfg:idle"] {
		t.Error("a configuration with only a comment is asked about")
	}
	if !about["cfg:kept"] {
		t.Error("a configuration a decision also names is not asked about")
	}
	if !about["svc:db"] {
		t.Error("a non-configuration comment was dropped")
	}
}

// Evidence that can be read adds a little weight: a claim with more of it is not ordered by ID alone.
func TestReadableEvidenceAddsWeight(t *testing.T) {
	index := world()
	index.Evidence = append(index.Evidence, evidence("ev:api-2", "src:repo"), evidence("ev:api-3", "src:repo"))
	for i := range index.Entities {
		if index.Entities[i].ID == "svc:api" {
			index.Entities[i].EvidenceIDs = append(index.Entities[i].EvidenceIDs, "ev:api-2", "ev:api-3")
		}
	}
	bank := bankOf(t, index)
	fromImportance := map[string]int{}
	for _, question := range questionsOf(bank, "connection") {
		fromImportance[question.EntityIDs[0]] = max(fromImportance[question.EntityIDs[0]], question.Importance)
	}
	if fromImportance["svc:api"] <= fromImportance["svc:billing"] {
		t.Errorf("API with three pieces of evidence weighs no more than billing: %v", fromImportance)
	}
}

// topicOf names the educational topic of a question for diversity.
func TestTopicOfNamesTheFlowNotTheStep(t *testing.T) {
	question := &Question{
		Template:  "flow-step",
		EntityIDs: []string{"flow:docs/a.md:1/step-2@abc", "flow:docs/a.md:1@def", "flow:docs/a.md:1/step-1@ghi"},
	}
	if got := topicOf(question); got != "flow:docs/a.md:1@def" {
		t.Errorf("topicOf = %q", got)
	}
	if got := topicOf(&Question{Template: "connection", EntityIDs: []string{"svc:api", "svc:db"}}); got != "svc:api" {
		t.Errorf("connection topic = %q", got)
	}
	if strings.Contains(topicOf(question), "/step-") {
		t.Error("a step was taken for the topic of a flow")
	}
}

// Changing record IDs must not materially alter topic selection when importance ties: topics
// still take turns; only the last tie-break (question ID) may move within a topic.
func TestRenamingQuestionIDsDoesNotChangeTopicOrder(t *testing.T) {
	makeBank := func(ids [3]string) *Bank {
		bank := &Bank{}
		bank.hold([]Question{
			{ID: ids[0], Template: "flow-step", Level: LevelRelationships, Importance: 6, Difficulty: 2,
				EntityIDs: []string{"step:alpha-2", "flow:alpha", "step:alpha-1"}, Areas: []string{"."}},
			{ID: ids[1], Template: "flow-step", Level: LevelRelationships, Importance: 6, Difficulty: 2,
				EntityIDs: []string{"step:alpha-3", "flow:alpha", "step:alpha-2"}, Areas: []string{"."}},
			{ID: ids[2], Template: "flow-step", Level: LevelRelationships, Importance: 6, Difficulty: 2,
				EntityIDs: []string{"step:beta-2", "flow:beta", "step:beta-1"}, Areas: []string{"."}},
		})
		return bank
	}
	first := NextQuestions(makeBank([3]string{"q:a", "q:b", "q:c"}), &Progress{}, NextRequest{Limit: 3})
	renamed := NextQuestions(makeBank([3]string{"q:zzz", "q:yyy", "q:xxx"}), &Progress{}, NextRequest{Limit: 3})
	topics := func(next Next) []string {
		var out []string
		for _, pick := range next.Picks {
			out = append(out, topicOf(pick.Question))
		}
		return out
	}
	same(t, "topic order after ID rename", topics(renamed), topics(first))
	if topics(first)[0] == topics(first)[1] {
		t.Errorf("topics did not take turns: %v", topics(first))
	}
}

// Transfer scenario (not recall): a newcomer who can follow the retention decision is next
// asked how parts connect and what a change to the decided database reaches — applying the
// map — rather than only naming a term. Many low-value configuration comments stay out of the
// bank (trivia gate); missing rationale stays unasked.
func TestTransferScenarioPrefersImpactOverTriviaRecall(t *testing.T) {
	index := world()
	index.Evidence = append(index.Evidence,
		evidence("ev:cfg-a", "src:repo"), evidence("ev:c-cfg-a", "src:repo"),
		evidence("ev:cfg-b", "src:repo"), evidence("ev:c-cfg-b", "src:repo"),
		evidence("ev:cfg-c", "src:repo"), evidence("ev:c-cfg-c", "src:repo"),
	)
	extractor := core.Asserter{Kind: "extractor", ID: "terraform"}
	comment := func(id, subject, statement, evidenceID string) core.Claim {
		c := claim(id, core.Inference, statement, []string{subject}, evidenceID)
		c.AssertedBy = extractor
		return c
	}
	index.Entities = append(index.Entities,
		entity("cfg:idle", "configuration", "idle_timeout", "idle_timeout.", core.ConfirmedFact, "ev:cfg-a"),
		entity("cfg:probe", "configuration", "probe_interval", "probe_interval.", core.ConfirmedFact, "ev:cfg-b"),
		entity("cfg:batch", "configuration", "batch_size", "batch_size.", core.ConfirmedFact, "ev:cfg-c"),
	)
	index.Claims = append(index.Claims,
		comment("claim:cfg:idle/comment", "cfg:idle", "A comment on idle_timeout says: Leave at 30.", "ev:c-cfg-a"),
		comment("claim:cfg:probe/comment", "cfg:probe", "A comment on probe_interval says: Match the LB.", "ev:c-cfg-b"),
		comment("claim:cfg:batch/comment", "cfg:batch", "A comment on batch_size says: Keep small.", "ev:c-cfg-c"),
	)
	bank := bankOf(t, index)
	for _, question := range questionsOf(bank, "comment-reason") {
		if strings.HasPrefix(question.EntityIDs[0], "cfg:") {
			t.Errorf("trivia about %s entered the bank", question.EntityIDs[0])
		}
	}
	// Transfer: change-reaches about the database the retention decision names.
	foundImpact := false
	for _, question := range questionsOf(bank, "change-reaches") {
		if question.EntityIDs[0] == "svc:db" {
			foundImpact = true
			if question.Level != LevelImpact {
				t.Errorf("%s is not impact: %s", question.ID, question.Level)
			}
		}
	}
	if !foundImpact {
		t.Error("no change-reaches question about the database decided by retention (transfer)")
	}
	intro := NextQuestions(bank, &Progress{}, NextRequest{Limit: IntroQuestions, Set: SetIntro})
	var templates []string
	for _, pick := range intro.Picks {
		templates = append(templates, pick.Question.Template)
	}
	conn, impact := -1, -1
	for i, name := range templates {
		if name == "connection" && conn < 0 {
			conn = i
		}
		if name == "change-reaches" && impact < 0 {
			impact = i
		}
	}
	if conn < 0 || impact < 0 || conn > impact {
		t.Errorf("intro should ask connection then change-reaches (transfer after map): %v", templates)
	}
	for _, name := range templates {
		if name == "comment-reason" && strings.Contains(name, "cfg") {
			t.Errorf("intro asked configuration trivia: %v", templates)
		}
	}
}
