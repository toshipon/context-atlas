package domaindocs

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const requirementExtractorID = "requirement-headings"

var (
	// A key such as `REQ-001` at the start of a heading, not running on into a letter or digit.
	keyedHeading = regexp.MustCompile(`^(([A-Z][A-Z0-9]{1,9})-\d{1,6})(?:[^A-Za-z0-9]|$)`)
	// In a document named for requirements, every keyed heading is one.
	requirementsDocument = jstext.MustCompile(`requirement|specification|(?:^|[-_.])(?:reqs?|spec)(?:[-_.]|$)|要件|仕様`, "i")
	// So it is in a document whose title says it holds requirements.
	requirementsTitle = jstext.MustCompile(`requirements|specification|要件|仕様`, "i")
)

// Prefixes that mean a requirement wherever the heading is.
var requirementPrefixes = map[string]bool{"REQ": true, "NFR": true, "FR": true, "SR": true, "BR": true, "UR": true}

// RequirementExtractor reads requirements: headings that start with a key, such as
// `## REQ-001 Backup retention`.
//
// Each becomes a requirement entity that cites its section, and its first paragraph becomes a
// claim. Both are confirmed facts in the sense of ADR 0004: the document states them. Whether a
// requirement is met is not something a heading says.
type RequirementExtractor struct{}

// ExtractorID returns "requirement-headings".
func (RequirementExtractor) ExtractorID() string { return requirementExtractorID }

// AppliesTo reports whether an item is a Markdown document of the source's tree. A source gives
// a media type to what is not a file of its tree, such as an issue or a message; those are read
// by whoever knows what they are.
func (RequirementExtractor) AppliesTo(item core.SourceItem) bool {
	return item.MediaType == "" && pipeline.IsMarkdown(item.Locator.Path)
}

// Extract reads the requirements of one document.
func (RequirementExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	records := pipeline.NewRecordBuilder(requirementExtractorID, item, content)
	outline := pipeline.ParseOutline(content)
	path := item.Locator.Path
	anyPrefix := requirementsDocument.MatchString(path[strings.LastIndexByte(path, '/')+1:])
	for _, heading := range outline.Headings {
		if heading.Level == 1 {
			anyPrefix = anyPrefix || requirementsTitle.MatchString(heading.Text)
			break
		}
	}

	for _, heading := range outline.Headings {
		// A key may be written in full-width letters and digits: ＲＥＱ－００１ is REQ-001.
		found := keyedHeading.FindStringSubmatch(jstext.FoldWidth(heading.Text))
		if found == nil {
			continue
		}
		key, prefix := found[1], found[2]
		if !anyPrefix && !requirementPrefixes[prefix] {
			continue
		}
		end := pipeline.SectionEnd(outline, heading)
		evidence := records.Evidence(&core.Lines{Start: heading.Line, End: end}, pipeline.SafeText(heading.Text, 300))
		text := pipeline.FirstParagraph(outline, heading.Line+1, end, nil)
		id := "requirement:" + key
		records.Entity(id, "requirement", pipeline.SafeText(heading.Text, 200),
			pipeline.SafeText(pipeline.FirstSentence(text), 500, key+" has a heading and no text."), "",
			pipeline.Asserted{Evidence: []core.Evidence{evidence}})
		if text != "" {
			records.Claim("claim:"+id+"/text", []string{id}, pipeline.SafeText(text, 1000),
				pipeline.Asserted{Evidence: []core.Evidence{evidence}})
		}
	}
	return records.Result(), nil
}

// Domain is the documentation domain.
func Domain() core.DomainAdapter {
	return core.DomainAdapter{
		Definition: &core.DomainDefinition{
			ID:          "docs",
			Version:     "0.1.0",
			Description: "Decision records, requirements and the project a README names, written in Markdown",
		},
		Extractors: []core.Extractor{DecisionRecordExtractor{}, RequirementExtractor{}, ProjectExtractor{}, IssueFileExtractor{}, RiskExtractor{}},
	}
}
