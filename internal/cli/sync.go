package cli

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// sync: take in what changed at the remote sources, for a schedule (ADR 0078)
// ---------------------------------------------------------------------------------------------

const (
	syncFile         = atlasDirectory + "/" + storage.SyncFileName
	syncLock         = atlasDirectory + "/" + storage.SyncLockName
	syncStateVersion = 1
	// Records named in the output of a run, at most, of each list.
	maxSyncNamed = 20
)

var syncCommand = command{
	name:    "sync",
	summary: "Take in what changed at the remote sources since the last run, index it and write the explorer; for a schedule",
	usage:   "atlas sync --allow-network [--full] [--summarize --provider command|anthropic|fake [--command <program>]]",
	options: map[string]option{
		"allow-network": {}, "full": {}, "summarize": {}, "provider": {takesValue: true}, "command": {takesValue: true}, "timeout": {takesValue: true},
	},
	run: runSync,
}

// syncSourceState is what is kept of one remote source between runs.
type syncSourceState struct {
	// When it was last read to the end, and last listed whole.
	fetchedAt, listedAt string
	// Where its last listing ended, and what it listed; nil when there is none to go on from.
	listing *core.Listing
	// The documents it lists no more that are kept, inaccessible.
	gone []string
}

// syncState is what `.atlas/atlas-sync.json` holds. The listings count only for the index whose
// hash it names; when it was last read counts always.
type syncState struct {
	index   string
	sources map[string]*syncSourceState
}

func (s *syncState) source(id string) *syncSourceState {
	if s.sources[id] == nil {
		s.sources[id] = &syncSourceState{}
	}
	return s.sources[id]
}

func itemJSON(item core.SourceItem) jsonx.Object {
	out := jsonx.Object{{Key: "path", Value: item.Locator.Path}}
	if item.Unlisted != "" {
		return append(out, jsonx.Member{Key: "unlisted", Value: item.Unlisted})
	}
	out = append(out, jsonx.Member{Key: "revision", Value: item.Revision}, jsonx.Member{Key: "size", Value: item.SizeBytes})
	if item.MediaType != "" {
		out = append(out, jsonx.Member{Key: "mediaType", Value: item.MediaType})
	}
	if item.ContentTag != "" {
		out = append(out, jsonx.Member{Key: "tag", Value: item.ContentTag})
	}
	return out
}

func (s *syncState) text() string {
	ids := make([]string, 0, len(s.sources))
	for id := range s.sources {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	sources := make([]any, 0, len(ids))
	for _, id := range ids {
		kept := s.sources[id]
		entry := jsonx.Object{{Key: "id", Value: id}}
		if kept.fetchedAt != "" {
			entry = append(entry, jsonx.Member{Key: "fetchedAt", Value: kept.fetchedAt})
		}
		if kept.listedAt != "" {
			entry = append(entry, jsonx.Member{Key: "listedAt", Value: kept.listedAt})
		}
		if len(kept.gone) > 0 {
			entry = append(entry, jsonx.Member{Key: "gone", Value: anyStrings(kept.gone)})
		}
		if kept.listing != nil && kept.listing.Mark != "" {
			items := make([]any, len(kept.listing.Items))
			for i, item := range kept.listing.Items {
				items[i] = itemJSON(item)
			}
			entry = append(entry, jsonx.Member{Key: "mark", Value: kept.listing.Mark}, jsonx.Member{Key: "items", Value: items})
		}
		sources = append(sources, entry)
	}
	return jsonx.Stringify(jsonx.Object{
		{Key: "version", Value: syncStateVersion}, {Key: "index", Value: s.index}, {Key: "sources", Value: sources},
	}, 0) + "\n"
}

// loadSyncState reads the sync state of a project. It is a file, so it is read as input: what
// cannot be read is left out, and a source whose listing cannot be read is listed whole.
func loadSyncState(p *project) *syncState {
	state := &syncState{sources: map[string]*syncSourceState{}}
	text, found := storage.LoadSync(p.atlasDirectory)
	if !found {
		return state
	}
	value, err := jsonx.Parse(text)
	object, ok := value.(jsonx.Object)
	if err != nil || !ok {
		return state
	}
	if version, _ := object.Get("version"); version != float64(syncStateVersion) {
		return state
	}
	textOf := func(of jsonx.Object, key string) string {
		found, _ := of.Get(key)
		out, _ := found.(string)
		return out
	}
	state.index = textOf(object, "index")
	listed, _ := object.Get("sources")
	entries, _ := listed.([]any)
	for _, raw := range entries {
		entry, ok := raw.(jsonx.Object)
		id := textOf(entry, "id")
		if !ok || !core.Valid(core.IDSchema, id) {
			continue
		}
		kept := state.source(id)
		kept.fetchedAt, kept.listedAt = textOf(entry, "fetchedAt"), textOf(entry, "listedAt")
		listedGone, _ := entry.Get("gone")
		paths, _ := listedGone.([]any)
		for _, path := range paths {
			if text, ok := path.(string); ok {
				kept.gone = append(kept.gone, text)
			}
		}
		mark := textOf(entry, "mark")
		rawItems, _ := entry.Get("items")
		items, _ := rawItems.([]any)
		if mark == "" || items == nil {
			continue
		}
		listing := &core.Listing{Mark: mark, Items: make([]core.SourceItem, 0, len(items))}
		for _, raw := range items {
			item, ok := raw.(jsonx.Object)
			size, _ := item.Get("size")
			bytes, sized := size.(float64)
			made := core.SourceItem{
				Locator: core.Locator{SourceID: id, Path: textOf(item, "path")}, Revision: textOf(item, "revision"),
				MediaType: textOf(item, "mediaType"), ContentTag: textOf(item, "tag"), Unlisted: textOf(item, "unlisted"), SizeBytes: int64(bytes),
			}
			if !ok || !core.Valid(core.LocatorSchema, made.Locator.JSON()) || (made.Unlisted == "" && (!sized || made.Revision == "")) {
				listing = nil
				break
			}
			listing.Items = append(listing.Items, made)
		}
		kept.listing = listing
	}
	return state
}

func (s *syncState) save(p *project) {
	// A state that cannot be written is listed whole the next time; nothing is lost.
	_ = storage.SaveSync(p.atlasDirectory, s.text())
}

// withoutTagsOfSecrets takes from the listings the tag of every item that is the hash of a text a
// secret may stand in: only one the state next to the index keeps is of a text that was read and
// held none. The others stand at their revision, as in the state (core.SourceItem.KeptTag), so an
// item that did not change is known again. An item whose path holds a secret is not listed (ADR 0189).
func (s *syncState) withoutTagsOfSecrets(remembered []pipeline.Item) {
	kept := map[string]string{}
	for _, item := range remembered {
		kept[item.Locator.SourceID+"\n"+item.Locator.Path] = item.ContentTag
	}
	for _, source := range s.sources {
		if source.listing == nil {
			continue
		}
		items := make([]core.SourceItem, 0, len(source.listing.Items))
		for _, item := range source.listing.Items {
			if pipeline.NameHoldsSecret(item.Locator.Path) {
				continue
			}
			if kept[item.Locator.SourceID+"\n"+item.Locator.Path] != item.ContentTag {
				item.ContentTag = item.KeptTag()
			}
			items = append(items, item)
		}
		source.listing = &core.Listing{Mark: source.listing.Mark, Items: items}
	}
}

// forgetTagsOfSecrets is withoutTagsOfSecrets for the file an earlier sync wrote, after an index
// was built: a version before ADR 0189 kept every tag.
func forgetTagsOfSecrets(p *project, remembered []pipeline.Item) {
	if _, found := storage.LoadSync(p.atlasDirectory); !found {
		return
	}
	state := loadSyncState(p)
	before := state.text()
	if state.withoutTagsOfSecrets(remembered); state.text() != before {
		state.save(p)
	}
}

// recordFetched says of every remote source that it was read to the end now, by a run that was
// allowed the network and succeeded.
func recordFetched(p *project, now string) {
	if len(p.remotes) == 0 {
		return
	}
	state := loadSyncState(p)
	for _, remote := range p.remotes {
		state.source(remote.config.id).fetchedAt = now
	}
	state.save(p)
}

// days is how long ago a time was, in days, from now; false when either cannot be read.
func daysSince(at, now string) (float64, bool) {
	then, err := time.Parse(time.RFC3339, at)
	current, failed := time.Parse(time.RFC3339, now)
	if err != nil || failed != nil {
		return 0, false
	}
	return current.Sub(then).Hours() / 24, true
}

// ---------------------------------------------------------------------------------------------
// The lock
// ---------------------------------------------------------------------------------------------

// alive reports whether the run a lock names may still be running: its process is there. A lock
// that cannot be read is taken for held.
func alive(holder string) bool {
	fields := strings.Fields(holder)
	if len(fields) < 2 || fields[0] != "pid" {
		return true
	}
	pid, err := strconv.Atoi(fields[1])
	if err != nil || pid <= 0 {
		return true
	}
	if pid == os.Getpid() {
		return true
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = process.Signal(syscall.Signal(0))
	return err == nil || err == syscall.EPERM
}

// lockSync takes the lock of a project's sync, or says that another run holds it.
func lockSync(in input) (func(), *core.Failure) {
	release, err := storage.Lock(in.project.atlasDirectory, "pid "+strconv.Itoa(os.Getpid())+" at "+in.io.Now()+"\n", alive)
	if err == storage.ErrLocked {
		return nil, fail("sync_running", "Another atlas sync is running for this project ("+syncLock+" is held). Nothing was done.")
	}
	if err != nil {
		return nil, fail("save_failed", "Could not take "+syncLock+". Nothing was done.")
	}
	return release, nil
}

// ---------------------------------------------------------------------------------------------
// One run
// ---------------------------------------------------------------------------------------------

// syncResult is what one run took in and what it made of it.
type syncResult struct {
	// The documents added, changed and gone, by source, in the order of the configuration.
	documents []syncDocuments
	// The IDs of the records added, changed and removed.
	added, changed, removed []string
	// The claims of a conflict that are new.
	conflicts []*core.Claim
	// The remote sources, how each was listed: "whole" or "changes".
	listed map[string]string
	// What failed, when the run failed: each source with its reason.
	failed []syncFailure
	// The failure, when the run failed.
	failure *core.Failure
}

type syncDocuments struct {
	sourceID             string
	added, changed, gone int
}

type syncFailure struct{ sourceID, reason string }

// itemsRemembered is what the last run remembered of each document, nil when nothing usable was.
func itemsRemembered(p *project, build string) []pipeline.Item {
	_, kept, reason := remembered(p, build)
	if reason != "" {
		return nil
	}
	memory, ok := pipeline.ParseMemory(kept)
	if !ok {
		return nil
	}
	return memory.Items()
}

// rememberedOfDocuments says of each document, by source and path, what it held: its hash, or
// its tag when it was not read, or when it was last written when it holds a secret.
func rememberedOfDocuments(items []pipeline.Item) map[string]string {
	out := map[string]string{}
	for _, item := range items {
		said := item.ContentHash
		if item.Withheld || item.Secret {
			said = "written:" + item.Written
		} else if said == "" {
			said = "tag:" + item.ContentTag
		}
		out[item.Locator.SourceID+"\n"+item.Locator.Path] = said
	}
	return out
}

// syncIndex asks the remote sources for what changed since their marks and indexes it. It is
// what `atlas sync` and `atlas serve --refresh` run; the caller holds the lock.
func syncIndex(in input, full bool) *syncResult {
	p := in.project
	build := in.io.build()
	result := &syncResult{listed: map[string]string{}}
	previous, _, _ := storage.LoadIndex(p.atlasDirectory)
	before := rememberedOfDocuments(itemsRemembered(p, build))
	state := loadSyncState(p)
	hash, hashed := hashOfIndexFile(p)
	now := in.io.Now()
	for _, remote := range p.remotes {
		remote.syncing, remote.keepGone, remote.since = true, !full, nil
		kept := state.sources[remote.config.id]
		result.listed[remote.config.id] = "whole"
		if full || kept == nil || kept.listing == nil || !hashed || state.index != hash {
			continue
		}
		if age, known := daysSince(kept.listedAt, now); known && age < float64(p.config.sync.reconcileDays) {
			remote.since, result.listed[remote.config.id] = kept.listing, "changes"
		}
	}

	run := in
	run.arguments = &parsed{flags: map[string]bool{"allow-network": true, "full": full}, values: map[string]string{}, lists: map[string][]string{}}
	_, failure := indexCommand.run(run)
	if failure != nil {
		result.failure = failure
		if report := p.lastReport; report != nil {
			for _, source := range report.Sources {
				switch {
				case source.Failed != "":
					result.failed = append(result.failed, syncFailure{source.SourceID, source.Failed})
				case len(source.Lost) > 0:
					result.failed = append(result.failed, syncFailure{source.SourceID, source.Lost[0].Reason})
				}
			}
		}
		if len(result.failed) == 0 && failure.Code == sourceNotConfigured {
			for _, remote := range p.remotes {
				if _, problem := remote.prepared(); problem != "" {
					result.failed = append(result.failed, syncFailure{remote.config.id, sourceNotConfigured})
				}
			}
		}
		return result
	}

	// What was listed is kept with the index it was listed for.
	state = loadSyncState(p)
	state.index, _ = hashOfIndexFile(p)
	// What a source lists no more is counted once, when it goes.
	gone, wasGone := map[string]bool{}, map[string]bool{}
	for _, remote := range p.remotes {
		kept := state.source(remote.config.id)
		for _, path := range kept.gone {
			wasGone[remote.config.id+"\n"+path] = true
		}
		kept.fetchedAt, kept.listing, kept.gone = now, remote.listed, remote.gone
		if remote.listed != nil && result.listed[remote.config.id] == "whole" {
			kept.listedAt = now
		}
		for _, path := range remote.gone {
			gone[remote.config.id+"\n"+path] = true
		}
	}
	items := itemsRemembered(p, build)
	state.withoutTagsOfSecrets(items)
	state.save(p)

	after := rememberedOfDocuments(items)
	for _, source := range p.config.sources {
		counted := syncDocuments{sourceID: source.id}
		prefix := source.id + "\n"
		for key, said := range after {
			if !strings.HasPrefix(key, prefix) {
				continue
			}
			known, was := before[key]
			switch {
			case gone[key] && wasGone[key]:
			case gone[key]:
				counted.gone++
			case !was:
				counted.added++
			case known != said:
				counted.changed++
			}
		}
		for key := range before {
			if _, still := after[key]; strings.HasPrefix(key, prefix) && !still {
				counted.gone++
			}
		}
		if counted.added+counted.changed+counted.gone > 0 {
			result.documents = append(result.documents, counted)
		}
	}

	if index, _, _ := storage.LoadIndex(p.atlasDirectory); index != nil {
		result.added, result.changed, result.removed, result.conflicts = recordsBetween(previous, index)
	}
	return result
}

// recordsBetween says what records an index added, changed and removed since another, and which
// claims of a conflict it holds that the other did not.
func recordsBetween(before, after *core.Index) (added, changed, removed []string, conflicts []*core.Claim) {
	was := map[string]string{}
	conflicted := map[string]bool{}
	if before != nil {
		for i := range before.Entities {
			was[before.Entities[i].ID] = jsonx.Stringify(before.Entities[i].JSON(), 0)
		}
		for i := range before.Relationships {
			was[before.Relationships[i].ID] = jsonx.Stringify(before.Relationships[i].JSON(), 0)
		}
		for i := range before.Claims {
			was[before.Claims[i].ID] = jsonx.Stringify(before.Claims[i].JSON(), 0)
			conflicted[before.Claims[i].ID] = before.Claims[i].Status == core.Conflict
		}
	}
	is := map[string]bool{}
	compare := func(id, text string) {
		is[id] = true
		switch known, present := was[id]; {
		case !present:
			added = append(added, id)
		case known != text:
			changed = append(changed, id)
		}
	}
	for i := range after.Entities {
		compare(after.Entities[i].ID, jsonx.Stringify(after.Entities[i].JSON(), 0))
	}
	for i := range after.Relationships {
		compare(after.Relationships[i].ID, jsonx.Stringify(after.Relationships[i].JSON(), 0))
	}
	for i := range after.Claims {
		claim := &after.Claims[i]
		compare(claim.ID, jsonx.Stringify(claim.JSON(), 0))
		if claim.Status == core.Conflict && !conflicted[claim.ID] {
			conflicts = append(conflicts, claim)
		}
	}
	for id := range was {
		if !is[id] {
			removed = append(removed, id)
		}
	}
	sort.Strings(added)
	sort.Strings(changed)
	sort.Strings(removed)
	return added, changed, removed, conflicts
}

// staleExplanations counts the explanations a model wrote whose evidence changed since.
func staleExplanations(p *project) int {
	text, found := storage.LoadExplanations(p.atlasDirectory)
	if !found {
		return 0
	}
	opened, failure := openIndex(p)
	if failure != nil {
		return 0
	}
	count := 0
	for _, explanation := range agent.ParseExplanations(text) {
		if agent.Staleness(explanation, opened.graph) != "" {
			count++
		}
	}
	return count
}

func idsJSON(ids []string) []any {
	return anyStrings(ids[:min(len(ids), maxSyncNamed)])
}

func runSync(in input) (*output, *core.Failure) {
	if !in.arguments.flags["allow-network"] {
		return nil, fail(usage, "atlas sync asks the remote sources what changed: it needs --allow-network")
	}
	// ATLAS_OFFLINE=1 refuses every command given --allow-network before it runs (ADR 0071).
	summarize := in.arguments.flags["summarize"]
	if summarize {
		if _, failure := providerFor(in, ""); failure != nil {
			return nil, failure
		}
	} else if _, named := in.arguments.value("provider"); named {
		return nil, fail(usage, "--provider is for --summarize")
	}
	release, failure := lockSync(in)
	if failure != nil {
		return nil, failure
	}
	defer release()

	full := in.arguments.flags["full"]
	result := syncIndex(in, full)
	data := jsonx.Object{}
	var text []string
	sources := []any{}
	for _, source := range in.project.config.sources {
		if !isRemote(source.adapter) {
			continue
		}
		entry := jsonx.Object{{Key: "id", Value: source.id}, {Key: "adapter", Value: source.adapter}, {Key: "listed", Value: result.listed[source.id]}}
		sources = append(sources, entry)
	}
	data = append(data, jsonx.Member{Key: "sources", Value: sources})

	if result.failure != nil {
		failed := []any{}
		for _, source := range result.failed {
			failed = append(failed, jsonx.Object{{Key: "sourceId", Value: source.sourceID}, {Key: "reason", Value: source.reason}})
		}
		data = append(data, jsonx.Member{Key: "failed", Value: failed},
			jsonx.Member{Key: "error", Value: jsonx.Object{{Key: "code", Value: result.failure.Code}, {Key: "message", Value: result.failure.Message}}})
		for _, source := range result.failed {
			text = append(text, "Failed: "+source.sourceID+" ("+source.reason+")")
		}
		text = append(text, result.failure.Message)
		return &output{data: data, text: text, failed: true}, nil
	}

	documents := []any{}
	added, changed, gone := 0, 0, 0
	for _, counted := range result.documents {
		added, changed, gone = added+counted.added, changed+counted.changed, gone+counted.gone
		documents = append(documents, jsonx.Object{
			{Key: "sourceId", Value: counted.sourceID}, {Key: "added", Value: counted.added}, {Key: "changed", Value: counted.changed}, {Key: "gone", Value: counted.gone},
		})
		text = append(text, "Taken in from "+counted.sourceID+": "+number(counted.added)+" added, "+number(counted.changed)+" changed, "+number(counted.gone)+" gone")
	}
	if len(result.documents) == 0 {
		text = append(text, "Nothing changed at the sources since the last run.")
	}
	data = append(data,
		jsonx.Member{Key: "documents", Value: jsonx.Object{{Key: "added", Value: added}, {Key: "changed", Value: changed}, {Key: "gone", Value: gone}, {Key: "bySource", Value: documents}}},
		jsonx.Member{Key: "records", Value: jsonx.Object{
			{Key: "added", Value: len(result.added)}, {Key: "changed", Value: len(result.changed)}, {Key: "removed", Value: len(result.removed)},
			{Key: "ids", Value: jsonx.Object{{Key: "added", Value: idsJSON(result.added)}, {Key: "changed", Value: idsJSON(result.changed)}, {Key: "removed", Value: idsJSON(result.removed)}}},
		}},
	)
	if len(result.added)+len(result.changed)+len(result.removed) > 0 {
		text = append(text, "Records: "+number(len(result.added))+" added, "+number(len(result.changed))+" changed, "+number(len(result.removed))+" removed")
	}
	conflicts := []any{}
	for _, claim := range result.conflicts[:min(len(result.conflicts), maxSyncNamed)] {
		conflicts = append(conflicts, jsonx.Object{{Key: "id", Value: claim.ID}, {Key: "statement", Value: claim.Statement}})
	}
	data = append(data, jsonx.Member{Key: "conflicts", Value: jsonx.Object{{Key: "new", Value: len(result.conflicts)}, {Key: "claims", Value: conflicts}}})
	if len(result.conflicts) > 0 {
		text = append(text, "New conflicts: "+number(len(result.conflicts)))
		for _, claim := range result.conflicts[:min(len(result.conflicts), maxSyncNamed)] {
			text = append(text, "  "+claim.ID+" "+claim.Statement)
		}
	}

	explained := jsonx.Object{}
	stale := staleExplanations(in.project)
	failedAfter := false
	if summarize && stale > 0 {
		run := in
		run.arguments = &parsed{flags: map[string]bool{"allow-network": true, "stale": true}, values: map[string]string{}, lists: map[string][]string{}}
		for _, name := range []string{"provider", "command", "timeout"} {
			if value, given := in.arguments.value(name); given {
				run.arguments.values[name] = value
			}
		}
		if _, failure := runSummarize(run); failure != nil {
			failedAfter = true
			explained = append(explained, jsonx.Member{Key: "error", Value: jsonx.Object{{Key: "code", Value: failure.Code}, {Key: "message", Value: failure.Message}}})
			text = append(text, "Explanations could not be written again: "+failure.Message)
		} else {
			left := staleExplanations(in.project)
			explained = append(explained, jsonx.Member{Key: "written", Value: stale - left})
			text = append(text, "Explanations written again: "+number(stale-left))
			stale = left
		}
	}
	explained = append(jsonx.Object{{Key: "stale", Value: stale}}, explained...)
	data = append(data, jsonx.Member{Key: "explanations", Value: explained})
	if stale > 0 && !summarize {
		text = append(text, "Explanations whose evidence changed: "+number(stale)+`. Run "atlas sync --allow-network --summarize --provider <provider>" to write them again.`)
	}

	written, failure := writeExplorer(in, explorerTarget{file: resolve(in.project.atlasDirectory, "explorer.html"), shown: explorerFile, localLinks: true})
	if failure != nil {
		failedAfter = true
		data = append(data, jsonx.Member{Key: "explorer", Value: jsonx.Object{{Key: "error", Value: jsonx.Object{{Key: "code", Value: failure.Code}, {Key: "message", Value: failure.Message}}}}})
		text = append(text, "The explorer could not be written: "+failure.Message)
	} else {
		data = append(data, jsonx.Member{Key: "explorer", Value: jsonx.Object{{Key: "file", Value: explorerFile}}})
		_ = written
		text = append(text, "Wrote "+explorerFile)
	}
	return &output{data: append(data, jsonx.Member{Key: "failed", Value: []any{}}), text: text, failed: failedAfter}, nil
}

// ---------------------------------------------------------------------------------------------
// How fresh a remote source is (ADR 0078)
// ---------------------------------------------------------------------------------------------

// remoteFreshness is when a remote source was last read to the end, and whether that is longer
// ago than the configuration allows.
type remoteFreshness struct {
	fetchedAt string
	stale     bool
	// For doctor: ok or warning, and what it says.
	check, line string
}

func freshnessOfRemote(p *project, id, now string) remoteFreshness {
	kept := loadSyncState(p).sources[id]
	days := p.config.sync.staleDays
	if kept == nil || kept.fetchedAt == "" {
		return remoteFreshness{stale: true, check: "warning", line: id + ` has not been read to the end yet. Run "atlas sync --allow-network".`}
	}
	if age, known := daysSince(kept.fetchedAt, now); known && age >= float64(days) {
		return remoteFreshness{fetchedAt: kept.fetchedAt, stale: true, check: "warning",
			line: id + " was last read at " + kept.fetchedAt + ", more than " + countOf(days, "day", "days") + ` ago. Run "atlas sync --allow-network".`}
	}
	return remoteFreshness{fetchedAt: kept.fetchedAt, check: "ok", line: id + " was last read at " + kept.fetchedAt + "."}
}

// remoteFreshnessJSON is how fresh each remote source is, for status and the explorer; nil when
// the project has none.
func remoteFreshnessJSON(p *project, now string) (jsonx.Object, []string) {
	var sources []any
	var text []string
	for _, source := range p.config.sources {
		if !isRemote(source.adapter) {
			continue
		}
		fresh := freshnessOfRemote(p, source.id, now)
		entry := jsonx.Object{{Key: "id", Value: source.id}}
		if fresh.fetchedAt != "" {
			entry = append(entry, jsonx.Member{Key: "fetchedAt", Value: fresh.fetchedAt})
		}
		sources = append(sources, append(entry, jsonx.Member{Key: "stale", Value: fresh.stale}))
		text = append(text, fresh.line)
	}
	if sources == nil {
		return nil, nil
	}
	return jsonx.Object{{Key: "staleDays", Value: p.config.sync.staleDays}, {Key: "sources", Value: sources}}, text
}
