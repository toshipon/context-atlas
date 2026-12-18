package designreview

import (
	"fmt"
	"html"
	"strings"
)

// Sentences the generator writes itself. A model cannot remove them.
const (
	sentenceExploratory  = "This is an exploratory view, not an accepted architecture decision."
	sentenceTruth        = "The canonical model and the pull request remain the sources of truth."
	sentenceApproval     = "This view does not approve the design."
	sentenceQuiz         = "A quiz score is not proof that the design is correct."
	sentenceVerified     = "Independently verified here means the text was read at the named commit. It is not a test run, and it is not proof the design is correct."
	sentenceHistorical   = "Historically reported means the figure is quoted from a source. It was not run again for this page."
	sentenceMissing      = "Missing means the source does not report it, and this page does not fill it in."
	sentenceConflict     = "Conflicting means the sources do not agree, and this page does not pick a side."
	sentenceUnverifiable = "Unverifiable means there is no hash to compare, so this page cannot show that the lines still match."
	sentenceForgot       = "A constraint that is absent from the model is absent from this view."
	sentenceNoRequest    = "Asking for review is something a person writes on the pull request. This page does not send a review, record approval, or store a score."
)

// Render checks the model and returns one HTML document.
// The same model always returns the same bytes.
func (m Model) Render() (string, error) {
	if err := m.validate(); err != nil {
		return "", err
	}
	if err := m.scanSecrets(); err != nil {
		return "", err
	}
	var b strings.Builder
	m.writePage(&b)
	page := b.String()
	if err := scanText(page, "html"); err != nil {
		return "", err
	}
	if err := m.covered(page); err != nil {
		return "", err
	}
	return page, nil
}

func (m Model) covered(page string) error {
	var issues Invalid
	for _, record := range m.Records {
		if !record.Material {
			continue
		}
		if !strings.Contains(page, `data-record="`+record.ID+`"`) || !strings.Contains(page, html.EscapeString(record.Statement)) {
			issues = append(issues, Issue{Path: "records." + record.ID, Message: "a material constraint is missing from the view"})
		}
	}
	if len(issues) > 0 {
		return issues
	}
	return nil
}

func (m Model) writePage(b *strings.Builder) {
	sources := map[string]Source{}
	for _, source := range m.Sources {
		sources[source.ID] = source
	}
	title := html.EscapeString(m.Title)
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<meta http-equiv=\"Content-Security-Policy\" content=\"default-src &#39;none&#39;; style-src &#39;unsafe-inline&#39;; script-src &#39;unsafe-inline&#39;; img-src &#39;none&#39;; connect-src &#39;none&#39;; form-action &#39;none&#39;; base-uri &#39;none&#39;\">\n")
	fmt.Fprintf(b, "<title>%s</title>\n", title)
	b.WriteString("<style>\n")
	b.WriteString(pageCSS)
	b.WriteString("</style>\n</head>\n<body>\n")

	b.WriteString("<header class=\"top\">\n<p class=\"flag\">")
	b.WriteString(sentenceExploratory)
	b.WriteString("</p>\n<h1>")
	b.WriteString(title)
	b.WriteString("</h1>\n<p class=\"pin\">Tied to commit <code>")
	b.WriteString(html.EscapeString(m.TiedTo.SHA))
	b.WriteString("</code> in <code>")
	b.WriteString(html.EscapeString(m.TiedTo.Repository))
	b.WriteString("</code>. ")
	b.WriteString(html.EscapeString(m.TiedTo.Subject))
	b.WriteString("</p>\n<p>")
	b.WriteString(sentenceTruth)
	b.WriteString(" ")
	b.WriteString(sentenceApproval)
	b.WriteString("</p>\n<ul class=\"truth\">\n")
	for _, id := range m.SourcesOfTruth {
		b.WriteString("<li>")
		m.writeSource(b, sources[id])
		b.WriteString("</li>\n")
	}
	b.WriteString("</ul>\n<div class=\"modes\" role=\"group\" aria-label=\"Mode\">\n")
	b.WriteString("<button type=\"button\" data-set-mode=\"reviewer\" aria-pressed=\"true\">Reviewer</button>\n")
	b.WriteString("<button type=\"button\" data-set-mode=\"author\" aria-pressed=\"false\">Author</button>\n")
	b.WriteString("</div>\n<p class=\"note\">")
	b.WriteString(html.EscapeString(m.Approval.Note))
	b.WriteString("</p>\n<label class=\"approval\"><input type=\"checkbox\" disabled> Owner approval recorded in this view</label>\n")
	b.WriteString("</header>\n")

	b.WriteString("<div id=\"mode-reviewer\" data-mode=\"reviewer\">\n")
	m.writeReviewer(b, sources)
	b.WriteString("</div>\n")
	b.WriteString("<div id=\"mode-author\" data-mode=\"author\" hidden>\n")
	m.writeAuthor(b)
	b.WriteString("</div>\n")
	b.WriteString("<script>\n")
	b.WriteString(pageScript)
	b.WriteString("</script>\n</body>\n</html>\n")
}

func (m Model) writeReviewer(b *strings.Builder, sources map[string]Source) {
	if len(m.ReadFirst) > 0 {
		b.WriteString("<nav class=\"first\" aria-label=\"Read first\"><h2>Read first</h2><ul>\n")
		for _, id := range m.ReadFirst {
			record := m.record(id)
			fmt.Fprintf(b, "<li><a href=\"#rec-%s\">%s</a></li>\n", html.EscapeString(id), html.EscapeString(record.Title))
		}
		b.WriteString("</ul></nav>\n")
	}
	b.WriteString("<section id=\"flows\"><h2>Before and after</h2>\n")
	b.WriteString("<div class=\"filters\" role=\"group\" aria-label=\"Surface\">\n")
	for _, item := range [][2]string{{"all", "All"}, {"index", "Index"}, {"state", "State"}, {"sync", "Sync"}, {"verify", "Verify"}, {"ask", "Ask"}, {"rules", "Rules"}, {"migration", "Migration"}, {"records", "Records"}} {
		pressed := "false"
		if item[0] == "all" {
			pressed = "true"
		}
		fmt.Fprintf(b, "<button type=\"button\" data-filter-kind=\"surface\" data-filter=\"%s\" aria-pressed=\"%s\">%s</button>\n", item[0], pressed, item[1])
	}
	b.WriteString("</div>\n")
	for _, flow := range m.Flows {
		fmt.Fprintf(b, "<article class=\"flow\" data-filterable data-surfaces=\"%s\" id=\"%s\">\n<h3>%s</h3>\n<div class=\"cols\">\n<div><h4>Before</h4><ol>\n", html.EscapeString(flow.Surface), html.EscapeString(flow.ID), html.EscapeString(flow.Title))
		for _, step := range flow.Before {
			b.WriteString("<li>")
			b.WriteString(html.EscapeString(step.Text))
			b.WriteString("</li>\n")
		}
		b.WriteString("</ol></div>\n<div><h4>After</h4><ol>\n")
		for _, step := range flow.After {
			b.WriteString("<li>")
			b.WriteString(html.EscapeString(step.Text))
			b.WriteString("</li>\n")
		}
		b.WriteString("</ol></div>\n</div>\n<ul class=\"links\">\n")
		for _, id := range flow.RecordIDs {
			fmt.Fprintf(b, "<li><a href=\"#rec-%s\">%s</a></li>\n", html.EscapeString(id), html.EscapeString(id))
		}
		for _, id := range flow.SourceIDs {
			b.WriteString("<li>")
			m.writeSource(b, sources[id])
			b.WriteString("</li>\n")
		}
		b.WriteString("</ul></article>\n")
	}
	b.WriteString("</section>\n")

	sections := []struct {
		id, title, kind, intro string
	}{
		{"requirements", "Requirement", KindRequirement, ""},
		{"changes", "What changed", KindChange, ""},
		{"scenarios", "Failure scenarios", KindScenario, ""},
		{"decisions", "Decisions and trade-offs", KindDecision, ""},
		{"alternatives", "Alternatives", KindAlternative, ""},
		{"rationale", "Rationale", KindRationale, "Rationale is quoted short. The ADR keeps the full wording."},
		{"constraints", "Material constraints", KindConstraint, sentenceForgot},
		{"evidence", "Evidence", KindEvidence, ""},
		{"risks", "Residual risk", KindRisk, ""},
		{"invariants", "Invariants", KindInvariant, ""},
		{"dependencies", "Dependencies", KindDependency, ""},
	}
	for _, section := range sections {
		records := m.ofKind(section.kind)
		if len(records) == 0 {
			continue
		}
		fmt.Fprintf(b, "<section id=\"%s\"><h2>%s</h2>\n", section.id, section.title)
		if section.kind == KindEvidence {
			b.WriteString("<div class=\"filters\" role=\"group\" aria-label=\"Evidence state\">\n")
			for _, item := range [][2]string{{"all", "All states"}, {StateHistoricallyReported, "Historically reported"}, {StateIndependentlyVerified, "Independently verified"}, {StateMissing, "Missing"}, {StateUnverifiable, "Unverifiable"}, {StateConflicting, "Conflicting"}} {
				pressed := "false"
				if item[0] == "all" {
					pressed = "true"
				}
				fmt.Fprintf(b, "<button type=\"button\" data-filter-kind=\"evidence\" data-filter=\"%s\" aria-pressed=\"%s\">%s</button>\n", item[0], pressed, item[1])
			}
			b.WriteString("</div>\n<ul class=\"legend\">\n<li>")
			b.WriteString(sentenceHistorical)
			b.WriteString("</li>\n<li>")
			b.WriteString(sentenceVerified)
			b.WriteString("</li>\n<li>")
			b.WriteString(sentenceMissing)
			b.WriteString("</li>\n<li>")
			b.WriteString(sentenceUnverifiable)
			b.WriteString("</li>\n<li>")
			b.WriteString(sentenceConflict)
			b.WriteString("</li>\n</ul>\n")
		}
		if section.kind == KindConstraint {
			n := 0
			for _, record := range records {
				if record.Material {
					n++
				}
			}
			fmt.Fprintf(b, "<p>%d of %d constraints in the model are marked material and shown here. %s</p>\n", n, len(records), sentenceForgot)
		}
		if section.intro != "" && section.kind != KindConstraint {
			fmt.Fprintf(b, "<p>%s</p>\n", html.EscapeString(section.intro))
		}
		for _, record := range records {
			m.writeRecord(b, record, sources)
		}
		b.WriteString("</section>\n")
	}
	b.WriteString("<section id=\"review-gaps\"><h2>Unresolved, missing, and conflicting</h2>\n")
	m.writeGaps(b)
	b.WriteString("</section>\n")
	b.WriteString("<section id=\"sources\"><h2>Sources</h2><ul class=\"sources\">\n")
	for _, source := range m.Sources {
		fmt.Fprintf(b, "<li id=\"src-%s\">", html.EscapeString(source.ID))
		m.writeSource(b, source)
		b.WriteString("</li>\n")
	}
	b.WriteString("</ul></section>\n")
}

func (m Model) writeAuthor(b *strings.Builder) {
	b.WriteString("<section id=\"quiz\"><h2>Comprehension, before you ask for review</h2>\n<p class=\"warn\">")
	b.WriteString(sentenceQuiz)
	b.WriteString(" ")
	b.WriteString(sentenceApproval)
	b.WriteString("</p>\n<p>")
	b.WriteString(sentenceNoRequest)
	b.WriteString("</p>\n<div id=\"quiz-form\">\n")
	for _, question := range m.Quiz {
		fmt.Fprintf(b, "<fieldset data-question data-answer=\"%d\">\n<legend>%s</legend>\n", *question.Answer, html.EscapeString(question.Prompt))
		for i, choice := range question.Choices {
			fmt.Fprintf(b, "<label><input type=\"radio\" name=\"%s\" value=\"%d\"> %s</label>\n", html.EscapeString(question.ID), i, html.EscapeString(choice))
		}
		b.WriteString("<p data-because hidden>")
		b.WriteString(html.EscapeString(question.Because))
		b.WriteString(" ")
		for _, id := range question.RecordIDs {
			fmt.Fprintf(b, "<a href=\"#rec-%s\">%s</a> ", html.EscapeString(id), html.EscapeString(id))
		}
		b.WriteString("</p></fieldset>\n")
	}
	b.WriteString("<button type=\"button\" id=\"quiz-check\">Check answers</button>\n<p id=\"quiz-score\" hidden></p>\n</div></section>\n")
	b.WriteString("<section id=\"author-gaps\"><h2>Gap report</h2>\n<p>The report is the records below. It is not a judgement that the design is wrong, and a short list is not proof that nothing was missed.</p>\n")
	m.writeGaps(b)
	b.WriteString("</section>\n")
}

func (m Model) writeGaps(b *strings.Builder) {
	gaps := m.Gaps()
	fmt.Fprintf(b, "<p>%d gaps from the model.</p>\n<ul class=\"gaps\">\n", len(gaps))
	for _, gap := range gaps {
		fmt.Fprintf(b, "<li data-gap=\"%s\" data-gap-kind=\"%s\"><a href=\"#rec-%s\">%s</a> <span class=\"badge state-%s\">%s</span><p>%s</p></li>\n",
			html.EscapeString(gap.ID), html.EscapeString(gap.Kind), html.EscapeString(gap.RecordID),
			html.EscapeString(gap.Title), html.EscapeString(gap.Kind), html.EscapeString(labelFor(gap.Kind)),
			html.EscapeString(gap.Detail))
	}
	b.WriteString("</ul>\n")
}

func (m Model) writeRecord(b *strings.Builder, record Record, sources map[string]Source) {
	fmt.Fprintf(b, "<article id=\"rec-%s\" data-record=\"%s\" data-kind=\"%s\" data-standing=\"%s\" data-filterable",
		html.EscapeString(record.ID), html.EscapeString(record.ID), html.EscapeString(record.Kind), html.EscapeString(record.Standing))
	if len(record.Surfaces) > 0 {
		fmt.Fprintf(b, " data-surfaces=\"%s\"", html.EscapeString(strings.Join(record.Surfaces, " ")))
	}
	if record.EvidenceState != "" {
		fmt.Fprintf(b, " data-evidence-state=\"%s\"", html.EscapeString(record.EvidenceState))
	}
	b.WriteString(">\n<header><span class=\"kind\">")
	b.WriteString(html.EscapeString(record.Kind))
	b.WriteString("</span> <span class=\"badge standing\">")
	b.WriteString(html.EscapeString(record.Standing))
	b.WriteString("</span>")
	if record.Material {
		b.WriteString(" <span class=\"badge material\">material</span>")
	}
	if record.EvidenceState != "" {
		fmt.Fprintf(b, " <span class=\"badge state-%s\">%s</span>", html.EscapeString(record.EvidenceState), html.EscapeString(labelFor(record.EvidenceState)))
	}
	fmt.Fprintf(b, "<h3>%s</h3></header>\n<p class=\"statement\">%s</p>\n", html.EscapeString(record.Title), html.EscapeString(record.Statement))
	if record.Before != "" || record.After != "" {
		b.WriteString("<div class=\"cols\">\n")
		if record.Before != "" {
			b.WriteString("<div><h4>Before</h4><p>")
			b.WriteString(html.EscapeString(record.Before))
			b.WriteString("</p></div>\n")
		}
		if record.After != "" {
			b.WriteString("<div><h4>After</h4><p>")
			b.WriteString(html.EscapeString(record.After))
			b.WriteString("</p></div>\n")
		}
		b.WriteString("</div>\n")
	}
	b.WriteString("<details><summary>Sources</summary><ul>\n")
	for _, id := range record.SourceIDs {
		b.WriteString("<li>")
		m.writeSource(b, sources[id])
		b.WriteString("</li>\n")
	}
	for _, id := range record.DependsOn {
		fmt.Fprintf(b, "<li>Depends on <a href=\"#rec-%s\">%s</a></li>\n", html.EscapeString(id), html.EscapeString(id))
	}
	for _, id := range record.EvidenceIDs {
		fmt.Fprintf(b, "<li>Evidence <a href=\"#rec-%s\">%s</a></li>\n", html.EscapeString(id), html.EscapeString(id))
	}
	b.WriteString("</ul></details></article>\n")
}

func (m Model) writeSource(b *strings.Builder, source Source) {
	label := html.EscapeString(source.Label)
	if source.URL != "" {
		fmt.Fprintf(b, "<a href=\"%s\">%s</a>", html.EscapeString(source.URL), label)
	} else {
		b.WriteString(label)
	}
	if source.Path != "" {
		b.WriteString(" <code>")
		b.WriteString(html.EscapeString(source.Path))
		b.WriteString("</code>")
	}
	if source.Locator != "" {
		b.WriteString(" <span class=\"loc\">")
		b.WriteString(html.EscapeString(source.Locator))
		b.WriteString("</span>")
	}
	if source.Commit != "" {
		b.WriteString(" <code>")
		b.WriteString(html.EscapeString(source.Commit))
		b.WriteString("</code>")
	}
}

func (m Model) record(id string) Record {
	for _, record := range m.Records {
		if record.ID == id {
			return record
		}
	}
	return Record{}
}

func (m Model) ofKind(kind string) []Record {
	var out []Record
	for _, record := range m.Records {
		if record.Kind == kind {
			out = append(out, record)
		}
	}
	return out
}

func labelFor(state string) string {
	switch state {
	case StateHistoricallyReported:
		return "Historically reported"
	case StateIndependentlyVerified:
		return "Independently verified"
	case StateMissing:
		return "Missing"
	case StateUnverifiable:
		return "Unverifiable"
	case StateConflicting:
		return "Conflicting"
	case "unresolved":
		return "Unresolved"
	default:
		return state
	}
}

const pageCSS = `
:root { color-scheme: light; --ink: #1c1915; --muted: #4a453e; --line: #d9d3c7; --paper: #f6f3ec; --card: #fffdf8; --green: #0f5132; --brown: #5c3d0a; --purple: #4a2d66; --red: #7a1f1f; --gray: #3f3c38; }
* { box-sizing: border-box; }
body { margin: 0; font: 16px/1.5 ui-sans-serif, system-ui, sans-serif; color: var(--ink); background: var(--paper); }
header.top, section, nav.first { max-width: 980px; margin: 0 auto; padding: 1rem 1.25rem; }
header.top { background: #16382c; color: #f6f3ec; }
header.top a { color: #f3e2b8; }
h1 { font-size: 1.7rem; line-height: 1.25; margin: 0.2rem 0 0.6rem; }
h2 { font-size: 1.25rem; margin: 0 0 0.6rem; }
h3 { font-size: 1.05rem; margin: 0.35rem 0; }
h4 { margin: 0 0 0.35rem; font-size: 0.85rem; letter-spacing: 0.04em; text-transform: uppercase; color: var(--muted); }
p, li { max-width: 72ch; }
.flag, .warn { font-weight: 650; }
.pin, .note, .loc { color: inherit; }
header.top .pin, header.top .note { color: #e7e1d6; }
code { font-family: ui-monospace, monospace; font-size: 0.86em; }
article, .flow { background: var(--card); border: 1px solid var(--line); border-radius: 10px; padding: 0.8rem 1rem; margin: 0.7rem 0; }
.cols { display: grid; grid-template-columns: 1fr 1fr; gap: 0.8rem; }
.cols > div { border-top: 3px solid var(--line); padding-top: 0.4rem; }
.cols > div:last-child { border-top-color: var(--green); }
.kind { text-transform: uppercase; letter-spacing: 0.04em; font-size: 0.75rem; color: var(--muted); }
.badge { display: inline-block; border-radius: 999px; padding: 0.05rem 0.5rem; font-size: 0.75rem; margin-left: 0.2rem; }
.standing { background: #ece7dc; color: var(--ink); }
.material { background: #d9efe4; color: var(--green); }
.state-historically_reported { background: #f4e6cf; color: var(--brown); }
.state-independently_verified { background: #d9efe4; color: var(--green); }
.state-missing { background: #eceae6; color: var(--gray); }
.state-unverifiable { background: #efe6f6; color: var(--purple); }
.state-conflicting, .state-unresolved { background: #f8e4e4; color: var(--red); }
button { font: inherit; border: 1px solid #8d867a; background: #fff; color: var(--ink); border-radius: 999px; padding: 0.25rem 0.7rem; margin: 0.15rem 0.15rem 0.15rem 0; cursor: pointer; }
button[aria-pressed="true"] { background: #16382c; color: #f6f3ec; border-color: #16382c; }
header.top button { background: transparent; color: #f6f3ec; border-color: #d5ccba; }
header.top button[aria-pressed="true"] { background: #f6f3ec; color: #16382c; border-color: #f6f3ec; }
.approval { display: block; margin-top: 0.6rem; }
.legend { padding-left: 1.1rem; }
.statement { margin-top: 0.2rem; }
.links { padding-left: 1.1rem; margin: 0.7rem 0 0; }
.links code { word-break: break-all; }
fieldset { border: 1px solid var(--line); background: var(--card); border-radius: 10px; margin: 0.7rem 0; }
fieldset label { display: block; margin: 0.25rem 0; }
fieldset[data-result="right"] { border-color: var(--green); }
fieldset[data-result="wrong"] { border-color: var(--red); }
#quiz-check { margin-top: 0.4rem; }
a { color: #0f3d73; }
@media (max-width: 720px) { .cols { grid-template-columns: 1fr; } }
`

const pageScript = `
(function () {
  var surface = "all";
  var evidence = "all";
  function show(mode) {
    document.getElementById("mode-reviewer").hidden = mode !== "reviewer";
    document.getElementById("mode-author").hidden = mode !== "author";
    var buttons = document.querySelectorAll("[data-set-mode]");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-pressed", buttons[i].getAttribute("data-set-mode") === mode ? "true" : "false");
    }
  }
  function apply() {
    var cards = document.querySelectorAll("#mode-reviewer [data-filterable]");
    for (var i = 0; i < cards.length; i++) {
      var card = cards[i];
      var surfaces = card.getAttribute("data-surfaces");
      var state = card.getAttribute("data-evidence-state");
      var surfaceOk = surface === "all" || surfaces === null || surfaces.split(" ").indexOf(surface) >= 0;
      var evidenceOk = evidence === "all" || state === null || state === evidence;
      card.hidden = !(surfaceOk && evidenceOk);
    }
    var sections = document.querySelectorAll("#mode-reviewer section");
    for (var s = 0; s < sections.length; s++) {
      var section = sections[s];
      if (section.querySelector("[data-filter]")) continue;
      var items = section.querySelectorAll("[data-filterable]");
      if (items.length === 0) continue;
      var any = false;
      for (var n = 0; n < items.length; n++) if (!items[n].hidden) any = true;
      section.hidden = !any;
    }
  }
  var modeButtons = document.querySelectorAll("[data-set-mode]");
  for (var i = 0; i < modeButtons.length; i++) {
    modeButtons[i].addEventListener("click", function () { show(this.getAttribute("data-set-mode")); });
  }
  var filters = document.querySelectorAll("[data-filter]");
  for (var j = 0; j < filters.length; j++) {
    filters[j].addEventListener("click", function () {
      var kind = this.getAttribute("data-filter-kind");
      var value = this.getAttribute("data-filter");
      if (kind === "surface") surface = value;
      if (kind === "evidence") evidence = value;
      var peers = document.querySelectorAll('[data-filter-kind="' + kind + '"]');
      for (var k = 0; k < peers.length; k++) peers[k].setAttribute("aria-pressed", peers[k] === this ? "true" : "false");
      apply();
    });
  }
  var links = document.querySelectorAll('a[href^="#rec-"]');
  for (var n = 0; n < links.length; n++) {
    links[n].addEventListener("click", function () { show("reviewer"); });
  }
  document.getElementById("quiz-check").addEventListener("click", function () {
    var questions = document.querySelectorAll("[data-question]");
    var correct = 0;
    for (var q = 0; q < questions.length; q++) {
      var chosen = questions[q].querySelector("input:checked");
      var ok = chosen && chosen.value === questions[q].getAttribute("data-answer");
      if (ok) correct++;
      questions[q].setAttribute("data-result", ok ? "right" : "wrong");
      questions[q].querySelector("[data-because]").hidden = false;
    }
    var score = document.getElementById("quiz-score");
    score.hidden = false;
    score.textContent = correct + " of " + questions.length + ". A quiz score is not proof that the design is correct.";
  });
})();
`
