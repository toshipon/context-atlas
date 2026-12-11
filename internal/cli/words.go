package cli

import (
	"context"
	"path"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// The words of the texts behind the evidence (ADR 0102)
// ---------------------------------------------------------------------------------------------

// Texts read for their words at once, and how many at a time.
const (
	wordsBatch       = 100
	wordsConcurrency = 8
)

// Documents whose words are read: what a person writes in prose. A file of code or of
// configuration is left out, as what it sets is stated by records or withheld (ADR 0015, 0017).
var proseExtensions = map[string]bool{".txt": true, ".rst": true, ".adoc": true}

func isProseDocument(file string) bool {
	return pipeline.IsMarkdown(file) || proseExtensions[strings.ToLower(path.Ext(file))]
}

// writeWords keeps, next to an index just written, the hashed words of the texts its evidence
// points to in documents of prose. A text is known by its content hash, so the words of one
// the last run read are kept as they were, and only a text new to this index is read: an update
// writes what a full rebuild writes. A text that cannot be read now, or no longer has its hash,
// has no words; a source that needs the network is not asked. Nothing of it is an error: a
// search without words reads the records only.
func writeWords(p *project, index *core.Index) {
	registry, failure := p.registry()
	if failure != nil {
		return
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		return
	}
	previous := map[string][]string{}
	if text, found := storage.LoadWords(p.atlasDirectory); found {
		if parsed, ok := query.ParseWords(text); ok {
			previous = parsed
		}
	}
	out := map[string][]string{}
	var wanted []string
	asked := map[string]bool{}
	// A text any evidence of which is withheld keeps no words, as it is never quoted (ADR 0099).
	withholds := withheldText(graph)
	withheld := map[string]bool{}
	for i := range index.Evidence {
		if withholds(index.Evidence[i].ID) && index.Evidence[i].ContentHash != "" {
			withheld[index.Evidence[i].ContentHash] = true
		}
	}
	for i := range index.Evidence {
		evidence := &index.Evidence[i]
		// Words are kept by the hash of their text; one with a detected secret has none (ADR 0189).
		if evidence.ContentHash == "" || !isProseDocument(evidence.Locator.Path) || asked[evidence.ContentHash] || withheld[evidence.ContentHash] {
			continue
		}
		asked[evidence.ContentHash] = true
		if words, known := previous[evidence.ContentHash]; known {
			out[evidence.ContentHash] = words
			continue
		}
		wanted = append(wanted, evidence.ID)
	}
	for start := 0; start < len(wanted); start += wordsBatch {
		batch := wanted[start:min(start+wordsBatch, len(wanted))]
		fetched, failure := core.FetchEvidence(context.Background(), graph, batch, p.adapters, core.FetchOptions{
			Limits: jsonx.Object{{Key: "maxDocuments", Value: float64(wordsBatch)}, {Key: "concurrency", Value: float64(wordsConcurrency)}},
		})
		if failure != nil {
			return
		}
		for _, outcome := range fetched {
			// Text that changed since the index was written is not what its hash names.
			// A text that holds a word that suggests a secret is never quoted, and keeps no words
			// either (ADR 0099, amended).
			if outcome.Outcome != core.OutcomeFetched || heldText(string(outcome.Text)) {
				continue
			}
			redacted, _ := pipeline.RedactText(string(outcome.Text))
			out[graph.Evidence(outcome.EvidenceID).Record.ContentHash] = query.TextWords(redacted)
		}
	}
	// A project with no text of prose keeps no file of words.
	if len(out) == 0 || storage.SaveWords(p.atlasDirectory, query.SerializeWords(out)) != nil {
		storage.RemoveWords(p.atlasDirectory)
	}
}

// wordsOf are the words kept next to the index of a project, or nil.
func wordsOf(p *project) query.Words {
	text, found := storage.LoadWords(p.atlasDirectory)
	if !found {
		return nil
	}
	parsed, ok := query.ParseWords(text)
	if !ok {
		return nil
	}
	return query.AsWords(parsed)
}

// wordsForAgents are the words of the texts of the sources that let an agent read their text
// (`agentAccess`, ADR 0007): a tool of `atlas mcp` that finds a record by a word of a text tells
// an agent that the text holds it. The command line, which a person reads, uses every word
// (ADR 0102).
func wordsForAgents(p *project, opened *openedIndex) query.Words {
	if opened.words == nil {
		return nil
	}
	out := query.Words{}
	for i := range opened.index.Evidence {
		evidence := &opened.index.Evidence[i]
		if set := opened.words[evidence.ContentHash]; set != nil && p.agentAccess[evidence.Locator.SourceID] {
			out[evidence.ContentHash] = set
		}
	}
	return out
}
