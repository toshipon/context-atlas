// Package memsource is a source held in memory, for tests and for the tools tests use.
package memsource

import (
	"context"
	"sort"
	"sync"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Adapter is a source held in memory: path to text.
type Adapter struct {
	mutex    sync.Mutex
	SourceID string
	Files    map[string]string
	// Media types for paths that are not files of a tree.
	MediaTypes map[string]string
	// What the source says a path holds, without the path being read. A path without one has
	// no tag.
	Tags map[string]string
	// Counts how often each path was read.
	Reads map[string]int
}

// Record is the source as an index names it.
func (a *Adapter) Record() core.Source {
	return core.Source{ID: a.SourceID, Adapter: a.AdapterID(), Description: "Test source", Availability: "available"}
}

// AdapterID names the adapter.
func (a *Adapter) AdapterID() string { return "memory" }

// Capabilities are none: the source only lists and reads.
func (a *Adapter) Capabilities() core.SourceCapabilities { return core.SourceCapabilities{} }

// Discover lists the files in the order of their paths.
func (a *Adapter) Discover(_ context.Context, yield func(core.SourceItem) bool) error {
	paths := make([]string, 0, len(a.Files))
	for path := range a.Files {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(i, j int) bool { return jstext.Less(paths[i], paths[j]) })
	for _, path := range paths {
		item := core.SourceItem{Locator: core.Locator{SourceID: a.SourceID, Path: path}, Revision: "r1", SizeBytes: int64(len(a.Files[path])), MediaType: a.MediaTypes[path], ContentTag: a.Tags[path]}
		if !yield(item) {
			break
		}
	}
	return nil
}

// Fetch returns the text of a file, or the lines of it a locator names.
func (a *Adapter) Fetch(_ context.Context, locator core.Locator, _ int) (core.SourceFetchResult, error) {
	text, found := a.Files[locator.Path]
	if a.Reads != nil {
		a.mutex.Lock()
		a.Reads[locator.Path]++
		a.mutex.Unlock()
	}
	if !found {
		return core.SourceFetchResult{Reason: core.ReasonNotFound}, nil
	}
	return core.SourceFetchResult{OK: true, Text: core.SelectLines(text, locator.Lines), Revision: "r1"}, nil
}
