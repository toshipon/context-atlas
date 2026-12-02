package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"sync"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/serve"
	"github.com/toshipon/context-atlas/internal/storage"
)

// ---------------------------------------------------------------------------------------------
// What `atlas serve` does to stay up to date (ADR 0073)
// ---------------------------------------------------------------------------------------------

const (
	defaultWatch = 2 * time.Second
	leastWatch   = 10 * time.Millisecond
	leastRefresh = time.Minute
)

// durationOption is a duration given with an option, from the least it may be; 0 is accepted as
// "never" when zero is.
func durationOption(in input, name string, fallback, least time.Duration, zero bool) (time.Duration, *core.Failure) {
	given, named := in.arguments.value(name)
	if !named {
		return fallback, nil
	}
	duration, err := time.ParseDuration(given)
	if err != nil || duration < 0 || (duration == 0 && !zero) || (duration > 0 && duration < least) {
		return 0, fail(usage, "--"+name+" must be a duration such as 30s, 5m or 1h, of "+least.String()+" at the least")
	}
	return duration, nil
}

// served is what the server serves now: the page, its data document and the asker of its
// questions, all of the same index. A run of the watcher replaces them together.
type served struct {
	mu    sync.Mutex
	page  string
	data  string
	asker *asker
}

func (s *served) now() (string, string, *asker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.page, s.data, s.asker
}

func (s *served) set(built *builtExplorer, answers *asker) {
	data := jsonx.Stringify(built.document, 0)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.page, s.data, s.asker = built.page, data, answers
}

// watcher looks at the local sources of a project and brings what the server serves up to date
// when a document changed; every so often, with the network allowed, it asks the remote ones
// too.
type watcher struct {
	in      input
	target  explorerTarget
	serving *served
	events  *serve.Events
	// How often the local sources are looked at, and the remote ones asked; 0 for never.
	every, refresh time.Duration
	// Which index file the page was built from (storage.IndexStamp): one written since, by
	// `atlas index` run by hand, is read again.
	stamp string
}

// status is a state of the server as the page hears it.
func (w *watcher) status(state string, more ...jsonx.Member) jsonx.Object {
	return append(jsonx.Object{{Key: "type", Value: "status"}, {Key: "state", Value: state}, {Key: "at", Value: w.in.io.Now()}}, more...)
}

// fingerprint is what listing the local sources gives, hashed: the path, the size, the tag and the
// revision of every document, and the places that could not be listed. Nothing is read. A
// source that cannot be listed counts as what it said.
func fingerprint(p *project) string {
	hash := sha256.New()
	for _, source := range p.sources {
		if source.Adapter.Capabilities().Network {
			continue
		}
		hash.Write([]byte(source.Record.ID + "\x00"))
		err := source.Adapter.Discover(context.Background(), func(item core.SourceItem) bool {
			hash.Write([]byte(item.Locator.Path + "\x00" + strconv.FormatInt(item.SizeBytes, 10) + "\x00" + item.ContentTag + "\x00" + item.Revision + "\x00" + item.Unlisted + "\x01"))
			return true
		})
		if err != nil {
			hash.Write([]byte("error\x00" + core.ReasonOf(err) + "\x01"))
		}
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// opened is the project as it is configured now, with sources that have read nothing yet: a
// source may read some of its state once for its life (the HEAD of a working tree).
func (w *watcher) opened() (input, *core.Failure) {
	p, failure := openProject(w.in.directory, w.in.io)
	if failure != nil {
		return input{}, failure
	}
	run := w.in
	run.project = p
	return run, nil
}

// run looks until stop or ended is closed.
func (w *watcher) run(stop, ended <-chan struct{}) {
	tick := w.every
	if tick == 0 {
		tick = w.refresh
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	last, pending := "", ""
	if w.every > 0 {
		if run, failure := w.opened(); failure == nil {
			last = fingerprint(run.project)
		}
	}
	refreshed := time.Now()
	for {
		select {
		case <-stop:
			return
		case <-ended:
			return
		case <-ticker.C:
		}
		if w.refresh > 0 && time.Since(refreshed) >= w.refresh {
			refreshed = time.Now()
			w.update(true)
			continue
		}
		if w.every == 0 {
			continue
		}
		run, failure := w.opened()
		if failure != nil {
			w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: failure.Code}))
			continue
		}
		if storage.IndexStamp(run.project.atlasDirectory) != w.stamp {
			w.reload(run)
		}
		// What changed is taken when it stayed the same for one more look: a save of many files
		// is taken whole.
		now := fingerprint(run.project)
		switch {
		case now == last:
			pending = ""
		case now != pending:
			pending = now
		default:
			pending, last = "", now
			w.update(false)
		}
	}
}

// update indexes again and builds the page again, and tells the pages. Without the network, it
// does so only when a document changed, as `atlas status --changes` tells it; a change that
// cannot be told is taken for one.
func (w *watcher) update(network bool) {
	run, failure := w.opened()
	if failure != nil {
		w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: failure.Code}))
		return
	}
	run.arguments = &parsed{flags: map[string]bool{"allow-network": network}, values: map[string]string{}, lists: map[string][]string{}}
	var more []jsonx.Member
	if !network {
		if opened, failure := openIndex(run.project); failure == nil {
			if changes, _, failure := changesSince(run, opened, false); failure == nil {
				documents, _ := changes.Get("documents")
				counts, _ := documents.(jsonx.Object)
				changed, _ := counts.Get("changed")
				added, _ := counts.Get("added")
				removed, _ := counts.Get("removed")
				if changed.(int)+added.(int)+removed.(int) == 0 {
					return
				}
				more = append(more, jsonx.Member{Key: "changes", Value: counts})
			}
		}
		if run, failure = w.opened(); failure != nil {
			return
		}
		run.arguments = &parsed{flags: map[string]bool{}, values: map[string]string{}, lists: map[string][]string{}}
	}
	if network {
		more = append(more, jsonx.Member{Key: "remote", Value: true})
	}
	w.events.Status(w.status("indexing", more...))
	if network {
		// The remote sources are asked as `atlas sync` asks them, under its lock, so that a
		// scheduled run and the server do not run at once (ADR 0078).
		release, failure := lockSync(run)
		if failure != nil {
			w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: failure.Code}))
			return
		}
		result := syncIndex(run, false)
		release()
		if result.failure != nil {
			w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: result.failure.Code}))
			return
		}
	} else if _, failure := indexCommand.run(run); failure != nil {
		w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: failure.Code}))
		return
	}
	// The page is built from the project as it is after the run.
	if run, failure = w.opened(); failure != nil {
		w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: failure.Code}))
		return
	}
	w.reload(run)
}

// reload builds the page again from the index as it is on disk, and tells the pages.
func (w *watcher) reload(run input) {
	w.stamp = storage.IndexStamp(run.project.atlasDirectory)
	run.arguments = w.in.arguments
	built, failure := buildExplorer(run, w.target)
	if failure != nil {
		w.events.Status(w.status("failed", jsonx.Member{Key: "code", Value: failure.Code}))
		return
	}
	_, _, before := w.serving.now()
	// A project served without questions stays so (ADR 0083).
	var answers *asker
	if before != nil {
		kept := *before
		if opened, failure := openIndex(run.project); failure == nil {
			kept.project, kept.opened = run.project, opened
		}
		answers = &kept
	}
	w.serving.set(built, answers)
	generatedAt, _ := built.document.Get("generatedAt")
	w.events.Send(jsonx.Object{{Key: "type", Value: "updated"}, {Key: "generatedAt", Value: generatedAt}})
	w.events.Status(w.status("watching"))
}
