package sourcegithub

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
	sourceID = "src:tracker"
	token    = "synthetic-token-not-a-real-one"
	shaOne   = "1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d"
	shaTwo   = "2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d1a"
)

// A made-up repository: two issues and two changes, with comments and commits.
func repository() *fakeapi.GitHub {
	return &fakeapi.GitHub{
		Repository: "acme/orders",
		Token:      token,
		Issues: []fakeapi.Issue{
			{
				Number: 1, Title: "Backups are kept for 7 days only", State: "closed", Labels: []string{"compliance", "database"},
				Updated: "2026-02-03T10:00:00Z", Body: "The policy asks for 14.\r\nSee #3.\r\n",
				Comments: []fakeapi.Comment{
					{ID: 101, Body: "Agreed, 14 it is.", Updated: "2026-02-04T09:00:00Z"},
					{ID: 104, Body: "Done in #3.", Updated: "2026-02-10T09:00:00Z"},
				},
			},
			{Number: 2, Title: "Raise retention to 35 days", State: "open", Updated: "2026-06-18T08:00:00Z"},
			{
				Number: 3, Title: "Keep backups for 14 days", State: "closed", Pull: true, Merged: true,
				Updated: "2026-02-10T09:30:00Z", Body: "Closes #1.\n",
				Comments: []fakeapi.Comment{
					{ID: 102, Body: "Why not a variable?", Updated: "2026-02-08T09:00:00Z", Review: true},
					{ID: 103, Body: "Looks right.", Updated: "2026-02-09T09:00:00Z"},
				},
				Commits: []fakeapi.Commit{{SHA: shaOne, Message: "Keep backups for 14 days\n\nPer the policy."}, {SHA: shaTwo, Message: "Use a variable"}},
			},
			{Number: 4, Title: "Draft: multi-AZ", State: "open", Pull: true, Updated: "2026-07-01T00:00:00Z", Commits: []fakeapi.Commit{{SHA: shaTwo, Message: "Use a variable"}}},
		},
	}
}

type setup struct {
	api     *fakeapi.GitHub
	server  *httptest.Server
	adapter *Adapter
}

func start(t *testing.T, api *fakeapi.GitHub, change func(*sourcehttp.Options)) setup {
	t.Helper()
	return startRemembering(t, api, change, nil)
}

// startRemembering starts an adapter that is told what a run before listed.
func startRemembering(t *testing.T, api *fakeapi.GitHub, change func(*sourcehttp.Options), remembered []Remembered) setup {
	t.Helper()
	server := httptest.NewServer(api)
	t.Cleanup(server.Close)
	options := sourcehttp.Options{
		BaseURL:   server.URL,
		Authorize: func() (http.Header, error) { return http.Header{"Authorization": {"Bearer " + token}}, nil },
		Sleep:     func(context.Context, time.Duration) error { return nil },
	}
	if change != nil {
		change(&options)
	}
	client, err := sourcehttp.New(options)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := New(Options{SourceID: sourceID, Repository: api.Repository, Client: client, PageSize: 2, Remembered: func() []Remembered { return remembered }})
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

var everyPath = []string{
	"issues/1.md", "issues/1/comments/101.md", "issues/1/comments/104.md", "issues/2.md",
	"pulls/3.md", "pulls/3/comments/103.md", "pulls/3/commits/" + shaOne + ".md", "pulls/3/commits/" + shaTwo + ".md", "pulls/3/reviews/102.md",
	"pulls/4.md", "pulls/4/commits/" + shaTwo + ".md",
}

func TestDiscoverListsIssuesChangesCommentsAndCommits(t *testing.T) {
	made := start(t, repository(), nil)
	if problems := core.CheckSourceAdapter(made.adapter); len(problems) != 0 || !made.adapter.Capabilities().Network || made.adapter.AdapterID() != "github" {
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
	same(t, "media type of an issue", byPath["issues/1.md"].MediaType, workitem.ItemMediaType)
	same(t, "media type of a comment", byPath["issues/1/comments/101.md"].MediaType, workitem.CommentMediaType)
	same(t, "media type of a review comment", byPath["pulls/3/reviews/102.md"].MediaType, workitem.CommentMediaType)
	same(t, "media type of a commit", byPath["pulls/3/commits/"+shaOne+".md"].MediaType, workitem.CommitMediaType)
	same(t, "revision of an issue", byPath["issues/1.md"].Revision, "2026-02-03T10:00:00Z")
	same(t, "revision of a commit", byPath["pulls/3/commits/"+shaOne+".md"].Revision, shaOne)

	same(t, "an issue", read(t, made.adapter, "issues/1.md"), strings.Join([]string{
		"Key: acme/orders#1", "Kind: issue", "Title: Backups are kept for 7 days only", "State: closed", "Labels: compliance, database",
		"", "The policy asks for 14.", "See #3.", "",
	}, "\n"))
	same(t, "an issue without a body", read(t, made.adapter, "issues/2.md"),
		"Key: acme/orders#2\nKind: issue\nTitle: Raise retention to 35 days\nState: open\n")
	same(t, "a merged change", read(t, made.adapter, "pulls/3.md"),
		"Key: acme/orders#3\nKind: change\nTitle: Keep backups for 14 days\nState: merged\n\nCloses #1.\n")
	same(t, "a comment", read(t, made.adapter, "issues/1/comments/101.md"), "Agreed, 14 it is.\n")
	same(t, "a commit", read(t, made.adapter, "pulls/3/commits/"+shaOne+".md"), "Keep backups for 14 days\n\nPer the policy.\n")

	// Listing is paged, two to a page here, and every request reads.
	if made.api.Count("/issues?") != 2 || made.api.Count("/issues/comments?") != 2 || made.api.Count("/pulls/comments?") != 1 || made.api.Count("/commits?") != 2 {
		t.Errorf("requests: %v", made.api.Requests())
	}
	for _, request := range made.api.Requests() {
		if !strings.HasPrefix(request, "GET /repos/acme/orders/") {
			t.Errorf("asked %s", request)
		}
	}
	// Reading what was listed costs no further request.
	before := len(made.api.Requests())
	read(t, made.adapter, "pulls/3.md")
	if len(made.api.Requests()) != before {
		t.Error("a listed document was requested again")
	}

	result, err := made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "issues/1.md", Lines: &core.Lines{Start: 7, End: 8}}, 1<<20)
	if err != nil || result.Text != "The policy asks for 14.\nSee #3." || result.Revision != "2026-02-03T10:00:00Z" {
		t.Errorf("lines: %+v %v", result, err)
	}
}

func TestNothingOfAPersonOrOfTheCredentialIsListed(t *testing.T) {
	made := start(t, repository(), nil)
	items, _ := list(t, made.adapter)
	for _, item := range items {
		text := read(t, made.adapter, item.Locator.Path)
		for _, banned := range []string{"someone-synthetic", "Someone Synthetic", token, made.server.URL, "127.0.0.1"} {
			if strings.Contains(text, banned) || strings.Contains(item.Locator.Path, banned) || strings.Contains(item.Revision, banned) {
				t.Errorf("%s holds %q", item.Locator.Path, banned)
			}
		}
	}
}

func TestFetchWithoutAListingAsksForOneDocument(t *testing.T) {
	listed := start(t, repository(), nil)
	items, _ := list(t, listed.adapter)
	for _, item := range items {
		fresh := start(t, repository(), nil)
		want := read(t, listed.adapter, item.Locator.Path)
		result, err := fresh.adapter.Fetch(context.Background(), item.Locator, 1<<20)
		if err != nil || !result.OK || result.Text != want || result.Revision != item.Revision {
			t.Errorf("%s: %+v, %v", item.Locator.Path, result, err)
		}
		if count := len(fresh.api.Requests()); count == 0 || count > 3 {
			t.Errorf("%s: %d requests", item.Locator.Path, count)
		}
		if fresh.api.Count("/issues?") != 0 {
			t.Errorf("%s: the whole repository was listed for one document", item.Locator.Path)
		}
	}
}

func TestFetchRefusesWhatItWouldNotList(t *testing.T) {
	for path, reason := range map[string]string{
		"issues/9.md":                                  core.ReasonNotFound,
		"issues/3.md":                                  core.ReasonNotFound, // a change, not an issue
		"pulls/1.md":                                   core.ReasonNotFound, // an issue, not a change
		"issues/2/comments/101.md":                     core.ReasonNotFound, // a comment on another issue
		"pulls/3/comments/102.md":                      core.ReasonNotFound, // a review comment, not one of the conversation
		"pulls/4/commits/" + shaOne + ".md":            core.ReasonNotFound, // a commit of another change
		"issues/1.txt":                                 core.ReasonPermissionDenied,
		"README.md":                                    core.ReasonPermissionDenied,
		"issues/1/../2.md":                             core.ReasonPermissionDenied,
		"repos/other/repo/issues/1.md":                 core.ReasonPermissionDenied,
		"issues/1/comments/101.md/extra":               core.ReasonPermissionDenied,
		"pulls/3/commits/not-a-sha.md":                 core.ReasonPermissionDenied,
		"issues/00000000000000000000000001.md":         core.ReasonPermissionDenied,
		"pulls/3/unread-commits.md":                    core.ReasonNotFound,
		"issues/1/comments/999999999999999.md":         core.ReasonNotFound,
		"issues/1/comments/99999999999999999999999.md": core.ReasonPermissionDenied,
	} {
		made := start(t, repository(), nil)
		result, err := made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: path}, 1<<20)
		if err != nil || result.OK || result.Reason != reason {
			t.Errorf("%s: %+v, %v", path, result, err)
		}
	}
	made := start(t, repository(), nil)
	result, _ := made.adapter.Fetch(context.Background(), core.Locator{SourceID: "src:other", Path: "issues/1.md"}, 1<<20)
	if result.OK || result.Reason != core.ReasonPermissionDenied || len(made.api.Requests()) != 0 {
		t.Errorf("a locator of another source: %+v", result)
	}
}

func TestAListingThatCannotBeFinished(t *testing.T) {
	t.Run("a rate limit on the second page: what was listed stays, and the reason is named", func(t *testing.T) {
		api := repository()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/issues") && r.URL.Query().Get("page") == "2" {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", "99999999999")
				w.WriteHeader(http.StatusForbidden)
				return true
			}
			return false
		}
		made := start(t, api, nil)
		items, err := list(t, made.adapter)
		if core.ReasonOf(err) != core.ReasonRateLimited {
			t.Fatalf("%v", err)
		}
		same(t, "what was listed", pathsOf(items), []string{"issues/1.md", "issues/2.md"})
		// It does not go on asking a server that said to stop.
		if made.api.Count("/comments") != 0 || made.api.Count("/commits") != 0 {
			t.Errorf("requests after the refusal: %v", made.api.Requests())
		}
	})

	for name, check := range map[string]struct {
		status int
		reason string
	}{
		// The list of items is the first thing asked. Refused, nothing of the repository can be
		// read: that is the credential, not a part. "Not found" is what the service answers for
		// a repository the credential may not see.
		"a credential that is refused":      {http.StatusUnauthorized, core.ReasonCredentialRefused},
		"a repository that cannot be seen":  {http.StatusNotFound, core.ReasonCredentialRefused},
		"a repository that may not be read": {http.StatusForbidden, core.ReasonCredentialRefused},
		"a server that fails":               {http.StatusInternalServerError, "adapter_error"},
	} {
		t.Run(name, func(t *testing.T) {
			api := repository()
			api.Intercept = func(w http.ResponseWriter, _ *http.Request) bool {
				w.WriteHeader(check.status)
				_, _ = w.Write([]byte(`{"message": "token=abc123"}`))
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
		api := repository()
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

	t.Run("comments that cannot be listed for now: the items stay, and the reason is named", func(t *testing.T) {
		api := repository()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/issues/comments") && r.URL.Query().Get("page") == "2" {
				w.Header().Set("Retry-After", "3600")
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
		// A list of comments is read whole or not at all: half of it would be a count that is
		// wrong.
		same(t, "what was listed", pathsOf(items), []string{"issues/1.md", "issues/2.md", "pulls/3.md", "pulls/4.md"})
		if made.api.Count("/pulls/") != 0 {
			t.Errorf("requests after the refusal: %v", made.api.Requests())
		}
	})
}

func TestCommentsTheCredentialMayNotReadAreGapsOfEveryItem(t *testing.T) {
	// A credential may read a repository and not all of it. What it may not read is a gap of
	// each item it belongs to; the rest is read, and the source is not marked as unreadable.
	textOf := func(made setup, path string) string { return read(t, made.adapter, path) }
	t.Run("the comments of conversations", func(t *testing.T) {
		api := repository()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/issues/comments") {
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
		same(t, "what is listed", pathsOf(items), []string{
			"issues/1.md", "issues/1/unread-comments.md", "issues/2.md", "issues/2/unread-comments.md",
			"pulls/3.md", "pulls/3/commits/" + shaOne + ".md", "pulls/3/commits/" + shaTwo + ".md", "pulls/3/reviews/102.md", "pulls/3/unread-comments.md",
			"pulls/4.md", "pulls/4/commits/" + shaTwo + ".md", "pulls/4/unread-comments.md",
		})
		same(t, "the gap", textOf(made, "pulls/3/unread-comments.md"),
			"Key: acme/orders#3/unread/comments\nKind: gap\nOn: acme/orders#3\nPart: comments\nReason: permission_denied\n")
		// Each place comments have is said not to be listed, so that what a run before read
		// there is not taken for gone.
		same(t, "what could not be listed", unlisted(t, start(t, api, nil).adapter), []string{
			"issues/1/comments permission_denied", "issues/2/comments permission_denied", "pulls/3/comments permission_denied", "pulls/4/comments permission_denied",
		})
		for _, item := range items {
			if strings.Contains(item.Locator.Path, "/unread-") && item.MediaType != workitem.GapMediaType {
				t.Errorf("%s has the media type %s", item.Locator.Path, item.MediaType)
			}
		}
	})
	t.Run("the comments on the lines of pull requests, with an answer that says the repository is not there", func(t *testing.T) {
		api := repository()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/pulls/comments") {
				w.WriteHeader(http.StatusNotFound)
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
		for _, expected := range []string{"issues/1/comments/101.md", "pulls/3/comments/103.md", "pulls/3/unread-reviews.md", "pulls/4/unread-reviews.md", "pulls/4/commits/" + shaTwo + ".md"} {
			if !contains(paths, expected) {
				t.Errorf("%s is not listed: %v", expected, paths)
			}
		}
		if contains(paths, "pulls/3/reviews/102.md") || contains(paths, "issues/1/unread-reviews.md") {
			t.Errorf("paths: %v", paths)
		}
		same(t, "the gap", textOf(made, "pulls/4/unread-reviews.md"),
			"Key: acme/orders#4/unread/review-comments\nKind: gap\nOn: acme/orders#4\nPart: review comments\nReason: not_found\n")
	})
}

func contains(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

func TestAPartThatCannotBeReadIsListedAsAGap(t *testing.T) {
	api := repository()
	api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/pulls/3/commits") {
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
	if !contains(paths, "pulls/3/unread-commits.md") || contains(paths, "pulls/3/commits/"+shaOne+".md") || !contains(paths, "pulls/4/commits/"+shaTwo+".md") {
		t.Fatalf("paths: %v", paths)
	}
	var gap core.SourceItem
	for _, item := range items {
		if item.Locator.Path == "pulls/3/unread-commits.md" {
			gap = item
		}
	}
	same(t, "media type of the gap", gap.MediaType, workitem.GapMediaType)
	same(t, "the gap", read(t, made.adapter, "pulls/3/unread-commits.md"),
		"Key: acme/orders#3/unread/commits\nKind: gap\nOn: acme/orders#3\nPart: commits\nReason: permission_denied\n")
	// The place the commits have is said not to be listed, so that what a run before read
	// there is not taken for gone.
	same(t, "what could not be listed", unlisted(t, start(t, api, nil).adapter), []string{"pulls/3/commits permission_denied"})
}

func TestAServerThatStopsAnsweringEndsTheListing(t *testing.T) {
	// The commits of one pull request that may not be read are a gap of it. A server that says
	// to stop for now, or does not answer, is another thing: the source cannot be read to the
	// end, the listing says so, and nothing more is asked.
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
		api := repository()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, "/commits") {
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
		if paths := pathsOf(items); contains(paths, "pulls/3/unread-commits.md") || contains(paths, "pulls/4/unread-commits.md") {
			t.Errorf("%s: listed as gaps: %v", name, paths)
		}
		if made.api.Count("/commits") != 1 {
			t.Errorf("%s: %d requests for commits", name, made.api.Count("/commits"))
		}
	}
}

func TestOnceARunMadeAsManyRequestsAsItMayTheRestAreGapsUnasked(t *testing.T) {
	// The limit on requests is this program's, not a failure of the source. What it cuts off
	// is said, item by item, and what a run before read of those parts stays.
	whole := start(t, repository(), nil)
	if _, err := list(t, whole.adapter); err != nil {
		t.Fatal(err)
	}
	// One request fewer than a listing needs: the last one, for the commits of a pull request.
	made := start(t, repository(), func(o *sourcehttp.Options) { o.MaxRequests = len(whole.api.Requests()) - 1 })
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	paths := pathsOf(items)
	if !contains(paths, "pulls/3/commits/"+shaOne+".md") || !contains(paths, "pulls/4/unread-commits.md") {
		t.Fatalf("paths: %v", paths)
	}
	if !strings.Contains(read(t, made.adapter, "pulls/4/unread-commits.md"), "Reason: limit") {
		t.Error("the reason is not the limit")
	}
	if made.api.Count("/commits") != 1 {
		t.Errorf("%d requests for commits", made.api.Count("/commits"))
	}
	same(t, "what could not be listed", unlisted(t, start(t, repository(), func(o *sourcehttp.Options) { o.MaxRequests = len(whole.api.Requests()) - 1 }).adapter), []string{"pulls/4/commits limit"})
}

func TestListingStopsWhenToldTo(t *testing.T) {
	made := start(t, repository(), nil)
	count := 0
	err := made.adapter.Discover(context.Background(), func(core.SourceItem) bool {
		count++
		return count < 3
	})
	if err != nil || count != 3 {
		t.Errorf("%d items, %v", count, err)
	}
}

func TestOptions(t *testing.T) {
	client, _ := sourcehttp.New(sourcehttp.Options{BaseURL: "https://api.example.invalid", Authorize: func() (http.Header, error) { return nil, nil }})
	for repository, valid := range map[string]bool{
		"acme/orders":          true,
		"Acme-Co/orders.api_2": true,
		"acme":                 false,
		"acme/orders/extra":    false,
		"acme/..":              false,
		"../orders":            false,
		"acme/orders?x=1":      false,
		"acme /orders":         false,
		"":                     false,
	} {
		_, err := New(Options{SourceID: sourceID, Repository: repository, Client: client})
		if (err == nil) != valid {
			t.Errorf("%q: %v", repository, err)
		}
	}
	if _, err := New(Options{SourceID: sourceID, Repository: "acme/orders"}); err == nil {
		t.Error("an adapter without a client was made")
	}
	if _, err := New(Options{SourceID: "not an id", Repository: "acme/orders", Client: client}); err == nil {
		t.Error("an adapter with an invalid source ID was made")
	}
}

func TestReadingWithoutAListingAsksForEachDocumentOnce(t *testing.T) {
	// Checking an index reads every evidence record: many of one document, several at a time.
	// Each document is asked for once, and the commits of a pull request with one request for
	// all of them.
	made := start(t, repository(), nil)
	var locators []core.Locator
	for round := 0; round < 3; round++ {
		for _, path := range everyPath {
			locators = append(locators, core.Locator{SourceID: sourceID, Path: path}, core.Locator{SourceID: sourceID, Path: path, Lines: &core.Lines{Start: 1, End: 1}})
		}
	}
	listed := start(t, repository(), nil)
	list(t, listed.adapter)
	failures := core.MapWithConcurrency(locators, 4, func(locator core.Locator) string {
		result, err := made.adapter.Fetch(context.Background(), locator, 1<<20)
		want, _ := listed.adapter.Fetch(context.Background(), locator, 1<<20)
		if err != nil || !result.OK || result.Text != want.Text || result.Revision != want.Revision {
			return locator.Path
		}
		return ""
	})
	for _, failed := range failures {
		if failed != "" {
			t.Errorf("%s was not read as a listing reads it", failed)
		}
	}
	// Four items, three comments, one review comment, and the commits of two pull requests.
	if requests := made.api.Requests(); len(requests) != 10 {
		t.Errorf("%d requests for %d documents read %d times: %v", len(requests), len(everyPath), len(locators), requests)
	}
	// A document that is not there is not asked for again either.
	for i := 0; i < 3; i++ {
		made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "issues/9.md"}, 1<<20)
		made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "pulls/4/commits/" + shaOne + ".md"}, 1<<20)
	}
	if requests := made.api.Requests(); len(requests) != 11 {
		t.Errorf("%d requests after asking for what is not there: %v", len(requests), requests[10:])
	}
}

// rememberedOf is what a run keeps of a listing: the path, the size and the hash of each
// document.
func rememberedOf(t *testing.T, made setup) ([]core.SourceItem, []Remembered) {
	t.Helper()
	items, err := list(t, made.adapter)
	if err != nil {
		t.Fatal(err)
	}
	var remembered []Remembered
	for _, item := range items {
		remembered = append(remembered, Remembered{Path: item.Locator.Path, SizeBytes: item.SizeBytes, ContentHash: core.ContentHashOf(read(t, made.adapter, item.Locator.Path))})
	}
	return items, remembered
}

func byPath(items []core.SourceItem) map[string]core.SourceItem {
	out := map[string]core.SourceItem{}
	for _, item := range items {
		out[item.Locator.Path] = item
	}
	return out
}

func TestTheCommitsOfAMergedPullRequestAreNotAskedForAgain(t *testing.T) {
	// The commits of a pull request that is merged do not change. When a run before listed
	// them, and the pull request reads as it did then, they are listed again from what was
	// kept, with the commit ID as the word that they are unchanged, and nothing is asked.
	first := start(t, repository(), nil)
	items, remembered := rememberedOf(t, first)
	// A commit is tagged by its ID; every other document, whose text is in hand, by the hash of
	// that text (ADR 0078).
	for path, item := range byPath(items) {
		isCommit := item.MediaType == workitem.CommitMediaType
		if (isCommit && item.ContentTag != item.Revision) || (!isCommit && item.ContentTag != core.ContentHashOf(read(t, first.adapter, path))) {
			t.Errorf("%s has the tag %q", path, item.ContentTag)
		}
	}

	second := startRemembering(t, repository(), nil, remembered)
	again, err := list(t, second.adapter)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "what is listed", byPath(again), byPath(items))
	// Pull request 3 is merged, 4 is not.
	if second.api.Count("/pulls/3/commits") != 0 || second.api.Count("/pulls/4/commits") != 1 {
		t.Errorf("requests: %v", second.api.Requests())
	}
	// What was not asked for can still be read: one request brings every commit of the pull request.
	same(t, "a commit read after all", read(t, second.adapter, "pulls/3/commits/"+shaOne+".md"), "Keep backups for 14 days\n\nPer the policy.\n")
	read(t, second.adapter, "pulls/3/commits/"+shaTwo+".md")
	if second.api.Count("/pulls/3/commits") != 1 {
		t.Errorf("requests: %v", second.api.Requests())
	}

	for name, change := range map[string]func(api *fakeapi.GitHub, remembered []Remembered) []Remembered{
		"a pull request that reads otherwise now": func(api *fakeapi.GitHub, remembered []Remembered) []Remembered {
			api.Issues[2].Title += ", and more"
			return remembered
		},
		"a pull request that was not merged when it was listed": func(api *fakeapi.GitHub, _ []Remembered) []Remembered {
			open := repository()
			open.Issues[2].Merged = false
			_, before := rememberedOf(t, start(t, open, nil))
			return before
		},
		"a pull request of which no commit was kept": func(_ *fakeapi.GitHub, remembered []Remembered) []Remembered {
			var without []Remembered
			for _, kept := range remembered {
				if !strings.Contains(kept.Path, "/commits/") {
					without = append(without, kept)
				}
			}
			return without
		},
		"nothing kept at all": func(*fakeapi.GitHub, []Remembered) []Remembered { return nil },
	} {
		api := repository()
		made := startRemembering(t, api, nil, change(api, remembered))
		listed, err := list(t, made.adapter)
		if err != nil || made.api.Count("/pulls/3/commits") != 1 {
			t.Errorf("%s: %d requests for its commits, %v", name, made.api.Count("/pulls/3/commits"), err)
		}
		if !contains(pathsOf(listed), "pulls/3/commits/"+shaOne+".md") {
			t.Errorf("%s: the commits are not listed", name)
		}
	}
}

func TestACredentialThatIsNoLongerAcceptedIsNotAGap(t *testing.T) {
	// Not permitted (403) for one list is a gap. Not accepted (401) is the credential: whatever
	// was being asked for, the listing ends and says so, so that a run does not build an index
	// of the half it got.
	for name, suffix := range map[string]string{
		"the comments of conversations":   "/issues/comments",
		"the comments on lines":           "/pulls/comments",
		"the commits of one pull request": "/pulls/3/commits",
		"the second page of the items":    "/issues",
	} {
		api := repository()
		api.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
			if strings.HasSuffix(r.URL.Path, suffix) && (suffix != "/issues" || r.URL.Query().Get("page") == "2") {
				w.WriteHeader(http.StatusUnauthorized)
				return true
			}
			return false
		}
		made := start(t, api, nil)
		items, err := list(t, made.adapter)
		if core.ReasonOf(err) != core.ReasonCredentialRefused {
			t.Errorf("%s: %v", name, err)
		}
		for _, item := range items {
			if item.MediaType == workitem.GapMediaType {
				t.Errorf("%s: listed as a gap: %s", name, item.Locator.Path)
			}
		}
	}
	// And a document that is read outside a listing says the same.
	api := repository()
	api.Intercept = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusUnauthorized)
		return true
	}
	made := start(t, api, nil)
	result, err := made.adapter.Fetch(context.Background(), core.Locator{SourceID: sourceID, Path: "issues/1.md"}, 1<<20)
	if err != nil || result.OK || result.Reason != core.ReasonCredentialRefused {
		t.Errorf("a document: %+v, %v", result, err)
	}
}

// listSince lists with the mark of a listing before, and returns what was asked for.
func listSince(t *testing.T, made setup, since *core.Listing) (core.Listing, []string) {
	t.Helper()
	before := len(made.api.Requests())
	var yielded []core.SourceItem
	listing, err := made.adapter.List(context.Background(), since, func(item core.SourceItem) bool {
		yielded = append(yielded, item)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(keysOf(yielded), keysOf(listing.Items)) {
		t.Fatalf("yielded %v, returned %v", keysOf(yielded), keysOf(listing.Items))
	}
	return listing, made.api.Requests()[before:]
}

func keysOf(items []core.SourceItem) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.Locator.Path+" "+item.Revision+" "+item.ContentTag+" "+item.Unlisted)
	}
	sort.Strings(out)
	return out
}

func TestAListingSinceItsMarkAsksForWhatChangedSinceThen(t *testing.T) {
	api := repository()
	api.Now = "2026-08-01T00:00:00Z"
	made := start(t, api, nil)
	first, _ := listSince(t, made, nil)
	if first.Mark != "2026-08-01T00:00:00Z" {
		t.Fatalf("the mark is when the server answered first: %q", first.Mark)
	}

	api.Now = "2026-08-02T00:00:00Z"
	second, asked := listSince(t, made, &first)
	if !reflect.DeepEqual(keysOf(second.Items), keysOf(first.Items)) {
		t.Fatalf("nothing changed: %v", keysOf(second.Items))
	}
	if len(asked) != 3 || second.Mark != "2026-08-02T00:00:00Z" {
		t.Errorf("asked %v, mark %q", asked, second.Mark)
	}
	for _, request := range asked {
		if !strings.Contains(request, "since=2026-08-01T00%3A00%3A00Z") {
			t.Errorf("asked without since: %s", request)
		}
	}

	// A comment on the issue, and a commit pushed to the draft pull request.
	api.Issues[1].Comments = append(api.Issues[1].Comments, fakeapi.Comment{ID: 105, Body: "35 is too many.", Updated: "2026-08-03T00:00:00Z"})
	api.Issues[1].Updated = "2026-08-03T00:00:00Z"
	api.Issues[3].Commits = []fakeapi.Commit{{SHA: shaOne, Message: "Keep backups for 14 days\n\nPer the policy."}}
	api.Issues[3].Updated = "2026-08-03T00:00:00Z"
	api.Now = "2026-08-04T00:00:00Z"
	third, asked := listSince(t, made, &second)
	if !strings.Contains(strings.Join(asked, "\n"), "pulls/4/commits") || strings.Contains(strings.Join(asked, "\n"), "pulls/3/commits") {
		t.Errorf("only the pull request that changed has its commits asked for: %v", asked)
	}
	whole, _ := list(t, start(t, api, nil).adapter)
	var documents []core.SourceItem
	for _, item := range third.Items {
		if item.Unlisted == "" {
			documents = append(documents, item)
		}
	}
	if !reflect.DeepEqual(keysOf(documents), keysOf(whole)) {
		t.Errorf("what changed since is what a whole listing gives:\n%v\n%v", keysOf(documents), keysOf(whole))
	}
	if !strings.Contains(read(t, made.adapter, "issues/2/comments/105.md"), "35 is too many.") {
		t.Error("the new comment reads")
	}
}
