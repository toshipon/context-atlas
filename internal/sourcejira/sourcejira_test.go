package sourcejira

import (
	"context"
	"encoding/base64"
	"encoding/json"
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
	sourceID = "src:tracker"
	email    = "reader@example.invalid"
	token    = "synthetic-token-not-a-real-one"
)

// A made-up site: three issues of one project and one of another.
func site() *fakeapi.Jira {
	return &fakeapi.Jira{
		Email: email, Token: token, EmbeddedComments: 1,
		Issues: []fakeapi.JiraIssue{
			{
				Key: "ORD-42", Summary: "Increase database backup retention from 7 to 14 days", Status: "Done", Type: "Task",
				Labels: []string{"compliance"}, Updated: "2026-02-03T10:00:00.000+0000",
				Description: "A compliance review found that we keep only 7 days of backups.\nThe policy asks for 14.\n\nSee ADR 3.",
				Links: []fakeapi.JiraLink{
					{Name: "Blocks", Inward: "is blocked by", Outward: "blocks", Key: "ORD-57"},
					{Name: "Relates", Inward: "relates to", Outward: "relates to", OtherIsInward: true, Key: "SEC-9"},
				},
				Comments: []fakeapi.JiraComment{
					{ID: "10001", Body: "Agreed, 14 it is.", Updated: "2026-02-04T09:00:00.000+0000"},
					{ID: "10002", Body: "Done in the retention change.", Updated: "2026-02-10T09:00:00.000+0000"},
					{ID: "10003", Body: "Closing.", Updated: "2026-02-11T09:00:00.000+0000"},
				},
			},
			{
				Key: "ORD-57", Summary: "Raise database backup retention to 35 days", Status: "Open", Type: "Proposal", Updated: "2026-06-18T08:00:00.000+0000",
				Comments: []fakeapi.JiraComment{{ID: "10004", Body: "No decision yet.", Updated: "2026-06-19T09:00:00.000+0000"}},
			},
			{Key: "ORD-58", Summary: "Document the restore drill", Status: "Open", Type: "Task", Updated: "2026-06-20T08:00:00.000+0000"},
			{Key: "SEC-9", Summary: "Not of this project", Status: "Open", Type: "Task", Updated: "2026-01-01T00:00:00.000+0000"},
		},
	}
}

type setup struct {
	api     *fakeapi.Jira
	server  *httptest.Server
	adapter *Adapter
}

func start(t *testing.T, api *fakeapi.Jira, change func(*sourcehttp.Options)) setup {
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
	adapter, err := New(Options{SourceID: sourceID, Project: "ORD", Client: client, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	return setup{api, server, adapter}
}

// list returns the documents a source lists. What it says it could not list is not one of them
// (see unlisted).
func list(t *testing.T, adapter *Adapter) ([]core.SourceItem, error) {
	t.Helper()
	var items []core.SourceItem
	err := adapter.Discover(context.Background(), func(item core.SourceItem) bool {
		if item.Unlisted == "" {
			items = append(items, item)
		}
		return true
	})
	return items, err
}

// unlisted returns the places a source says it could not list, each with the reason.
func unlisted(t *testing.T, adapter *Adapter) []string {
	t.Helper()
	out := []string{}
	_ = adapter.Discover(context.Background(), func(item core.SourceItem) bool {
		if item.Unlisted != "" {
			if item.Locator.SourceID != sourceID || item.MediaType != "" || item.ContentTag != "" {
				t.Errorf("%+v", item)
			}
			out = append(out, item.Locator.Path+" "+item.Unlisted)
		}
		return true
	})
	sort.Strings(out)
	return out
}

func pathsOf(items []core.SourceItem) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Locator.Path)
	}
	sort.Strings(out)
	return out
}

func read(t *testing.T, adapter *Adapter, path string) string {
	t.Helper()
	result, err := adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: path}, 1<<20)
	if err != nil || !result.OK {
		t.Fatalf("%s: %+v, %v", path, result, err)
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

var everyPath = []string{
	"issues/ORD-42.txt", "issues/ORD-42/comments/10001.txt", "issues/ORD-42/comments/10002.txt", "issues/ORD-42/comments/10003.txt",
	"issues/ORD-57.txt", "issues/ORD-57/comments/10004.txt", "issues/ORD-58.txt",
}

func TestDiscoverListsIssuesAndComments(t *testing.T) {
	made := start(t, site(), nil)
	if problems := core.CheckSourceAdapter(made.adapter); len(problems) != 0 || !made.adapter.Capabilities().Network || made.adapter.AdapterID() != "jira" {
		t.Fatalf("the adapter: %v", problems)
	}
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "paths", pathsOf(items), everyPath)
	byPath := map[string]core.SourceItem{}
	for _, item := range items {
		byPath[item.Locator.Path] = item
		if item.Locator.SourceID != sourceID || !core.Valid(core.LocatorSchema, item.Locator.JSON()) || item.Revision == "" || item.MediaType == "" {
			t.Errorf("item %+v", item)
		}
		if text := read(t, made.adapter, item.Locator.Path); int64(len(text)) != item.SizeBytes {
			t.Errorf("%s: %d bytes listed, %d read", item.Locator.Path, item.SizeBytes, len(text))
		}
	}
	same(t, "media type of an issue", byPath["issues/ORD-42.txt"].MediaType, workitem.ItemMediaType)
	same(t, "media type of a comment", byPath["issues/ORD-42/comments/10001.txt"].MediaType, workitem.CommentMediaType)
	same(t, "revision of an issue", byPath["issues/ORD-42.txt"].Revision, "2026-02-03T10:00:00.000+0000")

	same(t, "an issue", read(t, made.adapter, "issues/ORD-42.txt"), strings.Join([]string{
		"Key: ORD-42", "Kind: issue", "Title: Increase database backup retention from 7 to 14 days", "State: Done", "Type: Task", "Labels: compliance",
		"Link: blocks ORD-57", "Link: relates to SEC-9",
		"", "A compliance review found that we keep only 7 days of backups.", "The policy asks for 14.", "", "See ADR 3.", "",
	}, "\n"))
	same(t, "an issue without a description", read(t, made.adapter, "issues/ORD-58.txt"),
		"Key: ORD-58\nKind: issue\nTitle: Document the restore drill\nState: Open\nType: Task\n")
	same(t, "a comment", read(t, made.adapter, "issues/ORD-42/comments/10002.txt"), "Done in the retention change.\n")

	// The search is paged, two to a page. An issue whose comments came whole with it costs no
	// request; one with more comments than came with it is asked for them.
	if made.api.Count("/search/jql") != 2 || made.api.Count("/issue/ORD-42/comment") != 1 || made.api.Count("/issue/ORD-57/comment") != 0 {
		t.Errorf("requests: %v", made.api.Requests())
	}
	for _, request := range made.api.Requests() {
		if !strings.HasPrefix(request, "GET /rest/api/3/") {
			t.Errorf("asked %s", request)
		}
	}
	// Only this project is asked for.
	if first := made.api.Requests()[0]; !strings.Contains(first, "jql=project+%3D+%22ORD%22+ORDER+BY+key+ASC") {
		t.Errorf("the search: %s", first)
	}
	before := len(made.api.Requests())
	read(t, made.adapter, "issues/ORD-57.txt")
	if len(made.api.Requests()) != before {
		t.Error("a listed document was requested again")
	}
	result, err := made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "issues/ORD-42.txt", Lines: &core.Lines{Start: 7, End: 7}}, 1<<20)
	if err != nil || result.Text != "Link: blocks ORD-57" {
		t.Errorf("lines: %+v %v", result, err)
	}
}

func TestCommentsThatDoNotComeWithTheSearchAreAskedFor(t *testing.T) {
	api := site()
	api.EmbeddedComments = -1
	made := start(t, api, nil)
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "paths", pathsOf(items), everyPath)
	if made.api.Count("/comment") != 3 {
		t.Errorf("requests: %v", made.api.Requests())
	}
}

func TestNothingOfAPersonOrOfTheCredentialIsListed(t *testing.T) {
	made := start(t, site(), nil)
	items, _ := list(t, made.adapter)
	for _, item := range items {
		text := read(t, made.adapter, item.Locator.Path)
		for _, banned := range []string{"Someone Synthetic", "someone@example.invalid", email, token, made.server.URL, "127.0.0.1", "A summary the source does not read"} {
			if strings.Contains(text, banned) || strings.Contains(item.Locator.Path, banned) || strings.Contains(item.Revision, banned) {
				t.Errorf("%s holds %q", item.Locator.Path, banned)
			}
		}
	}
}

func TestFetchWithoutAListingAsksForOneDocument(t *testing.T) {
	listed := start(t, site(), nil)
	items, _ := list(t, listed.adapter)
	for _, item := range items {
		fresh := start(t, site(), nil)
		want := read(t, listed.adapter, item.Locator.Path)
		result, err := fresh.adapter.Fetch(context.Background(), item.Locator, 1<<20)
		if err != nil || !result.OK || result.Text != want || result.Revision != item.Revision {
			t.Errorf("%s: %+v, %v", item.Locator.Path, result, err)
		}
		if count := len(fresh.api.Requests()); count != 1 || fresh.api.Count("/search") != 0 {
			t.Errorf("%s: %v", item.Locator.Path, fresh.api.Requests())
		}
	}
}

func TestFetchRefusesWhatItWouldNotList(t *testing.T) {
	for path, reason := range map[string]string{
		"issues/ORD-99.txt":                  core.ReasonNotFound,
		"issues/SEC-9.txt":                   core.ReasonPermissionDenied, // of another project
		"issues/ORD-57/comments/10001.txt":   core.ReasonNotFound,         // a comment on another issue
		"issues/ORD-42/unread-comments.txt":  core.ReasonNotFound,
		"issues/ORD-42.md":                   core.ReasonPermissionDenied,
		"issues/ORD-042.txt":                 core.ReasonPermissionDenied,
		"issues/ord-42.txt":                  core.ReasonPermissionDenied,
		"issues/ORD-42/comments/abc.txt":     core.ReasonPermissionDenied,
		"issues/ORD-42/../ORD-57.txt":        core.ReasonPermissionDenied,
		"rest/api/3/myself":                  core.ReasonPermissionDenied,
		"issues/ORD-42/comments/10001.txt/x": core.ReasonPermissionDenied,
	} {
		made := start(t, site(), nil)
		result, err := made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: path}, 1<<20)
		if err != nil || result.OK || result.Reason != reason {
			t.Errorf("%s: %+v, %v", path, result, err)
		}
	}
}

func TestAListingThatCannotBeFinished(t *testing.T) {
	t.Run("too many requests on the second page: what was listed stays, and the reason is named", func(t *testing.T) {
		api := site()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/search/jql") && r.URL.Query().Get("nextPageToken") != "" {
				w.Header().Set("Retry-After", "1847")
				w.WriteHeader(http.StatusTooManyRequests)
				return true
			}
			return false
		}
		made := start(t, api, nil)
		items, err := list(t, made.adapter)
		if core.ReasonOf(err) != core.ReasonRateLimited {
			t.Fatalf("%v", err)
		}
		paths := pathsOf(items)
		if !contains(paths, "issues/ORD-42.txt") || !contains(paths, "issues/ORD-57.txt") || contains(paths, "issues/ORD-58.txt") {
			t.Errorf("paths: %v", paths)
		}
	})

	for name, check := range map[string]struct {
		status int
		reason string
	}{
		// The search is the first thing asked. Refused, nothing of the project can be read:
		// that is the credential, not a part.
		"a credential that is refused":   {http.StatusUnauthorized, core.ReasonCredentialRefused},
		"a project that may not be read": {http.StatusForbidden, core.ReasonCredentialRefused},
		"a site that is not there":       {http.StatusNotFound, core.ReasonNotFound},
		"a server that fails":            {http.StatusInternalServerError, "adapter_error"},
	} {
		t.Run(name, func(t *testing.T) {
			api := site()
			api.Intercept = func(w http.ResponseWriter, _ *http.Request) bool {
				w.WriteHeader(check.status)
				_, _ = w.Write([]byte(`{"errorMessages": ["token=abc123"]}`))
				return true
			}
			made := start(t, api, nil)
			items, err := list(t, made.adapter)
			if core.ReasonOf(err) != check.reason || len(items) != 0 {
				t.Errorf("%v, %d items", err, len(items))
			}
			if strings.Contains(err.Error(), "abc123") || strings.Contains(err.Error(), made.server.URL) {
				t.Errorf("the error repeats what it was told: %v", err)
			}
		})
	}

	t.Run("a server that does not answer", func(t *testing.T) {
		api := site()
		release := make(chan struct{})
		defer close(release)
		api.Intercept = func(_ http.ResponseWriter, r *http.Request) bool {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return true
		}
		made := start(t, api, func(o *sourcehttp.Options) { o.Timeout = 30 * time.Millisecond })
		if _, err := list(t, made.adapter); core.ReasonOf(err) != core.ReasonTimeout {
			t.Errorf("%v", err)
		}
	})

	t.Run("a search that never says it is done", func(t *testing.T) {
		api := site()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/search/jql") {
				_, _ = w.Write([]byte(`{"issues": [], "isLast": false, "nextPageToken": "again"}`))
				return true
			}
			return false
		}
		made := start(t, api, func(o *sourcehttp.Options) { o.MaxRequests = 50 })
		if _, err := list(t, made.adapter); err == nil || made.api.Count("/search/jql") > 50 {
			t.Errorf("%v after %d requests", err, made.api.Count("/search/jql"))
		}
	})
}

func TestCommentsThatCannotBeReadAreListedAsAGap(t *testing.T) {
	api := site()
	api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/issue/ORD-42/comment") {
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		return false
	}
	made := start(t, api, nil)
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	paths := pathsOf(items)
	if !contains(paths, "issues/ORD-42/unread-comments.txt") || contains(paths, "issues/ORD-42/comments/10002.txt") || !contains(paths, "issues/ORD-57/comments/10004.txt") {
		t.Fatalf("paths: %v", paths)
	}
	for _, item := range items {
		if item.Locator.Path == "issues/ORD-42/unread-comments.txt" && item.MediaType != workitem.GapMediaType {
			t.Errorf("media type of the gap: %s", item.MediaType)
		}
	}
	same(t, "the gap", read(t, made.adapter, "issues/ORD-42/unread-comments.txt"),
		"Key: ORD-42/unread/comments\nKind: gap\nOn: ORD-42\nPart: comments\nReason: permission_denied\n")
	// The place the comments have is said not to be listed, so that what a run before read
	// there is not taken for gone.
	same(t, "what could not be listed", unlisted(t, start(t, api, nil).adapter), []string{"issues/ORD-42/comments permission_denied"})
}

func TestAServerThatStopsAnsweringEndsTheListing(t *testing.T) {
	// The comments of one issue that may not be read are a gap of it. A server that says to
	// stop for now, or does not answer, is another thing: the source cannot be read to the end,
	// the listing says so, and nothing more is asked.
	for name, check := range map[string]struct {
		answer func(w http.ResponseWriter)
		reason string
	}{
		"it says to wait an hour": {func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusTooManyRequests)
		}, core.ReasonRateLimited},
		"it does not answer": {func(http.ResponseWriter) { time.Sleep(300 * time.Millisecond) }, core.ReasonTimeout},
	} {
		api := site()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/comment") {
				check.answer(w)
				return true
			}
			return false
		}
		made := start(t, api, func(o *sourcehttp.Options) { o.Timeout = 100 * time.Millisecond })
		items, err := list(t, made.adapter)
		if core.ReasonOf(err) != check.reason {
			t.Errorf("%s: %v", name, err)
		}
		for _, path := range pathsOf(items) {
			if strings.HasSuffix(path, "/unread-comments.txt") {
				t.Errorf("%s: listed as a gap: %s", name, path)
			}
		}
		if made.api.Count("/comment") != 1 {
			t.Errorf("%s: %d requests for comments", name, made.api.Count("/comment"))
		}
	}
}

func TestOnceARunMadeAsManyRequestsAsItMayTheRestAreGapsUnasked(t *testing.T) {
	// The limit on requests is this program's, not a failure of the source. What it cuts off
	// is said, issue by issue, and what a run before read of those comments stays.
	asking := func() *fakeapi.Jira {
		api := site()
		// Every issue that has comments is asked for them, the last of the project too.
		api.EmbeddedComments = 0
		api.Issues[2].Comments = []fakeapi.JiraComment{{ID: "10005", Body: "Planned.", Updated: "2026-06-21T09:00:00.000+0000"}}
		return api
	}
	whole := start(t, asking(), nil)
	all, err := list(t, whole.adapter)
	requests := whole.api.Requests()
	if err != nil || !strings.Contains(requests[len(requests)-1], "/comment") {
		t.Fatalf("the test needs a listing that ends by asking for comments: %v, %v", err, requests)
	}
	// One request fewer than a listing needs.
	short := func(o *sourcehttp.Options) { o.MaxRequests = len(requests) - 1 }
	made := start(t, asking(), short)
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	var gaps []string
	for _, path := range pathsOf(items) {
		if strings.HasSuffix(path, "/unread-comments.txt") {
			gaps = append(gaps, path)
			if !strings.Contains(read(t, made.adapter, path), "Reason: limit") {
				t.Errorf("%s: the reason is not the limit", path)
			}
		}
	}
	places := unlisted(t, start(t, asking(), short).adapter)
	if len(gaps) != 1 || len(places) != 1 || places[0] != strings.TrimSuffix(gaps[0], "/unread-comments.txt")+"/comments limit" || len(items) >= len(all)+1 {
		t.Errorf("gaps %v, and what could not be listed: %v", gaps, places)
	}
}

func TestOptions(t *testing.T) {
	client, _ := sourcehttp.New(sourcehttp.Options{BaseURL: "https://example.invalid", Authorize: func() (http.Header, error) { return nil, nil }})
	for project, valid := range map[string]bool{
		"ORD":             true,
		"A1_B":            true,
		"ord":             false,
		"O":               false,
		"ORD-1":           false,
		`ORD" OR "x"="x`:  false,
		"ORD ORDER BY id": false,
		"":                false,
	} {
		_, err := New(Options{SourceID: sourceID, Project: project, Client: client})
		if (err == nil) != valid {
			t.Errorf("%q: %v", project, err)
		}
	}
	if _, err := New(Options{SourceID: sourceID, Project: "ORD"}); err == nil {
		t.Error("an adapter without a client was made")
	}
}

func TestTextOfADocumentTree(t *testing.T) {
	tree := `{"type":"doc","version":1,"content":[
		{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Why"}]},
		{"type":"paragraph","content":[{"type":"text","text":"Keep "},{"type":"text","text":"14","marks":[{"type":"strong"}]},{"type":"text","text":" days."},{"type":"hardBreak"},{"type":"text","text":"See "},{"type":"mention","attrs":{"id":"abc","text":"@someone"}},{"type":"text","text":" and "},{"type":"inlineCard","attrs":{"url":"https://example.invalid/ORD-57"}}]},
		{"type":"bulletList","content":[
			{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"first"}]}]},
			{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"second"}]},{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"nested"}]}]}]}]}
		]},
		{"type":"codeBlock","content":[{"type":"text","text":"retention = 14\nmulti_az = true"}]},
		{"type":"rule"},
		{"type":"table","content":[{"type":"tableRow","content":[{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"a"}]}]},{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"b"}]}]}]}]},
		{"type":"somethingNew","content":[{"type":"paragraph","content":[{"type":"text","text":"still read"}]}]}
	]}`
	same(t, "the text", textOf(json.RawMessage(tree)), strings.Join([]string{
		"Why", "", "Keep 14 days.", "See @someone and https://example.invalid/ORD-57", "",
		"- first", "- second", "  - nested", "", "retention = 14", "multi_az = true", "", "---", "", "a | b", "", "still read", "",
	}, "\n"))
	same(t, "plain text is kept", textOf(json.RawMessage(`"line one\r\nline two"`)), "line one\nline two\n")
	same(t, "nothing", textOf(json.RawMessage(`null`)), "")
	same(t, "nothing at all", textOf(nil), "")
	same(t, "not a tree", textOf(json.RawMessage(`[1, 2]`)), "")
	// A tree nested deeper than anyone writes is cut, not followed to the end.
	deep := strings.Repeat(`{"type":"blockquote","content":[`, 500) + `{"type":"text","text":"deep"}` + strings.Repeat(`]}`, 500)
	if text := textOf(json.RawMessage(deep)); strings.Contains(text, "deep") {
		t.Errorf("a tree 500 levels deep was read to the end")
	}
}

func TestReadingWithoutAListingAsksForEachDocumentOnce(t *testing.T) {
	made := start(t, site(), nil)
	var locators []core.Locator
	for round := 0; round < 3; round++ {
		for _, path := range everyPath {
			locators = append(locators, core.Locator{SourceID: sourceID, Path: path}, core.Locator{SourceID: sourceID, Path: path, Lines: &core.Lines{Start: 1, End: 1}})
		}
	}
	failures := core.MapWithConcurrency(locators, 4, func(locator core.Locator) string {
		if result, err := made.adapter.Fetch(context.Background(), locator, 1<<20); err != nil || !result.OK {
			return locator.Path
		}
		return ""
	})
	for _, failed := range failures {
		if failed != "" {
			t.Errorf("%s was not read", failed)
		}
	}
	if requests := made.api.Requests(); len(requests) != len(everyPath) {
		t.Errorf("%d requests for %d documents read %d times: %v", len(requests), len(everyPath), len(locators), requests)
	}
	for i := 0; i < 3; i++ {
		made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "issues/ORD-99.txt"}, 1<<20)
	}
	if requests := made.api.Requests(); len(requests) != len(everyPath)+1 {
		t.Errorf("%d requests after asking for what is not there", len(requests))
	}
}

func TestACredentialThatIsNoLongerAcceptedIsNotAGap(t *testing.T) {
	// Not permitted (403) for the comments of one issue is a gap of that issue. Not accepted
	// (401) is the credential: the listing ends and says so.
	api := site()
	api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/issue/ORD-42/comment") {
			w.WriteHeader(http.StatusUnauthorized)
			return true
		}
		return false
	}
	made := start(t, api, nil)
	items, err := list(t, made.adapter)
	if core.ReasonOf(err) != core.ReasonCredentialRefused {
		t.Errorf("%v", err)
	}
	if contains(pathsOf(items), "issues/ORD-42/unread-comments.txt") {
		t.Errorf("listed as a gap: %v", pathsOf(items))
	}
	fresh := site()
	fresh.Intercept = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusUnauthorized)
		return true
	}
	result, err := start(t, fresh, nil).adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "issues/ORD-42.txt"}, 1<<20)
	if err != nil || result.OK || result.Reason != core.ReasonCredentialRefused {
		t.Errorf("a document: %+v, %v", result, err)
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

func TestAListingSinceItsMarkSearchesForWhatWasUpdatedSince(t *testing.T) {
	api := site()
	api.Now = "2026-08-10T12:00:00Z"
	made := start(t, api, nil)
	listOnce := func(since *core.Listing) (core.Listing, []string) {
		before := len(api.Requests())
		listing, err := made.adapter.List(context.Background(), since, func(core.SourceItem) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		return listing, api.Requests()[before:]
	}
	first, _ := listOnce(nil)
	if first.Mark != "2026-08-10T12:00:00Z" {
		t.Fatalf("mark %q", first.Mark)
	}
	second, asked := listOnce(&first)
	if len(asked) != 1 || !strings.Contains(asked[0], "updated+%3E%3D+%222026%2F08%2F09+12%3A00%22") {
		t.Errorf("one search, a day before the mark: %v", asked)
	}
	if strings.Join(keysOf(second.Items), "\n") != strings.Join(keysOf(first.Items), "\n") {
		t.Errorf("nothing changed: %v", keysOf(second.Items))
	}

	api.Issues[2].Summary, api.Issues[2].Updated = "Document the restore drill, twice a year", "2026-08-10T13:00:00.000+0000"
	api.Issues[1].Comments = nil
	api.Issues[1].Updated = "2026-08-10T13:00:00.000+0000"
	third, _ := listOnce(&second)
	whole, err := list(t, start(t, api, nil).adapter)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(keysOf(third.Items), "\n") != strings.Join(keysOf(whole), "\n") {
		t.Errorf("what changed is what a whole listing gives:\n%v\n%v", keysOf(third.Items), keysOf(whole))
	}
}
