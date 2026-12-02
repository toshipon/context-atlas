// Package wiki plans a wiki of a project from its index (ADR 0039): numbered pages that read top
// to bottom, what each page is about and rests on, the diagram of how the system is built and
// the diagram of each main flow. The plan is worked out from the records each time and stored
// nowhere. What a page says in prose is written by `atlas summarize` from the excerpts a page
// rests on, under the check every explanation passes; the plan names those excerpts and nothing
// else.
package wiki

import (
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// The kinds of page, in the order a wiki has them when its configuration names none.
const (
	KindOverview     = "overview"
	KindArchitecture = "architecture"
	KindFlows        = "flows"
	KindFlow         = "flow"
	KindFeatures     = "features"
	KindFeature      = "feature"
	KindData         = "data"
	KindOperations   = "operations"
	KindGlossary     = "glossary"
)

// Kinds are the pages a configuration may name, in the order a wiki has them by default.
var Kinds = []string{KindOverview, KindArchitecture, KindFlows, KindFeatures, KindData, KindOperations, KindGlossary}

// The most flows and features with a page of their own when the configuration says nothing.
const (
	DefaultMaxFlows    = 8
	DefaultMaxFeatures = 20
	// Pieces of evidence a page lists as what it rests on, at most.
	maxPageEvidence = 40
)

// Notice travels with the plan.
const Notice = "The pages of the wiki and what each is about are worked out from the records by fixed rules; a diagram is drawn from the records, or from a flowchart a document draws. What a page says in prose was written by a model from the lines it cites and checked against them: an inference, never a record."

// NoticeJa is the notice in Japanese (ADR 0096).
const NoticeJa = "ウィキのページと各ページが扱うことは、決まった規則でレコードから組み立てています。図はレコードから、または文書が描くフローチャートから描きます。ページの文章は、引用した行をもとにモデルが書き、その行と照らして確かめたもので、推測であって記録ではありません。"

// Options says what a wiki is planned from.
type Options struct {
	// The kinds of page, in their order. Empty: Kinds.
	Pages []string
	// Flows and features with a page of their own, at most. Zero: the defaults.
	MaxFlows, MaxFeatures int
	// What part a resource plays, by a prefix of its type (the vocabularies' Roles), and the type
	// of a resource as its source calls it.
	Roles          map[string]string
	ResourceTypeOf func(*core.Entity) string
	// The features of the map (domainfeatures.Map), its categories in the order a reader is shown
	// them, and what a model judged each candidate to be, by its name (ADR 0032, 0040).
	Features   []domainfeatures.MapFeature
	Categories []domainfeatures.Category
	Verdicts   map[string]string
	// The families of environments the configuration of a source names (ADR 0025).
	Environments []NamedEnvironments
}

// Page is one page of the wiki.
type Page struct {
	// Unique: the kind for a page of its own, the kind and the record for a page of a flow or a
	// feature.
	ID     string
	Number string
	Kind   string
	// The name of the record a page of a flow or a feature is about; empty for the others,
	// whose title is said in the words of the page.
	Title string
	// The record a page of a flow or a feature is about.
	Subject  string
	Parent   string
	Children []string
	Related  []string
	// Of a page of a feature: who uses the feature, users or operators (ADR 0041).
	Audience string
	// The records the page is about, and the evidence it rests on, most wanted first.
	Records  []string
	Evidence []string
	// Of a page of a command of the README: its packages, files, tests and decision records
	// (ADR 0115).
	Command *CommandParts
}

// CommandParts are the records a command of the README is implemented, tested and decided by:
// inferences, by their IDs.
type CommandParts struct {
	Packages, Files, Tests, Decisions []string
}

// Step is one step of a flow as its page draws it.
type Step struct {
	Text string
	// The participants a message goes between, by their place in Participants; -1 for a step
	// of a list.
	From, To   int
	EvidenceID string
}

// FlowDiagram is a flow as its page draws it: a sequence between participants, or steps.
type FlowDiagram struct {
	Page, Flow, Feature string
	// sequence or steps.
	Kind         string
	Participants []string
	Steps        []Step
	// Of the service, or a procedure of operations.
	Of string
}

// Plan is the wiki of a project.
type Plan struct {
	Pages []Page
	// The containers of the system a reader is shown (C4 level 2, ADR 0045), and the drawing as it
	// was drawn when the first stands for it with fewer boxes (ADR 0040).
	Architecture Architecture
	Detail       *Architecture
	// The parts of operations, apart from the containers, and the system in its context (C4 level
	// 1): those who use it and the systems outside, the system itself as SystemID (ADR 0045).
	Operations, Context Architecture
	Flows               []FlowDiagram
	// The procedures of operations, by flow, for the page of operations.
	Procedures []string
	// The environments, how their settings differ, the roots that are not one, and the modules
	// they call (ADR 0091).
	Environments Environments
}

// Shown is the drawing a reader is shown whole: the containers and the parts of operations.
func (p *Plan) Shown() Architecture {
	whole := p.Architecture
	whole.Layers = append(append([]Layer{}, p.Architecture.Layers...), p.Operations.Layers...)
	whole.Boxes = append(append([]Box{}, p.Architecture.Boxes...), p.Operations.Boxes...)
	return whole
}

// Page is the page of an ID, or nil.
func (p *Plan) Page(id string) *Page {
	for i := range p.Pages {
		if p.Pages[i].ID == id {
			return &p.Pages[i]
		}
	}
	return nil
}

// builder holds what a plan is built from.
type builder struct {
	// The features of the map operators use.
	operators map[string]bool
	index     *core.Index
	graph     *core.Graph
	options   Options
	sections  []*core.Entity
}

// Build plans the wiki of an index.
func Build(index *core.Index, graph *core.Graph, architecture components.Architecture, options Options) Plan {
	if options.MaxFlows <= 0 {
		options.MaxFlows = DefaultMaxFlows
	}
	if options.MaxFeatures <= 0 {
		options.MaxFeatures = DefaultMaxFeatures
	}
	kinds := options.Pages
	if len(kinds) == 0 {
		kinds = Kinds
	}
	b := &builder{index: index, graph: graph, options: options, operators: map[string]bool{}}
	for i := range index.Entities {
		if index.Entities[i].Type == domaindocs.SectionType {
			b.sections = append(b.sections, &index.Entities[i])
		}
	}
	drawn := b.architecture(architecture)
	shown := drawn
	plan := Plan{}
	// A drawing of the code folds what it shows itself (ADR 0055).
	if grouped, done := Grouped(drawn); done && drawn.Source != FromCode {
		shown, plan.Detail = grouped, &drawn
	}
	shown = withKinds(shown)
	plan.Context = withKinds(ContextOf(drawn, shown))
	plan.Architecture, plan.Operations = Containers(shown)
	var roots []envPlace
	for _, environment := range architecture.Environments {
		roots = append(roots, envPlace{environment.SourceID, environment.Path})
	}
	plan.Environments = b.environments(roots)
	flows := b.flows()
	var service []flowOf
	for _, flow := range flows {
		if flow.of == ofService {
			service = append(service, flow)
		} else {
			plan.Procedures = append(plan.Procedures, flow.entity.ID)
		}
	}
	service = ordered(service, b.featureOrder())
	if len(service) > options.MaxFlows {
		service = service[:options.MaxFlows]
	}
	features := b.pageFeatures()
	number := 0
	for _, kind := range kinds {
		number++
		page := Page{ID: kind, Number: strconv.Itoa(number), Kind: kind}
		switch kind {
		case KindOverview:
			page.Related = []string{KindArchitecture, KindFlows, KindFeatures}
			page.Records, page.Evidence = b.overviewRecords(features)
		case KindArchitecture:
			page.Related = []string{KindFlows, KindData, KindOperations}
			page.Records, page.Evidence = b.architectureRecords(shown)
		case KindFlows:
			page.Related = []string{KindArchitecture, KindFeatures}
			for _, flow := range service {
				page.Records = append(page.Records, flow.entity.ID)
			}
		case KindFeatures:
			page.Related = []string{KindFlows, KindOverview}
			for _, feature := range features {
				page.Records = append(page.Records, feature.ID)
			}
		case KindData:
			page.Related = []string{KindArchitecture, KindGlossary}
			page.Records, page.Evidence = b.dataRecords(shown)
		case KindOperations:
			page.Related = []string{KindArchitecture, KindData}
			page.Records, page.Evidence = b.operationsRecords(architecture, plan.Procedures)
		case KindGlossary:
			page.Related = []string{KindOverview, KindData}
			for i := range index.Entities {
				if index.Entities[i].Type == domaindocs.TermType {
					page.Records = append(page.Records, index.Entities[i].ID)
				}
			}
			page.Evidence = b.evidenceOf(page.Records)
		}
		// A page of environments and operations that cites no file, of one environment and no
		// part of operations, would hold one link: what it says is on the page of the
		// architecture (ADR 0077).
		if kind == KindOperations && len(page.Evidence) == 0 && len(plan.Operations.Boxes) == 0 && len(architecture.Environments) <= 1 {
			number--
			continue
		}
		plan.Pages = append(plan.Pages, page)
		parent := len(plan.Pages) - 1
		switch kind {
		case KindFlows:
			for n, flow := range service {
				id := KindFlow + ":" + flow.entity.ID
				diagram := b.flowDiagram(flow, id)
				plan.Flows = append(plan.Flows, diagram)
				related := []string{KindFlows, KindArchitecture}
				if flow.feature != nil && containsFeature(features, flow.feature.ID) {
					related = append([]string{KindFeature + ":" + flow.feature.ID}, related...)
				}
				records := []string{flow.entity.ID}
				if flow.feature != nil {
					records = append(records, flow.feature.ID)
				}
				sub := Page{ID: id, Number: page.Number + "." + strconv.Itoa(n+1), Kind: KindFlow, Title: readableTitle(flow),
					Subject: flow.entity.ID, Parent: kind, Related: related, Records: records,
					Evidence: b.evidenceOf(append([]string{flow.entity.ID}, stepIDs(flow.steps)...))}
				plan.Pages[parent].Children = append(plan.Pages[parent].Children, id)
				plan.Pages = append(plan.Pages, sub)
			}
		case KindFeatures:
			for n, feature := range features {
				id := KindFeature + ":" + feature.ID
				related := []string{KindFeatures}
				for _, flow := range service {
					if flow.feature != nil && flow.feature.ID == feature.ID {
						related = append(related, KindFlow+":"+flow.entity.ID)
					}
				}
				var records []string
				records = append(records, feature.ID)
				for _, list := range [][]domainfeatures.Cited{feature.Documents, feature.Entries, feature.SubFeatures} {
					for _, cited := range list {
						records = append(records, cited.ID)
					}
				}
				audience := "user"
				if b.operators[feature.ID] {
					audience = "operator"
				}
				sub := Page{ID: id, Number: page.Number + "." + strconv.Itoa(n+1), Kind: KindFeature, Title: featureTitle(feature.Name), Audience: audience,
					Subject: feature.ID, Parent: kind, Related: related, Records: records, Evidence: b.evidenceOf(records)}
				if feature.Type == "capability" {
					sub.Command = &CommandParts{Packages: citedIDs(feature.Packages), Tests: citedIDs(feature.Tests), Decisions: citedIDs(feature.Decisions)}
					for _, cited := range feature.Code {
						if cited.Kind != "code:directory" {
							sub.Command.Files = append(sub.Command.Files, cited.ID)
						}
					}
				}
				plan.Pages[parent].Children = append(plan.Pages[parent].Children, id)
				plan.Pages = append(plan.Pages, sub)
			}
		}
	}
	// A page a page names as related is one the wiki has.
	for i := range plan.Pages {
		var kept []string
		for _, id := range plan.Pages[i].Related {
			if plan.Page(id) != nil && id != plan.Pages[i].ID {
				kept = append(kept, id)
			}
		}
		plan.Pages[i].Related = kept
	}
	return plan
}

func containsFeature(features []domainfeatures.MapFeature, id string) bool {
	for _, feature := range features {
		if feature.ID == id {
			return true
		}
	}
	return false
}

func stepIDs(steps []*core.Entity) []string {
	out := make([]string, len(steps))
	for i, step := range steps {
		out[i] = step.ID
	}
	return out
}

// pageFeatures are the features with a page of their own: those of users, then of operators,
// in the order of the map.
func (b *builder) pageFeatures() []domainfeatures.MapFeature {
	byID := map[string]domainfeatures.MapFeature{}
	for _, feature := range b.options.Features {
		byID[feature.ID] = feature
	}
	// Where the map puts a record (ADR 0032, 0040): what a model judged it, else what the rules
	// made it.
	place := func(entity *core.Entity) string {
		ruled := map[string]string{domainfeatures.FeatureType: "feature", domainfeatures.OperatorType: "operator",
			domainfeatures.MechanismType: "mechanism", domainfeatures.RuleType: "rule", domainfeatures.ProcedureType: "procedure",
			domainfeatures.FoundationType: "technical"}[entity.Type]
		if ruled == "" {
			return ""
		}
		judged := entity.Type == domainfeatures.FeatureType || entity.Type == domainfeatures.OperatorType ||
			entity.Type == domainfeatures.MechanismType || entity.Type == domainfeatures.RuleType
		if verdict := b.options.Verdicts[entity.Name]; judged && verdict != "" {
			return verdict
		}
		return ruled
	}
	categoryOf := func(id string) string {
		for _, edge := range b.graph.RelationshipsOf(id) {
			if other := b.graph.Entity(edge.To); edge.Type == "part_of" && edge.From == id && other != nil && other.Type == domainfeatures.CategoryType {
				return other.ID
			}
		}
		return ""
	}
	// The features of users by category, in the order the map shows the categories; then those
	// of operators.
	type group struct {
		category string
		features []domainfeatures.MapFeature
	}
	var groups []*group
	byCategory := map[string]*group{}
	var operators []domainfeatures.MapFeature
	for i := range b.index.Entities {
		entity := &b.index.Entities[i]
		feature, mapped := byID[entity.ID]
		if !mapped {
			feature = domainfeatures.MapFeature{ID: entity.ID, Name: entity.Name, Type: entity.Type, Status: entity.Status}
		}
		switch place(entity) {
		case "feature":
			key := categoryOf(entity.ID)
			found := byCategory[key]
			if found == nil {
				found = &group{category: key}
				byCategory[key] = found
				groups = append(groups, found)
			}
			found.features = append(found.features, feature)
		case "operator":
			operators = append(operators, feature)
			b.operators[feature.ID] = true
		}
	}
	audience := map[string]int{domainfeatures.AudienceUser: 0, domainfeatures.AudienceOther: 1, domainfeatures.AudienceTechnical: 2}
	rank := func(category string) (int, int) {
		for n, known := range b.options.Categories {
			if known.ID == category {
				return audience[known.Audience], n
			}
		}
		return audience[domainfeatures.AudienceOther], len(b.options.Categories)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		a1, p1 := rank(groups[i].category)
		a2, p2 := rank(groups[j].category)
		if a1 != a2 {
			return a1 < a2
		}
		if p1 != p2 {
			return p1 < p2
		}
		return len(groups[i].features) > len(groups[j].features)
	})
	var out []domainfeatures.MapFeature
	for _, found := range groups {
		out = append(out, found.features...)
	}
	out = append(out, operators...)
	if len(out) == 0 {
		out = domainfeatures.Commands(b.graph, b.index)
	}
	if len(out) > b.options.MaxFeatures {
		out = out[:b.options.MaxFeatures]
	}
	return out
}

// evidenceOf is the evidence of records, each once, in their order.
func (b *builder) evidenceOf(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		var evidence []string
		if entity := b.graph.Entity(id); entity != nil {
			evidence = entity.EvidenceIDs
		}
		for _, evidenceID := range evidence {
			if !seen[evidenceID] && len(out) < maxPageEvidence && b.graph.Evidence(evidenceID) != nil {
				seen[evidenceID] = true
				out = append(out, evidenceID)
			}
		}
	}
	return out
}

// sectionsMatching are the sections whose heading matches, below the title of their document,
// in the order of their files and lines.
func (b *builder) sectionsMatching(match func(heading, title, path string) bool) []string {
	type found struct {
		id, path string
		line     int
	}
	var out []found
	for _, section := range b.sections {
		if len(section.EvidenceIDs) == 0 {
			continue
		}
		resolved := b.graph.Evidence(section.EvidenceIDs[0])
		if resolved == nil || !strings.Contains(section.Description, " › ") {
			continue
		}
		line := 0
		if resolved.Record.Locator.Lines != nil {
			line = resolved.Record.Locator.Lines.Start
		}
		if match(section.Name, section.Description, resolved.Record.Locator.Path) {
			out = append(out, found{section.ID, resolved.Record.Locator.Path, line})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].path != out[j].path {
			return jstext.Less(out[i].path, out[j].path)
		}
		return out[i].line < out[j].line
	})
	ids := make([]string, len(out))
	for i, item := range out {
		ids[i] = item.id
	}
	return ids
}

var (
	overviewWords = jstext.MustCompile(`概要|目的|対象|利用者|ユーザー|overview|purpose|users?|audience|scope`, "i")
	dataWords     = jstext.MustCompile(`データ|テーブル|保管|保存|連携|外部|取込|data|tables?|storage|integration|external|import`, "i")
	opsWords      = jstext.MustCompile(`環境|運用|監視|障害|バックアップ|リストア|デプロイ|配備|冗長|可用性|environments?|operations?|monitoring|incident|backup|deploy`, "i")
)

// overviewRecords are what the overview rests on: the projects, the features of users with a
// page, and the overviews of the documents of the whole. Requirement→decision→setting chains
// are connected for summarize in Tasks (facts.traces), not listed here: dumping every decision
// onto the overview fills the evidence budget and widens the explorer page.
func (b *builder) overviewRecords(features []domainfeatures.MapFeature) ([]string, []string) {
	var records []string
	for i := range b.index.Entities {
		if b.index.Entities[i].Type == "project" {
			records = append(records, b.index.Entities[i].ID)
		}
	}
	for _, feature := range features {
		records = append(records, feature.ID)
	}
	sections := b.sectionsMatching(func(heading, title, path string) bool {
		return strings.Count(title, " › ") == 1 && overviewWords.MatchString(heading)
	})
	if len(sections) > 12 {
		sections = sections[:12]
	}
	return records, b.evidenceOf(append(append([]string{}, records...), sections...))
}

// architectureRecords are the boxes of the diagram and the decisions about the service.
func (b *builder) architectureRecords(architecture Architecture) ([]string, []string) {
	var records []string
	if architecture.Diagram != "" {
		records = append(records, architecture.Diagram)
	}
	for _, box := range architecture.Boxes {
		records = append(records, box.Records...)
	}
	for i := range b.index.Entities {
		entity := &b.index.Entities[i]
		if entity.Type == "decision" || entity.Type == domaindocs.SectionDecisionType {
			records = append(records, entity.ID)
		}
	}
	return records, b.evidenceOf(records)
}

// dataRecords are the boxes of data and of outside systems, and the sections about data and
// integrations.
func (b *builder) dataRecords(architecture Architecture) ([]string, []string) {
	var records []string
	for _, box := range architecture.Boxes {
		if layer := architecture.LayerOf(box.Layer); layer != nil && (layer.Role == RoleData || layer.Role == RoleExternal) {
			records = append(records, box.Records...)
		}
	}
	sections := b.sectionsMatching(func(heading, title, path string) bool {
		return dataWords.MatchString(heading)
	})
	// What the documents say of the data before the parts that hold it: a drawing of many parts
	// would fill the excerpts with its lines and leave out the prose (ADR 0043).
	return append(records, sections...), b.evidenceOf(append(append([]string{}, sections...), records...))
}

// operationsRecords are the environments, the procedures of operations and the sections about
// them.
func (b *builder) operationsRecords(architecture components.Architecture, procedures []string) ([]string, []string) {
	var records []string
	for _, environment := range architecture.Environments {
		records = append(records, environment.ID)
	}
	records = append(records, procedures...)
	sections := b.sectionsMatching(func(heading, title, path string) bool {
		return opsWords.MatchString(heading) || opsWords.MatchString(title)
	})
	return records, b.evidenceOf(append(append([]string{}, procedures...), sections...))
}

// JSON is the plan as the data document of the explorer holds it.
func (p Plan) JSON() jsonx.Object {
	pages := make([]any, len(p.Pages))
	for i, page := range p.Pages {
		object := jsonx.Object{
			{Key: "id", Value: page.ID}, {Key: "number", Value: page.Number}, {Key: "kind", Value: page.Kind},
		}
		if page.Title != "" {
			object = append(object, jsonx.Member{Key: "title", Value: page.Title})
		}
		if page.Subject != "" {
			object = append(object, jsonx.Member{Key: "subject", Value: page.Subject})
		}
		if page.Parent != "" {
			object = append(object, jsonx.Member{Key: "parent", Value: page.Parent})
		}
		if page.Audience != "" {
			object = append(object, jsonx.Member{Key: "audience", Value: page.Audience})
		}
		object = append(object,
			jsonx.Member{Key: "children", Value: strings_(page.Children)},
			jsonx.Member{Key: "related", Value: strings_(page.Related)},
			jsonx.Member{Key: "records", Value: strings_(page.Records)},
			jsonx.Member{Key: "evidence", Value: strings_(page.Evidence)},
		)
		if page.Command != nil {
			object = append(object, jsonx.Member{Key: "command", Value: jsonx.Object{
				{Key: "packages", Value: strings_(page.Command.Packages)}, {Key: "files", Value: strings_(page.Command.Files)},
				{Key: "tests", Value: strings_(page.Command.Tests)}, {Key: "decisions", Value: strings_(page.Command.Decisions)},
			}})
		}
		pages[i] = object
	}
	flows := make([]any, len(p.Flows))
	for i, flow := range p.Flows {
		steps := make([]any, len(flow.Steps))
		for n, step := range flow.Steps {
			object := jsonx.Object{{Key: "text", Value: step.Text}, {Key: "evidenceId", Value: step.EvidenceID}}
			if step.From >= 0 {
				object = append(object, jsonx.Member{Key: "from", Value: step.From}, jsonx.Member{Key: "to", Value: step.To})
			}
			steps[n] = object
		}
		object := jsonx.Object{{Key: "page", Value: flow.Page}, {Key: "flow", Value: flow.Flow}, {Key: "kind", Value: flow.Kind}}
		if flow.Feature != "" {
			object = append(object, jsonx.Member{Key: "feature", Value: flow.Feature})
		}
		object = append(object, jsonx.Member{Key: "participants", Value: strings_(flow.Participants)}, jsonx.Member{Key: "steps", Value: steps})
		flows[i] = object
	}
	out := jsonx.Object{
		{Key: "notice", Value: Notice},
		{Key: "pages", Value: pages},
		{Key: "architecture", Value: p.Architecture.JSON()},
	}
	if len(p.Operations.Boxes) > 0 {
		out = append(out, jsonx.Member{Key: "operations", Value: p.Operations.JSON()})
	}
	if len(p.Context.Boxes) > 0 {
		out = append(out, jsonx.Member{Key: "context", Value: p.Context.JSON()})
	}
	if p.Detail != nil {
		out = append(out, jsonx.Member{Key: "architectureDetail", Value: p.Detail.JSON()})
	}
	if len(p.Environments.Families) > 0 || len(p.Environments.Apart) > 0 {
		out = append(out, jsonx.Member{Key: "environments", Value: p.Environments.JSON()})
	}
	return append(out, jsonx.Member{Key: "flows", Value: flows}, jsonx.Member{Key: "procedures", Value: strings_(p.Procedures)})
}

func strings_(list []string) []any {
	out := make([]any, len(list))
	for i, item := range list {
		out[i] = item
	}
	return out
}

// citedIDs are the IDs of cited records, in their order.
func citedIDs(list []domainfeatures.Cited) []string {
	out := []string{}
	for _, cited := range list {
		out = append(out, cited.ID)
	}
	return out
}
