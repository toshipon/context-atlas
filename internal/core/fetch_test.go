package core

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

var files = map[string]string{
	"a.md": "alpha",
	"b.md": "bravo",
	"c.md": "charlie",
	"d.md": "delta",
	"e.md": "echo",
	"f.md": "foxtrot",
}

var filePaths = []string{"a.md", "b.md", "c.md", "d.md", "e.md", "f.md"}

// fakeAdapter is an in-memory source. respond overrides what a path returns.
type fakeAdapter struct {
	id      string
	network bool
	respond func(ctx context.Context, path string) (SourceFetchResult, error, bool)

	mutex     sync.Mutex
	calls     []string
	cancelled map[string]bool
	active    int
	maxActive int
}

func (a *fakeAdapter) AdapterID() string {
	if a.id != "" {
		return a.id
	}
	return "memory"
}

func (a *fakeAdapter) Capabilities() SourceCapabilities {
	return SourceCapabilities{Network: a.network}
}

func (a *fakeAdapter) Discover(_ context.Context, yield func(SourceItem) bool) error {
	for _, path := range filePaths {
		if !yield(SourceItem{Locator: Locator{SourceID: "src:repo", Path: path}, Revision: "r1", SizeBytes: -1}) {
			break
		}
	}
	return nil
}

func (a *fakeAdapter) Fetch(ctx context.Context, locator Locator, _ int) (SourceFetchResult, error) {
	a.mutex.Lock()
	a.calls = append(a.calls, locator.Path)
	a.active++
	a.maxActive = max(a.maxActive, a.active)
	a.mutex.Unlock()
	defer func() {
		a.mutex.Lock()
		a.active--
		if ctx.Err() != nil {
			if a.cancelled == nil {
				a.cancelled = map[string]bool{}
			}
			a.cancelled[locator.Path] = true
		}
		a.mutex.Unlock()
	}()
	time.Sleep(2 * time.Millisecond)
	if a.respond != nil {
		if result, err, handled := a.respond(ctx, locator.Path); handled {
			return result, err
		}
	}
	text, found := files[locator.Path]
	if !found {
		return SourceFetchResult{Reason: ReasonNotFound}, nil
	}
	return SourceFetchResult{OK: true, Text: text, Revision: "r1"}, nil
}

func always(result SourceFetchResult) func(context.Context, string) (SourceFetchResult, error, bool) {
	return func(context.Context, string) (SourceFetchResult, error, bool) { return result, nil, true }
}

func graphOfFiles(t *testing.T) *Graph {
	t.Helper()
	index := Index{Sources: []Source{testSource("src:repo"), testSource("src:other")}}
	for _, path := range filePaths {
		index.Evidence = append(index.Evidence, edit(testEvidence("ev:"+path), func(e *Evidence) {
			e.Locator = Locator{SourceID: "src:repo", Path: path}
			e.ContentHash = ContentHashOf(files[path])
		}))
	}
	index.Evidence = append(index.Evidence,
		edit(testEvidence("ev:gone"), func(e *Evidence) { e.Locator = Locator{SourceID: "src:repo", Path: "gone.md"} }),
		edit(testEvidence("ev:elsewhere"), func(e *Evidence) { e.Locator = Locator{SourceID: "src:other", Path: "x.md"} }),
	)
	return graphOf(t, index)
}

func runFetch(t *testing.T, evidenceIDs []string, adapter SourceAdapter, options FetchOptions) []string {
	t.Helper()
	outcomes, failure := FetchEvidence(context.Background(), graphOfFiles(t), evidenceIDs, map[string]SourceAdapter{"src:repo": adapter}, options)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	var out []string
	for _, outcome := range outcomes {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s %s %s", outcome.EvidenceID, outcome.Outcome, outcome.Reason, outcome.Text, outcome.Revision)))
	}
	return out
}

func TestContentHashOf(t *testing.T) {
	if got := ContentHashOf("abc"); got != "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("the published test vector gives %s", got)
	}
}

func TestFetchEvidenceOutcomes(t *testing.T) {
	same(t, "the text, when it still matches the indexed hash",
		runFetch(t, []string{"ev:a.md"}, &fakeAdapter{}, FetchOptions{}), []string{"ev:a.md fetched  alpha r1"})

	same(t, "stale, when the source text has changed",
		runFetch(t, []string{"ev:a.md"}, &fakeAdapter{respond: always(SourceFetchResult{OK: true, Text: "alpha, edited", Revision: "r2"})}, FetchOptions{}),
		[]string{"ev:a.md stale  alpha, edited r2"})

	denied := &fakeAdapter{respond: func(_ context.Context, path string) (SourceFetchResult, error, bool) {
		return SourceFetchResult{Reason: ReasonPermissionDenied}, nil, path == "b.md"
	}}
	same(t, "missing documents and permission failures",
		runFetch(t, []string{"ev:gone", "ev:b.md"}, denied, FetchOptions{}),
		[]string{"ev:gone inaccessible not_found", "ev:b.md inaccessible permission_denied"})

	failing := &fakeAdapter{respond: func(context.Context, string) (SourceFetchResult, error, bool) {
		return SourceFetchResult{}, errors.New("EACCES /Users/someone/private token=abc123"), true
	}}
	same(t, "a reason code, not the error text, when an adapter fails",
		runFetch(t, []string{"ev:a.md"}, failing, FetchOptions{}), []string{"ev:a.md inaccessible adapter_error"})

	panicking := &fakeAdapter{respond: func(context.Context, string) (SourceFetchResult, error, bool) {
		panic("EACCES /Users/someone/private token=abc123")
	}}
	same(t, "a reason code when an adapter panics",
		runFetch(t, []string{"ev:a.md"}, panicking, FetchOptions{}), []string{"ev:a.md inaccessible adapter_error"})

	for name, result := range map[string]SourceFetchResult{
		"text without a revision":   {OK: true, Text: "x"},
		"a failure with no reason":  {},
		"a reason it does not know": {Reason: "because"},
	} {
		same(t, "a malformed adapter result: "+name,
			runFetch(t, []string{"ev:a.md"}, &fakeAdapter{respond: always(result)}, FetchOptions{}), []string{"ev:a.md inaccessible adapter_error"})
	}

	for _, reason := range []string{ReasonRateLimited, ReasonTimeout} {
		same(t, "a refusal the adapter can name: "+reason,
			runFetch(t, []string{"ev:a.md"}, &fakeAdapter{respond: always(SourceFetchResult{Reason: reason})}, FetchOptions{}),
			[]string{"ev:a.md inaccessible " + reason})
	}

	same(t, "evidence it cannot route to an adapter",
		runFetch(t, []string{"ev:elsewhere", "ev:nope"}, &fakeAdapter{}, FetchOptions{}),
		[]string{"ev:elsewhere inaccessible no_adapter", "ev:nope inaccessible unknown_evidence"})
}

func TestFetchEvidenceBounds(t *testing.T) {
	var all []string
	for _, path := range filePaths {
		all = append(all, "ev:"+path)
	}

	adapter := &fakeAdapter{}
	outcomes := runFetch(t, append(append([]string{}, all...), "ev:a.md"), adapter, FetchOptions{Limits: limits("maxDocuments", 2)})
	same(t, "at most maxDocuments, the rest skipped", outcomes, []string{
		"ev:a.md fetched  alpha r1", "ev:b.md fetched  bravo r1",
		"ev:c.md skipped max_documents", "ev:d.md skipped max_documents", "ev:e.md skipped max_documents", "ev:f.md skipped max_documents",
	})
	sort.Strings(adapter.calls)
	same(t, "the adapter is not called for what is skipped", adapter.calls, []string{"a.md", "b.md"})

	for _, concurrency := range []int{1, 2, 4} {
		adapter := &fakeAdapter{}
		for _, outcome := range runFetch(t, all, adapter, FetchOptions{Limits: limits("concurrency", concurrency)}) {
			if !strings.Contains(outcome, " fetched ") {
				t.Errorf("concurrency %d: %s", concurrency, outcome)
			}
		}
		if adapter.maxActive > concurrency || adapter.maxActive < 1 {
			t.Errorf("%d fetches ran at once with a concurrency of %d", adapter.maxActive, concurrency)
		}
	}

	hanging := &fakeAdapter{respond: func(ctx context.Context, path string) (SourceFetchResult, error, bool) {
		if path != "a.md" {
			return SourceFetchResult{}, nil, false
		}
		<-ctx.Done()
		return SourceFetchResult{}, ctx.Err(), true
	}}
	same(t, "gives up on a fetch that exceeds the timeout",
		runFetch(t, []string{"ev:a.md", "ev:b.md"}, hanging, FetchOptions{Limits: limits("timeoutMs", 20)}),
		[]string{"ev:a.md inaccessible timeout", "ev:b.md fetched  bravo r1"})
	time.Sleep(5 * time.Millisecond)
	hanging.mutex.Lock()
	if !hanging.cancelled["a.md"] || hanging.cancelled["b.md"] {
		t.Errorf("the fetch that timed out was not told to stop, or another was: %v", hanging.cancelled)
	}
	hanging.mutex.Unlock()

	same(t, "refuses documents larger than maxBytesPerDocument, in UTF-8 bytes",
		runFetch(t, []string{"ev:a.md"}, &fakeAdapter{respond: always(SourceFetchResult{OK: true, Text: "ééé", Revision: "r1"})}, FetchOptions{Limits: limits("maxBytesPerDocument", 5)}),
		[]string{"ev:a.md inaccessible too_large"})

	for _, tooMuch := range []jsonx.Object{limits("maxDocuments", 101), limits("concurrency", 17), limits("timeoutMs", 120_001), limits("maxBytesPerDocument", 0)} {
		if _, failure := FetchEvidence(context.Background(), graphOfFiles(t), all, nil, FetchOptions{Limits: tooMuch}); failure == nil || failure.Code != "invalid_request" {
			t.Errorf("limits %v are accepted", tooMuch)
		}
	}
}

func TestFetchEvidenceNetworkAuthorization(t *testing.T) {
	adapter := &fakeAdapter{network: true}
	same(t, "a network adapter is not called unless the caller allows it",
		runFetch(t, []string{"ev:a.md"}, adapter, FetchOptions{}), []string{"ev:a.md inaccessible network_not_authorized"})
	if len(adapter.calls) != 0 {
		t.Errorf("the adapter was called: %v", adapter.calls)
	}
	same(t, "allowed", runFetch(t, []string{"ev:a.md"}, adapter, FetchOptions{AllowNetwork: true}), []string{"ev:a.md fetched  alpha r1"})
}

type searchingAdapter struct{ fakeAdapter }

func (*searchingAdapter) Search(context.Context, string, int) ([]SourceItem, error) { return nil, nil }

type claimsSearch struct{ fakeAdapter }

func (*claimsSearch) Capabilities() SourceCapabilities { return SourceCapabilities{Search: true} }

func TestCheckSourceAdapter(t *testing.T) {
	if problems := CheckSourceAdapter(&fakeAdapter{}); len(problems) != 0 {
		t.Errorf("a consistent adapter: %v", problems)
	}
	for name, adapter := range map[string]SourceAdapter{
		"claims a capability it does not implement": &claimsSearch{},
		"implements a capability it does not claim": &searchingAdapter{},
		"an ID that is not one":                     &fakeAdapter{id: "not an id"},
	} {
		if problems := CheckSourceAdapter(adapter); len(problems) != 1 {
			t.Errorf("%s: %v", name, problems)
		}
	}
}

func TestReasonOf(t *testing.T) {
	for _, reason := range []string{ReasonNotFound, ReasonPermissionDenied, ReasonRateLimited, ReasonTimeout} {
		same(t, reason, ReasonOf(&SourceError{Reason: reason}), reason)
		same(t, reason+", wrapped", ReasonOf(fmt.Errorf("listing: %w", &SourceError{Reason: reason})), reason)
	}
	same(t, "a reason it does not know", ReasonOf(&SourceError{Reason: "token=abc123"}), "adapter_error")
	same(t, "any other error", ReasonOf(errors.New("EACCES /Users/someone/private")), "adapter_error")
	if text := (&SourceError{Reason: "token=abc123"}).Error(); strings.Contains(text, "abc123") {
		t.Errorf("the text of the error repeats what it was given: %s", text)
	}
}

// Evidence the index holds no hash of is read, and is said neither to be as it was nor to have
// changed.
func TestEvidenceWithoutAHashIsNotVerified(t *testing.T) {
	graph := graphOfFiles(t)
	record := graph.Evidence("ev:a.md").Record
	record.ContentHash = ""
	outcomes, failure := FetchEvidence(context.Background(), graph, []string{record.ID}, map[string]SourceAdapter{record.Locator.SourceID: &fakeAdapter{}}, FetchOptions{AllowNetwork: true})
	if failure != nil || len(outcomes) != 1 {
		t.Fatal(failure, outcomes)
	}
	same(t, "outcome", outcomes[0].Outcome, OutcomeUnverifiable)
}

// The tag that is kept of an item whose text may hold a secret is no hash of it.
func TestKeptTag(t *testing.T) {
	same(t, "a hash", SourceItem{Revision: "2026-02-12T09:00:00Z", ContentTag: ContentHashOf("text")}.KeptTag(), "as-of:2026-02-12T09:00:00Z")
	same(t, "a size and a time", SourceItem{Revision: "r1", ContentTag: "12-1796950669"}.KeptTag(), "12-1796950669")
	same(t, "none", SourceItem{Revision: "r1"}.KeptTag(), "")
}
