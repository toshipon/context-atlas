package cli

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/cloudformation"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domainazure"
	"github.com/toshipon/context-atlas/internal/drawio"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
	"github.com/toshipon/context-atlas/internal/terraform"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// resourceTypeOf says what a source calls the type of an entity: the reading of Terraform or of
// a template that wrote it says, and an entity of a type of a vocabulary is drawn as the first
// resource type of that type.
func resourceTypeOf() func(*core.Entity) string {
	byEntityType := map[string]string{}
	for resourceType, entityType := range terraform.Merge(domainaws.Vocabulary(), domainazure.Vocabulary()).EntityTypes {
		if known, taken := byEntityType[entityType]; !taken || jstext.Less(resourceType, known) {
			byEntityType[entityType] = resourceType
		}
	}
	return func(entity *core.Entity) string {
		if resourceType := terraform.ResourceTypeOf(entity); resourceType != "" {
			return resourceType
		}
		if resourceType := cloudformation.ResourceTypeOf(entity); resourceType != "" {
			return resourceType
		}
		return byEntityType[entity.Type]
	}
}

// ComponentOptions are what the architecture of components is worked out with: the families of
// the vocabularies of this build, and what a source calls the type of a resource (ADR 0027).
func ComponentOptions() components.Options {
	families := map[string]string{}
	for _, table := range []map[string]string{domainaws.Families(), domainazure.Families()} {
		for prefix, family := range table {
			families[prefix] = family
		}
	}
	return components.Options{Families: families, ResourceTypeOf: resourceTypeOf()}
}

// contradictionOf says what the sources say of an entity they contradict, or of a part of it, in
// one line in the words given: the first disagreement among its claims and relationships (the
// ninth interviews). "" when they do not contradict it.
func contradictionOf(opened *openedIndex, words recordWords) drawio.Contradiction {
	graph := opened.graph
	return func(entityID string) string {
		records := []string{entityID}
		for _, edge := range graph.RelationshipsOf(entityID) {
			if edge.Type == "part_of" && edge.To == entityID {
				records = append(records, edge.From)
			}
		}
		for _, record := range records {
			for _, claim := range graph.ClaimsAbout(record) {
				if claim.Status == core.Conflict {
					return shortLine(words.claim(claim))
				}
			}
			for _, edge := range graph.RelationshipsOf(record) {
				if edge.Status == core.Conflict {
					line := impactLabel(graph, edge.From) + " " + relationshipWords(edge.Type) + " " + impactLabel(graph, edge.To)
					if words.japanese {
						line = japaneseLine(line)
					}
					return shortLine(line)
				}
			}
		}
		return ""
	}
}

// shortLine is a sentence as one line of a box: without its full stop, at most maxBoxLine long.
func shortLine(text string) string {
	text = strings.TrimRight(strings.Join(strings.Fields(text), " "), "。.")
	if jstext.Len16(text) > maxBoxLine {
		text = jstext.Slice16(text, maxBoxLine) + "…"
	}
	return text
}

// The longest line a box of a drawing says of a contradiction.
const maxBoxLine = 80

// writeComponents writes the components of every environment and the flows between them as a
// draw.io file (ADR 0027).
func writeComponents(in input, target explorerTarget) (*output, *core.Failure) {
	opened, failure := openFor(in.project, target.confirmedOnly)
	if failure != nil {
		return nil, failure
	}
	text, report := drawio.Components(components.Of(opened.index, opened.graph, ComponentOptions()), languageOfRun(in), contradictionOf(opened, recordWordsOf(in, opened.graph)))
	if err := writeWhole(target.file, text); err != nil {
		return nil, fail("write_failed", "Could not write "+target.shown+": the target must be a file")
	}
	return &output{
		data: jsonx.Object{
			{Key: "file", Value: target.shown},
			{Key: "format", Value: "drawio"},
			{Key: "level", Value: "components"},
			{Key: "bytes", Value: len(text)},
			{Key: "environments", Value: report.Environments},
			{Key: "vertices", Value: report.Vertices},
			{Key: "edges", Value: report.Edges},
			{Key: "byFamily", Value: report.ByFamily},
			{Key: "confirmedOnly", Value: target.confirmedOnly},
		},
		text: confirmedLine(target.confirmedOnly, []string{
			"Wrote " + target.shown,
			"Open it in draw.io. Its icons are named from draw.io's own shape libraries; the file holds no picture.",
			number(report.Vertices) + " components in " + number(report.Environments) + " environments, " + number(report.Edges) + " flows.",
			"Pass --level resources to draw resources instead.",
			"It holds names, types and statuses of records, and no text of your documents. Look at it before you share it.",
		}),
	}, nil
}

// writeDrawio writes the structure diagram as a draw.io file.
func writeDrawio(in input, target explorerTarget) (*output, *core.Failure) {
	if in.arguments.flags["evidence-text"] {
		return nil, fail(usage, "--evidence-text is for the explorer: a draw.io file quotes no evidence")
	}
	// Components by default (ADR 0027); resources when asked for, or when a walk is given.
	level, given := in.arguments.value("level")
	walk := len(in.arguments.lists["seed"]) > 0
	for _, name := range []string{"depth", "max-entities"} {
		if _, set := in.arguments.value(name); set {
			walk = true
		}
	}
	// A system of few parts is drawn by its resources when no level is asked for (ADR 0077).
	auto := false
	if !given && !walk {
		opened, failure := openFor(in.project, target.confirmedOnly)
		if failure != nil {
			return nil, failure
		}
		auto = fewParts(components.Of(opened.index, opened.graph, ComponentOptions()))
	}
	switch {
	case !given && walk, given && level == "resources", auto:
	case !given, level == "components":
		if walk {
			return nil, fail(usage, "--seed, --depth and --max-entities are for --level resources")
		}
		return writeComponents(in, target)
	default:
		return nil, fail(usage, "--level is components or resources")
	}
	limits, invalid := limitsFrom(in.arguments, []limitOption{{"depth", "maxDepth"}, {"max-entities", "maxEntities"}})
	if invalid != "" {
		return nil, fail(usage, "--"+invalid+" must be a whole number")
	}
	valid, issues := schema.Parse(core.RetrievalLimitsSchema, limits)
	if len(issues) > 0 {
		return nil, fail("invalid_request", schema.Prettify(issues))
	}
	bounds := core.LimitsFromJSON(valid.(jsonx.Object))

	opened, failure := openFor(in.project, target.confirmedOnly)
	if failure != nil {
		return nil, failure
	}
	diagram, failure := drawio.Build(opened.graph, drawio.Options{
		SeedIDs:        in.arguments.lists["seed"],
		MaxDepth:       bounds.MaxDepth,
		MaxEntities:    bounds.MaxEntities,
		ResourceTypeOf: resourceTypeOf(),
		Language:       languageOfRun(in),
		// A system of few parts drawn whole says its rules on its lines (ADR 0125), unless the rules
		// are asked for as boxes (the ninth interviews).
		Fold:          auto && !in.arguments.flags["rules-as-boxes"],
		Contradiction: contradictionOf(opened, recordWordsOf(in, opened.graph)),
	})
	if failure != nil {
		return nil, failure
	}
	text := diagram.XML()
	if err := writeWhole(target.file, text); err != nil {
		// The cause may name a local path, so it is not repeated.
		return nil, fail("write_failed", "Could not write "+target.shown+": the target must be a file")
	}

	report := diagram.Report()
	coverage := []any{}
	lines := []string{
		"Wrote " + target.shown,
		"Open it in draw.io. Its icons are named from draw.io's own shape libraries; the file holds no picture.",
		number(report.Vertices) + " resources and components in " + number(report.Boxes) + " directories, " + number(report.Edges) + " edges.",
	}
	for _, provider := range report.Coverage {
		unmapped := make([]any, len(provider.Unmapped))
		for i, resourceType := range provider.Unmapped {
			unmapped[i] = resourceType
		}
		coverage = append(coverage, jsonx.Object{
			{Key: "provider", Value: provider.Provider},
			{Key: "resources", Value: provider.Resources},
			{Key: "mapped", Value: provider.Mapped},
			{Key: "unmapped", Value: unmapped},
		})
		lines = append(lines, provider.Provider+": "+number(provider.Mapped)+" of "+number(provider.Resources)+" resources have an icon of their type.")
	}
	if auto {
		lines = append(lines, "The system has few parts, so each resource is drawn. Pass --level components to draw the parts instead.")
	}
	if len(diagram.LimitsHit) > 0 {
		lines = append(lines, "Cut by "+jsonx.Stringify(anyList(diagram.LimitsHit), 0)+": pass --seed, --depth or --max-entities to draw another part.")
	}
	lines = append(lines, "It holds names, types and statuses of records, and no text of your documents. Look at it before you share it.")
	return &output{
		data: jsonx.Object{
			{Key: "file", Value: target.shown},
			{Key: "format", Value: "drawio"},
			{Key: "level", Value: "resources"},
			{Key: "bytes", Value: len(text)},
			{Key: "vertices", Value: report.Vertices},
			{Key: "boxes", Value: report.Boxes},
			{Key: "edges", Value: report.Edges},
			{Key: "relationships", Value: jsonx.Object{
				{Key: "drawn", Value: report.Relationships},
				{Key: "contained", Value: report.Contained},
				{Key: "bundled", Value: report.Bundled},
			}},
			{Key: "coverage", Value: coverage},
			{Key: "limits", Value: jsonx.Object{{Key: "maxDepth", Value: bounds.MaxDepth}, {Key: "maxEntities", Value: bounds.MaxEntities}}},
			{Key: "limitsHit", Value: anyList(diagram.LimitsHit)},
			{Key: "frontier", Value: anyList(diagram.Frontier)},
			{Key: "omitted", Value: diagram.Omitted},
			{Key: "confirmedOnly", Value: target.confirmedOnly},
		},
		text: confirmedLine(target.confirmedOnly, lines),
	}, nil
}

func anyList(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

// fewParts says whether the environment of the most components has fewer than wiki.FewParts of
// them and at most wiki.MaxResourcesDrawn resources: the rule of the drawing of the wiki
// (ADR 0077).
func fewParts(architecture components.Architecture) bool {
	var largest *components.Environment
	for i := range architecture.Environments {
		if candidate := &architecture.Environments[i]; largest == nil || len(candidate.Components) > len(largest.Components) {
			largest = candidate
		}
	}
	if largest == nil || len(largest.Components) == 0 || len(largest.Components) >= wiki.FewParts {
		return false
	}
	resources := 0
	for _, component := range largest.Components {
		resources += len(component.Resources)
	}
	return resources <= wiki.MaxResourcesDrawn
}

// confirmedLine says, after the first line, that only confirmed records are drawn, when they are.
func confirmedLine(confirmedOnly bool, lines []string) []string {
	if !confirmedOnly {
		return lines
	}
	return append([]string{lines[0], "Only the confirmed records and the relationships between them are drawn."}, lines[1:]...)
}
