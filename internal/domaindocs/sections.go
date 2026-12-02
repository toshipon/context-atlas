package domaindocs

import (
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/workitem"
)

const sectionExtractorID = "document-sections"

// SectionType is the type of a section of a document.
const SectionType = "sections:section"

const (
	// Sections read from one document, at most.
	maxSections = 500
	// Headings above a section that its description names, at most.
	maxSectionDepth = 6
)

// SectionExtractor records the headings of a document as sections (ADR 0027): a section cites
// the lines from its heading to the end of what it heads, and is part of the section above it.
// Only its heading and where it is are recorded; its text is fetched through the source when
// it is wanted, as for every piece of evidence. It reads the documents of the sources it is
// given and of no other: a source asks for sections in its configuration.
type SectionExtractor struct {
	Sources map[string]bool
}

// ExtractorID returns "document-sections".
func (SectionExtractor) ExtractorID() string { return sectionExtractorID }

// AppliesTo reports whether an item is a Markdown file, or a document a library source hands
// over, of a source that asked for sections.
func (e SectionExtractor) AppliesTo(item core.SourceItem) bool {
	if !e.Sources[item.Locator.SourceID] {
		return false
	}
	return (item.MediaType == "" && pipeline.IsMarkdown(item.Locator.Path)) || item.MediaType == workitem.DocumentMediaType
}

// Extract records the sections of one document.
func (SectionExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	records := pipeline.NewRecordBuilder(sectionExtractorID, item, content)
	outline := pipeline.ParseOutline(content)
	prefix := "section:" + item.Locator.SourceID + "/" + item.Locator.Path + ":"

	type open struct {
		level    int
		ordinal  string
		id, path string
		children int
	}
	var stack []open
	topLevel := 0
	for count, heading := range outline.Headings {
		if count >= maxSections {
			break
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= heading.Level {
			stack = stack[:len(stack)-1]
		}
		name := pipeline.SafeText(heading.Text, 200, "(untitled)")
		var ordinal, path, parent string
		if len(stack) == 0 {
			topLevel++
			ordinal, path = strconv.Itoa(topLevel), name
		} else {
			above := &stack[len(stack)-1]
			above.children++
			ordinal, path, parent = above.ordinal+"."+strconv.Itoa(above.children), above.path+" › "+name, above.id
		}
		if len(stack) >= maxSectionDepth {
			path = strings.Join([]string{stack[0].path, "…", name}, " › ")
		}
		id := pipeline.RecordKey(prefix + ordinal)
		evidence := records.Evidence(&core.Lines{Start: heading.Line, End: pipeline.SectionEnd(outline, heading)}, name)
		asserted := pipeline.Asserted{Evidence: []core.Evidence{evidence}}
		records.Entity(id, SectionType, name, pipeline.SafeText(path, 500), "", asserted)
		if parent != "" {
			records.Relationship("part_of", id, parent, asserted)
		}
		stack = append(stack, open{level: heading.Level, ordinal: ordinal, id: id, path: path})
	}
	return records.Result(), nil
}

// SectionsDomain is the domain of the sections of documents, read from the sources given.
func SectionsDomain(sources map[string]bool) core.DomainAdapter {
	return core.DomainAdapter{
		Definition: &core.DomainDefinition{
			ID:          "sections",
			Version:     "0.1.0",
			Description: "The sections of documents, by their headings, for the sources that ask for them",
			EntityTypes: []core.EntityTypeDefinition{{
				Name:        SectionType,
				Description: "A part of a document under one heading, with the headings above it",
			}},
		},
		Extractors: []core.Extractor{SectionExtractor{Sources: sources}},
	}
}
