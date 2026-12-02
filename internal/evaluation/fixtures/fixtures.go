// Package fixtures loads a fixture for the evaluation harness: its ground-truth index, the
// documents of its source and its curated questions. The harness itself reads no file.
package fixtures

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/evaluation"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/sourcefs"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The curated questions of a fixture, next to its ground-truth index.
const questionsFile = "questions.json"

const maxDocumentBytes = 1024 * 1024

func parsed(file string) (any, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return jsonx.Parse(jstext.BufferToString(data))
}

// Load reads the fixture in a directory: `domain.json`, `ground-truth/` and `source/`. The
// documents are those of the one source of the index that can be read; a source that is recorded
// as inaccessible has no documents here, as it has none for a reader.
func Load(directory string) (*evaluation.Project, []evaluation.Task, error) {
	definition, err := parsed(filepath.Join(directory, "domain.json"))
	if err != nil {
		return nil, nil, err
	}
	domain, failure := core.ParseDomainDefinition(definition)
	if failure != nil {
		return nil, nil, failure
	}
	groundTruth := filepath.Join(directory, "ground-truth")
	index, failure, err := storage.LoadIndex(groundTruth)
	if err != nil {
		return nil, nil, err
	}
	if failure != nil {
		return nil, nil, failure
	}
	registry, failure := core.NewTypeRegistry([]*core.DomainDefinition{domain})
	if failure != nil {
		return nil, nil, failure
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		return nil, nil, errors.New("the ground-truth index does not build: " + issues[0].Message)
	}

	var readable []string
	for _, source := range index.Sources {
		if source.Availability == "available" {
			readable = append(readable, source.ID)
		}
	}
	if len(readable) != 1 {
		return nil, nil, errors.New("the fixture must have exactly one source that can be read")
	}
	adapter, err := sourcefs.New(sourcefs.Options{SourceID: readable[0], Root: filepath.Join(directory, "source"), Revision: "fixture-1"})
	if err != nil {
		return nil, nil, err
	}
	documents := map[string]string{}
	var items []core.SourceItem
	if err := adapter.Discover(context.Background(), func(item core.SourceItem) bool {
		// A place that could not be listed is not a document.
		if item.Unlisted == "" {
			items = append(items, item)
		}
		return true
	}); err != nil {
		return nil, nil, err
	}
	for _, item := range items {
		fetched, err := adapter.Fetch(context.Background(), item.Locator, maxDocumentBytes)
		if err != nil || !fetched.OK {
			return nil, nil, errors.New("a document of the fixture could not be read: " + item.Locator.Path)
		}
		documents[item.Locator.Path] = fetched.Text
	}

	questions, err := parsed(filepath.Join(groundTruth, questionsFile))
	if err != nil {
		return nil, nil, err
	}
	tasks, failure := evaluation.ParseTasks(questions)
	if failure != nil {
		return nil, nil, failure
	}
	return &evaluation.Project{Index: index, Graph: graph, Documents: map[string]map[string]string{readable[0]: documents}}, tasks, nil
}
