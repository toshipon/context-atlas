package pipeline

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

func list(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}

func TestRecordKeysEqualTheReference(t *testing.T) {
	paritytest.Check(t, "pipeline.json", "recordKey", func(input string) any {
		lines := func(start, end int) core.Locator {
			return core.Locator{SourceID: "s", Path: input, Lines: &core.Lines{Start: start, End: end}}
		}
		return jsonx.Object{
			{Key: "key", Value: RecordKey(input)},
			{Key: "relationship", Value: RelationshipID("depends_on", input, "to/"+input)},
			{Key: "evidence", Value: EvidenceID(lines(3, 3))},
			{Key: "range", Value: EvidenceID(lines(3, 9))},
			{Key: "whole", Value: EvidenceID(core.Locator{SourceID: "s", Path: input})},
		}
	})
	paritytest.Check(t, "pipeline.json", "longKey", func(input string) any { return RecordKey(input) })
}

func TestSafeTextEqualsTheReference(t *testing.T) {
	paritytest.Check(t, "pipeline.json", "safeText", func(input string) any {
		return []any{SafeText(input, 5), SafeText(input, 40), SafeText(input, 300, "fallback")}
	})
}

func TestRedactTextEqualsTheReference(t *testing.T) {
	paritytest.Check(t, "pipeline.json", "redactText", func(input string) any {
		text, rules := RedactText(input)
		return jsonx.Object{{Key: "text", Value: text}, {Key: "rules", Value: list(rules)}}
	})
}

func TestMarkdownReaderEqualsTheReference(t *testing.T) {
	metadata := jstext.MustCompile(`^\w+:`, "")
	paritytest.Check(t, "pipeline.json", "markdown", func(input string) any {
		outline := ParseOutline(input)
		headings := make([]any, len(outline.Headings))
		sections := make([]any, len(outline.Headings))
		for i, heading := range outline.Headings {
			headings[i] = jsonx.Object{{Key: "level", Value: heading.Level}, {Key: "text", Value: heading.Text}, {Key: "line", Value: heading.Line}}
			end := SectionEnd(outline, heading)
			paragraph := FirstParagraph(outline, heading.Line+1, end, nil)
			sections[i] = []any{end, paragraph, FirstSentence(paragraph)}
		}
		return jsonx.Object{
			{Key: "outline", Value: jsonx.Object{{Key: "visible", Value: list(outline.Visible)}, {Key: "headings", Value: headings}}},
			{Key: "without", Value: list(WithoutComments(input))},
			{Key: "sections", Value: sections},
			{Key: "opening", Value: FirstParagraph(outline, 1, len(outline.Visible), metadata.MatchString)},
		}
	})
}
