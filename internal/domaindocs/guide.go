package domaindocs

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// What a newcomer reads documents for before anything else (ADR 0037): how a request or money
// moves, step by step, as a document lists it; what the words of the service mean, as its list
// of terms says; and the decisions a document states under a heading of its own outside the
// decision records. Each is what a document says, on the lines it is said, and nothing is
// worked out between documents.

const guideExtractorID = "document-guide"

// The types of the guide.
const (
	FlowType = "guide:flow"
	StepType = "guide:step"
	TermType = "guide:term"
	// A decision a section of a document states, under a heading such as 選定理由 or 方針.
	SectionDecisionType = "guide:decision"
)

const (
	// Steps of one flow, terms of one document, at most.
	maxSteps = 40
	maxTerms = 300
	// A flow has at least two steps; one is a single instruction.
	minSteps = 2
)

var (
	// A heading that names a flow: its steps follow it. An English word is matched as a word,
	// so that `Consequences` is not a sequence.
	flowHeading = jstext.MustCompile(`流れ|フロー|シーケンス|手順|ステップ|(?:^|[^a-z])(?:flows?|workflows?|sequence|steps)(?:$|[^a-z])`, "i")
	// A heading under which a document says what it decided and why, outside a decision record.
	decisionHeading = jstext.MustCompile(`^(?:選定理由|採用理由|選定の理由|方針|基本方針|設計方針|決定事項|決めたこと|rationale)$`, "i")
	// A document of the terms of the service, by its name or its title.
	glossaryName = jstext.MustCompile(`用語|glossary|terminology|^terms?$`, "i")

	orderedItem  = regexp.MustCompile(`^ {0,3}\d{1,9}[.)]\s+(.*\S)\s*$`)
	continuation = regexp.MustCompile(`^\s+\S`)
	tableRow     = regexp.MustCompile(`^\s*\|`)
	tableRule    = regexp.MustCompile(`^\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)*\|?\s*$`)
	// `- **term**: definition`, `- term：definition`.
	termItem = regexp.MustCompile(`^ {0,3}[-*+]\s+(?:\*\*([^*]+)\*\*|` + "`([^`]+)`" + `|([^:：*` + "`" + `]+?))\s*[:：]\s*(.*\S)\s*$`)
	// Marks around a term in a cell of a table.
	termMarks = regexp.MustCompile("^(?:\\*\\*|`)+|(?:\\*\\*|`)+$")

	// Marks a reader does not read (ADR 0038): a tag of HTML, the target of a link or an image,
	// emphasis and strikethrough. What is quoted in backticks stays.
	htmlTag     = regexp.MustCompile(`</?[A-Za-z][^<>]*>`)
	markedLink  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	strongMark  = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__|~~([^~]+)~~`)
	emphasis    = regexp.MustCompile(`(^|[^\w*])\*([^*\s][^*]*)\*`)
	spaces      = regexp.MustCompile(`\s+`)
	entityNames = strings.NewReplacer("&nbsp;", " ", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&amp;", "&")

	mermaidFence = jstext.MustCompile("^ {0,3}(?:```+|~~~+)\\s*mermaid\\b", "i")
	fenceEnd     = regexp.MustCompile("^ {0,3}(?:```+|~~~+)\\s*$")
	participant  = regexp.MustCompile(`^(?:participant|actor)\s+(\S+)(?:\s+as\s+(.*\S))?\s*$`)
	message      = regexp.MustCompile(`^([^\s:]+?)\s*(?:--?>>?|--?[x)])\s*[+-]?([^\s:]+?)\s*:\s*(.*\S)\s*$`)
)

// plain is a text as a reader reads it: without tags, link targets and marks of emphasis.
func plain(text string) string {
	text = htmlTag.ReplaceAllString(text, " ")
	text = markedLink.ReplaceAllString(text, "$1")
	text = strongMark.ReplaceAllString(text, "$1$2$3")
	text = emphasis.ReplaceAllString(text, "$1$2")
	text = entityNames.Replace(text)
	return jstext.Trim(spaces.ReplaceAllString(text, " "))
}

// GuideExtractor reads the flows, the terms and the decisions of sections of a document of a
// source that asked for sections.
type GuideExtractor struct {
	Sources map[string]bool
}

// ExtractorID returns "document-guide".
func (GuideExtractor) ExtractorID() string { return guideExtractorID }

// AppliesTo reports whether an item is a Markdown or a Mermaid file of a source that asked for
// sections.
func (e GuideExtractor) AppliesTo(item core.SourceItem) bool {
	path := item.Locator.Path
	return e.Sources[item.Locator.SourceID] && item.MediaType == "" &&
		(pipeline.IsMarkdown(path) || strings.HasSuffix(jstext.ToLower(path), ".mmd"))
}

// guide is what is read of one document.
type guide struct {
	records *pipeline.RecordBuilder
	item    core.SourceItem
	raw     []string
	outline pipeline.Outline
	title   string
	seen    map[string]bool
}

// Extract reads one document.
func (GuideExtractor) Extract(item core.SourceItem, untrusted core.UntrustedText) (core.ExtractionResult, error) {
	content := string(untrusted)
	g := &guide{
		records: pipeline.NewRecordBuilder(guideExtractorID, item, content),
		item:    item,
		raw:     strings.Split(content, "\n"),
		seen:    map[string]bool{},
	}
	stem := stemOf(item.Locator.Path)
	if !pipeline.IsMarkdown(item.Locator.Path) {
		if steps := sequenceSteps(g.raw, 1, len(g.raw)); len(steps) >= minSteps {
			g.flow(stem, stem, core.Lines{Start: 1, End: len(g.raw)}, steps)
		} else if drawn, found := readFlowchart(g.raw, 1, len(g.raw)); found {
			g.diagram(stem, stem, core.Lines{Start: 1, End: len(g.raw)}, drawn)
		}
		return g.records.Result(), nil
	}
	g.outline = pipeline.ParseOutline(content)
	g.title = stem
	for _, heading := range g.outline.Headings {
		if heading.Level == 1 {
			g.title = pipeline.SafeText(heading.Text, 200, stem)
			break
		}
	}
	g.flows()
	if glossaryName.MatchString(stem) || glossaryName.MatchString(g.title) {
		g.terms()
	}
	if !decisionDirectory.MatchString(item.Locator.Path) {
		g.decisions()
	}
	return g.records.Result(), nil
}

// step is one step of a flow as a document lists it.
type step struct {
	name, description string
	lines             core.Lines
}

// flow records a flow and its steps.
func (g *guide) flow(name, description string, lines core.Lines, steps []step) {
	key := "flow:" + g.item.Locator.SourceID + "/" + g.item.Locator.Path + ":" + strconv.Itoa(lines.Start)
	id := pipeline.RecordKey(key)
	if g.seen[id] {
		return
	}
	g.seen[id] = true
	evidence := g.records.Evidence(&lines, name)
	g.records.Entity(id, FlowType, pipeline.SafeText(plain(name), 200, "(untitled)"), pipeline.SafeText(plain(description), 500, name), "",
		pipeline.Asserted{Evidence: []core.Evidence{evidence}})
	for position, s := range steps {
		if position >= maxSteps {
			break
		}
		at := s.lines
		cited := g.records.Evidence(&at, s.name)
		asserted := pipeline.Asserted{Evidence: []core.Evidence{cited}}
		stepID := pipeline.RecordKey(key + "/step-" + strconv.Itoa(position+1))
		g.records.Entity(stepID, StepType, pipeline.SafeText(plain(s.name), 200, "(untitled)"), pipeline.SafeText(plain(s.description), 500, name), "", asserted)
		g.records.Relationship("part_of", stepID, id, asserted)
	}
}

// flows reads every section headed for a flow, and every sequence diagram in the document.
func (g *guide) flows() {
	var taken []core.Lines
	for _, heading := range g.outline.Headings {
		if heading.Level == 1 || !flowHeading.MatchString(sectionName(heading.Text)) {
			continue
		}
		end := pipeline.SectionEnd(g.outline, heading)
		breadcrumb := g.title + " › " + heading.Text
		steps := g.headedSteps(heading, end, breadcrumb)
		if len(steps) == 0 {
			steps = g.listedSteps(heading.Line+1, end, breadcrumb)
		}
		if len(steps) < minSteps {
			continue
		}
		lines := core.Lines{Start: heading.Line, End: end}
		g.flow(sectionName(heading.Text), breadcrumb, lines, steps)
		taken = append(taken, lines)
	}
	for line := 1; line <= len(g.raw); line++ {
		if !mermaidFence.MatchString(g.raw[line-1]) {
			continue
		}
		end := line + 1
		for end <= len(g.raw) && !fenceEnd.MatchString(g.raw[end-1]) {
			end++
		}
		start := line
		line = end
		within := false
		for _, lines := range taken {
			within = within || (start >= lines.Start && start <= lines.End)
		}
		name, breadcrumb := g.title, g.title
		for _, heading := range g.outline.Headings {
			if heading.Line < start && heading.Level > 1 {
				name, breadcrumb = sectionName(heading.Text), g.title+" › "+heading.Text
			}
		}
		if drawn, found := readFlowchart(g.raw, start+1, end-1); found {
			g.diagram(name, breadcrumb, core.Lines{Start: start, End: min(end, len(g.raw))}, drawn)
			continue
		}
		steps := sequenceSteps(g.raw, start+1, end-1)
		if within || len(steps) < minSteps {
			continue
		}
		g.flow(name, breadcrumb, core.Lines{Start: start, End: min(end, len(g.raw))}, steps)
	}
}

// headedSteps are the headings right under a heading, each a step.
func (g *guide) headedSteps(heading pipeline.Heading, end int, breadcrumb string) []step {
	level := 0
	for _, other := range g.outline.Headings {
		if other.Line > heading.Line && other.Line <= end && (level == 0 || other.Level < level) {
			level = other.Level
		}
	}
	var steps []step
	for _, other := range g.outline.Headings {
		if other.Line <= heading.Line || other.Line > end || other.Level != level {
			continue
		}
		last := pipeline.SectionEnd(g.outline, other)
		text := pipeline.FirstSentence(pipeline.FirstParagraph(g.outline, other.Line+1, last, nil))
		if text == "" {
			text = breadcrumb + " › " + other.Text
		}
		steps = append(steps, step{name: sectionName(other.Text), description: text, lines: core.Lines{Start: other.Line, End: last}})
	}
	return steps
}

// listedSteps are the items of the numbered list under a heading, before the next heading.
func (g *guide) listedSteps(from, to int, breadcrumb string) []step {
	var steps []step
	for line := from; line <= to; line++ {
		text := g.outline.Visible[line-1]
		if found := orderedItem.FindStringSubmatch(text); found != nil {
			steps = append(steps, step{name: found[1], description: breadcrumb, lines: core.Lines{Start: line, End: line}})
			continue
		}
		if len(steps) > 0 && steps[len(steps)-1].lines.End == line-1 && continuation.MatchString(text) {
			last := &steps[len(steps)-1]
			last.name += " " + jstext.Trim(text)
			last.lines.End = line
		}
	}
	return steps
}

// sequenceSteps are the messages of a Mermaid sequence diagram on the lines given, each a step
// from one participant to another; none when the lines are not a sequence diagram.
func sequenceSteps(raw []string, from, to int) []step {
	labels := map[string]string{}
	label := func(name string) string {
		if shown, found := labels[name]; found {
			return shown
		}
		return name
	}
	var steps []step
	started := false
	for line := from; line <= min(to, len(raw)); line++ {
		text := jstext.Trim(raw[line-1])
		if text == "" || strings.HasPrefix(text, "%%") {
			continue
		}
		if !started {
			if !strings.HasPrefix(text, "sequenceDiagram") {
				return nil
			}
			started = true
			continue
		}
		if found := participant.FindStringSubmatch(text); found != nil {
			if found[2] != "" {
				labels[found[1]] = found[2]
			}
			continue
		}
		if found := message.FindStringSubmatch(text); found != nil {
			steps = append(steps, step{name: found[3], description: label(found[1]) + " → " + label(found[2]), lines: core.Lines{Start: line, End: line}})
		}
	}
	return steps
}

// terms reads the rows of the tables and the items of the lists of a document of terms.
func (g *guide) terms() {
	count := 0
	add := func(term, definition string, line int) {
		term = plain(termMarks.ReplaceAllString(jstext.Trim(term), ""))
		definition = plain(definition)
		if term == "" || definition == "" || count >= maxTerms {
			return
		}
		id := pipeline.RecordKey("term:" + g.item.Locator.SourceID + "/" + g.item.Locator.Path + ":" + term)
		if g.seen[id] {
			return
		}
		g.seen[id] = true
		count++
		evidence := g.records.Evidence(&core.Lines{Start: line, End: line}, pipeline.SafeText(term, 200))
		g.records.Entity(id, TermType, pipeline.SafeText(term, 200), pipeline.SafeText(definition, 500, term), "",
			pipeline.Asserted{Evidence: []core.Evidence{evidence}})
	}
	visible := g.outline.Visible
	for line := 1; line <= len(visible); line++ {
		text := visible[line-1]
		if tableRow.MatchString(text) && line < len(visible) && tableRule.MatchString(visible[line]) {
			// The row above the rule names the columns; the rows below are the terms.
			line++
			for line+1 <= len(visible) && tableRow.MatchString(visible[line]) {
				line++
				cells := cellsOf(visible[line-1])
				if len(cells) >= 2 {
					add(cells[0], cells[1], line)
				}
			}
			continue
		}
		if found := termItem.FindStringSubmatch(text); found != nil {
			add(found[1]+found[2]+found[3], found[4], line)
		}
	}
}

// cellsOf are the cells of a row of a table.
func cellsOf(row string) []string {
	row = jstext.Trim(row)
	row = strings.TrimPrefix(row, "|")
	row = strings.TrimSuffix(row, "|")
	cells := strings.Split(row, "|")
	for i, cell := range cells {
		cells[i] = jstext.Trim(cell)
	}
	return cells
}

// decisions reads the sections headed for what was decided and why.
func (g *guide) decisions() {
	for _, heading := range g.outline.Headings {
		name := sectionName(heading.Text)
		if heading.Level == 1 || !decisionHeading.MatchString(name) {
			continue
		}
		end := pipeline.SectionEnd(g.outline, heading)
		text := pipeline.FirstParagraph(g.outline, heading.Line+1, end, nil)
		if text == "" {
			continue
		}
		id := pipeline.RecordKey("decision:" + g.item.Locator.SourceID + "/" + g.item.Locator.Path + ":" + strconv.Itoa(heading.Line))
		evidence := g.records.Evidence(&core.Lines{Start: heading.Line, End: end}, pipeline.SafeText(heading.Text, 200))
		// A heading says that a section holds a decision; no status says that it stands.
		asserted := pipeline.Asserted{Evidence: []core.Evidence{evidence}, Status: core.Inference, Confidence: 0.7}
		g.records.Entity(id, SectionDecisionType, pipeline.SafeText(g.title+" › "+name, 200),
			pipeline.SafeText(pipeline.FirstSentence(text), 500), "", asserted)
		g.records.Claim("claim:"+id+"/text", []string{id}, pipeline.SafeText(text, 1000), asserted)
	}
}

// GuideDomain is the domain of the flows, the terms and the decisions of sections, read from
// the sources given: those that ask for sections.
func GuideDomain(sources map[string]bool) core.DomainAdapter {
	return core.DomainAdapter{
		Definition: &core.DomainDefinition{
			ID:          "guide",
			Version:     "0.1.0",
			Description: "What documents say step by step, the terms they define, the decisions their sections state and the flowcharts they draw, for the sources that ask for sections",
			EntityTypes: []core.EntityTypeDefinition{
				{Name: FlowType, Description: "How something moves, step by step, as a section of a document or a sequence diagram lists it"},
				{Name: StepType, Description: "One step of a flow, part of it, in the order of its lines"},
				{Name: TermType, Description: "A term a list of terms defines; its description is the definition"},
				{Name: SectionDecisionType, Extends: "decision", Description: "A decision a section of a document states under a heading such as 選定理由 or 方針; its paragraph is the claim of it"},
				{Name: DiagramType, Description: "A flowchart a document draws, recorded as it is drawn (ADR 0039)"},
				{Name: DiagramGroupType, Description: "A group of boxes a flowchart draws (a subgraph), part of its drawing"},
				{Name: DiagramNodeType, Description: "A box of a flowchart: its label, and what the label says under a line break as its description"},
				{Name: DiagramStoreType, Description: "A box of a flowchart drawn as a cylinder, as a store of data is drawn; otherwise as a box"},
				{Name: DiagramLinkType, Description: "An arrow of a flowchart; its name is the words on it"},
			},
			RelationshipTypes: []core.RelationshipTypeDefinition{
				{Name: DiagramFrom, Description: "An arrow of a flowchart leaves this box"},
				{Name: DiagramTo, Description: "An arrow of a flowchart reaches this box"},
			},
		},
		Extractors: []core.Extractor{GuideExtractor{Sources: sources}},
	}
}
