package fixtures

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/evaluation"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// BuiltAt is the time a built index says it was made at, so that two builds of a fixture are the
// same text.
const BuiltAt = "2026-11-27T00:00:00.000Z"

// Built is the index of a fixture as a reader gets it (ADR 0056): its `source/` copied into a
// directory of its own, `atlas init` and `atlas index` run there with the domains of this build,
// no environment and a fixed clock. Nothing of `ground-truth/` is read. The directory is
// removed before it returns.
func Built(directory string) (*core.Index, *core.Graph, error) {
	index, graph, _, err := BuiltWithWords(directory)
	return index, graph, err
}

// BuiltWithWords is Built with the words of the texts behind the evidence that `atlas index`
// keeps next to the index (ADR 0102); nil when it kept none.
func BuiltWithWords(directory string) (*core.Index, *core.Graph, query.Words, error) {
	project, err := os.MkdirTemp("", "atlas-built-")
	if err != nil {
		return nil, nil, nil, err
	}
	defer os.RemoveAll(project)
	if err := os.CopyFS(project, os.DirFS(filepath.Join(directory, "source"))); err != nil {
		return nil, nil, nil, err
	}
	for _, argv := range [][]string{{"init"}, {"index"}} {
		var stderr strings.Builder
		code := cli.Main(argv, cli.IO{
			Cwd:     project,
			Stdout:  func(string) {},
			Stderr:  func(text string) { stderr.WriteString(text) },
			Now:     func() string { return BuiltAt },
			Catalog: cli.BuiltInDomains,
		})
		if code != 0 {
			return nil, nil, nil, errors.New("atlas " + argv[0] + " of " + filepath.Base(directory) + " failed: " + stderr.String())
		}
	}
	var words query.Words
	if text, found := storage.LoadWords(filepath.Join(project, ".atlas")); found {
		if parsed, ok := query.ParseWords(text); ok {
			words = query.AsWords(parsed)
		}
	}
	index, failure, err := storage.LoadIndex(filepath.Join(project, ".atlas"))
	if err != nil {
		return nil, nil, nil, err
	}
	if failure != nil {
		return nil, nil, nil, failure
	}
	var definitions []*core.DomainDefinition
	for _, entry := range cli.BuiltInDomains {
		// The domains a project of files gets when its configuration names none.
		if len(entry.ForAdapters) == 0 {
			definitions = append(definitions, entry.New().Domain.Definition)
		}
	}
	// And those of the sections of documents, which a source has unless it says not to
	// (ADR 0095).
	definitions = append(definitions, domaindocs.SectionsDomain(nil).Definition, domaindocs.GuideDomain(nil).Definition)
	registry, failure := core.NewTypeRegistry(definitions)
	if failure != nil {
		return nil, nil, nil, failure
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		return nil, nil, nil, errors.New("the built index does not build: " + issues[0].Message)
	}
	return index, graph, words, nil
}

// LoadBuilt is Load with the index the pipeline built from the fixture's files in place of its
// ground truth. The questions stay those written against the ground truth, which is kept to find
// their evidence by where it is (evaluation.Project.Truth).
func LoadBuilt(directory string) (*evaluation.Project, []evaluation.Task, error) {
	project, tasks, err := Load(directory)
	if err != nil {
		return nil, nil, err
	}
	index, graph, err := Built(directory)
	if err != nil {
		return nil, nil, err
	}
	var documents map[string]string
	for _, files := range project.Documents {
		documents = files
	}
	var readable []string
	for _, source := range index.Sources {
		if source.Availability == "available" {
			readable = append(readable, source.ID)
		}
	}
	if len(readable) != 1 {
		return nil, nil, errors.New("the built index must have exactly one source that can be read")
	}
	return &evaluation.Project{Index: index, Graph: graph, Documents: map[string]map[string]string{readable[0]: documents}, Truth: project.Graph}, tasks, nil
}
