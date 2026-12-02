package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/serve"
)

// The documents a run of sync took in, as a list of `source added changed gone`.
func takenIn(t *testing.T, data jsonx.Object) []string {
	t.Helper()
	documents, _ := data.Get("documents")
	bySource, _ := documents.(jsonx.Object).Get("bySource")
	out := []string{}
	for _, entry := range bySource.([]any) {
		counted := entry.(jsonx.Object)
		id, _ := counted.Get("sourceId")
		line := id.(string)
		for _, key := range []string{"added", "changed", "gone"} {
			value, _ := counted.Get(key)
			line += " " + strconv.Itoa(int(value.(float64)))
		}
		out = append(out, line)
	}
	return out
}

func listedAs(t *testing.T, data jsonx.Object) []string {
	t.Helper()
	sources, _ := data.Get("sources")
	out := []string{}
	for _, entry := range sources.([]any) {
		id, _ := entry.(jsonx.Object).Get("id")
		listed, _ := entry.(jsonx.Object).Get("listed")
		out = append(out, id.(string)+" "+listed.(string))
	}
	return out
}

// downloads are the requests of the drive that asked for what a file holds.
func downloads(requests []string) []string {
	out := []string{}
	for _, request := range requests {
		if strings.Contains(request, "alt=media") || strings.Contains(request, "/export") {
			path, _, _ := strings.Cut(request, "?")
			out = append(out, strings.TrimPrefix(path, "GET /drive/v3/files/"))
		}
	}
	return out
}

func TestSyncTakesInWhatChangedAndNothingWhenNothingDid(t *testing.T) {
	p := newLibraryProject(t)
	code, first := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatalf("exit %d: %v", code, first)
	}
	same(t, "the first run lists everything", listedAs(t, first), []string{"src:wiki whole", "src:drive whole"})
	if len(takenIn(t, first)) != 3 {
		t.Errorf("taken in: %v", takenIn(t, first))
	}
	if _, err := os.Stat(filepath.Join(p.directory, ".atlas", "explorer.html")); err != nil {
		t.Error("the explorer was not written")
	}
	p.holdsNothingOfTheCaller("the sync state", p.read(".atlas/atlas-sync.json"))

	// Nothing changed: the drive is asked for its folder and its changes, the wiki for its space,
	// its pages and a search, and nothing is read.
	wiki, drive := len(p.wiki.Requests()), len(p.drive.Requests())
	code, second := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatalf("exit %d: %v", code, second)
	}
	same(t, "the second run asks for what changed", listedAs(t, second), []string{"src:wiki changes", "src:drive changes"})
	same(t, "nothing is taken in", takenIn(t, second), []string{})
	same(t, "requests of the drive", len(p.drive.Requests())-drive, 2)
	same(t, "requests of the wiki", len(p.wiki.Requests())-wiki, 3)
	records, _ := second.Get("records")
	for _, key := range []string{"added", "changed", "removed"} {
		if value, _ := records.(jsonx.Object).Get(key); value != float64(0) {
			t.Errorf("records %s: %v", key, value)
		}
	}

	// One file changed: it alone is read.
	for i := range p.drive.Files {
		if p.drive.Files[i].ID == "sht-retention1" {
			p.drive.Files[i].Content, p.drive.Files[i].Version, p.drive.Files[i].Modified = "system,days\norders,35\nbilling,14\n", 41, "2026-03-01T10:00:00.000Z"
		}
	}
	p.drive.Changed("sht-retention1")
	drive = len(p.drive.Requests())
	code, third := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatalf("exit %d: %v", code, third)
	}
	same(t, "the one file is taken in", takenIn(t, third), []string{"src:drive 0 1 0"})
	same(t, "and read", downloads(p.drive.Requests()[drive:]), []string{"sht-retention1/export"})

	// What a run of sync wrote is what a full rebuild writes.
	p.equalsFull()
}

func TestADocumentASourceNoLongerListsIsKeptUntilAFullSync(t *testing.T) {
	p := newLibraryProject(t)
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	for i := range p.drive.Files {
		if p.drive.Files[i].ID == "doc-adr-000008" {
			p.drive.Files[i].Hidden = true
		}
	}
	p.drive.Changed("doc-adr-000008")
	code, data := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatal(data)
	}
	same(t, "taken in", takenIn(t, data), []string{"src:drive 0 0 1"})
	index := p.read(".atlas/atlas-index.json")
	if !strings.Contains(index, `"decision:src-drive/doc-adr-000008"`) && !strings.Contains(index, "doc-adr-000008") {
		t.Fatal("what was made of the document is gone")
	}
	evidence := evidenceOf(t, index, "files/doc-adr-000008.md")
	if len(evidence) == 0 {
		t.Fatal("no evidence of the document")
	}
	for _, availability := range evidence {
		if availability != "inaccessible" {
			t.Errorf("evidence: %s", availability)
		}
	}

	// Again: it stays as it was.
	if code, data := p.json("sync", "--allow-network"); code != 0 || len(takenIn(t, data)) != 0 {
		t.Fatalf("exit %d: %v", code, takenIn(t, data))
	}
	if len(evidenceOf(t, p.read(".atlas/atlas-index.json"), "files/doc-adr-000008.md")) == 0 {
		t.Error("the document was lost on the next run")
	}

	// A full sync lists without it.
	code, data = p.json("sync", "--allow-network", "--full")
	if code != 0 {
		t.Fatal(data)
	}
	same(t, "listed whole", listedAs(t, data), []string{"src:wiki whole", "src:drive whole"})
	if len(evidenceOf(t, p.read(".atlas/atlas-index.json"), "files/doc-adr-000008.md")) != 0 {
		t.Error("a full sync still holds the document")
	}
}

// evidenceOf is the availability of each evidence record of a document in an index.
func evidenceOf(t *testing.T, index, path string) []string {
	t.Helper()
	value, err := jsonx.Parse(index)
	if err != nil {
		t.Fatal(err)
	}
	records, _ := value.(jsonx.Object).Get("evidence")
	var out []string
	for _, entry := range records.([]any) {
		record := entry.(jsonx.Object)
		locator, _ := record.Get("locator")
		at, _ := locator.(jsonx.Object).Get("path")
		if at == path {
			availability, _ := record.Get("availability")
			out = append(out, availability.(string))
		}
	}
	return out
}

func TestSyncIsRefusedWithoutTheNetworkAndWhileAnotherRuns(t *testing.T) {
	p := newLibraryProject(t)
	if code, _, stderr := p.atlas("sync"); code != exitUsage || !strings.Contains(stderr, "--allow-network") {
		t.Errorf("without --allow-network: %d %q", code, stderr)
	}
	p.env["ATLAS_OFFLINE"] = "1"
	if code, data := p.json("sync", "--allow-network"); code != exitFailed || !strings.Contains(jsonx.Stringify(data, 0), `"offline"`) {
		t.Errorf("offline: %d %v", code, data)
	}
	delete(p.env, "ATLAS_OFFLINE")
	if p.requests() != 0 {
		t.Fatalf("asked %d requests", p.requests())
	}

	// A lock held by a process that runs, this one.
	p.write(".atlas/sync.lock", "pid "+strconv.Itoa(os.Getpid())+" at 2026-11-29T00:00:00Z\n")
	if code, data := p.json("sync", "--allow-network"); code != exitFailed || !strings.Contains(jsonx.Stringify(data, 0), `"sync_running"`) {
		t.Errorf("held: %d %v", code, data)
	}
	if p.requests() != 0 {
		t.Fatalf("asked %d requests", p.requests())
	}
	// A lock of a process that is gone is taken over, and given back.
	p.write(".atlas/sync.lock", "pid 999999 at 2026-11-29T00:00:00Z\n")
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Errorf("a lock left behind: %d %v", code, data)
	}
	if _, err := os.Stat(filepath.Join(p.directory, ".atlas", "sync.lock")); err == nil {
		t.Error("the lock was not given back")
	}
}

func TestASourceThatFailsLeavesTheIndexAsItWas(t *testing.T) {
	p := newLibraryProject(t)
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	index, state := p.read(".atlas/atlas-index.json"), p.read(".atlas/atlas-sync.json")
	p.env["ATLAS_GDRIVE_TOKEN"] = "another-made-up-token"
	code, data := p.json("sync", "--allow-network")
	if code != exitFailed {
		t.Fatalf("exit %d", code)
	}
	failed, _ := data.Get("failed")
	same(t, "failed", jsonx.Stringify(failed, 0), `[{"sourceId":"src:drive","reason":"credential_refused"}]`)
	if p.read(".atlas/atlas-index.json") != index || p.read(".atlas/atlas-sync.json") != state {
		t.Error("the index or the sync state changed")
	}
}

// The server asks the remote sources as `atlas sync` does (ADR 0078): from their marks, under
// the lock of sync.
func TestTheServerAsksTheRemoteSourcesAsSyncDoes(t *testing.T) {
	p := newLibraryProject(t)
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	var stdout, stderr strings.Builder
	io := p.io(&stdout, &stderr)
	opened, failure := openProject(p.directory, io)
	if failure != nil {
		t.Fatal(failure)
	}
	in := input{directory: p.directory, io: io, arguments: &parsed{flags: map[string]bool{}, values: map[string]string{}, lists: map[string][]string{}}, project: opened}
	events := serve.NewEvents(jsonx.Object{{Key: "type", Value: "status"}, {Key: "state", Value: "watching"}})
	w := &watcher{in: in, target: explorerTarget{shown: explorerFile}, serving: &served{asker: &asker{}}, events: events, refresh: time.Minute}

	drive, wiki := len(p.drive.Requests()), len(p.wiki.Requests())
	w.update(true)
	same(t, "requests of the drive", len(p.drive.Requests())-drive, 2)
	same(t, "requests of the wiki", len(p.wiki.Requests())-wiki, 3)
	if _, _, answers := w.serving.now(); answers == nil || answers.opened == nil {
		t.Error("the server serves no index after the run")
	}

	// While a run of sync holds the lock, the server asks nothing.
	p.write(".atlas/sync.lock", "pid "+strconv.Itoa(os.Getpid())+" at 2026-11-29T00:00:00Z\n")
	drive = len(p.drive.Requests())
	w.update(true)
	same(t, "requests while sync runs", len(p.drive.Requests())-drive, 0)
}

// When each remote source was last read to the end is said by status and doctor, and that it is
// out of date after the days the configuration allows (ADR 0078).
func TestStatusAndDoctorSayWhenARemoteSourceWasLastRead(t *testing.T) {
	p := newLibraryProject(t)
	if code, _, _ := p.atlas("index"); code != 0 {
		t.Fatal("index")
	}
	_, doctor, _ := p.atlas("doctor")
	if !strings.Contains(doctor, `src:drive has not been read to the end yet. Run "atlas sync --allow-network".`) {
		t.Errorf("doctor: %s", doctor)
	}
	p.now = "2026-11-01T00:00:00Z"
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	p.now = "2026-11-03T00:00:00Z"
	_, status := p.json("status")
	fetched, _ := status.Get("fetched")
	same(t, "fetched", jsonx.Stringify(fetched, 0),
		`{"staleDays":7,"sources":[{"id":"src:wiki","fetchedAt":"2026-11-01T00:00:00Z","stale":false},{"id":"src:drive","fetchedAt":"2026-11-01T00:00:00Z","stale":false}]}`)
	p.now = "2026-11-09T00:00:00Z"
	_, text, _ := p.atlas("status")
	if !strings.Contains(text, `src:drive was last read at 2026-11-01T00:00:00Z, more than 7 days ago. Run "atlas sync --allow-network".`) {
		t.Errorf("status: %s", text)
	}
	_, japanese, _ := p.atlas("status", "--lang", "ja")
	if !strings.Contains(japanese, "src:drive を最後に読んだのは 2026-11-01T00:00:00Z で、7 日より前です。") {
		t.Errorf("status in Japanese: %s", japanese)
	}
	p.write(".atlas/config.json", strings.Replace(libraryConfig, `"version":1,`, `"version":1,"sync":{"staleDays":30},`, 1))
	_, status = p.json("status")
	fetched, _ = status.Get("fetched")
	if !strings.Contains(jsonx.Stringify(fetched, 0), `"staleDays":30`) || strings.Contains(jsonx.Stringify(fetched, 0), `"stale":true`) {
		t.Errorf("fetched: %s", jsonx.Stringify(fetched, 0))
	}
}

// The page sync writes says when each remote source was last read, and which are out of date.
func TestThePageSaysWhenEachRemoteSourceWasLastRead(t *testing.T) {
	p := newLibraryProject(t)
	p.now = "2026-11-01T00:00:00Z"
	if code, data := p.json("sync", "--allow-network"); code != 0 {
		t.Fatal(data)
	}
	_, data := p.embedded(".atlas/explorer.html")
	freshness, _ := data.Get("freshness")
	sources, _ := freshness.(jsonx.Object).Get("sources")
	var remote []string
	for _, entry := range sources.([]any) {
		source := entry.(jsonx.Object)
		if isRemote, _ := source.Get("remote"); isRemote == true {
			fetched, _ := source.Get("fetchedAt")
			_, stale := source.Get("stale")
			remote = append(remote, fetched.(string)+" "+strconv.FormatBool(stale))
		}
	}
	same(t, "remote sources", remote, []string{"2026-11-01T00:00:00Z false", "2026-11-01T00:00:00Z false"})
	if days, _ := freshness.(jsonx.Object).Get("staleDays"); days != float64(7) {
		t.Errorf("staleDays %v", days)
	}
}
