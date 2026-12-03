package cli

import (
	"slices"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/terms"
)

// What a run dropped of what it still records (the ninth interviews): a link between two records
// that are both still in the index, and a disagreement or a proposal about records that are all
// still there. A ticket that lost the setting it is about while both stay is what a reader cannot
// see from a count that went down; a document that went takes its records with it, which the
// count says.

// maxGoneShown is how many of them the text of index names.
const maxGoneShown = 10

// gone is one record the run dropped, with what it said.
type gone struct {
	id, said string
}

// goneOf are the relationships and the claims of disagreement or proposal of the index before
// the run that the run did not write again while it kept every record they are about; what a
// claim says is said in Japanese when asked.
func goneOf(previous, index *core.Index, japanese bool) []gone {
	if previous == nil {
		return nil
	}
	entities := map[string]*core.Entity{}
	for i := range index.Entities {
		entities[index.Entities[i].ID] = &index.Entities[i]
	}
	evidence := map[string]*core.Evidence{}
	for i := range index.Evidence {
		evidence[index.Evidence[i].ID] = &index.Evidence[i]
	}
	label := func(id string) string {
		entity := entities[id]
		name := entity.Name
		if name == "" {
			name = id
		}
		switch entity.Type {
		case "issue", "decision", "requirement", "risk":
			return name
		}
		if len(entity.EvidenceIDs) > 0 {
			if cited := evidence[entity.EvidenceIDs[0]]; cited != nil && cited.Locator.Path != name {
				return name + " (" + cited.Locator.Path + ")"
			}
		}
		return name
	}
	written := map[string]bool{}
	for i := range index.Relationships {
		written[index.Relationships[i].ID] = true
	}
	for i := range index.Claims {
		written[index.Claims[i].ID] = true
	}
	// A disagreement or a proposal the run said again, about the same records and more, is not
	// gone: a ticket two settings answer to says one proposal of both.
	restated := func(claim *core.Claim) bool {
		for i := range index.Claims {
			again := &index.Claims[i]
			if again.Status != claim.Status {
				continue
			}
			all := true
			for _, subject := range claim.SubjectIDs {
				all = all && slices.Contains(again.SubjectIDs, subject)
			}
			if all {
				return true
			}
		}
		return false
	}
	var out []gone
	for i := range previous.Relationships {
		edge := &previous.Relationships[i]
		if written[edge.ID] || entities[edge.From] == nil || entities[edge.To] == nil {
			continue
		}
		said := label(edge.From) + " " + relationshipWords(edge.Type) + " " + label(edge.To) + " [" + edge.Status + "]"
		if japanese {
			said = label(edge.From) + " →（" + terms.Relationship(edge.Type) + "）→ " + label(edge.To) + "［" + terms.Status(edge.Status) + "］"
		}
		out = append(out, gone{edge.ID, said})
	}
	for i := range previous.Claims {
		claim := &previous.Claims[i]
		if written[claim.ID] || (claim.Status != core.Proposal && claim.Status != core.Conflict) || len(claim.SubjectIDs) == 0 {
			continue
		}
		kept := true
		for _, subject := range claim.SubjectIDs {
			kept = kept && entities[subject] != nil
		}
		if !kept || restated(claim) {
			continue
		}
		said := claim.Statement
		if japanese && claim.AssertedBy.Kind == "extractor" {
			said = terms.SentenceInJapanese(terms.SentenceOf{Record: "claim", ID: claim.ID, Type: entities[claim.SubjectIDs[0]].Type}, said)
		}
		out = append(out, gone{claim.ID, said})
	}
	return out
}

// goneJSON is what index returns of them: the ID of each record.
func goneJSON(list []gone) []any {
	out := make([]any, len(list))
	for i, one := range list {
		out[i] = one.id
	}
	return out
}

// goneLines is what the end of the text of index says of them.
func goneLines(list []gone) []string {
	lines := []string{"Gone since the last run, of what is still recorded (" + number(len(list)) + "):"}
	for _, one := range list[:min(len(list), maxGoneShown)] {
		lines = append(lines, "  "+one.said)
	}
	if len(list) > maxGoneShown {
		lines = append(lines, "  and "+number(len(list)-maxGoneShown)+" more; atlas index --json lists them")
	}
	return lines
}
