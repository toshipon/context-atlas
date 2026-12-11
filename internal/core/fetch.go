package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/schema"
)

// FetchLimitsSchema gives every limit a default and a hard maximum, as in retrieval.
var FetchLimitsSchema = schema.Object(
	schema.Field{Key: "maxDocuments", Schema: schema.Default(schema.Int().Min(1).Max(100), 10.0)},
	schema.Field{Key: "concurrency", Schema: schema.Default(schema.Int().Min(1).Max(16), 4.0)},
	// Per document.
	schema.Field{Key: "timeoutMs", Schema: schema.Default(schema.Int().Min(1).Max(120_000), 10_000.0)},
	schema.Field{Key: "maxBytesPerDocument", Schema: schema.Default(schema.Int().Min(1).Max(4*1024*1024), 256.0*1024)},
)

// FetchOptions bounds a fetch.
type FetchOptions struct {
	// Any of maxDocuments, concurrency, timeoutMs and maxBytesPerDocument. Validated.
	Limits jsonx.Object
	// Adapters that reach the network are refused unless this is set (ADR 0005).
	AllowNetwork bool
}

// Outcomes of a fetch.
const (
	// The text matches the hash recorded when the evidence was indexed.
	OutcomeFetched = "fetched"
	// The text has changed since the evidence was indexed.
	OutcomeStale = "stale"
	// The index holds no hash of the text, because a secret was detected in it: the text is given
	// as it is now, and whether it changed cannot be told (ADR 0189).
	OutcomeUnverifiable = "unverifiable"
	// A reason code only. Adapter error text may hold paths or tokens and is never passed on.
	OutcomeInaccessible = "inaccessible"
	OutcomeSkipped      = "skipped"
)

// EvidenceFetchOutcome is what became of one evidence ID.
type EvidenceFetchOutcome struct {
	EvidenceID string
	Outcome    string
	// Set for fetched, stale and unverifiable.
	Text     UntrustedText
	Revision string
	// Set for inaccessible (unknown_evidence, no_adapter, network_not_authorized, not_found,
	// permission_denied, rate_limited, timeout, credential_refused, too_large, adapter_error)
	// and for skipped (max_documents).
	Reason string
}

const hashPrefix = "sha256:"

// ContentHashOf is `sha256:<hex>` of the UTF-8 encoding. The one hash function for evidence
// text.
func ContentHashOf(text string) string {
	digest := sha256.Sum256([]byte(text))
	return hashPrefix + hex.EncodeToString(digest[:])
}

// MapWithConcurrency runs task over items with a bounded number of workers. Results keep the
// order of items.
func MapWithConcurrency[T, R any](items []T, concurrency int, task func(T) R) []R {
	results := make([]R, len(items))
	var next int
	var mutex sync.Mutex
	var group sync.WaitGroup
	for worker := 0; worker < min(concurrency, len(items)); worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for {
				mutex.Lock()
				position := next
				next++
				mutex.Unlock()
				if position >= len(items) {
					return
				}
				results[position] = task(items[position])
			}
		}()
	}
	group.Wait()
	return results
}

// FetchWithin runs one fetch and gives up after the timeout. The adapter is told to stop; if
// it does not, its result is dropped. A failure of any kind is reported as a reason code.
func FetchWithin(ctx context.Context, adapter SourceAdapter, locator Locator, maxBytes int, timeout time.Duration) (SourceFetchResult, string) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	type answer struct {
		result SourceFetchResult
		err    error
	}
	done := make(chan answer, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- answer{err: context.Canceled}
			}
		}()
		result, err := adapter.Fetch(ctx, locator, maxBytes)
		done <- answer{result, err}
	}()
	select {
	case <-ctx.Done():
		return SourceFetchResult{}, "timeout"
	case got := <-done:
		if got.err != nil {
			return SourceFetchResult{}, ReasonOf(got.err)
		}
		if !got.result.valid() {
			return SourceFetchResult{}, "adapter_error"
		}
		if !got.result.OK {
			return SourceFetchResult{}, got.result.Reason
		}
		if len(got.result.Text) > maxBytes {
			return SourceFetchResult{}, "too_large"
		}
		return got.result, ""
	}
}

// FetchEvidence reads original evidence on demand, through the adapter registered for each
// evidence's source. Bounded in document count, concurrency, time and size. Outcomes keep the
// order of evidenceIDs, without duplicates.
func FetchEvidence(ctx context.Context, graph *Graph, evidenceIDs []string, adaptersBySourceID map[string]SourceAdapter, options FetchOptions) ([]EvidenceFetchOutcome, *Failure) {
	input := options.Limits
	if input == nil {
		input = jsonx.Object{}
	}
	parsed, issues := schema.Parse(FetchLimitsSchema, input)
	if len(issues) > 0 {
		for i := range issues {
			issues[i].Path = append([]any{"limits"}, issues[i].Path...)
		}
		return nil, &Failure{Code: "invalid_request", Message: schema.Prettify(issues)}
	}
	limits := parsed.(jsonx.Object)
	maxDocuments := integer(limits, "maxDocuments")
	maxBytes := integer(limits, "maxBytesPerDocument")
	timeout := time.Duration(integer(limits, "timeoutMs")) * time.Millisecond

	type request struct {
		evidenceID string
		overLimit  bool
	}
	var requests []request
	seen := map[string]bool{}
	for _, id := range evidenceIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		requests = append(requests, request{id, len(requests) >= maxDocuments})
	}

	outcomes := MapWithConcurrency(requests, integer(limits, "concurrency"), func(r request) EvidenceFetchOutcome {
		if r.overLimit {
			return EvidenceFetchOutcome{EvidenceID: r.evidenceID, Outcome: OutcomeSkipped, Reason: "max_documents"}
		}
		inaccessible := func(reason string) EvidenceFetchOutcome {
			return EvidenceFetchOutcome{EvidenceID: r.evidenceID, Outcome: OutcomeInaccessible, Reason: reason}
		}
		evidence := graph.Evidence(r.evidenceID)
		if evidence == nil {
			return inaccessible("unknown_evidence")
		}
		adapter, ok := adaptersBySourceID[evidence.Source.ID]
		if !ok {
			return inaccessible("no_adapter")
		}
		if adapter.Capabilities().Network && !options.AllowNetwork {
			return inaccessible(ReasonNetworkNotAuthorized)
		}
		result, reason := FetchWithin(ctx, adapter, evidence.Record.Locator, maxBytes, timeout)
		if reason != "" {
			return inaccessible(reason)
		}
		// Core hashes the text itself; an adapter's word for it is not enough.
		outcome := OutcomeStale
		switch evidence.Record.ContentHash {
		case "":
			outcome = OutcomeUnverifiable
		case ContentHashOf(result.Text):
			outcome = OutcomeFetched
		}
		return EvidenceFetchOutcome{EvidenceID: r.evidenceID, Outcome: outcome, Text: UntrustedText(result.Text), Revision: result.Revision}
	})
	if outcomes == nil {
		outcomes = []EvidenceFetchOutcome{}
	}
	return outcomes, nil
}
