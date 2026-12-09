package domaindocs

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const relationsLinkerID = "decision-relations"

// DecisionRelationsLinker turns what the front matter of decision records says of other records
// into edges (ADR 0186), once every record is known. `supersedes: [B]` in A and
// `superseded_by: [A]` in B are one edge, A supersedes B, cited by whichever of the two lines
// are written: either side alone is enough. `relates` is a reference, made only where the text
// of the record did not make it already. A record named that no record of the index is gets a
// claim that says so, with the status unknown, instead of an edge.
//
// It reads no document: the extractor wrote one claim for each record named, and this linker
// reads those claims. So it runs after the reference linker, whose references it does not make
// twice.
type DecisionRelationsLinker struct{}

// NewDecisionRelationsLinker returns the linker.
func NewDecisionRelationsLinker() pipeline.Linker { return DecisionRelationsLinker{} }

// LinkerID returns "decision-relations".
func (DecisionRelationsLinker) LinkerID() string { return relationsLinkerID }

// Link makes the edges.
func (DecisionRelationsLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	known := map[string]bool{}
	for _, entity := range input.Records.Entities {
		known[entity.ID] = true
	}
	referenced := map[string]bool{}
	for _, edge := range input.Records.Relationships {
		if edge.Type == "references" {
			referenced[edge.From+"\x00"+edge.To] = true
		}
	}
	type edge struct {
		kind, from, to string
		evidence       map[string]bool
	}
	found := map[string]*edge{}
	var order []string
	var out core.ExtractionResult
	for _, claim := range input.Records.Claims {
		if len(claim.SubjectIDs) != 1 {
			continue
		}
		subject := claim.SubjectIDs[0]
		for _, relation := range FrontMatterRelations {
			target, ok := strings.CutPrefix(claim.ID, "claim:"+subject+"/"+relation.Key+"/")
			if !ok || !strings.HasPrefix(target, "decision:") {
				continue
			}
			if !known[target] {
				out.Claims = append(out.Claims, core.Claim{
					ID: claim.ID + "/unresolved", SubjectIDs: []string{subject},
					Statement: "The record says it " + relation.Says + " " + strings.TrimPrefix(target, "decision:") + ", and no decision record of that ID was indexed.",
					Assertion: core.Assertion{
						Status: core.Unknown, EvidenceIDs: []string{}, Confidence: 1,
						AssertedBy: core.Asserter{Kind: "extractor", ID: relationsLinkerID},
						CreatedAt:  pipeline.Unstamped, UpdatedAt: pipeline.Unstamped,
					},
				})
				continue
			}
			kind, from, to := "supersedes", subject, target
			switch relation.Key {
			case "superseded_by":
				from, to = target, subject
			case "relates":
				kind = "references"
				if referenced[from+"\x00"+to] {
					continue
				}
			}
			key := kind + "\x00" + from + "\x00" + to
			if found[key] == nil {
				found[key] = &edge{kind: kind, from: from, to: to, evidence: map[string]bool{}}
				order = append(order, key)
			}
			for _, id := range claim.EvidenceIDs {
				found[key].evidence[id] = true
			}
		}
	}
	for _, key := range order {
		one := found[key]
		ids := make([]string, 0, len(one.evidence))
		for id := range one.evidence {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out.Relationships = append(out.Relationships, core.Relationship{
			ID: pipeline.RelationshipID(one.kind, one.from, one.to), Type: one.kind, From: one.from, To: one.to,
			Assertion: core.Assertion{
				Status: core.ConfirmedFact, EvidenceIDs: ids, Confidence: 1,
				AssertedBy: core.Asserter{Kind: "extractor", ID: relationsLinkerID},
				CreatedAt:  pipeline.Unstamped, UpdatedAt: pipeline.Unstamped,
			},
		})
	}
	return out, nil
}
