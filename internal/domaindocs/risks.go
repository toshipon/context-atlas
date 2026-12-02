package domaindocs

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const riskExtractorID = "risk-sections"

// A heading that opens a section of risks, and the name of a column of risks.
var (
	riskHeading = jstext.MustCompile(`(?:^|\s)(?:known\s+)?risks?$|リスク$`, "i")
	riskColumn  = jstext.MustCompile(`^(?:risks?|リスク)$`, "i")
)

// RiskExtractor reads what a document calls a risk (ADR 0059): each item of the lists of a
// section headed Risk, Risks or リスク, and each row of a table with a column named Risk or リスク.
// A risk is named by its item or its cell and cites its line. Every other column of a row is a
// claim about the risk in the column's words. Nothing else is read as a risk.
type RiskExtractor struct{}

// ExtractorID returns "risk-sections".
func (RiskExtractor) ExtractorID() string { return riskExtractorID }

// AppliesTo reports whether an item is a Markdown document of the source's tree.
func (RiskExtractor) AppliesTo(item core.SourceItem) bool {
	return item.MediaType == "" && pipeline.IsMarkdown(item.Locator.Path)
}

// rowCells is the cells of a line of a Markdown table, or nil for a line that is not one.
func rowCells(line string) []string {
	trimmed := jstext.Trim(line)
	if len(trimmed) < 2 || !strings.HasPrefix(trimmed, "|") || !strings.HasSuffix(trimmed, "|") {
		return nil
	}
	return cellsOf(trimmed)
}

func isDelimiterRow(cells []string) bool {
	for _, cell := range cells {
		if strings.Trim(cell, ":- ") != "" || cell == "" {
			return false
		}
	}
	return len(cells) > 0
}

// Extract reads the risks of one document.
func (RiskExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	records := pipeline.NewRecordBuilder(riskExtractorID, item, content)
	outline := pipeline.ParseOutline(content)
	taken := map[string]int{}
	risk := func(name, description string, line int) string {
		key := projectKey(name)
		if key == "" {
			return ""
		}
		taken[key]++
		if taken[key] > 1 {
			key += "-" + jsonNumber(taken[key])
		}
		id := "risk:" + key
		records.Entity(id, "risk", pipeline.SafeText(name, 200), pipeline.SafeText(description, 500, "A risk "+item.Locator.Path+" names."), "",
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: line, End: line}, "")}})
		return id
	}

	// Tables, wherever they are: a header with a column of risks, a row of dashes, rows.
	inTable := map[int]bool{}
	for line := 1; line+1 <= len(outline.Visible); line++ {
		header := rowCells(outline.Visible[line-1])
		if header == nil || !isDelimiterRow(rowCells(outline.Visible[line])) {
			continue
		}
		column := -1
		for i, name := range header {
			if riskColumn.MatchString(name) && column < 0 {
				column = i
			}
		}
		if column < 0 {
			continue
		}
		for row := line + 2; row <= len(outline.Visible); row++ {
			cells := rowCells(outline.Visible[row-1])
			if cells == nil {
				break
			}
			inTable[row] = true
			if column >= len(cells) || cells[column] == "" {
				continue
			}
			description := ""
			for i, cell := range cells {
				if i != column && i < len(header) && cell != "" && description == "" {
					description = cell
				}
			}
			id := risk(cells[column], description, row)
			if id == "" {
				continue
			}
			for i, cell := range cells {
				if i == column || i >= len(header) || header[i] == "" || cell == "" {
					continue
				}
				records.Claim("claim:"+id+"/"+projectKey(header[i]), []string{id},
					pipeline.SafeText(header[i]+": "+cell, 1000),
					pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: row, End: row}, "")}})
			}
		}
	}

	// Lists under a heading of risks.
	for _, heading := range outline.Headings {
		if !riskHeading.MatchString(jstext.Trim(headingNumber.ReplaceAllString(heading.Text, ""))) {
			continue
		}
		for _, found := range itemsOf(outline, heading.Line+1, pipeline.SectionEnd(outline, heading)) {
			if inTable[found.lines.Start] {
				continue
			}
			risk(nameOf(found.text), found.text, found.lines.Start)
		}
	}
	return records.Result(), nil
}
