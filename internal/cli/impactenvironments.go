package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/terraform"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// What an impact says of each environment beyond whether the change reaches it (the eighth
// interviews): the other environments that fetch the module of a call from the same repository,
// with their versions, and the value a variable has in each environment.

// sameSource is what the environments do with the source of a module called with git::.
type sameSource struct {
	source terraform.RemoteSource
	// The other environments that call the same repository and path, each with its version.
	using []usingSource
	// The environments that do not call it.
	notUsing []string
}

type usingSource struct{ environment, ref string }

// sameSourceOf is what the environments do with the source of the module the target calls, when
// it calls one with git::; false otherwise.
func sameSourceOf(opened *openedIndex, targetID string) (sameSource, bool) {
	source, remote := remoteSourceOf(opened.graph, targetID)
	if !remote || source.Path == "" {
		return sameSource{}, false
	}
	environments := wiki.EnvironmentsOf(opened.index, opened.graph, wiki.Options{})
	own := ""
	if target := opened.graph.Entity(targetID); target != nil {
		own = environmentOfEntity(opened.graph, target, environments)
	}
	out := sameSource{source: source}
	calling := map[string]bool{own: true}
	for _, entity := range opened.graph.Entities() {
		other, isRemote := remoteSourceOf(opened.graph, entity.ID)
		if !isRemote || entity.ID == targetID || other.Repository != source.Repository || other.Path != source.Path {
			continue
		}
		environment := environmentOfEntity(opened.graph, entity, environments)
		if environment == "" || calling[environment] {
			continue
		}
		calling[environment] = true
		out.using = append(out.using, usingSource{environment, other.Ref})
	}
	for _, environment := range environments {
		if !calling[environment.Name] && !slices.Contains(out.notUsing, environment.Name) {
			out.notUsing = append(out.notUsing, environment.Name)
		}
	}
	slices.SortStableFunc(out.using, func(a, b usingSource) int { return wiki.StageRank(a.environment) - wiki.StageRank(b.environment) })
	slices.SortStableFunc(out.notUsing, func(a, b string) int { return wiki.StageRank(a) - wiki.StageRank(b) })
	return out, len(out.using)+len(out.notUsing) > 0
}

func (s sameSource) JSON() jsonx.Object {
	using := make([]any, len(s.using))
	for i, one := range s.using {
		using[i] = jsonx.Object{{Key: "environment", Value: one.environment}, {Key: "ref", Value: one.ref}}
	}
	return jsonx.Object{
		{Key: "repository", Value: s.source.Repository}, {Key: "path", Value: s.source.Path}, {Key: "ref", Value: s.source.Ref},
		{Key: "using", Value: using}, {Key: "notUsing", Value: append([]string{}, s.notUsing...)},
	}
}

// line is what the text of an impact says of it.
func (s sameSource) line() string {
	var parts []string
	if len(s.using) > 0 {
		said := make([]string, len(s.using))
		for i, one := range s.using {
			said[i] = one.environment
			if one.ref != "" {
				said[i] += " (" + one.ref + ")"
			}
		}
		parts = append(parts, strings.Join(said, ", "))
	} else {
		parts = append(parts, "none other")
	}
	switch len(s.notUsing) {
	case 0:
	case 1:
		parts = append(parts, s.notUsing[0]+" does not use it")
	default:
		parts = append(parts, strings.Join(s.notUsing, ", ")+" do not use it")
	}
	return "Environments that use the same source: " + strings.Join(parts, "; ")
}

// environmentValue is the value a variable has in one environment: set there, or its default.
type environmentValue struct {
	environment string
	// set, default or unknown.
	state string
	// Empty when it is withheld or not stated.
	value string
	// What sets it: the argument of a call of the module or the line of a file of values, or the
	// variable of the environment whose default it is; and the file it is in.
	by, byPath string
	// The default it is set over, when the variable declares another (the ninth interviews).
	overrides string
	// The version the environment fetches the module at, when it calls it from a remote
	// repository; the default is then the one declared here, not that of the version.
	ref string
	// The argument of the call that passes it, when one does, and the repository of a call from a
	// remote one.
	argument, repository string
}

// The value a statement of a setting states (wiki.valueStated): `30` of "var.x defaults to 30."
// and of "x is 30 in infra/envs/stg/terraform.tfvars.".
var valueOfStatement = regexp.MustCompile(`^\S+ (?:is|defaults to) (.+?)(?: in \S+)?\.$`)

// environmentValues is where the value of a variable in each environment is worked out, for the
// impact, the explorer and what bears on a change alike (the ninth interviews).
type environmentValues struct {
	graph        *core.Graph
	environments []wiki.EnvironmentOf
	withholds    func(*core.Claim) bool
}

func environmentValuesOf(opened *openedIndex) environmentValues {
	return environmentValues{graph: opened.graph, environments: wiki.EnvironmentsOf(opened.index, opened.graph, wiki.Options{}), withholds: withholdsIn(opened.graph)}
}

// stated is the value a confirmed claim of an entity states, and whether there is one.
func (e environmentValues) stated(id, suffix string) (string, bool) {
	for _, claim := range e.graph.ClaimsAbout(id) {
		if claim.ID != "claim:"+id+suffix || !strings.HasPrefix(claim.Status, "confirmed_") {
			continue
		}
		if e.withholds(claim) {
			return "", true
		}
		if found := valueOfStatement.FindStringSubmatch(claim.Statement); found != nil {
			return found[1], true
		}
		return "", true
	}
	return "", false
}

// pathOf is the file an entity is declared in.
func (e environmentValues) pathOf(id string) string {
	if entity := e.graph.Entity(id); entity != nil {
		if at, ok := firstLocator(e.graph, entity); ok {
			return at.Path
		}
	}
	return ""
}

// ofVariable is what sets a variable of an environment: the line of a file of values, else its
// default.
func (e environmentValues) ofVariable(id string) environmentValue {
	for _, edge := range e.graph.RelationshipsOf(id) {
		if edge.From == id && edge.Type == "depends_on" {
			if value, found := e.stated(edge.To, "/value"); found {
				return environmentValue{state: "set", value: value, by: edge.To, byPath: e.pathOf(edge.To)}
			}
		}
	}
	if value, found := e.stated(id, "/default"); found {
		return environmentValue{state: "default", value: value, by: id, byPath: e.pathOf(id)}
	}
	return environmentValue{state: "unknown"}
}

// of are the values a variable has in each environment, in the order of the stages: of a variable
// of an environment, what a file of values sets or its default; of a variable of a module, what
// each call of the module passes, followed to the variable of the environment it reads, or the
// default of the module where a call passes nothing. A call of the directory of the variable from
// a remote repository passes it by the argument of its name, and says the version it fetches.
// The environments are those reached and those that call it so. Nil for what is not a variable.
func (e environmentValues) of(targetID string, reached []string) []environmentValue {
	graph := e.graph
	target := graph.Entity(targetID)
	if target == nil || graph.CoreTypeOf(target.Type) != "configuration" || !strings.HasPrefix(target.Name, "var.") {
		return nil
	}
	fallback, declared := e.stated(targetID, "/default")
	over := func(value environmentValue) environmentValue {
		if value.state == "set" && declared && fallback != "" && value.value != "" && value.value != fallback {
			value.overrides = fallback
		}
		return value
	}
	if own := environmentOfEntity(graph, target, e.environments); own != "" {
		value := e.ofVariable(targetID)
		if value.state == "default" {
			value.by, value.byPath = "", ""
		}
		value.environment = own
		if value.state == "set" {
			value = over(value)
		}
		return []environmentValue{value}
	}
	passed := map[string]*core.Entity{}
	for _, edge := range graph.RelationshipsOf(targetID) {
		if edge.From != targetID || edge.Type != "depends_on" {
			continue
		}
		if argument := graph.Entity(edge.To); argument != nil {
			if environment := environmentOfEntity(graph, argument, e.environments); environment != "" {
				passed[environment] = argument
			}
		}
	}
	order := append([]string{}, reached...)
	refs, repositories := map[string]string{}, map[string]string{}
	if folder := directoryOfTarget(graph, targetID); folder != "" && folder != "." {
		name := strings.TrimPrefix(target.Name, "var.")
		for _, entity := range graph.Entities() {
			source, remote := remoteSourceOf(graph, entity.ID)
			if !remote || source.Path != folder {
				continue
			}
			environment := environmentOfEntity(graph, entity, e.environments)
			if environment == "" || refs[environment] != "" || repositories[environment] != "" {
				continue
			}
			if !slices.Contains(order, environment) {
				order = append(order, environment)
			}
			refs[environment], repositories[environment] = source.Ref, source.Repository
			if argument := graph.Entity("config:" + strings.TrimPrefix(entity.ID, "module:") + "/" + name); argument != nil && passed[environment] == nil {
				passed[environment] = argument
			}
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return wiki.StageRank(a) - wiki.StageRank(b) })
	var out []environmentValue
	for _, environment := range order {
		value := environmentValue{state: "unknown"}
		if argument := passed[environment]; argument == nil {
			if declared {
				value = environmentValue{state: "default", value: fallback}
			}
		} else {
			for _, edge := range graph.RelationshipsOf(argument.ID) {
				if edge.From == argument.ID && edge.Type == "references" {
					if variable := graph.Entity(edge.To); variable != nil && strings.HasPrefix(variable.Name, "var.") {
						value = e.ofVariable(variable.ID)
						break
					}
				}
			}
			if value.state == "unknown" {
				if literal, found := e.stated(argument.ID, "/value"); found && !strings.HasPrefix(literal, "var.") {
					value = environmentValue{state: "set", value: literal, by: argument.ID, byPath: e.pathOf(argument.ID)}
				}
			}
			value = over(value)
			value.argument = argument.ID
		}
		value.environment, value.ref, value.repository = environment, refs[environment], repositories[environment]
		out = append(out, value)
	}
	return out
}

// valuesByEnvironment are the values a variable has in each environment (environmentValues.of).
func valuesByEnvironment(opened *openedIndex, targetID string, reached []string) []environmentValue {
	return environmentValuesOf(opened).of(targetID, reached)
}

func valuesJSON(values []environmentValue) []any {
	out := make([]any, len(values))
	for i, one := range values {
		said := jsonx.Object{{Key: "environment", Value: one.environment}, {Key: "state", Value: one.state}, {Key: "value", Value: one.value}}
		if one.by != "" {
			said = append(said, jsonx.Member{Key: "by", Value: one.by}, jsonx.Member{Key: "path", Value: one.byPath})
		}
		if one.overrides != "" {
			said = append(said, jsonx.Member{Key: "overrides", Value: one.overrides})
		}
		if one.ref != "" {
			said = append(said, jsonx.Member{Key: "ref", Value: one.ref})
		}
		out[i] = said
	}
	return out
}

// said is what the text says of the value of one environment.
func (one environmentValue) said() string {
	value := one.value
	if value == "" {
		value = "(not shown)"
	}
	var notes []string
	var out string
	switch one.state {
	case "set":
		out = one.environment + ": set " + value
		if one.byPath != "" {
			out += " by " + one.byPath
		}
		if one.overrides != "" {
			notes = append(notes, "overrides the default "+one.overrides)
		}
	case "default":
		out = one.environment + ": default " + value
		switch {
		case one.byPath != "":
			out += " of " + one.byPath
		case one.ref != "":
			notes = append(notes, "as declared here")
		}
	default:
		out = one.environment + ": not known"
	}
	if one.ref != "" {
		notes = append(notes, "fetches "+one.ref)
	}
	if len(notes) > 0 {
		out += " (" + strings.Join(notes, "; ") + ")"
	}
	return out
}

// valuesLine says the value a variable has in each environment.
func valuesLine(values []environmentValue) string {
	said := make([]string, len(values))
	for i, one := range values {
		said[i] = one.said()
	}
	return "Values by environment: " + strings.Join(said, ", ")
}

// countValues counts what sets a variable in each environment with what depends on it, and
// leaves on the impact that the versions some environments fetch are not read (the ninth
// interviews): their values are those of the calls, and their defaults those of this source.
func countValues(opened *openedIndex, impact *query.Impact, values []environmentValue) {
	graph := opened.graph
	statusOf := func(id string) (string, string) {
		for _, edge := range graph.RelationshipsOf(id) {
			if edge.Type == "depends_on" && edge.To == id {
				return edge.ID, edge.Status
			}
		}
		return "", core.Inference
	}
	var refs []string
	repository := ""
	for _, value := range values {
		for _, id := range []string{value.argument, value.by} {
			if entity := graph.Entity(id); entity != nil && id != impact.TargetID {
				relationship, status := statusOf(id)
				impact.SetBy(entity, relationship, status)
			}
		}
		if value.repository != "" {
			repository = value.repository
			if value.ref != "" && !slices.Contains(refs, value.ref) {
				refs = append(refs, value.ref)
			}
		}
	}
	if repository != "" {
		impact.Leave(query.Reason{Reason: "remote_versions_not_read", Detail: repository + " " + strings.Join(refs, ","),
			Resolve: "read " + repository + " at those versions, or call the module from this source"})
	}
}

// remoteVersionsLine says that the versions of a remote repository some environments fetch are
// not read.
func remoteVersionsLine(reason query.Reason) string {
	repository, refs, _ := strings.Cut(reason.Detail, " ")
	versions := "the versions"
	if refs != "" {
		list := strings.Split(refs, ",")
		versions = list[0]
		if len(list) > 1 {
			versions = strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
		}
	}
	return "  what " + versions + " of " + repository + " declare is not read: the values above are of the calls, the defaults of this source"
}

// valuesSetAgainst are the values of the variable a proposal or a disagreement of an impact is set
// against, in each environment: of the target when it is a variable, or of the variable a setting
// of the target reads.
func valuesSetAgainst(opened *openedIndex, impact *query.Impact, reached []string) []environmentValue {
	if values := valuesByEnvironment(opened, impact.TargetID, reached); len(values) > 0 {
		return values
	}
	for _, edge := range opened.graph.RelationshipsOf(impact.TargetID) {
		if edge.From == impact.TargetID && edge.Type == "references" {
			if values := valuesByEnvironment(opened, edge.To, reached); len(values) > 0 {
				return values
			}
		}
	}
	return nil
}

// withValuesSaid says, at the end of what bears on a change that holds a proposal or a
// disagreement, what the configuration sets in each environment (the ninth interviews): a
// sentence that says "the configuration sets 21" is read beside what prod sets.
func withValuesSaid(text []string, bearing bearing, values []environmentValue) []string {
	if len(values) < 2 || len(bearing.proposals)+len(bearing.conflicts) == 0 {
		return text
	}
	at := slices.Index(text, "What bears on the change:")
	if at < 0 {
		return text
	}
	end := at + 1
	for end < len(text) && strings.HasPrefix(text[end], "  ") {
		end++
	}
	said := make([]string, len(values))
	for i, one := range values {
		said[i] = one.said()
	}
	return slices.Insert(text, end, "  What the configuration sets in each environment: "+strings.Join(said, ", "))
}

// environmentValuesDocument is the value of each variable of a directory an environment calls
// from a remote repository, in each environment, by the ID of the variable, as the data document
// of the explorer holds it; nil when there is none. The comparison of the explorer says the calls
// from this source; these are what it cannot see, worked out as impact works them out.
func environmentValuesDocument(opened *openedIndex) any {
	graph := opened.graph
	folders := map[string]bool{}
	for _, entity := range graph.Entities() {
		if source, remote := remoteSourceOf(graph, entity.ID); remote && source.Path != "" {
			folders[source.Path] = true
		}
	}
	if len(folders) == 0 {
		return nil
	}
	values := environmentValuesOf(opened)
	out := jsonx.Object{}
	for _, entity := range graph.EntitiesOfCoreType("configuration") {
		if !strings.HasPrefix(entity.Name, "var.") || !folders[directoryOfTarget(graph, entity.ID)] || environmentOfEntity(graph, entity, values.environments) != "" {
			continue
		}
		impact, failure := query.ImpactOf(opened.index, graph, query.ImpactRequest{EntityID: entity.ID})
		if failure != nil {
			continue
		}
		if said := values.of(entity.ID, environmentsReached(opened, impact).names); len(said) > 0 {
			out = append(out, jsonx.Member{Key: entity.ID, Value: valuesJSON(said)})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
