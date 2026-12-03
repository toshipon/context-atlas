// Package pipeline is the write path: it builds an index from sources. It has the helpers
// extractors and linkers use, the secret scan, a reader for Markdown and the reference linker.
// It touches a source only through an adapter.
package pipeline

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Helpers for extractors and linkers. They mint IDs from natural keys, hash the text evidence
// points at, and fill the fields every record of a deterministic extractor shares.

const maxKeyLength = 160

var (
	// `#` is left out: it introduces the line range of an evidence ID.
	keyCharacters     = regexp.MustCompile(`^[A-Za-z0-9._:/@-]+$`)
	fingerprintSuffix = regexp.MustCompile(`@[0-9a-f]{16}$`)
)

const hexDigits = "0123456789abcdef"

// fingerprint is FNV-1a, twice with different offsets, over the UTF-16 code units of the text:
// enough to tell apart keys that sanitize alike.
func fingerprint(text string) string {
	a, b := uint32(0x811c9dc5), uint32(0x01000193)
	mix := func(unit uint32) {
		a = (a ^ unit) * 0x01000193
		b = (b^unit)*0x811c9dc5 + 0x9e3779b9
	}
	for _, r := range text {
		if r >= 0x10000 {
			high, low := utf16.EncodeRune(r)
			mix(uint32(high))
			mix(uint32(low))
		} else {
			mix(uint32(r))
		}
	}
	var out [16]byte
	for i := 0; i < 8; i++ {
		out[i] = hexDigits[(a>>(28-4*i))&0xF]
		out[8+i] = hexDigits[(b>>(28-4*i))&0xF]
	}
	return string(out[:])
}

// RecordKey turns a natural key (a path, an address) into text an ID may contain. A key that is
// already valid is kept, so IDs stay readable. Anything else is sanitized and given a
// fingerprint of the original, so that two keys do not share an ID because they sanitize to the
// same text. A key that already looks fingerprinted is fingerprinted again, so no key can pose
// as another's.
//
// The fingerprint is not cryptographic. If two keys ever did collide, the pipeline would see
// two different records under one ID, drop both and report it.
func RecordKey(naturalKey string) string {
	if keyCharacters.MatchString(naturalKey) && len(naturalKey) <= maxKeyLength && !fingerprintSuffix.MatchString(naturalKey) {
		return naturalKey
	}
	// A secret in the key is replaced before the key is made readable: once its quotes and
	// separators are gone it would no longer be recognized, and it would be stored in an ID.
	// The fingerprint is still that of the key as it was.
	shown, _ := RedactIdentifier(naturalKey)
	var readable strings.Builder
	for _, r := range shown {
		if readable.Len() >= maxKeyLength-17 {
			break
		}
		switch {
		case r < 0x80 && (r == '.' || r == '_' || r == ':' || r == '/' || r == '-' ||
			(r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')):
			readable.WriteRune(r)
		case r >= 0x10000:
			// Two code units in the reference, each replaced.
			readable.WriteString("__")
		default:
			readable.WriteByte('_')
		}
	}
	text := readable.String()
	if len(text) > maxKeyLength-17 {
		text = text[:maxKeyLength-17]
	}
	return text + "@" + fingerprint(naturalKey)
}

// RelationshipID mints the ID of an edge. The length of `from` comes first, so the ID says
// where `from` ends: two different edges cannot produce the same ID however their entity IDs
// are spelled.
func RelationshipID(relationshipType, from, to string) string {
	return "rel:" + RecordKey(strconv.Itoa(jstext.Len16(from))+"/"+from+"/"+relationshipType+"/"+to)
}

// EvidenceID mints the ID of an evidence record from what it points at.
func EvidenceID(locator core.Locator) string {
	if locator.Lines == nil {
		return "ev:" + RecordKey(locator.Path)
	}
	lineRange := strconv.Itoa(locator.Lines.Start)
	if locator.Lines.Start != locator.Lines.End {
		lineRange += "-" + strconv.Itoa(locator.Lines.End)
	}
	return "ev:" + RecordKey(locator.Path) + "#L" + lineRange
}

// SafeText returns one line of safe text, at most maxLength characters, never blank.
//
// The characters core's schema refuses in stored text (control, format, private use,
// surrogates, line and paragraph separators) are cleaned here, so that one odd character does
// not cost a whole record; the schema remains the check.
func SafeText(value string, maxLength int, fallback ...string) string {
	var clean strings.Builder
	space := false
	for _, r := range value {
		if unicode.In(r, unicode.Cf, unicode.Co, unicode.Cs) {
			continue
		}
		if jstext.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp) {
			space = true
			continue
		}
		if space && clean.Len() > 0 {
			clean.WriteByte(' ')
		}
		space = false
		clean.WriteRune(r)
	}
	text := clean.String()
	if text == "" {
		if len(fallback) > 0 {
			return fallback[0]
		}
		return "(empty)"
	}
	characters := []rune(text)
	if len(characters) <= maxLength {
		return text
	}
	// The pipeline looks for secrets after this. A secret that the cut goes through would no
	// longer look like one, and what is left of it would be stored: the cut is made before it.
	cut := len(string(characters[:maxLength-1]))
	// Looked for once, and only as far beyond the cut as a secret can be told from: what
	// makes it recognizable (a closing quote, the end of a token) is next to it.
	scanned := min(len(text), cut+secretLookahead)
	for scanned < len(text) && !utf8.RuneStart(text[scanned]) {
		scanned--
	}
	spans := secretSpans(text[:scanned])
	for moved := true; moved; {
		moved = false
		for _, secret := range spans {
			if secret[0] < cut && cut < secret[1] {
				cut, moved = secret[0], true
			}
		}
	}
	return jstext.TrimEnd(text[:cut]) + "…"
}

// How far past a cut the text is examined for a secret that the cut goes through.
const secretLookahead = 64 * 1024

// Unstamped is the placeholder timestamp of a record that leaves a builder. Extractors read no
// clock; the pipeline stamps records with the time of the run.
const Unstamped = "1970-01-01T00:00:00Z"

// Asserted is what a builder needs to know about an assertion.
type Asserted struct {
	Evidence []core.Evidence
	// Empty means confirmed_fact.
	Status string
	// Zero means 1: a deterministic reading of the cited text.
	Confidence float64
}

// RecordBuilder collects the records made from one source item.
type RecordBuilder struct {
	extractorID string
	item        core.SourceItem
	content     string
	// Byte offset at which each line starts, found when the first line range is cited.
	lineStarts []int

	evidence      []core.Evidence
	evidenceByID  map[string]int
	entities      []core.Entity
	relationships []core.Relationship
	claims        []core.Claim
}

// NewRecordBuilder returns a builder for the records of one item. content is the whole text of
// the item.
func NewRecordBuilder(extractorID string, item core.SourceItem, content string) *RecordBuilder {
	return &RecordBuilder{extractorID: extractorID, item: item, content: content, evidenceByID: map[string]int{}}
}

// selected is the text of a line range, found without scanning the content again.
func (b *RecordBuilder) selected(lines *core.Lines) string {
	if lines == nil {
		return b.content
	}
	if b.lineStarts == nil {
		b.lineStarts = []int{0}
		for i := 0; i < len(b.content); i++ {
			if b.content[i] == '\n' {
				b.lineStarts = append(b.lineStarts, i+1)
			}
		}
	}
	count := len(b.lineStarts)
	if lines.Start > count || lines.End < lines.Start {
		return ""
	}
	start := b.lineStarts[lines.Start-1]
	if lines.End >= count {
		return b.content[start:]
	}
	// Up to, and without, the line break that ends the last line.
	return b.content[start : b.lineStarts[lines.End]-1]
}

// Evidence returns evidence for the whole item (lines nil) or for a line range of it. Asking
// twice for the same lines gives the same record, with the summary of the first call.
func (b *RecordBuilder) Evidence(lines *core.Lines, summary string) core.Evidence {
	locator := core.Locator{SourceID: b.item.Locator.SourceID, Path: b.item.Locator.Path}
	if lines != nil {
		copied := *lines
		locator.Lines = &copied
	}
	if position, found := b.evidenceByID[EvidenceID(locator)]; found {
		return b.evidence[position]
	}
	return b.EvidenceAt(lines, core.ContentHashOf(b.selected(lines)), summary)
}

// EvidenceAt returns evidence for the whole item (lines nil) or for a line range of it, for
// text whose hash is already known: for whoever kept the hash and no longer holds the text. The
// run checks the hash against the document like any other. Asking for lines that were asked
// for before gives the record of the first call.
func (b *RecordBuilder) EvidenceAt(lines *core.Lines, contentHash, summary string) core.Evidence {
	locator := core.Locator{SourceID: b.item.Locator.SourceID, Path: b.item.Locator.Path}
	if lines != nil {
		copied := *lines
		locator.Lines = &copied
	}
	id := EvidenceID(locator)
	if position, found := b.evidenceByID[id]; found {
		return b.evidence[position]
	}
	record := core.Evidence{
		ID: id, Locator: locator, Revision: b.item.Revision, ContentHash: contentHash,
		CapturedAt: Unstamped, Summary: summary, Availability: "available",
	}
	b.evidenceByID[id] = len(b.evidence)
	b.evidence = append(b.evidence, record)
	return record
}

func (b *RecordBuilder) assertion(input Asserted) core.Assertion {
	status := input.Status
	if status == "" {
		status = core.ConfirmedFact
	}
	confidence := input.Confidence
	if confidence == 0 {
		confidence = 1
	}
	ids := make([]string, len(input.Evidence))
	for i, record := range input.Evidence {
		ids[i] = record.ID
	}
	return core.Assertion{
		Status:      status,
		EvidenceIDs: ids,
		Confidence:  confidence,
		AssertedBy:  core.Asserter{Kind: "extractor", ID: b.extractorID},
		CreatedAt:   Unstamped,
		UpdatedAt:   Unstamped,
	}
}

// Entity adds an entity. configPath is empty for an entity that has none.
func (b *RecordBuilder) Entity(id, entityType, name, description, configPath string, asserted Asserted) {
	b.entities = append(b.entities, core.Entity{
		ID: id, Type: entityType, Name: name, Description: description, ConfigPath: configPath,
		Assertion: b.assertion(asserted),
	})
}

// Relationship adds an edge and mints its ID.
func (b *RecordBuilder) Relationship(relationshipType, from, to string, asserted Asserted) {
	b.relationships = append(b.relationships, core.Relationship{
		ID: RelationshipID(relationshipType, from, to), Type: relationshipType, From: from, To: to,
		Assertion: b.assertion(asserted),
	})
}

// Claim adds a claim.
func (b *RecordBuilder) Claim(id string, subjectIDs []string, statement string, asserted Asserted) {
	b.claims = append(b.claims, core.Claim{ID: id, SubjectIDs: subjectIDs, Statement: statement, Assertion: b.assertion(asserted)})
}

// Result returns everything created so far.
func (b *RecordBuilder) Result() core.ExtractionResult {
	return core.ExtractionResult{Evidence: b.evidence, Entities: b.entities, Relationships: b.relationships, Claims: b.claims}
}
