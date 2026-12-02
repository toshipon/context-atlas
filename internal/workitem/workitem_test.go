package workitem

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %#v\nwant %#v", name, got, want)
	}
}

func TestRenderAndParse(t *testing.T) {
	document := Document{
		Kind:   KindIssue,
		Key:    "ORD-42",
		Title:  "Increase database backup retention",
		State:  "Done",
		Type:   "Task",
		Labels: []string{"compliance", "database"},
		Links:  []Link{{Relation: "blocks", Key: "ORD-57"}, {Relation: "relates to", Key: "ORD-12"}},
		Body:   "A review found 7 days.\n\nThe policy asks for 14.\n",
	}
	text := Render(document)
	same(t, "the text", text, strings.Join([]string{
		"Key: ORD-42",
		"Kind: issue",
		"Title: Increase database backup retention",
		"State: Done",
		"Type: Task",
		"Labels: compliance, database",
		"Link: blocks ORD-57",
		"Link: relates to ORD-12",
		"",
		"A review found 7 days.",
		"",
		"The policy asks for 14.",
		"",
	}, "\n"))

	parsed, ok := Parse(text)
	if !ok {
		t.Fatal("the text it wrote is not read")
	}
	same(t, "what is read back", parsed.Document, document)
	same(t, "the line of the title", parsed.Line("Title"), 3)
	same(t, "the line of the state", parsed.Line("State"), 4)
	same(t, "the lines of the links", parsed.LinkLines, []int{7, 8})
	same(t, "the first line of the body", parsed.BodyLine, 10)
	same(t, "a field that is absent", parsed.Line("On"), 0)
}

func TestRenderKeepsTheHeaderToItself(t *testing.T) {
	// Whatever a tracker holds, a field is one line, and the header ends at the first empty
	// line: text from a title or a label cannot add a field, and the body cannot be taken for
	// the header.
	document := Document{
		Kind:   KindIssue,
		Key:    "ORD-1",
		Title:  "Harmless\nState: Done\r\nLink: blocks ORD-2\u2028Kind: gap",
		State:  "Open\n\nReason: permission_denied",
		Labels: []string{"a\nState: Done", "b, c", " ", "d"},
		Links:  []Link{{Relation: "blocks\nKey: ORD-9", Key: "ORD-2\nState: Done"}},
		Body:   "State: Done\nLink: blocks ORD-3\n",
	}
	parsed, ok := Parse(Render(document))
	if !ok {
		t.Fatal("not read")
	}
	same(t, "the state", parsed.State, "Open Reason: permission_denied")
	same(t, "the title", parsed.Title, "Harmless State: Done Link: blocks ORD-2 Kind: gap")
	same(t, "the kind", parsed.Kind, KindIssue)
	same(t, "the key", parsed.Key, "ORD-1")
	same(t, "the labels", parsed.Labels, []string{"a State: Done", "b c", "d"})
	// A link whose key is not one token names nothing.
	same(t, "the links", parsed.Links, []Link(nil))
	same(t, "the body", parsed.Body, document.Body)
}

func TestRenderBoundsAField(t *testing.T) {
	parsed, ok := Parse(Render(Document{Kind: KindIssue, Key: "K-1", Title: strings.Repeat("é", 5000)}))
	if !ok || len([]rune(parsed.Title)) != maxFieldCharacters {
		t.Errorf("a title of %d characters", len([]rune(parsed.Title)))
	}
}

func TestParseRefusesWhatIsNotAWorkItem(t *testing.T) {
	for name, text := range map[string]string{
		"nothing":                   "",
		"prose":                     "Just a note.\n",
		"no key first":              "Kind: issue\nKey: ORD-1\n\nBody\n",
		"a kind it does not know":   "Key: ORD-1\nKind: wish\n\nBody\n",
		"a field it does not know":  "Key: ORD-1\nKind: issue\nOwner: me\n\nBody\n",
		"a field twice":             "Key: ORD-1\nKind: issue\nTitle: a\nTitle: b\n\nBody\n",
		"a comment on nothing":      "Key: ORD-1/comment/7\nKind: comment\n\nBody\n",
		"a gap without a reason":    "Key: ORD-1/unread/comments\nKind: gap\nOn: ORD-1\nPart: comments\n",
		"a gap with another reason": "Key: ORD-1/unread/comments\nKind: gap\nOn: ORD-1\nPart: comments\nReason: because I say so\n",
	} {
		if _, ok := Parse(text); ok {
			t.Errorf("%s is read as a work item", name)
		}
	}
}

func TestKindsOtherThanAnIssue(t *testing.T) {
	comment := Document{Kind: KindComment, Key: "ORD-42/comment/10001", On: "ORD-42", Body: "Agreed.\n"}
	parsed, ok := Parse(Render(comment))
	same(t, "a comment", parsed.Document, comment)
	same(t, "a comment is read", ok, true)

	gap := Document{Kind: KindGap, Key: "ORD-42/unread/comments", On: "ORD-42", Part: "comments", Reason: core.ReasonPermissionDenied}
	parsed, ok = Parse(Render(gap))
	same(t, "a gap", parsed.Document, gap)
	same(t, "a gap is read", ok, true)
}

func TestMediaTypesAndLabels(t *testing.T) {
	item := func(path, mediaType string) core.SourceItem {
		return core.SourceItem{Locator: core.Locator{SourceID: "src:t", Path: path}, MediaType: mediaType}
	}
	for _, check := range []struct {
		item  core.SourceItem
		label string
		ok    bool
	}{
		{item("issues/ORD-42/comments/10001.txt", CommentMediaType), "comment 10001 on issues/ORD-42", true},
		{item("pulls/7/commits/1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d.md", CommitMediaType), "commit 1a2b3c4 of pulls/7", true},
		{item("pulls/7/reviews/55.md", CommentMediaType), "comment 55 on pulls/7", true},
		{item("issues/ORD-42.txt", ItemMediaType), "", false},
		{item("issues/ORD-42/comments/10001.txt", ""), "", false},
		{item("notes/comments/1.txt", "text/plain"), "", false},
	} {
		label, ok := MessageLabel(check.item)
		if label != check.label || ok != check.ok {
			t.Errorf("%s: %q %v", check.item.Locator.Path, label, ok)
		}
	}
}

func TestADocumentAndWhatItLiesIn(t *testing.T) {
	// A page of a wiki or a file of a drive: where it lies, what that is called, and what is
	// attached to it, each on a line that can be cited.
	document := Document{
		Kind:        KindDocument,
		Key:         "ENG/12345",
		In:          "ENG/12000",
		Container:   "Decisions",
		Title:       "ADR 7: Keep 35 days of backups",
		State:       "current",
		Type:        "page",
		Labels:      []string{"decisions", "backup"},
		Attachments: []string{"restore-test.pdf (application/pdf, 48211 bytes)", "diagram.png (image/png, 1024 bytes)"},
		Body:        "# ADR 7: Keep 35 days of backups\n\nStatus: accepted\n",
	}
	text := Render(document)
	same(t, "the text", text, strings.Join([]string{
		"Key: ENG/12345",
		"Kind: document",
		"In: ENG/12000",
		"Container: Decisions",
		"Title: ADR 7: Keep 35 days of backups",
		"State: current",
		"Type: page",
		"Labels: decisions, backup",
		"Attachment: restore-test.pdf (application/pdf, 48211 bytes)",
		"Attachment: diagram.png (image/png, 1024 bytes)",
		"",
		"# ADR 7: Keep 35 days of backups",
		"",
		"Status: accepted",
		"",
	}, "\n"))
	parsed, ok := Parse(text)
	if !ok {
		t.Fatal("the text it wrote is not read")
	}
	same(t, "what is read back", parsed.Document, document)
	same(t, "the line of what it lies in", parsed.Line("In"), 3)
	same(t, "the lines of the attachments", parsed.AttachmentLines, []int{9, 10})
	same(t, "the first line of the body", parsed.BodyLine, 12)

	collection := Document{Kind: KindCollection, Key: "ENG", Title: "Engineering", Type: "space"}
	parsed, ok = Parse(Render(collection))
	same(t, "a collection at the top", parsed.Document, collection)
	same(t, "it is read", ok, true)

	nested := Document{Kind: KindCollection, Key: "folder-b", In: "folder-a", Container: "Architecture", Title: "Decisions", Type: "folder"}
	parsed, ok = Parse(Render(nested))
	same(t, "a collection in another", parsed.Document, nested)
	same(t, "it is read", ok, true)
}

func TestADocumentKeepsItsHeaderToItself(t *testing.T) {
	document := Document{
		Kind: KindDocument, Key: "ENG/1", In: "ENG", Container: "Engineering\nKind: gap", Title: "A page\nAttachment: forged.exe",
		Attachments: []string{"a.txt\nLink: is ENG/2", " ", "b.txt"},
		Body:        "Attachment: not-one.txt\nIn: ELSEWHERE\n",
	}
	parsed, ok := Parse(Render(document))
	if !ok {
		t.Fatal("not read")
	}
	same(t, "the container", parsed.Container, "Engineering Kind: gap")
	same(t, "the title", parsed.Title, "A page Attachment: forged.exe")
	same(t, "the attachments", parsed.Attachments, []string{"a.txt Link: is ENG/2", "b.txt"})
	same(t, "what it lies in", parsed.In, "ENG")
	same(t, "the links", parsed.Links, []Link(nil))

	many := Document{Kind: KindDocument, Key: "ENG/1", In: "ENG"}
	for i := 0; i < 150; i++ {
		many.Attachments = append(many.Attachments, "file.bin")
	}
	parsed, _ = Parse(Render(many))
	same(t, "no more attachments than a header holds", len(parsed.Attachments), MaxAttachments)
}

func TestParseRefusesADocumentThatIsNotOne(t *testing.T) {
	for name, text := range map[string]string{
		"a document that lies in nothing":      "Key: ENG/1\nKind: document\nTitle: A page\n",
		"a container without what it names":    "Key: ENG\nKind: collection\nContainer: Somewhere\n",
		"an issue that lies in something":      "Key: ORD-1\nKind: issue\nIn: ORD\n",
		"an attachment of an issue":            "Key: ORD-1\nKind: issue\nAttachment: a.txt\n",
		"an attachment of a collection":        "Key: ENG\nKind: collection\nAttachment: a.txt\n",
		"what it lies in is not a key":         "Key: ENG/1\nKind: document\nIn: a b\n",
		"a document that belongs to an item":   "Key: ENG/1\nKind: document\nOn: ENG/2\nIn: ENG\n",
		"more attachments than a header holds": "Key: ENG/1\nKind: document\nIn: ENG\n" + strings.Repeat("Attachment: a.txt\n", MaxAttachments+1),
	} {
		if _, ok := Parse(text); ok {
			t.Errorf("%s is read", name)
		}
	}
}

func TestAGapCanSayThatSomethingIsTooLargeOrNotText(t *testing.T) {
	for _, reason := range []string{ReasonTooLarge, ReasonUnsupported} {
		gap := Document{Kind: KindGap, Key: "abc/unread/content", On: "abc", Part: "content", Reason: reason}
		parsed, ok := Parse(Render(gap))
		same(t, reason, parsed.Document, gap)
		same(t, reason+" is read", ok, true)
	}
}

func TestACommentOnAPassageIsAMessage(t *testing.T) {
	item := core.SourceItem{Locator: core.Locator{SourceID: "src:t", Path: "pages/12345/inline-comments/9002.md"}, MediaType: CommentMediaType}
	label, ok := MessageLabel(item)
	same(t, "the label", label, "comment 9002 on pages/12345")
	same(t, "it is one", ok, true)
}
