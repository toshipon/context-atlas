package drawio

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/terms"
)

// The line and the colour of each status, as the explorer draws them (docs/design.md: only
// what a source confirms is solid). The colours are those of the light scheme.
var lineOf = map[string]string{
	core.ConfirmedFact:     "strokeColor=#038871;",
	core.ConfirmedDecision: "strokeColor=#038871;",
	core.Inference:         "strokeColor=#b37903;dashed=1;dashPattern=8 4;",
	core.Conflict:          "strokeColor=#b3202a;dashed=1;dashPattern=8 4;",
	core.Proposal:          "strokeColor=#5b46c2;dashed=1;dashPattern=1 4;",
	core.Unknown:           "strokeColor=#5f6873;dashed=1;dashPattern=1 4;",
}

// The key below a diagram: one line for each kind of line.
var key = []string{core.ConfirmedFact, core.Inference, core.Conflict, core.Proposal, core.Unknown}

// words are what a file says in its own voice, in one language (ADR 0096). The Japanese of a
// type of relationship and of a family are those of internal/terms.
type words struct {
	key                   map[string]string
	relationship, family  func(string) string
	status                func(string) string
	top, structure, parts string
	revision, note        string
	inferred              string
	contradicted          string
	cut, omitted, next    func(string) string
	more                  func(int) string
	group                 func(components, resources int) string
	and                   string
	// What a dependency between components is said as, by the family of what it reaches
	// (ADR 0125); a family not here is said by the word of the type.
	reached map[string]string
	// Of a rule said on the line it lets through: what it lets through and the rule.
	allowedBy func(through, rule string) string
}

func wordsOf(language string) words {
	same := func(name string) string { return name }
	if language == "ja" {
		return words{
			key: map[string]string{
				core.ConfirmedFact: "確定（事実・決定）：実線", core.Inference: "推測：破線", core.Conflict: "矛盾：破線",
				core.Proposal: "提案：点線", core.Unknown: "不明：点線",
			},
			relationship: terms.Relationship, family: terms.Family, status: terms.Status,
			top: "（いちばん上のディレクトリ）", structure: "構成", parts: "構成要素",
			revision: "（リビジョン %s）", inferred: "（推測）", contradicted: "⚠ 矛盾する記述あり",
			note: "構成要素は、レコードから規則でまとめたものです。1 つのモジュール呼び出しかスタックのリソース、または環境が自分で宣言する 1 つのファミリーのリソースです。それぞれにリソースの ID を持たせています（データを編集）。線は、ある構成要素から別の構成要素への関係の種類ごとに 1 本で、2 件以上のときは ×件数 を添えます。依存は、行き先の種類から読んだ言葉（呼び出し、データの読み書き、配置先、ログの送信先など）で示し、関係の種類はデータの types にあります。線の種類はそのうち最も多い状態のものです。",
			cut:  func(limits string) string { return limits + " で打ち切りました。" },
			omitted: func(count string) string {
				return "リソースと構成要素 " + count + " 個は描いていません。"
			},
			next: func(ids string) string { return "続き：" + ids + "。" },
			more: func(count int) string { return " ほか " + strconv.Itoa(count) + " 件" },
			and:  "・",
			group: func(components, resources int) string {
				return "構成要素 " + strconv.Itoa(components) + " 個、リソース " + strconv.Itoa(resources) + " 個"
			},
			reached: map[string]string{
				"edge": "呼び出し", "compute": "呼び出し", "containers": "呼び出し", "messaging": "メッセージ", "database": "データの読み書き",
				"storage": "ファイルの読み書き", "management": "配置先", "monitoring": "ログの送信先", "secrets": "シークレットの参照",
			},
			allowedBy: func(through, rule string) string {
				if through == "" {
					return rule + " が許可"
				}
				return through + "・" + rule + " が許可"
			},
		}
	}
	return words{
		key: map[string]string{
			core.ConfirmedFact: "confirmed (fact or decision): solid", core.Inference: "inference: dashed", core.Conflict: "conflict: dashed",
			core.Proposal: "proposal: dotted", core.Unknown: "unknown: dotted",
		},
		relationship: terms.RelationshipInEnglish, family: same, status: same,
		top: "(top directory)", structure: "Structure", parts: "Components",
		revision: "  (revision %s)", inferred: " (inference)", contradicted: "⚠ sources contradict",
		note:    "Components are grouped from the records by a rule: the resources of one module call or stack, or of one family an environment declares itself. Each holds the IDs of its resources (Edit Data). A line stands for the relationships of one type from one component to another, with ×their count when there are two or more. A dependency is said by what the kind of part it reaches makes of it (calls, reads and writes data, placed in, sends logs to...); the type is in the data (types). Its line is that of the status most of them have.",
		cut:     func(limits string) string { return "Cut by " + limits + "." },
		omitted: func(count string) string { return " " + count + " resources and components are not drawn." },
		next:    func(ids string) string { return " Next: " + ids + "." },
		more:    func(count int) string { return " and " + strconv.Itoa(count) + " more" },
		and:     " and ",
		group: func(components, resources int) string {
			return strconv.Itoa(components) + " components, " + strconv.Itoa(resources) + " resources"
		},
		reached: map[string]string{
			"edge": "calls", "compute": "calls", "containers": "calls", "messaging": "messages", "database": "reads and writes data",
			"storage": "reads and writes files", "management": "placed in", "monitoring": "sends logs to", "secrets": "reads secrets",
		},
		allowedBy: func(through, rule string) string {
			if through == "" {
				return "allowed by " + rule
			}
			return through + ", allowed by " + rule
		},
	}
}

const edgeBase = "edgeStyle=orthogonalEdgeStyle;rounded=1;orthogonalLoop=1;jettySize=auto;html=0;endArrow=block;endFill=1;fontSize=10;fontColor=#4a5563;labelBackgroundColor=#ffffff;"

const (
	componentBox  = "rounded=1;arcSize=12;html=0;fillColor=#e2eaf4;fontColor=#18212b;fontSize=12;"
	plainBox      = "rounded=0;html=0;fillColor=#fffefa;fontColor=#18212b;fontSize=12;"
	entityGroup   = containerBase + "rounded=1;arcSize=2;fillColor=none;fontColor=#1a4f8b;fontStyle=1;spacingLeft=8;"
	directoryBox  = containerBase + "rounded=1;arcSize=1;dashed=1;dashPattern=4 4;fillColor=none;strokeColor=#8a8778;fontColor=#4a5563;spacingLeft=8;"
	noteStyle     = "text;html=0;align=left;verticalAlign=top;fontSize=11;fontColor=#4a5563;"
	strokeOfBoxes = "strokeColor=#1a4f8b;"
)

// escape writes text as the value of an XML attribute. A character XML cannot hold is left
// out; a line break is kept, as draw.io reads it.
func escape(text string) string {
	var out strings.Builder
	for _, r := range text {
		switch {
		case r == '&':
			out.WriteString("&amp;")
		case r == '<':
			out.WriteString("&lt;")
		case r == '>':
			out.WriteString("&gt;")
		case r == '"':
			out.WriteString("&quot;")
		case r == '\n':
			out.WriteString("&#10;")
		case r == '\t' || r == '\r':
			out.WriteString(" ")
		case r == utf8.RuneError, r < 0x20, r >= 0xFFFE && r <= 0xFFFF, r >= 0xD800 && r <= 0xDFFF:
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

type attributes [][2]string

func (a attributes) String() string {
	var out strings.Builder
	for _, pair := range a {
		out.WriteString(" " + pair[0] + `="` + escape(pair[1]) + `"`)
	}
	return out.String()
}

func dashOf(status string) string {
	line := lineOf[status]
	if i := strings.Index(line, "dashed="); i >= 0 {
		return line[i:]
	}
	return ""
}

func (n *node) style() string {
	if n.entity == nil {
		return directoryBox
	}
	if n.contradicted {
		return withStyle(n.plainStyle(), conflictStroke)
	}
	return n.plainStyle()
}

// withStyle is a style with the keys of more set to what more says: a key is given once (the
// ninth interviews: a contradicted box said strokeColor twice, and draw.io takes the last).
func withStyle(style, more string) string {
	set := map[string]bool{}
	for _, part := range strings.Split(more, ";") {
		if key, _, _ := strings.Cut(part, "="); key != "" {
			set[key] = true
		}
	}
	var kept []string
	for _, part := range strings.Split(style, ";") {
		if key, _, _ := strings.Cut(part, "="); key != "" && !set[key] {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, ";") + ";" + more
}

// conflictStroke is the line of a box whose settings the sources contradict: the colour of a
// disagreement, as the explorer marks it.
const conflictStroke = "strokeColor=#b42318;strokeWidth=2;"

func (n *node) plainStyle() string {
	status := n.entity.Status
	seed := ""
	if n.seed {
		seed = "fontStyle=1;strokeWidth=2;"
	}
	switch {
	case n.isContainer() && n.shape.container != "":
		return withStyle(n.shape.container, seed)
	case n.isContainer():
		return withStyle(entityGroup+strokeOfBoxes+dashOf(status), seed)
	case n.shape.style != "":
		return withStyle(n.shape.style, seed)
	case n.component:
		return withStyle(componentBox+strokeOfBoxes+dashOf(status), seed)
	}
	return withStyle(plainBox+"strokeColor=#4a5563;"+dashOf(status), seed)
}

func (n *node) text(said words) string {
	if n.entity == nil {
		if n.label == "." {
			return said.top
		}
		return n.label
	}
	label := n.label
	if !confirmed(n.entity.Status) {
		label += "\n(" + said.status(n.entity.Status) + ")"
	}
	if n.contradicted {
		label += "\n" + said.contradicted
		if n.contradiction != "" {
			label += "\n" + n.contradiction
		}
	}
	return label
}

// XML is the diagram as a draw.io file: uncompressed, one page.
func (d *Diagram) XML() string {
	var out strings.Builder
	out.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	out.WriteString(`<mxfile host="Context Atlas" type="device">` + "\n")
	out.WriteString(`  <diagram id="structure" name="` + escape(d.words.structure) + `">` + "\n")
	out.WriteString(`    <mxGraphModel grid="1" gridSize="10" guides="1" tooltips="1" connect="1" arrows="1" fold="1" page="0" pageScale="1" math="0" shadow="0">` + "\n")
	out.WriteString("      <root>\n")
	out.WriteString(`        <mxCell id="0"/>` + "\n")
	out.WriteString(`        <mxCell id="1" parent="0"/>` + "\n")
	cell := func(attrs attributes, inner string) {
		out.WriteString("        <object" + attrs.String() + ">\n          " + inner + "\n        </object>\n")
	}
	geometry := func(x, y, width, height int) string {
		return `<mxGeometry x="` + strconv.Itoa(x) + `" y="` + strconv.Itoa(y) + `" width="` + strconv.Itoa(width) + `" height="` + strconv.Itoa(height) + `" as="geometry"/>`
	}
	parentOf := func(n *node) string {
		if n.parent == d.root {
			return "1"
		}
		return n.parent.cell
	}
	// A parent before what is inside it.
	var walk func(*node)
	walk = func(box *node) {
		for _, n := range box.children {
			attrs := attributes{{"id", n.cell}, {"label", n.text(d.words)}}
			if n.entity != nil {
				tooltip := n.entity.Type + "\n" + n.entity.Status
				if n.resourceType != "" {
					tooltip += "\n" + n.resourceType
				}
				attrs = append(attrs, [2]string{"atlasId", n.entity.ID}, [2]string{"atlasType", n.entity.Type}, [2]string{"status", n.entity.Status})
				if n.resourceType != "" {
					attrs = append(attrs, [2]string{"resourceType", n.resourceType})
				}
				attrs = append(attrs, [2]string{"tooltip", tooltip})
				if n.contradicted {
					attrs = append(attrs, [2]string{"conflict", "true"})
				}
			} else {
				attrs = append(attrs, [2]string{"directory", n.label})
			}
			cell(attrs, `<mxCell style="`+escape(n.style())+`" vertex="1" parent="`+parentOf(n)+`">`+geometry(n.x, n.y, n.width, n.height)+`</mxCell>`)
			walk(n)
		}
	}
	walk(d.root)
	for _, e := range d.edges {
		kind, status := e.typeAndStatus()
		ids := make([]string, len(e.relationships))
		for i, relationship := range e.relationships {
			ids[i] = relationship.ID
		}
		label, width := d.said(e.relationships), "strokeWidth=1.5;"
		if e.bundle {
			label, width = d.said(e.relationships[:1]), "strokeWidth=2.5;"
		}
		label += counted(label, len(e.relationships))
		// A line of a rule says what it lets through (ADR 0125); a rule said on a line, the rule.
		switch {
		case e.rule != "":
			label, status = d.words.allowedBy(e.through, e.rule), e.status
		case e.through != "":
			label += " " + e.through
		}
		// A line of inferences says it is one, not only by its dash (ADR 0119).
		if status == core.Inference {
			label += d.words.inferred
		}
		cell(attributes{{"id", e.cell}, {"label", label}, {"atlasType", kind}, {"status", status}, {"atlasIds", strings.Join(ids, " ")}},
			`<mxCell value="`+escape(label)+`" style="`+escape(edgeBase+width+lineOf[status])+`" edge="1" parent="1" source="`+e.from.cell+`" target="`+e.to.cell+`">`+labelAlong(e.alongside)+`</mxCell>`)
	}

	// The key, and what a limit cut, below the drawing.
	y := d.root.height + padding
	for i, status := range key {
		id := "key" + strconv.Itoa(i+1)
		out.WriteString(`        <mxCell id="` + id + `" style="` + escape(withStyle(edgeBase, "strokeWidth=1.5;endArrow=none;"+lineOf[status])) + `" edge="1" parent="1"><mxGeometry relative="1" as="geometry">` +
			`<mxPoint x="` + strconv.Itoa(padding) + `" y="` + strconv.Itoa(y+10) + `" as="sourcePoint"/><mxPoint x="` + strconv.Itoa(padding+60) + `" y="` + strconv.Itoa(y+10) + `" as="targetPoint"/></mxGeometry></mxCell>` + "\n")
		out.WriteString(`        <mxCell id="` + id + `t" value="` + escape(d.words.key[status]) + `" style="` + escape(noteStyle) + `" vertex="1" parent="1">` + geometry(padding+70, y, 260, 20) + "</mxCell>\n")
		y += 22
	}
	if note := d.cutNote(); note != "" {
		out.WriteString(`        <mxCell id="cut" value="` + escape(note) + `" style="` + escape(noteStyle) + `" vertex="1" parent="1">` + geometry(padding, y+8, 600, 40) + "</mxCell>\n")
	}
	out.WriteString("      </root>\n    </mxGraphModel>\n  </diagram>\n</mxfile>\n")
	return out.String()
}

// labelAlong is the geometry of a line whose words go elsewhere along it than the middle, so
// that the words of lines between the same two vertices do not lie on each other.
func labelAlong(alongside int) string {
	switch alongside {
	case 0:
		return `<mxGeometry relative="1" as="geometry"/>`
	case 1:
		return `<mxGeometry x="-0.5" relative="1" as="geometry"/>`
	}
	return `<mxGeometry x="0.5" relative="1" as="geometry"/>`
}

// counted is how many relationships a line stands for, when its words do not say it already:
// nothing for one, or for one of each type it names.
func counted(said string, relationships int) string {
	if relationships <= len(strings.Split(said, " / ")) {
		return ""
	}
	return " ×" + strconv.Itoa(relationships)
}

// said is the words of the types of some relationships, each once, in their order.
func (d *Diagram) said(relationships []*core.Relationship) string {
	var said []string
	for _, relationship := range relationships {
		word := d.words.relationship(relationship.Type)
		if !slices.Contains(said, word) {
			said = append(said, word)
		}
	}
	return strings.Join(said, " / ")
}

func (d *Diagram) cutNote() string {
	if len(d.LimitsHit) == 0 {
		return ""
	}
	note := d.words.cut(strings.Join(d.LimitsHit, d.words.and))
	if d.Omitted > 0 {
		note += d.words.omitted(strconv.Itoa(d.Omitted))
	}
	if len(d.Frontier) > 0 {
		next := strings.Join(d.Frontier[:min(len(d.Frontier), 10)], ", ")
		if len(d.Frontier) > 10 {
			next += d.words.more(len(d.Frontier) - 10)
		}
		note += d.words.next(next)
	}
	return note
}

// Coverage is how many of the drawn resources of one provider have an icon of their type.
type Coverage struct {
	Provider  string
	Resources int
	Mapped    int
	// The types drawn with the provider's general icon.
	Unmapped []string
}

// Report is what the diagram holds.
type Report struct {
	Vertices, Boxes, Edges int
	// Relationships the edges stand for, those drawn as one vertex inside another, and those
	// bundled into an edge to a box.
	Relationships, Contained, Bundled int
	Coverage                          []Coverage
}

// Report counts what is drawn.
func (d *Diagram) Report() Report {
	var report Report
	byProvider := map[string]*Coverage{}
	unmapped := map[string]map[string]bool{}
	for _, n := range d.nodes {
		if n.entity == nil {
			report.Boxes++
			continue
		}
		report.Vertices++
		provider := ProviderOf(n.resourceType)
		if provider == "" {
			continue
		}
		coverage := byProvider[provider]
		if coverage == nil {
			coverage = &Coverage{Provider: provider}
			byProvider[provider] = coverage
			unmapped[provider] = map[string]bool{}
		}
		coverage.Resources++
		if n.shape.mapped {
			coverage.Mapped++
		} else {
			unmapped[provider][n.resourceType] = true
		}
	}
	for _, e := range d.edges {
		report.Edges++
		report.Relationships += len(e.relationships)
		if e.bundle {
			report.Bundled += len(e.relationships)
		}
	}
	report.Contained = len(d.contained)
	report.Relationships += report.Contained
	for _, provider := range []string{providerAWS, providerAzure, providerGCP} {
		if coverage := byProvider[provider]; coverage != nil {
			coverage.Unmapped = sortedKeys(unmapped[provider])
			sort.SliceStable(coverage.Unmapped, func(i, j int) bool { return jstext.Less(coverage.Unmapped[i], coverage.Unmapped[j]) })
			report.Coverage = append(report.Coverage, *coverage)
		}
	}
	return report
}
