package integration

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainaws"
	"github.com/toshipon/context-atlas/internal/domainazure"
	"github.com/toshipon/context-atlas/internal/domaincode"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/storage"
)

// architectureOf indexes a copy of a fixture with the command line and works out its
// components as the explorer's data document does.
func architectureOf(t *testing.T, fixture, config string) components.Architecture {
	t.Helper()
	directory := copyFixture(t, fixture, config)
	atlasIn(t, directory, "index")
	index, failure, err := storage.LoadIndex(directory + "/.atlas")
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	codeDomain, _ := domaincode.New(domaincode.Options{})
	definitions := []*core.DomainDefinition{domaindocs.Domain().Definition, domainaws.Definition(), domainazure.Definition(), codeDomain.Definition, domaindocs.SectionsDomain(nil).Definition, domaindocs.GuideDomain(nil).Definition}
	registry, issue := core.NewTypeRegistry(definitions)
	if issue != nil {
		t.Fatal(issue)
	}
	graph, issues := core.BuildGraph(index, registry)
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	return components.Of(index, graph, cli.ComponentOptions())
}

func keysOfComponents(environment components.Environment) string {
	var keys []string
	for _, component := range environment.Components {
		keys = append(keys, component.Key)
	}
	return strings.Join(keys, " ")
}

func flowsOf(environment components.Environment) map[string]int {
	out := map[string]int{}
	for _, flow := range environment.Flows {
		out[strings.TrimPrefix(flow.From, environment.ID+"/")+" -> "+strings.TrimPrefix(flow.To, environment.ID+"/")] = flow.Count
	}
	return out
}

func TestComponentsOfTheAzureFixture(t *testing.T) {
	architecture := architectureOf(t, azureFixture, azureConfig)
	var names []string
	for _, environment := range architecture.Environments {
		names = append(names, environment.Name)
	}
	if strings.Join(names, " ") != "dev prod" {
		t.Fatalf("environments %v", names)
	}
	dev, prod := architecture.Environments[0], architecture.Environments[1]
	if got := keysOfComponents(dev); got != "app management monitoring network secrets" {
		t.Errorf("dev: %s", got)
	}
	if got := keysOfComponents(prod); got != "app identity management monitoring network secrets" {
		t.Errorf("prod: %s", got)
	}
	flows := flowsOf(dev)
	for _, want := range []string{
		"app -> network", "app -> monitoring", "app -> secrets", "monitoring -> secrets", "network -> management",
	} {
		if flows[want] == 0 {
			t.Errorf("no flow %s among %v", want, flows)
		}
	}
	for flow := range flows {
		if strings.HasPrefix(flow, "network -> app") {
			t.Errorf("a flow against the direction of the references: %s", flow)
		}
	}
	t.Logf("dev flows: %v", flows)
}

// A directory of modules is never a root of the architecture, whether a call reaches it or not
// (ADR 0084): the multi-environment fixture calls two of its modules by a Git address of the same
// repository and none calls a third, and the structure files all three as shared.
func TestADirectoryOfModulesIsNeverARootOfTheArchitecture(t *testing.T) {
	var paths []string
	for _, environment := range architectureOf(t, multiEnvironmentFixture, multiEnvironmentConfig).Environments {
		paths = append(paths, environment.Path)
	}
	want := []string{"bootstrap", "infra/envs/dev", "infra/envs/edge", "infra/envs/prod", "infra/envs/stg"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("roots %v, want %v", paths, want)
	}
}
