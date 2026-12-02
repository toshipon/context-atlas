package domainfeatures

import (
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// ---------------------------------------------------------------------------------------------
// The map of features (ADR 0029)
//
// What `atlas features`, the `features` tool of `atlas mcp` and `atlas export --format
// feature-map` say: each feature and foundation the index records, with its category, its
// documents, its sub-features, its entry points, the components its documents name and what is
// not known, each with the lines it rests on. It is read from the records alone.
// ---------------------------------------------------------------------------------------------

// Cited is a record the map names, with where its evidence is.
type Cited struct {
	ID, Name, Status string
	// The kind of an entry point, the role of a document, the key of a component.
	Kind     string
	Evidence []core.Locator
}

// MapFeature is one feature of the map.
type MapFeature struct {
	ID, Name, Status string
	// FeatureType, or a type of what is not a feature a user reaches (ADR 0031).
	Type string
	// The feature a mechanism is part of, when one is recorded.
	PartOf                                               string
	Category                                             string
	Categories                                           []string
	Documents, SubFeatures, Entries, Components, Caveats []Cited
	Evidence                                             []core.Locator
	// Of a command of the README: the code that implements it (ADR 0081); the directories of
	// that code, the tests named for its word and the decision records about it (ADR 0115).
	Code, Packages, Tests, Decisions []Cited
}

// Foundation says whether the feature is not one a user reaches: a foundation of the system, a
// mechanism, a rule or a procedure.
func (f MapFeature) Foundation() bool { return f.Type != FeatureType }

// Kind is what the documents of the feature are, as the map says it.
func (f MapFeature) Kind() string { return mapKinds[f.Type] }

// mapKinds are the kinds as the map says them, in the order it lists them.
var mapKinds = map[string]string{FeatureType: "feature", OperatorType: "operator", MechanismType: "mechanism", RuleType: "rule", ProcedureType: "procedure", FoundationType: "foundation"}
var mapOrder = map[string]int{FeatureType: 0, OperatorType: 1, MechanismType: 2, RuleType: 3, ProcedureType: 4, FoundationType: 5}

// Map is the features the index records, features before foundations, in the order of their
// categories and names. componentOf gives the key of the component a call of a module is part
// of, or empty.
func Map(graph *core.Graph, index *core.Index, componentOf func(entityID string) string) []MapFeature {
	locators := func(ids []string) []core.Locator {
		out := []core.Locator{}
		for _, id := range ids {
			if resolved := graph.Evidence(id); resolved != nil {
				out = append(out, resolved.Record.Locator)
			}
		}
		return out
	}
	var out []MapFeature
	for i := range index.Entities {
		entity := &index.Entities[i]
		if _, mapped := mapKinds[entity.Type]; !mapped {
			continue
		}
		feature := MapFeature{ID: entity.ID, Name: entity.Name, Status: entity.Status, Type: entity.Type,
			Categories: strings.Split(entity.Description, " · "), Evidence: locators(entity.EvidenceIDs)}
		components := map[string]*Cited{}
		var keys []string
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			other := graph.Entity(edge.To)
			if edge.To == entity.ID {
				other = graph.Entity(edge.From)
			}
			if other == nil {
				continue
			}
			cited := Cited{ID: other.ID, Name: other.Name, Status: edge.Status, Evidence: locators(edge.EvidenceIDs)}
			switch {
			case edge.Type == "part_of" && edge.From == entity.ID && other.Type == CategoryType:
				feature.Category = other.Name
			case edge.Type == "part_of" && edge.From == entity.ID && (other.Type == FeatureType || other.Type == OperatorType):
				feature.PartOf = other.Name
			case edge.Type == "part_of" && edge.To == entity.ID && other.Type == MechanismType:
				cited.Evidence = locators(edge.EvidenceIDs)
				cited.Kind = "mechanism"
				feature.SubFeatures = append(feature.SubFeatures, cited)
			case edge.Type == "part_of" && edge.To == entity.ID && other.Type == SubFeatureType:
				cited.Evidence = locators(other.EvidenceIDs)
				feature.SubFeatures = append(feature.SubFeatures, cited)
			case edge.Type == SpecifiedIn || edge.Type == DesignedIn:
				cited.Kind = map[string]string{SpecifiedIn: RoleRequirements, DesignedIn: RoleDesign}[edge.Type]
				feature.Documents = append(feature.Documents, cited)
			case edge.Type == ReachedBy:
				cited.Kind = other.Description
				feature.Entries = append(feature.Entries, cited)
			case edge.Type == Uses:
				key := componentOf(other.ID)
				if key == "" {
					key = strings.TrimPrefix(other.Name, "module.")
				}
				if known := components[key]; known != nil {
					known.Evidence = append(known.Evidence, cited.Evidence...)
					continue
				}
				cited.Kind, cited.Name = key, key
				components[key] = &cited
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			components[key].Evidence = distinct(components[key].Evidence)
			feature.Components = append(feature.Components, *components[key])
		}
		for _, claim := range graph.ClaimsAbout(entity.ID) {
			feature.Caveats = append(feature.Caveats, Cited{ID: claim.ID, Name: claim.Statement, Status: claim.Status, Evidence: locators(claim.EvidenceIDs)})
		}
		for _, list := range [][]Cited{feature.Documents, feature.SubFeatures, feature.Entries, feature.Caveats} {
			sort.SliceStable(list, func(i, j int) bool { return lessLocated(list[i], list[j]) })
		}
		out = append(out, feature)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Type != b.Type {
			return mapOrder[a.Type] < mapOrder[b.Type]
		}
		if a.Category != b.Category {
			return jstext.Less(a.Category, b.Category)
		}
		return jstext.Less(a.Name, b.Name)
	})
	return out
}

func lessLocated(a, b Cited) bool {
	if len(a.Evidence) > 0 && len(b.Evidence) > 0 {
		x, y := a.Evidence[0], b.Evidence[0]
		if x.Path != y.Path {
			return jstext.Less(x.Path, y.Path)
		}
		if x.Lines != nil && y.Lines != nil && x.Lines.Start != y.Lines.Start {
			return x.Lines.Start < y.Lines.Start
		}
	}
	return jstext.Less(a.Name, b.Name)
}

func distinct(locators []core.Locator) []core.Locator {
	seen := map[string]bool{}
	var out []core.Locator
	for _, locator := range locators {
		key := LocatorText(locator)
		if !seen[key] {
			seen[key] = true
			out = append(out, locator)
		}
	}
	return out
}

// LocatorText is where a locator points, as `source path:start-end`.
func LocatorText(locator core.Locator) string {
	text := locator.SourceID + " " + locator.Path
	if lines := locator.Lines; lines != nil {
		text += ":" + strconv.Itoa(lines.Start)
		if lines.End != lines.Start {
			text += "-" + strconv.Itoa(lines.End)
		}
	}
	return text
}

// LocatorsJSON are locators as the map holds them.
func LocatorsJSON(locators []core.Locator) []any {
	out := []any{}
	for _, locator := range locators {
		object := jsonx.Object{{Key: "sourceId", Value: locator.SourceID}, {Key: "path", Value: locator.Path}}
		if lines := locator.Lines; lines != nil {
			object = append(object, jsonx.Member{Key: "lines", Value: jsonx.Object{{Key: "start", Value: lines.Start}, {Key: "end", Value: lines.End}}})
		}
		out = append(out, object)
	}
	return out
}

func citedJSON(list []Cited, kind string) []any {
	out := []any{}
	for _, cited := range list {
		object := jsonx.Object{{Key: "id", Value: cited.ID}, {Key: "name", Value: cited.Name}, {Key: "status", Value: cited.Status}}
		if kind != "" {
			object = append(object, jsonx.Member{Key: kind, Value: cited.Kind})
		}
		out = append(out, append(object, jsonx.Member{Key: "evidence", Value: LocatorsJSON(cited.Evidence)}))
	}
	return out
}

// JSON is the feature as `atlas features --json` prints it.
func (f MapFeature) JSON() jsonx.Object {
	categories := []any{}
	for _, category := range f.Categories {
		categories = append(categories, category)
	}
	out := jsonx.Object{
		{Key: "id", Value: f.ID}, {Key: "name", Value: f.Name}, {Key: "kind", Value: f.Kind()}, {Key: "status", Value: f.Status},
		{Key: "category", Value: f.Category}, {Key: "categories", Value: categories},
	}
	if f.PartOf != "" {
		out = append(out, jsonx.Member{Key: "partOf", Value: f.PartOf})
	}
	return append(out, jsonx.Object{
		{Key: "evidence", Value: LocatorsJSON(f.Evidence)},
		{Key: "documents", Value: citedJSON(f.Documents, "role")},
		{Key: "subFeatures", Value: citedJSON(f.SubFeatures, "")},
		{Key: "entries", Value: citedJSON(f.Entries, "kind")},
		{Key: "components", Value: citedJSON(f.Components, "")},
		{Key: "notKnown", Value: citedJSON(f.Caveats, "")},
	}...)
}

// Category is a category of the map with who it is for (ADR 0030).
type Category struct {
	ID, Name, Audience string
	// Features (not foundations) recorded in it.
	Features int
	rank     int
}

// Categories are the categories the index records in the order a reader is shown them: those
// a user reaches, in the order of the rules, then those of neither, then those of how the system
// is built; within each, the categories of most features first, then by name. rulesOf gives the
// rules of the source a category was read from.
func Categories(graph *core.Graph, index *core.Index, rulesOf func(sourceID string) Rules) []Category {
	var out []Category
	for i := range index.Entities {
		entity := &index.Entities[i]
		if entity.Type != CategoryType {
			continue
		}
		sourceID := ""
		if len(entity.EvidenceIDs) > 0 {
			if resolved := graph.Evidence(entity.EvidenceIDs[0]); resolved != nil {
				sourceID = resolved.Record.Locator.SourceID
			}
		}
		category := Category{ID: entity.ID, Name: entity.Name}
		category.Audience, category.rank = rulesOf(sourceID).Audience(entity.Name)
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if from := graph.Entity(edge.From); edge.Type == "part_of" && edge.To == entity.ID && from != nil && from.Type == FeatureType {
				category.Features++
			}
		}
		out = append(out, category)
	}
	place := map[string]int{AudienceUser: 0, AudienceOther: 1, AudienceTechnical: 2}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Audience != b.Audience {
			return place[a.Audience] < place[b.Audience]
		}
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.Features != b.Features {
			return a.Features > b.Features
		}
		return jstext.Less(a.Name, b.Name)
	})
	return out
}

// JSON is the category as the data document of the explorer holds it.
func (c Category) JSON() jsonx.Object {
	return jsonx.Object{{Key: "id", Value: c.ID}, {Key: "name", Value: c.Name}, {Key: "audience", Value: c.Audience}, {Key: "features", Value: c.Features}}
}

// MapNotice travels with the map.
const MapNotice = "Worked out from the names and the headings of the documents: every feature, part, entry point and component here is an inference, with the lines it rests on. What a list leaves out is not recorded, which does not mean that the system lacks it."

// JudgedParent is the feature a record a model judged to be a mechanism works for, worked out at
// the time the explorer is written (ADR 0033): by the same strong evidence as a mechanism the
// rules decided (a shared stem, a heading that says it is for the feature, the feature listing
// it), else by the feature the model named, which the check found in a line it cites.
type JudgedParent struct {
	ID, ParentID string
	// "name", "heading", "list" or "model".
	By string
	// The evidence of the heading or the part that says it; empty for a name or the model.
	EvidenceID string
}

// ParentOfJudged finds the feature a judged mechanism works for, or false. named is the feature
// the model said, empty when it said none.
func ParentOfJudged(graph *core.Graph, index *core.Index, id, named string, rules Rules) (JudgedParent, bool) {
	self := graph.Entity(id)
	if self == nil {
		return JudgedParent{}, false
	}
	source := sourceOf(graph, self)
	var candidates []*core.Entity
	for i := range index.Entities {
		entity := &index.Entities[i]
		if entity.ID != id && (entity.Type == FeatureType || entity.Type == OperatorType) && sourceOf(graph, entity) == source && len([]rune(normal(entity.Name))) >= 2 {
			candidates = append(candidates, entity)
		}
	}
	key := normal(self.Name)
	longest := func(match func(*core.Entity) (bool, string)) (*core.Entity, string) {
		var found *core.Entity
		evidence := ""
		for _, candidate := range candidates {
			if ok, cited := match(candidate); ok && (found == nil || len(normal(candidate.Name)) > len(normal(found.Name))) {
				found, evidence = candidate, cited
			}
		}
		return found, evidence
	}
	if found, _ := longest(func(candidate *core.Entity) (bool, string) { return stem(normal(candidate.Name), key), "" }); found != nil {
		return JudgedParent{ID: id, ParentID: found.ID, By: "name"}, true
	}
	headings := headingsOf(graph, self)
	if found, cited := longest(func(candidate *core.Entity) (bool, string) {
		for _, heading := range headings {
			named := normal(heading.Name)
			if at := strings.Index(named, normal(candidate.Name)); at >= 0 && rules.forAFeature(named[at+len(normal(candidate.Name)):]) {
				return true, first(heading.EvidenceIDs)
			}
		}
		return false, ""
	}); found != nil {
		return JudgedParent{ID: id, ParentID: found.ID, By: "heading", EvidenceID: cited}, true
	}
	if found, cited := longest(func(candidate *core.Entity) (bool, string) {
		for _, edge := range graph.RelationshipsOf(candidate.ID) {
			if part := graph.Entity(edge.From); edge.Type == "part_of" && edge.To == candidate.ID && part != nil && part.Type == SubFeatureType && strings.Contains(normal(part.Name), key) {
				return true, first(part.EvidenceIDs)
			}
		}
		return false, ""
	}); found != nil {
		return JudgedParent{ID: id, ParentID: found.ID, By: "list", EvidenceID: cited}, true
	}
	for _, candidate := range candidates {
		if named != "" && candidate.Name == named {
			return JudgedParent{ID: id, ParentID: candidate.ID, By: "model"}, true
		}
	}
	return JudgedParent{}, false
}

// JSON is the parent as the data document of the explorer holds it.
func (p JudgedParent) JSON() jsonx.Object {
	out := jsonx.Object{{Key: "id", Value: p.ID}, {Key: "parentId", Value: p.ParentID}, {Key: "by", Value: p.By}}
	if p.EvidenceID != "" {
		out = append(out, jsonx.Member{Key: "evidenceId", Value: p.EvidenceID})
	}
	return out
}

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func sourceOf(graph *core.Graph, entity *core.Entity) string {
	if len(entity.EvidenceIDs) > 0 {
		if resolved := graph.Evidence(entity.EvidenceIDs[0]); resolved != nil {
			return resolved.Record.Locator.SourceID
		}
	}
	return ""
}

// headingsOf are the sections below the titles of the documents of a feature.
func headingsOf(graph *core.Graph, entity *core.Entity) []*core.Entity {
	var out []*core.Entity
	var below func(id string)
	below = func(id string) {
		for _, edge := range graph.RelationshipsOf(id) {
			if part := graph.Entity(edge.From); edge.Type == "part_of" && edge.To == id && part != nil && part.Type == sectionType {
				out = append(out, part)
				below(part.ID)
			}
		}
	}
	for _, edge := range graph.RelationshipsOf(entity.ID) {
		if edge.From == entity.ID && (edge.Type == SpecifiedIn || edge.Type == DesignedIn) {
			below(edge.To)
		}
	}
	return out
}

// HasParent says whether the index records a feature that a mechanism is part of.
func HasParent(graph *core.Graph, id string) bool {
	for _, edge := range graph.RelationshipsOf(id) {
		if other := graph.Entity(edge.To); edge.Type == "part_of" && edge.From == id && other != nil && (other.Type == FeatureType || other.Type == OperatorType) {
			return true
		}
	}
	return false
}

// Commands are the features of a project no document of features names (ADR 0055, 0062): the
// commands its README shows, each once, in the order the README shows them. A command is a
// capability named by a program and a word, the program the name of two of them at least. Code
// is what implements each, directories first and then files, each in the order of their paths
// (ADR 0081).
func Commands(graph *core.Graph, index *core.Index) []MapFeature {
	entities := make([]*core.Entity, len(index.Entities))
	for i := range index.Entities {
		entities[i] = &index.Entities[i]
	}
	locate := func(id string) (core.Locator, bool) {
		if resolved := graph.Evidence(id); resolved != nil {
			return resolved.Record.Locator, true
		}
		return core.Locator{}, false
	}
	cite := func(entity *core.Entity, status string) Cited {
		cited := Cited{ID: entity.ID, Name: entity.Name, Status: status, Kind: entity.Type}
		if len(entity.EvidenceIDs) > 0 {
			if locator, found := locate(entity.EvidenceIDs[0]); found {
				cited.Evidence = []core.Locator{locator}
			}
		}
		return cited
	}
	var out []MapFeature
	for _, one := range commandsAmong(entities, locate) {
		feature := MapFeature{ID: one.entity.ID, Name: one.entity.Name, Type: one.entity.Type, Status: one.entity.Status}
		if one.locator.Path != "" {
			feature.Evidence = []core.Locator{one.locator}
		}
		var directories, files []Cited
		for _, edge := range graph.RelationshipsOf(one.entity.ID) {
			code := graph.Entity(edge.From)
			if edge.Type != "implements" || edge.To != one.entity.ID || code == nil {
				continue
			}
			cited := Cited{ID: code.ID, Name: code.Name, Status: edge.Status, Kind: code.Type}
			if len(code.EvidenceIDs) > 0 {
				if locator, found := locate(code.EvidenceIDs[0]); found {
					cited.Evidence = []core.Locator{locator}
				}
			}
			if code.Type == "code:directory" {
				directories = append(directories, cited)
			} else {
				files = append(files, cited)
			}
		}
		for _, list := range [][]Cited{directories, files} {
			sort.SliceStable(list, func(i, j int) bool { return jstext.Less(list[i].Name, list[j].Name) })
		}
		feature.Code = append(directories, files...)
		feature.Packages = packagesOf(graph, feature.Code, cite)
		feature.Tests = testsNamed(entities, one.word(), cite)
		feature.Decisions = decisionsAbout(graph, entities, one.entity, feature.Code, cite)
		out = append(out, feature)
	}
	return out
}
