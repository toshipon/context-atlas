package query

import (
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// dirtySuffix marks a revision of a file that differed from the version it names.
const dirtySuffix = "+dirty"

// FreshnessOptions is what the caller knows of an index besides what it holds.
type FreshnessOptions struct {
	// When the index was written; empty when it cannot be told.
	IndexedAt string
	// The sources read over the network.
	Remote map[string]bool
	// The sources whose revisions are versions a reader can name, such as the commits of a
	// working tree.
	Versioned map[string]bool
	// What changed in the sources since, as JSON; nil when it cannot be told.
	Changes jsonx.Object
	// When each remote source was last read to the end, and which are out of date: older than
	// StaleDays (ADR 0078). StaleDays is 0 for a project with no remote source.
	Fetched   map[string]string
	Stale     map[string]bool
	StaleDays int
}

// Freshness says how fresh an index is (ADR 0073): when it was written, what each source was read
// at, and what changed since.
func Freshness(index *core.Index, options FreshnessOptions) jsonx.Object {
	type seen struct {
		revisions  map[string]int
		dirty      bool
		capturedAt string
	}
	bySource := map[string]*seen{}
	for _, evidence := range index.Evidence {
		of := bySource[evidence.Locator.SourceID]
		if of == nil {
			of = &seen{revisions: map[string]int{}}
			bySource[evidence.Locator.SourceID] = of
		}
		revision, dirty := strings.CutSuffix(evidence.Revision, dirtySuffix)
		if revision != "" {
			of.revisions[revision]++
		}
		of.dirty = of.dirty || dirty
		if jstext.Less(of.capturedAt, evidence.CapturedAt) {
			of.capturedAt = evidence.CapturedAt
		}
	}
	ids := make([]string, len(index.Sources))
	for i, source := range index.Sources {
		ids[i] = source.ID
	}
	sort.Slice(ids, func(i, j int) bool { return jstext.Less(ids[i], ids[j]) })
	sources := make([]any, 0, len(ids))
	for _, id := range ids {
		source := jsonx.Object{{Key: "id", Value: id}, {Key: "remote", Value: options.Remote[id]}}
		if of := bySource[id]; of != nil {
			if options.Versioned[id] {
				// The revision most of the evidence was read at; of two as frequent, the first
				// in code-unit order.
				best, count := "", 0
				for revision, n := range of.revisions {
					if n > count || (n == count && jstext.Less(revision, best)) {
						best, count = revision, n
					}
				}
				if best != "" {
					source = append(source, jsonx.Member{Key: "revision", Value: best})
				}
				if of.dirty {
					source = append(source, jsonx.Member{Key: "dirty", Value: true})
				}
			}
			if of.capturedAt != "" {
				source = append(source, jsonx.Member{Key: "capturedAt", Value: of.capturedAt})
			}
		}
		if at := options.Fetched[id]; at != "" {
			source = append(source, jsonx.Member{Key: "fetchedAt", Value: at})
		}
		if options.Stale[id] {
			source = append(source, jsonx.Member{Key: "stale", Value: true})
		}
		sources = append(sources, source)
	}
	out := jsonx.Object{}
	if options.IndexedAt != "" {
		out = append(out, jsonx.Member{Key: "indexedAt", Value: options.IndexedAt})
	}
	out = append(out, jsonx.Member{Key: "sources", Value: sources})
	if options.StaleDays > 0 {
		out = append(out, jsonx.Member{Key: "staleDays", Value: options.StaleDays})
	}
	if options.Changes != nil {
		out = append(out, jsonx.Member{Key: "changes", Value: options.Changes})
	}
	return out
}
