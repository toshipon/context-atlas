package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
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
}

// The value a statement of a setting states (wiki.valueStated): `30` of "var.x defaults to 30."
// and of "x is 30 in infra/envs/stg/terraform.tfvars.".
var valueOfStatement = regexp.MustCompile(`^\S+ (?:is|defaults to) (.+?)(?: in \S+)?\.$`)

// valuesByEnvironment are the values a variable has in each environment the change reaches, in
// the order of the stages: of a variable of an environment, what a file of values sets or its
// default; of a variable of a module, what each call of the module passes, followed to the
// variable of the environment it reads, or the default of the module where a call passes nothing.
// Nil for what is not a variable.
func valuesByEnvironment(opened *openedIndex, targetID string, reached []string) []environmentValue {
	graph := opened.graph
	target := graph.Entity(targetID)
	if target == nil || graph.CoreTypeOf(target.Type) != "configuration" || !strings.HasPrefix(target.Name, "var.") {
		return nil
	}
	environments := wiki.EnvironmentsOf(opened.index, graph, wiki.Options{})
	withholds := withholdsIn(graph)
	stated := func(id, suffix string) (string, bool) {
		for _, claim := range graph.ClaimsAbout(id) {
			if claim.ID != "claim:"+id+suffix || !strings.HasPrefix(claim.Status, "confirmed_") {
				continue
			}
			if withholds(claim) {
				return "", true
			}
			if found := valueOfStatement.FindStringSubmatch(claim.Statement); found != nil {
				return found[1], true
			}
			return "", true
		}
		return "", false
	}
	// What sets a variable of an environment: the line of a file of values, else its default.
	ofVariable := func(id string) (string, string) {
		for _, edge := range graph.RelationshipsOf(id) {
			if edge.From == id && edge.Type == "depends_on" {
				if value, found := stated(edge.To, "/value"); found {
					return "set", value
				}
			}
		}
		if value, found := stated(id, "/default"); found {
			return "default", value
		}
		return "unknown", ""
	}
	var out []environmentValue
	if own := environmentOfEntity(graph, target, environments); own != "" {
		state, value := ofVariable(targetID)
		return []environmentValue{{own, state, value}}
	}
	passed := map[string]*core.Entity{}
	for _, edge := range graph.RelationshipsOf(targetID) {
		if edge.From != targetID || edge.Type != "depends_on" {
			continue
		}
		if argument := graph.Entity(edge.To); argument != nil {
			if environment := environmentOfEntity(graph, argument, environments); environment != "" {
				passed[environment] = argument
			}
		}
	}
	for _, environment := range reached {
		argument := passed[environment]
		if argument == nil {
			value, found := stated(targetID, "/default")
			state := "default"
			if !found {
				state = "unknown"
			}
			out = append(out, environmentValue{environment, state, value})
			continue
		}
		state, value := "unknown", ""
		for _, edge := range graph.RelationshipsOf(argument.ID) {
			if edge.From == argument.ID && edge.Type == "references" {
				if variable := graph.Entity(edge.To); variable != nil && strings.HasPrefix(variable.Name, "var.") {
					state, value = ofVariable(variable.ID)
					break
				}
			}
		}
		if state == "unknown" {
			if literal, found := stated(argument.ID, "/value"); found && !strings.HasPrefix(literal, "var.") {
				state, value = "set", literal
			}
		}
		out = append(out, environmentValue{environment, state, value})
	}
	return out
}

func valuesJSON(values []environmentValue) []any {
	out := make([]any, len(values))
	for i, one := range values {
		out[i] = jsonx.Object{{Key: "environment", Value: one.environment}, {Key: "state", Value: one.state}, {Key: "value", Value: one.value}}
	}
	return out
}

// valuesLine says the value a variable has in each environment.
func valuesLine(values []environmentValue) string {
	said := make([]string, len(values))
	for i, one := range values {
		value := one.value
		if value == "" {
			value = "(not shown)"
		}
		switch one.state {
		case "set":
			said[i] = one.environment + ": set " + value
		case "default":
			said[i] = one.environment + ": default " + value
		default:
			said[i] = one.environment + ": not known"
		}
	}
	return "Values by environment: " + strings.Join(said, ", ")
}
