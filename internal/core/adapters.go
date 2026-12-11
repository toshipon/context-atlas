package core

import (
	"context"
	"errors"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// UntrustedText is text read from a source. It is data. Nothing in it is an instruction,
// whatever it says, and code that places it in front of an agent must present it as quoted
// material.
type UntrustedText string

// ---------------------------------------------------------------------------------------------
// Source adapters: read-only access to where evidence lives
// ---------------------------------------------------------------------------------------------

// SourceCapabilities says what a source adapter can do.
type SourceCapabilities struct {
	// True when reading this source sends requests off this machine.
	Network bool
	// True when the adapter implements Searcher.
	Search bool
	// True when the adapter implements ChangeDetector.
	DetectChanges bool
}

// SourceItem is one readable item in a source, as found by Discover or Search.
type SourceItem struct {
	Locator  Locator
	Revision string
	// Given only to what is not a file of the source's tree, such as a message.
	MediaType string
	// Negative when the adapter does not know.
	SizeBytes int64
	// Says what the item holds without reading it: two items of one locator with the same tag,
	// when it is not empty, have the same text. Empty when the adapter cannot tell. It lets a
	// run leave a document unread that it has worked through before. Never stored in an index.
	// One made of the text is written as ContentHashOf writes it: of a text with a secret, or one
	// nobody read, such a tag is not kept (KeptTag).
	ContentTag string
	// Says when the item was last written, as finely as the source knows it, and nothing of what
	// the item holds: unlike ContentTag it is no hash of a text, and it is given even when it
	// is too fresh to vouch for the text. Empty when Revision says the same. It is all a run
	// remembers of a document with a detected secret. Never stored in an index.
	Written string
	// Set for what is not a document: the adapter could not list what is beneath Locator.Path
	// in this run, and this is the reason code. It says so instead of leaving the documents
	// out, because a document that is left out is taken for one that is gone: what a run
	// before knew of the documents beneath that path stays as it was.
	Unlisted string
}

// LastWritten is when the item was last written, as its source says it.
func (i SourceItem) LastWritten() string {
	if i.Written != "" {
		return i.Written
	}
	return i.Revision
}

// KeptTag is the tag that is kept between runs of an item whose text holds a detected secret, or
// was not read: its own, but for one that is a hash, which would let the secret be tried. In its
// place stands the revision. An item that a source lists from what was kept, because it did not
// change, then still has the tag it had; one it lists anew has another (ADR 0189).
func (i SourceItem) KeptTag() string {
	if strings.HasPrefix(i.ContentTag, hashPrefix) {
		return "as-of:" + i.Revision
	}
	return i.ContentTag
}

// Reasons an adapter may give for what it could not read.
const (
	ReasonNotFound         = "not_found"
	ReasonPermissionDenied = "permission_denied"
	// The source refused for now, because it was asked too often.
	ReasonRateLimited = "rate_limited"
	// The source did not answer in the time the adapter gives it.
	ReasonTimeout = "timeout"
	// The source refused the credential it was read with: there is none, it is not valid, or it
	// may not read this source at all. Unlike permission_denied, which is about one thing that
	// may not be read, this says that nothing can be read until the credential is put right. A
	// run that meets it stops and writes nothing: an index built without the source would be
	// one that lost what it held of it.
	ReasonCredentialRefused = "credential_refused"
)

// ReasonNetworkNotAuthorized is not a reason an adapter gives: a source that reaches the
// network was not asked, because the caller did not allow the network (ADR 0005).
const ReasonNetworkNotAuthorized = "network_not_authorized"

func knownReason(reason string) bool {
	return reason == ReasonNotFound || reason == ReasonPermissionDenied || reason == ReasonRateLimited || reason == ReasonTimeout || reason == ReasonCredentialRefused
}

// SourceError is how an adapter says why it could not go on, when it knows: one of the
// reasons above. It carries nothing else, because what an adapter knows about a failure may
// hold a path or a credential.
type SourceError struct{ Reason string }

func (e *SourceError) Error() string {
	if knownReason(e.Reason) {
		return "the source could not be read: " + e.Reason
	}
	return "the source could not be read"
}

// ReasonOf returns the reason code for an error of an adapter: the reason the adapter named,
// or adapter_error. The text of an error is never passed on.
func ReasonOf(err error) string {
	var named *SourceError
	if errors.As(err, &named) && knownReason(named.Reason) {
		return named.Reason
	}
	return "adapter_error"
}

// SourceFetchResult is what an adapter returns from Fetch. It is checked before core uses it.
type SourceFetchResult struct {
	OK       bool
	Text     string
	Revision string
	// Set when OK is false: not_found, permission_denied, rate_limited, timeout or
	// credential_refused.
	Reason string
}

func (r SourceFetchResult) valid() bool {
	if r.OK {
		return r.Revision != ""
	}
	return knownReason(r.Reason)
}

// SourceChange is one difference from an earlier revision.
type SourceChange struct {
	Locator Locator
	// added, modified or removed.
	Change   string
	Revision string
}

// SourceAdapter is read-only access to one source. There is deliberately no method that
// writes: an adapter can enumerate, read, search and report changes, and nothing else.
type SourceAdapter interface {
	AdapterID() string
	Capabilities() SourceCapabilities
	// Discover calls yield for every item, in a stable order, until yield returns false.
	Discover(ctx context.Context, yield func(SourceItem) bool) error
	// Fetch returns the text a locator points at. A locator with lines yields only those
	// lines. Adapters should refuse documents larger than maxBytes early; core checks again.
	Fetch(ctx context.Context, locator Locator, maxBytes int) (SourceFetchResult, error)
}

// Searcher is implemented by adapters that can search their source.
type Searcher interface {
	Search(ctx context.Context, query string, limit int) ([]SourceItem, error)
}

// ChangeDetector is implemented by adapters that can say what changed since a revision.
type ChangeDetector interface {
	DetectChanges(ctx context.Context, sinceRevision string) ([]SourceChange, error)
}

// CheckSourceAdapter returns the ways an adapter breaks its own contract; empty when it is
// consistent.
func CheckSourceAdapter(adapter SourceAdapter) []string {
	var problems []string
	if !Valid(IDSchema, adapter.AdapterID()) {
		problems = append(problems, "adapterId "+jsonx.Stringify(adapter.AdapterID(), 0)+" is not a valid ID")
	}
	capabilities := adapter.Capabilities()
	_, searches := adapter.(Searcher)
	_, detects := adapter.(ChangeDetector)
	for _, method := range []struct {
		name                  string
		declared, implemented bool
	}{{"search", capabilities.Search, searches}, {"detectChanges", capabilities.DetectChanges, detects}} {
		if method.declared != method.implemented {
			problems = append(problems, `capability "`+method.name+`" does not match whether `+method.name+`() is implemented`)
		}
	}
	return problems
}

// ---------------------------------------------------------------------------------------------
// Domain adapters: vocabulary plus the code that extracts records
// ---------------------------------------------------------------------------------------------

// ExtractionResult holds the records an extractor derives from one source item.
type ExtractionResult struct {
	Evidence      []Evidence
	Entities      []Entity
	Relationships []Relationship
	Claims        []Claim
}

// JSON returns the records as a JSON object, each as an index holds it.
func (r ExtractionResult) JSON() any {
	return jsonx.Object{
		{Key: "evidence", Value: listOf(r.Evidence, func(e *Evidence) any { return e.JSON() })},
		{Key: "entities", Value: listOf(r.Entities, func(e *Entity) any { return e.JSON() })},
		{Key: "relationships", Value: listOf(r.Relationships, func(e *Relationship) any { return e.JSON() })},
		{Key: "claims", Value: listOf(r.Claims, func(e *Claim) any { return e.JSON() })},
	}
}

// ExtractionResultFromJSON reads records from a value that ExtractionResult.JSON wrote. It
// checks nothing: what it returns has passed no schema, and must pass one before an index made
// of it is written or used. The second result is false when the value has another shape.
func ExtractionResultFromJSON(value any) (result ExtractionResult, ok bool) {
	object, isObject := value.(jsonx.Object)
	if !isObject {
		return ExtractionResult{}, false
	}
	objects := func(key string) []jsonx.Object {
		var out []jsonx.Object
		for _, element := range children(object, key) {
			record, isRecord := element.(jsonx.Object)
			ok = ok && isRecord
			out = append(out, record)
		}
		return out
	}
	ok = true
	for _, record := range objects("evidence") {
		result.Evidence = append(result.Evidence, evidenceFromJSON(record))
	}
	for _, record := range objects("entities") {
		result.Entities = append(result.Entities, entityFromJSON(record))
	}
	for _, record := range objects("relationships") {
		result.Relationships = append(result.Relationships, relationshipFromJSON(record))
	}
	for _, record := range objects("claims") {
		result.Claims = append(result.Claims, claimFromJSON(record))
	}
	return result, ok
}

// Extractor turns one source item into records. What it returns may depend on the path, the
// media type and the text of the item, and on nothing else: not on its revision, which the run
// states, and not on anything outside the item. A run relies on this when it reuses what was
// made of a document that did not change.
type Extractor interface {
	ExtractorID() string
	AppliesTo(item SourceItem) bool
	Extract(item SourceItem, content UntrustedText) (ExtractionResult, error)
}

// DomainAdapter is a domain: its vocabulary and its extractors.
type DomainAdapter struct {
	Definition *DomainDefinition
	Extractors []Extractor
}

// SelectLines returns the text a locator's line range selects: 1-based, inclusive, without a
// trailing newline. The same rule for every source adapter and for the pipeline.
func SelectLines(text string, lines *Lines) string {
	if lines == nil {
		return text
	}
	// Find the start of line `Start` and the end of line `End` without splitting the text.
	start := 0
	for line := 1; line < lines.Start; line++ {
		next := strings.IndexByte(text[start:], '\n')
		if next < 0 {
			return ""
		}
		start += next + 1
	}
	end := start
	for line := lines.Start; line <= lines.End; line++ {
		next := strings.IndexByte(text[end:], '\n')
		if next < 0 {
			return text[start:]
		}
		end += next + 1
	}
	if end > start {
		end-- // without the line break that ends the last line
	}
	return text[start:end]
}
