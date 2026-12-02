package query

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// A confirmed record about what search found is a direct answer only when it holds what the
// question asks about (ADR 0151): a decision found by the name of a command does not answer how
// long its timeout is, and a decision about backups does not answer what may reach a database.
func TestARecordNearAQuestionIsNotItsAnswer(t *testing.T) {
	score := 3.0
	context := func(question string, entity core.Entity, claims ...core.Claim) *GroundedContext {
		found := &GroundedContext{Question: question, Seeds: []Seed{{ID: entity.ID, Origin: "search", Score: &score}}, Entities: []*core.Entity{&entity}}
		for i := range claims {
			found.Claims = append(found.Claims, &claims[i])
		}
		return found
	}
	for _, c := range []struct {
		name, question, answer string
		entity                 core.Entity
		claims                 []core.Claim
	}{
		{
			"a decision found by the name of a command", "atlas ask のタイムアウトは何秒", "not_found",
			entity("decision:adr-0064", "decision", "ADR 0064: Questions about reasons and impact first", ""),
			[]core.Claim{claim("claim:adr-0064/context", core.ConfirmedFact, "In the interviews all five people asked atlas about the quiz.", "decision:adr-0064")},
		},
		{
			"a decision about backups", "データベースのアドレス空間と許可されている通信元は？", "not_found",
			entity("decision:adr-0003", "decision", "ADR 0003: Database backup retention", ""),
			[]core.Claim{claim("claim:adr-0003/decision", core.ConfirmedDecision, "Keep the backups of the database for 14 days.", "decision:adr-0003")},
		},
		{
			"the record that says it", "atlas ask のタイムアウトは何秒", "found",
			entity("capability:atlas-ask", "capability", "atlas ask", ""),
			[]core.Claim{claim("claim:atlas-ask/timeout", core.ConfirmedFact, "atlas ask のタイムアウトは 120 秒。", "capability:atlas-ask")},
		},
		{
			"a value named by its setting", "why is deletion protection off", "found",
			entity("config:db/deletion_protection", "configuration", "deletion_protection", ""),
			[]core.Claim{claim("claim:db/deletion_protection/decided", core.ConfirmedDecision, "deletion_protection was decided by ADR 0004.", "config:db/deletion_protection")},
		},
	} {
		summary := SummarizeContext(context(c.question, c.entity, c.claims...), nil)
		if summary.Answer != c.answer {
			t.Errorf("%s: %s (%s), near %v", c.name, summary.Answer, summary.Reason, summary.NearClaimIDs)
		}
		if c.answer == "not_found" && (summary.Reason != "not_the_answer" || len(summary.NearClaimIDs) != len(c.claims)) {
			t.Errorf("%s: reason %s, near %v", c.name, summary.Reason, summary.NearClaimIDs)
		}
	}
}
