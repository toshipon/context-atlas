package cli

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/terraform"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// The value claim of the source of a module call, as the extractor writes it.
var sourceIs = regexp.MustCompile(`^source is "(.*)"\.$`)

// remoteSourceOf is where the module a call names is fetched from, when it is fetched with
// `git::`: read from the value of the argument `source` of the call (the seventh interviews).
func remoteSourceOf(graph *core.Graph, moduleID string) (terraform.RemoteSource, bool) {
	scope, isModule := strings.CutPrefix(moduleID, "module:")
	if !isModule {
		return terraform.RemoteSource{}, false
	}
	setting := "config:" + scope + "/source"
	for _, claim := range graph.ClaimsAbout(setting) {
		if claim.ID != "claim:"+setting+"/value" {
			continue
		}
		if found := sourceIs.FindStringSubmatch(claim.Statement); found != nil {
			return terraform.RemoteSourceOf(found[1])
		}
	}
	return terraform.RemoteSource{}, false
}

// fetchedFrom is the line inspect says it with.
func fetchedFrom(source terraform.RemoteSource) string {
	line := "Fetched from: the repository " + source.Repository
	if source.Path != "" {
		line += ", path " + source.Path
	}
	if source.Ref != "" {
		line += ", fixed at " + source.Ref
	}
	return line
}

// notReached are environments that call a module at the path of the target from a remote
// repository instead of from this source: a change to the target does not reach them.
type notReached struct {
	names  []string
	source terraform.RemoteSource
}

func (n notReached) JSON() jsonx.Object {
	return jsonx.Object{
		{Key: "names", Value: n.names}, {Key: "repository", Value: n.source.Repository},
		{Key: "path", Value: n.source.Path}, {Key: "ref", Value: n.source.Ref},
	}
}

// line is what the text of an impact says of them.
func (n notReached) line() string {
	why := "they call the remote repository " + n.source.Repository + " instead"
	if n.source.Ref != "" {
		why = "they call the version of the remote repository fixed at " + n.source.Ref
	}
	return "Not reached: " + strings.Join(n.names, ", ") + " (" + why + ")"
}

// directoryOfTarget is the directory a target of an impact is in, or is: the folder itself, the
// folder of a file, or the folder of the lines an entity is declared in.
func directoryOfTarget(graph *core.Graph, id string) string {
	if folder, found := strings.CutPrefix(id, "dir:"); found {
		return folder
	}
	if file, found := strings.CutPrefix(id, "file:"); found {
		return path.Dir(file)
	}
	if entity := graph.Entity(id); entity != nil && len(entity.EvidenceIDs) > 0 {
		if cited := graph.Evidence(entity.EvidenceIDs[0]); cited != nil {
			return path.Dir(cited.Record.Locator.Path)
		}
	}
	return ""
}

// environmentsNotReached are the environments of the list that a change to the target does not
// reach because they call the module it is part of from a remote repository, one group for each
// source, in the order of the stages.
func environmentsNotReached(graph *core.Graph, targetID string, environments []wiki.EnvironmentOf, reached []string) []notReached {
	folder := directoryOfTarget(graph, targetID)
	if folder == "" || folder == "." {
		return nil
	}
	var out []notReached
	for _, entity := range graph.Entities() {
		source, remote := remoteSourceOf(graph, entity.ID)
		if !remote || source.Path == "" || (folder != source.Path && !strings.HasPrefix(folder, source.Path+"/")) {
			continue
		}
		environment := environmentOfEntity(graph, entity, environments)
		if environment == "" || slices.Contains(reached, environment) {
			continue
		}
		at := slices.IndexFunc(out, func(n notReached) bool { return n.source == source })
		if at < 0 {
			out = append(out, notReached{source: source})
			at = len(out) - 1
		}
		if !slices.Contains(out[at].names, environment) {
			out[at].names = append(out[at].names, environment)
		}
	}
	for _, group := range out {
		slices.SortStableFunc(group.names, func(a, b string) int { return wiki.StageRank(a) - wiki.StageRank(b) })
	}
	return out
}

// environmentOfEntity is the environment of the list whose directory holds the lines an entity is
// declared in, or none.
func environmentOfEntity(graph *core.Graph, entity *core.Entity, environments []wiki.EnvironmentOf) string {
	if len(entity.EvidenceIDs) == 0 {
		return ""
	}
	cited := graph.Evidence(entity.EvidenceIDs[0])
	if cited == nil {
		return ""
	}
	at := cited.Record.Locator
	for _, environment := range environments {
		if environment.SourceID == at.SourceID && (environment.Path == "." || strings.HasPrefix(at.Path, environment.Path+"/")) {
			return environment.Name
		}
	}
	return ""
}

// remoteModulesOf are the module calls of the index whose module is fetched with git::, as the
// data document of the explorer holds them, or nil when there is none.
func remoteModulesOf(graph *core.Graph) any {
	var out []any
	for _, entity := range graph.Entities() {
		if source, remote := remoteSourceOf(graph, entity.ID); remote {
			out = append(out, jsonx.Object{
				{Key: "id", Value: entity.ID}, {Key: "repository", Value: source.Repository},
				{Key: "path", Value: source.Path}, {Key: "ref", Value: source.Ref},
			})
		}
	}
	if out == nil {
		return nil
	}
	return out
}
