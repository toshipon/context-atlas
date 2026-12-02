package sourcegdrive

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/workitem"
)

const (
	sourceID = "src:drive"
	token    = "synthetic-token-not-a-real-one"
	root     = "fld-root-0001"
)

const adr = "# ADR 7: Keep 35 days of backups\r\n\r\nStatus: accepted\r\n\r\n## Context\r\n\r\nA review found 7 days.\r\n\r\n" +
	"## Decision\r\n\r\nKeep 35 days. ![][image1]\r\n\r\n[image1]: <data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk>\r\n"

// A made-up drive: a folder with a folder in it, files of every kind that is read and of some
// that are not, and a folder elsewhere that is not to be read.
func drive() *fakeapi.Drive {
	return &fakeapi.Drive{
		Token: token,
		Files: []fakeapi.DriveFile{
			{ID: root, Name: "Platform docs", MimeType: fakeapi.DriveFolder, Modified: "2026-01-05T09:00:00.000Z", Version: 1},
			{ID: "fld-decisions1", Name: "Decisions", MimeType: fakeapi.DriveFolder, Parent: root, Modified: "2026-01-06T09:00:00.000Z", Version: 2},
			{ID: "doc-adr-000007", Name: "ADR 7: Keep 35 days of backups", MimeType: fakeapi.DriveDocument, Parent: "fld-decisions1", Modified: "2026-02-03T10:00:00.000Z", Version: 12, Content: adr},
			{ID: "mdf-runbook001", Name: "runbook.md", MimeType: "text/markdown", Parent: "fld-decisions1", Modified: "2026-02-04T10:00:00.000Z", Version: 3, Content: "# Restore\n\n1. Stop writes.\n2. Restore."},
			{ID: "sht-retention1", Name: "Retention by system", MimeType: fakeapi.DriveSpreadsheet, Parent: root, Modified: "2026-02-05T10:00:00.000Z", Version: 40, Content: "system,days\r\norders,35\r\nbilling,14\r\n"},
			{ID: "sld-review0001", Name: "Quarterly review", MimeType: fakeapi.DrivePresentation, Parent: root, Modified: "2026-02-06T10:00:00.000Z", Version: 7, Content: "\ufeffBackups\r\nRestore was tested in March.\r\n"},
			{ID: "txt-notes00001", Name: "notes.txt", MimeType: "text/plain", Parent: root, Modified: "2026-02-07T10:00:00.000Z", Version: 2, Content: "Ask about ORD-42.\n"},
			{ID: "pdf-report0001", Name: "report.pdf", MimeType: "application/pdf", Parent: root, Modified: "2026-02-08T10:00:00.000Z", Version: 1, Content: "%PDF-1.7 not read"},
			{ID: "sct-shortcut01", Name: "A way out", MimeType: fakeapi.DriveShortcut, Parent: root, Modified: "2026-02-09T10:00:00.000Z", Version: 1, ShortcutTo: "doc-outside001"},
			{ID: "doc-locked0001", Name: "Locked", MimeType: fakeapi.DriveDocument, Parent: root, Modified: "2026-02-10T10:00:00.000Z", Version: 1, Content: "Not for download.\n", CannotDownload: true},
			{ID: "doc-trashed001", Name: "Thrown away", MimeType: fakeapi.DriveDocument, Parent: root, Modified: "2026-02-11T10:00:00.000Z", Version: 1, Content: "Gone.\n", Trashed: true},
			{ID: "fld-elsewhere1", Name: "Elsewhere", MimeType: fakeapi.DriveFolder, Modified: "2026-01-05T09:00:00.000Z", Version: 1},
			{ID: "doc-outside001", Name: "Outside", MimeType: fakeapi.DriveDocument, Parent: "fld-elsewhere1", Modified: "2026-02-12T10:00:00.000Z", Version: 1, Content: "Not of this source.\n"},
		},
	}
}

type setup struct {
	api     *fakeapi.Drive
	adapter *Adapter
}

func start(t *testing.T, api *fakeapi.Drive, remembered []Remembered, change func(*sourcehttp.Options)) setup {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	options := sourcehttp.Options{
		BaseURL:   server.URL,
		Authorize: func() (http.Header, error) { return http.Header{"Authorization": {"Bearer " + token}}, nil },
		Sleep:     func(context.Context, time.Duration) error { return nil },
		Throttled: Throttled,
	}
	if change != nil {
		change(&options)
	}
	client, err := sourcehttp.New(options)
	if err != nil {
		t.Fatal(err)
	}
	var kept func() []Remembered
	if remembered != nil {
		kept = func() []Remembered { return remembered }
	}
	adapter, err := New(Options{SourceID: sourceID, Folder: root, Client: client, PageSize: 3, Remembered: kept})
	if err != nil {
		t.Fatal(err)
	}
	return setup{api, adapter}
}

func list(t *testing.T, adapter *Adapter) ([]core.SourceItem, error) {
	t.Helper()
	var items []core.SourceItem
	err := adapter.Discover(context.Background(), func(item core.SourceItem) bool {
		items = append(items, item)
		return true
	})
	return items, err
}

func pathsOf(items []core.SourceItem) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Locator.Path)
	}
	return out
}

func fetch(adapter *Adapter, path string) core.SourceFetchResult {
	result, err := adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: path}, 1<<20)
	if err != nil {
		return core.SourceFetchResult{Reason: "error: " + err.Error()}
	}
	return result
}

func read(t *testing.T, adapter *Adapter, path string) string {
	t.Helper()
	result := fetch(adapter, path)
	if !result.OK {
		t.Fatalf("%s: %+v", path, result)
	}
	return result.Text
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", name, got, want)
	}
}

func contains(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

func text(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// The folder, then what is in it in the order of the IDs, a folder followed by what is in it.
var everyPath = []string{
	"folders/fld-root-0001.txt",
	"files/doc-locked0001.md", "files/doc-locked0001/unread-content.txt",
	"folders/fld-decisions1.txt",
	"files/doc-adr-000007.md",
	"files/mdf-runbook001.md",
	"files/pdf-report0001.txt", "files/pdf-report0001/unread-content.txt",
	"files/sct-shortcut01.txt", "files/sct-shortcut01/unread-content.txt",
	"files/sht-retention1.csv",
	"files/sld-review0001.txt",
	"files/txt-notes00001.txt",
}

func TestDiscoverListsTheFolderAndWhatIsInIt(t *testing.T) {
	made := start(t, drive(), nil, nil)
	if problems := core.CheckSourceAdapter(made.adapter); len(problems) != 0 || !made.adapter.Capabilities().Network || made.adapter.AdapterID() != "gdrive" {
		t.Fatalf("the adapter: %v", problems)
	}
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the documents, in their order", pathsOf(items), everyPath)
	byPath := map[string]core.SourceItem{}
	for _, item := range items {
		byPath[item.Locator.Path] = item
		if item.Locator.SourceID != sourceID || item.SizeBytes != int64(len(read(t, made.adapter, item.Locator.Path))) {
			t.Errorf("%s: %+v", item.Locator.Path, item)
		}
		// What says a document is what it was is given for every one: for a file, what the
		// drive says of it; for a folder or a gap, the hash of its text (ADR 0078).
		isFile := strings.HasPrefix(item.Locator.Path, "files/") && !strings.Contains(item.Locator.Path, "/unread-")
		if item.ContentTag == "" || (!isFile && item.ContentTag != core.ContentHashOf(read(t, made.adapter, item.Locator.Path))) {
			t.Errorf("%s: tag %q", item.Locator.Path, item.ContentTag)
		}
	}
	same(t, "the media type of a folder", byPath["folders/fld-root-0001.txt"].MediaType, workitem.CollectionMediaType)
	same(t, "the media type of a file", byPath["files/doc-adr-000007.md"].MediaType, workitem.DocumentMediaType)
	same(t, "the media type of a gap", byPath["files/pdf-report0001/unread-content.txt"].MediaType, workitem.GapMediaType)
	// When a file was last changed is its revision.
	same(t, "the revision of a file", byPath["files/doc-adr-000007.md"].Revision, "2026-02-03T10:00:00.000Z")

	same(t, "the folder", read(t, made.adapter, "folders/fld-root-0001.txt"), text("Key: fld-root-0001", "Kind: collection", "Title: Platform docs", "Type: folder"))
	same(t, "a folder in it", read(t, made.adapter, "folders/fld-decisions1.txt"), text(
		"Key: fld-decisions1", "Kind: collection", "In: fld-root-0001", "Container: Platform docs", "Title: Decisions", "Type: folder"))
	// A document is exported as Markdown; pictures in it are not text and are left out.
	same(t, "a document", read(t, made.adapter, "files/doc-adr-000007.md"), text(
		"Key: doc-adr-000007",
		"Kind: document",
		"In: fld-decisions1",
		"Container: Decisions",
		"Title: ADR 7: Keep 35 days of backups",
		"Type: application/vnd.google-apps.document",
		"",
		"# ADR 7: Keep 35 days of backups",
		"",
		"Status: accepted",
		"",
		"## Context",
		"",
		"A review found 7 days.",
		"",
		"## Decision",
		"",
		"Keep 35 days. ![][image1]",
	))
	same(t, "a sheet", read(t, made.adapter, "files/sht-retention1.csv"), text(
		"Key: sht-retention1", "Kind: document", "In: fld-root-0001", "Container: Platform docs", "Title: Retention by system",
		"Type: application/vnd.google-apps.spreadsheet", "", "system,days", "orders,35", "billing,14"))
	same(t, "slides", read(t, made.adapter, "files/sld-review0001.txt"), text(
		"Key: sld-review0001", "Kind: document", "In: fld-root-0001", "Container: Platform docs", "Title: Quarterly review",
		"Type: application/vnd.google-apps.presentation", "", "Backups", "Restore was tested in March."))
	same(t, "a file of Markdown", read(t, made.adapter, "files/mdf-runbook001.md"), text(
		"Key: mdf-runbook001", "Kind: document", "In: fld-decisions1", "Container: Decisions", "Title: runbook.md", "Type: text/markdown",
		"", "# Restore", "", "1. Stop writes.", "2. Restore."))
	// What is not text that is read is listed, and says that it was not read.
	same(t, "a file that is not text", read(t, made.adapter, "files/pdf-report0001.txt"), text(
		"Key: pdf-report0001", "Kind: document", "In: fld-root-0001", "Container: Platform docs", "Title: report.pdf", "Type: application/pdf"))
	same(t, "that it was not read", read(t, made.adapter, "files/pdf-report0001/unread-content.txt"), text(
		"Key: pdf-report0001/unread/content", "Kind: gap", "On: pdf-report0001", "Part: content", "Reason: unsupported"))
	gap, _ := workitem.Parse(read(t, made.adapter, "files/doc-locked0001/unread-content.txt"))
	same(t, "a file that may not be downloaded", gap.Reason, core.ReasonPermissionDenied)
	gap, _ = workitem.Parse(read(t, made.adapter, "files/sct-shortcut01/unread-content.txt"))
	same(t, "a shortcut is not followed", gap.Reason, workitem.ReasonUnsupported)

	for _, path := range everyPath {
		content := read(t, made.adapter, path)
		for _, banned := range []string{"Someone", "someone@", "elsewhere.example.invalid", "Not of this source", "Gone.", "Not for download", "%PDF", "base64", "doc-outside001"} {
			if strings.Contains(content, banned) {
				t.Errorf("%s holds %q", path, banned)
			}
		}
	}
	for _, request := range made.api.Requests() {
		if !strings.HasPrefix(request, "GET /drive/v3/files") || strings.Contains(request, "doc-outside001") || strings.Contains(request, "pdf-report0001") || strings.Contains(request, "doc-locked0001") {
			t.Errorf("asked %s", request)
		}
		for _, person := range []string{"owners", "lastModifyingUser", "permissions", "sharingUser", "emailAddress"} {
			if strings.Contains(request, person) {
				t.Errorf("asked for %s: %s", person, request)
			}
		}
	}
	// One request for the folder, three for its seven files three at a time, one for the folder
	// in it, and one for each of the five files that are read.
	same(t, "requests", len(made.api.Requests()), 1+3+1+5)
	same(t, "exports", made.api.Count("/export?"), 3)
	same(t, "downloads", made.api.Count("alt=media"), 2)
}

func TestOneDocumentWithoutAListingIsTheDocumentAListingGives(t *testing.T) {
	listed := start(t, drive(), nil, nil)
	if _, err := list(t, listed.adapter); err != nil {
		t.Fatal(err)
	}
	for _, path := range everyPath {
		if strings.Contains(path, "/unread-") {
			continue
		}
		alone := start(t, drive(), nil, nil)
		same(t, path, read(t, alone.adapter, path), read(t, listed.adapter, path))
		before := len(alone.api.Requests())
		read(t, alone.adapter, path)
		same(t, path+": requests for a second reading", len(alone.api.Requests()), before)
	}
	alone := start(t, drive(), nil, nil)
	for path, reason := range map[string]string{
		"files/doc-missing001.md":                 core.ReasonNotFound,
		"files/doc-outside001.md":                 core.ReasonNotFound, // in a folder that is not read
		"files/doc-trashed001.md":                 core.ReasonNotFound,
		"files/doc-adr-000007.txt":                core.ReasonNotFound, // not what a document is read as
		"folders/fld-elsewhere1.txt":              core.ReasonNotFound,
		"folders/doc-adr-000007.txt":              core.ReasonNotFound, // not a folder
		"files/fld-decisions1.txt":                core.ReasonNotFound, // not a file
		"files/pdf-report0001/unread-content.txt": core.ReasonNotFound, // nothing says so
		"files/doc-adr-000007.pdf":                core.ReasonPermissionDenied,
		"files/../folders/fld-root-0001.txt":      core.ReasonPermissionDenied,
		"files/doc-adr-000007.md/x":               core.ReasonPermissionDenied,
		"files/a.md":                              core.ReasonPermissionDenied,
		"elsewhere/doc-adr-000007.md":             core.ReasonPermissionDenied,
	} {
		if result := fetch(alone.adapter, path); result.OK || result.Reason != reason {
			t.Errorf("%s: %+v", path, result)
		}
	}
	// What a file outside the folder says is never asked for.
	same(t, "requests for the content of a file outside", alone.api.Count("doc-outside001/export")+alone.api.Count("doc-trashed001/export"), 0)
}

func rememberedOf(t *testing.T, adapter *Adapter, items []core.SourceItem) []Remembered {
	t.Helper()
	var out []Remembered
	for _, item := range items {
		// As a run keeps it: the hash of what the document held when it was read.
		out = append(out, Remembered{Path: item.Locator.Path, SizeBytes: item.SizeBytes, ContentTag: item.ContentTag, ContentHash: core.ContentHashOf(read(t, adapter, item.Locator.Path))})
	}
	return out
}

func TestAnUpdateAsksOnlyForWhatChanged(t *testing.T) {
	api := drive()
	first := start(t, api, nil, nil)
	items, err := list(t, first.adapter)
	if err != nil {
		t.Fatal(err)
	}
	kept := rememberedOf(t, first.adapter, items)
	texts := map[string]string{}
	for _, item := range items {
		texts[item.Locator.Path] = read(t, first.adapter, item.Locator.Path)
	}

	same(t, "requests of the first listing", len(api.Requests()), 1+3+1+5)

	// Nothing changed: the folders are listed again, and no file is asked for.
	afterFirst := len(api.Requests())
	second := start(t, api, kept, nil)
	again, err := list(t, second.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "what an update lists", again, items)
	same(t, "requests of an update with nothing changed", len(api.Requests())-afterFirst, 1+3+1)
	// What was not asked for is still there to be read, one request each.
	before := len(second.api.Requests())
	same(t, "a document read after all", read(t, second.adapter, "files/doc-adr-000007.md"), texts["files/doc-adr-000007.md"])
	same(t, "requests for it", len(second.api.Requests())-before, 1)

	// A file is edited, one is renamed, one is moved, one is deleted, one is added; a folder is
	// renamed, which changes what lies in it.
	var files []fakeapi.DriveFile
	for _, file := range api.Files {
		switch file.ID {
		case "sht-retention1":
			file.Content, file.Version, file.Modified = "system,days\r\norders,35\r\nbilling,35\r\n", 41, "2026-03-01T10:00:00.000Z"
		case "txt-notes00001":
			file.Name, file.Version = "questions.txt", 3
		case "sld-review0001":
			file.Parent, file.Version = "fld-decisions1", 8
		case "fld-decisions1":
			file.Name, file.Version = "Decision log", 3
		case "pdf-report0001":
			continue
		}
		files = append(files, file)
	}
	api.Files = append(files, fakeapi.DriveFile{ID: "doc-new0000001", Name: "New", MimeType: fakeapi.DriveDocument, Parent: root, Modified: "2026-03-02T10:00:00.000Z", Version: 1, Content: "Fresh.\n"})

	requestsBefore := len(api.Requests())
	third := start(t, api, kept, nil)
	updated, err := list(t, third.adapter)
	if err != nil {
		t.Fatal(err)
	}
	full := start(t, api, nil, nil)
	requestsOfTheUpdate := len(api.Requests()) - requestsBefore
	rebuilt, err := list(t, full.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "an update lists what a listing from nothing lists", updated, rebuilt)
	for _, item := range rebuilt {
		same(t, item.Locator.Path, read(t, third.adapter, item.Locator.Path), read(t, full.adapter, item.Locator.Path))
	}
	paths := pathsOf(updated)
	if contains(paths, "files/pdf-report0001.txt") || !contains(paths, "files/doc-new0000001.md") {
		t.Errorf("the documents: %v", paths)
	}
	// The folder, its six files in two pages, the folder in it, and asked for again: the sheet
	// that was edited, the two files in the renamed folder, the slides that were moved into it,
	// the renamed notes and the new document.
	same(t, "requests of the update", requestsOfTheUpdate, 1+2+1+6)
	same(t, "a renamed file keeps its place", strings.Split(read(t, third.adapter, "files/txt-notes00001.txt"), "\n")[4], "Title: questions.txt")
	same(t, "a file in a renamed folder", strings.Split(read(t, third.adapter, "files/doc-adr-000007.md"), "\n")[3], "Container: Decision log")
	same(t, "a moved file", strings.Split(read(t, third.adapter, "files/sld-review0001.txt"), "\n")[2:4], []string{"In: fld-decisions1", "Container: Decision log"})
}

func refuse(status int, header http.Header, body string, when func(r *http.Request) bool) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if !when(r) {
			return false
		}
		for name, values := range header {
			w.Header()[name] = values
		}
		w.WriteHeader(status)
		if body == "" {
			body = `{"error":{"errors":[{"reason":"forbidden","message":"What the service says is not repeated"}]}}`
		}
		_, _ = w.Write([]byte(body))
		return true
	}
}

const tooOften = `{"error":{"code":403,"message":"What the service says is not repeated","errors":[{"domain":"usageLimits","reason":"userRateLimitExceeded"}]}}`

func TestAFileOrAFolderThatIsRefusedIsAGap(t *testing.T) {
	t.Run("the content of one file", func(t *testing.T) {
		// Not there any more: a gap, as for any part. Refused or failed: the file is listed and
		// cannot be read, so that a run keeps what it made of it before (ADR 0016).
		for name, check := range map[string]struct {
			status int
			reason string
			gap    bool
		}{"not permitted": {403, core.ReasonPermissionDenied, false}, "not there any more": {404, core.ReasonNotFound, true}, "a failure": {500, "adapter_error", false}} {
			api := drive()
			api.Intercept = refuse(check.status, nil, "", func(r *http.Request) bool { return strings.Contains(r.URL.Path, "sht-retention1/export") })
			made := start(t, api, nil, nil)
			items, err := list(t, made.adapter)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			paths := pathsOf(items)
			if !contains(paths, "files/sht-retention1.csv") || !contains(paths, "files/txt-notes00001.txt") || contains(paths, "files/sht-retention1/unread-content.txt") != check.gap {
				t.Fatalf("%s: %v", name, paths)
			}
			for _, item := range items {
				if item.Locator.Path == "files/sht-retention1.csv" && item.ContentTag != "" {
					t.Errorf("%s: a file that was not read is tagged %q", name, item.ContentTag)
				}
			}
			if check.gap {
				gap, _ := workitem.Parse(read(t, made.adapter, "files/sht-retention1/unread-content.txt"))
				same(t, name, gap.Reason, check.reason)
				continue
			}
			same(t, name+": the file", fetch(made.adapter, "files/sht-retention1.csv"), core.SourceFetchResult{Reason: check.reason})
		}
	})

	t.Run("what is in one folder", func(t *testing.T) {
		api := drive()
		api.Intercept = refuse(403, nil, "", func(r *http.Request) bool { return strings.Contains(r.URL.Query().Get("q"), "fld-decisions1") })
		made := start(t, api, nil, nil)
		items, err := list(t, made.adapter)
		if err != nil {
			t.Fatal(err)
		}
		paths := pathsOf(items)
		if !contains(paths, "folders/fld-decisions1/unread-contents.txt") || contains(paths, "files/doc-adr-000007.md") || !contains(paths, "files/txt-notes00001.txt") {
			t.Fatalf("%v", paths)
		}
		same(t, "the gap", read(t, made.adapter, "folders/fld-decisions1/unread-contents.txt"), text(
			"Key: fld-decisions1/unread/contents", "Kind: gap", "On: fld-decisions1", "Part: contents", "Reason: permission_denied"))
		// A path does not say which folder a file is in, so what could not be listed is every
		// file and every folder: what a run before knew of them and does not see now is kept
		// (ADR 0016).
		var places []string
		for _, item := range items {
			if item.Unlisted != "" {
				places = append(places, item.Locator.Path+" "+item.Unlisted)
			}
		}
		same(t, "places", places, []string{"files permission_denied", "folders permission_denied"})
	})

	t.Run("a service that says to stop ends the listing", func(t *testing.T) {
		// ADR 0016: it used to make a gap of that file and of every file after it.
		for name, intercept := range map[string]func(http.ResponseWriter, *http.Request) bool{
			"in a header":        refuse(429, http.Header{"Retry-After": {"3600"}}, "", func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/export") }),
			"in its answer only": refuse(403, http.Header{"Retry-After": {"3600"}}, tooOften, func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/export") }),
		} {
			api := drive()
			api.Intercept = intercept
			made := start(t, api, nil, nil)
			if _, err := list(t, made.adapter); core.ReasonOf(err) != core.ReasonRateLimited {
				t.Errorf("%s: %v", name, err)
			}
			if asked := made.api.Count("/export") + made.api.Count("alt=media"); asked != 1 {
				t.Errorf("%s: %d requests for content", name, asked)
			}
		}
	})
}

func TestAListingThatCannotBeMadeSaysWhy(t *testing.T) {
	listing := func(r *http.Request) bool { return r.URL.Path == "/drive/v3/files" }
	door := func(r *http.Request) bool { return r.URL.Path == "/drive/v3/files/"+root }
	for name, check := range map[string]struct {
		change func(api *fakeapi.Drive, options *sourcehttp.Options)
		reason string
	}{
		"a token that is not accepted":   {func(api *fakeapi.Drive, _ *sourcehttp.Options) { api.Token = "another" }, core.ReasonCredentialRefused},
		"a folder that is not permitted": {func(api *fakeapi.Drive, _ *sourcehttp.Options) { api.Intercept = refuse(403, nil, "", door) }, core.ReasonCredentialRefused},
		// The service answers "not found" for a folder the account may not see.
		"a folder the account cannot see": {func(api *fakeapi.Drive, _ *sourcehttp.Options) { api.Intercept = refuse(404, nil, "", door) }, core.ReasonCredentialRefused},
		"a list that is not permitted": {func(api *fakeapi.Drive, _ *sourcehttp.Options) {
			api.Intercept = refuse(403, nil, "", func(r *http.Request) bool { return listing(r) && strings.Contains(r.URL.Query().Get("q"), root) })
		}, core.ReasonCredentialRefused},
		"a token that stops being accepted": {func(api *fakeapi.Drive, _ *sourcehttp.Options) {
			api.Intercept = refuse(401, nil, "", func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/export") })
		}, core.ReasonCredentialRefused},
		"what is named is a file": {func(api *fakeapi.Drive, _ *sourcehttp.Options) { api.Files[0].MimeType = fakeapi.DriveDocument }, core.ReasonNotFound},
		"a folder in the bin":     {func(api *fakeapi.Drive, _ *sourcehttp.Options) { api.Files[0].Trashed = true }, core.ReasonNotFound},
		"a service that says to stop": {func(api *fakeapi.Drive, _ *sourcehttp.Options) {
			api.Intercept = refuse(429, http.Header{"Retry-After": {"3600"}}, "", listing)
		}, core.ReasonRateLimited},
		"a service that says to stop in its answer only": {func(api *fakeapi.Drive, _ *sourcehttp.Options) { api.Intercept = refuse(403, nil, tooOften, listing) }, core.ReasonRateLimited},
		"a service that does not answer": {func(api *fakeapi.Drive, options *sourcehttp.Options) {
			options.Timeout = 30 * time.Millisecond
			api.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
				if listing(r) {
					<-r.Context().Done()
					return true
				}
				return false
			}
		}, core.ReasonTimeout},
		"a service that fails": {func(api *fakeapi.Drive, _ *sourcehttp.Options) {
			api.Intercept = refuse(500, nil, "", func(r *http.Request) bool { return listing(r) && r.URL.Query().Get("pageToken") != "" })
		}, "adapter_error"},
		"a list that is not whole": {func(api *fakeapi.Drive, _ *sourcehttp.Options) {
			api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
				if !listing(r) {
					return false
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"files":[],"incompleteSearch":true}`))
				return true
			}
		}, "adapter_error"},
		"a list that names the same next page for ever": {func(api *fakeapi.Drive, _ *sourcehttp.Options) {
			api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
				if !listing(r) {
					return false
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"files":[],"nextPageToken":"again"}`))
				return true
			}
		}, "adapter_error"},
		"no more requests than it may make": {func(_ *fakeapi.Drive, options *sourcehttp.Options) { options.MaxRequests = 3 }, "adapter_error"},
	} {
		api := drive()
		made := start(t, api, nil, func(o *sourcehttp.Options) { check.change(api, o) })
		items, err := list(t, made.adapter)
		if err == nil || core.ReasonOf(err) != check.reason {
			t.Errorf("%s: %v after %d documents", name, err, len(items))
		}
		if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "What the service says")) {
			t.Errorf("%s: the error says too much: %v", name, err)
		}
		if len(made.api.Requests()) > 40 {
			t.Errorf("%s: %d requests", name, len(made.api.Requests()))
		}
	}
}

func TestContentIsBoundedAndMustBeText(t *testing.T) {
	api := drive()
	for position := range api.Files {
		switch file := &api.Files[position]; file.ID {
		case "sht-retention1": // longer than is kept of anything
			file.Content = strings.Repeat("orders,35,"+strings.Repeat("x", 89)+"\r\n", 20_000)
		case "txt-notes00001": // not text
			file.Content = "PK\x03\x04\x00\x00binary"
		case "mdf-runbook001": // not text in the encoding that is read
			file.Content = "caf\xe9\n"
		case "doc-adr-000007": // longer than is asked for of anything
			file.Content = "# Title\n\n" + strings.Repeat("[image1]: <data:image/png;base64,"+strings.Repeat("A", 1000)+">\n", 8000)
		}
	}
	made := start(t, api, nil, nil)
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	paths := pathsOf(items)
	for path, want := range map[string][2]string{
		"files/sht-retention1/unread-content.txt": {"rest of the content", workitem.ReasonTooLarge},
		"files/txt-notes00001/unread-content.txt": {"content", workitem.ReasonUnsupported},
		"files/mdf-runbook001/unread-content.txt": {"content", workitem.ReasonUnsupported},
		"files/doc-adr-000007/unread-content.txt": {"rest of the content", workitem.ReasonTooLarge},
	} {
		if !contains(paths, path) {
			t.Errorf("%s is not listed: %v", path, paths)
			continue
		}
		gap, _ := workitem.Parse(read(t, made.adapter, path))
		same(t, path, [2]string{gap.Part, gap.Reason}, want)
	}
	sheet := read(t, made.adapter, "files/sht-retention1.csv")
	if len(sheet) > maxContentBytes+1024 || len(sheet) < maxContentBytes/2 || !strings.HasSuffix(sheet, "x\n") {
		t.Errorf("a sheet of %d bytes", len(sheet))
	}
	for _, path := range []string{"files/txt-notes00001.txt", "files/mdf-runbook001.md"} {
		if parsed, ok := workitem.Parse(read(t, made.adapter, path)); !ok || parsed.Body != "" {
			t.Errorf("%s has a body", path)
		}
	}
	same(t, "a document of pictures", strings.Split(read(t, made.adapter, "files/doc-adr-000007.md"), "\n")[6:], []string{"", "# Title", ""})

	// What was cut for its length is known to be, and is not asked for again while it is what
	// it was.
	kept := rememberedOf(t, made.adapter, items)
	before := len(api.Requests())
	next := start(t, api, kept, nil)
	again, err := list(t, next.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "what an update lists", again, items)
	// Nor is what is not text: a file tagged as it was holds what it held.
	for _, request := range api.Requests()[before:] {
		if strings.Contains(request, "/export") || strings.Contains(request, "alt=media") {
			t.Errorf("asked again: %s", request)
		}
	}
	same(t, "what is missing is still said", read(t, next.adapter, "files/sht-retention1/unread-content.txt"), read(t, made.adapter, "files/sht-retention1/unread-content.txt"))
}

func TestFoldersAreNotFollowedForEver(t *testing.T) {
	api := &fakeapi.Drive{Token: token, Files: []fakeapi.DriveFile{{ID: root, Name: "Top", MimeType: fakeapi.DriveFolder, Modified: "2026-01-05T09:00:00.000Z", Version: 1}}}
	parent := root
	for depth := 1; depth <= maxDepth+3; depth++ {
		id := "fld-depth-" + strings.Repeat("0", 3-len(itoa(depth))) + itoa(depth)
		api.Files = append(api.Files, fakeapi.DriveFile{ID: id, Name: "Level " + itoa(depth), MimeType: fakeapi.DriveFolder, Parent: parent, Modified: "2026-01-05T09:00:00.000Z", Version: 1})
		parent = id
	}
	made := start(t, api, nil, nil)
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	paths := pathsOf(items)
	deepest := "fld-depth-0" + itoa(maxDepth)
	if !contains(paths, "folders/"+deepest+".txt") || !contains(paths, "folders/"+deepest+"/unread-contents.txt") || contains(paths, "folders/fld-depth-0"+itoa(maxDepth+1)+".txt") {
		t.Errorf("%v", paths)
	}
	gap, _ := workitem.Parse(read(t, made.adapter, "folders/"+deepest+"/unread-contents.txt"))
	same(t, "the reason", gap.Reason, "limit")
	// A folder that deep is not one of this source's documents when it is asked for alone.
	alone := start(t, api, nil, nil)
	if result := fetch(alone.adapter, "folders/fld-depth-0"+itoa(maxDepth+2)+".txt"); result.OK || result.Reason != core.ReasonNotFound {
		t.Errorf("%+v", result)
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func TestThrottled(t *testing.T) {
	for body, want := range map[string]bool{
		tooOften: true,
		`{"error":{"errors":[{"reason":"rateLimitExceeded"}]}}`:                                  true,
		`{"error":{"errors":[{"reason":"insufficientFilePermissions"},{"reason":"forbidden"}]}}`: false,
		`{"error":{"message":"rateLimitExceeded"}}`:                                              false,
		`rateLimitExceeded`: false,
		``:                  false,
	} {
		if Throttled([]byte(body)) != want {
			t.Errorf("%s: want %v", body, want)
		}
	}
}

func TestOptions(t *testing.T) {
	client, err := sourcehttp.New(sourcehttp.Options{BaseURL: "https://example.invalid", Authorize: func() (http.Header, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	for name, options := range map[string]Options{
		"no source ID":                {Folder: root, Client: client},
		"no folder":                   {SourceID: sourceID, Client: client},
		"all of someone's drive":      {SourceID: sourceID, Folder: "root", Client: client},
		"a folder that ends a query":  {SourceID: sourceID, Folder: "x' or name contains '", Client: client},
		"a folder that is an address": {SourceID: sourceID, Folder: "https://drive.google.com/drive/folders/abc", Client: client},
		"no client":                   {SourceID: sourceID, Folder: root},
		"a page size out of range":    {SourceID: sourceID, Folder: root, Client: client, PageSize: 1001},
	} {
		if _, err := New(options); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	if CheckFolder(root) != nil || CheckFolder("0AEv2xkQ3h9hUk9PVA") != nil || CheckFolder("") == nil {
		t.Error("CheckFolder")
	}
}

func TestACancelledListingStops(t *testing.T) {
	made := start(t, drive(), nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := made.adapter.Discover(ctx, func(core.SourceItem) bool { return true }); err == nil {
		t.Error("a cancelled listing went on")
	}
	seen := 0
	if err := made.adapter.Discover(context.Background(), func(core.SourceItem) bool { seen++; return seen < 2 }); err != nil || seen != 2 {
		t.Errorf("%d documents, %v", seen, err)
	}
}

func TestALinkToAnotherFileOfTheDriveNamesIt(t *testing.T) {
	for raw, want := range map[string]string{
		"See [the runbook](https://docs.google.com/document/d/mdf-runbook001/edit?usp=sharing).":                                                      "See [the runbook](doc:mdf-runbook001).",
		"[sheet](https://docs.google.com/spreadsheets/d/sht-retention1/edit#gid=0) and [deck](https://docs.google.com/presentation/d/sld-review0001)": "[sheet](doc:sht-retention1) and [deck](doc:sld-review0001)",
		"[file](https://drive.google.com/file/d/pdf-report0001/view) [folder](https://drive.google.com/drive/folders/fld-decisions1)":                 "[file](doc:pdf-report0001) [folder](doc:fld-decisions1)",
		// Anything else is left as it is.
		"[elsewhere](https://docs.google.com.example.invalid/document/d/abcdefghij/edit) [short](https://docs.google.com/document/d/abc)": "[elsewhere](https://docs.google.com.example.invalid/document/d/abcdefghij/edit) [short](https://docs.google.com/document/d/abc)",
	} {
		if got, _ := textOf(raw, false, true); got != want+"\n" {
			t.Errorf("%s:\n got %q\nwant %q", raw, got, want)
		}
	}
}

// listSince lists with the mark of a listing before, and counts the requests it made.
func listSince(t *testing.T, made setup, since *core.Listing) (core.Listing, []core.SourceItem, []string) {
	t.Helper()
	before := len(made.api.Requests())
	var items []core.SourceItem
	listing, err := made.adapter.List(context.Background(), since, func(item core.SourceItem) bool {
		items = append(items, item)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return listing, items, made.api.Requests()[before:]
}

func keysOf(items []core.SourceItem) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Locator.Path+" "+item.Revision+" "+item.ContentTag+" "+item.Unlisted)
	}
	sort.Strings(out)
	return out
}

func TestAListingWithAMarkAsksOnlyForWhatChanged(t *testing.T) {
	api := drive()
	made := start(t, api, nil, nil)
	first, items, asked := listSince(t, made, nil)
	if first.Mark != "c0" || !strings.Contains(strings.Join(asked, "\n"), "/changes/startPageToken") {
		t.Fatalf("the first listing gives a mark: %q, %v", first.Mark, asked)
	}
	same(t, "a listing yields what it returns", keysOf(items), keysOf(first.Items))

	// Nothing changed: the root is asked for, then the changes, and nothing else.
	second, items, asked := listSince(t, made, &first)
	same(t, "nothing changed: the same listing", keysOf(second.Items), keysOf(first.Items))
	same(t, "and it is what was yielded", keysOf(items), keysOf(second.Items))
	if len(asked) != 2 || !strings.Contains(asked[1], "/drive/v3/changes?") {
		t.Fatalf("asked %v", asked)
	}

	// One file changed: it alone is asked for again.
	for i := range api.Files {
		if api.Files[i].ID == "mdf-runbook001" {
			api.Files[i].Content, api.Files[i].Version, api.Files[i].Modified = "# Restore\n\n1. Stop writes.\n2. Restore.\n3. Check.", 4, "2026-03-01T10:00:00.000Z"
		}
	}
	api.Changed("mdf-runbook001", "doc-outside001")
	third, _, asked := listSince(t, made, &second)
	if third.Mark != "c2" {
		t.Errorf("the mark moves on: %q", third.Mark)
	}
	downloads := 0
	for _, request := range asked {
		if strings.Contains(request, "alt=media") || strings.Contains(request, "/export") {
			downloads++
			if !strings.Contains(request, "mdf-runbook001") {
				t.Errorf("asked for a file that did not change: %s", request)
			}
		}
	}
	if downloads != 1 {
		t.Errorf("downloads: %v", asked)
	}
	var changed []string
	before := map[string]string{}
	for _, item := range second.Items {
		before[item.Locator.Path] = item.ContentTag
	}
	for _, item := range third.Items {
		if before[item.Locator.Path] != item.ContentTag {
			changed = append(changed, item.Locator.Path)
		}
	}
	same(t, "what changed", changed, []string{"files/mdf-runbook001.md"})
	if !strings.Contains(read(t, made.adapter, "files/mdf-runbook001.md"), "3. Check.") {
		t.Error("the file reads as it is now")
	}

	// A file the account may no longer see is gone; so is one moved out.
	for i := range api.Files {
		switch api.Files[i].ID {
		case "txt-notes00001":
			api.Files[i].Hidden = true
		case "sht-retention1":
			api.Files[i].Parent = "fld-elsewhere1"
		}
	}
	api.Changed("txt-notes00001", "sht-retention1")
	fourth, _, _ := listSince(t, made, &third)
	for _, item := range fourth.Items {
		if strings.Contains(item.Locator.Path, "txt-notes00001") || strings.Contains(item.Locator.Path, "sht-retention1") {
			t.Errorf("still listed: %s", item.Locator.Path)
		}
	}
	if len(fourth.Items) != len(third.Items)-2 {
		t.Errorf("%d items, then %d", len(third.Items), len(fourth.Items))
	}

	// A folder that changed is listed whole: what it is called is in every document in it.
	for i := range api.Files {
		if api.Files[i].ID == "fld-decisions1" {
			api.Files[i].Name = "Decided"
		}
	}
	api.Changed("fld-decisions1")
	fifth, _, asked := listSince(t, made, &fourth)
	if !strings.Contains(strings.Join(asked, "\n"), "in+parents") {
		t.Errorf("not listed whole: %v", asked)
	}
	if !strings.Contains(read(t, made.adapter, "files/doc-adr-000007.md"), "Container: Decided") {
		t.Error("the folder's new name is in its documents")
	}
	full, _ := list(t, start(t, api, nil, nil).adapter)
	same(t, "a whole listing is what a listing from nothing gives", keysOf(fifth.Items), keysOf(full))
}

func TestAMarkTheDriveDoesNotTakeListsWhole(t *testing.T) {
	made := start(t, drive(), nil, nil)
	first, _, _ := listSince(t, made, nil)
	first.Mark = "c99"
	second, _, _ := listSince(t, made, &first)
	full, _ := list(t, made.adapter)
	same(t, "listed whole", keysOf(second.Items), keysOf(full))
	if second.Mark != "c0" {
		t.Errorf("a new mark: %q", second.Mark)
	}
}

// A source of minutes writes when each document was last changed into its header (ADR 0078).
func TestADatedSourceSaysWhenADocumentWasChanged(t *testing.T) {
	server := httptest.NewServer(drive())
	t.Cleanup(server.Close)
	client, err := sourcehttp.New(sourcehttp.Options{
		BaseURL:   server.URL,
		Authorize: func() (http.Header, error) { return http.Header{"Authorization": {"Bearer " + token}}, nil },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	dated, err := New(Options{SourceID: sourceID, Folder: root, Client: client, Dated: true})
	if err != nil {
		t.Fatal(err)
	}
	plain := start(t, drive(), nil, nil)
	datedItems, _ := list(t, dated)
	plainItems, _ := list(t, plain.adapter)
	text := read(t, dated, "files/doc-adr-000007.md")
	parsed, ok := workitem.Parse(text)
	if !ok || parsed.Modified != "2026-02-03T10:00:00.000Z" || parsed.Line("Modified") == 0 {
		t.Fatalf("%v %+v\n%s", ok, parsed.Document, text)
	}
	if strings.Contains(read(t, plain.adapter, "files/doc-adr-000007.md"), "Modified:") {
		t.Error("a source that is not dated says when a document was changed")
	}
	tags := map[string]string{}
	for _, item := range plainItems {
		tags[item.Locator.Path] = item.ContentTag
	}
	for _, item := range datedItems {
		if strings.HasPrefix(item.Locator.Path, "files/") && !strings.Contains(item.Locator.Path, "/unread-") && tags[item.Locator.Path] == item.ContentTag {
			t.Errorf("%s: the same tag for another text", item.Locator.Path)
		}
	}
}
