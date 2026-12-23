package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// What a run remembers, next to the index it belongs to
// ---------------------------------------------------------------------------------------------
//
// `atlas index` writes two files: the index, and what it remembered of the documents
// (pipeline.Memory). The second is used by the next run only when it belongs: written by this
// build of atlas, next to the very index that is there now. Otherwise the next run works every
// document through, and says why.

const (
	stateFile    = atlasDirectory + "/" + storage.StateFileName
	stateVersion = 1

	modeUpdate = "incremental"
	modeFull   = "full"
)

// stateHeader is the first line of the state file: what the rest belongs to, and what the run
// that wrote it did.
type stateHeader struct {
	build string
	// The hash of the index file the state was written with.
	index      string
	indexedAt  string
	mode       string
	documents  struct{ listed, read, extracted, reused int }
	remembered int
	// Whether no index was there before the run, and how many records of the one that was there
	// the run did not write again (the interviews of 2026-11-30).
	first   bool
	removed int
	// The values of settings this run changed (ADR 0172).
	values []query.ValueChange
	// The reasons that may be out of date: a comment next to a value that changed while the
	// comment did not, carried from run to run (ADR 0176).
	stale []query.ValueChange
	// What changed under the conditions to look at a decision again, carried from run to run
	// (ADR 0192).
	revisit []query.Revisit
	// The version of the rules secrets were looked for by (ADR 0099, decision 8).
	secretRules string
}

func documentsJSON(listed, read, extracted, reused int) jsonx.Object {
	return jsonx.Object{{Key: "listed", Value: listed}, {Key: "read", Value: read}, {Key: "extracted", Value: extracted}, {Key: "reused", Value: reused}}
}

func (h stateHeader) text() string {
	header := jsonx.Object{
		{Key: "version", Value: stateVersion},
		{Key: "build", Value: h.build},
		{Key: "index", Value: h.index},
		{Key: "indexedAt", Value: h.indexedAt},
		{Key: "mode", Value: h.mode},
		{Key: "documents", Value: documentsJSON(h.documents.listed, h.documents.read, h.documents.extracted, h.documents.reused)},
		{Key: "remembered", Value: h.remembered},
		{Key: "first", Value: h.first},
		{Key: "removed", Value: h.removed},
		{Key: "values", Value: valueChangesJSON(h.values)},
		{Key: "secretRules", Value: h.secretRules},
	}
	if len(h.stale) > 0 {
		header = append(header, jsonx.Member{Key: "staleReasons", Value: valueChangesJSON(h.stale)})
	}
	if len(h.revisit) > 0 {
		header = append(header, jsonx.Member{Key: "revisit", Value: revisitJSON(h.revisit, true)})
	}
	return jsonx.Stringify(header, 0)
}

func valueChangesJSON(changes []query.ValueChange) []any {
	out := make([]any, len(changes))
	for i, change := range changes {
		out[i] = change.JSON()
	}
	return out
}

// sidesOfRun are the index before a run and the index it wrote, each with the values it states of
// its settings (ADR 0172); nothing when there was no index before it or a graph does not build.
func sidesOfRun(p *project, before, after *core.Index) (runSide, runSide) {
	registry, failure := p.registry()
	if before == nil || failure != nil {
		return runSide{}, runSide{}
	}
	// The index before may be one an earlier version wrote, with what is withheld now (ADR 0099,
	// decision 7): what it said is read by the judgment the index is written with.
	before, _ = pipeline.RedactSecrets(before)
	old, issues := core.BuildGraph(before, registry)
	now, nowIssues := core.BuildGraph(after, registry)
	if issues != nil || nowIssues != nil {
		return runSide{}, runSide{}
	}
	// Nothing of it is written but whether a value changed: any key compares.
	key := []byte("run")
	return runSide{before, query.SettingValues(before, old, withholdsIn(old), key)}, runSide{after, query.SettingValues(after, now, withholdsIn(now), key)}
}

// readState splits a state file into its header and what was remembered, as text. The last
// result is false for text that is not a state.
func readState(text string) (stateHeader, string, bool) {
	first, rest, found := strings.Cut(text, "\n")
	value, err := jsonx.Parse(first)
	object, isObject := value.(jsonx.Object)
	if !found || err != nil || !isObject {
		return stateHeader{}, "", false
	}
	if version, _ := object.Get("version"); version != float64(stateVersion) {
		return stateHeader{}, "", false
	}
	texts := func(key string) string {
		found, _ := object.Get(key)
		out, _ := found.(string)
		return out
	}
	header := stateHeader{build: texts("build"), index: texts("index"), indexedAt: texts("indexedAt"), mode: texts("mode"), secretRules: texts("secretRules")}
	documents, _ := object.Get("documents")
	counts, _ := documents.(jsonx.Object)
	count := func(of jsonx.Object, key string) int {
		found, _ := of.Get(key)
		out, _ := found.(float64)
		return int(out)
	}
	header.documents.listed, header.documents.read = count(counts, "listed"), count(counts, "read")
	header.documents.extracted, header.documents.reused = count(counts, "extracted"), count(counts, "reused")
	header.remembered = count(object, "remembered")
	header.removed = count(object, "removed")
	wasFirst, _ := object.Get("first")
	header.first = wasFirst == true
	values, _ := object.Get("values")
	header.values = query.ValueChangesOf(values)
	stale, _ := object.Get("staleReasons")
	header.stale = query.ValueChangesOf(stale)
	revisit, _ := object.Get("revisit")
	header.revisit = query.RevisitsOf(revisit)
	if header.build == "" || header.index == "" || (header.mode != modeUpdate && header.mode != modeFull) {
		return stateHeader{}, "", false
	}
	return header, rest, true
}

// hashOfIndexFile is the hash of the index file as it is on disk; false when there is none.
func hashOfIndexFile(p *project) (string, bool) {
	file := filepath.Join(p.atlasDirectory, storage.IndexFileName)
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}
	return core.ContentHashOf(string(data)), true
}

// The reasons a run works everything through, in the words a reader is told.
const (
	fullAskedFor      = "a full rebuild was asked for"
	fullNoBuild       = "this build of atlas cannot be told from another"
	fullNothing       = "nothing was remembered"
	fullUnreadable    = "what was remembered cannot be read"
	fullOtherBuild    = "it was remembered by another build of atlas"
	fullOtherIndex    = "the index is not the one that was remembered"
	fullConfiguration = "the configuration changed"
	fullOtherRules    = "the rules secrets are looked for by changed"
	fullStale         = "a document changed without its source saying so"
	fullFailed        = "the update failed"
)

// remembered returns the state that belongs to the index that is there, or the reason there is
// none to use.
func remembered(p *project, build string) (stateHeader, string, string) {
	if build == "" {
		return stateHeader{}, "", fullNoBuild
	}
	text, found := storage.LoadState(p.atlasDirectory)
	if !found {
		return stateHeader{}, "", fullNothing
	}
	header, rest, ok := readState(text)
	if !ok {
		return stateHeader{}, "", fullUnreadable
	}
	if header.build != build {
		return stateHeader{}, "", fullOtherBuild
	}
	if header.secretRules != pipeline.SecretRulesVersion {
		return stateHeader{}, "", fullOtherRules
	}
	if hash, present := hashOfIndexFile(p); !present || hash != header.index {
		return stateHeader{}, "", fullOtherIndex
	}
	return header, rest, ""
}

func (io IO) build() string {
	if io.Build == nil {
		return ""
	}
	return io.Build()
}

// ---------------------------------------------------------------------------------------------
// index
// ---------------------------------------------------------------------------------------------

var indexCommand = command{
	name:    "index",
	summary: "Build the index from the configured sources, working through what changed",
	usage:   "atlas index [--allow-network] [--full]",
	options: map[string]option{"allow-network": {}, "full": {}},
	run: func(in input) (*output, *core.Failure) {
		// Also for a run that is not started by Main, such as the refresh of atlas serve (ADR 0073).
		if in.arguments.flags["allow-network"] && offline(in.io) {
			return nil, fail("offline", offlineMessage)
		}
		if in.arguments.flags["allow-network"] {
			if failure := in.project.readyForNetwork(); failure != nil {
				return nil, failure
			}
		}
		previous, _, _ := storage.LoadIndex(in.project.atlasDirectory)
		build := in.io.build()

		// What the last run remembered is used when it belongs to the index that is there: by an
		// update for every document that did not change, and by any run for a document it
		// cannot read, of which what the last run made then stays.
		memory, mode, reason := pipeline.NewMemory(), modeFull, fullAskedFor
		var lastKnown *pipeline.Memory
		if _, kept, unusable := remembered(in.project, build); unusable != "" {
			if !in.arguments.flags["full"] {
				reason = unusable
			}
		} else if parsed, ok := pipeline.ParseMemory(kept); ok && previous != nil {
			lastKnown = parsed
			if !in.arguments.flags["full"] {
				memory, mode = parsed, modeUpdate
				in.project.remembered = parsed.Items()
			}
		} else if !in.arguments.flags["full"] {
			reason = fullUnreadable
		}
		linkers := in.project.linkers
		// A model is asked only when a source opted in and there is a model to ask. It runs
		// last, so that no other pass builds on what it proposed.
		var extraction *agent.Linker
		if asking := in.project.agentExtraction; len(asking) > 0 && in.io.Provider != nil {
			sources := map[string]bool{}
			for _, id := range asking {
				sources[id] = true
			}
			var err error
			extraction, err = agent.NewLinker(in.io.Provider, agent.ExtractionOptions{Sources: sources, AllowNetwork: in.arguments.flags["allow-network"]})
			if err != nil {
				return nil, fail("invalid_provider", "The model provider of this build has no valid ID")
			}
			linkers = append(append([]pipeline.Linker{}, linkers...), extraction)
		}
		now := in.io.Now()
		run := func() (*core.Index, *pipeline.Report, *core.Failure, error) {
			return pipeline.Run(pipeline.Input{
				Sources:      in.project.sources,
				Domains:      in.project.domains,
				Linkers:      linkers,
				Now:          now,
				AllowNetwork: in.arguments.flags["allow-network"],
				Previous:     previous,
				Memory:       memory,
				LastKnown:    lastKnown,
			})
		}
		// A source that could not be read to the end, or that refused the credential, is not put
		// right by asking again. The run ends, and nothing is written: the index and what was
		// remembered stay as they were.
		stopped := func(failure *core.Failure, report *pipeline.Report) *core.Failure {
			if failure == nil || report == nil || (failure.Code != core.ReasonCredentialRefused && failure.Code != pipeline.FailureSourceUnavailable) {
				return nil
			}
			return in.project.sourcesFailed(failure.Code, report, "Nothing was written: the index and what was remembered are as they were.")
		}
		index, report, failure, err := run()
		in.project.lastReport = report
		if said := stopped(failure, report); err == nil && said != nil {
			return nil, said
		}
		if mode == modeUpdate && err == nil && failure != nil {
			// An update that fails is made again without what was remembered: that may be what
			// is wrong, and a full rebuild is always right.
			mode, reason = modeFull, fullFailed
			if failure.Code == "stale_memory" {
				reason = fullStale
			}
			memory, in.project.remembered = pipeline.NewMemory(), nil
			index, report, failure, err = run()
			in.project.lastReport = report
			if said := stopped(failure, report); err == nil && said != nil {
				return nil, said
			}
		}
		if err != nil {
			return nil, fail("index_failed", "The run was stopped")
		}
		if failure != nil {
			return nil, fail("index_failed", failure.Message)
		}
		if mode == modeUpdate && !report.Remembered {
			mode, reason = modeFull, fullConfiguration
		}
		// The pipeline has already redacted. This is the last gate before anything is written.
		if len(pipeline.ScanForSecrets(index)) > 0 {
			return nil, fail("secret_detected", "The index still holds a detected secret; nothing written")
		}
		first, removed := recordsRemoved(previous, index)
		lost := goneOf(previous, index, languageOfRun(in) == "ja")
		if err := storage.SaveIndex(in.project.atlasDirectory, index); err != nil {
			// The cause may name a local path, so it is not repeated.
			return nil, fail("save_failed", "Could not write "+indexFile+"; the previous index is untouched")
		}
		// The words of the texts behind its evidence, for search (ADR 0102).
		writeWords(in.project, index)
		// What was remembered is kept for the index just written. If it cannot be kept, the old
		// state goes: it belongs to an index that is no longer there.
		documents := report.Documents
		sideBefore, sideAfter := sidesOfRun(in.project, previous, index)
		changes := query.ValueChanges(sideBefore.values, sideAfter.values)
		// The reasons the run before found may be out of date, carried on (ADR 0176).
		var earlier []query.ValueChange
		var revisit []query.Revisit
		if text, found := storage.LoadState(in.project.atlasDirectory); found {
			if last, _, ok := readState(text); ok {
				earlier, revisit = last.stale, judgedAgain(last.revisit, last.secretRules)
			}
		}
		header := stateHeader{build: build, indexedAt: now, mode: mode, secretRules: pipeline.SecretRulesVersion, remembered: memory.Documents(), values: changes, first: first, removed: removed,
			stale: query.StaleReasons(earlier, changes, previous, index), revisit: revisitsOfRun(revisit, sideBefore, sideAfter)}
		header.documents.listed, header.documents.read, header.documents.extracted, header.documents.reused = documents.Listed, documents.Read, documents.Extracted, documents.Reused
		hash, hashed := hashOfIndexFile(in.project)
		header.index = hash
		if !hashed || build == "" || storage.SaveState(in.project.atlasDirectory, header.text()+"\n"+memory.Serialize()) != nil {
			storage.RemoveState(in.project.atlasDirectory)
		}
		forgetTagsOfSecrets(in.project, memory.Items())
		// Every remote source was read to the end (ADR 0078).
		if in.arguments.flags["allow-network"] {
			recordFetched(in.project, now)
		}

		update := jsonx.Object{{Key: "mode", Value: mode}}
		line := "Documents: " + number(documents.Listed) + " listed, " + number(documents.Read) + " read, " + number(documents.Extracted) + " worked through"
		if mode == modeUpdate {
			line += ", " + number(documents.Reused) + " as they were before (" + modeUpdate + ")"
		} else {
			update = append(update, jsonx.Member{Key: "reason", Value: reason})
			line += " (" + modeFull + ": " + reason + ")"
		}
		update = append(update, jsonx.Member{Key: "documents", Value: documentsJSON(documents.Listed, documents.Read, documents.Extracted, documents.Reused)})
		// Said only when there is one: a document that could not be read, of which what the
		// last run made stays in the index.
		if documents.Kept == 1 {
			update = append(update, jsonx.Member{Key: "kept", Value: documents.Kept})
			line += "\n1 document could not be read and is kept as it was; its evidence is marked inaccessible"
		} else if documents.Kept > 1 {
			update = append(update, jsonx.Member{Key: "kept", Value: documents.Kept})
			line += "\n" + number(documents.Kept) + " documents could not be read and are kept as they were; their evidence is marked inaccessible"
		}
		// The same for the documents of a source that was not asked, because the network was not
		// allowed: what the last run made of them stays, and their evidence is stale.
		if documents.NotAsked > 0 {
			update = append(update, jsonx.Member{Key: "notAsked", Value: documents.NotAsked})
			line += "\n" + countOf(documents.NotAsked, "document", "documents") + " of " + strings.Join(notAskedSources(report), ", ") +
				" were not asked (no --allow-network) and are kept as they were; their evidence is marked stale"
		}
		data := append(jsonx.Object{{Key: "indexFile", Value: indexFile}}, report.JSON().(jsonx.Object)...)
		data = append(data, jsonx.Member{Key: "update", Value: update})
		text := summarizeReport(report)
		text = append(text[:len(text)-1], line, text[len(text)-1])
		if asking := in.project.agentExtraction; len(asking) > 0 {
			said, line := agentExtractionReport(asking, extraction)
			data = append(data, jsonx.Member{Key: "agentExtraction", Value: said})
			text = append(text[:len(text)-1], line, text[len(text)-1])
		}
		// The values this run changed, with what they were (ADR 0172).
		if len(changes) > 0 {
			data = append(data, jsonx.Member{Key: "changedValues", Value: valueChangesJSON(changes)})
			text = append(text, "Values changed since the last run ("+number(len(changes))+"):")
			for _, change := range changes {
				text = append(text, "  "+change.Line())
			}
		}
		// What a source holds and does not read is said last, where it is seen (ADR 0084).
		if unread := unreadValueFiles(in.project.directory, in.project.config.sources, in.io); len(unread) > 0 {
			data = append(data, jsonx.Member{Key: "unreadValueFiles", Value: valueFilesJSON(unread)})
			text = append(text, valueFilesLine(unread))
		}
		// What the run dropped of what it still records is said at the very end (the ninth
		// interviews): a link lost between two records that stay is not seen from a count.
		if len(lost) > 0 {
			data = append(data, jsonx.Member{Key: "gone", Value: goneJSON(lost)})
			text = append(text, goneLines(lost)...)
		}
		return &output{data: data, text: text}, nil
	},
}

// ---------------------------------------------------------------------------------------------
// status: how the index was built, and what changed since
// ---------------------------------------------------------------------------------------------

// indexingOf says how the index that is there was built, from the state next to it. Nil when
// there is no state to tell from.
func indexingOf(p *project, build string) (jsonx.Object, string) {
	text, found := storage.LoadState(p.atlasDirectory)
	if !found {
		return nil, ""
	}
	header, _, ok := readState(text)
	if !ok {
		return nil, ""
	}
	_, _, reason := remembered(p, build)
	documents := header.documents
	out := jsonx.Object{
		{Key: "indexedAt", Value: header.indexedAt},
		{Key: "mode", Value: header.mode},
		{Key: "documents", Value: documentsJSON(documents.listed, documents.read, documents.extracted, documents.reused)},
		{Key: "remembered", Value: header.remembered},
		// Whether the next run can use what was remembered.
		{Key: "usable", Value: reason == ""},
	}
	line := "Indexed at " + header.indexedAt + ": " + number(documents.listed) + " documents listed, " + number(documents.read) + " read"
	if header.mode == modeUpdate {
		line += ", " + number(documents.reused) + " as they were before"
	}
	line += " (" + header.mode + ")"
	if reason != "" {
		out = append(out, jsonx.Member{Key: "reason", Value: reason})
		line += ". The next run works every document through: " + reason + "."
	}
	return out, line
}

type documentRef struct{ sourceID, path string }

func refsJSON(list []documentRef) []any {
	return refsCounted(list, nil)
}

// evidenceIn is how much evidence points into a document, how much of it is stale or gone, and of
// how much that cannot be told by a hash.
type evidenceIn struct{ evidence, stale, unverifiable int }

// refsCounted is the documents with the evidence that points into each, when counts are given.
func refsCounted(list []documentRef, counts map[string]evidenceIn) []any {
	out := make([]any, 0, len(list))
	for _, ref := range list[:min(len(list), maxListedIDs)] {
		entry := jsonx.Object{{Key: "sourceId", Value: ref.sourceID}, {Key: "path", Value: ref.path}}
		if counts != nil {
			in := counts[ref.sourceID+"\n"+ref.path]
			entry = append(entry, jsonx.Member{Key: "evidence", Value: in.evidence}, jsonx.Member{Key: "stale", Value: in.stale})
			if in.unverifiable > 0 {
				entry = append(entry, jsonx.Member{Key: "unverifiable", Value: in.unverifiable})
			}
		}
		out = append(out, entry)
	}
	return out
}

func countOf(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return number(count) + " " + many
}

const (
	changesBytes   = 1024 * 1024
	changesTimeout = 10 * time.Second
)

// changesSince lists the sources again and compares them with what the last run remembered: no
// document is worked through and nothing is written. A document its source tags as it was is
// taken for unchanged; any other that was read before is read and compared by its hash. For
// the documents that changed, the evidence that points into them is read again, as
// `--verify` does for all of it.
func changesSince(in input, opened *openedIndex, allowNetwork bool) (jsonx.Object, []string, *core.Failure) {
	p := in.project
	_, kept, reason := remembered(p, in.io.build())
	memory, ok := pipeline.ParseMemory(kept)
	if reason == "" && !ok {
		reason = fullUnreadable
	}
	if reason != "" {
		return nil, nil, fail("no_state", "What changed since the index was built cannot be told: "+reason+`. Run "atlas index".`)
	}
	p.remembered = memory.Items()
	before := map[string]pipeline.Item{}
	bySource := map[string][]pipeline.Item{}
	for _, item := range memory.Items() {
		before[item.Locator.SourceID+"\n"+item.Locator.Path] = item
		bySource[item.Locator.SourceID] = append(bySource[item.Locator.SourceID], item)
	}

	var changed, added, removed []documentRef
	listed, unchanged, notAsked := 0, 0, 0
	changedDocuments := map[string]bool{}
	goneDocuments := map[string]bool{}
	for _, source := range p.sources {
		id := source.Record.ID
		// A source that may not be read now, or cannot be listed, is not compared.
		if source.Adapter.Capabilities().Network && !allowNetwork {
			notAsked += len(bySource[id])
			continue
		}
		seen := map[string]bool{}
		var items []core.SourceItem
		// The places the source says it could not list: what is there was not asked about.
		var places []string
		err := source.Adapter.Discover(context.Background(), func(item core.SourceItem) bool {
			switch {
			case item.Locator.SourceID != id || !core.Valid(core.LocatorSchema, item.Locator.JSON()):
			case item.Unlisted != "":
				places = append(places, item.Locator.Path+"/")
			default:
				items = append(items, item)
			}
			return true
		})
		// A credential that was refused is said as what it is, not as a source that was not
		// asked.
		if err != nil && core.ReasonOf(err) == core.ReasonCredentialRefused {
			return nil, nil, fail(core.ReasonCredentialRefused, credentialRefused(id, source.Record.Adapter)+" What changed since the index was built cannot be told.")
		}
		if err != nil {
			notAsked += len(bySource[id])
			continue
		}
		for _, item := range items {
			key := id + "\n" + item.Locator.Path
			if seen[key] {
				continue
			}
			seen[key] = true
			ref := documentRef{id, item.Locator.Path}
			known, remembered := before[key]
			// The index holds nothing of a document whose name holds a secret, and its name is
			// kept nowhere: there is nothing to compare, and it is not named here either.
			if !remembered && pipeline.NameHoldsSecret(item.Locator.Path) {
				continue
			}
			listed++
			sameItem := known.MediaType == item.MediaType && known.SizeBytes == item.SizeBytes
			switch {
			case !remembered:
				added = append(added, ref)
			case known.Withheld || known.Secret:
				// No hash of its text was kept, so reading it would tell nothing.
				if known.Unchanged(item) {
					unchanged++
				} else {
					changed = append(changed, ref)
					changedDocuments[key] = true
				}
			case sameItem && item.ContentTag != "" && item.ContentTag == known.ContentTag:
				unchanged++
			case known.ContentHash == "":
				// Never read: nothing in the index rests on it. Its size is all there is to go by.
				if sameItem {
					unchanged++
				} else {
					changed = append(changed, ref)
				}
			default:
				result, reason := core.FetchWithin(context.Background(), source.Adapter, core.Locator{SourceID: id, Path: item.Locator.Path}, changesBytes, changesTimeout)
				if reason == "" && sameItem && core.ContentHashOf(result.Text) == known.ContentHash {
					unchanged++
				} else {
					changed = append(changed, ref)
					changedDocuments[key] = true
				}
			}
		}
		for _, item := range bySource[id] {
			key := id + "\n" + item.Locator.Path
			if seen[key] {
				continue
			}
			unlisted := false
			for _, place := range places {
				unlisted = unlisted || strings.HasPrefix(item.Locator.Path+"/", place)
			}
			if unlisted {
				notAsked++
				continue
			}
			removed = append(removed, documentRef{id, item.Locator.Path})
			goneDocuments[key] = true
		}
	}

	// The evidence that points into a document that changed is read again; what points into a
	// document that is gone has nothing to be read.
	var toCheck []string
	stale := map[string]bool{}
	gone := 0
	// By document, so that each document listed says how much of it is stale (Y4).
	byDocument := map[string]evidenceIn{}
	documentOf := map[string]string{}
	for i := range opened.index.Evidence {
		evidence := &opened.index.Evidence[i]
		key := evidence.Locator.SourceID + "\n" + evidence.Locator.Path
		switch {
		case goneDocuments[key]:
			stale[evidence.ID] = true
			gone++
			byDocument[key] = evidenceIn{evidence: byDocument[key].evidence + 1, stale: byDocument[key].stale + 1}
		case changedDocuments[key]:
			toCheck = append(toCheck, evidence.ID)
			documentOf[evidence.ID] = key
			in := byDocument[key]
			in.evidence++
			byDocument[key] = in
		}
	}
	inChanged := len(toCheck) + gone
	staleCount, unverifiable := 0, 0
	for start := 0; start < len(toCheck); start += verifyBatch {
		batch := toCheck[start:min(start+verifyBatch, len(toCheck))]
		fetched, failure := core.FetchEvidence(context.Background(), opened.graph, batch, p.adapters, core.FetchOptions{
			Limits:       jsonx.Object{{Key: "maxDocuments", Value: float64(verifyBatch)}, readAgain},
			AllowNetwork: allowNetwork,
		})
		if failure != nil {
			return nil, nil, failure
		}
		for _, outcome := range fetched {
			if outcome.Outcome == core.OutcomeUnverifiable {
				// Its document changed, and whether its lines did cannot be told: what rests on
				// it is not said to stand.
				stale[outcome.EvidenceID] = true
				unverifiable++
				key := documentOf[outcome.EvidenceID]
				in := byDocument[key]
				in.unverifiable++
				byDocument[key] = in
			} else if outcome.Outcome != core.OutcomeFetched {
				stale[outcome.EvidenceID] = true
				staleCount++
				key := documentOf[outcome.EvidenceID]
				in := byDocument[key]
				in.stale++
				byDocument[key] = in
			}
		}
	}
	// The records that rest on it.
	var resting []string
	rests := func(id string, assertion *core.Assertion) {
		for _, evidenceID := range assertion.EvidenceIDs {
			if stale[evidenceID] {
				resting = append(resting, id)
				return
			}
		}
	}
	for i := range opened.index.Entities {
		rests(opened.index.Entities[i].ID, &opened.index.Entities[i].Assertion)
	}
	for i := range opened.index.Relationships {
		rests(opened.index.Relationships[i].ID, &opened.index.Relationships[i].Assertion)
	}
	for i := range opened.index.Claims {
		rests(opened.index.Claims[i].ID, &opened.index.Claims[i].Assertion)
	}

	upToDate := len(changed)+len(added)+len(removed) == 0 && notAsked == 0
	evidence := jsonx.Object{{Key: "inChangedDocuments", Value: inChanged}, {Key: "stale", Value: staleCount}, {Key: "gone", Value: gone}}
	// Said only when there is some.
	if unverifiable > 0 {
		evidence = append(evidence, jsonx.Member{Key: "unverifiable", Value: unverifiable})
	}
	data := jsonx.Object{
		{Key: "documents", Value: jsonx.Object{
			{Key: "listed", Value: listed}, {Key: "unchanged", Value: unchanged}, {Key: "changed", Value: len(changed)},
			{Key: "added", Value: len(added)}, {Key: "removed", Value: len(removed)}, {Key: "notAsked", Value: notAsked},
		}},
		{Key: "changed", Value: refsCounted(changed, byDocument)},
		{Key: "added", Value: refsJSON(added)},
		{Key: "removed", Value: refsCounted(removed, byDocument)},
		{Key: "evidence", Value: evidence},
		{Key: "records", Value: jsonx.Object{{Key: "onStaleEvidence", Value: len(resting)}, {Key: "ids", Value: anyStrings(resting[:min(len(resting), maxListedIDs)])}}},
		{Key: "upToDate", Value: upToDate},
	}

	// The conditions to look at a decision again that a change may have touched: of an earlier run,
	// and since the index was built (ADR 0192). Said only when there is one.
	var revisits []query.Revisit
	if last := lastRunOf(p); last != nil {
		revisits = slices.Clone(last.Revisit)
	}
	revisits = append(revisits, revisitsOfSources(opened, stale)...)
	if len(revisits) > 0 {
		data = append(data, jsonx.Member{Key: "revisit", Value: revisitJSON(revisits, false)})
	}

	text := []string{"Since the index was built: " + countOf(len(changed), "document", "documents") + " changed, " + number(len(added)) + " added, " + number(len(removed)) + " removed"}
	show := func(label string, list []documentRef) {
		for _, ref := range list[:min(len(list), maxListedIDs)] {
			line := "  " + label + strings.Repeat(" ", 9-len(label)) + ref.sourceID + " " + ref.path
			switch in := byDocument[ref.sourceID+"\n"+ref.path]; {
			case in.evidence == 0:
			case label == "removed":
				line += "  (evidence: " + number(in.evidence) + " gone)"
			case in.unverifiable > 0:
				line += "  (evidence: " + number(in.stale) + " of " + number(in.evidence) + " stale, " + number(in.unverifiable) + " cannot be verified by hash)"
			default:
				line += "  (evidence: " + number(in.stale) + " of " + number(in.evidence) + " stale)"
			}
			text = append(text, line)
		}
		if len(list) > maxListedIDs {
			text = append(text, "  and "+number(len(list)-maxListedIDs)+" more")
		}
	}
	show("changed", changed)
	show("added", added)
	show("removed", removed)
	if notAsked > 0 {
		text = append(text, countOf(notAsked, "document", "documents")+" of sources that were not asked: a source that is read over the network needs --allow-network, and a source that cannot be listed says nothing")
	}
	if inChanged > 0 {
		text = append(text, "Evidence, by the documents above: "+number(staleCount)+" stale, "+number(gone)+" gone. "+countOf(len(resting), "record rests", "records rest")+" on it")
	}
	if unverifiable > 0 {
		text = append(text, unverifiableLine(unverifiable))
	}
	if upToDate {
		text = append(text, "The index is up to date with its sources.")
	} else if len(changed)+len(added)+len(removed) > 0 {
		text = append(text, `Run "atlas index" to bring the index up to date.`)
	}
	if len(revisits) > 0 {
		text = append(text, revisitLines(opened.index, revisits)...)
	}
	return data, text, nil
}

// unchangedSince says of a document whether it is the one that was indexed, by what its source says
// of it without its text being read: its tag, or its size and when it was last written. False when
// that is not known. It is for a text the index holds no hash of (ADR 0189).
func unchangedSince(p *project, build string) func(core.Locator) bool {
	before := map[string]pipeline.Item{}
	for _, item := range itemsRemembered(p, build) {
		before[item.Locator.SourceID+"\n"+item.Locator.Path] = item
	}
	listed := map[string]map[string]core.SourceItem{}
	return func(locator core.Locator) bool {
		known, remembered := before[locator.SourceID+"\n"+locator.Path]
		adapter := p.adapters[locator.SourceID]
		if !remembered || adapter == nil || adapter.Capabilities().Network {
			return false
		}
		if listed[locator.SourceID] == nil {
			items := map[string]core.SourceItem{}
			listed[locator.SourceID] = items
			_ = adapter.Discover(context.Background(), func(item core.SourceItem) bool {
				if item.Unlisted == "" {
					items[item.Locator.Path] = item
				}
				return true
			})
		}
		item, there := listed[locator.SourceID][locator.Path]
		return there && known.Unchanged(item)
	}
}

func anyStrings(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

// notAskedSources names the sources a run did not ask, because the network was not allowed.
func notAskedSources(report *pipeline.Report) []string {
	var ids []string
	for _, source := range report.Sources {
		if source.Skipped.Of(core.ReasonNetworkNotAuthorized) > 0 {
			ids = append(ids, source.SourceID)
		}
	}
	return ids
}

// recordsRemoved says whether no index was there before this run, and how many entities,
// relationships and claims of the one there are not in the index the run is about to write.
func recordsRemoved(previous, index *core.Index) (bool, int) {
	if previous == nil {
		return true, 0
	}
	written := map[string]bool{}
	for _, id := range previousIDs(index) {
		written[id] = true
	}
	removed := 0
	for _, id := range previousIDs(previous) {
		if !written[id] {
			removed++
		}
	}
	return false, removed
}

func previousIDs(index *core.Index) []string {
	var ids []string
	for i := range index.Entities {
		ids = append(ids, index.Entities[i].ID)
	}
	for i := range index.Relationships {
		ids = append(ids, index.Relationships[i].ID)
	}
	for i := range index.Claims {
		ids = append(ids, index.Claims[i].ID)
	}
	return ids
}
