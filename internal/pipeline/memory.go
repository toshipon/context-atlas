package pipeline

import (
	"sort"
	"strconv"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Memory is what a run remembers of the documents it worked through, so that the next run can
// leave alone a document that did not change: what the extractors made of it, what each linker
// worked out from it, and the hashes of the lines that were cited.
//
// It holds records and hashes, and whatever a linker chose to keep; it holds no document. Of a
// document of which a record holds a detected secret it holds only that it was there and when it
// was last written: nothing made of it, and no hash, so it is worked through in every run. Of one
// whose text alone holds a secret it holds what was made of it, and no hash the secret could be
// tried by (ADR 0189).
//
// A run gives the same index with a memory as without one. What it rests on:
//
//   - A document is taken for unchanged when its adapter gives it the tag it had (see
//     core.SourceItem.ContentTag), or when it was read again and hashes to what it did.
//   - An extractor returns the same for the same path, media type and text, and a linker works
//     the same out of the same text. Both are functions of the document alone.
//   - Everything that needs more than one document is done anew in every run: merging, linking
//     from what the linkers kept, redaction, pruning and the final checks.
type Memory struct {
	// What the remembered work depends on besides the documents: the domains, the extractors
	// and the linkers, and the limit that decides what is read.
	config string
	items  map[string]*remembered
}

// remembered is what is kept of one document.
type remembered struct {
	sourceID, path string
	mediaType      string
	size           int64
	// As the adapter gave it; empty when it gave none.
	tag string
	// Of the whole text; empty when the text was never read.
	hash string

	// What became of the document: the extractors that applied, and either a reason it was
	// skipped for good (no_extractor, too_large, binary) or what they returned. False when
	// neither is known, as for a document that could not be read this time.
	settled     bool
	extractors  []string
	skipped     string
	results     []core.ExtractionResult
	diagnostics []Diagnostic

	// Something that would be kept holds a detected secret, so nothing is but the place, the
	// size, the media type and when the document was last written (core.SourceItem.LastWritten).
	// The hash of its text is not, nor its tag, which may be one: whoever knows the rest of the
	// text could try values for the secret until one hashes to it.
	withheld bool
	written  string
	// The text holds a detected secret, and what is kept of it does not: no hash of the text is
	// kept, nor a tag that may be one, and the hash of a range of lines with a secret is empty.
	secret bool

	// Hashes of line ranges of the text, each checked against the text: `start-end`.
	lines map[string]string
	// What each linker kept, as JSON text, by the ID of the linker.
	facts map[string]string

	// For the run that holds it: the text is known to be the one this was made of.
	confirmed bool
	// For the run that holds it: nothing here was made in this run.
	carried bool
	// For the run that holds it: what the run before remembered of the document at this place.
	// Once the text is known to be the same, the lines and the facts kept there are taken from
	// it as they are asked for. What no one asks for is not kept on, so a memory holds what the
	// last run used and nothing older.
	prior *remembered
}

// NewMemory returns a memory that holds nothing. A run given it works every document through
// and fills it.
func NewMemory() *Memory { return &Memory{items: map[string]*remembered{}} }

// Documents returns how many documents are remembered, so that a run can leave them alone.
func (m *Memory) Documents() int {
	count := 0
	for _, kept := range m.items {
		if !kept.withheld {
			count++
		}
	}
	return count
}

// Item is what a memory says of one document: enough to tell whether it changed.
type Item struct {
	Locator    core.Locator
	MediaType  string
	SizeBytes  int64
	ContentTag string
	// Of the whole text; empty when the text was never read.
	ContentHash string
	// A secret was detected in what was made of the document: it has no tag and no hash, nothing
	// made of it is kept, and Written, when it was last written, is all there is to tell whether
	// it changed.
	Withheld bool
	// A secret was detected in its text alone: it has no hash, and a tag only when that is none.
	Secret  bool
	Written string
}

// Unchanged reports whether a document with a secret is, by its size and the time it was last
// written, the one that was indexed.
func (i Item) Unchanged(item core.SourceItem) bool {
	return i.MediaType == item.MediaType && i.SizeBytes == item.SizeBytes && i.Written == item.LastWritten()
}

// Items returns the documents a memory holds, ordered by source and path.
func (m *Memory) Items() []Item {
	keys := make([]string, 0, len(m.items))
	for key := range m.items {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return jstext.Less(keys[i], keys[j]) })
	out := make([]Item, len(keys))
	for i, key := range keys {
		kept := m.items[key]
		out[i] = Item{
			Locator: core.Locator{SourceID: kept.sourceID, Path: kept.path}, MediaType: kept.mediaType,
			SizeBytes: kept.size, ContentTag: kept.tag, ContentHash: kept.hash,
			Withheld: kept.withheld, Secret: kept.secret, Written: kept.written,
		}
	}
	return out
}

func (r *remembered) sameItem(item core.SourceItem) bool {
	return r.mediaType == item.MediaType && r.size == item.SizeBytes
}

// taggedAs reports whether the adapter says the item holds what this was made of.
func (r *remembered) taggedAs(item core.SourceItem) bool {
	return r.sameItem(item) && item.ContentTag != "" && item.ContentTag == r.tag
}

func (r *remembered) settledFor(extractors []string) bool {
	if !r.settled || len(r.extractors) != len(extractors) {
		return false
	}
	for i := range extractors {
		if r.extractors[i] != extractors[i] {
			return false
		}
	}
	return true
}

// carry returns what is kept on of a document that did not change: what became of it. The
// lines and the facts are taken over as they are asked for.
func (r *remembered) carry(item core.SourceItem) *remembered {
	out := *r
	out.tag, out.confirmed, out.carried, out.prior = item.ContentTag, true, true, r
	if r.secret {
		out.written = item.LastWritten()
	}
	out.lines, out.facts = map[string]string{}, map[string]string{}
	return &out
}

// unread returns what is kept on of a document that cannot be read in this run: everything, as
// it was, but for its tag. Without one, the next run asks for the document again instead of
// taking the word of its source that nothing changed: it reads it if it can, and if the text
// is the one this was made of, nothing is worked through again.
func (r *remembered) unread() *remembered {
	out := *r
	out.tag = ""
	out.confirmed, out.carried, out.prior = true, true, nil
	out.lines, out.facts = make(map[string]string, len(r.lines)), make(map[string]string, len(r.facts))
	for key, hash := range r.lines {
		out.lines[key] = hash
	}
	for linker, kept := range r.facts {
		out.facts[linker] = kept
	}
	return &out
}

// freshly returns what is known of a document before anything was made of it in this run.
func freshly(item core.SourceItem, earlier *remembered) *remembered {
	out := &remembered{
		sourceID: item.Locator.SourceID, path: item.Locator.Path, mediaType: item.MediaType, size: item.SizeBytes, tag: item.ContentTag,
		lines: map[string]string{}, facts: map[string]string{},
	}
	if earlier != nil && earlier.sameItem(item) && earlier.hash != "" {
		out.prior = earlier
	}
	return out
}

// read notes that the text of the document was read and what it hashes to. It returns false
// when the document was taken for one whose text is another.
func (r *remembered) read(hash string) bool {
	switch {
	case r.hash == hash:
	case r.confirmed && r.hash != "":
		return false
	case r.prior != nil && r.prior.hash == hash:
		// The text that was remembered: the lines and the facts kept of it hold for it.
		r.hash = hash
	default:
		r.hash, r.prior = hash, nil
	}
	r.confirmed = true
	return true
}

// line returns the hash of a line range that was checked against this text, in this run or in
// the one before.
func (r *remembered) line(key string) (string, bool) {
	if hash, checked := r.lines[key]; checked {
		return hash, true
	}
	if r.confirmed && r.prior != nil {
		if hash, checked := r.prior.lines[key]; checked {
			r.lines[key] = hash
			return hash, true
		}
	}
	return "", false
}

// fact returns what a linker kept of this text, in this run or in the one before.
func (r *remembered) fact(linkerID string) (string, bool) {
	if kept, found := r.facts[linkerID]; found {
		return kept, true
	}
	if r.confirmed && r.prior != nil {
		if kept, found := r.prior.facts[linkerID]; found {
			r.facts[linkerID] = kept
			return kept, true
		}
	}
	return "", false
}

func rangeKey(lines *core.Lines) string {
	return strconv.Itoa(lines.Start) + "-" + strconv.Itoa(lines.End)
}

// Facts larger than this are worked out again in every run instead of being kept.
const maxFactsBytes = 256 * 1024

// holdsSecret reports whether something that would be kept of a document holds a detected
// secret. What was made of such a document is not remembered: what is written next to the index
// holds none, like the index.
func (r *remembered) holdsSecret() bool {
	for _, result := range r.results {
		if _, findings := RedactSecrets(&core.Index{Evidence: result.Evidence, Entities: result.Entities, Relationships: result.Relationships, Claims: result.Claims}); len(findings) > 0 {
			return true
		}
	}
	for _, diagnostic := range r.diagnostics {
		if diagnostic.RecordID != nil {
			if text, _ := RedactIdentifier(*diagnostic.RecordID); text != *diagnostic.RecordID {
				return true
			}
		}
	}
	// What a linker kept is looked at as the text it is, not as it is written down: written as
	// JSON, a secret between quotes no longer looks like one.
	for _, kept := range r.facts {
		value, err := jsonx.Parse(kept)
		if err != nil || holdsSecretText(value, 0) {
			return true
		}
	}
	return false
}

// NameHoldsSecret reports whether the path of a document holds a detected secret. Such a
// document is remembered in no way. Nothing of it is in the index either: evidence names the
// path it points into, so every record of it is dropped.
func NameHoldsSecret(path string) bool {
	text, _ := RedactIdentifier(path)
	return text != path
}

// withholding is what is kept of a document with a secret.
func withholding(item core.SourceItem) *remembered {
	return &remembered{
		sourceID: item.Locator.SourceID, path: item.Locator.Path, mediaType: item.MediaType, size: item.SizeBytes,
		withheld: true, written: item.LastWritten(),
	}
}

// withoutHash takes from what is kept of a document the hash of its text and the tag that may be
// one. secret says that a secret was detected in the text; otherwise nobody read it.
func (r *remembered) withoutHash(item core.SourceItem, secret bool) {
	r.hash = ""
	if r.tag != "" {
		r.tag = item.KeptTag()
	}
	if secret && !r.secret {
		r.secret, r.written = true, item.LastWritten()
	}
}

// holdsSecretText reports whether any text in a JSON value, a key included, holds a detected
// secret. A value nested deeper than anything a linker keeps counts as holding one.
func holdsSecretText(value any, depth int) bool {
	if depth > 64 {
		return true
	}
	detected := ReadsAsSecret
	switch found := value.(type) {
	case string:
		return detected(found)
	case []any:
		for _, element := range found {
			if holdsSecretText(element, depth+1) {
				return true
			}
		}
	case jsonx.Object:
		for _, member := range found {
			if detected(member.Key) || holdsSecretText(member.Value, depth+1) {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------------------------
// As text
// ---------------------------------------------------------------------------------------------

const memoryVersion = 1

func stringsJSON(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func mapJSON(values map[string]string) jsonx.Object {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return jstext.Less(keys[i], keys[j]) })
	out := jsonx.Object{}
	for _, key := range keys {
		out = append(out, jsonx.Member{Key: key, Value: values[key]})
	}
	return out
}

// Serialize returns the memory as text: one JSON document, the same for the same memory.
func (m *Memory) Serialize() string {
	keys := make([]string, 0, len(m.items))
	for key := range m.items {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return jstext.Less(keys[i], keys[j]) })
	items := make([]any, len(keys))
	for i, key := range keys {
		kept := m.items[key]
		results := make([]any, len(kept.results))
		for position, result := range kept.results {
			results[position] = result.JSON()
		}
		diagnostics := make([]any, len(kept.diagnostics))
		for position, diagnostic := range kept.diagnostics {
			diagnostics[position] = diagnostic.JSON()
		}
		object := jsonx.Object{
			{Key: "sourceId", Value: kept.sourceID},
			{Key: "path", Value: kept.path},
			{Key: "mediaType", Value: kept.mediaType},
			{Key: "size", Value: float64(kept.size)},
			{Key: "tag", Value: kept.tag},
			{Key: "hash", Value: kept.hash},
			{Key: "settled", Value: kept.settled},
			{Key: "extractors", Value: stringsJSON(kept.extractors)},
			{Key: "skipped", Value: kept.skipped},
			{Key: "results", Value: results},
			{Key: "diagnostics", Value: diagnostics},
			{Key: "lines", Value: mapJSON(kept.lines)},
			{Key: "facts", Value: mapJSON(kept.facts)},
		}
		if kept.withheld {
			object = append(object, jsonx.Member{Key: "withheld", Value: kept.written})
		}
		if kept.secret {
			object = append(object, jsonx.Member{Key: "secret", Value: kept.written})
		}
		items[i] = object
	}
	return jsonx.Stringify(jsonx.Object{
		{Key: "version", Value: memoryVersion},
		{Key: "config", Value: m.config},
		{Key: "items", Value: items},
	}, 0) + "\n"
}

func memberText(object jsonx.Object, key string) (string, bool) {
	value, _ := object.Get(key)
	text, ok := value.(string)
	return text, ok
}

func memberTexts(object jsonx.Object, key string) ([]string, bool) {
	value, _ := object.Get(key)
	list, ok := value.([]any)
	out := make([]string, 0, len(list))
	for _, element := range list {
		text, isText := element.(string)
		ok = ok && isText
		out = append(out, text)
	}
	return out, ok
}

func memberMap(object jsonx.Object, key string) (map[string]string, bool) {
	value, _ := object.Get(key)
	members, ok := value.(jsonx.Object)
	out := make(map[string]string, len(members))
	for _, member := range members {
		text, isText := member.Value.(string)
		ok = ok && isText
		out[member.Key] = text
	}
	return out, ok
}

func diagnosticFromJSON(value any) (Diagnostic, bool) {
	object, ok := value.(jsonx.Object)
	if !ok {
		return Diagnostic{}, false
	}
	out := Diagnostic{}
	out.Code, ok = memberText(object, "code")
	if id, present := memberText(object, "extractorId"); present {
		out.ExtractorID = &id
	}
	if id, present := memberText(object, "recordId"); present {
		out.RecordID = &id
	}
	if value, present := object.Get("locator"); present {
		locator, isObject := value.(jsonx.Object)
		sourceID, _ := memberText(locator, "sourceId")
		path, _ := memberText(locator, "path")
		ok = ok && isObject
		out.Locator = &DiagnosticLocator{SourceID: sourceID, Path: path}
	}
	return out, ok
}

// ParseMemory reads what Serialize wrote. It returns false for text that is anything else, and
// a run then starts with an empty memory: nothing is ever reused from text that is not whole.
//
// What it returns has passed no schema. A run that reuses it still ends with the checks every
// run ends with, and an index is validated when it is written.
func ParseMemory(text string) (*Memory, bool) {
	value, err := jsonx.Parse(text)
	if err != nil {
		return nil, false
	}
	object, ok := value.(jsonx.Object)
	if !ok {
		return nil, false
	}
	if version, _ := object.Get("version"); version != float64(memoryVersion) {
		return nil, false
	}
	memory := NewMemory()
	if memory.config, ok = memberText(object, "config"); !ok {
		return nil, false
	}
	list, _ := object.Get("items")
	items, ok := list.([]any)
	if !ok {
		return nil, false
	}
	for _, element := range items {
		item, isObject := element.(jsonx.Object)
		if !isObject {
			return nil, false
		}
		kept := &remembered{}
		var valid [9]bool
		kept.sourceID, valid[0] = memberText(item, "sourceId")
		kept.path, valid[1] = memberText(item, "path")
		kept.mediaType, valid[2] = memberText(item, "mediaType")
		kept.tag, valid[3] = memberText(item, "tag")
		kept.hash, valid[4] = memberText(item, "hash")
		kept.skipped, valid[5] = memberText(item, "skipped")
		kept.extractors, valid[6] = memberTexts(item, "extractors")
		kept.lines, valid[7] = memberMap(item, "lines")
		kept.facts, valid[8] = memberMap(item, "facts")
		for _, passed := range valid {
			if !passed {
				return nil, false
			}
		}
		if _, present := item.Get("withheld"); present {
			if kept.written, kept.withheld = memberText(item, "withheld"); !kept.withheld {
				return nil, false
			}
		}
		if _, present := item.Get("secret"); present {
			if kept.written, kept.secret = memberText(item, "secret"); !kept.secret {
				return nil, false
			}
		}
		size, _ := item.Get("size")
		number, isNumber := size.(float64)
		settled, _ := item.Get("settled")
		isSettled, isBool := settled.(bool)
		results, _ := item.Get("results")
		resultList, isList := results.([]any)
		diagnostics, _ := item.Get("diagnostics")
		diagnosticList, isDiagnostics := diagnostics.([]any)
		if !isNumber || !isBool || !isList || !isDiagnostics || !core.Valid(core.LocatorSchema, core.Locator{SourceID: kept.sourceID, Path: kept.path}.JSON()) {
			return nil, false
		}
		kept.size, kept.settled = int64(number), isSettled
		for _, entry := range resultList {
			result, isResult := core.ExtractionResultFromJSON(entry)
			if !isResult {
				return nil, false
			}
			kept.results = append(kept.results, result)
		}
		for _, entry := range diagnosticList {
			diagnostic, isDiagnostic := diagnosticFromJSON(entry)
			if !isDiagnostic {
				return nil, false
			}
			kept.diagnostics = append(kept.diagnostics, diagnostic)
		}
		key := itemKey(kept.sourceID, kept.path)
		if _, twice := memory.items[key]; twice {
			return nil, false
		}
		memory.items[key] = kept
	}
	return memory, true
}
