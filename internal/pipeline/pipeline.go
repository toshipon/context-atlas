package pipeline

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// MaxBytesPerDocument is the size of the largest document a run reads, unless it is told
// otherwise. Whatever reads a document again for an index (to verify it, to see what changed,
// to quote it) reads it by the same limit: a document the index took in is never reported as
// one that cannot be read because it is large.
const MaxBytesPerDocument = 1024 * 1024

// LimitsSchema gives every limit a default and a hard maximum, as in retrieval.
var LimitsSchema = schema.Object(
	// Documents listed across all sources.
	schema.Field{Key: "maxItems", Schema: schema.Default(schema.Int().Min(1).Max(100_000), 20_000.0)},
	schema.Field{Key: "maxBytesPerDocument", Schema: schema.Default(schema.Int().Min(1).Max(4*1024*1024), float64(MaxBytesPerDocument))},
	// Evidence, entities, relationships and claims together.
	schema.Field{Key: "maxRecords", Schema: schema.Default(schema.Int().Min(1).Max(1_000_000), 200_000.0)},
	schema.Field{Key: "concurrency", Schema: schema.Default(schema.Int().Min(1).Max(32), 8.0)},
	// Per document.
	schema.Field{Key: "timeoutMs", Schema: schema.Default(schema.Int().Min(1).Max(120_000), 10_000.0)},
)

// IndexSource is one source to index: its record for the index, and the adapter that reads it.
type IndexSource struct {
	Record  core.Source
	Adapter core.SourceAdapter
}

// LinkInput is what a linker is given.
type LinkInput struct {
	// Everything accepted so far. Every reference in it resolves.
	Records core.ExtractionResult
	// Every document that was listed, ordered by source and path.
	Items []core.SourceItem
	// The whole text of a listed document, within the pipeline's limits.
	Read func(locator core.Locator) (core.UntrustedText, bool)
	// Facts returns what scan works out from the text of a listed document, and lets the run
	// keep it: as long as the document does not change, a later run answers without reading the
	// document and without calling scan. So a linker that needs a document only for what it
	// can work out of it alone asks here, and keeps hashes of the lines it will cite
	// (RecordBuilder.EvidenceAt) instead of the text.
	//
	// What scan returns must depend on the text alone, and must be JSON: objects, lists,
	// strings, numbers, booleans and nil. It comes back as JSON holds it, in this run and in
	// later ones alike. The second result is false when the document cannot be read.
	//
	// Of a document with a detected secret every hash in it that tells of the secret is empty: of
	// a word of it, of a line or a range it stands on and of the whole (ADR 0189). Evidence is
	// made with it all the same (RecordBuilder.EvidenceAt).
	Facts func(locator core.Locator, scan func(text core.UntrustedText) any) (any, bool)
}

// Linker is a pass over the whole project, after every document has been extracted. It exists
// for what one document cannot know: which other documents and entities there are. It adds
// records; it cannot change or remove one.
type Linker interface {
	LinkerID() string
	Link(input LinkInput) (core.ExtractionResult, error)
}

// Input is one run of the pipeline.
type Input struct {
	Sources []IndexSource
	Domains []core.DomainAdapter
	Linkers []Linker
	// Timestamp for records created or changed in this run.
	Now string
	// Any of the keys of LimitsSchema. Validated.
	Limits jsonx.Object
	// Sources whose adapter reaches the network are skipped unless this is set (ADR 0005).
	AllowNetwork bool
	// The index this run replaces. Records that did not change keep its timestamps.
	Previous *core.Index
	// What the last run remembered. When set, a document that did not change is not worked
	// through again, and afterwards this holds what this run remembered. The index is the same
	// with it and without it. Nil means nothing is reused and nothing is kept.
	Memory *Memory
	// What the last run remembered, for the documents this run cannot read: what was made of
	// such a document then stays, and its evidence says that it cannot be read now. Nil means
	// Memory as it is when the run begins. A run that reads everything again is given an empty
	// Memory and, here, what the run before it remembered.
	LastKnown *Memory
	// Cancels the run. Nil means it is never cancelled.
	Context context.Context
}

// Counts holds how often each key was counted, in the order the keys first appeared.
type Counts struct {
	keys   []string
	values map[string]int
}

func (c *Counts) add(key string) {
	if c.values == nil {
		c.values = map[string]int{}
	}
	if _, seen := c.values[key]; !seen {
		c.keys = append(c.keys, key)
	}
	c.values[key]++
}

// Keys returns the keys in the order they first appeared.
func (c *Counts) Keys() []string { return c.keys }

// Of returns the count of a key.
func (c *Counts) Of(key string) int { return c.values[key] }

// JSON returns the counts as a JSON object.
func (c *Counts) JSON() any {
	out := jsonx.Object{}
	for _, key := range c.keys {
		out = append(out, jsonx.Member{Key: key, Value: c.values[key]})
	}
	return out
}

// DiagnosticLocator names a document without its line range.
type DiagnosticLocator struct {
	SourceID string
	Path     string
}

// Diagnostic says why something was left out. Codes and identifiers only; never text from a
// source or an error. The codes are extractor_error, linker_error, invalid_record, unknown_type,
// evidence_mismatch, id_collision, dangling_reference and secret_unredactable.
type Diagnostic struct {
	Code        string
	RecordID    *string
	ExtractorID *string
	Locator     *DiagnosticLocator
}

// JSON returns the diagnostic as a JSON object.
func (d Diagnostic) JSON() any {
	out := jsonx.Object{{Key: "code", Value: d.Code}}
	if d.ExtractorID != nil {
		out = append(out, jsonx.Member{Key: "extractorId", Value: *d.ExtractorID})
	}
	if d.RecordID != nil {
		out = append(out, jsonx.Member{Key: "recordId", Value: *d.RecordID})
	}
	if d.Locator != nil {
		out = append(out, jsonx.Member{Key: "locator", Value: jsonx.Object{
			{Key: "sourceId", Value: d.Locator.SourceID}, {Key: "path", Value: d.Locator.Path},
		}})
	}
	return out
}

// SourceReport says what was done with one source. The reasons a document is skipped are
// no_extractor, too_large, binary, not_found, permission_denied, rate_limited, timeout,
// credential_refused, adapter_error and network_not_authorized. A source that could not be
// listed to the end is counted once, under the reason its adapter named or adapter_error.
type SourceReport struct {
	SourceID   string
	Discovered int
	Extracted  int
	Skipped    Counts
	// The reason code when the source could not be read to the end, or refused the credential
	// it is read with. The run then ends in a failure. Not part of the JSON: a run that fails
	// prints no report.
	Failed string
	// The documents the index held records of that could not be read in this run, and of which
	// nothing was remembered to keep those records from. With one, the run ends in a failure.
	Lost []LostDocument
}

// LostDocument is a document that could be neither read nor kept as it was, and the reason
// code it could not be read for.
type LostDocument struct{ Path, Reason string }

// Report says what a run did.
type Report struct {
	Sources []*SourceReport
	// How many records of each kind the index holds.
	Records struct{ Sources, Evidence, Entities, Relationships, Claims int }
	// The first maxDiagnostics; DiagnosticCounts covers all of them.
	Diagnostics      []Diagnostic
	DiagnosticCounts Counts
	SecretFindings   []SecretFinding
	// Empty when nothing was cut short: maxItems, maxRecords.
	LimitsHit []string
	// How the documents were worked through: how many were listed, how many were read from
	// their source, how many the extractors were run on, and for how many what was made of
	// them before was used again.
	//
	// Kept counts the documents that could not be read in this run and of which what the last
	// run made stays in the index, with evidence that says it cannot be read now. NotAsked
	// counts the documents of a source that was not asked, because the network was not
	// allowed, of which what the last run made stays, with evidence that says it is stale.
	Documents struct{ Listed, Read, Extracted, Reused, Kept, NotAsked int }
	// Whether Input.Memory held something made with the configuration of this run, so that it
	// was used. False for an empty memory and for one of another configuration.
	Remembered bool
}

// JSON returns the report as a JSON object: what the run found. It is the same for a run with
// a memory and for one without; how the documents were worked through is not part of it.
func (r *Report) JSON() any {
	sources := make([]any, len(r.Sources))
	for i, source := range r.Sources {
		sources[i] = jsonx.Object{
			{Key: "sourceId", Value: source.SourceID},
			{Key: "discovered", Value: source.Discovered},
			{Key: "extracted", Value: source.Extracted},
			{Key: "skipped", Value: source.Skipped.JSON()},
		}
	}
	diagnostics := make([]any, len(r.Diagnostics))
	for i, diagnostic := range r.Diagnostics {
		diagnostics[i] = diagnostic.JSON()
	}
	findings := make([]any, len(r.SecretFindings))
	for i, finding := range r.SecretFindings {
		findings[i] = finding.JSON()
	}
	return jsonx.Object{
		{Key: "sources", Value: sources},
		{Key: "records", Value: jsonx.Object{
			{Key: "sources", Value: r.Records.Sources},
			{Key: "evidence", Value: r.Records.Evidence},
			{Key: "entities", Value: r.Records.Entities},
			{Key: "relationships", Value: r.Records.Relationships},
			{Key: "claims", Value: r.Records.Claims},
		}},
		{Key: "diagnostics", Value: diagnostics},
		{Key: "diagnosticCounts", Value: r.DiagnosticCounts.JSON()},
		{Key: "secretFindings", Value: findings},
		{Key: "limitsHit", Value: r.LimitsHit},
	}
}

const maxDiagnostics = 200

// Bytes of fetched text kept for linkers, so that most second reads cost nothing.
const cacheBudget = 32 * 1024 * 1024

func itemKey(sourceID, path string) string { return sourceID + "\n" + path }

// ---------------------------------------------------------------------------------------------
// Records under construction
// ---------------------------------------------------------------------------------------------

// draft holds the records of one kind, by ID, in the order they were first accepted.
type draft[T any] struct {
	order    []string
	records  map[string]*T
	collided map[string]bool
	// Canonical JSON of a record, kept while the record is in the draft.
	canonical map[string]string
}

func newDraft[T any]() *draft[T] {
	return &draft[T]{records: map[string]*T{}, collided: map[string]bool{}, canonical: map[string]string{}}
}

func (d *draft[T]) has(id string) bool { _, ok := d.records[id]; return ok }

func (d *draft[T]) set(id string, record T) {
	if _, ok := d.records[id]; !ok {
		d.order = append(d.order, id)
	}
	d.records[id] = &record
	delete(d.canonical, id)
}

func (d *draft[T]) delete(id string) {
	delete(d.records, id)
	delete(d.canonical, id)
}

func (d *draft[T]) size() int { return len(d.records) }

// ids returns the IDs that are still there, in the order they were first accepted.
func (d *draft[T]) ids() []string {
	if len(d.order) != len(d.records) {
		kept := d.order[:0]
		for _, id := range d.order {
			if _, ok := d.records[id]; ok {
				kept = append(kept, id)
			}
		}
		d.order = kept
	}
	return append([]string(nil), d.order...)
}

// sorted returns the records in code-unit order of their IDs.
func (d *draft[T]) sorted() []T {
	ids := d.ids()
	sort.Slice(ids, func(i, j int) bool { return jstext.Less(ids[i], ids[j]) })
	out := make([]T, len(ids))
	for i, id := range ids {
		out[i] = *d.records[id]
	}
	return out
}

func (d *draft[T]) clear() {
	d.order = nil
	d.records = map[string]*T{}
	d.canonical = map[string]string{}
}

func canonicalOf(value any) string { return jsonx.Stringify(jsonx.Sorted(value), 0) }

func without(value any, keys ...string) jsonx.Object {
	object := value.(jsonx.Object)
	out := make(jsonx.Object, 0, len(object))
next:
	for _, member := range object {
		for _, key := range keys {
			if member.Key == key {
				continue next
			}
		}
		out = append(out, member)
	}
	return out
}

var timestampKeys = []string{"capturedAt", "createdAt", "updatedAt"}

// FailureSourceUnavailable is the code of the failure a run ends in when a source could not be
// read to the end, or a document could be neither read nor kept as it was.
const FailureSourceUnavailable = "source_unavailable"

// The revision of a document that is kept from a run before and of which the index held no
// evidence that says at which revision it was read.
const unreadRevision = "unread"

// isReasonCode reports whether text looks like a reason code. What an adapter gives as one and
// does not is not repeated in a report.
func isReasonCode(text string) bool {
	if text == "" || len(text) > 40 {
		return false
	}
	for _, letter := range []byte(text) {
		if (letter < 'a' || letter > 'z') && letter != '_' {
			return false
		}
	}
	return true
}

// carryTimestamps keeps the timestamps of a record that did not change; one that changed
// keeps its creation time.
func carryTimestamps[T any](current, previous []T, idOf func(*T) string, toJSON func(*T) any, keepCreated func(record, before *T)) []T {
	earlier := make(map[string]*T, len(previous))
	for i := range previous {
		earlier[idOf(&previous[i])] = &previous[i]
	}
	out := make([]T, len(current))
	for i := range current {
		record := current[i]
		before, found := earlier[idOf(&record)]
		switch {
		case !found:
		case canonicalOf(without(toJSON(&record), timestampKeys...)) == canonicalOf(without(toJSON(before), timestampKeys...)):
			record = *before
		case keepCreated != nil:
			keepCreated(&record, before)
		}
		out[i] = record
	}
	return out
}

// ---------------------------------------------------------------------------------------------
// The run
// ---------------------------------------------------------------------------------------------

var inputSchema = schema.Object(
	schema.Field{Key: "sources", Schema: schema.Array(schema.Any()).Min(1).Max(50)},
	schema.Field{Key: "now", Schema: schema.String().DateTime()},
	schema.Field{Key: "limits", Schema: schema.Prefault(LimitsSchema, jsonx.Object{})},
)

func invalid(message string) *core.Failure {
	return &core.Failure{Code: "invalid_request", Message: message}
}

// Run builds an index from sources: list the documents, give each to the extractors that
// apply, check everything they return, merge, let linkers add what needs the whole project, and
// remove detected secrets. The result always builds into a graph; whatever would have broken it
// is left out and reported.
//
// The failure codes are invalid_request, inconsistent_index, stale_memory, credential_refused
// and source_unavailable. stale_memory: a document turned out not to be what Input.Memory was
// told it is, and the run must be made again without a memory. credential_refused: a source
// refused the credential it is read with. source_unavailable: a source could not be read to
// the end, or a document the index held records of could not be read and nothing remembered
// can keep them. With the last two the report is returned with the failure and names the
// sources (SourceReport.Failed, SourceReport.Lost), no index is given, and Input.Memory is left
// as it was: an index of what could be read would be one that lost what it held. An error is
// returned only when the run was cancelled.
//
// A document that cannot be read in a run whose source could be listed is a gap, not a failure:
// it is counted under its reason, and what the last run made of it stays (Input.LastKnown).
func Run(input Input) (*core.Index, *Report, *core.Failure, error) {
	ctx := input.Context
	if ctx == nil {
		ctx = context.Background()
	}
	request := jsonx.Object{
		{Key: "sources", Value: make([]any, len(input.Sources))},
		{Key: "now", Value: input.Now},
	}
	if input.Limits != nil {
		request = append(request, jsonx.Member{Key: "limits", Value: input.Limits})
	}
	parsed, issues := schema.Parse(inputSchema, request)
	if len(issues) > 0 {
		return nil, nil, invalid(schema.Prettify(issues)), nil
	}
	limitValues, _ := parsed.(jsonx.Object).Get("limits")
	limitOf := func(key string) int {
		value, _ := limitValues.(jsonx.Object).Get(key)
		number, _ := value.(float64)
		return int(number)
	}
	maxItems, maxBytes, maxRecords := limitOf("maxItems"), limitOf("maxBytesPerDocument"), limitOf("maxRecords")
	concurrency := limitOf("concurrency")
	timeout := time.Duration(limitOf("timeoutMs")) * time.Millisecond
	now := input.Now

	adapters := map[string]core.SourceAdapter{}
	for _, source := range input.Sources {
		if _, issues := schema.Parse(core.SourceSchema, source.Record.JSON()); len(issues) > 0 {
			return nil, nil, invalid(schema.Prettify(issues)), nil
		}
		if _, listed := adapters[source.Record.ID]; listed {
			return nil, nil, invalid(`Source "` + source.Record.ID + `" is listed twice`), nil
		}
		problems := core.CheckSourceAdapter(source.Adapter)
		if source.Adapter.AdapterID() != source.Record.Adapter {
			problems = append(problems, `source "`+source.Record.ID+`" names adapter "`+source.Record.Adapter+`"`)
		}
		if len(problems) > 0 {
			return nil, nil, invalid(strings.Join(problems, "; ")), nil
		}
		adapters[source.Record.ID] = source.Adapter
	}
	definitions := make([]*core.DomainDefinition, len(input.Domains))
	for i, domain := range input.Domains {
		definitions[i] = domain.Definition
	}
	registry, failure := core.NewTypeRegistry(definitions)
	if failure != nil {
		return nil, nil, invalid(failure.Message), nil
	}

	// What was remembered counts only for the configuration it was made with.
	var extractors []core.Extractor
	for _, domain := range input.Domains {
		extractors = append(extractors, domain.Extractors...)
	}
	configuration := configurationOf(input.Domains, extractors, input.Linkers, maxBytes)
	before := map[string]*remembered{}
	if input.Memory != nil && input.Memory.config == configuration {
		before = input.Memory.items
	}
	usedMemory := input.Memory != nil && input.Memory.config == configuration
	// What is known of each listed document in this run, by source and path.
	kept := map[string]*remembered{}
	// Set when a document that was taken for unchanged turned out to hold another text.
	staleMemory := false
	// What the last run knew of each document, for the ones this run cannot read.
	lastKnown := before
	if input.LastKnown != nil {
		lastKnown = map[string]*remembered{}
		if input.LastKnown.config == configuration {
			lastKnown = input.LastKnown.items
		}
	}
	// The documents the index that is there holds evidence of, each with the revision it was
	// captured at.
	type held struct{ sourceID, path, revision string }
	heldBefore := map[string]held{}
	if input.Previous != nil {
		for _, record := range input.Previous.Evidence {
			key := itemKey(record.Locator.SourceID, record.Locator.Path)
			if _, known := heldBefore[key]; !known {
				heldBefore[key] = held{record.Locator.SourceID, record.Locator.Path, record.Revision}
			}
		}
	}

	report := &Report{Diagnostics: []Diagnostic{}, LimitsHit: []string{}}
	// failed returns the failure a run ends in when a source could not be read to the end, or a
	// document could be neither read nor kept as it was. It gives no index then: without what
	// was not read it would be an index that lost what it held.
	failed := func() *core.Failure {
		refused, unavailable := false, false
		for _, source := range report.Sources {
			refused = refused || source.Failed == core.ReasonCredentialRefused
			unavailable = unavailable || source.Failed != "" || len(source.Lost) > 0
		}
		switch {
		case refused:
			return &core.Failure{Code: core.ReasonCredentialRefused, Message: "A source refused the credential it is read with; nothing was built"}
		case unavailable:
			return &core.Failure{Code: FailureSourceUnavailable, Message: "A source could not be read to the end; nothing was built"}
		}
		return nil
	}
	emit := func(diagnostic Diagnostic) {
		report.DiagnosticCounts.add(diagnostic.Code)
		if len(report.Diagnostics) >= maxDiagnostics {
			return
		}
		// The report is read by people and agents. An ID or a path can hold a secret, and a
		// record is often reported exactly because it was not accepted, so both are redacted.
		if diagnostic.RecordID != nil {
			redacted, _ := RedactIdentifier(*diagnostic.RecordID)
			diagnostic.RecordID = &redacted
		}
		if diagnostic.Locator != nil {
			redacted, _ := RedactIdentifier(diagnostic.Locator.Path)
			diagnostic.Locator = &DiagnosticLocator{SourceID: diagnostic.Locator.SourceID, Path: redacted}
		}
		report.Diagnostics = append(report.Diagnostics, diagnostic)
	}
	limitHit := func(name string) {
		for _, hit := range report.LimitsHit {
			if hit == name {
				return
			}
		}
		report.LimitsHit = append(report.LimitsHit, name)
	}

	// ------------------------------------------------------------------------------------------
	// Discover
	// ------------------------------------------------------------------------------------------
	sourceReports := map[string]*SourceReport{}
	for _, source := range input.Sources {
		counted := &SourceReport{SourceID: source.Record.ID}
		sourceReports[source.Record.ID] = counted
		report.Sources = append(report.Sources, counted)
	}

	var sourceRecords []core.Source
	var items []core.SourceItem
	// The places a source said it could not list.
	type place struct{ sourceID, path, reason string }
	var places []place
	// The sources that were not asked, because the caller did not allow the network. That is
	// the caller's word, not a failure: what the last run made of their documents stays, as for
	// a place that could not be listed, and its evidence says it was not checked in this run.
	notAsked := map[string]bool{}
	for _, source := range input.Sources {
		record, counted := source.Record, sourceReports[source.Record.ID]
		if source.Adapter.Capabilities().Network && !input.AllowNetwork {
			counted.Skipped.add(core.ReasonNetworkNotAuthorized)
			notAsked[record.ID] = true
			sourceRecords = append(sourceRecords, record)
			continue
		}
		err := discover(ctx, source.Adapter, func(item core.SourceItem) bool {
			if item.Unlisted != "" {
				// Not a document: a place whose documents could not be listed.
				if !utf8.ValidString(item.Locator.Path) || !core.Valid(core.LocatorSchema, item.Locator.JSON()) || item.Locator.SourceID != record.ID {
					counted.Skipped.add("adapter_error")
					return true
				}
				reason := item.Unlisted
				if !isReasonCode(reason) {
					reason = "adapter_error"
				}
				counted.Skipped.add(reason)
				places = append(places, place{record.ID, item.Locator.Path, reason})
				return true
			}
			if len(items) >= maxItems {
				limitHit("maxItems")
				return false
			}
			if !utf8.ValidString(item.Locator.Path) || !core.Valid(core.LocatorSchema, item.Locator.JSON()) || item.Locator.SourceID != record.ID {
				counted.Skipped.add("adapter_error")
				return true
			}
			items = append(items, item)
			counted.Discovered++
			return true
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil, nil, nil, ctx.Err()
			}
			counted.Skipped.add(core.ReasonOf(err))
			counted.Failed = core.ReasonOf(err)
			record.Availability = "inaccessible"
		}
		sourceRecords = append(sourceRecords, record)
	}
	// A source that could not be listed to the end ends the run before a document of any source
	// is asked for. What it listed up to then is not an index of it.
	if failure := failed(); failure != nil {
		return nil, report, failure, nil
	}

	// What was known of the documents in a place that could not be listed stays: they are taken
	// as documents of this run that cannot be read. A document there that the index holds
	// evidence of, and that nothing remembered can be kept from, would be lost.
	unlisted := map[string]string{}
	if len(places) > 0 || len(notAsked) > 0 {
		listed := make(map[string]bool, len(items))
		for _, item := range items {
			listed[itemKey(item.Locator.SourceID, item.Locator.Path)] = true
		}
		within := func(sourceID, path string) (string, bool) {
			if notAsked[sourceID] {
				return core.ReasonNetworkNotAuthorized, true
			}
			// A place is the documents beneath it, or the one document of its path: one the source
			// knew and lists no more (ADR 0078).
			for _, place := range places {
				if place.sourceID == sourceID && (path == place.path || strings.HasPrefix(path, place.path+"/")) {
					return place.reason, true
				}
			}
			return "", false
		}
		for key, known := range lastKnown {
			reason, inside := within(known.sourceID, known.path)
			if !inside || listed[key] || !known.settled {
				continue
			}
			revision := heldBefore[key].revision
			if revision == "" {
				revision = unreadRevision
			}
			listed[key], unlisted[key] = true, reason
			items = append(items, core.SourceItem{
				Locator: core.Locator{SourceID: known.sourceID, Path: known.path}, Revision: revision,
				MediaType: known.mediaType, SizeBytes: known.size, ContentTag: known.tag,
			})
		}
		for key, document := range heldBefore {
			if reason, inside := within(document.sourceID, document.path); inside && !listed[key] {
				counted := sourceReports[document.sourceID]
				counted.Lost = append(counted.Lost, LostDocument{document.path, reason})
			}
		}
		for _, counted := range report.Sources {
			sort.Slice(counted.Lost, func(i, j int) bool { return jstext.Less(counted.Lost[i].Path, counted.Lost[j].Path) })
		}
		if failure := failed(); failure != nil {
			return nil, report, failure, nil
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if order := jstext.Compare(items[i].Locator.SourceID, items[j].Locator.SourceID); order != 0 {
			return order < 0
		}
		return jstext.Less(items[i].Locator.Path, items[j].Locator.Path)
	})
	itemsByKey := make(map[string]core.SourceItem, len(items))
	for _, item := range items {
		itemsByKey[itemKey(item.Locator.SourceID, item.Locator.Path)] = item
	}
	read, fetched := newReader(ctx, adapters, maxBytes, timeout)

	// ------------------------------------------------------------------------------------------
	// Validate: nothing an extractor or a linker returns is used before it passes here
	// ------------------------------------------------------------------------------------------
	validate := func(raw core.ExtractionResult, origin Diagnostic, hashOf func(core.Locator) (string, bool), behind func(evidenceIDs []string) givenSecrets, emit func(Diagnostic)) core.ExtractionResult {
		raw = withoutGivenSecrets(raw, behind, func() {
			diagnostic := origin
			diagnostic.Code = "secret_unredactable"
			emit(diagnostic)
		})
		var accepted core.ExtractionResult
		from := func(id string) Diagnostic {
			diagnostic := origin
			if utf8.RuneCountInString(id) <= 200 {
				diagnostic.RecordID = &id
			}
			return diagnostic
		}
		reject := func(code, id string) {
			diagnostic := from(id)
			diagnostic.Code = code
			emit(diagnostic)
		}
		for _, record := range raw.Evidence {
			if !utf8.ValidString(record.Locator.Path) || !core.Valid(core.EvidenceSchema, record.JSON()) {
				reject("invalid_record", record.ID)
				continue
			}
			hash, found := hashOf(record.Locator)
			// No hash is stated of lines with a secret, by whoever made the record or by the run,
			// and a linker has none of what it kept of such a document (Facts): the run's stands.
			if !found || hash != record.ContentHash && hash != "" && record.ContentHash != "" {
				reject("evidence_mismatch", record.ID)
				continue
			}
			record.ContentHash = hash
			// The run, not the extractor, says when a record was made, and at which revision the
			// document was that it points into.
			record.CapturedAt = now
			record.Revision = itemsByKey[itemKey(record.Locator.SourceID, record.Locator.Path)].Revision
			accepted.Evidence = append(accepted.Evidence, record)
		}
		for _, record := range raw.Entities {
			if !core.Valid(core.EntitySchema, record.JSON()) {
				reject("invalid_record", record.ID)
				continue
			}
			if !registry.HasEntityType(record.Type) {
				reject("unknown_type", record.ID)
				continue
			}
			record.CreatedAt, record.UpdatedAt = now, now
			accepted.Entities = append(accepted.Entities, record)
		}
		for _, record := range raw.Relationships {
			if !core.Valid(core.RelationshipSchema, record.JSON()) {
				reject("invalid_record", record.ID)
				continue
			}
			if !registry.HasRelationshipType(record.Type) {
				reject("unknown_type", record.ID)
				continue
			}
			record.CreatedAt, record.UpdatedAt = now, now
			accepted.Relationships = append(accepted.Relationships, record)
		}
		for _, record := range raw.Claims {
			if !core.Valid(core.ClaimSchema, record.JSON()) {
				reject("invalid_record", record.ID)
				continue
			}
			record.CreatedAt, record.UpdatedAt = now, now
			accepted.Claims = append(accepted.Claims, record)
		}
		return accepted
	}

	// ------------------------------------------------------------------------------------------
	// Extract
	// ------------------------------------------------------------------------------------------
	type itemOutcome struct {
		results     []core.ExtractionResult
		diagnostics []Diagnostic
		skipped     string
		// What is kept of the document.
		kept *remembered
		// Whether the extractors were run, and whether what was made before was used again.
		extracted, reused bool
		// The adapter said the document did not change, and it did.
		stale bool
		// The reason the document could not be read in this run, when it is one that may pass;
		// and whether what the last run made of it is what this outcome holds.
		unread   string
		asBefore bool
	}
	// restamped returns what was made of a document before as this run would have made it: with
	// the time of this run and the revision the document is listed at now.
	restamped := func(results []core.ExtractionResult, item core.SourceItem, now string) []core.ExtractionResult {
		out := make([]core.ExtractionResult, len(results))
		for position, result := range results {
			stamped := core.ExtractionResult{
				Evidence:      append([]core.Evidence(nil), result.Evidence...),
				Entities:      append([]core.Entity(nil), result.Entities...),
				Relationships: append([]core.Relationship(nil), result.Relationships...),
				Claims:        append([]core.Claim(nil), result.Claims...),
			}
			for i := range stamped.Evidence {
				stamped.Evidence[i].CapturedAt, stamped.Evidence[i].Revision = now, item.Revision
			}
			for i := range stamped.Entities {
				stamped.Entities[i].CreatedAt, stamped.Entities[i].UpdatedAt = now, now
			}
			for i := range stamped.Relationships {
				stamped.Relationships[i].CreatedAt, stamped.Relationships[i].UpdatedAt = now, now
			}
			for i := range stamped.Claims {
				stamped.Claims[i].CreatedAt, stamped.Claims[i].UpdatedAt = now, now
			}
			out[position] = stamped
		}
		return out
	}
	// What was found of secrets in each text that was read in this run, so that a text is looked
	// through once.
	var judged sync.Map
	secretOf := func(at core.Locator, text string) *secretText {
		key := itemKey(at.SourceID, at.Path)
		if found, known := judged.Load(key); known {
			return found.(*secretText)
		}
		found := secretIn(text, at.Path)
		judged.Store(key, found)
		return found
	}
	extractItem := func(item core.SourceItem) itemOutcome {
		var outcome itemOutcome
		locator := &DiagnosticLocator{SourceID: item.Locator.SourceID, Path: item.Locator.Path}
		failed := func(extractor core.Extractor) {
			id := extractor.ExtractorID()
			outcome.diagnostics = append(outcome.diagnostics, Diagnostic{Code: "extractor_error", ExtractorID: &id, Locator: locator})
		}
		var applicable []core.Extractor
		var applicableIDs []string
		for _, extractor := range extractors {
			applies, ok := guarded(func() (bool, error) { return extractor.AppliesTo(item), nil })
			if !ok {
				failed(extractor)
			} else if applies {
				applicable = append(applicable, extractor)
				applicableIDs = append(applicableIDs, extractor.ExtractorID())
			}
		}
		key := itemKey(item.Locator.SourceID, item.Locator.Path)
		earlier := before[key]
		// keep takes what the last run made of a document that cannot be read in this one.
		// False when the last run made nothing of it that is known here.
		keep := func(reason string) (itemOutcome, bool) {
			last := lastKnown[key]
			if last == nil || !last.settled {
				return itemOutcome{}, false
			}
			known := last.unread()
			return itemOutcome{results: restamped(known.results, item, now), diagnostics: known.diagnostics, kept: known, unread: reason, asBefore: true}, true
		}
		// A document of a place that could not be listed is not asked for.
		if reason, notListed := unlisted[key]; notListed {
			kept, _ := keep(reason)
			return kept
		}
		// again takes what was made of the document before for what is made of it now.
		again := func() itemOutcome {
			return itemOutcome{
				results: restamped(outcome.kept.results, item, now), diagnostics: outcome.kept.diagnostics, skipped: outcome.kept.skipped,
				kept: outcome.kept, reused: true,
			}
		}
		// settle records what became of the document, for this run and for the next.
		// What is kept says nothing of this run: not its time, and not the revision the
		// document is at. Both are stated anew when it is used again.
		settle := func() itemOutcome {
			outcome.kept.settled, outcome.kept.extractors = true, applicableIDs
			outcome.kept.skipped, outcome.kept.diagnostics = outcome.skipped, outcome.diagnostics
			outcome.kept.results = restamped(outcome.results, core.SourceItem{}, Unstamped)
			return outcome
		}

		// Its adapter says the document is the one that was worked through before: nothing is
		// read.
		if earlier != nil && earlier.taggedAs(item) {
			outcome.kept = earlier.carry(item)
			if earlier.settledFor(applicableIDs) {
				return again()
			}
		} else {
			outcome.kept = freshly(item, earlier)
		}
		if len(applicable) == 0 {
			outcome.skipped = "no_extractor"
			return settle()
		}
		text, reason := read(item)
		if reason != "" {
			outcome.skipped = reason
			// Too large and not text are what the document is. Anything else may pass.
			if reason == "too_large" || reason == "binary" {
				return settle()
			}
			// A document that is not there any more is gone, and a credential that is refused
			// ends the run. Any other reason is a document that could not be read this time:
			// what the last run made of it stays.
			if reason != core.ReasonNotFound && reason != core.ReasonCredentialRefused {
				if kept, ok := keep(reason); ok {
					kept.skipped = reason
					return kept
				}
				outcome.unread = reason
			}
			return outcome
		}
		hash := core.ContentHashOf(text)
		unread := !outcome.kept.confirmed
		// Noting what was read drops what was kept of another text, and says when a document
		// that its adapter vouched for is not what it was.
		if !outcome.kept.read(hash) {
			outcome.kept, outcome.stale = freshly(item, nil), true
			return outcome
		}
		if unread && earlier != nil && earlier.sameItem(item) && earlier.hash == hash {
			// Read again, and the same text as before.
			outcome.kept = earlier.carry(item)
			if earlier.settledFor(applicableIDs) {
				return again()
			}
		}

		secret := secretOf(item.Locator, text)
		outcome.kept.secret, outcome.kept.written = secret != nil, item.LastWritten()
		behind := func([]string) givenSecrets { return givenSecrets{secret} }
		// An extractor may cite only the document it was given.
		hashOf := func(cited core.Locator) (string, bool) {
			if cited.SourceID != item.Locator.SourceID || cited.Path != item.Locator.Path {
				return "", false
			}
			return secret.hashOf(text, cited.Lines), true
		}
		for _, extractor := range applicable {
			raw, ok := guarded(func() (core.ExtractionResult, error) { return extractor.Extract(item, core.UntrustedText(text)) })
			if !ok {
				failed(extractor)
				continue
			}
			id := extractor.ExtractorID()
			origin := Diagnostic{ExtractorID: &id, Locator: locator}
			outcome.results = append(outcome.results, validate(raw, origin, hashOf, behind, func(diagnostic Diagnostic) {
				outcome.diagnostics = append(outcome.diagnostics, diagnostic)
			}))
		}
		outcome.extracted = true
		return settle()
	}

	// Documents are read and extracted concurrently; what they produced is taken in item order,
	// so the index and the report do not depend on timing.
	outcomes := core.MapWithConcurrency(items, concurrency, extractItem)
	if ctx.Err() != nil {
		return nil, nil, nil, ctx.Err()
	}
	var extracted []core.ExtractionResult
	report.Documents.Listed = len(items) - len(unlisted)
	// The documents that could not be read in this run, each with the reason; and those of
	// them of which what the last run made is kept.
	unreadNow, keptAsBefore := map[string]string{}, map[string]bool{}
	// cannotBeKept notes a document that could not be read and of which nothing is kept. When
	// the index that is there holds evidence of it, the run must not replace that index.
	cannotBeKept := func(key string, locator core.Locator, reason string) {
		if _, heldRecords := heldBefore[key]; heldRecords {
			counted := sourceReports[locator.SourceID]
			counted.Lost = append(counted.Lost, LostDocument{locator.Path, reason})
		}
	}
	for position, outcome := range outcomes {
		counted := sourceReports[items[position].Locator.SourceID]
		key := itemKey(items[position].Locator.SourceID, items[position].Locator.Path)
		kept[key] = outcome.kept
		staleMemory = staleMemory || outcome.stale
		if outcome.extracted {
			report.Documents.Extracted++
		}
		if outcome.reused {
			report.Documents.Reused++
		}
		for _, diagnostic := range outcome.diagnostics {
			emit(diagnostic)
		}
		if outcome.skipped != "" {
			counted.Skipped.add(outcome.skipped)
		}
		if outcome.skipped == core.ReasonCredentialRefused {
			counted.Failed = outcome.skipped
		}
		if outcome.unread != "" {
			unreadNow[key] = outcome.unread
			if !outcome.asBefore {
				cannotBeKept(key, items[position].Locator, outcome.unread)
				continue
			}
			// What the last run made of it, without counting it as worked through.
			keptAsBefore[key] = true
			if outcome.unread == core.ReasonNetworkNotAuthorized {
				report.Documents.NotAsked++
			} else {
				report.Documents.Kept++
			}
			extracted = append(extracted, outcome.results...)
			continue
		}
		if outcome.skipped != "" {
			continue
		}
		counted.Extracted++
		extracted = append(extracted, outcome.results...)
	}
	if failure := failed(); failure != nil {
		return nil, report, failure, nil
	}

	// ------------------------------------------------------------------------------------------
	// Merge
	// ------------------------------------------------------------------------------------------
	evidence, entities := newDraft[core.Evidence](), newDraft[core.Entity]()
	relationships, claims := newDraft[core.Relationship](), newDraft[core.Claim]()
	size := func() int { return evidence.size() + entities.size() + relationships.size() + claims.size() }
	collision := func(id string) { emit(Diagnostic{Code: "id_collision", RecordID: &id}) }

	merge := func(result core.ExtractionResult) {
		if size() >= maxRecords {
			limitHit("maxRecords")
			return
		}
		for _, record := range result.Evidence {
			if evidence.collided[record.ID] {
				continue
			}
			existing, found := evidence.records[record.ID]
			if !found {
				evidence.set(record.ID, record)
				continue
			}
			// Two evidence records that point at the same text are one pointer. The summary is
			// a note for a reader, not part of the pointer, so extractors that cite one
			// document need not agree on it. The first note written stays; a record without
			// one takes the other's.
			if canonicalOf(without(existing.JSON(), "summary")) == canonicalOf(without(record.JSON(), "summary")) {
				if existing.Summary == "" {
					evidence.set(record.ID, record)
				}
				continue
			}
			evidence.delete(record.ID)
			evidence.collided[record.ID] = true
			collision(record.ID)
		}
		mergeInto(entities, result.Entities, func(e *core.Entity) string { return e.ID }, func(e *core.Entity) any { return e.JSON() }, collision)
		mergeInto(relationships, result.Relationships, func(r *core.Relationship) string { return r.ID }, func(r *core.Relationship) any { return r.JSON() }, collision)
		mergeInto(claims, result.Claims, func(c *core.Claim) string { return c.ID }, func(c *core.Claim) any { return c.JSON() }, collision)
	}

	// prune removes records whose references no longer resolve. One pass is enough in this
	// order.
	prune := func() {
		missingEvidence := func(ids []string) bool {
			for _, id := range ids {
				if !evidence.has(id) {
					return true
				}
			}
			return false
		}
		dangling := func(id string) { emit(Diagnostic{Code: "dangling_reference", RecordID: &id}) }
		for _, id := range entities.ids() {
			if missingEvidence(entities.records[id].EvidenceIDs) {
				entities.delete(id)
				dangling(id)
			}
		}
		for _, id := range relationships.ids() {
			edge := relationships.records[id]
			if !entities.has(edge.From) || !entities.has(edge.To) || missingEvidence(edge.EvidenceIDs) {
				relationships.delete(id)
				dangling(id)
			}
		}
		for _, id := range claims.ids() {
			claim := claims.records[id]
			resolves := true
			for _, subject := range claim.SubjectIDs {
				resolves = resolves && entities.has(subject)
			}
			if !resolves || missingEvidence(claim.EvidenceIDs) {
				claims.delete(id)
				dangling(id)
			}
		}
	}
	snapshot := func() core.ExtractionResult {
		return core.ExtractionResult{
			Evidence:      evidence.sorted(),
			Entities:      entities.sorted(),
			Relationships: relationships.sorted(),
			Claims:        claims.sorted(),
		}
	}

	for _, result := range extracted {
		merge(result)
	}
	prune()

	// ------------------------------------------------------------------------------------------
	// Link
	// ------------------------------------------------------------------------------------------
	// textOf reads a listed document for a linker or for a check. A document that was not
	// read in this run yet is now known for what it is; one that was taken for unchanged on the
	// word of its adapter must be what it was.
	textOf := func(locator core.Locator) (string, *remembered, bool) {
		key := itemKey(locator.SourceID, locator.Path)
		item, listed := itemsByKey[key]
		if !listed {
			return "", nil, false
		}
		known := kept[key]
		// A document that could not be read is not asked for again in the same run.
		if _, tried := unreadNow[key]; tried {
			return "", known, false
		}
		text, reason := read(item)
		if reason != "" {
			counted := sourceReports[locator.SourceID]
			switch {
			case reason == core.ReasonCredentialRefused:
				// Counted once for its source, however many documents were asked for.
				if counted.Skipped.Of(reason) == 0 {
					counted.Skipped.add(reason)
				}
				counted.Failed = reason
			case reason == core.ReasonNotFound || reason == "too_large" || reason == "binary" || known.confirmed:
				// Gone, or what the document is; or one whose text this run knows already.
			default:
				// A document no extractor asked for, that could not be read this time: what
				// the last run knew of it stays, as for one an extractor asked for.
				unreadNow[key] = reason
				counted.Skipped.add(reason)
				if last := lastKnown[key]; last != nil && last.settled {
					known = last.unread()
					kept[key], keptAsBefore[key] = known, true
					report.Documents.Kept++
				} else {
					cannotBeKept(key, item.Locator, reason)
				}
			}
			return "", known, false
		}
		if !known.read(core.ContentHashOf(text)) {
			staleMemory = true
		}
		// Looked at also when a secret is known to be there: what a linker makes of the text that it
		// read is rid of it (secretsBehind).
		if secretOf(locator, text) != nil && !known.secret {
			known.secret, known.written = true, item.LastWritten()
		}
		return text, known, true
	}
	readListed := func(locator core.Locator) (string, bool) {
		text, _, found := textOf(locator)
		return text, found
	}
	// hashListed is the hash of a listed document or of lines of it, as evidence states it: empty
	// when a secret stands in them.
	// For a document that did not change, a hash that was checked before is taken as it is.
	hashListed := func(locator core.Locator) (string, bool) {
		known := kept[itemKey(locator.SourceID, locator.Path)]
		if known == nil {
			return "", false
		}
		// A document whose text is not known yet is read first: it may be the one whose lines
		// were checked before.
		text, read := "", false
		if !known.confirmed {
			// What comes back is what is known of the document now: when it could not be read,
			// what the last run knew of it.
			if text, known, read = textOf(locator); !read && (known == nil || !known.confirmed) {
				return "", false
			}
		}
		if locator.Lines == nil && known.secret {
			return "", true
		}
		if locator.Lines == nil && known.hash != "" {
			return known.hash, true
		}
		if locator.Lines != nil {
			if hash, checked := known.line(rangeKey(locator.Lines)); checked {
				return hash, true
			}
		}
		if !read {
			if text, _, read = textOf(locator); !read {
				return "", false
			}
		}
		hash := secretOf(locator, text).hashOf(text, locator.Lines)
		if locator.Lines == nil {
			return hash, true
		}
		known.lines[rangeKey(locator.Lines)] = hash
		return hash, true
	}
	factsFor := func(linkerID string) func(core.Locator, func(core.UntrustedText) any) (any, bool) {
		return func(locator core.Locator, scan func(core.UntrustedText) any) (any, bool) {
			known := kept[itemKey(locator.SourceID, locator.Path)]
			if known == nil {
				return nil, false
			}
			// A document whose text is not known yet is read first: it may be the one that
			// something was kept of.
			text, read := "", false
			if !known.confirmed {
				// What comes back is what is known of the document now: when it could not be
				// read, what the last run knew of it.
				if text, known, read = textOf(locator); !read && (known == nil || !known.confirmed) {
					return nil, false
				}
			}
			if stored, found := known.fact(linkerID); found {
				if value, err := jsonx.Parse(stored); err == nil {
					return value, true
				}
			}
			if !read {
				if text, _, read = textOf(locator); !read {
					return nil, false
				}
			}
			worked, ok := guarded(func() (any, error) { return scan(core.UntrustedText(text)), nil })
			if !ok {
				return nil, false
			}
			if secret := secretOf(locator, text); secret != nil {
				ofMasked, _ := guarded(func() (any, error) { return scan(core.UntrustedText(secret.masked(text))), nil })
				worked = secret.withoutHashesOfSecrets(worked, ofMasked)
			}
			// What a linker gets is what would be stored, so that it works the same from what
			// it just worked out as from what it kept.
			stored, ok := guarded(func() (string, error) { return jsonx.Stringify(worked, 0), nil })
			if !ok {
				return nil, false
			}
			value, err := jsonx.Parse(stored)
			if err != nil {
				return nil, false
			}
			delete(known.facts, linkerID)
			if len(stored) <= maxFactsBytes {
				known.facts[linkerID] = stored
			}
			return value, true
		}
	}
	// secretsBehind says what the documents a record of a linker cites give as secrets, of those whose
	// text was read in this run. What a linker kept of any other is rid of them already (Facts).
	secretsBehind := func(made []core.Evidence) func([]string) givenSecrets {
		locators := make(map[string]core.Locator, len(made))
		for _, record := range made {
			locators[record.ID] = record.Locator
		}
		return func(evidenceIDs []string) givenSecrets {
			var out givenSecrets
			for _, id := range evidenceIDs {
				at, known := locators[id]
				if !known && evidence.has(id) {
					at = evidence.records[id].Locator
				}
				if found, read := judged.Load(itemKey(at.SourceID, at.Path)); read && found.(*secretText) != nil && !slices.Contains(out, found.(*secretText)) {
					out = append(out, found.(*secretText))
				}
			}
			return out
		}
	}
	for _, linker := range input.Linkers {
		if ctx.Err() != nil {
			return nil, nil, nil, ctx.Err()
		}
		id := linker.LinkerID()
		origin := Diagnostic{ExtractorID: &id}
		raw, ok := guarded(func() (core.ExtractionResult, error) {
			return linker.Link(LinkInput{
				Records: snapshot(),
				Items:   items,
				Read: func(locator core.Locator) (core.UntrustedText, bool) {
					text, found := readListed(locator)
					return core.UntrustedText(text), found
				},
				Facts: factsFor(id),
			})
		})
		if ok {
			merge(validate(raw, origin, hashListed, secretsBehind(raw.Evidence), emit))
		} else {
			origin.Code = "linker_error"
			emit(origin)
		}
		prune()
	}

	// ------------------------------------------------------------------------------------------
	// Secrets: nothing detected may reach the index
	// ------------------------------------------------------------------------------------------
	assemble := func() *core.Index {
		records := snapshot()
		return &core.Index{
			Sources:       sourceRecords,
			Evidence:      records.Evidence,
			Entities:      records.Entities,
			Relationships: records.Relationships,
			Claims:        records.Claims,
		}
	}
	redacted, findings := RedactSecrets(assemble())
	evidence.clear()
	for _, record := range redacted.Evidence {
		evidence.set(record.ID, record)
	}
	entities.clear()
	for _, record := range redacted.Entities {
		entities.set(record.ID, record)
	}
	relationships.clear()
	for _, record := range redacted.Relationships {
		relationships.set(record.ID, record)
	}
	claims.clear()
	for _, record := range redacted.Claims {
		claims.set(record.ID, record)
	}
	// The record's ID may be where the secret is, so the diagnostic does not repeat it.
	dropUnredactable := func(ids []string, recordID string, remove func(id string)) {
		for _, id := range ids {
			if text, _ := RedactIdentifier(id); text == recordID {
				remove(id)
				emit(Diagnostic{Code: "secret_unredactable"})
			}
		}
	}
	for _, finding := range findings {
		if finding.Redacted {
			continue
		}
		switch finding.Kind {
		case "evidence":
			dropUnredactable(evidence.ids(), finding.RecordID, evidence.delete)
		case "entity":
			dropUnredactable(entities.ids(), finding.RecordID, entities.delete)
		case "relationship":
			dropUnredactable(relationships.ids(), finding.RecordID, relationships.delete)
		case "claim":
			dropUnredactable(claims.ids(), finding.RecordID, claims.delete)
		}
	}
	prune()

	// Evidence nothing cites any more says nothing; it goes without a diagnostic.
	cited := map[string]bool{}
	for _, record := range entities.records {
		for _, id := range record.EvidenceIDs {
			cited[id] = true
		}
	}
	for _, record := range relationships.records {
		for _, id := range record.EvidenceIDs {
			cited[id] = true
		}
	}
	for _, record := range claims.records {
		for _, id := range record.EvidenceIDs {
			cited[id] = true
		}
	}
	for _, id := range evidence.ids() {
		if !cited[id] {
			evidence.delete(id)
		}
	}

	// ------------------------------------------------------------------------------------------
	// Assemble and check
	// ------------------------------------------------------------------------------------------
	index := assemble()
	index.Sources = redacted.Sources
	// Evidence of a document that could not be read in this run is what a run before captured.
	// It says that it cannot be read now, or, for a source that was not asked, that it is stale:
	// not checked in this run. It keeps the time and the revision it was captured at.
	if len(keptAsBefore) > 0 {
		captured := map[string]*core.Evidence{}
		if input.Previous != nil {
			for i := range input.Previous.Evidence {
				captured[input.Previous.Evidence[i].ID] = &input.Previous.Evidence[i]
			}
		}
		for i := range index.Evidence {
			record := &index.Evidence[i]
			if !keptAsBefore[itemKey(record.Locator.SourceID, record.Locator.Path)] {
				continue
			}
			record.Availability = "inaccessible"
			if notAsked[record.Locator.SourceID] {
				record.Availability = "stale"
			}
			if before, found := captured[record.ID]; found {
				record.CapturedAt, record.Revision = before.CapturedAt, before.Revision
			}
		}
	}
	if previous := input.Previous; previous != nil {
		index.Evidence = carryTimestamps(index.Evidence, previous.Evidence,
			func(e *core.Evidence) string { return e.ID }, func(e *core.Evidence) any { return e.JSON() }, nil)
		index.Entities = carryTimestamps(index.Entities, previous.Entities,
			func(e *core.Entity) string { return e.ID }, func(e *core.Entity) any { return e.JSON() },
			func(record, before *core.Entity) { record.CreatedAt = before.CreatedAt })
		index.Relationships = carryTimestamps(index.Relationships, previous.Relationships,
			func(r *core.Relationship) string { return r.ID }, func(r *core.Relationship) any { return r.JSON() },
			func(record, before *core.Relationship) { record.CreatedAt = before.CreatedAt })
		index.Claims = carryTimestamps(index.Claims, previous.Claims,
			func(c *core.Claim) string { return c.ID }, func(c *core.Claim) any { return c.JSON() },
			func(record, before *core.Claim) { record.CreatedAt = before.CreatedAt })
	}

	inconsistent := func(message string) *core.Failure {
		return &core.Failure{Code: "inconsistent_index", Message: message}
	}
	if _, issues := core.BuildGraph(index, registry); issues != nil {
		messages := make([]string, len(issues))
		for i, issue := range issues {
			messages[i] = issue.Message
		}
		return nil, nil, inconsistent(strings.Join(messages, "\n")), nil
	}
	if len(ScanForSecrets(index)) > 0 {
		return nil, nil, inconsistent("A detected secret could not be removed from the index"), nil
	}

	if failure := failed(); failure != nil {
		return nil, report, failure, nil
	}
	if staleMemory {
		return nil, nil, &core.Failure{Code: "stale_memory", Message: "A document changed without its source saying so; the index must be built without what was remembered"}, nil
	}
	if input.Memory != nil {
		remembered := make(map[string]*remembered, len(kept))
		for key, known := range kept {
			// What was carried over held no secret when it was kept; what is new is looked at.
			if !known.carried {
				if NameHoldsSecret(known.path) {
					continue
				}
				// One whose text was not read this time, whatever the reason, is still the one a
				// secret was found in.
				earlier := lastKnown[key]
				if known.holdsSecret() || known.hash == "" && earlier != nil && earlier.withheld {
					known = withholding(itemsByKey[key])
				}
			}
			// No hash is kept of a text with a secret, and none of one nobody read: what it holds
			// is not known.
			if !known.withheld {
				earlier := lastKnown[key]
				if secret := known.secret || known.hash == "" && earlier != nil && earlier.secret; secret || known.hash == "" {
					known.withoutHash(itemsByKey[key], secret)
				}
			}
			known.carried, known.confirmed, known.prior = false, false, nil
			remembered[key] = known
		}
		input.Memory.config, input.Memory.items = configuration, remembered
	}
	report.Documents.Read = fetched()
	report.Remembered = usedMemory

	report.Records.Sources = len(index.Sources)
	report.Records.Evidence = len(index.Evidence)
	report.Records.Entities = len(index.Entities)
	report.Records.Relationships = len(index.Relationships)
	report.Records.Claims = len(index.Claims)
	report.SecretFindings = findings
	return index, report, nil, nil
}

// mergeInto adds records of one kind. Identical records are one record. Two different records
// under one ID: neither can be trusted to be the one a reference means, so both go, and so
// does whatever refers to them.
func mergeInto[T any](accepted *draft[T], records []T, idOf func(*T) string, toJSON func(*T) any, collision func(id string)) {
	for i := range records {
		record := records[i]
		id := idOf(&record)
		if accepted.collided[id] {
			continue
		}
		existing, found := accepted.records[id]
		if !found {
			accepted.set(id, record)
			continue
		}
		known, cached := accepted.canonical[id]
		if !cached {
			known = canonicalOf(toJSON(existing))
			accepted.canonical[id] = known
		}
		if known != canonicalOf(toJSON(&record)) {
			accepted.delete(id)
			accepted.collided[id] = true
			collision(id)
		}
	}
}

// guarded runs code that reads untrusted input and may fail on it in ways nobody foresaw. A
// failure of any kind, a panic included, is reported as "not ok"; what it said is dropped,
// because it may hold a path or text of a source (ADR 0005).
func guarded[T any](run func() (T, error)) (result T, ok bool) {
	defer func() {
		if recover() != nil {
			var zero T
			result, ok = zero, false
		}
	}()
	result, err := run()
	return result, err == nil
}

// discover lists a source. What it returns is an error to take a reason code from, never one to
// print: an adapter that panicked is reported like one that failed without saying why.
func discover(ctx context.Context, adapter core.SourceAdapter, yield func(core.SourceItem) bool) (err error) {
	defer func() {
		if recover() != nil {
			err = context.Canceled
		}
	}()
	return adapter.Discover(ctx, yield)
}

// newReader returns a function that reads whole documents within the limits and remembers them
// for the rest of the run. It returns the text, or the reason the document is skipped.
func newReader(ctx context.Context, adapters map[string]core.SourceAdapter, maxBytes int, timeout time.Duration) (func(core.SourceItem) (string, string), func() int) {
	var mutex sync.Mutex
	cache := map[string]string{}
	cached := 0
	// Documents asked of their source, each counted once.
	asked := map[string]bool{}
	count := func() int {
		mutex.Lock()
		defer mutex.Unlock()
		return len(asked)
	}
	return func(item core.SourceItem) (string, string) {
		key := itemKey(item.Locator.SourceID, item.Locator.Path)
		mutex.Lock()
		known, found := cache[key]
		mutex.Unlock()
		if found {
			return known, ""
		}
		adapter, ok := adapters[item.Locator.SourceID]
		if !ok {
			return "", "adapter_error"
		}
		if item.SizeBytes > int64(maxBytes) {
			return "", "too_large"
		}
		whole := core.Locator{SourceID: item.Locator.SourceID, Path: item.Locator.Path}
		mutex.Lock()
		asked[key] = true
		mutex.Unlock()
		result, reason := core.FetchWithin(ctx, adapter, whole, maxBytes, timeout)
		if reason != "" {
			return "", reason
		}
		// Text files do not hold NUL. A file that does is not something an extractor can read.
		if strings.IndexByte(result.Text, 0) >= 0 {
			return "", "binary"
		}
		mutex.Lock()
		if cached+len(result.Text) <= cacheBudget {
			cache[key] = result.Text
			cached += len(result.Text)
		}
		mutex.Unlock()
		return result.Text, ""
	}, count
}

// configurationOf names what the work of a run depends on besides the documents: the
// vocabulary of the domains, which extractors and linkers there are, and the size above which
// a document is not read. What was remembered under another configuration is not used.
func configurationOf(domains []core.DomainAdapter, extractors []core.Extractor, linkers []Linker, maxBytes int) string {
	definitions := make([]any, len(domains))
	for i, domain := range domains {
		definitions[i] = domain.Definition.JSON()
	}
	extractorIDs := make([]any, len(extractors))
	for i, extractor := range extractors {
		extractorIDs[i] = extractor.ExtractorID()
	}
	linkerIDs := make([]any, len(linkers))
	for i, linker := range linkers {
		linkerIDs[i] = linker.LinkerID()
	}
	return core.ContentHashOf(jsonx.Stringify(jsonx.Object{
		{Key: "memory", Value: memoryVersion},
		{Key: "domains", Value: definitions},
		{Key: "extractors", Value: extractorIDs},
		{Key: "linkers", Value: linkerIDs},
		{Key: "maxBytesPerDocument", Value: maxBytes},
	}, 0))
}
