// Package workitem is the text in which a remote source hands over one of its items: an issue,
// a change that was proposed for review, a comment, a commit that belongs to a change, a
// document such as a page of a wiki or a file of a drive, the collection it lies in, or a note
// that a part of an item could not be read. The sources write it and the domains read it, so
// that one domain serves every tracker and one every library of documents.
//
// The text is a header of fields, one to a line, then an empty line, then the body as the
// tracker gave it. Whatever a tracker holds, a field is one line and the header ends at the
// first empty line: nothing in a title or a body can add a field.
package workitem

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
)

// The media types of the items a tracker source lists. A source gives a media type only to what
// is not a file of a tree, so nothing takes these for files.
const (
	// An issue or a change.
	ItemMediaType = "text/x-work-item"
	// A comment on an issue or on a change.
	CommentMediaType = "text/x-work-item-comment"
	// A commit that belongs to a change.
	CommitMediaType = "text/x-work-item-commit"
	// A part of an item that could not be read.
	GapMediaType = "text/x-work-item-gap"
	// A document that is kept somewhere other than in a tree of files: a page, a file of a
	// drive. Its body is what a reader sees of it, as Markdown or as plain lines.
	DocumentMediaType = "text/x-source-document"
	// What documents lie in: a space, a folder.
	CollectionMediaType = "text/x-source-collection"
)

// The kinds of document.
const (
	KindIssue   = "issue"
	KindChange  = "change"
	KindComment = "comment"
	KindCommit  = "commit"
	KindGap     = "gap"
	// A document, and what documents lie in.
	KindDocument   = "document"
	KindCollection = "collection"
)

// Reasons a gap may name besides those a source gives for what it could not read
// (core.ReasonNotFound and the like): the part is larger than is read of anything, or it is
// not text this build reads.
const (
	ReasonTooLarge    = "too_large"
	ReasonUnsupported = "unsupported"
)

// Link is a link from one item to another that the tracker itself records.
type Link struct {
	// How the tracker words it, as in "is blocked by".
	Relation string
	// The key of the item the link leads to.
	Key string
}

// Document is one item of a tracker.
type Document struct {
	Kind string
	// What the tracker calls the item. Unique within the source.
	Key string
	// For a comment, a commit and a gap: the key of the item it belongs to.
	On string
	// For a document, and for a collection that is not at the top: the key of what it lies in,
	// and what that is called.
	In        string
	Container string
	Title     string
	// The state the tracker gives, in its own words.
	State string
	// The tracker's own name for the sort of item, when it has one.
	Type string
	// When the source last changed it (RFC 3339), for a document whose source says it is dated:
	// the minutes of a meeting that state no date (ADR 0078). Empty otherwise.
	Modified string
	Labels   []string
	// For a document: what is attached to it, one line each, as the source describes it. Only
	// that an attachment is there is handed over, never what it holds.
	Attachments []string
	Links       []Link
	// For a gap: what could not be read, and the reason code.
	Part   string
	Reason string
	// As the tracker gave it. It is text from a source like any other.
	Body string
}

const (
	maxFieldCharacters = 500
	maxLabels          = 50
	maxLinks           = 100
	// MaxAttachments is how many attachments a header names. A source that has more says so
	// with a gap.
	MaxAttachments = 100
)

// A key is one token. It is what a link names and what an ID is made from.
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/@#-]{0,199}$`)

// ValidKey reports whether text can be the key of an item.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// oneLine makes a value fit one line of a header: every run of white space and of characters
// that end a line or cannot be seen becomes one space.
func oneLine(value string) string {
	var out strings.Builder
	space, count := false, 0
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp) || r == utf8.RuneError {
			space = true
			continue
		}
		if count >= maxFieldCharacters {
			break
		}
		if space && out.Len() > 0 {
			out.WriteByte(' ')
			count++
		}
		space = false
		out.WriteRune(r)
		count++
	}
	text := []rune(out.String())
	if len(text) > maxFieldCharacters {
		text = text[:maxFieldCharacters]
	}
	return strings.TrimRight(string(text), " ")
}

// The fields, in the order they are written.
var fieldOrder = []string{"Key", "Kind", "On", "In", "Container", "Title", "State", "Type", "Modified", "Labels", "Part", "Reason"}

func knownKind(kind string) bool {
	return kind == KindIssue || kind == KindChange || kind == KindComment || kind == KindCommit || kind == KindGap ||
		kind == KindDocument || kind == KindCollection
}

func gapReason(reason string) bool {
	return reason == core.ReasonNotFound || reason == core.ReasonPermissionDenied || reason == core.ReasonRateLimited ||
		reason == core.ReasonTimeout || reason == "adapter_error" || reason == "limit" ||
		reason == ReasonTooLarge || reason == ReasonUnsupported
}

// Render writes a document as text. What cannot be a field is left out, so the text is always
// one that Parse reads, or one that it refuses whole.
func Render(document Document) string {
	var out strings.Builder
	field := func(name, value string) {
		if value = oneLine(value); value != "" {
			out.WriteString(name + ": " + value + "\n")
		}
	}
	field("Key", document.Key)
	field("Kind", document.Kind)
	field("On", document.On)
	field("In", document.In)
	field("Container", document.Container)
	field("Title", document.Title)
	field("State", document.State)
	field("Type", document.Type)
	field("Modified", document.Modified)
	var labels []string
	for _, label := range document.Labels {
		// A comma separates labels, so a label holds none.
		if label = oneLine(strings.ReplaceAll(label, ",", " ")); label != "" && len(labels) < maxLabels {
			labels = append(labels, label)
		}
	}
	field("Labels", strings.Join(labels, ", "))
	field("Part", document.Part)
	field("Reason", document.Reason)
	attachments := 0
	for _, attachment := range document.Attachments {
		if attachment = oneLine(attachment); attachment != "" && attachments < MaxAttachments {
			attachments++
			out.WriteString("Attachment: " + attachment + "\n")
		}
	}
	links := 0
	for _, link := range document.Links {
		relation := oneLine(link.Relation)
		if relation == "" || !ValidKey(link.Key) || links >= maxLinks {
			continue
		}
		links++
		out.WriteString("Link: " + relation + " " + link.Key + "\n")
	}
	if document.Body != "" {
		out.WriteString("\n" + document.Body)
	}
	return out.String()
}

// Parsed is a document as it was read, with the lines its fields are on.
type Parsed struct {
	Document
	lines map[string]int
	// The line of each link, in the order of Links.
	LinkLines []int
	// The line of each attachment, in the order of Attachments.
	AttachmentLines []int
	// The first line of the body; zero when there is none.
	BodyLine int
}

// Line returns the 1-based line of a field, or zero when the document has no such field.
func (p Parsed) Line(field string) int { return p.lines[field] }

// Parse reads the text of a document. It returns false for text that is not one: a document is
// written by a source adapter, never by hand, so anything unexpected in a header means the text
// is something else.
func Parse(text string) (Parsed, bool) {
	parsed := Parsed{lines: map[string]int{}}
	header, body, hasBody := strings.Cut(text, "\n\n")
	if !hasBody {
		header = strings.TrimSuffix(header, "\n")
	}
	values := map[string]string{}
	for position, line := range strings.Split(header, "\n") {
		name, value, found := strings.Cut(line, ": ")
		if !found || value == "" || value != oneLine(value) {
			return Parsed{}, false
		}
		if name == "Link" {
			at := strings.LastIndexByte(value, ' ')
			if at <= 0 || !ValidKey(value[at+1:]) || len(parsed.Links) >= maxLinks {
				return Parsed{}, false
			}
			parsed.Links = append(parsed.Links, Link{Relation: value[:at], Key: value[at+1:]})
			parsed.LinkLines = append(parsed.LinkLines, position+1)
			continue
		}
		if name == "Attachment" {
			if len(parsed.Attachments) >= MaxAttachments {
				return Parsed{}, false
			}
			parsed.Attachments = append(parsed.Attachments, value)
			parsed.AttachmentLines = append(parsed.AttachmentLines, position+1)
			continue
		}
		known := false
		for _, field := range fieldOrder {
			known = known || field == name
		}
		if _, twice := values[name]; !known || twice || (position == 0) != (name == "Key") {
			return Parsed{}, false
		}
		values[name] = value
		parsed.lines[name] = position + 1
	}
	parsed.Key, parsed.Kind, parsed.On = values["Key"], values["Kind"], values["On"]
	parsed.In, parsed.Container = values["In"], values["Container"]
	parsed.Title, parsed.State, parsed.Type = values["Title"], values["State"], values["Type"]
	parsed.Modified = values["Modified"]
	parsed.Part, parsed.Reason = values["Part"], values["Reason"]
	if labels := values["Labels"]; labels != "" {
		parsed.Labels = strings.Split(labels, ", ")
	}
	if !ValidKey(parsed.Key) || !knownKind(parsed.Kind) {
		return Parsed{}, false
	}
	belongs := parsed.Kind == KindComment || parsed.Kind == KindCommit || parsed.Kind == KindGap
	if belongs != (parsed.On != "") || (belongs && !ValidKey(parsed.On)) {
		return Parsed{}, false
	}
	// Only a document and a collection lie in something, and a document always does. What it
	// lies in has a name only when it is given.
	isDocument, isCollection := parsed.Kind == KindDocument, parsed.Kind == KindCollection
	if (parsed.In != "" && !isDocument && !isCollection) || isDocument != (isDocument && parsed.In != "") ||
		(parsed.In != "" && !ValidKey(parsed.In)) || (parsed.Container != "" && parsed.In == "") {
		return Parsed{}, false
	}
	if len(parsed.Attachments) > 0 && !isDocument {
		return Parsed{}, false
	}
	if isGap := parsed.Kind == KindGap; isGap != (parsed.Part != "") || isGap != (parsed.Reason != "") || (isGap && !gapReason(parsed.Reason)) {
		return Parsed{}, false
	}
	if hasBody && body != "" {
		parsed.Body = body
		parsed.BodyLine = strings.Count(header, "\n") + 3
	}
	return parsed, true
}

var (
	commentPath = regexp.MustCompile(`^(.+)/(?:comments|reviews|inline-comments)/([A-Za-z0-9]+)\.[a-z]+$`)
	commitPath  = regexp.MustCompile(`^(.+)/commits/([0-9a-f]{7})[0-9a-f]{33,57}\.[a-z]+$`)
)

// MessageLabel says whether an item is a message, a comment or a commit, and gives a short
// label for it, as in `comment 10001 on issues/ORD-42`. A message backs no entity; when it
// names one, that is recorded with the message as evidence.
func MessageLabel(item core.SourceItem) (string, bool) {
	switch item.MediaType {
	case CommentMediaType:
		if found := commentPath.FindStringSubmatch(item.Locator.Path); found != nil {
			return "comment " + found[2] + " on " + found[1], true
		}
	case CommitMediaType:
		if found := commitPath.FindStringSubmatch(item.Locator.Path); found != nil {
			return "commit " + found[2] + " of " + found[1], true
		}
	}
	return "", false
}
