package domaindocs

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// ---------------------------------------------------------------------------------------------
// The minutes of meetings (ADR 0078)
// ---------------------------------------------------------------------------------------------

const minutesExtractorID = "meeting-minutes"

// What the ID of a decision of a meeting starts with.
const minutesDecision = "decision:minutes/"

// What a section of minutes holds, by its heading, once sectionName has read it.
var (
	decidedSection  = jstext.MustCompile(`^(?:決定|決定事項|決定したこと|決まったこと|決まった事|合意|合意事項|結論|decisions?|decided|agreed|agreements?|outcomes?)$`, "i")
	proposedSection = jstext.MustCompile(`^(?:提案|提案事項|proposals?|proposed)$`, "i")
	todoSection     = jstext.MustCompile(`^(?:todo|to-?dos|宿題|宿題事項|アクション|アクションアイテム|やること|次回までに|タスク|action items?|actions|next steps|follow-?ups?)$`, "i")

	// An item of a list at the top of its section: `- text`, `* text`, `1. text`, with a box of
	// a task list taken off.
	minutesListItem = regexp.MustCompile(`^ {0,3}(?:[-*+]|[0-9]{1,3}[.)])\s+(?:\[[ xX]\]\s+)?(.+?)\s*$`)
	// Who an item is for, which is not recorded: `（担当: …）`, `(owner: …)`, `@name`.
	assignee = regexp.MustCompile(`\s*[（(]\s*(?:担当|担当者|owner|assignee)\s*[:：][^)）]*[)）]|\s+@[A-Za-z0-9_.-]+`)
	// A date as minutes write one: 2026-11-20, 2026/11/20, 2026.11.20, 2026年11月20日.
	writtenDate = regexp.MustCompile(`(20[0-9]{2}|19[0-9]{2})\s*(?:[-/.]|年)\s*([0-9]{1,2})\s*(?:[-/.]|月)\s*([0-9]{1,2})`)
	// The words of an item that say why: only then is a reason recorded.
	reasonWords = jstext.MustCompile(`\b(?:because|since|due to|so that|as the)\b|ため|ので`, "i")
)

// How many lines at the top of the minutes a date is looked for in.
const linesOfTheDate = 10

// MinutesExtractor reads the minutes of meetings: the documents of the sources whose
// configuration says they hold minutes. A section headed as what was decided, proposed or left to
// do gives a record of each item of its list, or of the section when it has none. A decision is
// a decision entity, confirmed because the minutes say it was decided; a proposal is one with the
// status proposal; what is left to do is an issue. Each names the date of the meeting, and says
// why only where its own item does. Who was there and who an item is for are not recorded.
type MinutesExtractor struct {
	Sources map[string]bool
}

// ExtractorID returns "meeting-minutes".
func (MinutesExtractor) ExtractorID() string { return minutesExtractorID }

// AppliesTo reports whether an item is a document of a source of minutes: a document a library
// hands over, or a Markdown file.
func (e MinutesExtractor) AppliesTo(item core.SourceItem) bool {
	if !e.Sources[item.Locator.SourceID] {
		return false
	}
	return item.MediaType == workitem.DocumentMediaType || (item.MediaType == "" && pipeline.IsMarkdown(item.Locator.Path))
}

// meetingDate is the date of a meeting and the line that says it; inferred when it is when the
// minutes were last changed.
type meetingDate struct {
	day      string
	line     int
	inferred bool
}

func dateIn(text string) string {
	found := writtenDate.FindStringSubmatch(jstext.FoldWidth(text))
	if found == nil {
		return ""
	}
	month, _ := strconv.Atoi(found[2])
	day, _ := strconv.Atoi(found[3])
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return ""
	}
	return found[1] + "-" + twoDigits(month) + "-" + twoDigits(day)
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// Extract reads the minutes of one meeting.
func (MinutesExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	start, key, title := 1, "", ""
	var date meetingDate
	if item.MediaType == workitem.DocumentMediaType {
		parsed, ok := workitem.Parse(content)
		if !ok || parsed.Kind != workitem.KindDocument || parsed.BodyLine == 0 {
			return core.ExtractionResult{}, nil
		}
		start, key, title = parsed.BodyLine, parsed.Key, parsed.Title
		if day := dateIn(parsed.Title); day != "" {
			date = meetingDate{day: day, line: parsed.Line("Title")}
		}
		if date.day == "" {
			if day := dateIn(parsed.Modified); day != "" {
				// Kept until the body has been looked at: a date it states comes first.
				date = meetingDate{day: day, line: parsed.Line("Modified"), inferred: true}
			}
		}
	} else {
		key = strings.TrimSuffix(item.Locator.Path, ".md")
		title = stemOf(item.Locator.Path)
	}
	outline := pipeline.ParseOutline(content)
	var sections []pipeline.Heading
	for _, heading := range outline.Headings {
		if heading.Line < start {
			continue
		}
		if heading.Level == 1 && item.MediaType != workitem.DocumentMediaType && title == stemOf(item.Locator.Path) {
			title = heading.Text
			if day := dateIn(heading.Text); day != "" && date.day == "" {
				date = meetingDate{day: day, line: heading.Line}
			}
			continue
		}
		sections = append(sections, heading)
	}
	if date.day == "" || date.inferred {
		for line := start; line < min(start+linesOfTheDate, len(outline.Visible)+1); line++ {
			if day := dateIn(outline.Visible[line-1]); day != "" {
				date = meetingDate{day: day, line: line}
				break
			}
		}
	}
	if date.day == "" {
		if day := dateIn(item.Locator.Path); day != "" {
			date = meetingDate{day: day, inferred: true}
		}
	}

	records := pipeline.NewRecordBuilder(minutesExtractorID, item, content)
	meeting := pipeline.SafeText(title, 120, key)
	named := meeting
	if date.day != "" {
		named = date.day + " " + meeting
	}
	prefix := "minutes/" + pipeline.RecordKey(strings.ReplaceAll(key, "#", "/"))
	count := 0
	record := func(kind string, line int, text string) {
		text = jstext.Trim(assignee.ReplaceAllString(text, ""))
		if text == "" {
			return
		}
		count++
		lines := &core.Lines{Start: line, End: line}
		evidence := []core.Evidence{records.Evidence(lines, pipeline.SafeText(text, 300))}
		name := pipeline.SafeText(named+": "+text, 200)
		standing, entityType, verb := core.ConfirmedDecision, "decision", "Decided"
		switch kind {
		case "proposed":
			standing, verb = core.Proposal, "Proposed"
		case "todo":
			standing, entityType, verb = core.ConfirmedFact, "issue", "Left to do"
		}
		id := entityType + ":" + prefix + "/" + strconv.Itoa(count)
		records.Entity(id, entityType, name, pipeline.SafeText(text, 500), "", pipeline.Asserted{Evidence: evidence, Status: standing})
		if entityType == "decision" {
			records.Claim("claim:"+id+"/decision", []string{id}, pipeline.SafeText(text, 1000), pipeline.Asserted{Evidence: evidence, Status: standing})
			if reasonWords.MatchString(text) {
				records.Claim("claim:"+id+"/context", []string{id}, pipeline.SafeText("Context, as the minutes state it: "+text, 1000), pipeline.Asserted{Evidence: evidence})
			} else {
				records.Claim("claim:"+id+"/context", []string{id}, "The minutes do not say why this was decided.", pipeline.Asserted{Status: core.Unknown})
			}
		}
		switch {
		case date.day == "":
			records.Claim("claim:"+id+"/date", []string{id}, "The minutes state no date.", pipeline.Asserted{Status: core.Unknown})
		case date.line == 0:
			records.Claim("claim:"+id+"/date", []string{id},
				pipeline.SafeText(verb+" at a meeting of "+date.day+" ("+meeting+"), as the name of its minutes says.", 1000),
				pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: 0.6})
		case date.inferred:
			records.Claim("claim:"+id+"/date", []string{id},
				pipeline.SafeText("The minutes of "+meeting+" state no date; they were last changed on "+date.day+".", 1000),
				pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: date.line, End: date.line}, "Modified")}, Status: core.Inference, Confidence: 0.6})
		default:
			records.Claim("claim:"+id+"/date", []string{id},
				pipeline.SafeText(verb+" at the meeting of "+date.day+" ("+meeting+"), as its minutes say.", 1000),
				pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&core.Lines{Start: date.line, End: date.line}, "Date")}})
		}
	}
	for _, section := range sections {
		name := sectionName(section.Text)
		kind := ""
		switch {
		case decidedSection.MatchString(name):
			kind = "decided"
		case proposedSection.MatchString(name):
			kind = "proposed"
		case todoSection.MatchString(name):
			kind = "todo"
		default:
			continue
		}
		end := pipeline.SectionEnd(outline, section)
		listed := false
		for line := section.Line + 1; line <= end; line++ {
			if found := minutesListItem.FindStringSubmatch(outline.Visible[line-1]); found != nil {
				listed = true
				record(kind, line, found[1])
			}
		}
		if !listed {
			paragraph := pipeline.FirstParagraph(outline, section.Line+1, end, nil)
			for line := section.Line + 1; line <= end && paragraph != ""; line++ {
				if !jstext.IsBlank(outline.Visible[line-1]) {
					record(kind, line, paragraph)
					break
				}
			}
		}
	}
	return records.Result(), nil
}

// MinutesDomain is the domain of the minutes of meetings, read from the sources given. It adds no
// vocabulary: what a meeting decided is a decision, what it left to do an issue.
func MinutesDomain(sources map[string]bool) core.DomainAdapter {
	return core.DomainAdapter{
		Definition: &core.DomainDefinition{
			ID:          "minutes",
			Version:     "0.1.0",
			Description: "What meetings decided, proposed and left to do, from their minutes, for the sources that hold minutes",
		},
		Extractors: []core.Extractor{MinutesExtractor{Sources: sources}},
	}
}
