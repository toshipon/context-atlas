package agent

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/query"
)

// PlanOptions says what explanations are planned from.
type PlanOptions struct {
	// The type of a section of a document (ADR 0027): the parts of the documents the
	// explanations of the project rest on.
	SectionType string
	// Pieces of evidence one task shows, at most. Zero means 24.
	MaxExcerpts int
	// Components explained one by one, at most, the largest first. Zero means 40.
	MaxComponents int
	// The kinds to plan. Empty: all.
	Kinds []string
	// The records of features (ADR 0029), when the index holds them: their types, and the
	// relationships to the title sections of the documents that specify and design them.
	Features FeatureTypes
	// The sources whose text may be sent (agentExtraction). A feature is named to a model only
	// when its documents are in one of them.
	Sources map[string]bool
}

// FeatureTypes are the names the records of features have.
type FeatureTypes struct {
	Feature, SpecifiedIn, DesignedIn string
	// The type of a feature operators use (ADR 0032): explained and judged like a feature.
	Operator string
	// Says of a feature whether the model is asked what its documents are (ADR 0031, 0032).
	// Nil asks of none.
	Undecided func(entityID string) bool
	// Says of a document whether it is of what is not a feature: how one works inside, a rule
	// across features, a procedure. The summary of the project takes only its title (ADR 0032).
	Aside func(sourceID, path string) bool
}

const (
	defaultMaxExcerpts   = 24
	defaultMaxComponents = 40
	// Resources of a component shown to explain it, and sections that name it.
	resourcesShown = 14
	sectionsShown  = 4
	// Lines of a section shown when only its heading is wanted.
	headingOnly = 1
)

var (
	// Of the parts that say how the environments differ.
	environmentHeading = jstext.MustCompile(`環境|environments?|stages?|本番|production|staging`, "i")
)

// AskOrder is the order explanations are planned and given a budget in (ADR 0028): what the
// system is, how it is built, how the environments differ and where to look come first, and
// the components after them, the largest first, so that a run short of tokens leaves out the
// smallest components and never the environments.
var AskOrder = []string{ExplainProject, ExplainArchitecture, ExplainEnvironments, ExplainPointers, ExplainFeature, ExplainWikiPage, ExplainWikiSection, ExplainComponent, ExplainRole, ExplainDecisionTitle, ExplainDecisionLine}

// planner holds what every task is planned from.
type planner struct {
	index    *core.Index
	graph    *core.Graph
	options  PlanOptions
	sections []*core.Entity
	children map[string]int
}

// PlanExplanations says which explanations to ask for and what each may rest on. It reads the
// records and no text: which lines are sent is decided here, what they say is not looked at.
func PlanExplanations(index *core.Index, graph *core.Graph, architecture components.Architecture, options PlanOptions) []ExplanationTask {
	if options.MaxExcerpts <= 0 {
		options.MaxExcerpts = defaultMaxExcerpts
	}
	if options.MaxComponents <= 0 {
		options.MaxComponents = defaultMaxComponents
	}
	p := &planner{index: index, graph: graph, options: options, children: map[string]int{}}
	for i := range index.Entities {
		if entity := &index.Entities[i]; entity.Type == options.SectionType && options.SectionType != "" {
			p.sections = append(p.sections, graph.Entity(entity.ID))
		}
	}
	for i := range index.Relationships {
		if edge := &index.Relationships[i]; edge.Type == "part_of" {
			p.children[edge.To]++
		}
	}
	sort.SliceStable(p.sections, func(i, j int) bool { return jstext.Less(p.sections[i].ID, p.sections[j].ID) })
	wanted := map[string]bool{}
	for _, kind := range options.Kinds {
		wanted[kind] = true
	}
	plans := map[string]func(components.Architecture) []ExplanationTask{
		ExplainProject:       p.project,
		ExplainArchitecture:  p.architecture,
		ExplainComponent:     p.components,
		ExplainEnvironments:  p.environments,
		ExplainPointers:      p.pointers,
		ExplainFeature:       p.features,
		ExplainRole:          p.roles,
		ExplainDecisionTitle: p.decisionTitles,
		ExplainDecisionLine:  p.decisionLines,
	}
	var out []ExplanationTask
	for _, kind := range AskOrder {
		if len(wanted) > 0 && !wanted[kind] || len(wanted) == 0 && OnlyWhenNamed[kind] {
			continue
		}
		plan, planned := plans[kind]
		if !planned {
			// The pages of the wiki are planned from the plan of the wiki (ADR 0039).
			continue
		}
		for _, task := range plan(architecture) {
			if len(task.Evidence) > 0 {
				out = append(out, task)
			}
		}
	}
	return out
}

func (p *planner) firstEvidence(id string) string {
	entity := p.graph.Entity(id)
	if entity == nil || len(entity.EvidenceIDs) == 0 {
		return ""
	}
	return entity.EvidenceIDs[0]
}

// add appends a piece of evidence once, up to the limit.
func (p *planner) add(list []Wanted, evidenceID, label string, lines int) []Wanted {
	if evidenceID == "" || len(list) >= p.options.MaxExcerpts {
		return list
	}
	for _, known := range list {
		if known.EvidenceID == evidenceID {
			return list
		}
	}
	return append(list, Wanted{EvidenceID: evidenceID, Label: label, Lines: lines})
}

// sectionsWhere are the sections whose heading or headings above it match, the parts without
// parts of their own first: a section with parts would show the parts' lines again.
func (p *planner) sectionsWhere(match func(*core.Entity) bool) []*core.Entity {
	var leaves, others []*core.Entity
	for _, section := range p.sections {
		if !match(section) {
			continue
		}
		if p.children[section.ID] == 0 {
			leaves = append(leaves, section)
		} else {
			others = append(others, section)
		}
	}
	return append(leaves, others...)
}

// project is planned by what a part of a document is for (ADR 0029): the READMEs at the top of
// each repository, the overviews, the scope and the users of the requirements, the lists of
// features, the main flows, and then the opening of every other document, taken from many files
// in turn. The components of the largest environment are given as facts.
func (p *planner) project(architecture components.Architecture) []ExplanationTask {
	// What a system is is spread over many short parts of many documents: the summary of the
	// project takes twice the excerpts of another task, a quarter of the usual from one file.
	pick := p.picker(max(3, p.options.MaxExcerpts/4))
	pick.capacity = 2 * p.options.MaxExcerpts
	parts := p.parts()
	facts := jsonx.Object{}
	var names []any
	projects := p.graph.EntitiesOfCoreType("project")
	for _, entity := range projects {
		names = append(names, entity.Name)
	}
	var capabilities []any
	for _, entity := range p.graph.EntitiesOfCoreType("capability") {
		capabilities = append(capabilities, entity.Name)
	}
	facts = append(facts,
		jsonx.Member{Key: "projects", Value: orEmpty(names)},
		jsonx.Member{Key: "capabilities", Value: orEmpty(capabilities)},
		jsonx.Member{Key: "environments", Value: environmentNames(architecture)},
	)
	if environment, found := largest(architecture); found {
		facts = append(facts, jsonx.Member{Key: "components", Value: componentList(environment)})
	}
	if features := p.featureList(); len(features) > 0 {
		facts = append(facts, jsonx.Member{Key: "features", Value: features})
	}
	if decisions := p.latestDecisions(); len(decisions) > 0 {
		facts = append(facts, jsonx.Member{Key: "decisions", Value: decisions})
	}
	// How a repository is built and kept is not what the service is: those parts are left out,
	// and a README at the top is given as its opening and each of its other parts, not whole.
	var kept []part
	aside := p.options.Features.Aside
	for i, section := range parts {
		if section.upkeep() || (aside != nil && section.depth > 1 && aside(section.sourceID, section.path)) {
			continue
		}
		if section.depth == 1 && atTop(section.path) {
			if lines := opening(parts, i); lines > 0 {
				pick.take(section.evidence, section.title(), lines, true)
				continue
			}
		}
		kept = append(kept, section)
	}
	parts = kept
	// The READMEs at the top, the title of each first.
	pick.inTurn(parts, projectRank, func(s part) bool { return atTop(s.path) && s.depth <= 2 }, 0, 0)
	for _, entity := range projects {
		pick.take(p.firstEvidence(entity.ID), entity.Name, 0, true)
	}
	tiers := []func(part) bool{
		// A document that is an overview, whole as far as an excerpt goes.
		func(s part) bool {
			return s.depth == 1 && (overviewDocument(s.path) || overviewHeading.MatchString(s.heading()))
		},
		func(s part) bool {
			return s.depth > 1 && aboutTheWhole(s.path) && overviewHeading.MatchString(s.heading())
		},
		func(s part) bool {
			return featureHeading.MatchString(s.heading()) || (aboutTheWhole(s.path) && useCaseHeading.MatchString(s.heading()))
		},
		func(s part) bool { return aboutTheWhole(s.path) && outOfScopeHeading.MatchString(s.heading()) },
		func(s part) bool { return aboutTheWhole(s.path) && scopeHeading.MatchString(s.heading()) },
		func(s part) bool { return aboutTheWhole(s.path) && flowHeading.MatchString(s.heading()) },
	}
	for _, tier := range tiers {
		pick.inTurn(parts, projectRank, tier, 0, 0)
	}
	// The title of every other document, by its heading only: what else there is.
	pick.inTurn(parts, projectRank, func(s part) bool { return s.depth == 1 }, 0, headingOnly)
	// And the parts of the overviews and of the design of the whole, while there is room.
	pick.inTurn(parts, projectRank, func(s part) bool {
		return s.depth == 2 && (overviewDocument(s.path) || (designDocument.MatchString(s.path) && systemDocument.MatchString(baseName(s.path))))
	}, 0, 0)
	return []ExplanationTask{{Kind: ExplainProject, Title: firstOr(names, ""), Facts: facts, Evidence: pick.wanted}}
}

// Decisions the summary of the project is told of, at most.
const latestDecisionsTold = 12

// latestDecisions are the names of the latest decisions that may be named to a model, the
// latest first by their IDs: what a summary follows where a README says otherwise (ADR 0055).
func (p *planner) latestDecisions() []any {
	var decisions []*core.Entity
	for _, entity := range p.graph.EntitiesOfCoreType("decision") {
		if p.mayBeSent(entity.ID) {
			decisions = append(decisions, entity)
		}
	}
	sort.SliceStable(decisions, func(i, j int) bool { return jstext.Less(decisions[j].ID, decisions[i].ID) })
	var out []any
	for _, entity := range decisions[:min(len(decisions), latestDecisionsTold)] {
		out = append(out, entity.Name)
	}
	return out
}

// componentList is the components of an environment by name and family: the parts of the
// system, as structured context.
func componentList(environment components.Environment) []any {
	out := []any{}
	for _, component := range environment.Components {
		out = append(out, jsonx.Object{{Key: "component", Value: component.Key}, {Key: "family", Value: component.Family}})
	}
	return out
}

func environmentNames(architecture components.Architecture) []any {
	out := []any{}
	for _, environment := range architecture.Environments {
		out = append(out, environment.Path)
	}
	return out
}

func orEmpty(list []any) []any {
	if list == nil {
		return []any{}
	}
	return list
}

func firstOr(list []any, otherwise string) string {
	if len(list) == 0 {
		return otherwise
	}
	return list[0].(string)
}

// componentFacts are the names, families, sizes and flows of the components of an environment.
func componentFacts(environment components.Environment) []any {
	keyOf := map[string]string{}
	for _, component := range environment.Components {
		keyOf[component.ID] = component.Key
	}
	out := []any{}
	for _, component := range environment.Components {
		var uses, usedBy []any
		for _, flow := range environment.Flows {
			if flow.From == component.ID {
				uses = append(uses, keyOf[flow.To])
			}
			if flow.To == component.ID {
				usedBy = append(usedBy, keyOf[flow.From])
			}
		}
		out = append(out, jsonx.Object{
			{Key: "component", Value: component.Key},
			{Key: "family", Value: component.Family},
			{Key: "resources", Value: len(component.Resources)},
			{Key: "uses", Value: orEmpty(uses)},
			{Key: "usedBy", Value: orEmpty(usedBy)},
		})
	}
	return out
}

// largest is the environment with the most components, the first on a tie.
func largest(architecture components.Architecture) (components.Environment, bool) {
	best := -1
	for i, environment := range architecture.Environments {
		if best < 0 || len(environment.Components) > len(architecture.Environments[best].Components) {
			best = i
		}
	}
	if best < 0 {
		return components.Environment{}, false
	}
	return architecture.Environments[best], true
}

// architecture is planned for the whole system from end to end (ADR 0029): the overall
// structure in the design documents of the whole system, where requests enter and how the parts
// reach one another, then the declaration of every component of the largest environment in the
// order of the families (from the edge to the data, then identity and monitoring), then the
// declarations at the ends of the largest flows, and the rest of the design documents, taken
// from many files in turn. The components and the flows between them are given as facts.
func (p *planner) architecture(architecture components.Architecture) []ExplanationTask {
	environment, found := largest(architecture)
	if !found {
		return nil
	}
	pick := p.picker(max(2, p.options.MaxExcerpts/6))
	parts := p.parts()
	design := func(s part) bool { return designDocument.MatchString(s.path) }
	sections := p.options.MaxExcerpts / 2
	whole := func(s part) bool { return systemDocument.MatchString(baseName(s.path)) }
	pick.inTurn(parts, architectureRank, func(s part) bool { return design(s) && structureHeading.MatchString(s.heading()) }, sections, 0)
	pick.inTurn(parts, architectureRank, func(s part) bool { return whole(s) && edgeHeading.MatchString(s.heading()) }, sections-len(pick.wanted), 0)
	if len(pick.wanted) == 0 {
		pick.inTurn(parts, architectureRank, func(s part) bool { return atTop(s.path) && s.depth <= 2 }, 2, 0)
	}
	// One declaration of every component, by family.
	order := map[string]int{}
	for i, family := range components.Families {
		order[family] = i
	}
	listed := append([]components.Component{}, environment.Components...)
	sort.SliceStable(listed, func(i, j int) bool { return order[listed[i].Family] < order[listed[j].Family] })
	for _, component := range listed {
		switch {
		case len(component.Instances) > 0:
			pick.take(p.firstEvidence(component.Instances[0].ID), component.Instances[0].Name, 0, false)
		case len(component.Resources) > 0:
			pick.take(p.firstEvidence(component.Resources[0]), p.graph.Entity(component.Resources[0]).Name, 0, false)
		}
	}
	flows := append([]components.Flow{}, environment.Flows...)
	sort.SliceStable(flows, func(i, j int) bool { return flows[i].Count > flows[j].Count })
	for _, flow := range flows {
		for _, id := range flow.RelationshipIDs[:min(1, len(flow.RelationshipIDs))] {
			for _, relationship := range p.graph.RelationshipsOf(firstEndpoint(p.index, id)) {
				if relationship.ID == id && len(relationship.EvidenceIDs) > 0 {
					pick.take(relationship.EvidenceIDs[0], relationship.Type, 0, false)
				}
			}
		}
	}
	pick.inTurn(parts, architectureRank, func(s part) bool { return design(s) && flowHeading.MatchString(s.heading()) }, 0, 0)
	pick.inTurn(parts, architectureRank, func(s part) bool { return whole(s) && s.depth == 2 }, 0, 0)
	// What was decided, from the decision records.
	pick.inTurn(parts, architectureRank, func(s part) bool {
		return decisionDocument.MatchString(s.path) && decisionHeading.MatchString(s.heading())
	}, 0, 0)
	facts := jsonx.Object{{Key: "environment", Value: environment.Path}, {Key: "components", Value: componentFacts(environment)}}
	return []ExplanationTask{{Kind: ExplainArchitecture, Title: environment.Path, Facts: facts, Evidence: pick.wanted}}
}

func containsAny(text string, names []string) bool {
	for _, name := range names {
		if strings.Contains(text, name) {
			return true
		}
	}
	return false
}

// firstEndpoint is the entity a relationship starts at.
func firstEndpoint(index *core.Index, relationshipID string) string {
	for i := range index.Relationships {
		if index.Relationships[i].ID == relationshipID {
			return index.Relationships[i].From
		}
	}
	return ""
}

func (p *planner) components(architecture components.Architecture) []ExplanationTask {
	type seen struct {
		component components.Component
		in        []any
		where     components.Environment
	}
	byKey := map[string]*seen{}
	var keys []string
	for _, environment := range architecture.Environments {
		for _, component := range environment.Components {
			if known := byKey[component.Key]; known != nil {
				known.in = append(known.in, environment.Path)
				continue
			}
			byKey[component.Key] = &seen{component: component, in: []any{environment.Path}, where: environment}
			keys = append(keys, component.Key)
		}
	}
	sort.SliceStable(keys, func(i, j int) bool {
		a, b := byKey[keys[i]], byKey[keys[j]]
		if len(a.component.Resources) != len(b.component.Resources) {
			return len(a.component.Resources) > len(b.component.Resources)
		}
		return jstext.Less(keys[i], keys[j])
	})
	keys = keys[:min(len(keys), p.options.MaxComponents)]
	// What an earlier component showed in full is shown again by its first line only: the
	// lines of a module are sent once in a run, with the component that is most of it.
	shownInFull := map[string]bool{}
	var out []ExplanationTask
	for _, key := range keys {
		known := byKey[key]
		component := known.component
		var evidence []Wanted
		want := func(evidenceID, label string) {
			lines := 0
			if shownInFull[evidenceID] {
				lines = headingOnly
			}
			before := len(evidence)
			if evidence = p.add(evidence, evidenceID, label, lines); len(evidence) > before && lines == 0 {
				shownInFull[evidenceID] = true
			}
		}
		for _, instance := range component.Instances {
			want(p.firstEvidence(instance.ID), instance.Name)
		}
		for _, id := range component.Resources[:min(len(component.Resources), resourcesShown)] {
			want(p.firstEvidence(id), p.graph.Entity(id).Name)
		}
		names := []string{jstext.ToLower(component.Family)}
		if len(component.Instances) > 0 {
			names = []string{jstext.ToLower(component.Key)}
			for _, instance := range component.Instances {
				names = append(names, jstext.ToLower(instance.Name))
			}
		}
		shown := 0
		for _, section := range p.sectionsWhere(func(e *core.Entity) bool { return containsAny(jstext.ToLower(e.Name), names) }) {
			if shown >= sectionsShown {
				break
			}
			want(p.firstEvidence(section.ID), section.Description)
			shown++
		}
		var types []any
		for _, count := range component.ResourceTypes {
			types = append(types, jsonx.Object{{Key: "type", Value: count.Name}, {Key: "count", Value: count.Count}})
		}
		var instances []any
		for _, instance := range component.Instances {
			instances = append(instances, instance.Name)
		}
		topics := []any{
			jsonx.Object{{Key: "id", Value: "purpose"}, {Key: "status", Value: "covered"}},
			jsonx.Object{{Key: "id", Value: "responsibilities"}, {Key: "status", Value: "covered"}},
			jsonx.Object{{Key: "id", Value: "dependencies"}, {Key: "status", Value: map[bool]string{true: "covered", false: "missing"}[len(neighbours(known.where, component.ID)) > 1]}},
			jsonx.Object{{Key: "id", Value: "implementation"}, {Key: "status", Value: map[bool]string{true: "covered", false: "missing"}[len(evidence) > 0]}},
			jsonx.Object{{Key: "id", Value: "rationale"}, {Key: "status", Value: "missing"}},
		}
		// Rationale is covered only when a decision about a setting of this component can be sent.
		for _, id := range component.Resources {
			for _, edge := range p.graph.RelationshipsOf(id) {
				if edge.From == id && edge.Type == "decided_by" && p.mayBeSent(edge.To) {
					topics[4] = jsonx.Object{{Key: "id", Value: "rationale"}, {Key: "status", Value: "covered"}}
					if decision := p.graph.Entity(edge.To); decision != nil && len(decision.EvidenceIDs) > 0 {
						evidence = p.add(evidence, decision.EvidenceIDs[0], decision.Name, 0)
					}
				}
			}
		}
		facts := jsonx.Object{
			{Key: "component", Value: component.Key},
			{Key: "family", Value: component.Family},
			{Key: "instances", Value: orEmpty(instances)},
			{Key: "environments", Value: known.in},
			{Key: "resourceTypes", Value: orEmpty(types)},
			{Key: "around", Value: neighbours(known.where, component.ID)},
			{Key: "topics", Value: topics},
		}
		out = append(out, ExplanationTask{Kind: ExplainComponent, Subject: component.Key, Title: component.Key, Facts: facts, Evidence: evidence})
	}
	return out
}

// neighbours are the facts of the components a component uses or is used by, and its own: what
// the whole environment holds is told once, to the architecture.
func neighbours(environment components.Environment, id string) []any {
	near := map[string]bool{id: true}
	for _, flow := range environment.Flows {
		if flow.From == id {
			near[flow.To] = true
		}
		if flow.To == id {
			near[flow.From] = true
		}
	}
	var out []any
	all := componentFacts(environment)
	for i, component := range environment.Components {
		if near[component.ID] {
			out = append(out, all[i])
		}
	}
	return orEmpty(out)
}

func (p *planner) environments(architecture components.Architecture) []ExplanationTask {
	if len(architecture.Environments) < 2 {
		return nil
	}
	var evidence []Wanted
	for _, section := range p.sectionsWhere(func(e *core.Entity) bool { return environmentHeading.MatchString(e.Description) }) {
		if len(evidence) >= p.options.MaxExcerpts/3 {
			break
		}
		evidence = p.add(evidence, p.firstEvidence(section.ID), section.Description, 0)
	}
	// What each environment sets: the variable files, which are where they differ.
	var settings []*core.Entity
	inEnvironment := map[string]string{}
	for _, environment := range architecture.Environments {
		inEnvironment[environment.SourceID+"/"+environment.Path] = environment.Path
	}
	for _, entity := range p.graph.EntitiesOfCoreType("configuration") {
		evidenceID := p.firstEvidence(entity.ID)
		resolved := p.graph.Evidence(evidenceID)
		if resolved == nil || !strings.HasSuffix(resolved.Record.Locator.Path, ".tfvars") && !strings.HasSuffix(resolved.Record.Locator.Path, ".tfvars.json") {
			continue
		}
		path := resolved.Record.Locator.Path
		directory := "."
		if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
			directory = path[:slash]
		}
		if _, isEnvironment := inEnvironment[resolved.Record.Locator.SourceID+"/"+directory]; isEnvironment {
			settings = append(settings, entity)
		}
	}
	// Taken in turn from each file, so that every environment is shown.
	byFile := map[string][]*core.Entity{}
	var files []string
	for _, entity := range settings {
		path := p.graph.Evidence(p.firstEvidence(entity.ID)).Record.Locator.Path
		if _, known := byFile[path]; !known {
			files = append(files, path)
		}
		byFile[path] = append(byFile[path], entity)
	}
	sort.Strings(files)
	for round := 0; len(evidence) < p.options.MaxExcerpts; round++ {
		added := false
		for _, file := range files {
			if round < len(byFile[file]) {
				entity := byFile[file][round]
				evidence = p.add(evidence, p.firstEvidence(entity.ID), entity.Name, 0)
				added = true
			}
		}
		if !added {
			break
		}
	}
	var listed []any
	for _, environment := range architecture.Environments {
		var keys []any
		for _, component := range environment.Components {
			keys = append(keys, component.Key)
		}
		listed = append(listed, jsonx.Object{{Key: "environment", Value: environment.Path}, {Key: "components", Value: orEmpty(keys)}})
	}
	return []ExplanationTask{{Kind: ExplainEnvironments, Facts: jsonx.Object{{Key: "environments", Value: listed}}, Evidence: evidence}}
}

// pointers are the headings of the documents, the title of each first and then their parts,
// taken from many files in turn, and the calls of the components of the largest environment.
func (p *planner) pointers(architecture components.Architecture) []ExplanationTask {
	pick := p.picker(p.options.MaxExcerpts)
	parts := p.parts()
	pick.inTurn(parts, projectRank, func(s part) bool { return s.depth == 1 }, p.options.MaxExcerpts/2, headingOnly)
	if environment, found := largest(architecture); found {
		shown := 0
		for _, component := range environment.Components {
			for _, instance := range component.Instances {
				if shown < p.options.MaxExcerpts/4 && pick.take(p.firstEvidence(instance.ID), instance.Name, headingOnly, false) {
					shown++
				}
			}
		}
	}
	pick.inTurn(parts, projectRank, func(s part) bool { return s.depth == 2 }, 0, headingOnly)
	return []ExplanationTask{{Kind: ExplainPointers, Facts: jsonx.Object{{Key: "environments", Value: environmentNames(architecture)}}, Evidence: pick.wanted}}
}

// featureList is the features the index records, by name and category: the map of what a user
// can do, as structured context.
func (p *planner) featureList() []any {
	if p.options.Features.Feature == "" {
		return nil
	}
	var out []any
	for i := range p.index.Entities {
		if entity := &p.index.Entities[i]; entity.Type == p.options.Features.Feature && p.mayBeSent(entity.ID) {
			out = append(out, jsonx.Object{{Key: "feature", Value: entity.Name}, {Key: "categories", Value: entity.Description}})
		}
	}
	return out
}

// featuresBesides are the names of the features of users and of operators but one, that may be
// named to a model.
func (p *planner) featuresBesides(id string) []any {
	out := []any{}
	for i := range p.index.Entities {
		entity := &p.index.Entities[i]
		if entity.ID != id && (entity.Type == p.options.Features.Feature || entity.Type == p.options.Features.Operator) && p.mayBeSent(entity.ID) {
			out = append(out, entity.Name)
		}
	}
	return out
}

// mayBeSent says whether every piece of evidence of a record is of a source whose text may be
// sent: a record of another source is not named to a model.
func (p *planner) mayBeSent(id string) bool {
	entity := p.graph.Entity(id)
	if entity == nil || len(entity.EvidenceIDs) == 0 {
		return false
	}
	for _, evidenceID := range entity.EvidenceIDs {
		if resolved := p.graph.Evidence(evidenceID); resolved == nil || !p.options.Sources[resolved.Record.Locator.SourceID] {
			return false
		}
	}
	return true
}

// Excerpts a feature is explained from, at most.
const featureExcerpts = 6

// features are planned one for each feature the index records (ADR 0029), from the documents
// that specify and design it: their overview, purpose, users and lists of what they do, the
// requirements first, and the opening of each.
func (p *planner) features(components.Architecture) []ExplanationTask {
	types := p.options.Features
	if types.Feature == "" {
		return nil
	}
	parts := p.parts()
	var out []ExplanationTask
	for i := range p.index.Entities {
		entity := &p.index.Entities[i]
		judge := types.Undecided != nil && types.Undecided(entity.ID)
		if (entity.Type != types.Feature && !judge) || !p.mayBeSent(entity.ID) {
			continue
		}
		files := map[string]int{}
		for _, relationship := range p.graph.RelationshipsOf(entity.ID) {
			if relationship.From != entity.ID || (relationship.Type != types.SpecifiedIn && relationship.Type != types.DesignedIn) {
				continue
			}
			if resolved := p.graph.Evidence(p.firstEvidence(relationship.To)); resolved != nil {
				rank := 0
				if relationship.Type == types.DesignedIn {
					rank = 1
				}
				files[resolved.Record.Locator.SourceID+"\n"+resolved.Record.Locator.Path] = rank
			}
		}
		pick := p.picker(featureExcerpts)
		pick.capacity = featureExcerpts
		rank := func(path string) int {
			for file, rank := range files {
				if strings.HasSuffix(file, "\n"+path) {
					return rank
				}
			}
			return 2
		}
		mine := func(s part) bool { _, found := files[s.sourceID+"\n"+s.path]; return found }
		for _, tier := range []func(part) bool{
			func(s part) bool { return mine(s) && s.depth > 1 && overviewHeading.MatchString(s.heading()) },
			func(s part) bool { return mine(s) && scopeHeading.MatchString(s.heading()) },
			func(s part) bool {
				return mine(s) && (featureHeading.MatchString(s.heading()) || useCaseHeading.MatchString(s.heading()))
			},
			func(s part) bool { return mine(s) && s.depth == 1 },
		} {
			pick.inTurn(parts, rank, tier, 0, 0)
		}
		facts := jsonx.Object{{Key: "feature", Value: entity.Name}, {Key: "categories", Value: entity.Description}}
		if judge {
			// The features a mechanism may be part of, by name (ADR 0033).
			facts = append(facts, jsonx.Member{Key: "features", Value: p.featuresBesides(entity.ID)})
		}
		out = append(out, ExplanationTask{Kind: ExplainFeature, Subject: entity.Name, Title: entity.Name, Facts: facts, Evidence: pick.wanted, Judge: judge})
	}
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(out[i].Subject, out[j].Subject) })
	return out
}

// roles are planned one for each directory a claim says what it is for, from the lines the claim
// cites (ADR 0120).
func (p *planner) roles(components.Architecture) []ExplanationTask {
	var out []ExplanationTask
	for _, part := range query.Parts(p.index, p.graph) {
		var claim *core.Claim
		for _, about := range p.graph.ClaimsAbout(part.ID) {
			if about.ID == part.Role {
				claim = about
			}
		}
		if claim == nil {
			continue
		}
		var evidence []Wanted
		for _, id := range claim.EvidenceIDs {
			evidence = append(evidence, Wanted{EvidenceID: id, Label: part.Name})
		}
		out = append(out, ExplanationTask{Kind: ExplainRole, Subject: part.ID, Title: part.Name, Facts: jsonx.Object{{Key: "directory", Value: part.Name}}, Evidence: evidence})
	}
	return out
}

// decisionType is the core type of a decision record; a decision a section of a document
// states extends it and has no title of its own.
const decisionType = "decision"

// decisionLines are planned one for each decision record whose claim of what it decides cites
// lines, from those lines (the interviews of 2026-12-03).
func (p *planner) decisionLines(components.Architecture) []ExplanationTask {
	decided := map[string]*core.Claim{}
	for i := range p.index.Claims {
		claim := &p.index.Claims[i]
		if len(claim.SubjectIDs) == 1 && len(claim.EvidenceIDs) > 0 && claim.ID == "claim:"+claim.SubjectIDs[0]+"/decision" {
			decided[claim.SubjectIDs[0]] = claim
		}
	}
	var out []ExplanationTask
	for i := range p.index.Entities {
		entity := &p.index.Entities[i]
		claim := decided[entity.ID]
		if entity.Type != decisionType || claim == nil {
			continue
		}
		out = append(out, ExplanationTask{Kind: ExplainDecisionLine, Subject: entity.ID, Title: entity.Name, Facts: jsonx.Object{{Key: "decision", Value: entity.Name}, {Key: "status", Value: entity.Status}},
			Evidence: []Wanted{{EvidenceID: claim.EvidenceIDs[0], Label: entity.Name}}})
	}
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(out[i].Subject, out[j].Subject) })
	return out
}

// decisionTitles are planned one for each decision record, from the first line of its first
// evidence, its title (ADR 0120).
func (p *planner) decisionTitles(components.Architecture) []ExplanationTask {
	var out []ExplanationTask
	for i := range p.index.Entities {
		entity := &p.index.Entities[i]
		if entity.Type != decisionType || len(entity.EvidenceIDs) == 0 {
			continue
		}
		out = append(out, ExplanationTask{Kind: ExplainDecisionTitle, Subject: entity.ID, Title: entity.Name, Facts: jsonx.Object{{Key: "decision", Value: entity.Name}},
			Evidence: []Wanted{{EvidenceID: entity.EvidenceIDs[0], Label: entity.Name, Lines: headingOnly}}})
	}
	sort.SliceStable(out, func(i, j int) bool { return jstext.Less(out[i].Subject, out[j].Subject) })
	return out
}
