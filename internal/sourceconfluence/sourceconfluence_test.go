package sourceconfluence

import (
	"context"
	"encoding/base64"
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
	sourceID = "src:wiki"
	email    = "reader@example.invalid"
	token    = "synthetic-token-not-a-real-one"
)

// A made-up site: one space with a tree of five pages, and a page of another space.
func site() *fakeapi.Confluence {
	return &fakeapi.Confluence{
		Email: email, Token: token, SpaceID: "4001", SpaceKey: "ENG", SpaceName: "Engineering",
		Pages: []fakeapi.ConfluencePage{
			{ID: "100", Title: "Engineering home", Version: 3, Body: `<p>Start here.</p>`},
			{ID: "110", Title: "Decisions", ParentID: "100", Version: 1, Body: `<p>What was decided, and why.</p>`},
			{
				ID: "111", Title: "ADR 7: Keep 35 days of backups", ParentID: "110", Version: 4, Labels: []string{"decisions", "backup", "my:todo"},
				Body: `<p>Status: <ac:structured-macro ac:name="status"><ac:parameter ac:name="title">Accepted</ac:parameter></ac:structured-macro></p>` +
					`<h1>Context</h1><p>A review found 7 days. Asked for in <ac:structured-macro ac:name="jira"><ac:parameter ac:name="key">ORD-42</ac:parameter></ac:structured-macro>.</p>` +
					`<h1>Decision</h1><p>Keep 35 days, as <ac:link><ri:page ri:content-title="Backup policy" /></ac:link> asks.</p>`,
				Attachments: []fakeapi.ConfluenceAttachment{
					{ID: "att2", Title: "restore-test.pdf", MediaType: "application/pdf", Size: 48211},
					{ID: "att1", Title: "diagram.png", MediaType: "image/png", Size: 1024},
				},
				Comments: []fakeapi.ConfluenceComment{
					{ID: "9002", Body: `<p>Was the restore tested?</p>`, Version: 1, Inline: true},
					{ID: "9001", Body: `<p>Agreed. See <a href="/wiki/spaces/ENG/pages/120">the policy</a>.</p>`, Version: 2},
					{ID: "9003", Body: `<p>Yes, in March.</p>`, Version: 1},
				},
			},
			{ID: "120", Title: "Backup policy", ParentID: "100", Version: 9, Body: `<h2>Retention</h2><p>35 days.</p>`},
			{ID: "130", Title: "In a folder", ParentID: "7000", ParentType: "folder", Version: 1, Body: `<p>Filed away.</p>`},
			{ID: "900", Title: "Of another space", SpaceID: "4002", Version: 1, Body: `<p>Elsewhere.</p>`},
			{ID: "140", Title: "A draft", Status: "draft", Version: 1, Body: `<p>Not yet.</p>`},
		},
	}
}

type setup struct {
	api     *fakeapi.Confluence
	server  *httptest.Server
	adapter *Adapter
	client  *sourcehttp.Client
}

func start(t *testing.T, api *fakeapi.Confluence, change func(*sourcehttp.Options)) setup {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	options := sourcehttp.Options{
		BaseURL: server.URL,
		Authorize: func() (http.Header, error) {
			return http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))}}, nil
		},
		Sleep: func(context.Context, time.Duration) error { return nil },
	}
	if change != nil {
		change(&options)
	}
	client, err := sourcehttp.New(options)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := New(Options{SourceID: sourceID, Space: "ENG", Client: client, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	return setup{api, server, adapter, client}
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

func text(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

var everyPath = []string{
	"space.md",
	"pages/100.md",
	"pages/110.md",
	"pages/111.md", "pages/111/unread-replies.md", "pages/111/comments/9001.md", "pages/111/comments/9003.md", "pages/111/inline-comments/9002.md",
	"pages/120.md",
	"pages/130.md", "pages/130/unread-parent.md",
}

func TestDiscoverListsTheSpaceItsPagesAndWhatBelongsToThem(t *testing.T) {
	made := start(t, site(), nil)
	if problems := core.CheckSourceAdapter(made.adapter); len(problems) != 0 || !made.adapter.Capabilities().Network || made.adapter.AdapterID() != "confluence" {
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
		// A document is tagged by the hash of its text (ADR 0078).
		text := read(t, made.adapter, item.Locator.Path)
		if item.Locator.SourceID != sourceID || item.SizeBytes != int64(len(text)) || item.ContentTag != core.ContentHashOf(text) {
			t.Errorf("%s: %+v", item.Locator.Path, item)
		}
	}
	same(t, "the media type of the space", byPath["space.md"].MediaType, workitem.CollectionMediaType)
	same(t, "the media type of a page", byPath["pages/111.md"].MediaType, workitem.DocumentMediaType)
	same(t, "the media type of a comment", byPath["pages/111/comments/9001.md"].MediaType, workitem.CommentMediaType)
	same(t, "the media type of a comment on a passage", byPath["pages/111/inline-comments/9002.md"].MediaType, workitem.CommentMediaType)
	same(t, "the media type of a gap", byPath["pages/130/unread-parent.md"].MediaType, workitem.GapMediaType)
	// The version of a page is its revision.
	same(t, "the revision of a page", byPath["pages/111.md"].Revision, "v4")
	same(t, "the revision of a comment", byPath["pages/111/comments/9001.md"].Revision, "v2")

	same(t, "the space", read(t, made.adapter, "space.md"), text("Key: ENG", "Kind: collection", "Title: Engineering", "Type: space"))
	same(t, "a page at the top", read(t, made.adapter, "pages/100.md"), text(
		"Key: ENG/100", "Kind: document", "In: ENG", "Container: Engineering", "Title: Engineering home",
		"", "# Engineering home", "", "Start here."))
	same(t, "a page beneath pages", read(t, made.adapter, "pages/111.md"), text(
		"Key: ENG/111",
		"Kind: document",
		"In: ENG/110",
		"Container: Decisions",
		"Title: ADR 7: Keep 35 days of backups",
		"Labels: backup, decisions",
		"Attachment: diagram.png (image/png, 1024 bytes)",
		"Attachment: restore-test.pdf (application/pdf, 48211 bytes)",
		"",
		"# ADR 7: Keep 35 days of backups",
		"",
		"Status: Accepted",
		"",
		"## Context",
		"",
		"A review found 7 days. Asked for in ORD-42.",
		"",
		"## Decision",
		"",
		"Keep 35 days, as [Backup policy](doc:ENG?title=Backup+policy) asks.",
	))
	same(t, "a comment", read(t, made.adapter, "pages/111/comments/9001.md"), text("Agreed. See [the policy](doc:ENG/120)."))
	same(t, "a comment on a passage", read(t, made.adapter, "pages/111/inline-comments/9002.md"), text("Was the restore tested?"))
	// A page whose parent is not a page lies in the space, and says that its place is not known.
	same(t, "a page in a folder", read(t, made.adapter, "pages/130.md"), text(
		"Key: ENG/130", "Kind: document", "In: ENG", "Container: Engineering", "Title: In a folder", "", "# In a folder", "", "Filed away."))
	same(t, "what is not known of its place", read(t, made.adapter, "pages/130/unread-parent.md"), text(
		"Key: ENG/130/unread/parent", "Kind: gap", "On: ENG/130", "Part: parent", "Reason: unsupported"))
	same(t, "that replies are not read", read(t, made.adapter, "pages/111/unread-replies.md"), text(
		"Key: ENG/111/unread/replies-to-comments", "Kind: gap", "On: ENG/111", "Part: replies to comments", "Reason: unsupported"))

	// A line of a document can be asked for.
	result, err := made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "pages/111.md", Lines: &core.Lines{Start: 12, End: 12}}, 1<<20)
	if err != nil || !result.OK || result.Text != "Status: Accepted" || result.Revision != "v4" {
		t.Errorf("a line: %+v, %v", result, err)
	}

	// Nothing of a person is in any document, and nothing the source was not meant to read.
	for _, path := range everyPath {
		content := read(t, made.adapter, path)
		for _, banned := range []string{"5b10ac8d82e05b22cc7d4ef5", "A note", "todo", "Not yet", "Elsewhere", "elsewhere.example.invalid"} {
			if strings.Contains(content, banned) {
				t.Errorf("%s holds %q", path, banned)
			}
		}
	}
	// It asked by reading, with the pages of the lists it made itself.
	for _, request := range made.api.Requests() {
		if !strings.HasPrefix(request, "GET /wiki/api/v2/") || strings.Contains(request, "elsewhere") {
			t.Errorf("asked %s", request)
		}
	}
	// One request for the space, three for five pages two at a time, four for every page.
	same(t, "requests", len(made.api.Requests()), 1+3+4*5)
	same(t, "requests for bodies of single pages", made.api.Count("GET /wiki/api/v2/pages/111?"), 0)
}

func TestOneDocumentWithoutAListingIsTheDocumentAListingGives(t *testing.T) {
	listed := start(t, site(), nil)
	if _, err := list(t, listed.adapter); err != nil {
		t.Fatal(err)
	}
	for _, path := range everyPath {
		if strings.Contains(path, "/unread-") {
			continue
		}
		alone := start(t, site(), nil)
		same(t, path, read(t, alone.adapter, path), read(t, listed.adapter, path))
		// Read again, it is not asked for again.
		before := len(alone.api.Requests())
		read(t, alone.adapter, path)
		same(t, path+": requests for a second reading", len(alone.api.Requests()), before)
	}
	alone := start(t, site(), nil)
	for path, reason := range map[string]string{
		"pages/999.md":                       core.ReasonNotFound, // no such page
		"pages/900.md":                       core.ReasonNotFound, // of another space
		"pages/140.md":                       core.ReasonNotFound, // a draft
		"pages/110/comments/9001.md":         core.ReasonNotFound, // a comment of another page
		"pages/111/comments/9002.md":         core.ReasonNotFound, // a comment on a passage is elsewhere
		"pages/111/unread-labels.md":         core.ReasonNotFound, // nothing says so
		"pages/0111.md":                      core.ReasonPermissionDenied,
		"pages/111/../100.md":                core.ReasonPermissionDenied,
		"spaces/ENG/pages/111.md":            core.ReasonPermissionDenied,
		"pages/111/attachments/att1.md":      core.ReasonPermissionDenied,
		"pages/111/comments/9001.md/extra":   core.ReasonPermissionDenied,
		"pages/111/inline-comments/x9002.md": core.ReasonPermissionDenied,
	} {
		if result := fetch(alone.adapter, path); result.OK || result.Reason != reason {
			t.Errorf("%s: %+v", path, result)
		}
	}
	if result, _ := alone.adapter.Fetch(context.Background(), core.Locator{SourceID: "src:other", Path: "space.md"}, 1<<20); result.OK || result.Reason != core.ReasonPermissionDenied {
		t.Errorf("another source: %+v", result)
	}
}

func TestPagesThatAreMovedRenamedOrDeleted(t *testing.T) {
	api := site()
	made := start(t, api, nil)
	if _, err := list(t, made.adapter); err != nil {
		t.Fatal(err)
	}
	before := read(t, made.adapter, "pages/111.md")

	for position := range api.Pages {
		switch page := &api.Pages[position]; page.ID {
		case "110": // renamed: what lies in it says so
			page.Title, page.Version = "Decision log", 2
		case "120": // moved beneath another page
			page.ParentID = "110"
		case "130": // moved to another space
			page.SpaceID = "4002"
		}
	}
	api.Pages = append(api.Pages[:0], api.Pages[1:]...) // the page at the top is deleted
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "the documents", pathsOf(items), []string{
		"space.md",
		"pages/110.md", "pages/110/unread-parent.md",
		"pages/111.md", "pages/111/unread-replies.md", "pages/111/comments/9001.md", "pages/111/comments/9003.md", "pages/111/inline-comments/9002.md",
		"pages/120.md",
	})
	after := read(t, made.adapter, "pages/111.md")
	same(t, "a page beneath a renamed page", after, strings.Replace(before, "Container: Decisions", "Container: Decision log", 1))
	same(t, "a moved page", strings.Split(read(t, made.adapter, "pages/120.md"), "\n")[2:4], []string{"In: ENG/110", "Container: Decision log"})
	// The parent of the renamed page is gone: it lies in the space, and its place is not known.
	same(t, "a page whose parent is gone", strings.Split(read(t, made.adapter, "pages/110.md"), "\n")[2:5], []string{"In: ENG", "Container: Engineering", "Title: Decision log"})
	same(t, "why", read(t, made.adapter, "pages/110/unread-parent.md"), text(
		"Key: ENG/110/unread/parent", "Kind: gap", "On: ENG/110", "Part: parent", "Reason: not_found"))
	for _, path := range []string{"pages/100.md", "pages/130.md"} {
		if result := fetch(made.adapter, path); result.OK || result.Reason != core.ReasonNotFound {
			t.Errorf("%s: %+v", path, result)
		}
	}
}

func refuse(status int, header http.Header, when func(r *http.Request) bool) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if !when(r) {
			return false
		}
		for name, values := range header {
			w.Header()[name] = values
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"errors":[{"title":"What the site says is not repeated"}]}`))
		return true
	}
}

func TestAPartThatIsRefusedIsAGapOfItsPage(t *testing.T) {
	for name, check := range map[string]struct {
		status int
		part   string
		reason string
		file   string
	}{
		"labels that are not permitted":      {403, "/pages/111/labels", core.ReasonPermissionDenied, "pages/111/unread-labels.md"},
		"attachments that are not there":     {404, "/pages/111/attachments", core.ReasonNotFound, "pages/111/unread-attachments.md"},
		"comments that are not permitted":    {403, "/pages/111/footer-comments", core.ReasonPermissionDenied, "pages/111/unread-comments.md"},
		"comments on passages, for a moment": {500, "/pages/111/inline-comments", "adapter_error", "pages/111/unread-inline-comments.md"},
	} {
		api := site()
		api.Intercept = refuse(check.status, nil, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, check.part) })
		made := start(t, api, nil)
		items, err := list(t, made.adapter)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		paths := pathsOf(items)
		if !contains(paths, check.file) || !contains(paths, "pages/120.md") || !contains(paths, "pages/111.md") {
			t.Errorf("%s: %v", name, paths)
			continue
		}
		gap, ok := workitem.Parse(read(t, made.adapter, check.file))
		if !ok || gap.Kind != workitem.KindGap || gap.On != "ENG/111" || gap.Reason != check.reason {
			t.Errorf("%s: %+v", name, gap)
		}
		// Comments are documents of their own: the place they would be listed in says that it
		// could not be listed, so that the comments read before are kept (ADR 0016).
		var places []string
		for _, item := range items {
			if item.Unlisted != "" {
				places = append(places, item.Locator.Path+" "+item.Unlisted)
			}
		}
		var wantPlaces []string
		if directory := strings.TrimSuffix(strings.TrimPrefix(check.file, "pages/111/unread-"), ".md"); directory == "comments" || directory == "inline-comments" {
			wantPlaces = []string{"pages/111/" + directory + " " + check.reason}
		}
		same(t, name+": places", places, wantPlaces)
		page := read(t, made.adapter, "pages/111.md")
		if strings.Contains(check.file, "labels") == strings.Contains(page, "Labels:") || strings.Contains(check.file, "attachments") == strings.Contains(page, "Attachment:") {
			t.Errorf("%s: the page reads\n%s", name, page)
		}
		if strings.Contains(read(t, made.adapter, check.file), "What the site says") {
			t.Errorf("%s: the gap repeats the site", name)
		}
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

// ADR 0016: a site that says to stop, or does not answer, while a part of a page is asked for
// ends the listing with that reason. It used to make a gap of that part and of every part after
// it, and the run wrote an index that had lost them.
func TestASiteThatSaysToStopWhenAPartIsAskedForEndsTheListing(t *testing.T) {
	for name, intercept := range map[string]func(http.ResponseWriter, *http.Request) bool{
		"says to stop": refuse(429, http.Header{"Retry-After": {"3600"}}, func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/pages/110/") }),
		"does not answer": func(_ http.ResponseWriter, r *http.Request) bool {
			if !strings.Contains(r.URL.Path, "/pages/110/") {
				return false
			}
			<-r.Context().Done()
			return true
		},
	} {
		api := site()
		api.Intercept = intercept
		made := start(t, api, func(options *sourcehttp.Options) { options.Timeout = 30 * time.Millisecond })
		_, err := list(t, made.adapter)
		want := map[string]string{"says to stop": core.ReasonRateLimited, "does not answer": core.ReasonTimeout}[name]
		if core.ReasonOf(err) != want {
			t.Errorf("%s: %v", name, err)
		}
		same(t, name+": requests after the site said to stop", made.api.Count("/pages/111/")+made.api.Count("/pages/120/"), 0)
	}
}

func TestAListingThatCannotBeMadeSaysWhy(t *testing.T) {
	for name, check := range map[string]struct {
		change func(api *fakeapi.Confluence, options *sourcehttp.Options)
		reason string
	}{
		"a token that is not accepted": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) { api.Token = "another" }, core.ReasonCredentialRefused},
		"a space that is not permitted": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = refuse(403, nil, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/spaces") })
		}, core.ReasonCredentialRefused},
		// The site answers with no space for one the account may not see, as for one that is not
		// there: a run must not take that for a space that holds nothing.
		"a space the account cannot see": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) { api.SpaceKey = "OPS" }, core.ReasonCredentialRefused},
		"pages that are not permitted": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = refuse(403, nil, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/spaces/4001/pages") })
		}, core.ReasonCredentialRefused},
		"a token that stops being accepted": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = refuse(401, nil, func(r *http.Request) bool { return strings.Contains(r.URL.Path, "/pages/111/") })
		}, core.ReasonCredentialRefused},
		"an address that is not a site": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = refuse(404, nil, func(r *http.Request) bool { return true })
		}, core.ReasonNotFound},
		"a site that says to stop": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = refuse(429, http.Header{"Retry-After": {"3600"}}, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/spaces/4001/pages") })
		}, core.ReasonRateLimited},
		"a site that does not answer": {func(api *fakeapi.Confluence, options *sourcehttp.Options) {
			options.Timeout = 30 * time.Millisecond
			api.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/spaces/4001/pages") {
					<-r.Context().Done()
					return true
				}
				return false
			}
		}, core.ReasonTimeout},
		"a site that fails": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = refuse(500, nil, func(r *http.Request) bool {
				return strings.HasSuffix(r.URL.Path, "/spaces/4001/pages") && r.URL.Query().Get("cursor") != ""
			})
		}, "adapter_error"},
		"a site that names the same next page for ever": {func(api *fakeapi.Confluence, _ *sourcehttp.Options) {
			api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
				if !strings.HasSuffix(r.URL.Path, "/spaces/4001/pages") {
					return false
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"results":[],"_links":{"next":"/wiki/api/v2/spaces/4001/pages?cursor=again"}}`))
				return true
			}
		}, "adapter_error"},
		"no more requests than it may make": {func(_ *fakeapi.Confluence, options *sourcehttp.Options) { options.MaxRequests = 3 }, "adapter_error"},
	} {
		api := site()
		var options func(*sourcehttp.Options)
		check.change(api, &sourcehttp.Options{})
		options = func(o *sourcehttp.Options) { check.change(api, o) }
		made := start(t, api, options)
		items, err := list(t, made.adapter)
		if err == nil || core.ReasonOf(err) != check.reason {
			t.Errorf("%s: %v after %d documents", name, err, len(items))
		}
		if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), "What the site says")) {
			t.Errorf("%s: the error says too much: %v", name, err)
		}
		if len(made.api.Requests()) > 40 {
			t.Errorf("%s: %d requests", name, len(made.api.Requests()))
		}
	}
}

func TestWhatIsTooLongIsReadAsFarAsItGoesAndSaysSo(t *testing.T) {
	api := site()
	for position := range api.Pages {
		if api.Pages[position].ID == "120" {
			api.Pages[position].Body = strings.Repeat("<p>"+strings.Repeat("x", 99)+"</p>", 20_000)
			for i := 0; i < workitem.MaxAttachments+5; i++ {
				api.Pages[position].Attachments = append(api.Pages[position].Attachments, fakeapi.ConfluenceAttachment{ID: "a", Title: "file.bin", MediaType: "application/octet-stream", Size: 1})
			}
		}
		if api.Pages[position].ID == "100" {
			api.Pages[position].Body = `<p>fine</p><p>broken <ac:link <<< </p>`
		}
	}
	made := start(t, api, nil)
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	paths := pathsOf(items)
	for path, reason := range map[string]string{
		"pages/120/unread-content.md":          workitem.ReasonTooLarge,
		"pages/120/unread-more-attachments.md": "limit",
		"pages/100/unread-content.md":          workitem.ReasonUnsupported,
	} {
		if !contains(paths, path) {
			t.Errorf("%s is not listed: %v", path, paths)
			continue
		}
		gap, _ := workitem.Parse(read(t, made.adapter, path))
		same(t, path, gap.Reason, reason)
	}
	page := read(t, made.adapter, "pages/120.md")
	if len(page) > 1024*1024 || strings.Count(page, "Attachment: ") != workitem.MaxAttachments {
		t.Errorf("a page of %d bytes with %d attachments", len(page), strings.Count(page, "Attachment: "))
	}
	if _, ok := workitem.Parse(page); !ok {
		t.Error("the page is not a document")
	}
}

func TestOptions(t *testing.T) {
	client, err := sourcehttp.New(sourcehttp.Options{BaseURL: "https://example.invalid", Authorize: func() (http.Header, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	for name, options := range map[string]Options{
		"no source ID":                {Space: "ENG", Client: client},
		"no space":                    {SourceID: sourceID, Client: client},
		"a space of a person":         {SourceID: sourceID, Space: "~5b10ac8d82e05b22cc7d4ef5", Client: client},
		"a space that is a query":     {SourceID: sourceID, Space: "ENG,OPS", Client: client},
		"no client":                   {SourceID: sourceID, Space: "ENG"},
		"a page size out of range":    {SourceID: sourceID, Space: "ENG", Client: client, PageSize: 251},
		"a host that is an address":   {SourceID: sourceID, Space: "ENG", Client: client, Host: "https://example.invalid/x"},
		"a negative page size":        {SourceID: sourceID, Space: "ENG", Client: client, PageSize: -1},
		"a space with a path in it":   {SourceID: sourceID, Space: "ENG/../OPS", Client: client},
		"a space that starts oddly":   {SourceID: sourceID, Space: "1ENG", Client: client},
		"a space longer than a key":   {SourceID: sourceID, Space: strings.Repeat("A", 256), Client: client},
		"a source ID that is not one": {SourceID: "not an id", Space: "ENG", Client: client},
	} {
		if _, err := New(options); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	if CheckSpace("ENG") != nil || CheckSpace("eng_2") != nil || CheckSpace("") == nil {
		t.Error("CheckSpace")
	}
}

func TestACancelledListingStops(t *testing.T) {
	made := start(t, site(), nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := made.adapter.Discover(ctx, func(core.SourceItem) bool { return true }); err == nil {
		t.Error("a cancelled listing went on")
	}
	// A listing whose caller has enough stops asking for parts.
	seen := 0
	if err := made.adapter.Discover(context.Background(), func(core.SourceItem) bool { seen++; return seen < 2 }); err != nil || seen != 2 {
		t.Errorf("%d documents, %v", seen, err)
	}
}

func keysOf(items []core.SourceItem) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Locator.Path+" "+item.Revision+" "+item.ContentTag+" "+item.Unlisted)
	}
	sort.Strings(out)
	return out
}

func TestAListingSinceItsMarkAsksForThePartsOfAPageThatChanged(t *testing.T) {
	api := site()
	api.Now = "2026-08-10T12:00:00Z"
	made := start(t, api, nil)
	listOnce := func(since *core.Listing) (core.Listing, []string) {
		before := len(api.Requests())
		var yielded []core.SourceItem
		listing, err := made.adapter.List(context.Background(), since, func(item core.SourceItem) bool {
			yielded = append(yielded, item)
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		same(t, "what is yielded is what is returned", keysOf(yielded), keysOf(listing.Items))
		return listing, api.Requests()[before:]
	}
	parts := func(asked []string) []string {
		out := []string{}
		for _, request := range asked {
			if strings.Contains(request, "/labels") || strings.Contains(request, "/attachments") || strings.Contains(request, "-comments") {
				path, _, _ := strings.Cut(strings.TrimPrefix(request, "GET /wiki/api/v2/"), "?")
				out = append(out, path)
			}
		}
		sort.Strings(out)
		return out
	}
	first, _ := listOnce(nil)
	if first.Mark != "2026-08-10T12:00:00Z" {
		t.Fatalf("mark %q", first.Mark)
	}
	second, asked := listOnce(&first)
	same(t, "nothing changed", keysOf(second.Items), keysOf(first.Items))
	same(t, "no part of a page is asked for", parts(asked), []string{})
	if !strings.Contains(strings.Join(asked, "\n"), "lastmodified+%3E%3D+%222026%2F08%2F09+12%3A00%22") {
		t.Errorf("searched a day before the mark: %v", asked)
	}

	// A comment of one page, and a new version of a page with a page beneath it.
	api.Pages[2].Comments = append(api.Pages[2].Comments, fakeapi.ConfluenceComment{ID: "9004", Body: `<p>And in June.</p>`, Version: 1})
	api.Modified = map[string]string{"9004": "2026-08-10T13:00:00Z"}
	api.Pages[1].Title, api.Pages[1].Version = "Decided", 2
	third, asked := listOnce(&second)
	same(t, "the parts of what changed are asked for", parts(asked), []string{
		"pages/110/attachments", "pages/110/footer-comments", "pages/110/inline-comments", "pages/110/labels",
		"pages/111/attachments", "pages/111/footer-comments", "pages/111/inline-comments", "pages/111/labels",
	})
	whole, err := list(t, start(t, api, nil).adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "what changed is what a whole listing gives", keysOf(third.Items), keysOf(whole))

	// A page that is gone is listed no more.
	api.Pages = append(api.Pages[:3], api.Pages[4:]...)
	fourth, _ := listOnce(&third)
	for _, item := range fourth.Items {
		if strings.HasPrefix(item.Locator.Path, "pages/120") {
			t.Errorf("still listed: %s", item.Locator.Path)
		}
	}
}
