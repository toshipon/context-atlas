package components

import "github.com/toshipon/context-atlas/internal/jsonx"

func countsJSON(counts []Count) []any {
	out := make([]any, len(counts))
	for i, count := range counts {
		out[i] = jsonx.Object{{Key: "name", Value: count.Name}, {Key: "count", Value: count.Count}}
	}
	return out
}

func instancesJSON(instances []Instance) []any {
	out := make([]any, len(instances))
	for i, instance := range instances {
		out[i] = jsonx.Object{{Key: "name", Value: instance.Name}, {Key: "id", Value: instance.ID}}
	}
	return out
}

func flowsJSON(flows []Flow) []any {
	out := make([]any, len(flows))
	for i, flow := range flows {
		out[i] = jsonx.Object{
			{Key: "from", Value: flow.From},
			{Key: "to", Value: flow.To},
			{Key: "count", Value: flow.Count},
			{Key: "types", Value: countsJSON(flow.Types)},
			{Key: "statuses", Value: countsJSON(flow.Statuses)},
			{Key: "relationshipIds", Value: append([]string{}, flow.RelationshipIDs...)},
		}
	}
	return out
}

// JSON is the architecture as the explorer's data document holds it (docs/explorer-contract.md).
func (a Architecture) JSON() jsonx.Object {
	environments := make([]any, len(a.Environments))
	for i, environment := range a.Environments {
		listed := make([]any, len(environment.Components))
		for n, component := range environment.Components {
			listed[n] = jsonx.Object{
				{Key: "id", Value: component.ID},
				{Key: "key", Value: component.Key},
				{Key: "instances", Value: instancesJSON(component.Instances)},
				{Key: "family", Value: component.Family},
				{Key: "resources", Value: append([]string{}, component.Resources...)},
				{Key: "resourceTypes", Value: countsJSON(component.ResourceTypes)},
			}
		}
		groups := make([]any, len(environment.Groups))
		for n, group := range environment.Groups {
			groups[n] = jsonx.Object{
				{Key: "family", Value: group.Family},
				{Key: "components", Value: append([]string{}, group.Components...)},
				{Key: "resources", Value: group.Resources},
			}
		}
		environments[i] = jsonx.Object{
			{Key: "id", Value: environment.ID},
			{Key: "sourceId", Value: environment.SourceID},
			{Key: "path", Value: environment.Path},
			{Key: "name", Value: environment.Name},
			{Key: "revision", Value: environment.Revision},
			{Key: "resources", Value: environment.Resources},
			{Key: "byFamily", Value: environment.ByFamily},
			{Key: "components", Value: listed},
			{Key: "flows", Value: flowsJSON(environment.Flows)},
			{Key: "groups", Value: groups},
			{Key: "groupFlows", Value: flowsJSON(environment.GroupFlows)},
			{Key: "shared", Value: append([]string{}, environment.SharedPaths...)},
		}
	}
	return jsonx.Object{
		{Key: "notice", Value: Notice},
		{Key: "maxBoxes", Value: MaxBoxes},
		{Key: "families", Value: append([]string{}, Families...)},
		{Key: "environments", Value: environments},
	}
}

// Notice travels with the architecture: what it is and what it is not.
const Notice = "Components are grouped from the records by a rule: the resources of the module calls or stacks of one family that call one module or whose names say they are one thing, or of one family in an environment. The grouping is not a record; each component lists the calls and the resources it was made of."
