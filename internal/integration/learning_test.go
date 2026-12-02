package integration

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/learning"
)

// A key for the fingerprints of questions written in tests. A real one is random and stays in
// the learner's own file.
const learningKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

// M6: every question written from a fixture rests on confirmed records whose evidence is
// sufficient now, and that evidence hashes to what the fixture's source files hold. No
// question holds a record that is unknown or inferred: not as what it rests on, not as the
// entity it is about, and not as an option. A record that is proposed or disputed is asked
// about only with its standing (ADR 0066): by the template that says it is a proposal, or that
// sources disagree, resting on records of that standing whose evidence can all be read now.
// The templates that ask about a proposal or a disagreement with its standing (ADR 0066), and
// the words their prompt says it in.
var (
	withStanding = map[string]string{"proposal-change": core.Proposal, "conflict-subject": core.Conflict}
	sayStanding  = map[string]string{core.Proposal: "still a proposal", core.Conflict: "disagree"}
)

func TestQuestionsOfTheFixturesAreEvidenceBacked(t *testing.T) {
	for _, row := range []struct {
		name, sourceID string
		// Questions by level: recognition, relationships, rationale, impact.
		levels                    [4]int
		multipleChoice, trueFalse int
		notAsked                  learning.NotAsked
	}{
		// ADR 0086: no question asks which entity a text belongs to, whether a record exists, or
		// where an edge leads by containment; a question needs two wrong answers of the kind of
		// the right one. The ground truth of the AWS fixture has three resources and one risk, so
		// what is left is what ORD-57 would change (1 of impact): the reason of ADR 0003 has one
		// other reason of the project to offer next to it (REQ-002), and is asked on the index
		// built from the files (TestUndocumentedRationaleIsNotAskedAbout). The research fixture
		// has two decisions that a disagreement ties together, and nothing else to offer.
		{"synthetic-aws-project", "src:orders-repo", [4]int{0, 0, 0, 1}, 1, 0,
			learning.NotAsked{Unknown: 1, Conflict: 1, Inference: 4, Proposal: 2, InsufficientEvidence: 2, UnconfirmedEntity: 1}},
		{"synthetic-research-project", "src:study-folder", [4]int{0, 0, 0, 0}, 0, 0,
			learning.NotAsked{Unknown: 1, Conflict: 2, Inference: 3, Proposal: 1}},
		// What the files import. A change to a file of it reaches an entry point or a file nothing
		// depends on, which is not asked for (ADR 0090).
		{"synthetic-code-project", "src:inventory-repo", [4]int{0, 3, 0, 0}, 3, 0,
			learning.NotAsked{Unknown: 10, Conflict: 1, Inference: 2, Proposal: 2, UnconfirmedEntity: 2}},
	} {
		t.Run(row.name, func(t *testing.T) {
			fixture := loadFixture(t, row.name, row.sourceID)
			bank := learning.Generate(fixture.index, fixture.graph, learningKey)

			status := map[string]string{}
			records := map[string]*core.Assertion{}
			for i := range fixture.index.Entities {
				records[fixture.index.Entities[i].ID] = &fixture.index.Entities[i].Assertion
			}
			for i := range fixture.index.Relationships {
				records[fixture.index.Relationships[i].ID] = &fixture.index.Relationships[i].Assertion
			}
			for i := range fixture.index.Claims {
				records[fixture.index.Claims[i].ID] = &fixture.index.Claims[i].Assertion
			}
			statements := map[string]string{}
			for i := range fixture.index.Claims {
				statements[fixture.index.Claims[i].Statement] = fixture.index.Claims[i].Status
			}
			for id, record := range records {
				status[id] = record.Status
			}
			backed := func(id string) bool {
				record := records[id]
				return record != nil && (record.Status == core.ConfirmedFact || record.Status == core.ConfirmedDecision) &&
					core.ProvenanceOf(fixture.graph, record).EvidenceState == "sufficient"
			}

			// A record of the standing its template says, whose evidence can all be read now.
			ofStanding := func(id, standing string) bool {
				record := records[id]
				if standing == "" || record == nil || record.Status != standing || len(record.EvidenceIDs) == 0 {
					return false
				}
				for _, evidenceID := range record.EvidenceIDs {
					if resolved := fixture.graph.Evidence(evidenceID); resolved == nil || resolved.Availability != "available" {
						return false
					}
				}
				return true
			}

			var levels [4]int
			kinds := map[string]int{}
			unbacked := 0
			cited := map[string]bool{}
			for i := range bank.Questions {
				question := &bank.Questions[i]
				levels[slices.Index(learning.Levels, question.Level)]++
				kinds[question.Kind]++
				ok := len(question.RecordIDs) > 0 && len(question.EvidenceIDs) > 0
				// Everything a question names: what it rests on, what it is about, what it shows
				// and what it offers.
				named := append(append([]string{}, question.RecordIDs...), question.EntityIDs...)
				for _, given := range question.Given {
					if given.EntityID != "" {
						named = append(named, given.EntityID)
					} else if standing, isStatement := statements[given.Text]; isStatement && standing != core.ConfirmedFact && standing != core.ConfirmedDecision && standing != withStanding[question.Template] {
						t.Errorf("%s shows a statement that is recorded as %s", question.ID, standing)
					}
				}
				for _, option := range question.Options {
					if option.EntityID != "" {
						named = append(named, option.EntityID)
					} else if standing, isStatement := statements[option.Text]; isStatement && standing != core.ConfirmedFact && standing != core.ConfirmedDecision {
						t.Errorf("%s offers a statement that is recorded as %s", question.ID, standing)
					}
				}
				if want, ok := withStanding[question.Template]; ok && !strings.Contains(question.Prompt, sayStanding[want]) {
					t.Errorf("%s does not say that it is a %s: %q", question.ID, want, question.Prompt)
				}
				for _, id := range named {
					if !backed(id) && !ofStanding(id, withStanding[question.Template]) {
						ok = false
						t.Errorf("%s names %s, which is %s and not backed by sufficient evidence", question.ID, id, status[id])
					}
				}
				for _, id := range question.EvidenceIDs {
					cited[id] = true
					if resolved := fixture.graph.Evidence(id); resolved == nil || resolved.Availability != "available" {
						ok = false
						t.Errorf("%s cites %s, which cannot be read now", question.ID, id)
					}
				}
				if !ok {
					unbacked++
				}
			}
			if unbacked != 0 {
				t.Errorf("%d of %d questions are not evidence-backed; M6 allows none", unbacked, len(bank.Questions))
			}

			// What the questions cite is what the source files hold now.
			var evidenceIDs []string
			for id := range cited {
				evidenceIDs = append(evidenceIDs, id)
			}
			slices.Sort(evidenceIDs)
			for start := 0; start < len(evidenceIDs); start += 100 {
				outcomes, failure := core.FetchEvidence(context.Background(), fixture.graph, evidenceIDs[start:min(start+100, len(evidenceIDs))],
					map[string]core.SourceAdapter{row.sourceID: fixture.sourceAdapter}, core.FetchOptions{Limits: limits("maxDocuments", 100)})
				if failure != nil {
					t.Fatal(failure.Message)
				}
				for _, outcome := range outcomes {
					if outcome.Outcome != core.OutcomeFetched {
						t.Errorf("%s is cited by a question and is %s (%s)", outcome.EvidenceID, outcome.Outcome, outcome.Reason)
					}
				}
			}

			same(t, "questions by level", levels, row.levels)
			same(t, "multiple choice and true/false", [2]int{kinds[learning.KindMultipleChoice], kinds[learning.KindTrueFalse]}, [2]int{row.multipleChoice, row.trueFalse})
			same(t, "records not asked about", bank.NotAsked, row.notAsked)

			// Every record that is not confirmed is counted, so the count of what was left out is
			// the count of what the index holds in each standing.
			counted := map[string]int{}
			for _, standing := range status {
				counted[standing]++
			}
			same(t, "left out by standing", [4]int{bank.NotAsked.Unknown, bank.NotAsked.Conflict, bank.NotAsked.Inference, bank.NotAsked.Proposal},
				[4]int{counted[core.Unknown], counted[core.Conflict], counted[core.Inference], counted[core.Proposal]})
		})
	}
}

// The rationale nobody wrote down is the case the specification names: nothing explains why
// deletion protection is off. No question asks why, and none offers a reason.
func TestUndocumentedRationaleIsNotAskedAbout(t *testing.T) {
	fixture := loadFixture(t, "synthetic-aws-project", "src:orders-repo")
	bank := learning.Generate(fixture.index, fixture.graph, learningKey)
	const property = "config:infra/aws_db_instance.orders/deletion_protection"
	asked := 0
	for i := range bank.Questions {
		question := &bank.Questions[i]
		if !slices.Contains(question.EntityIDs, property) {
			continue
		}
		asked++
		if question.Level == learning.LevelRationale {
			t.Errorf("%s asks for the rationale of deletion protection, which is recorded as unknown", question.ID)
		}
		// What is unknown travels with every question about the property.
		if !slices.Contains(question.Caveats, core.Gap{Kind: core.Unknown, RecordID: "claim:deletion-protection-rationale"}) {
			t.Errorf("%s does not say that the rationale is unknown: %v", question.ID, question.Caveats)
		}
		if slices.Contains(question.RecordIDs, "claim:deletion-protection-rationale") {
			t.Errorf("%s rests on the unknown claim", question.ID)
		}
	}
	// A setting nothing says why about is a leaf: it is not asked about at all (ADR 0086).
	if asked != 0 {
		t.Errorf("%d questions are about deletion protection, which nothing gives a reason for", asked)
	}
	// The policy in a wiki that cannot be read and what ORD-42 probably prompted. The risk is asked
	// about since ADR 0059: a table of risks states it. The proposal of ORD-57 is asked about only
	// with its standing, as what it asks (ADR 0066).
	for i := range bank.Questions {
		text := jsonx.Stringify(bank.Questions[i].JSON(), 0)
		if slices.Contains(bank.Questions[i].RecordIDs, "claim:backup-retention-35-proposal") &&
			(bank.Questions[i].Template != "proposal-change" || !strings.Contains(bank.Questions[i].Prompt, "still a proposal")) {
			t.Errorf("%s holds the proposal of ORD-57 without saying it is one:\n%s", bank.Questions[i].ID, text)
		}
		for _, id := range []string{"constraint:dr-policy", "claim:dr-policy-minimum", "claim:ord-42-prompted-adr-0003"} {
			if slices.Contains(bank.Questions[i].RecordIDs, id) || slices.Contains(bank.Questions[i].EntityIDs, id) || slices.Contains(optionEntities(&bank.Questions[i]), id) {
				t.Errorf("%s holds %s:\n%s", bank.Questions[i].ID, id, text)
			}
		}
	}
	// The rationale that is written down is asked about, on the index built from the files: why
	// ADR 0003 decided 14 days, shown with the setting it is about.
	aws := builtFixture(t, "synthetic-aws-project")
	found := false
	for _, question := range learning.Generate(aws.index, aws.graph, learningKey).Questions {
		found = found || (question.Template == "decision-context" && question.EntityIDs[0] == "decision:adr-0003" &&
			slices.Contains(question.EntityIDs, "config:infra/aws_db_instance.orders/backup_retention_period"))
	}
	if !found {
		t.Error("the recorded rationale of the backup retention is not asked about")
	}
}

func optionEntities(question *learning.Question) []string {
	var out []string
	for _, option := range question.Options {
		if option.EntityID != "" {
			out = append(out, option.EntityID)
		}
	}
	return out
}
