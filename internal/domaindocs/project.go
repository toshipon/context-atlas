package domaindocs

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const projectExtractorID = "project-readme"

var (
	// The README at the root of a source: what a repository says about itself first.
	rootReadme = jstext.MustCompile(`^readme(?:\.(?:md|markdown))?$`, "i")
	// Lines that stand at the top of a README and are not prose: HTML, an image or a badge, a
	// table, a fence, a list, a quotation.
	notProse = jstext.MustCompile(`^\s*(?:<|!\[|\[!\[|\||`+"```"+`|~~~|>|[-*+]\s|\d{1,9}[.)]\s)`, "")

	listItem   = jstext.MustCompile(`^ {0,3}(?:[-*+]|\d{1,9}[.)])\s+(.*)$`, "")
	fence      = jstext.MustCompile("^\\s*(?:```|~~~)", "")
	subcommand = jstext.MustCompile(`^[a-z][a-z0-9-]*$`, "")
	// A number in front of a heading: "1. ", "2.1 ", "第2章 ".
	headingNumber = jstext.MustCompile(`^(?:\d{1,3}(?:\.\d{1,3})*[.)]?\s+|第\d{1,3}章\s*)`, "")
)

// sectionKind is what a section of a README says about its project.
type sectionKind int

const (
	noSection sectionKind = iota
	// What the project is for: its first paragraph describes the project when nothing under
	// the title does.
	purposeSection
	// What the project can do: each item of its lists is a capability.
	capabilitiesSection
	// How the project is used: each command of its code is a capability.
	usageSection
	// The rules the project follows: each item of its lists is a principle.
	principlesSection
	// What the project is made of: each item that starts with a name in backticks and a colon
	// is a component (ADR 0057).
	componentsSection
)

// sectionNames says which kind of section a heading opens. An English heading is matched on
// the words it starts with; a Japanese one on the words it holds, since Japanese puts the head
// of a compound last ("主な機能", "モジュール設計方針"), and the kind whose word ends last
// wins. A row is all it takes to understand one more name (ADR 0026).
var sectionNames = []struct {
	kind              sectionKind
	english, japanese string
}{
	{purposeSection,
		`overview|about(?: this (?:repository|project))?|purpose|introduction|what is this`,
		`概要|目的|はじめに|このリポジトリについて|本リポジトリについて|このプロジェクトについて`},
	{capabilitiesSection,
		`features?|key features|main features|capabilities|what (?:it|this \S+) (?:does|can do|provides)|what exists|highlights`,
		`機能|できること|特徴|提供するもの|構成`},
	{usageSection,
		`use|usage|commands?|cli|command line|getting started|quick ?start`,
		`使い方|コマンド|利用方法`},
	{principlesSection,
		`(?:design |guiding |coding |writing )?(?:principles|conventions|guidelines)`,
		`原則|方針|ルール|規約|ガイドライン`},
	{componentsSection,
		`architecture|components|services`,
		`アーキテクチャ|コンポーネント`},
}

// A component as an item of a list names it: `name`: what it is.
var componentItem = regexp.MustCompile("^`([A-Za-z0-9][A-Za-z0-9_.-]{0,80})`\\s*:\\s+(.+)$")

type sectionPattern struct {
	kind              sectionKind
	english, japanese *regexp.Regexp
}

var sectionPatterns = func() []sectionPattern {
	out := make([]sectionPattern, len(sectionNames))
	for i, row := range sectionNames {
		out[i] = sectionPattern{row.kind,
			jstext.MustCompile(`^(?:`+row.english+`)(?:$|[^A-Za-z])`, "i"),
			jstext.MustCompile(`(?:`+row.japanese+`)`, "g")}
	}
	return out
}()

// sectionOf says which kind of section a heading opens.
func sectionOf(heading string) sectionKind {
	text := headingNumber.ReplaceAllString(jstext.Trim(heading), "")
	for _, pattern := range sectionPatterns {
		if pattern.english.MatchString(text) {
			return pattern.kind
		}
	}
	kind, last := noSection, -1
	for _, pattern := range sectionPatterns {
		for _, at := range pattern.japanese.FindAllStringIndex(text, -1) {
			if at[1] > last {
				kind, last = pattern.kind, at[1]
			}
		}
	}
	return kind
}

const (
	// Capabilities read from one README, at most.
	maxCapabilities = 50
	// A name before a colon is a name when it is no longer than this.
	maxNameBeforeColon = 40
	// Lines a command cites, at most.
	maxCommandLines = 5
)

// ProjectExtractor reads the project from the README at the root of a source: its first
// title is the project's name, and the first paragraph of prose under it, before the next
// heading, is its description (ADR 0021). The README states both, so the project is a
// confirmed fact that cites them. A README with no title names no project, and none is made.
type ProjectExtractor struct{}

// ExtractorID returns "project-readme".
func (ProjectExtractor) ExtractorID() string { return projectExtractorID }

// AppliesTo reports whether an item is the README at the root of a source's tree.
func (ProjectExtractor) AppliesTo(item core.SourceItem) bool {
	return item.MediaType == "" && rootReadme.MatchString(item.Locator.Path)
}

// projectKey makes an ID of a title: its letters and digits, lower-cased, joined by hyphens.
func projectKey(title string) string {
	var key strings.Builder
	gap := false
	for _, r := range jstext.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if gap && key.Len() > 0 {
				key.WriteByte('-')
			}
			gap = false
			key.WriteRune(r)
			continue
		}
		gap = true
	}
	if key.Len() == 0 {
		return pipeline.RecordKey(title)
	}
	return pipeline.RecordKey(key.String())
}

// cited is a range of lines a record cites, with the hash of their text: what a linker keeps of
// a document instead of its text.
type cited struct {
	lines core.Lines
	hash  string
}

// stated is one thing a README says about its project, and the lines that say it.
type stated struct {
	name, description string
	lines             []cited
}

// readme is what a README says about its project: its name, what it is for, what it can do and
// the rules it follows. Reading it needs the text alone.
type readme struct {
	title       string
	titleLines  cited
	description string
	// The lines of the description, apart from the title's when it is a section's paragraph.
	// Nil when nothing describes the project.
	descriptionLines *cited
	capabilities     []stated
	principles       []stated
	components       []stated
	// The key of the project's ID, when its title alone does not give it.
	key string
}

// readReadme reads a README. A README with no title names no project, and the second result
// is false.
func readReadme(item core.SourceItem, content string) (readme, bool) {
	// Only to hash the lines that are cited.
	hasher := pipeline.NewRecordBuilder(projectExtractorID, item, content)
	cite := func(lines core.Lines) cited {
		return cited{lines, hasher.Evidence(&lines, "").ContentHash}
	}
	outline := pipeline.ParseOutline(content)
	var title *pipeline.Heading
	for position, heading := range outline.Headings {
		if heading.Level == 1 {
			title = &outline.Headings[position]
			break
		}
	}
	if title == nil || jstext.IsBlank(title.Text) {
		return readme{}, false
	}
	out := readme{title: pipeline.SafeText(title.Text, 200)}
	// The paragraph under the title runs up to the next heading of any level. It and the title
	// are cited as one range, as they always were.
	paragraph, _, end := firstParagraph(outline, title.Line)
	if len(paragraph) > 0 {
		out.description = strings.Join(paragraph, " ")
		out.titleLines = cite(core.Lines{Start: title.Line, End: end})
	} else {
		out.titleLines = cite(core.Lines{Start: title.Line, End: title.Line})
	}

	lines := strings.Split(content, "\n")
	taken := map[sectionKind]map[int]bool{capabilitiesSection: {}, principlesSection: {}}
	for _, heading := range outline.Headings {
		if heading.Level < 2 {
			continue
		}
		kind := sectionOf(heading.Text)
		switch kind {
		case purposeSection:
			if out.descriptionLines != nil || out.description != "" {
				continue
			}
			if paragraph, start, end := firstParagraph(outline, heading.Line); len(paragraph) > 0 {
				out.description = strings.Join(paragraph, " ")
				described := cite(core.Lines{Start: start, End: end})
				out.descriptionLines = &described
			}
		case capabilitiesSection, principlesSection:
			// An item under a section and under the section around it is read once.
			for _, found := range itemsOf(outline, heading.Line+1, ownEnd(outline, heading, kind)) {
				if taken[kind][found.lines.Start] {
					continue
				}
				taken[kind][found.lines.Start] = true
				one := stated{nameOf(found.text), pipeline.SafeText(found.text, 500), []cited{cite(found.lines)}}
				if kind == capabilitiesSection {
					out.capabilities = append(out.capabilities, one)
				} else {
					out.principles = append(out.principles, one)
				}
			}
		case componentsSection:
			for _, found := range itemsOf(outline, heading.Line+1, ownEnd(outline, heading, kind)) {
				if named := componentItem.FindStringSubmatch(found.text); named != nil {
					out.components = append(out.components, stated{pipeline.SafeText(named[1], 200), pipeline.SafeText(named[2], 500), []cited{cite(found.lines)}})
				}
			}
		case usageSection:
			for _, found := range commandsOf(outline, lines, heading.Line+1, sectionLast(outline, heading)) {
				one := stated{found.name, found.description, nil}
				for _, line := range found.lines {
					one.lines = append(one.lines, cite(line))
				}
				out.capabilities = append(out.capabilities, one)
			}
		}
	}
	out.capabilities = out.capabilities[:min(len(out.capabilities), maxCapabilities)]
	out.principles = out.principles[:min(len(out.principles), maxCapabilities)]
	return out, true
}

// ownEnd returns the last line of a section that is of its own kind: a section inside it that
// opens another kind ("### 設計原則" under "## 機能") is not part of it.
func ownEnd(outline pipeline.Outline, heading pipeline.Heading, kind sectionKind) int {
	end := pipeline.SectionEnd(outline, heading)
	for _, other := range outline.Headings {
		if other.Line > heading.Line && other.Line <= end {
			if inner := sectionOf(other.Text); inner != noSection && inner != kind {
				return other.Line - 1
			}
		}
	}
	return end
}

// firstParagraph returns the first paragraph of prose after a heading, before the next heading
// of any level, and its first and last line.
func firstParagraph(outline pipeline.Outline, headingLine int) ([]string, int, int) {
	last := len(outline.Visible)
	for _, heading := range outline.Headings {
		if heading.Line > headingLine {
			last = heading.Line - 1
			break
		}
	}
	var paragraph []string
	start, end := 0, headingLine
	for line := headingLine + 1; line <= last; line++ {
		text := outline.Visible[line-1]
		stops := jstext.IsBlank(text) || notProse.MatchString(text)
		if stops && len(paragraph) > 0 {
			break
		}
		if !stops {
			if len(paragraph) == 0 {
				start = line
			}
			paragraph = append(paragraph, jstext.Trim(text))
			end = line
		}
	}
	return paragraph, start, end
}

const (
	// That a principle a README states was decided: it is a rule the project says it follows.
	confidencePrinciple = 0.7
)

// projectRecords writes the records of what a README says. cite makes the evidence of a range
// of lines; standing is how the project itself stands, which depends on where the README is.
func (r readme) projectRecords(records *pipeline.RecordBuilder, path string, standing pipeline.Asserted, cite func(cited, string) core.Evidence) string {
	project := r.key
	if project == "" {
		project = projectKey(r.title)
	}
	evidence := []core.Evidence{cite(r.titleLines, pipeline.SafeText(r.title, 300))}
	if r.descriptionLines != nil {
		evidence = append(evidence, cite(*r.descriptionLines, ""))
	}
	standing.Evidence = evidence
	records.Entity("project:"+project, "project", r.title,
		pipeline.SafeText(r.description, 500, "Project described by "+path+", which has a title and no paragraph under it."), "",
		standing)
	if r.description == "" {
		records.Claim("claim:project:"+project+"/purpose", []string{"project:" + project},
			pipeline.SafeText("What the project is for is not recorded: "+path+" has no paragraph under its title and no section such as 概要, 目的 or Overview.", 1000),
			pipeline.Asserted{Status: core.Unknown})
	}

	write := func(prefix, entityType string, all []stated, asserted func(stated, []core.Evidence) pipeline.Asserted) []string {
		taken := map[string]int{}
		var ids []string
		for _, one := range all {
			key := itemKey(one.name)
			taken[key]++
			if taken[key] > 1 {
				key += "-" + jsonNumber(taken[key])
			}
			cited := make([]core.Evidence, len(one.lines))
			for i := range one.lines {
				cited[i] = cite(one.lines[i], "")
			}
			id := prefix + project + "/" + key
			records.Entity(id, entityType, one.name, one.description, "", asserted(one, cited))
			ids = append(ids, id)
		}
		return ids
	}
	write("capability:", "capability", r.capabilities, func(_ stated, evidence []core.Evidence) pipeline.Asserted {
		return pipeline.Asserted{Evidence: evidence}
	})
	for i, id := range write("component:", "component", r.components, func(_ stated, evidence []core.Evidence) pipeline.Asserted {
		return pipeline.Asserted{Evidence: evidence}
	}) {
		// The README lists it as a part of the project, on the line that names it.
		records.Relationship("part_of", id, "project:"+project, pipeline.Asserted{Evidence: []core.Evidence{cite(r.components[i].lines[0], "")}})
	}
	principles := write("decision:", "decision", r.principles, func(_ stated, evidence []core.Evidence) pipeline.Asserted {
		return pipeline.Asserted{Evidence: evidence, Status: core.Inference, Confidence: confidencePrinciple}
	})
	for _, id := range principles {
		records.Claim("claim:"+id+"/why", []string{id},
			"The README states this principle. Whether it was decided, by whom and why is not recorded.",
			pipeline.Asserted{Status: core.Unknown})
	}
	return "project:" + project
}

// itemKey makes an ID of the name of a capability or a principle: the letters and digits of a
// name written in ASCII, or else the name as a record key, since the ASCII letters of a name
// written in another script ("1 モジュール 1 責務") say nothing about it.
func itemKey(name string) string {
	for _, r := range name {
		if r >= 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return pipeline.RecordKey(name)
		}
	}
	return projectKey(name)
}

// Extract reads the project of one README.
func (ProjectExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	records := pipeline.NewRecordBuilder(projectExtractorID, item, content)
	read, ok := readReadme(item, content)
	if !ok {
		return records.Result(), nil
	}
	// The README at the root states the project's name and what it is: a confirmed fact.
	read.projectRecords(records, item.Locator.Path, pipeline.Asserted{}, func(at cited, summary string) core.Evidence {
		return records.Evidence(&at.lines, summary)
	})
	return records.Result(), nil
}

func jsonNumber(n int) string { return strconv.Itoa(n) }

// sectionLast returns the last line of a heading's section, code blocks at its end included:
// the line before the next heading of its level or above.
func sectionLast(outline pipeline.Outline, heading pipeline.Heading) int {
	for _, other := range outline.Headings {
		if other.Line > heading.Line && other.Level <= heading.Level {
			return other.Line - 1
		}
	}
	return len(outline.Visible)
}

type listed struct {
	text  string
	lines core.Lines
}

// itemsOf returns the items of the lists among lines from..to: an item runs on over the
// indented lines under it, nested lists among them.
func itemsOf(outline pipeline.Outline, from, to int) []listed {
	var items []listed
	var open *listed
	var parts []string
	close := func() {
		if open != nil {
			open.text = strings.Join(parts, " ")
			items = append(items, *open)
			open, parts = nil, nil
		}
	}
	for line := from; line <= min(to, len(outline.Visible)); line++ {
		text := outline.Visible[line-1]
		if found := listItem.FindStringSubmatch(text); found != nil {
			close()
			open = &listed{lines: core.Lines{Start: line, End: line}}
			parts = []string{jstext.Trim(found[1])}
			continue
		}
		if open != nil && !jstext.IsBlank(text) && (strings.HasPrefix(text, " ") || strings.HasPrefix(text, "\t")) {
			parts = append(parts, jstext.Trim(text))
			open.lines.End = line
			continue
		}
		close()
	}
	close()
	return items
}

// nameOf names a capability by what its item says first: the words before a colon when they
// are few, or else its first sentence.
func nameOf(item string) string {
	if before, _, found := strings.Cut(item, ": "); found && jstext.Len16(before) <= maxNameBeforeColon && !strings.Contains(before, ". ") {
		return pipeline.SafeText(strings.ReplaceAll(before, "`", ""), 200)
	}
	return pipeline.SafeText(pipeline.FirstSentence(item), 80)
}

type command struct {
	name, description string
	lines             []core.Lines
}

// commandsOf returns the commands a usage section shows in its code: each command of the
// program it shows on the most lines, once, in the order they first appear, described by the
// first comment written after it. A program shown on one line only is not taken for the
// project's.
func commandsOf(outline pipeline.Outline, lines []string, from, to int) []command {
	type shown struct {
		program, comment string
		// The words after the program, up to the first that is not a word of a command.
		words []string
		line  int
	}
	var all []shown
	counts := map[string]int{}
	var programs []string
	for line := from; line <= min(to, len(outline.Visible), len(lines)); line++ {
		raw := lines[line-1]
		if !jstext.IsBlank(outline.Visible[line-1]) || jstext.IsBlank(raw) || fence.MatchString(raw) {
			continue
		}
		code, comment, _ := strings.Cut(raw, " # ")
		fields := strings.Fields(code)
		if len(fields) > 0 && fields[0] == "$" {
			fields = fields[1:]
		}
		if len(fields) < 2 || !subcommand.MatchString(fields[1]) {
			continue
		}
		program := fields[0][strings.LastIndexByte(fields[0], '/')+1:]
		if program == "" || strings.ContainsAny(program, "=$") {
			continue
		}
		if counts[program] == 0 {
			programs = append(programs, program)
		}
		counts[program]++
		words := []string{}
		for _, field := range fields[1:] {
			if !subcommand.MatchString(field) {
				break
			}
			words = append(words, field)
		}
		all = append(all, shown{program, jstext.Trim(comment), words, line})
	}
	chosen := ""
	for _, program := range programs {
		if counts[program] >= 2 && (chosen == "" || counts[program] > counts[chosen]) {
			chosen = program
		}
	}
	// A program run through another: most of its lines name the same word next, and that
	// word is followed by a command.
	runs := map[string]int{}
	through := ""
	for _, found := range all {
		if found.program == chosen && len(found.words) > 1 {
			runs[found.words[0]]++
			if through == "" || runs[found.words[0]] > runs[through] {
				through = found.words[0]
			}
		}
	}
	if through != "" && (runs[through] < 2 || 2*runs[through] <= counts[chosen]) {
		through = ""
	}
	var out []command
	position := map[string]int{}
	for _, found := range all {
		if found.program != chosen {
			continue
		}
		name := chosen + " " + found.words[0]
		if through != "" {
			if found.words[0] != through || len(found.words) < 2 {
				continue
			}
			name = chosen + " " + through + " " + found.words[1]
		}
		at, known := position[name]
		if !known {
			at = len(out)
			position[name] = at
			out = append(out, command{name: name})
		}
		if out[at].description == "" && found.comment != "" {
			out[at].description = pipeline.SafeText(found.comment, 500)
		}
		if len(out[at].lines) < maxCommandLines {
			out[at].lines = append(out[at].lines, core.Lines{Start: found.line, End: found.line})
		}
	}
	for i := range out {
		if out[i].description == "" {
			out[i].description = pipeline.SafeText("A command of "+strings.TrimSpace(chosen+" "+through)+", as the README shows it.", 500)
		}
	}
	return out
}
