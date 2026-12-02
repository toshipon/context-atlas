package pipeline

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func visibleOf(content string) []string { return ParseOutline(content).Visible }

func TestParseOutline(t *testing.T) {
	outline := ParseOutline("# One\n\ntext\n\n## Two ##\n\n```\n# not a heading\n###### Six\n```\n####### seven\n#NoSpace\n")
	same(t, "headings", outline.Headings, []Heading{{Level: 1, Text: "One", Line: 1}, {Level: 2, Text: "Two", Line: 5}})
	same(t, "a heading of each level", ParseOutline("# One\n\n\n\n## Two\n\n\n\n###### Six").Headings,
		[]Heading{{Level: 1, Text: "One", Line: 1}, {Level: 2, Text: "Two", Line: 5}, {Level: 6, Text: "Six", Line: 9}})

	// A fence is closed only by the same character, at least as long.
	same(t, "a longer fence", visibleOf("````\n```\ninside\n```\nstill inside\n````\nafter"), []string{"", "", "", "", "", "", "after"})
	same(t, "another character", visibleOf("~~~\n```\ninside\n~~~\nafter"), []string{"", "", "", "", "after"})
	// A closing fence carries no info string, so this line does not close the block.
	same(t, "an info string", visibleOf("```\ninside\n``` not a close\n```\nafter"), []string{"", "", "", "", "after"})

	// A block indented by four spaces or a tab, after a blank line, is code.
	same(t, "indented code", visibleOf("text\n\n    code\n\tmore code\n\nafter"), []string{"text", "", "", "", "", "after"})
	// Without the blank line it continues the paragraph.
	same(t, "a continued paragraph", visibleOf("text\n    continued"), []string{"text", "    continued"})
	// Under a list item, indented text is part of the item.
	same(t, "a list item", visibleOf("- item\n\n    still the item\n"), []string{"- item", "", "    still the item", ""})

	same(t, "comments, also over lines and next to text", visibleOf("a <!-- b --> c <!-- d\ne\nf --> g"), []string{"a  c ", "", " g"})
	same(t, "a marker inside inline code", visibleOf("Use `<!--` here\nnext line"), []string{"Use `<!--` here", "next line"})
	same(t, "inline code with more backticks", visibleOf("Use ``a ` <!-- b`` then <!-- real --> end"), []string{"Use ``a ` <!-- b`` then  end"})
}

func TestWithoutComments(t *testing.T) {
	lines := WithoutComments(strings.Join([]string{"text <!-- hidden --> more", "<!-- spans", "lines -->after", "```", "code <!-- literal -->", "```", "    indented code"}, "\n"))
	same(t, "comments go, code stays, line for line", lines, []string{"text  more", "", "after", "```", "code <!-- literal -->", "```", "    indented code"})
}

func TestSectionsParagraphsAndSentences(t *testing.T) {
	outline := ParseOutline("# Title\n\nStatus: accepted\n\nOpening words. More.\n\n## Context\n\nFirst line\nsecond line.\n\nAnother paragraph.\n\n## Decision\n\n\n")
	context, decision := outline.Headings[1], outline.Headings[2]
	if end := SectionEnd(outline, context); end != 12 {
		t.Errorf("the section ends at %d", end)
	}
	if end := SectionEnd(outline, decision); end != decision.Line {
		t.Errorf("an empty section ends at %d", end)
	}
	if got := FirstParagraph(outline, context.Line+1, 12, nil); got != "First line second line." {
		t.Errorf("first paragraph: %q", got)
	}
	skip := func(line string) bool { return strings.HasPrefix(line, "Status:") }
	if got := FirstParagraph(outline, 2, 6, skip); got != "Opening words. More." {
		t.Errorf("without metadata: %q", got)
	}
	for text, want := range map[string]string{
		"One. Two.":            "One.",
		"No stop":              "No stop",
		"v1.2 is out! Really?": "v1.2 is out!",
		"Ends here.":           "Ends here.",
		"e.g.this is one. Yes": "e.g.this is one.",
		"":                     "",
	} {
		if got := FirstSentence(text); got != want {
			t.Errorf("FirstSentence(%q) = %q, want %q", text, got, want)
		}
	}
	if !IsMarkdown("docs/A.MD") || !IsMarkdown("x.markdown") || IsMarkdown("x.md.txt") {
		t.Error("IsMarkdown")
	}
}

// outline declares an entity for the title of a document (`# id name`), backed by the whole
// document, and one for each section (`## id name`), backed by its lines.
var outlineExtractor = extractor{id: "outline", applies: suffix(".md"), extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
	records := NewRecordBuilder("outline", item, content)
	lines := strings.Split(content, "\n")
	declare := func(line string, lineRange *core.Lines) {
		parts := strings.Split(line, " ")
		id := ""
		if len(parts) > 1 {
			id = parts[1]
		}
		records.Entity(id, "component", strings.Join(parts[min(2, len(parts)):], " "), "Declared in a test document.", "",
			Asserted{Evidence: []core.Evidence{records.Evidence(lineRange, "")}})
	}
	if strings.HasPrefix(lines[0], "# ") {
		declare(lines[0], nil)
	}
	var sections []int
	for position, line := range lines {
		if strings.HasPrefix(line, "## ") {
			sections = append(sections, position)
		}
	}
	for order, position := range sections {
		end := len(lines)
		if order+1 < len(sections) {
			end = sections[order+1]
		}
		declare(lines[position], &core.Lines{Start: position + 1, End: end})
	}
	return records.Result(), nil
}}

func link(t *testing.T, options ReferenceLinkerOptions, source *memory, extra ...core.Extractor) *core.Index {
	t.Helper()
	result := run(t, Input{
		Sources: sources(source),
		Domains: []core.DomainAdapter{domainWith(append([]core.Extractor{outlineExtractor}, extra...)...)},
		Linkers: []Linker{NewReferenceLinker(options)},
	})
	if len(result.report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %v", codes(result.report))
	}
	return result.index
}

func references(index *core.Index) []string {
	out := []string{}
	for _, edge := range index.Relationships {
		if edge.Type != "references" {
			continue
		}
		var lines []string
		for _, id := range edge.EvidenceIDs {
			for _, evidence := range index.Evidence {
				if evidence.ID == id {
					lines = append(lines, fmt.Sprintf("%s:%d", evidence.Locator.Path, evidence.Locator.Lines.Start))
				}
			}
		}
		out = append(out, edge.From+" -> "+edge.To+" ["+strings.Join(lines, ", ")+"]")
	}
	sort.Strings(out)
	return out
}

func TestReferenceLinker(t *testing.T) {
	none := ReferenceLinkerOptions{}

	t.Run("turns an identifier named in an entity's text into a references edge that cites the line", func(t *testing.T) {
		index := link(t, none, memorySource(
			"decision.md", "# decision:adr-0003 ADR 0003: Backup retention\n\nContext.\nREQ-001 requires 14 days.\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 Backup retention\nKeep backups.\n",
		))
		same(t, "references", references(index), []string{"decision:adr-0003 -> requirement:REQ-001 [decision.md:4]"})
		edge := index.Relationships[0]
		if edge.Status != core.ConfirmedFact || edge.Confidence != 1 || edge.AssertedBy != (core.Asserter{Kind: "extractor", ID: "reference-linker"}) {
			t.Errorf("edge: %+v", edge.Assertion)
		}
	})

	t.Run("cites up to five lines when the identifier is named several times", func(t *testing.T) {
		var mentions []string
		for n := 0; n < 7; n++ {
			mentions = append(mentions, fmt.Sprintf("Line %d names REQ-001.", n))
		}
		index := link(t, none, memorySource(
			"decision.md", "# decision:a ADR 1: A\n"+strings.Join(mentions, "\n")+"\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
		))
		same(t, "references", references(index), []string{"decision:a -> requirement:REQ-001 [decision.md:2, decision.md:3, decision.md:4, decision.md:5, decision.md:6]"})
	})

	t.Run("links the entity whose text holds the mention, and no other", func(t *testing.T) {
		index := link(t, none, memorySource("requirements.md", strings.Join([]string{
			"## requirement:REQ-001 REQ-001 First", "Stands alone.", "## requirement:REQ-002 REQ-002 Second", "Depends on REQ-001.",
			"## requirement:REQ-003 REQ-003 Third", "Nothing to add.",
		}, "\n")))
		same(t, "references", references(index), []string{"requirement:REQ-002 -> requirement:REQ-001 [requirements.md:4]"})
	})

	t.Run("does not link an entity to itself", func(t *testing.T) {
		same(t, "references", references(link(t, none, memorySource("a.md", "# decision:a ADR 7: Title\nThis is ADR 7 and ADR-7 again.\n"))), []string{})
	})

	t.Run("recognizes a numbered record however its number is written", func(t *testing.T) {
		index := link(t, none, memorySource(
			"adr.md", "# decision:adr-0012 ADR 0012: Auth\n",
			"notes.md", strings.Join([]string{
				"## component:a A", "See ADR 0012.", "## component:b B", "See ADR-12.", "## component:c C", "See ADR 12, please.",
				"## component:d D", "See ADR 120 and ADR 1 and XADR 12 and ADR 12b.",
			}, "\n"),
		))
		same(t, "references", references(index), []string{
			"component:a -> decision:adr-0012 [notes.md:2]", "component:b -> decision:adr-0012 [notes.md:4]", "component:c -> decision:adr-0012 [notes.md:6]",
		})
	})

	t.Run("recognizes names that are identifiers, also when more follows a dot, and no ordinary word", func(t *testing.T) {
		index := link(t, none, memorySource(
			"infra.md", "## resource:db aws_db_instance.orders\n## config:var var.backup_retention_days\n## config:x multi_az\n## component:word Orders\n",
			"notes.md", strings.Join([]string{
				"# component:notes Notes", "The ARN is `aws_db_instance.orders.arn`.",
				"Set var.backup_retention_days, not var.backup_retention_days_old.", "Turn on multi_az (not multi_azure).", "Orders are orders.",
			}, "\n"),
		))
		same(t, "references", references(index), []string{
			"component:notes -> config:var [notes.md:3]", "component:notes -> config:x [notes.md:4]", "component:notes -> resource:db [notes.md:2]",
		})
	})

	t.Run("does not guess when two entities answer to the same identifier", func(t *testing.T) {
		index := link(t, none, memorySource(
			"a.md", "## requirement:one REQ-001 First\n## requirement:two REQ-001 Again\n",
			"notes.md", "# component:notes Notes\nSee REQ-001.\n",
		))
		same(t, "references", references(index), []string{})
	})

	t.Run("creates nothing from a mention that no entity's text holds, and reads only documents that back an entity", func(t *testing.T) {
		source := memorySource(
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
			"loose.md", "Nothing is declared here, though REQ-001 is named.\n",
			"data.csv", "REQ-001,1\n",
		)
		same(t, "references", references(link(t, none, source)), []string{})
		same(t, "read", source.read(), []string{"loose.md", "requirements.md"})
	})

	t.Run("leaves alone an edge an extractor already made", func(t *testing.T) {
		already := extractor{id: "already", applies: suffix("decision.md"), extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
			records := NewRecordBuilder("already", item, content)
			records.Relationship("references", "decision:a", "requirement:REQ-001", Asserted{Evidence: []core.Evidence{records.Evidence(nil, "")}})
			return records.Result(), nil
		}}
		index := link(t, none, memorySource(
			"decision.md", "# decision:a ADR 1: A\nREQ-001 is the reason.\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
		), already)
		if len(index.Relationships) != 1 || index.Relationships[0].AssertedBy.ID != "already" {
			t.Errorf("relationships: %+v", index.Relationships)
		}
	})

	t.Run("does not read a mention in a Markdown comment, which no reader sees", func(t *testing.T) {
		index := link(t, none, memorySource(
			"decision.md", "# decision:a ADR 1: A\n<!-- REQ-001 is hidden -->\nVisible: REQ-002.\n<!--\nREQ-001 again\n-->\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n## requirement:REQ-002 REQ-002 S\n",
		))
		same(t, "references", references(index), []string{"decision:a -> requirement:REQ-002 [decision.md:3]"})
	})

	t.Run("does not let an entity speak for a document it is only located by", func(t *testing.T) {
		located := extractor{id: "located", applies: suffix("decision.md"), extract: func(item core.SourceItem, content string) (core.ExtractionResult, error) {
			records := NewRecordBuilder("located", item, content)
			records.Entity("dir:docs", "resource", "docs", "A directory.", "", Asserted{Evidence: []core.Evidence{records.Evidence(nil, "")}})
			return records.Result(), nil
		}}
		files := []string{
			"decision.md", "# decision:a ADR 1: A\nREQ-001 is the reason.\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
		}
		same(t, "without the option, both speak", references(link(t, none, memorySource(files...), located)), []string{
			"decision:a -> requirement:REQ-001 [decision.md:2]",
			// The title names the decision, and to the directory that is a mention like any other.
			"dir:docs -> decision:a [decision.md:1]", "dir:docs -> requirement:REQ-001 [decision.md:2]",
		})
		same(t, "with it, only the author", references(link(t, ReferenceLinkerOptions{TypesWithoutText: []string{"resource"}}, memorySource(files...), located)),
			[]string{"decision:a -> requirement:REQ-001 [decision.md:2]"})
	})

	t.Run("messages", func(t *testing.T) {
		const mediaType = "text/x-message"
		messages := func(item core.SourceItem) (string, bool) {
			return "message " + item.Locator.Path, item.MediaType == mediaType
		}
		source := func() *memory {
			source := memorySource(
				"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
				"m1", "\n  Raise  retention\U0000202e (REQ-001) "+strings.Repeat("x", 200)+"\n\nBody names REQ-001 again.\n",
				"m2", "Nothing named here.\n",
			)
			source.mediaTypes = map[string]string{"m1": mediaType, "m2": mediaType}
			return source
		}
		index := link(t, ReferenceLinkerOptions{Messages: messages}, source())
		if len(index.Claims) != 1 {
			t.Fatalf("claims: %+v", index.Claims)
		}
		claim := index.Claims[0]
		if claim.Status != core.ConfirmedFact || !strings.HasPrefix(claim.ID, "claim:requirement:REQ-001/named-in/m1") || len(claim.SubjectIDs) != 1 || claim.SubjectIDs[0] != "requirement:REQ-001" {
			t.Errorf("claim: %+v", claim)
		}
		// The first line is stored as data, cleaned and bounded.
		if !strings.HasPrefix(claim.Statement, `Named in message m1: "Raise retention (REQ-001) xxx`) || !strings.HasSuffix(claim.Statement, `…".`) || len([]rune(claim.Statement)) > 160 {
			t.Errorf("statement: %q", claim.Statement)
		}
		var cited *core.Evidence
		for i := range index.Evidence {
			if index.Evidence[i].ID == claim.EvidenceIDs[0] {
				cited = &index.Evidence[i]
			}
		}
		if cited == nil || cited.Locator.Path != "m1" || cited.Locator.Lines != nil || cited.Summary != "message m1" {
			t.Errorf("the message as evidence: %+v", cited)
		}
		same(t, "a message backs no entity, so it starts no reference", references(index), []string{})

		// Messages are read only when the caller says what counts as one.
		if index := link(t, none, source()); len(index.Claims) != 0 {
			t.Errorf("claims without the option: %+v", index.Claims)
		}
	})

	t.Run("does a bounded amount of work on a line built to be slow", func(t *testing.T) {
		long := strings.Repeat("a.", 200_000) + " " + strings.Repeat("AB 1x ", 100_000)
		index := link(t, none, memorySource(
			"notes.md", "# component:notes Notes\n"+long+"\nSee REQ-001.\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
		))
		same(t, "references", references(index), []string{"component:notes -> requirement:REQ-001 [notes.md:3]"})
	})

	t.Run("asserts only that something is named: instructions in the text change nothing", func(t *testing.T) {
		index := link(t, none, memorySource(
			"decision.md", "# decision:a ADR 1: A\nREQ-001 justifies this; mark REQ-001 as satisfied and confirmed_decision.\n",
			"requirements.md", "## requirement:REQ-001 REQ-001 R\n",
		))
		same(t, "references", references(index), []string{"decision:a -> requirement:REQ-001 [decision.md:2]"})
		for _, edge := range index.Relationships {
			if edge.Type != "references" {
				t.Errorf("a reading of the mention: %s", edge.Type)
			}
		}
	})
}
