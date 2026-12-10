package query

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// What the front matter of a decision record gave (ADR 0186) is read back from the claims the
// extractor wrote, here and nowhere else in the read path (ADR 0187).
const (
	datePrefix = "Recorded date: "
	tagsPrefix = "Tags: "
)

var isoDay = regexp.MustCompile(`^\d{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12]\d|3[01])$`)

// DecisionEntry is a decision record as a timeline shows it.
type DecisionEntry struct {
	Entity *core.Entity
	// Empty when no date is recorded.
	Date string
	Tags []string
	// The decisions it supersedes, and those that supersede it.
	Supersedes, SupersededBy []string
	// When it is superseded: the decision that is the rule now, at the end of the chain of
	// replacements. Empty when it is not superseded, or when the chain forks or turns in a circle.
	Current string
}

// DecisionsRequestSchema is what a timeline may be asked for.
var DecisionsRequestSchema = schema.Object(
	schema.Field{Key: "tags", Schema: schema.Optional(schema.Array(schema.String().Trim().Min(1).Max(40)).Max(10))},
	schema.Field{Key: "since", Schema: schema.Optional(schema.String().Pattern(`^\d{4}-\d{2}-\d{2}$`, "must be a day written YYYY-MM-DD"))},
)

// DecisionsRequest asks for the decisions of a timeline.
type DecisionsRequest struct {
	// Only the decisions that carry every one of these tags. Compared lower-cased.
	Tags []string
	// Only the decisions recorded on or after this day (YYYY-MM-DD). Empty for every one.
	Since string
}

// claimText is the statement of the claim of an entity with an ID ending in suffix, without the
// prefix and the full stop the extractor wrote around it.
func claimText(graph *core.Graph, entityID, suffix, prefix string) string {
	for _, claim := range graph.ClaimsAbout(entityID) {
		if claim.ID == "claim:"+entityID+suffix && strings.HasPrefix(claim.Statement, prefix) {
			return strings.TrimSuffix(strings.TrimPrefix(claim.Statement, prefix), ".")
		}
	}
	return ""
}

// TagsOf returns the tags the front matter of a record gave it, or nil.
func TagsOf(graph *core.Graph, entityID string) []string {
	text := claimText(graph, entityID, "/tags", tagsPrefix)
	if text == "" {
		return nil
	}
	return strings.Split(text, ", ")
}

// taggedWithEvery returns the entities of an index whose tags hold every one wanted.
func taggedWithEvery(index *core.Index, wanted []string) map[string]bool {
	lowered := make([]string, len(wanted))
	for i, tag := range wanted {
		lowered[i] = jstext.ToLower(strings.TrimSpace(tag))
	}
	out := map[string]bool{}
	for i := range index.Claims {
		claim := &index.Claims[i]
		if len(claim.SubjectIDs) != 1 || claim.ID != "claim:"+claim.SubjectIDs[0]+"/tags" || !strings.HasPrefix(claim.Statement, tagsPrefix) {
			continue
		}
		if hasEveryTag(strings.Split(strings.TrimSuffix(strings.TrimPrefix(claim.Statement, tagsPrefix), "."), ", "), lowered) {
			out[claim.SubjectIDs[0]] = true
		}
	}
	return out
}

// DateOf returns the day a record says it was decided, or "".
func DateOf(graph *core.Graph, entityID string) string {
	if day := claimText(graph, entityID, "/date", datePrefix); isoDay.MatchString(day) {
		return day
	}
	return ""
}

func supersession(graph *core.Graph, entityID string) (supersedes, supersededBy []string) {
	for _, edge := range graph.RelationshipsOf(entityID) {
		if edge.Type != "supersedes" {
			continue
		}
		if edge.From == entityID {
			supersedes = append(supersedes, edge.To)
		} else if edge.To == entityID {
			supersededBy = append(supersededBy, edge.From)
		}
	}
	sort.Strings(supersedes)
	sort.Strings(supersededBy)
	return supersedes, supersededBy
}

// DecisionOf returns what the timeline knows of one decision.
func DecisionOf(graph *core.Graph, entity *core.Entity) DecisionEntry {
	entry := DecisionEntry{Entity: entity, Date: DateOf(graph, entity.ID), Tags: TagsOf(graph, entity.ID)}
	entry.Supersedes, entry.SupersededBy = supersession(graph, entity.ID)
	if len(entry.SupersededBy) == 1 {
		seen := map[string]bool{entity.ID: true}
		at := entry.SupersededBy[0]
		for {
			if seen[at] {
				at = ""
				break
			}
			seen[at] = true
			_, next := supersession(graph, at)
			if len(next) == 0 {
				break
			}
			if len(next) > 1 {
				at = ""
				break
			}
			at = next[0]
		}
		entry.Current = at
	}
	return entry
}

// Decisions returns the decisions of the index, newest first; those without a date come last,
// in the order of their IDs. The failure code is invalid_request.
func Decisions(graph *core.Graph, request DecisionsRequest) ([]DecisionEntry, *core.Failure) {
	if request.Since != "" && !isoDay.MatchString(request.Since) {
		return nil, &core.Failure{Code: "invalid_request", Message: "since: must be a day written YYYY-MM-DD"}
	}
	wanted := make([]string, len(request.Tags))
	for i, tag := range request.Tags {
		wanted[i] = jstext.ToLower(strings.TrimSpace(tag))
	}
	out := []DecisionEntry{}
	for _, entity := range graph.EntitiesOfCoreType("decision") {
		entry := DecisionOf(graph, entity)
		if request.Since != "" && (entry.Date == "" || entry.Date < request.Since) {
			continue
		}
		if !hasEveryTag(entry.Tags, wanted) {
			continue
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Date == "") != (b.Date == "") {
			return a.Date != ""
		}
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		return a.Entity.ID < b.Entity.ID
	})
	return out, nil
}

func hasEveryTag(tags, wanted []string) bool {
	for _, tag := range wanted {
		found := false
		for _, have := range tags {
			found = found || have == tag
		}
		if !found {
			return false
		}
	}
	return true
}

// Replaced returns the decisions among ids that another decision supersedes, in the order of
// ids: what a context or an impact must not present as the rule now (ADR 0187).
func Replaced(graph *core.Graph, ids []string) []DecisionEntry {
	out := []DecisionEntry{}
	for _, id := range ids {
		entity := graph.Entity(id)
		if entity == nil || graph.CoreTypeOf(entity.Type) != "decision" {
			continue
		}
		if entry := DecisionOf(graph, entity); len(entry.SupersededBy) > 0 {
			out = append(out, entry)
		}
	}
	return out
}

// JSON returns the entry as a JSON object.
func (d DecisionEntry) JSON() any {
	list := func(values []string) []any {
		out := []any{}
		for _, value := range values {
			out = append(out, value)
		}
		return out
	}
	out := jsonx.Object{
		{Key: "id", Value: d.Entity.ID},
		{Key: "name", Value: d.Entity.Name},
		{Key: "status", Value: d.Entity.Status},
	}
	if d.Date != "" {
		out = append(out, jsonx.Member{Key: "date", Value: d.Date})
	} else {
		out = append(out, jsonx.Member{Key: "date", Value: nil})
	}
	out = append(out,
		jsonx.Member{Key: "tags", Value: list(d.Tags)},
		jsonx.Member{Key: "supersedes", Value: list(d.Supersedes)},
		jsonx.Member{Key: "supersededBy", Value: list(d.SupersededBy)},
	)
	if d.Current != "" {
		out = append(out, jsonx.Member{Key: "current", Value: d.Current})
	} else {
		out = append(out, jsonx.Member{Key: "current", Value: nil})
	}
	return out
}
