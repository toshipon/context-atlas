// Package domainfeatures records the features of a system, as its documents name them (ADR
// 0029): a feature a user reaches, or a foundation of the system, with the documents that
// specify and design it, its sub-features, its entry points (screens, API endpoints, menus,
// commands), the components its documents name, and what they leave open. Everything is read
// from records the run already holds (the sections of documents and their headings, the calls
// of modules) and from the names of the documents, by a table of rules (rules.go). Nothing is
// read from what a document says but the names it mentions, and of those only hashes are kept.
//
// The records are inferences: a name and a heading say what a document is about, not that the
// system does it.
package domainfeatures

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// The types of the domain.
const (
	CategoryType   = "features:category"
	FeatureType    = "features:feature"
	FoundationType = "features:foundation"
	// A feature that operators of the service use (ADR 0032).
	OperatorType = "features:operator_feature"
	// What is not a feature a user reaches (ADR 0031): how one works inside, a rule across
	// features, a procedure. A technical or non-functional document is a foundation.
	MechanismType  = "features:mechanism"
	RuleType       = "features:rule"
	ProcedureType  = "features:procedure"
	SubFeatureType = "features:sub_feature"
	EntryType      = "features:entry"

	SpecifiedIn = "features:specified_in"
	DesignedIn  = "features:designed_in"
	ReachedBy   = "features:reached_by"
	Uses        = "features:uses"
)

const linkerID = "document-features"

// How much a name says.
const (
	// That a document named for a feature is about it, and the category its name gives.
	confidenceNamed = 0.8
	// That a heading under a list of screens, endpoints or menus is an entry point.
	confidenceEntry = 0.9
	// That a component a document names is one the feature uses.
	confidenceUses = 0.6
)

// The section type the linker reads; the sections domain records them (ADR 0027).
const sectionType = "sections:section"

// The core type of a decision record (ADR 0004): its file is no document of a feature.
const decisionType = "decision"

// Domain is the domain of features.
func Domain() core.DomainAdapter {
	return core.DomainAdapter{
		Definition: &core.DomainDefinition{
			ID:          "features",
			Version:     "0.1.0",
			Description: "The features of a system and its foundations, as the names and the headings of its documents give them",
			EntityTypes: []core.EntityTypeDefinition{
				{Name: CategoryType, Description: "A category of features, as the names of documents give it"},
				{Name: FeatureType, Description: "A feature a user reaches, named by the documents that specify or design it"},
				{Name: FoundationType, Description: "A foundation of the system: technical or non-functional, how the system is built, named by its documents"},
				{Name: OperatorType, Description: "A feature operators of the service use (an admin screen, an alert), named by the documents that specify or design it"},
				{Name: MechanismType, Description: "How a feature works inside (a batch, an integration, a process behind it), named by its documents; part of the feature when one is found"},
				{Name: RuleType, Description: "A rule across features (permissions, terms, what is common), named by its documents"},
				{Name: ProcedureType, Description: "A procedure (a review, a release, a test, operations), named by its documents"},
				{Name: SubFeatureType, Description: "A part of a feature, listed under its list of features or use cases"},
				{Name: EntryType, Description: "Where a user reaches a feature: a screen, an API endpoint, a menu or a command"},
			},
			RelationshipTypes: []core.RelationshipTypeDefinition{
				{Name: SpecifiedIn, Description: "The feature is specified in this document (its title section)"},
				{Name: DesignedIn, Description: "The feature is designed in this document (its title section)"},
				{Name: ReachedBy, Description: "A user reaches the feature at this entry point"},
				{Name: Uses, Description: "A document of the feature names this component"},
			},
		},
	}
}

// Linker returns the linker that records the features of the sources given, each read by its
// rules.
func Linker(rules map[string]Rules) pipeline.Linker {
	return linker{rules: rules}
}

// Types are the types of the domain: none is the author of a document's text, and a document
// is not taken to mention one.
var Types = []string{CategoryType, FeatureType, OperatorType, FoundationType, MechanismType, RuleType, ProcedureType, SubFeatureType, EntryType}

// TypeOfKind is the type of the record of what the documents of a feature are. A feature whose
// kind is not decided is recorded as a feature, with a claim that says so.
var TypeOfKind = map[string]string{
	KindFeature: FeatureType, KindUndecided: FeatureType, KindOperator: OperatorType, KindMechanism: MechanismType,
	KindRule: RuleType, KindProcedure: ProcedureType, KindTechnical: FoundationType,
}

// Of a mechanism: that it is part of a feature its name or headings name.
const confidenceParent = 0.6

type linker struct {
	rules map[string]Rules
}

func (linker) LinkerID() string { return linkerID }

// section is a section record with the evidence of its lines.
type section struct {
	entity   core.Entity
	evidence core.Evidence
	parent   string
}

// document is a document named for a feature.
type document struct {
	file     string
	item     core.SourceItem
	named    named
	sections []section
}

func (d *document) title() section { return d.sections[0] }

// feature is the documents of one feature, requirements first, and once recorded, what it is.
type feature struct {
	sourceID, key string
	documents     []*document
	kind          string
	id, name      string
	title         core.Evidence
}

// placed is a part of a document, with the document.
type placed struct {
	in   *document
	part section
}

// headings are the parts of the documents of a feature below their titles.
func (f *feature) headings() []placed {
	var out []placed
	for _, in := range f.documents {
		for _, part := range in.sections {
			if part.parent != "" {
				out = append(out, placed{in, part})
			}
		}
	}
	return out
}

func (f *feature) has(role string) bool {
	for _, document := range f.documents {
		if document.named.role == role {
			return true
		}
	}
	return false
}

func (l linker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	evidenceByID := make(map[string]core.Evidence, len(input.Records.Evidence))
	for _, evidence := range input.Records.Evidence {
		evidenceByID[evidence.ID] = evidence
	}
	parentOf := map[string]string{}
	isSection := map[string]bool{}
	for _, entity := range input.Records.Entities {
		if entity.Type == sectionType {
			isSection[entity.ID] = true
		}
	}
	for _, edge := range input.Records.Relationships {
		if edge.Type == "part_of" && isSection[edge.From] && isSection[edge.To] {
			parentOf[edge.From] = edge.To
		}
	}
	itemOf := map[string]core.SourceItem{}
	for _, item := range input.Items {
		itemOf[item.Locator.SourceID+"\n"+item.Locator.Path] = item
	}
	// A file a decision record is recorded from is no document of a feature, whatever its name
	// says (ADR 0062).
	decided := map[string]bool{}
	for _, entity := range input.Records.Entities {
		if entity.Type != decisionType {
			continue
		}
		for _, id := range entity.EvidenceIDs {
			if evidence, found := evidenceByID[id]; found {
				decided[evidence.Locator.SourceID+"\n"+evidence.Locator.Path] = true
			}
		}
	}
	documents := map[string]*document{}
	var files []string
	for _, entity := range input.Records.Entities {
		if entity.Type != sectionType || len(entity.EvidenceIDs) == 0 {
			continue
		}
		evidence, found := evidenceByID[entity.EvidenceIDs[0]]
		rules, opted := l.rules[evidence.Locator.SourceID]
		if !found || !opted {
			continue
		}
		file := evidence.Locator.SourceID + "\n" + evidence.Locator.Path
		if decided[file] {
			continue
		}
		known := documents[file]
		if known == nil {
			item, listed := itemOf[file]
			name, ok := rules.nameOf(evidence.Locator.Path)
			if !listed || !ok {
				continue
			}
			known = &document{file: file, item: item, named: name}
			documents[file] = known
			files = append(files, file)
		}
		known.sections = append(known.sections, section{entity: entity, evidence: evidence, parent: parentOf[entity.ID]})
	}
	sort.Strings(files)
	for _, document := range documents {
		sort.SliceStable(document.sections, func(i, j int) bool {
			return startOf(document.sections[i].evidence) < startOf(document.sections[j].evidence)
		})
	}

	// The documents of one feature: one name, or a name that begins or ends with the name of
	// another when the two are its requirements and its design. A design named for a longer
	// name with no requirements of its own is of the feature that has them (`為替取込バッチ` is
	// designed for `為替取込`, `Pyバックエンド` for `バックエンド`); requirements named for a
	// longer name with no design of their own are of the feature that has only a design
	// (`動作保証端末とブラウザのスペック一覧調査` specifies `動作保証端末とブラウザのスペック一覧`).
	byKey := map[string]*feature{}
	var keys []string
	for _, file := range files {
		document := documents[file]
		key := document.item.Locator.SourceID + "\n" + normal(document.named.name)
		if byKey[key] == nil {
			byKey[key] = &feature{sourceID: document.item.Locator.SourceID, key: normal(document.named.name)}
			keys = append(keys, key)
		}
		byKey[key].documents = append(byKey[key].documents, document)
	}
	sort.SliceStable(keys, func(i, j int) bool { return len(keys[i]) < len(keys[j]) })
	var features []*feature
	for _, key := range keys {
		candidate := byKey[key]
		merged := false
		{
			for _, shorter := range features {
				if shorter.sourceID == candidate.sourceID && len([]rune(shorter.key)) >= 2 && stem(shorter.key, candidate.key) && glued(shorter, candidate) && pairs(shorter, candidate) {
					shorter.documents = append(shorter.documents, candidate.documents...)
					merged = true
					break
				}
			}
		}
		if !merged {
			features = append(features, candidate)
		}
	}
	sort.SliceStable(features, func(i, j int) bool {
		if features[i].sourceID != features[j].sourceID {
			return features[i].sourceID < features[j].sourceID
		}
		return jstext.Less(features[i].key, features[j].key)
	})

	components := componentsByName(input.Records.Entities)
	out := &output{builders: map[string]*pipeline.RecordBuilder{}, made: map[string]bool{}}
	for _, feature := range features {
		l.record(input, out, feature, components)
	}
	for _, feature := range features {
		if feature.kind == KindMechanism {
			l.attach(out, feature, features)
		}
	}
	if len(features) == 0 {
		// No document names a feature: the commands of the README stand for them, and the code
		// named for each implements it (ADR 0081).
		return linkCommands(input, evidenceByID), nil
	}
	return out.result(), nil
}

// attach makes a mechanism part of the feature it works for (ADR 0031), only on strong
// evidence (ADR 0032): a feature whose name its name begins or ends with; else a feature one of
// its headings says it is for (`模擬売買への反映`); else a feature that lists it under its list
// of features or use cases. A name that a heading merely mentions (`運営画面での確認`) is not
// enough. With none, a claim says that it is not recorded.
func (l linker) attach(out *output, mechanism *feature, all []*feature) {
	rules := l.rules[mechanism.sourceID]
	var users []*feature
	for _, candidate := range all {
		if (candidate.kind == KindFeature || candidate.kind == KindOperator || candidate.kind == KindUndecided) &&
			candidate.sourceID == mechanism.sourceID && candidate.key != mechanism.key && len([]rune(candidate.key)) >= 2 {
			users = append(users, candidate)
		}
	}
	longest := func(match func(*feature) (bool, core.Evidence)) bool {
		var found *feature
		var cited core.Evidence
		for _, candidate := range users {
			if ok, evidence := match(candidate); ok && (found == nil || len(candidate.key) > len(found.key)) {
				found, cited = candidate, evidence
			}
		}
		if found != nil {
			out.builder(mechanism.documents[0]).Relationship("part_of", mechanism.id, found.id, inferred(confidenceParent, cited))
		}
		return found != nil
	}
	if longest(func(candidate *feature) (bool, core.Evidence) {
		return stem(candidate.key, mechanism.key), mechanism.title
	}) {
		return
	}
	if longest(func(candidate *feature) (bool, core.Evidence) {
		for _, heading := range mechanism.headings() {
			named := normal(heading.part.entity.Name)
			if at := strings.Index(named, candidate.key); at >= 0 && rules.forAFeature(named[at+len(candidate.key):]) {
				return true, out.cite(heading.in, heading.part)
			}
		}
		return false, core.Evidence{}
	}) {
		return
	}
	if longest(func(candidate *feature) (bool, core.Evidence) {
		for _, heading := range candidate.headings() {
			parent := ""
			for _, part := range heading.in.sections {
				if part.entity.ID == heading.part.parent {
					parent = part.entity.Name
				}
			}
			if rules.partsOf(parent) == partSubFeature && strings.Contains(normal(heading.part.entity.Name), mechanism.key) {
				return true, out.cite(heading.in, heading.part)
			}
		}
		return false, core.Evidence{}
	}) {
		return
	}
	out.builder(mechanism.documents[0]).Claim("claim:features/"+pipeline.RecordKey(mechanism.sourceID+"/"+mechanism.key+"/no-parent"), []string{mechanism.id},
		pipeline.SafeText("No feature that "+mechanism.name+" works for is recorded: no feature shares its name, none of its headings says it is for one, and no feature lists it.", 500), pipeline.Asserted{Status: core.Unknown})
}

// stem says whether a longer name begins or ends with a shorter one.
func stem(shorter, longer string) bool {
	return strings.HasPrefix(longer, shorter) || strings.HasSuffix(longer, shorter)
}

// glued says whether a longer name runs on from a shorter one without a separator
// (`為替取込バッチ`, `Pyバックエンド`): a name that goes on after one (`運営画面_クライアント技術`)
// is about a part of what the shorter names, not the same feature (ADR 0032).
func glued(shorter, longer *feature) bool {
	short := shorter.documents[0].named.name
	for _, document := range longer.documents {
		name := document.named.name
		if lowerASCII(name) == lowerASCII(short) {
			continue
		}
		if strings.HasPrefix(lowerASCII(name), lowerASCII(short)) && strings.ContainsAny(name[len(short):min(len(name), len(short)+1)], separators) {
			return false
		}
		if strings.HasSuffix(lowerASCII(name), lowerASCII(short)) && strings.ContainsAny(name[max(0, len(name)-len(short)-1):len(name)-len(short)], separators) {
			return false
		}
	}
	return true
}

// pairs says whether the documents of a longer name are what the documents of a shorter one
// lack: a design where the shorter has requirements, or requirements where it has only a design.
func pairs(shorter, longer *feature) bool {
	if !longer.has(RoleRequirements) {
		return shorter.has(RoleRequirements)
	}
	return !longer.has(RoleDesign) && shorter.has(RoleDesign) && !shorter.has(RoleRequirements)
}

func startOf(evidence core.Evidence) int {
	if evidence.Locator.Lines == nil {
		return 0
	}
	return evidence.Locator.Lines.Start
}

// componentsByName are the components (the calls of modules) by the hash of their names as
// names are compared, as a document is scanned for them.
func componentsByName(entities []core.Entity) map[string][]core.Entity {
	out := map[string][]core.Entity{}
	for _, entity := range entities {
		if entity.Type != "component" {
			continue
		}
		name := normal(strings.TrimPrefix(entity.Name, "module."))
		if len(name) < minNameLength {
			continue
		}
		out[nameHash(name)] = append(out[nameHash(name)], entity)
	}
	return out
}

// output gathers the records of every feature, a builder for each document cited.
type output struct {
	builders map[string]*pipeline.RecordBuilder
	order    []string
	made     map[string]bool
}

func (o *output) builder(document *document) *pipeline.RecordBuilder {
	if known := o.builders[document.file]; known != nil {
		return known
	}
	made := pipeline.NewRecordBuilder(linkerID, document.item, "")
	o.builders[document.file] = made
	o.order = append(o.order, document.file)
	return made
}

// cite is the evidence of the lines of a section, from the hash the run already holds.
func (o *output) cite(document *document, part section) core.Evidence {
	return o.builder(document).EvidenceAt(part.evidence.Locator.Lines, part.evidence.ContentHash, pipeline.SafeText(part.entity.Name, 300))
}

// once says whether a record of an ID is new, and remembers it.
func (o *output) once(id string) bool {
	if o.made[id] {
		return false
	}
	o.made[id] = true
	return true
}

func (o *output) result() core.ExtractionResult {
	var out core.ExtractionResult
	for _, file := range o.order {
		result := o.builders[file].Result()
		out.Evidence = append(out.Evidence, result.Evidence...)
		out.Entities = append(out.Entities, result.Entities...)
		out.Relationships = append(out.Relationships, result.Relationships...)
		out.Claims = append(out.Claims, result.Claims...)
	}
	return out
}

func inferred(confidence float64, evidence ...core.Evidence) pipeline.Asserted {
	return pipeline.Asserted{Status: core.Inference, Confidence: confidence, Evidence: evidence}
}

func (l linker) record(input pipeline.LinkInput, out *output, feature *feature, components map[string][]core.Entity) {
	rules := l.rules[feature.sourceID]
	sort.SliceStable(feature.documents, func(i, j int) bool {
		a, b := feature.documents[i], feature.documents[j]
		if a.named.role != b.named.role {
			return a.named.role == RoleRequirements
		}
		return a.file < b.file
	})
	// The feature is named by its own documents, requirements first: not by a longer name that
	// joined it.
	first := feature.documents[0]
	for _, document := range feature.documents {
		if normal(document.named.name) == feature.key {
			first = document
			break
		}
	}
	name := first.named.name
	primary := ""
	var categories []string
	for _, document := range feature.documents {
		if primary == "" && !rules.crossCutting(document.named.category) {
			primary = document.named.category
		}
	}
	if primary == "" {
		primary = first.named.category
	}
	categories = append(categories, primary)
	for _, document := range feature.documents {
		if !containsNormal(categories, document.named.category) {
			categories = append(categories, document.named.category)
		}
	}
	// What the documents are, by the name and by whether a user is seen to reach the feature: an
	// entry point, or a heading of its users, use cases or screens (ADR 0031).
	reached := false
	for _, document := range feature.documents {
		headingOf := map[string]string{}
		for _, part := range document.sections {
			headingOf[part.entity.ID] = part.entity.Name
		}
		for _, part := range document.sections {
			if part.parent == "" {
				continue
			}
			kind := rules.partsOf(headingOf[part.parent])
			if (kind != "" && kind != partSubFeature) || endpointOf(part.entity.Name) != "" || rules.userHeading(part.entity.Name) {
				reached = true
			}
		}
	}
	infrastructure := false
	for _, document := range feature.documents {
		infrastructure = infrastructure || rules.infrastructure(document.item.Locator.Path)
	}
	kind, word := rules.kindOf(primary, name, reached, infrastructure)
	entityType := TypeOfKind[kind]
	builder := out.builder(first)
	var titles []core.Evidence
	for _, document := range feature.documents[:min(len(feature.documents), 5)] {
		titles = append(titles, out.cite(document, document.title()))
	}
	id := "feature:" + pipeline.RecordKey(feature.sourceID+"/"+feature.key)
	builder.Entity(id, entityType, pipeline.SafeText(name, 200), pipeline.SafeText(strings.Join(categories, " · "), 300), "", inferred(confidenceNamed, titles...))
	feature.kind, feature.id, feature.name, feature.title = kind, id, name, titles[0]
	// The kind leads the ID: a key cut to its length keeps it.
	kindClaim := kindClaimPrefix + pipeline.RecordKey(feature.sourceID+"/"+feature.key)
	switch {
	case kind == KindUndecided && word != "":
		builder.Claim(kindClaim, []string{id}, pipeline.SafeText("What the documents of "+name+" are is not recorded: its name holds 「"+word+"」 and its headings say a user reaches it.", 500), pipeline.Asserted{Status: core.Unknown})
	case kind == KindUndecided:
		builder.Claim(kindClaim, []string{id}, pipeline.SafeText("What the documents of "+name+" are is not recorded: neither its name nor its headings say whether a user reaches it.", 500), pipeline.Asserted{Status: core.Unknown})
	case infrastructure:
		builder.Claim(kindClaim, []string{id}, pipeline.SafeText("Taken for "+kindNames[kind]+": its documents lie in a repository of infrastructure.", 500), inferred(confidenceNamed, titles[0]))
	case kind != KindFeature && word != "":
		builder.Claim(kindClaim, []string{id}, pipeline.SafeText("Taken for "+kindNames[kind]+": its name holds 「"+word+"」.", 500), inferred(confidenceNamed, titles[0]))
	case kind != KindFeature:
		builder.Claim(kindClaim, []string{id}, pipeline.SafeText("Taken for "+kindNames[kind]+": its category or its name is of a foundation of the system.", 500), inferred(confidenceNamed, titles[0]))
	}

	categoryID := "feature-category:" + pipeline.RecordKey(feature.sourceID+"/"+normal(primary))
	if out.once(categoryID) {
		builder.Entity(categoryID, CategoryType, pipeline.SafeText(primary, 200), "A category of features, as the names of their documents give it", "", inferred(confidenceNamed, titles[0]))
	}
	builder.Relationship("part_of", id, categoryID, inferred(confidenceNamed, titles[0]))

	subFeatures, entries, used := map[string]bool{}, 0, map[string]bool{}
	for _, document := range feature.documents {
		role := SpecifiedIn
		if document.named.role == RoleDesign {
			role = DesignedIn
		}
		builder.Relationship(role, id, document.title().entity.ID, inferred(confidenceNamed, out.cite(document, document.title())))
		headingOf := map[string]string{}
		for _, part := range document.sections {
			headingOf[part.entity.ID] = part.entity.Name
		}
		for _, part := range document.sections {
			parentHeading := headingOf[part.parent]
			kind := rules.partsOf(parentHeading)
			if part.parent == "" {
				kind = ""
			}
			switch {
			case kind == partSubFeature && document.named.role == RoleRequirements:
				subName := plainHeading(part.entity.Name)
				if subFeatures[normal(subName)] {
					continue
				}
				subFeatures[normal(subName)] = true
				subID := "sub-feature:" + pipeline.RecordKey(feature.sourceID+"/"+feature.key+"/"+normal(subName))
				cited := out.cite(document, part)
				out.builder(document).Entity(subID, SubFeatureType, pipeline.SafeText(subName, 200), pipeline.SafeText(name, 200), "", inferred(confidenceNamed, cited))
				out.builder(document).Relationship("part_of", subID, id, inferred(confidenceNamed, cited))
			case kind == EntryScreen || kind == EntryMenu || kind == EntryAPI || kind == EntryCommand || endpointOf(part.entity.Name) != "":
				if kind == "" || kind == partSubFeature {
					kind = EntryAPI
				}
				entryName := plainHeading(part.entity.Name)
				if found := endpointOf(part.entity.Name); found != "" {
					entryName = found
				}
				entryID := "feature-entry:" + pipeline.RecordKey(feature.sourceID+"/"+kind+"/"+normal(entryName))
				cited := out.cite(document, part)
				if out.once(entryID) {
					out.builder(document).Entity(entryID, EntryType, pipeline.SafeText(entryName, 200), kind, "", inferred(confidenceEntry, cited))
				}
				if out.once(id + "\n" + entryID) {
					out.builder(document).Relationship(ReachedBy, id, entryID, inferred(confidenceEntry, cited))
					entries++
				}
			case rules.openQuestions(part.entity.Name):
				claimID := "claim:features/" + pipeline.RecordKey(feature.sourceID+"/"+feature.key+"/open/"+part.entity.ID)
				out.builder(document).Claim(claimID, []string{id}, pipeline.SafeText("The documents of "+name+" leave something open, under "+plainHeading(part.entity.Name)+".", 500), inferred(confidenceEntry, out.cite(document, part)))
			}
		}
		// The components a document names, by the hashes of the names on its lines.
		facts, ok := input.Facts(document.item.Locator, scanNames)
		if !ok {
			continue
		}
		for _, line := range linesFrom(facts) {
			for _, hash := range line.names {
				for _, component := range components[hash] {
					if used[component.ID] {
						continue
					}
					used[component.ID] = true
					cited := out.builder(document).EvidenceAt(&core.Lines{Start: line.number, End: line.number}, line.hash, pipeline.SafeText(strings.TrimPrefix(component.Name, "module."), 300))
					out.builder(document).Relationship(Uses, id, component.ID, inferred(confidenceUses, cited))
				}
			}
		}
	}
	if kind == KindFeature || kind == KindUndecided || kind == KindOperator {
		if !feature.has(RoleDesign) {
			builder.Claim("claim:features/"+pipeline.RecordKey(feature.sourceID+"/"+feature.key+"/no-design"), []string{id},
				pipeline.SafeText("No design document of "+name+" is recorded: no document named for it is a design.", 500), pipeline.Asserted{Status: core.Unknown})
		}
		if entries == 0 {
			builder.Claim("claim:features/"+pipeline.RecordKey(feature.sourceID+"/"+feature.key+"/no-entry"), []string{id},
				pipeline.SafeText("No entry point of "+name+" is recorded: no screen, API endpoint, menu or command is listed in its documents.", 500), pipeline.Asserted{Status: core.Unknown})
		}
	}
}

// Undecided says whether the index records that what the documents of a feature are is not
// decided: a claim of unknown about it, of its kind (ADR 0031).
func Undecided(graph *core.Graph, entityID string) bool {
	for _, claim := range graph.ClaimsAbout(entityID) {
		if claim.Status == core.Unknown && strings.HasPrefix(claim.ID, kindClaimPrefix) {
			return true
		}
	}
	return false
}

// Judged says whether a model is asked what the documents of a feature are (ADR 0032, 0033):
// every candidate of the map, a feature a user reaches or one of operators, every feature whose
// kind the rules could not decide, and every mechanism and rule a word of its name decided,
// since what a user does with it is said in the text, which the rules do not read.
func Judged(graph *core.Graph, entityID string) bool {
	entity := graph.Entity(entityID)
	return entity != nil && (entity.Type == FeatureType || entity.Type == OperatorType || entity.Type == MechanismType || entity.Type == RuleType)
}

// Aside says, of the documents of the index, which specify or design what is not a feature: how
// one works inside, a rule across features, a procedure (ADR 0032).
func Aside(graph *core.Graph, index *core.Index) func(sourceID, path string) bool {
	files := map[string]bool{}
	for i := range index.Entities {
		entity := &index.Entities[i]
		if entity.Type != MechanismType && entity.Type != RuleType && entity.Type != ProcedureType {
			continue
		}
		for _, edge := range graph.RelationshipsOf(entity.ID) {
			if edge.From != entity.ID || (edge.Type != SpecifiedIn && edge.Type != DesignedIn) {
				continue
			}
			if section := graph.Entity(edge.To); section != nil && len(section.EvidenceIDs) > 0 {
				if resolved := graph.Evidence(section.EvidenceIDs[0]); resolved != nil {
					files[resolved.Record.Locator.SourceID+"\n"+resolved.Record.Locator.Path] = true
				}
			}
		}
	}
	return func(sourceID, path string) bool { return files[sourceID+"\n"+path] }
}

// kindClaimPrefix begins the ID of the claim of what the documents of a feature are.
const kindClaimPrefix = "claim:features/kind/"

// kindNames are the kinds as a claim says them.
var kindNames = map[string]string{
	KindMechanism: "how a feature works inside", KindRule: "a rule across features", KindOperator: "a feature of operators",
	KindProcedure: "a procedure", KindTechnical: "a technical or non-functional document",
}

func containsNormal(list []string, value string) bool {
	for _, known := range list {
		if normal(known) == normal(value) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------------------------
// The names a document mentions, kept as hashes
// ---------------------------------------------------------------------------------------------

const (
	// The shortest name looked for, as names are compared.
	minNameLength = 4
	// Words of a name, at most: `PostgreSQL Flexible Server`.
	maxWordsOfAName = 3
	// Lines of a document scanned, and names kept of a line, at most.
	maxScannedLines = 5000
	maxNamesOfALine = 64
)

var asciiWord = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*`)

// nameHash is what is kept of a name a line holds: a part of its hash.
func nameHash(name string) string { return core.ContentHashOf(name)[7:23] }

// scanNames is what the run keeps of a document: for each line that holds a word in ASCII, its
// number, the hash of the line, and the hashes of the names it holds, one to three words run
// together as names are compared. No text.
func scanNames(text core.UntrustedText) any {
	out := []any{}
	for number, line := range strings.Split(string(text), "\n") {
		if number >= maxScannedLines {
			break
		}
		words := asciiWord.FindAllString(line, -1)
		if len(words) == 0 {
			continue
		}
		names := []any{}
		seen := map[string]bool{}
		for start := range words {
			run := ""
			for end := start; end < min(len(words), start+maxWordsOfAName) && len(names) < maxNamesOfALine; end++ {
				run += lowerASCII(words[end])
				if len(run) >= minNameLength && !seen[run] {
					seen[run] = true
					names = append(names, nameHash(run))
				}
			}
		}
		out = append(out, []any{float64(number + 1), core.ContentHashOf(line), names})
	}
	return out
}

type scannedLine struct {
	number int
	hash   string
	names  []string
}

// linesFrom reads back what scanNames kept; anything else gives nothing.
func linesFrom(value any) (out []scannedLine) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	for _, entry := range value.([]any) {
		fields := entry.([]any)
		line := scannedLine{number: int(fields[0].(float64)), hash: fields[1].(string)}
		for _, name := range fields[2].([]any) {
			line.names = append(line.names, name.(string))
		}
		out = append(out, line)
	}
	return out
}
