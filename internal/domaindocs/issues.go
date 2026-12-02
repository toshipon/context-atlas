package domaindocs

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const issueExtractorID = "issue-files"

// An issue key: a project's letters, a dash and a number, as trackers write them.
var issueKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}-[0-9]{1,7}$`)

// IssueFileExtractor reads an issue a repository keeps as a JSON file: an object with a `key`
// such as `ORD-42` and a `summary` (ADR 0057). The issue is described by its summary; its status
// and type are claims of what the file records. Nothing is read from its description. A JSON
// file of another shape gives nothing. The issues of a tracker source are read by the tracker
// domain.
type IssueFileExtractor struct{}

// ExtractorID returns "issue-files".
func (IssueFileExtractor) ExtractorID() string { return issueExtractorID }

// AppliesTo reports whether an item is a JSON file.
func (IssueFileExtractor) AppliesTo(item core.SourceItem) bool {
	return strings.HasSuffix(strings.ToLower(item.Locator.Path), ".json")
}

// fieldLine is the line on which a JSON text names a member at the top of its object: the
// first line holding `"name":`.
func fieldLine(lines []string, name string) int {
	for position, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), `"`+name+`"`) {
			return position + 1
		}
	}
	return 0
}

// Extract reads one issue file.
func (IssueFileExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	records := pipeline.NewRecordBuilder(issueExtractorID, item, content)
	parsed, err := jsonx.Parse(content)
	if err != nil {
		return records.Result(), nil
	}
	object, ok := parsed.(jsonx.Object)
	if !ok {
		return records.Result(), nil
	}
	text := func(name string) string {
		value, _ := object.Get(name)
		out, _ := value.(string)
		return out
	}
	key, summary := text("key"), text("summary")
	lines := strings.Split(content, "\n")
	summaryLine := fieldLine(lines, "summary")
	if !issueKey.MatchString(key) || strings.TrimSpace(summary) == "" || summaryLine == 0 {
		return records.Result(), nil
	}
	id := "issue:" + key
	records.Entity(id, "issue", key, pipeline.SafeText(summary, 500, "Issue "+key+"."), "",
		pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: summaryLine, End: summaryLine}, key)}})
	recorded := func(field, part, statement string) {
		line := fieldLine(lines, field)
		if line == 0 || strings.TrimSpace(text(field)) == "" {
			return
		}
		records.Claim("claim:"+id+"/"+part, []string{id}, pipeline.SafeText(statement, 1000),
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: line, End: line}, field)}})
	}
	// The words of the tracker's own claims, so that they read the same wherever an issue is
	// kept.
	recorded("status", "state", "Recorded state: "+pipeline.SafeText(text("status"), 200)+".")
	recorded("type", "type", "Recorded type: "+pipeline.SafeText(text("type"), 200)+".")
	return records.Result(), nil
}
