// Package domaindocs reads project documentation in Markdown: decision records, requirement
// headings and the project a README names. It adds no vocabulary: decisions, requirements and
// projects are core types, so this domain is extractors only.
package domaindocs

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/workitem"
)

const decisionExtractorID = "decision-records"

var (
	decisionDirectory = jstext.MustCompile(`(?:^|\/)(?:adrs?|decisions|decision-records|architecture-decisions|意思決定(?:記録)?|決定記録|設計判断)\/[^/]+$`, "i")
	notARecord        = jstext.MustCompile(`^(?:readme|index|template)\.`, "i")

	statusLine = jstext.MustCompile(`^ {0,3}(?:[-*+]\s+)?[*_]{0,2}(?:status|ステータス|状態)[*_]{0,2}\s*[:：]\s*[*_]{0,2}\s*(.+?)\s*$`, "i")
	// A line of the header such as `Date: ...` or `日付：...`: a name of a few words, then a colon.
	metadataLine = jstext.MustCompile(`^ {0,3}(?:[-*+]\s+)?[*_]{0,2}(?:[A-Za-z][\w ]{0,20}|[\p{Han}\p{Hiragana}\p{Katakana}ー]{1,12})[*_]{0,2}\s*[:：]`, "")

	// The sections of a record, by their names once `sectionName` has taken off a number and
	// what stands in brackets after the name. A Japanese name is matched whole, or as the start
	// or end of the name where it says the same with more words (背景と課題, 決定の背景); a
	// heading that only starts like the decision (決定の結果) is not it.
	decisionSection = jstext.MustCompile(`^decision|^(?:決定|決定事項|決定内容|結論|意思決定)$`, "i")
	contextSection  = jstext.MustCompile(`^(?:context|background|motivation|problem|rationale|why)\b|^(?:背景|経緯|コンテキスト|動機|課題|問題|理由|根拠)|(?:背景|経緯|理由|根拠)$`, "i")
	statusSection   = jstext.MustCompile(`^(?:status|ステータス|状態)$`, "i")

	// A number before the name of a section: `2.`, `2)`, `(2)`, `第2章`, `②`, `二、`. Full-width
	// digits and brackets are folded before this is matched.
	sectionNumber = regexp.MustCompile(`^(?:第\s*[0-9一二三四五六七八九十百]+\s*[章節項条部]|[0-9]+(?:\.[0-9]+)*(?:[.)、]|\s)|\([0-9]+\)|[\x{2460}-\x{2473}\x{3251}-\x{325F}\x{32B1}-\x{32BF}]|[一二三四五六七八九十]+[、.])\s*`)
	// What stands after the name: a translation in brackets, a colon.
	sectionTail = regexp.MustCompile(`\s*(?:\([^()]*\)|【[^【】]*】)?\s*:?\s*$`)

	// The word a status starts with: English letters, or Japanese written without spaces.
	statusWord = regexp.MustCompile(`[A-Za-z]+|[\p{Han}\p{Hiragana}\p{Katakana}ー]+`)
	// The extension of a file name.
	extension = regexp.MustCompile(`\.[^.]+$`)
	// `0003-name` is record 3. `2026-01-name` is a date, and a year is not a record number: the
	// separator must not be followed by a digit.
	numberedStem  = regexp.MustCompile(`^(\d{1,6})[-_ .](?:[^0-9]|$)`)
	numberedTitle = jstext.MustCompile(`^ADR[- ]?(\d{1,6})\b`, "i")
	// A directory that only says "documentation" adds nothing to where a set of records is.
	documentationDirectory = jstext.MustCompile(`^(?:docs?|documentation)$`, "i")
	trailingStops          = jstext.MustCompile(`[.。\s]+$`, "")
)

// What a status word says about whether the decision stands. A word in neither list says
// nothing this extractor can rely on. A Japanese word is matched whole: 承認待ち and 未承認 are
// in neither list, so they are not taken for 承認.
var (
	adopted    = words("accepted approved adopted implemented done active final superseded deprecated replaced 承認 承認済 承認済み 承認された 採用 採用済み 採択 採択済み 決定 決定済み 確定 実装済 実装済み 完了 廃止 廃止済み 非推奨 置き換え 置き換え済み 置き換えられた 置換 置換済み")
	notAdopted = words("proposed proposal draft rfc pending open rejected declined withdrawn 提案 提案中 草案 ドラフト 下書き 検討中 保留 却下 不採用 取り下げ 撤回")
)

func words(list string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.Fields(list) {
		out[word] = true
	}
	return out
}

func standingOf(statusText string) string {
	word := jstext.ToLower(statusWord.FindString(jstext.FoldWidth(statusText)))
	switch {
	case adopted[word]:
		return core.ConfirmedDecision
	case notAdopted[word]:
		return core.Proposal
	}
	// No status, or one that is not understood: the file looks like a decision record, and that
	// is all that can be said.
	return core.Inference
}

type foundStatus struct {
	text  string
	lines core.Lines
}

func findStatus(outline pipeline.Outline, start int, sections []pipeline.Heading) *foundStatus {
	// A status line belongs to the header, before the first section.
	headerEnd := len(outline.Visible)
	if len(sections) > 0 {
		headerEnd = sections[0].Line - 1
	}
	for line := start; line <= headerEnd; line++ {
		if found := statusLine.FindStringSubmatch(outline.Visible[line-1]); found != nil {
			return &foundStatus{text: found[1], lines: core.Lines{Start: line, End: line}}
		}
	}
	for _, section := range sections {
		if !statusSection.MatchString(sectionName(section.Text)) {
			continue
		}
		end := pipeline.SectionEnd(outline, section)
		text := pipeline.FirstParagraph(outline, section.Line+1, end, nil)
		if text == "" {
			return nil
		}
		return &foundStatus{text: text, lines: core.Lines{Start: section.Line, End: end}}
	}
	return nil
}

// sectionName is the name of a section as the patterns above read it: full-width letters,
// digits and brackets folded, without the number before it and without a translation or a
// colon after it.
func sectionName(heading string) string {
	name := jstext.Trim(jstext.FoldWidth(heading))
	name = sectionNumber.ReplaceAllString(name, "")
	return jstext.Trim(sectionTail.ReplaceAllString(name, ""))
}

func stemOf(path string) string {
	name := path[strings.LastIndexByte(path, '/')+1:]
	return extension.ReplaceAllString(name, "")
}

// keyOf is the key of a record: its number, or its file name, within its set of records. A
// number is unique only within one set, and a repository can hold several (one per service, or
// one in a fixture), so a set that is not at the top of the source is named by where it is.
func keyOf(path, title string, hasTitle bool) string {
	stem := stemOf(path)
	name := stem
	if found := numberedStem.FindStringSubmatch(stem); found != nil {
		name = "adr-" + found[1]
	} else if hasTitle {
		if found := numberedTitle.FindStringSubmatch(jstext.FoldWidth(title)); found != nil {
			name = "adr-" + found[1]
		}
	}
	return pipeline.RecordKey(scopeOf(path) + name)
}

// scopeOf is where a set of records is, as the start of the key of each: empty for the set at
// the top of a source.
func scopeOf(path string) string {
	segments := strings.Split(path, "/")
	// Above the directory of the records, without a directory that is only "docs".
	var above []string
	if len(segments) > 2 {
		above = segments[:len(segments)-2]
	}
	if len(above) > 0 && documentationDirectory.MatchString(above[len(above)-1]) {
		above = above[:len(above)-1]
	}
	if len(above) == 0 {
		return ""
	}
	return strings.Join(above, "/") + "/"
}

// prefixOf is what the name of a numbered record starts with: `adr` for `adr-0003`.
func prefixOf(key string) string {
	name := key[strings.LastIndexByte(key, '/')+1:]
	if found := recordNumber.FindStringSubmatch(name); found != nil && found[1] != "" {
		return jstext.ToLower(found[1])
	}
	return "adr"
}

// DecisionRecordExtractor reads decision records: Markdown files in a directory named for them
// (`adr/`, `decisions/`).
//
// The record becomes a decision entity backed by the whole file. Whether it is a confirmed
// decision, a proposal or only an inference comes from its status, never from its prose. Its
// status, its decision and its context become claims that cite their own lines; a record with
// no context section gets an `unknown` claim instead of a guessed reason.
type DecisionRecordExtractor struct{}

// ExtractorID returns "decision-records".
func (DecisionRecordExtractor) ExtractorID() string { return decisionExtractorID }

// AppliesTo reports whether an item is a decision record, or a document of a library that may
// be one: whether it is, its header says (Extract).
func (DecisionRecordExtractor) AppliesTo(item core.SourceItem) bool {
	if item.MediaType == workitem.DocumentMediaType {
		return true
	}
	path := item.Locator.Path
	name := path[strings.LastIndexByte(path, '/')+1:]
	return item.MediaType == "" && pipeline.IsMarkdown(path) && decisionDirectory.MatchString(path) && !notARecord.MatchString(name)
}

var (
	// What a collection of decision records is called, as a directory of them is named.
	decisionCollection = jstext.MustCompile(`^(?:adrs?|decisions|decision-records|architecture-decisions|意思決定(?:記録)?|決定記録|設計判断|アーキテクチャ決定記録)$`, "i")
	// What a document that is no record is called.
	notARecordTitle = jstext.MustCompile(`^(?:readme|index|template)\b`, "i")
)

// isDecisionDocument reports whether a document of a library is a decision record: the
// library files it among decision records, labels it as one, or numbers it as one. A document
// is never one because of what its body says.
func isDecisionDocument(parsed workitem.Parsed) bool {
	if parsed.Kind != workitem.KindDocument || notARecordTitle.MatchString(parsed.Title) {
		return false
	}
	named := func(text string) bool {
		return decisionCollection.MatchString(strings.Join(strings.Fields(text), "-"))
	}
	if named(parsed.Container) || numberedTitle.MatchString(jstext.FoldWidth(parsed.Title)) {
		return true
	}
	for _, label := range parsed.Labels {
		if named(label) {
			return true
		}
	}
	return false
}

// Extract reads one decision record.
func (DecisionRecordExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	if item.MediaType == workitem.DocumentMediaType {
		parsed, ok := workitem.Parse(content)
		// Without a body there is nothing to read a record from: a file that was not read.
		if !ok || !isDecisionDocument(parsed) || parsed.BodyLine == 0 {
			return core.ExtractionResult{}, nil
		}
		// The key is the library's, so the record cannot be taken for one of a repository.
		id := "decision:" + pipeline.RecordKey(strings.ReplaceAll(parsed.Key, "#", "/"))
		title := pipeline.SafeText(parsed.Title, 200, parsed.Key)
		return readRecord(item, content, parsed.BodyLine, nil, func(string, bool) string { return id }, title, "Decision record "+title+"."), nil
	}
	path := item.Locator.Path
	var front *frontMatter
	if found, ok := parseFrontMatter(strings.Split(content, "\n")); ok {
		front = &found
	}
	idOf := func(title string, hasTitle bool) string {
		if front != nil {
			if name, ok := recordName(front.id.value, "adr"); ok {
				return "decision:" + pipeline.RecordKey(scopeOf(path)+name)
			}
		}
		return "decision:" + keyOf(path, title, hasTitle)
	}
	return readRecord(item, content, 1, front, idOf, pipeline.SafeText(stemOf(path), 200), "Decision record "+pipeline.SafeText(path, 300)+"."), nil
}

// readRecord reads a decision record whose text starts at a line: what is above it is not the
// record's. front is its front matter, or nil. idOf gives the ID from the title, and the name
// and the description are those of a record that says neither.
func readRecord(item core.SourceItem, content string, start int, front *frontMatter, idOf func(title string, hasTitle bool) string, unnamed, undescribed string) core.ExtractionResult {
	records := pipeline.NewRecordBuilder(decisionExtractorID, item, content)
	outline := pipeline.ParseOutline(content)
	// A record that starts below a header is backed by its own lines; a file, by all of it.
	var backing *core.Lines
	if start > 1 {
		backing = &core.Lines{Start: start, End: strings.Count(strings.TrimSuffix(content, "\n"), "\n") + 1}
	}
	// The text of a record with front matter starts below it.
	if front != nil {
		start = front.end + 1
	}
	var title *pipeline.Heading
	var sections []pipeline.Heading
	for i := range outline.Headings {
		heading := outline.Headings[i]
		if heading.Line < start {
			continue
		}
		if title == nil && heading.Level == 1 {
			title = &outline.Headings[i]
			continue
		}
		if heading.Level >= 2 {
			sections = append(sections, heading)
		}
	}
	sectionMatching := func(pattern *regexp.Regexp) *pipeline.Heading {
		for i := range sections {
			if pattern.MatchString(sectionName(sections[i].Text)) {
				return &sections[i]
			}
		}
		return nil
	}
	paragraphOf := func(heading pipeline.Heading) string {
		return pipeline.FirstParagraph(outline, heading.Line+1, pipeline.SectionEnd(outline, heading), nil)
	}

	titleText, titleLine := "", start-1
	if title != nil {
		titleText, titleLine = title.Text, title.Line
	}
	name := unnamed
	if title != nil {
		name = pipeline.SafeText(titleText, 200)
	}
	id := idOf(titleText, title != nil)
	status := findStatus(outline, start, sections)
	if front != nil && front.status.value != "" {
		status = &foundStatus{text: front.status.value, lines: core.Lines{Start: front.status.line, End: front.status.line}}
	}
	statusText := ""
	if status != nil {
		statusText = status.text
	}
	standing := standingOf(statusText)
	confidence := 1.0
	if standing == core.Inference {
		confidence = 0.5
	}

	decision := sectionMatching(decisionSection)
	decided := ""
	if decision != nil {
		decided = paragraphOf(*decision)
	}
	headerEnd := len(outline.Visible)
	if len(sections) > 0 {
		headerEnd = sections[0].Line - 1
	}
	opening := pipeline.FirstParagraph(outline, titleLine+1, headerEnd, metadataLine.MatchString)

	described := decided
	if described == "" {
		described = opening
	}
	records.Entity(id, "decision", name,
		pipeline.SafeText(described, 500, undescribed), "",
		pipeline.Asserted{
			Evidence:   []core.Evidence{records.Evidence(backing, pipeline.SafeText(name, 300))},
			Status:     standing,
			Confidence: confidence,
		})

	if status != nil {
		records.Claim("claim:"+id+"/status", []string{id},
			"Recorded status: "+pipeline.SafeText(trailingStops.ReplaceAllString(status.text, ""), 200)+".",
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&status.lines, "Status")}})
	}

	if decision != nil && decided != "" {
		lines := core.Lines{Start: decision.Line, End: pipeline.SectionEnd(outline, *decision)}
		records.Claim("claim:"+id+"/decision", []string{id}, pipeline.SafeText(decided, 1000),
			pipeline.Asserted{
				Evidence:   []core.Evidence{records.Evidence(&lines, pipeline.SafeText(decision.Text, 300))},
				Status:     standing,
				Confidence: confidence,
			})
	}

	if front != nil {
		frontMatterRecords(records, id, *front)
		ruleRecords(records, outline, id, *front, decision, standing, confidence)
		revisitRecords(records, id, *front)
	}

	context := sectionMatching(contextSection)
	stated := ""
	if context != nil {
		stated = paragraphOf(*context)
	}
	if context != nil && stated != "" {
		lines := core.Lines{Start: context.Line, End: pipeline.SectionEnd(outline, *context)}
		records.Claim("claim:"+id+"/context", []string{id}, pipeline.SafeText("Context: "+stated, 1000),
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&lines, pipeline.SafeText(context.Text, 300))}})
	} else {
		records.Claim("claim:"+id+"/context", []string{id},
			"This decision record has no context section. Why it was decided is not recorded.",
			pipeline.Asserted{Status: core.Unknown})
	}
	return records.Result()
}
