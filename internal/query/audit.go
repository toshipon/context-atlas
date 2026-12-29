package query

import (
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// AuditRules are what the audit asks of the domains, which this package does not know
// (ADR 0077): whether a ticket is still open, and whether an unknown is about what the tool did
// not read rather than about the project.
type AuditRules struct {
	IssueOpen     func(graph *core.Graph, issueID string) bool
	AboutCoverage func(claim *core.Claim) bool
}

// LastRun is when the last run that wrote the index was, and whether it was full or an update.
type LastRun struct {
	At   string
	Mode string
	// Whether no index was there before it, and how many records of the one there it dropped.
	First   bool
	Removed int
	// The values of settings the run changed, with what they were (ADR 0172).
	Values []ValueChange
	// The reasons that may be out of date, by the claim of each (ADR 0176).
	StaleReasons []ValueChange
	// What changed under the conditions to look at a decision again (ADR 0192).
	Revisit []Revisit
}

// The kinds of what is open, in the order a reader is shown them.
var auditKinds = []string{core.Conflict, core.Proposal, core.Unknown}

// Audit is what is open in the index, each with what bears on it (ADR 0077): every record that
// is a conflict, a proposal or an unknown; the decisions recorded and the tickets still open
// about what it is about; and the lines it cites. What a record is about is the subjects of a
// claim, the two ends of a relationship, an entity itself; what bears on it is among those and
// what one relationship connects to them.
func Audit(index *core.Index, graph *core.Graph, rules AuditRules, last *LastRun) jsonx.Object {
	entities := byID(index.Entities, func(e *core.Entity) string { return e.ID })
	relationships := byID(index.Relationships, func(r *core.Relationship) string { return r.ID })
	claims := byID(index.Claims, func(c *core.Claim) string { return c.ID })
	decisions, issues := map[string]bool{}, map[string]bool{}
	for _, entity := range graph.EntitiesOfCoreType("decision") {
		decisions[entity.ID] = entity.Status == core.ConfirmedDecision
	}
	for _, entity := range graph.EntitiesOfCoreType("issue") {
		issues[entity.ID] = rules.IssueOpen(graph, entity.ID)
	}
	bearing := func(subjects ...string) ([]string, []string) {
		decided, open := []string{}, []string{}
		seen := map[string]bool{}
		consider := func(id string) {
			if seen[id] {
				return
			}
			seen[id] = true
			if decisions[id] {
				decided = append(decided, id)
			}
			if issues[id] {
				open = append(open, id)
			}
		}
		for _, subject := range subjects {
			consider(subject)
		}
		for _, subject := range subjects {
			// A decision record is borne on by what it names, not by a record that names it: a
			// list of the decisions names every proposal (the eighth interviews).
			_, isDecision := decisions[subject]
			for _, edge := range graph.RelationshipsOf(subject) {
				other := edge.To
				if other == subject {
					if isDecision {
						continue
					}
					other = edge.From
				}
				consider(other)
			}
		}
		return decided, open
	}
	item := func(id, kind string, evidence []string, subjects ...string) jsonx.Object {
		decided, open := bearing(subjects...)
		return jsonx.Object{
			{Key: "recordId", Value: id},
			{Key: "kind", Value: kind},
			{Key: "decisions", Value: anyOf(decided)},
			{Key: "openIssues", Value: anyOf(open)},
			{Key: "evidence", Value: anyOf(evidence)},
		}
	}
	// A relationship a claim says too is the claim's row (ADR 0084).
	paired := SaidTwice(index)
	pairsOf := map[string][]string{}
	for _, relationship := range relationships {
		if claimID, found := paired[relationship.ID]; found {
			pairsOf[claimID] = append(pairsOf[claimID], relationship.ID)
		}
	}
	// A claim of what a record that is itself open says, of the same status and about it alone,
	// is the record's row (the interviews of 2026-12-03): a proposed decision and what it would
	// decide are one proposal.
	ownClaims := map[string][]string{}
	folded := map[string]bool{}
	for _, claim := range claims {
		if len(claim.SubjectIDs) != 1 || (claim.Status != core.Conflict && claim.Status != core.Proposal) {
			continue
		}
		if subject := graph.Entity(claim.SubjectIDs[0]); subject != nil && subject.Status == claim.Status {
			ownClaims[subject.ID] = append(ownClaims[subject.ID], claim.ID)
			folded[claim.ID] = true
		}
	}
	items := []any{}
	for _, kind := range auditKinds {
		for _, entity := range entities {
			if entity.Status == kind {
				row := item(entity.ID, kind, entity.EvidenceIDs, entity.ID)
				if own := ownClaims[entity.ID]; len(own) > 0 {
					row = append(row, jsonx.Member{Key: "claimIds", Value: anyOf(own)})
				}
				items = append(items, fillable(row, kind, true))
			}
		}
		for _, relationship := range relationships {
			if _, said := paired[relationship.ID]; relationship.Status == kind && !said {
				items = append(items, fillable(item(relationship.ID, kind, relationship.EvidenceIDs, relationship.From, relationship.To), kind, true))
			}
		}
		for _, claim := range claims {
			if claim.Status != kind || folded[claim.ID] {
				continue
			}
			row := item(claim.ID, kind, claim.EvidenceIDs, claim.SubjectIDs...)
			if also := pairsOf[claim.ID]; len(also) > 0 {
				row = append(row, jsonx.Member{Key: "relationshipIds", Value: anyOf(also)})
			}
			items = append(items, fillable(row, kind, !rules.AboutCoverage(claim)))
		}
	}
	out := jsonx.Object{}
	if last != nil {
		values := make([]any, len(last.Values))
		for i, change := range last.Values {
			values[i] = change.JSON()
		}
		run := jsonx.Object{{Key: "at", Value: last.At}, {Key: "mode", Value: last.Mode}, {Key: "values", Value: values}}
		// Only a run after which a reason may be out of date says which (ADR 0176).
		if len(last.StaleReasons) > 0 {
			stale := make([]any, len(last.StaleReasons))
			for i, reason := range last.StaleReasons {
				stale[i] = reason.StaleJSON()
			}
			run = append(run, jsonx.Member{Key: "staleReasons", Value: stale})
		}
		// Only a run after which a condition may have been touched says which (ADR 0192).
		if len(last.Revisit) > 0 {
			revisit := make([]any, len(last.Revisit))
			for i, one := range last.Revisit {
				revisit[i] = one.JSON()
			}
			run = append(run, jsonx.Member{Key: "revisit", Value: revisit})
		}
		out = append(out, jsonx.Member{Key: "lastRun", Value: run})
	}
	// The comments that say the other of their value, to be checked (the eighth interviews), and
	// how many comments next to a flag were not read as on or off (the ninth interviews).
	odds, unread := CommentsOnFlags(index, graph)
	if len(odds) > 0 {
		listed := make([]any, len(odds))
		for i, odd := range odds {
			listed[i] = odd.StaleJSON()
		}
		out = append(out, jsonx.Member{Key: "atOdds", Value: listed})
	}
	if unread > 0 {
		out = append(out, jsonx.Member{Key: "commentsNotRead", Value: unread})
	}
	return append(out, jsonx.Member{Key: "items", Value: items})
}

// fillable says of an unknown whether a person could fill it: whether a document could answer it.
func fillable(item jsonx.Object, kind string, could bool) jsonx.Object {
	if kind != core.Unknown {
		return item
	}
	return append(item, jsonx.Member{Key: "fillable", Value: could})
}

func anyOf(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

// SaidTwice pairs a relationship with the claim that says the same disagreement or proposal
// (ADR 0084): of the same status, `conflict` or `proposal`, every subject of the claim an end of
// the relationship, and every line the relationship cites cited by the claim. The claim says
// what disagrees and the relationship between what, so a reader is shown one, the claim. It maps
// the ID of each such relationship to the ID of its claim, the first in the index.
func SaidTwice(index *core.Index) map[string]string {
	paired := map[string]string{}
	for i := range index.Relationships {
		relationship := &index.Relationships[i]
		if (relationship.Status != core.Conflict && relationship.Status != core.Proposal) || len(relationship.EvidenceIDs) == 0 {
			continue
		}
		for j := range index.Claims {
			claim := &index.Claims[j]
			if claim.Status == relationship.Status && len(claim.SubjectIDs) > 0 && endsOf(claim.SubjectIDs, relationship) && cites(claim.EvidenceIDs, relationship.EvidenceIDs) {
				paired[relationship.ID] = claim.ID
				break
			}
		}
	}
	return paired
}

func endsOf(subjects []string, relationship *core.Relationship) bool {
	for _, subject := range subjects {
		if subject != relationship.From && subject != relationship.To {
			return false
		}
	}
	return true
}

func cites(cited, lines []string) bool {
	all := map[string]bool{}
	for _, id := range cited {
		all[id] = true
	}
	for _, id := range lines {
		if !all[id] {
			return false
		}
	}
	return true
}
