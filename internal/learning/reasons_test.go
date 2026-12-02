package learning

import (
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// reasonWorld is world with what ADR 0066 asks about, with its standing: an issue that proposes
// another value for the database, a document that disagrees with it. And a directory that
// contains things and does nothing.
func reasonWorld() *core.Index {
	index := world()
	issue := evidence("ev:issue", "src:repo")
	issue.Locator.Path = "issues/7.json"
	index.Evidence = append(index.Evidence, issue, evidence("ev:runbook", "src:repo"), evidence("ev:dir", "src:repo"))
	index.Entities = append(index.Entities,
		entity("issue:7", "issue", "Issue 7", "Raise the retention to 35 days.", core.ConfirmedFact, "ev:issue"),
		entity("doc:runbook", "constraint", "Runbook", "How to restore the database.", core.ConfirmedFact, "ev:runbook"),
		entity("dir:infra", "component", "infra", "A directory.", core.ConfirmedFact, "ev:dir"),
	)
	index.Relationships = append(index.Relationships,
		edge("rel:issue-db", "affects", "issue:7", "svc:db", core.Proposal, "ev:issue"),
		edge("rel:runbook-db", "contradicts", "doc:runbook", "svc:db", core.Conflict, "ev:runbook", "ev:db"),
		edge("rel:queue-in-dir", "part_of", "svc:queue", "dir:infra", core.ConfirmedFact, "ev:dir"),
	)
	index.Claims = append(index.Claims,
		claim("claim:issue-asks", core.Proposal, "Issue 7 asks for 35 days and is not closed; 14 are set.", []string{"svc:db", "issue:7"}, "ev:issue", "ev:db"),
		claim("claim:runbook-says", core.Conflict, "The runbook says 7 days; 14 are set.", []string{"svc:db"}, "ev:runbook", "ev:db"),
	)
	return index
}

func onlyQuestion(t *testing.T, bank *Bank, template string) *Question {
	t.Helper()
	found := questionsOf(bank, template)
	if len(found) != 1 {
		t.Fatalf("%d %s questions, want 1", len(found), template)
	}
	return found[0]
}

// "Why 14 days?": the reason a decision record gives for what it decided is asked, in its own
// words, with what it decided and what it is about. The wrong answers are other reasons of the
// project, never one tied to the decision or to what it is about.
func TestTheReasonADecisionRecordGivesIsAsked(t *testing.T) {
	bank := bankOf(t, world())
	question := about(t, bank, "decision-context", "claim:retention-context")
	same(t, "level", question.Level, LevelRationale)
	same(t, "what it rests on", question.RecordIDs, []string{"claim:retention-context", "claim:retention-decided", "claim:retention-why"})
	same(t, "what it shows", question.Given, []Given{
		{Label: "Decision record", Text: "Retention decision", EntityID: "dec:retention"},
		{Label: "Decision", Text: "Keep backups for 14 days."},
		{Label: "About", Text: "Database", EntityID: "svc:db"},
	})
	same(t, "the answer", correctOption(question).Text, "REQ-1 requires two weeks of backups so that a restore is possible.")
	texts := map[string]bool{}
	for _, option := range question.Options {
		texts[option.Text] = true
		if strings.HasPrefix(option.Text, "Context:") {
			t.Errorf("an option is %q", option.Text)
		}
	}
	// REQ-1 justifies the decision: what it says is no wrong reason. The other reasons are.
	same(t, "the options", texts, map[string]bool{
		"REQ-1 requires two weeks of backups so that a restore is possible.": true,
		"one replica went down during a deploy and the API stopped.":         true,
		"Pages must load in under two seconds for a buyer.":                  true,
		"A leaked key would expose every order to anyone.":                   true,
	})
	if question.Objective == "" || question.Matters == "" {
		t.Errorf("no objective or no reason it matters: %q / %q", question.Objective, question.Matters)
	}
}

// A reason too short to say anything, or far longer than the right one, is not offered.
func TestAReasonOfTheWrongLengthIsNotOffered(t *testing.T) {
	index := world()
	for i := range index.Entities {
		switch index.Entities[i].ID {
		case "req:latency":
			index.Entities[i].Description = "Speed."
		case "risk:leak":
			index.Entities[i].Description = strings.Repeat("a leaked key would expose every order to anyone who reads the logs and ", 3)
		}
	}
	for _, question := range questionsOf(bankOf(t, index), "decision-context") {
		for _, option := range question.Options {
			if option.Text == "Speed." || strings.HasPrefix(option.Text, "A leaked key") {
				t.Errorf("%s offers %q", question.ID, option.Text)
			}
		}
	}
}

// "What changes if issue 7 goes through, and is it still a proposal?": what a proposal asks to
// change, with its standing said in the question, resting on the proposal records alone (ADR 0066).
func TestAProposalIsAskedForWhatItAsksWithItsStanding(t *testing.T) {
	bank := bankOf(t, reasonWorld())
	question := onlyQuestion(t, bank, "proposal-change")
	same(t, "level", question.Level, LevelImpact)
	same(t, "what it shows", []string{question.Given[0].EntityID, question.Given[1].Text}, []string{"issue:7", "Issue 7 asks for 35 days and is not closed; 14 are set."})
	same(t, "the answer", correctOption(question).EntityID, "svc:db")
	same(t, "what it rests on", question.RecordIDs, []string{"claim:issue-asks", "rel:issue-db"})
	if !strings.Contains(question.Prompt, "still a proposal") || !strings.Contains(question.Explanation, "not as a decision") {
		t.Errorf("it does not say that the proposal is not decided: %q / %q", question.Prompt, question.Explanation)
	}
	for _, id := range optionEntities(question) {
		if id == "doc:runbook" {
			t.Errorf("%s is tied to the database by a record and is offered as not changed", id)
		}
	}
}

// "Where do the runbook and the settings disagree?": what a disagreement is about, never which
// side is right.
func TestAConflictIsAskedForWhatItIsAboutWithItsStanding(t *testing.T) {
	bank := bankOf(t, reasonWorld())
	question := onlyQuestion(t, bank, "conflict-subject")
	same(t, "level", question.Level, LevelRationale)
	same(t, "what it shows", []string{question.Given[0].EntityID, question.Given[1].Text}, []string{"doc:runbook", "The runbook says 7 days; 14 are set."})
	same(t, "the answer", correctOption(question).EntityID, "svc:db")
	same(t, "what it rests on", question.RecordIDs, []string{"claim:runbook-says", "rel:runbook-db"})
	// What it rests on is not also listed as what is not asked about.
	for _, caveat := range question.Caveats {
		if slices.Contains(question.RecordIDs, caveat.RecordID) {
			t.Errorf("%s lists %s, which it rests on, as a caveat", question.ID, caveat.RecordID)
		}
	}
	if !strings.Contains(question.Prompt, "disagree") || !strings.Contains(question.Explanation, "Neither side is called right") {
		t.Errorf("it does not say that the sources disagree and neither is right: %q / %q", question.Prompt, question.Explanation)
	}
}

// ADR 0066 changes ADR 0012 for these two only: a proposal or a conflict is asked about with its
// standing, by the two templates that say it, resting on a claim and an edge of that standing
// that tie the same two entities; no other question rests on one, and nothing unknown or inferred
// is asked about but what a comment says.
func TestAProposalOrAConflictIsAskedOnlyWithItsStanding(t *testing.T) {
	index := reasonWorld()
	// A proposal with no edge of its standing beside it, and a conflict with none.
	index.Claims = append(index.Claims,
		claim("claim:lone-proposal", core.Proposal, "Move the queue to another region.", []string{"svc:queue", "issue:7"}, "ev:issue"),
		claim("claim:lone-conflict", core.Conflict, "Two documents give the cache different sizes.", []string{"svc:cache"}, "ev:cache"),
	)
	statuses := map[string]string{}
	for i := range index.Relationships {
		statuses[index.Relationships[i].ID] = index.Relationships[i].Status
	}
	for i := range index.Claims {
		statuses[index.Claims[i].ID] = index.Claims[i].Status
	}
	standing := map[string]string{"proposal-change": core.Proposal, "conflict-subject": core.Conflict}
	asked := map[string]int{}
	for _, question := range bankOf(t, index).Questions {
		for _, id := range question.RecordIDs {
			status, ok := statuses[id]
			if !ok || status == core.ConfirmedFact || status == core.ConfirmedDecision {
				continue
			}
			if standing[question.Template] != status {
				t.Errorf("%s (%s) rests on %s, which is %s", question.ID, question.Template, id, status)
			}
			asked[question.Template]++
		}
		if want, ok := standing[question.Template]; ok && len(question.RecordIDs) != 2 {
			t.Errorf("%s rests on %v, want a claim and an edge that are %s", question.ID, question.RecordIDs, want)
		}
		for _, id := range []string{"claim:lone-proposal", "claim:lone-conflict"} {
			if slices.Contains(question.RecordIDs, id) {
				t.Errorf("%s rests on %s, which no edge of its standing backs", question.ID, id)
			}
		}
	}
	same(t, "records of a standing asked about", asked, map[string]int{"proposal-change": 2, "conflict-subject": 2})
}

// What reaches a directory only by being in it is where it is, not what a change to it does.
func TestImpactIsNotAskedWhereOnlyContainmentLeads(t *testing.T) {
	for _, question := range questionsOf(bankOf(t, reasonWorld()), "change-reaches") {
		if question.EntityIDs[0] == "dir:infra" {
			t.Errorf("%s asks what a change to a directory reaches", question.ID)
		}
	}
}

// A question names the directories of the documents its evidence is in.
func TestAQuestionNamesTheAreasOfItsEvidence(t *testing.T) {
	bank := bankOf(t, reasonWorld())
	same(t, "the areas of the reason", about(t, bank, "decision-context", "claim:retention-context").Areas, []string{"docs"})
	same(t, "the areas of the proposal", onlyQuestion(t, bank, "proposal-change").Areas, []string{"docs", "issues"})
}

// New questions take turns by template in AskOrder: one of each, in that order, before a second
// of any (ADR 0090).
func TestTheTemplatesTakeTurns(t *testing.T) {
	bank := bankOf(t, reasonWorld())
	picks := NextQuestions(bank, &Progress{}, NextRequest{Limit: len(bank.Questions)}).Picks
	if len(picks) != len(bank.Questions) {
		t.Fatalf("%d picks of %d", len(picks), len(bank.Questions))
	}
	templates := map[string]bool{}
	for _, question := range bank.Questions {
		templates[question.Template] = true
	}
	for i := 1; i < len(templates); i++ {
		if orderOf(picks[i-1].Question.Template) >= orderOf(picks[i].Question.Template) {
			t.Errorf("round one: %s before %s", picks[i-1].Question.Template, picks[i].Question.Template)
		}
	}
	// Within a template the most important is asked first.
	last := map[string]*Question{}
	for _, pick := range picks {
		if before := last[pick.Question.Template]; before != nil && before.Importance < pick.Question.Importance {
			t.Errorf("%s (%d) is asked before %s (%d)", before.ID, before.Importance, pick.Question.ID, pick.Question.Importance)
		}
		last[pick.Question.Template] = pick.Question
	}
}

// The set to start with: ten at most, the first ten asked.
func TestTheSetToStartWithIsTheFirstTen(t *testing.T) {
	bank := bankOf(t, reasonWorld())
	picks := NextQuestions(bank, &Progress{}, NextRequest{Limit: 50, Set: SetIntro}).Picks
	first := NextQuestions(bank, &Progress{}, NextRequest{Limit: IntroQuestions}).Picks
	same(t, "the set to start with", picks, first)
	if len(picks) == 0 || len(picks) > IntroQuestions {
		t.Fatalf("%d picks", len(picks))
	}
}

// An area asks only what has evidence in that directory or under it.
func TestAnAreaAsksOnlyWhatHasEvidenceThere(t *testing.T) {
	bank := bankOf(t, reasonWorld())
	picks := NextQuestions(bank, &Progress{}, NextRequest{Limit: 100, Area: "issues"}).Picks
	if len(picks) == 0 {
		t.Fatal("nothing is asked in issues")
	}
	for _, pick := range picks {
		if !slices.Contains(pick.Question.Areas, "issues") {
			t.Errorf("%s has no evidence in issues: %v", pick.Question.ID, pick.Question.Areas)
		}
	}
	all := NextQuestions(bank, &Progress{}, NextRequest{Limit: 1000, Area: "."}).Picks
	same(t, "the root holds every area", len(all), len(bank.Questions))
}

// "Why are files kept outside the database?": a decision that says why in its own words is asked
// for that reason, where no record of the decision states its context.
func TestTheReasonADecisionGivesInItsOwnWordsIsAsked(t *testing.T) {
	index := world()
	for i := range index.Claims {
		if index.Claims[i].ID == "claim:store-why" {
			index.Claims[i].Statement = "Files are kept outside the database so that backups stay small."
		}
	}
	bank := bankOf(t, index)
	question := onlyQuestion(t, bank, "decision-why")
	same(t, "what it rests on", question.RecordIDs, []string{"claim:store-why"})
	same(t, "what it shows", question.Given, []Given{{Label: "About", Text: "Object store", EntityID: "svc:store"}})
	same(t, "the answer", correctOption(question).Text, "Files are kept outside the database so that backups stay small.")
	// The decision about the retention has a record that states its context: it is asked there.
	for _, other := range questionsOf(bank, "decision-why") {
		if slices.Contains(other.RecordIDs, "claim:retention-why") {
			t.Errorf("%s asks the retention again", other.ID)
		}
	}
}

// proposedWorld is world with two decision records that are still proposed, as most of the records
// of this repository are: their contexts are confirmed, what they decide is a proposal. Both
// contexts open as many records of an interview do, and only what follows tells them apart.
func proposedWorld() *core.Index {
	index := world()
	index.Evidence = append(index.Evidence, evidence("ev:adr-queue", "src:repo"), evidence("ev:adr-search", "src:repo"))
	index.Entities = append(index.Entities,
		entity("dec:queue", "decision", "ADR 0007: A managed queue", "Replace the queue with a managed one.", core.Proposal, "ev:adr-queue"),
		entity("dec:search", "decision", "ADR 0008: Search by number", "Search finds an order by its number.", core.Proposal, "ev:adr-search"),
	)
	index.Claims = append(index.Claims,
		claim("claim:queue-context", core.ConfirmedFact, "Context: On 2026-11-29 five personas used the explorer. Jobs were lost twice when their host restarted.", []string{"dec:queue"}, "ev:adr-queue"),
		claim("claim:queue-decision", core.Proposal, "Replace the queue with a managed one.", []string{"dec:queue"}, "ev:adr-queue"),
		claim("claim:search-context", core.ConfirmedFact, "Context: On 2026-11-28 five personas used the command line. Orders could not be found by the numbers buyers gave.", []string{"dec:search"}, "ev:adr-search"),
		claim("claim:search-decision", core.Proposal, "Search finds an order by its number.", []string{"dec:search"}, "ev:adr-search"),
	)
	return index
}

// "Why is ADR 0007 proposed?": a record that is still proposed is asked for the reason its context
// gives, with its standing said, resting on its context and on what it proposes (ADR 0097).
func TestTheReasonOfAProposedRecordIsAskedWithItsStanding(t *testing.T) {
	bank := bankOf(t, proposedWorld())
	question := about(t, bank, "proposal-reason", "claim:queue-context")
	same(t, "level", question.Level, LevelRationale)
	same(t, "what it rests on", question.RecordIDs, []string{"claim:queue-context", "claim:queue-decision"})
	same(t, "what it shows", question.Given, []Given{
		{Label: "Proposed record", Text: "ADR 0007: A managed queue", EntityID: "dec:queue"},
		{Label: "Proposed", Text: "Replace the queue with a managed one."},
	})
	// The opening the records share tells nothing apart: the sentence after it is the reason.
	same(t, "the answer", correctOption(question).Text, "Jobs were lost twice when their host restarted.")
	texts := map[string]bool{}
	for _, option := range question.Options {
		texts[option.Text] = true
	}
	// The wrong reasons are the reasons other records give, and what requirements and risks say.
	same(t, "the options", texts, map[string]bool{
		"Jobs were lost twice when their host restarted.":                    true,
		"REQ-1 requires two weeks of backups so that a restore is possible.": true,
		"one replica went down during a deploy and the API stopped.":         true,
		"A leaked key would expose every order to anyone.":                   true,
	})
	if !strings.Contains(question.Prompt, "still a proposal") || !strings.Contains(question.Explanation, "not as a decision") {
		t.Errorf("it does not say that the record is not decided: %q / %q", question.Prompt, question.Explanation)
	}
	if len(questionsOf(bank, "proposal-reason")) != 2 {
		t.Errorf("%d questions of proposal-reason, want one for each proposed record", len(questionsOf(bank, "proposal-reason")))
	}
}

// What a decision decided is no reason: it is never offered as a wrong one ("A dry run says where to
// and when." next to the reason of ADR 0010).
func TestWhatADecisionDecidedIsNotOfferedAsAReason(t *testing.T) {
	bank := bankOf(t, proposedWorld())
	statements := map[string]bool{}
	for _, claim := range proposedWorld().Claims {
		if claim.Status == core.ConfirmedDecision || claim.Status == core.Proposal {
			statements[brief(claim.Statement)] = true
		}
	}
	for _, template := range []string{"decision-context", "proposal-reason", "decision-why"} {
		for _, question := range questionsOf(bank, template) {
			for _, option := range question.Options {
				if option.ID != question.Answer && statements[option.Text] {
					t.Errorf("%s offers what a decision decided as a wrong reason: %q", question.ID, option.Text)
				}
			}
		}
	}
}

// settingWorld is reasonWorld with a setting that records name three values for: the decision that
// set it, an issue that asks for another and is not closed, and a runbook that says a third, in the
// words of the linker of settings (ADR 0057).
func settingWorld() *core.Index {
	index := reasonWorld()
	index.Evidence = append(index.Evidence, evidence("ev:setting", "src:repo"), evidence("ev:adr-backups", "src:repo"))
	index.Entities = append(index.Entities,
		entity("cfg:retention", "configuration", "backup_retention_period", "backup_retention_period of the database.", core.ConfirmedFact, "ev:setting"),
		entity("dec:backups", "decision", "ADR 0003: Backups kept", "Keep backups for 14 days.", core.ConfirmedDecision, "ev:adr-backups"),
	)
	index.Claims = append(index.Claims,
		claim("claim:cfg-decided", core.ConfirmedDecision, "ADR 0003: Backups kept decided: Keep backups for 14 days.", []string{"cfg:retention", "dec:backups"}, "ev:adr-backups", "ev:setting"),
		claim("claim:cfg-asks", core.Proposal, "Issue 7 asks for 35 days and is not closed; the configuration sets 14.", []string{"cfg:retention", "issue:7"}, "ev:issue", "ev:setting"),
		claim("claim:cfg-says", core.Conflict, "docs/runbook.md says 7 days at line 5; the configuration sets 14.", []string{"cfg:retention"}, "ev:runbook", "ev:setting"),
	)
	return index
}

// "Issue 7 or the runbook: which does the setting follow now?": the value each record names, and
// the one the configuration sets, which the decision decided (ADR 0097).
func TestWhichRecordASettingFollowsIsAsked(t *testing.T) {
	bank := bankOf(t, settingWorld())
	question := onlyQuestion(t, bank, "setting-source")
	same(t, "level", question.Level, LevelRationale)
	same(t, "what it shows", question.Given, []Given{{Label: "Setting", Text: "backup_retention_period", EntityID: "cfg:retention"}})
	same(t, "what it rests on", question.RecordIDs, []string{"claim:cfg-decided", "claim:cfg-asks", "claim:cfg-says"})
	same(t, "the answer", correctOption(question).Text, "14 days (ADR 0003)")
	texts := map[string]bool{}
	for _, option := range question.Options {
		texts[option.Text] = true
	}
	same(t, "the options", texts, map[string]bool{"14 days (ADR 0003)": true, "35 days (Issue 7)": true, "7 days (docs/runbook.md)": true})
	if !strings.Contains(question.Explanation, "not decided") || !strings.Contains(question.Explanation, "Neither side") {
		t.Errorf("it does not give the standing of the other records: %q", question.Explanation)
	}
}

// The reason a record gives is a sentence that says enough and is whole: a short one comes after one
// that says more, and a piece of a sentence cut inside a parenthesis is none (ADR 0097, decision 1).
func TestTheReasonIsASentenceThatSaysEnoughAndIsWhole(t *testing.T) {
	index := proposedWorld()
	for i := range index.Claims {
		switch index.Claims[i].ID {
		case "claim:queue-context":
			index.Claims[i].Statement = "Context: The context was good. Jobs were lost twice when their host restarted at night."
		case "claim:search-context":
			index.Claims[i].Statement = "Context: Search missed (see the list. Orders could not be found by the numbers buyers gave."
		}
	}
	bank := bankOf(t, index)
	same(t, "the reason after a short sentence", correctOption(about(t, bank, "proposal-reason", "claim:queue-context")).Text,
		"Jobs were lost twice when their host restarted at night.")
	same(t, "the reason after a piece of one", correctOption(about(t, bank, "proposal-reason", "claim:search-context")).Text,
		"Orders could not be found by the numbers buyers gave.")
}
