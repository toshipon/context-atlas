package wiki

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Topics a page of the wiki (or a component) is asked to cover when the excerpts support them.
// A missing topic is skipped, except rationale: the model says the reason is not recorded.
const (
	TopicPurpose          = "purpose"
	TopicUsers            = "users"
	TopicFeatures         = "features"
	TopicArchitecture     = "architecture"
	TopicResponsibilities = "responsibilities"
	TopicDependencies     = "dependencies"
	TopicOperations       = "operations"
	TopicRationale        = "rationale"
	TopicImplementation   = "implementation"
)

const (
	topicCovered = "covered"
	topicMissing = "missing"
)

// Standing of a traced fact: what the system does now, what was decided earlier, or an
// unresolved disagreement. Never invents a side as right.
const (
	StandingCurrent    = "current"
	StandingHistorical = "historical"
	StandingDisputed   = "disputed"
)

// topicsFor are the topics each page kind (and a component) is asked to cover, in reading order.
var topicsFor = map[string][]string{
	KindOverview:     {TopicPurpose, TopicUsers, TopicFeatures, TopicArchitecture, TopicRationale, TopicImplementation},
	KindArchitecture: {TopicArchitecture, TopicResponsibilities, TopicDependencies, TopicRationale, TopicImplementation},
	KindData:         {TopicPurpose, TopicImplementation, TopicDependencies, TopicRationale},
	KindOperations:   {TopicOperations, TopicDependencies, TopicRationale, TopicImplementation},
	KindFlow:         {TopicPurpose, TopicOperations, TopicImplementation, TopicRationale},
	KindFeature:      {TopicPurpose, TopicUsers, TopicImplementation, TopicDependencies, TopicRationale},
	"component":      {TopicPurpose, TopicResponsibilities, TopicDependencies, TopicImplementation, TopicRationale},
	LayersSubject:    {TopicArchitecture, TopicResponsibilities, TopicDependencies},
	DecisionsSubject: {TopicRationale, TopicPurpose, TopicImplementation},
}

// topicStatus is one topic as a model is told it: covered when excerpts can support it.
func topicStatus(id, status string) jsonx.Object {
	return jsonx.Object{{Key: "id", Value: id}, {Key: "status", Value: status}}
}

// topicsList is facts.topics for a page: each required topic, covered when evidenceOf says so.
func topicsList(kind string, evidenceOf map[string]bool) []any {
	ids := topicsFor[kind]
	if len(ids) == 0 {
		ids = topicsFor[KindOverview]
	}
	out := make([]any, 0, len(ids))
	for _, id := range ids {
		status := topicMissing
		if evidenceOf[id] {
			status = topicCovered
		}
		out = append(out, topicStatus(id, status))
	}
	return out
}

func holds(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

// classifyEvidence tags a piece of evidence by which topics it can support, from the records
// that cite it. Classification uses types and claim suffixes only: never the text of a document.
func classifyEvidence(graph *core.Graph, evidenceID string) []string {
	if graph == nil || evidenceID == "" {
		return nil
	}
	seen := map[string]bool{}
	add := func(topic string) {
		if topic != "" {
			seen[topic] = true
		}
	}
	for _, entity := range graph.Entities() {
		if !holds(entity.EvidenceIDs, evidenceID) {
			continue
		}
		switch graph.CoreTypeOf(entity.Type) {
		case "project":
			add(TopicPurpose)
		case "requirement":
			add(TopicPurpose)
			add(TopicRationale)
		case "decision":
			add(TopicRationale)
			add(TopicArchitecture)
		case "configuration", "resource":
			add(TopicImplementation)
		case "component":
			add(TopicResponsibilities)
			add(TopicImplementation)
		case "issue":
			add(TopicRationale)
		}
		if strings.Contains(entity.Type, "flow") || strings.Contains(entity.Type, "step") {
			add(TopicOperations)
		}
		if strings.Contains(entity.Type, "feature") {
			add(TopicFeatures)
			add(TopicPurpose)
		}
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			if !holds(claim.EvidenceIDs, evidenceID) {
				continue
			}
			switch {
			case strings.HasSuffix(claim.ID, "/context"):
				add(TopicRationale)
			case strings.HasSuffix(claim.ID, "/decision"):
				add(TopicRationale)
				add(TopicImplementation)
			case claim.Status == core.Conflict:
				add(TopicRationale)
			}
		}
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if !holds(edge.EvidenceIDs, evidenceID) {
				continue
			}
			switch edge.Type {
			case "depends_on", "implements":
				add(TopicDependencies)
				add(TopicImplementation)
			case "decided_by", "justified_by", "satisfies":
				add(TopicRationale)
				add(TopicImplementation)
			case "contradicts", "affects":
				add(TopicRationale)
			case "part_of":
				add(TopicArchitecture)
			}
		}
	}
	out := make([]string, 0, len(seen))
	for topic := range seen {
		out = append(out, topic)
	}
	sort.Strings(out)
	return out
}

// coverageFromEvidence maps topics to whether any of the wanted evidence can support them.
func coverageFromEvidence(graph *core.Graph, evidenceIDs []string) map[string]bool {
	out := map[string]bool{}
	for _, id := range evidenceIDs {
		for _, topic := range classifyEvidence(graph, id) {
			out[topic] = true
		}
	}
	return out
}

// markRationale sets rationale covered when a decision context claim can be sent, else missing
// even if other evidence was tagged rationale (a decision body without why).
func markRationale(coverage map[string]bool, graph *core.Graph, mayBeSent func(...string) bool) {
	if hasRationaleEvidence(graph, mayBeSent) {
		coverage[TopicRationale] = true
		return
	}
	coverage[TopicRationale] = false
}

// hasRationaleEvidence says whether a decision with a context claim can be sent.
func hasRationaleEvidence(graph *core.Graph, mayBeSent func(...string) bool) bool {
	if graph == nil {
		return false
	}
	for _, entity := range graph.EntitiesOfCoreType("decision") {
		if !mayBeSent(entity.ID) {
			continue
		}
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			if strings.HasSuffix(claim.ID, "/context") && len(claim.EvidenceIDs) > 0 {
				return true
			}
		}
	}
	return false
}

// sourceOK says whether evidence belongs to an opted-in source.
func sourceOK(graph *core.Graph, evidenceID string, sources map[string]bool) bool {
	resolved := graph.Evidence(evidenceID)
	return resolved != nil && sources[resolved.Record.Locator.SourceID]
}

// traceFacts are requirement → decision → setting chains the graph already holds, for a model
// to connect them without inventing links. Only records that may be sent are named.
func traceFacts(graph *core.Graph, mayBeSent func(...string) bool) []any {
	if graph == nil {
		return []any{}
	}
	type chain struct {
		requirement, decision, setting string
		standing                       string
	}
	var out []chain
	seen := map[string]bool{}
	for _, entity := range graph.EntitiesOfCoreType("configuration") {
		if !mayBeSent(entity.ID) {
			continue
		}
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if edge.From != entity.ID || edge.Type != "decided_by" {
				continue
			}
			decision := graph.Entity(edge.To)
			if decision == nil || !mayBeSent(decision.ID) {
				continue
			}
			requirementName := ""
			for _, justified := range graph.RelationshipsOf(decision.ID) {
				if justified.From == decision.ID && justified.Type == "justified_by" {
					if req := graph.Entity(justified.To); req != nil && mayBeSent(req.ID) {
						requirementName = req.Name
						break
					}
				}
			}
			standing := StandingCurrent
			if edge.Status == core.Proposal {
				standing = StandingHistorical
			}
			for _, about := range graph.RelationshipsOf(entity.ID) {
				if about.Type == "contradicts" || about.Status == core.Conflict {
					standing = StandingDisputed
					break
				}
			}
			for _, claim := range graph.ClaimsAbout(entity.ID) {
				if claim.Status == core.Conflict {
					standing = StandingDisputed
					break
				}
			}
			key := requirementName + "\n" + decision.Name + "\n" + entity.Name
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, chain{requirementName, decision.Name, entity.Name, standing})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].decision != out[j].decision {
			return jstext.Less(out[i].decision, out[j].decision)
		}
		return jstext.Less(out[i].setting, out[j].setting)
	})
	listed := make([]any, 0, len(out))
	for _, one := range out {
		object := jsonx.Object{
			{Key: "decision", Value: one.decision},
			{Key: "setting", Value: one.setting},
			{Key: "standing", Value: one.standing},
		}
		if one.requirement != "" {
			object = append(jsonx.Object{{Key: "requirement", Value: one.requirement}}, object...)
		}
		listed = append(listed, object)
	}
	return listed
}

// disputeFacts are unresolved disagreements the graph records (conflict claims), named without
// picking a side.
func disputeFacts(graph *core.Graph, mayBeSent func(...string) bool) []any {
	if graph == nil {
		return []any{}
	}
	var out []any
	seen := map[string]bool{}
	for _, entity := range graph.Entities() {
		if !mayBeSent(entity.ID) {
			continue
		}
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			if claim.Status != core.Conflict || len(claim.EvidenceIDs) == 0 || seen[claim.ID] {
				continue
			}
			ok := true
			subjects := make([]any, 0, len(claim.SubjectIDs))
			for _, id := range claim.SubjectIDs {
				if !mayBeSent(id) {
					ok = false
					break
				}
				if named := graph.Entity(id); named != nil {
					subjects = append(subjects, named.Name)
				}
			}
			if !ok {
				continue
			}
			seen[claim.ID] = true
			out = append(out, jsonx.Object{
				{Key: "statement", Value: claim.Statement},
				{Key: "subjects", Value: subjects},
				{Key: "standing", Value: StandingDisputed},
			})
		}
	}
	return out
}

// connectedEvidence is evidence of requirement → decision → setting chains, most wanted first.
func connectedEvidence(graph *core.Graph, mayBeSent func(...string) bool, sources map[string]bool, labelOf func(string) string) []struct {
	id, label string
} {
	var out []struct{ id, label string }
	seen := map[string]bool{}
	add := func(evidenceID, label string) {
		if evidenceID == "" || seen[evidenceID] || !sourceOK(graph, evidenceID, sources) {
			return
		}
		seen[evidenceID] = true
		if label == "" {
			label = labelOf(evidenceID)
		}
		out = append(out, struct{ id, label string }{evidenceID, label})
	}
	addEntity := func(id string) {
		entity := graph.Entity(id)
		if entity == nil || !mayBeSent(id) || len(entity.EvidenceIDs) == 0 {
			return
		}
		add(entity.EvidenceIDs[0], entity.Name)
	}
	for _, entity := range graph.EntitiesOfCoreType("configuration") {
		if !mayBeSent(entity.ID) {
			continue
		}
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if edge.From != entity.ID || edge.Type != "decided_by" {
				continue
			}
			decision := graph.Entity(edge.To)
			if decision == nil || !mayBeSent(decision.ID) {
				continue
			}
			for _, justified := range graph.RelationshipsOf(decision.ID) {
				if justified.From == decision.ID && justified.Type == "justified_by" {
					addEntity(justified.To)
				}
			}
			addEntity(decision.ID)
			for _, claim := range graph.ClaimsAbout(decision.ID) {
				if (strings.HasSuffix(claim.ID, "/context") || strings.HasSuffix(claim.ID, "/decision")) && len(claim.EvidenceIDs) > 0 {
					add(claim.EvidenceIDs[0], decision.Name)
				}
			}
			addEntity(entity.ID)
			for _, about := range graph.RelationshipsOf(entity.ID) {
				if about.Type != "contradicts" {
					continue
				}
				if len(about.EvidenceIDs) > 0 {
					add(about.EvidenceIDs[0], labelOf(about.EvidenceIDs[0]))
				}
				addEntity(about.From)
			}
			for _, claim := range graph.ClaimsAbout(entity.ID) {
				if claim.Status == core.Conflict {
					for _, id := range claim.EvidenceIDs {
						add(id, labelOf(id))
					}
				}
			}
		}
	}
	return out
}
