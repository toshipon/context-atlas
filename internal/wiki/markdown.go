package wiki

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/terms"
)

// The wiki as Markdown (ADR 0039): a file for each page, for a reader who reads in an editor or
// on a forge, with the diagrams as Mermaid built from the same records the explorer draws, each
// sentence a model wrote with a footnote of the lines it cites, and no link to this machine.

// Page is what a page of the wiki says, as Markdown: a file and its text.
type MarkdownFile struct {
	Name, Text string
	// Of the page of a feature: who uses it.
	audience string
}

// Written says what a page of the wiki was written with: the explanation of each page, as a
// reader is shown it, and whether it still stands for the index.
type Written struct {
	Explanations map[string]*agent.Explanation
	Stale        map[string]string
	// The files whose lines the explanation of a page cites and that changed since it was
	// written (agent.ChangedSources): a page says its sources changed only when there is one.
	Changed map[string][]string
}

var markdownWords = map[string]map[string]string{
	"en": {
		"language": "en", "inferred": " (inference)",
		"kind:" + KindOverview: "Overview", "kind:" + KindArchitecture: "System architecture", "kind:" + KindFlows: "Main flows", "kind:" + KindFlow: "Flow",
		"kind:" + KindFeatures: "Features", "kind:" + KindFeature: "Feature", "kind:" + KindData: "Data and integrations", "kind:" + KindOperations: "Environments and operations", "kind:" + KindGlossary: "Glossary",
		"role:" + RoleUsers: "Users", "role:" + RoleEdge: "Edge", "role:" + RoleGateway: "Gateway", "role:" + RoleApps: "Apps", "role:" + RoleMessaging: "Messaging", "role:" + RoleData: "Data",
		"role:" + RoleExternal: "Outside systems", "role:" + RoleOther: "Other", "role:" + RoleSupport: "Supporting",
		"carries:" + CarriesRequest: "requests", "carries:" + CarriesMessage: "messages", "carries:" + CarriesData: "reads and writes", "carries:" + CarriesCache: "cache", "carries:" + CarriesFile: "files", "carries:" + CarriesHTTPS: "HTTPS", "carries:" + CarriesWebhook: "webhook", "operators": "Features of operators", "layers": "Layer by layer",
		"kind:payment": "Payment and card services", "kind:store": "App stores", "kind:notification": "Push notifications", "kind:analytics": "Analytics", "kind:storage": "Storage",
		"kind:database": "Databases", "kind:cache": "Caches", "kind:queue": "Queues", "contradicted": "⚠ sources contradict",
		"contents": "Contents", "sources": "Relevant source files", "related": "Related pages", "generated": "Generated explanation, with its sources: written by a model from the lines each footnote names and kept only where a check found what it quotes in them. An inference, never a record.",
		"stale": "Stale: lines it cites changed since in {sources}; run atlas summarize again.", "and": ", ", "notice": Notice,
		"staleMeaning": "A page says that its sources changed when lines it cites changed after its prose was written, and names their files. atlas status --changes counts the files that changed after the index was written, whether a page cites them or not.",
		"drawing": "The drawing of the system", "byDocument": "As the documents draw it.", "fromRecords": "Worked out from the records; the words on an arrow without a source say what it carries by what it reaches (an inference).",
		"steps": "Step by step", "features": "Features with a page", "procedures": "Procedures of operations", "environments": "Environments",
		"terms": "Terms", "entries": "Where it is reached", "flows": "Flows with a page", "stores": "Where data is kept", "external": "Systems outside", "decisions": "Design decisions",
		"system": "The system", "context": "Who uses it and what it connects to", "operations": "Operations, apart from the way of a request",
		"command:packages": "Packages that implement it (inferred)", "command:files": "Main files (inferred)", "command:tests": "Tests (inferred)", "command:decisions": "Decision records about it (inferred)", "command:none": "Not recorded.",
	},
	"ja": {
		"language": "ja", "inferred": "（推測）",
		"kind:" + KindOverview: "概要", "kind:" + KindArchitecture: "システム構成", "kind:" + KindFlows: "主な処理の流れ", "kind:" + KindFlow: "処理の流れ",
		"kind:" + KindFeatures: "機能", "kind:" + KindFeature: "機能", "kind:" + KindData: "データと外部連携", "kind:" + KindOperations: "環境と運用", "kind:" + KindGlossary: "用語集",
		"role:" + RoleUsers: "利用者", "role:" + RoleEdge: "入口", "role:" + RoleGateway: "ゲートウェイ", "role:" + RoleApps: "アプリ", "role:" + RoleMessaging: "メッセージング", "role:" + RoleData: "データ",
		"role:" + RoleExternal: "外部システム", "role:" + RoleOther: "その他", "role:" + RoleSupport: "支える部分",
		"carries:" + CarriesRequest: "リクエスト", "carries:" + CarriesMessage: "メッセージ", "carries:" + CarriesData: "データの読み書き", "carries:" + CarriesCache: "キャッシュ", "carries:" + CarriesFile: "ファイル", "carries:" + CarriesHTTPS: "HTTPS", "carries:" + CarriesWebhook: "Webhook", "operators": "運用者向けの機能", "layers": "層ごとの流れ",
		"kind:payment": "決済・カードの外部サービス", "kind:store": "アプリストア", "kind:notification": "プッシュ通知", "kind:analytics": "分析基盤", "kind:storage": "ストレージ",
		"kind:database": "データベース", "kind:cache": "キャッシュ", "kind:queue": "キュー", "contradicted": "⚠ 矛盾する記述あり",
		"contents": "目次", "sources": "関連ソース", "related": "関連ページ", "generated": "生成された説明・出典つき：各文の脚注の行をもとにモデルが書き、引用した行に書かれていることを検査で確かめた文だけを残しています。推測であって、記録ではありません。",
		"stale": "出典がその後変わっています（{sources}）。atlas summarize をもう一度実行してください。", "and": "、", "notice": NoticeJa,
		"staleMeaning": "「出典がその後変わっています」は、ページの文を書いたあとで、そのページが引用した行が変わったときにだけ出し、そのファイルを挙げます。atlas status --changes が数えるのは、インデックスを書いたあとで変わったファイルで、ページが引用しているかどうかは問いません。",
		"drawing": "システムの構成図", "byDocument": "文書が描いた構成図のとおりに描いています。", "fromRecords": "記録から組み立てた図です。出典の言葉がない矢印の言葉は、つながる先の種類から付けた推定です。",
		"steps": "手順", "features": "ページのある機能", "procedures": "運用の手順", "environments": "環境",
		"terms": "用語", "entries": "使う場所", "flows": "ページのある流れ", "stores": "データの置き場所", "external": "外部システム", "decisions": "設計の判断",
		"system": "システム", "context": "使う人とつながる外部システム", "operations": "運用（要求の流れの外）",
		"command:packages": "実装している package（推定）", "command:files": "主なファイル（推定）", "command:tests": "テスト（推定）", "command:decisions": "関係する決定記録（推定）", "command:none": "記録なし。",
	},
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{N}_.-]+`)

// fileOf is the file of a page: its number and its title, in a name every system accepts.
func fileOf(page Page, title string) string {
	name := strings.Trim(unsafeName.ReplaceAllString(title, "-"), "-")
	if len([]rune(name)) > 60 {
		name = string([]rune(name)[:60])
	}
	return strings.ReplaceAll(page.Number, ".", "-") + "-" + name + ".md"
}

// mermaidText is a label as Mermaid reads it inside quotes: nothing in it ends the label, starts
// a statement or a line, or is read as markup.
func mermaidText(text string) string {
	return strings.NewReplacer("#", "#35;", `"`, "#quot;", "|", "#124;", ";", "#59;", "`", "#96;", "%", "#37;",
		"[", "#91;", "]", "#93;", "{", "#123;", "}", "#125;", "<", "#lt;", ">", "#gt;",
		"\r", " ", "\n", " ", "\u2028", " ", "\u2029", " ").Replace(text)
}

// markdownText is text of a source or of a model as Markdown shows it: on one line, with no tag of
// HTML, link or image in it. What it quotes in backticks stays code.
func markdownText(text string) string {
	text = strings.NewReplacer("\r", " ", "\n", " ", "\u2028", " ", "\u2029", " ").Replace(text)
	// Markdown shows what is inside a span of code as it is, so only what is outside is escaped
	// (ADR 0096): `<file>` in backticks stays <file>. A span is found as CommonMark finds one: a
	// run of backticks closed by the next run of the same length. Outside a span every backslash
	// and every backtick is escaped, so a reader of the Markdown finds no other span than these.
	var out strings.Builder
	plain := 0
	for at := 0; at < len(text); {
		switch {
		case text[at] == '`':
			run := backtickRun(text, at)
			closing := -1
			for next := at + run; next < len(text); {
				if text[next] != '`' {
					next++
					continue
				}
				if length := backtickRun(text, next); length == run {
					closing = next
					break
				} else {
					next += length
				}
			}
			if closing < 0 {
				at += run
				continue
			}
			out.WriteString(markdownEscape(text[plain:at], plain == 0))
			out.WriteString(text[at : closing+run])
			at, plain = closing+run, closing+run
		default:
			at++
		}
	}
	out.WriteString(markdownEscape(text[min(plain, len(text)):], plain == 0))
	return out.String()
}

// backtickRun is how many backticks follow one another from at.
func backtickRun(text string, at int) int {
	length := 0
	for at+length < len(text) && text[at+length] == '`' {
		length++
	}
	return length
}

// markdownEscape is text outside a span of code escaped for Markdown, never for HTML: a backslash
// before what Markdown would read as markup, and nowhere else. `<` is escaped where it starts a
// tag, a comment or an autolink, `&` where it starts an entity, `>` where it starts a quote;
// `a -> b < 3 & c` stays as it is.
func markdownEscape(text string, first bool) string {
	var out strings.Builder
	for at := 0; at < len(text); at++ {
		switch c := text[at]; {
		case c == '\\' || c == '`' || c == '[' || c == ']':
			out.WriteByte('\\')
		case c == '<' && at+1 < len(text) && (isLetter(text[at+1]) || strings.IndexByte("/!?", text[at+1]) >= 0):
			out.WriteByte('\\')
		case c == '&' && entity.MatchString(text[at:]):
			out.WriteByte('\\')
		case c == '>' && first && strings.TrimSpace(text[:at]) == "":
			out.WriteByte('\\')
		}
		out.WriteByte(text[at])
	}
	return out.String()
}

var entity = regexp.MustCompile(`^&([A-Za-z][A-Za-z0-9]*|#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6});`)

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// codeText is text inside a code span: no backtick in it can end the span.
func codeText(text string) string {
	return strings.NewReplacer("`", "'", "\r", " ", "\n", " ").Replace(text)
}

// ArchitectureMermaid is the drawing of the containers as a Mermaid flowchart (ADR 0045): those
// who use the system above the frame of the system, the systems outside below it.
func ArchitectureMermaid(architecture Architecture, words map[string]string) string {
	lines := []string{"flowchart TB"}
	ids := map[string]string{}
	for i, box := range architecture.Boxes {
		ids[box.ID] = "b" + strconv.Itoa(i+1)
	}
	inside := false
	for n, layer := range architecture.Layers {
		apart := layer.Role == RoleUsers || layer.Role == RoleExternal
		if !apart && !inside {
			lines = append(lines, "  subgraph system[\""+mermaidText(words["system"])+"\"]")
			inside = true
		}
		if apart && inside {
			lines = append(lines, "  end")
			inside = false
		}
		title := layer.Title
		if title == "" {
			title = words["role:"+layer.Role]
		}
		lines = append(lines, "  subgraph l"+strconv.Itoa(n+1)+"[\""+mermaidText(title)+"\"]")
		for _, box := range architecture.Boxes {
			if box.Layer != layer.ID {
				continue
			}
			lines = append(lines, "    "+ids[box.ID]+"[\""+boxText(box, words)+"\"]")
		}
		lines = append(lines, "  end")
	}
	if inside {
		lines = append(lines, "  end")
	}
	lines = append(lines, arrowLines(architecture.Arrows, ids, words)...)
	return strings.Join(append(lines, conflictLines(architecture.Boxes, ids)...), "\n")
}

// conflictLines mark the boxes whose settings the sources contradict, as the explorer does: a
// class with the colour of a disagreement, after the words the box says it with.
func conflictLines(boxes []Box, ids map[string]string) []string {
	var marked []string
	for _, box := range boxes {
		if box.Contradicted {
			marked = append(marked, ids[box.ID])
		}
	}
	if len(marked) == 0 {
		return nil
	}
	return []string{"  classDef conflict stroke:#b42318,stroke-width:2px", "  class " + strings.Join(marked, ",") + " conflict"}
}

// ContextMermaid is the system in its context as a Mermaid flowchart (ADR 0045).
func ContextMermaid(context Architecture, words map[string]string) string {
	lines := []string{"flowchart TB"}
	ids := map[string]string{SystemID: SystemID}
	for i, box := range context.Boxes {
		ids[box.ID] = "b" + strconv.Itoa(i+1)
	}
	for _, role := range []string{RoleUsers, "", RoleExternal} {
		if role == "" {
			lines = append(lines, "  "+SystemID+"[[\""+mermaidText(words["system"])+"\"]]")
			continue
		}
		for _, box := range context.Boxes {
			if box.Layer == role {
				lines = append(lines, "  "+ids[box.ID]+"[\""+boxText(box, words)+"\"]")
			}
		}
	}
	lines = append(lines, arrowLines(context.Arrows, ids, words)...)
	return strings.Join(append(lines, conflictLines(context.Boxes, ids)...), "\n")
}

// boxText is what a box of a Mermaid drawing says: its name and what it says under it.
func boxText(box Box, words map[string]string) string {
	label := mermaidText(boxLabel(box, words))
	if detail := boxDetail(box, words); detail != "" {
		label += "<br/>" + mermaidText(detail)
	}
	if box.Contradicted {
		label += "<br/>" + mermaidText(words["contradicted"])
	}
	return label
}

// boxDetail is what a box says under its name: of a box named for the family of resources its
// component is of, the family in the words of the language (ADR 0096).
func boxDetail(box Box, words map[string]string) string {
	if words["language"] == "ja" && box.Detail != "" && box.Detail == box.Component {
		return terms.Family(box.Detail)
	}
	return box.Detail
}

// RelationsSaid are the words of the types of relationship of an arrow, in a language: those of
// internal/terms (ADR 0096, ADR 0125), else the type without its prefix.
func RelationsSaid(relations []string, language string) string {
	said := make([]string, len(relations))
	for i, relation := range relations {
		if language == "ja" {
			if word, known := terms.Japanese.Relationships[relation[strings.LastIndexByte(relation, ':')+1:]]; known {
				said[i] = word
				continue
			}
		}
		said[i] = terms.RelationshipInEnglish(relation)
	}
	return strings.Join(said, " / ")
}

// ArrowRelationsSaid are the words of the relationships of an arrow (ADR 0079): of a rule said on
// the line it lets through, what it lets through and the rule (`TCP 5432・aws_security_group.db
// が許可`); of a line of a rule, its word and what it lets through (`許可 TCP 5432`; ADR 0125).
func ArrowRelationsSaid(arrow Arrow, language string) string {
	through := components.LetThrough(arrow.Protocols, arrow.Ports)
	if arrow.Rule != "" {
		switch {
		case language == "ja" && through != "":
			return through + "・" + arrow.RuleName + " が許可"
		case language == "ja":
			return arrow.RuleName + " が許可"
		case through != "":
			return through + ", allowed by " + arrow.RuleName
		}
		return "allowed by " + arrow.RuleName
	}
	said := RelationsSaid(arrow.Relations, language)
	if through != "" && slices.ContainsFunc(arrow.Relations, LetsIn) {
		said += " " + through
	}
	return said
}

// arrowLines are the arrows of a Mermaid drawing, with their words.
func arrowLines(arrows []Arrow, ids map[string]string, words map[string]string) []string {
	var lines []string
	for _, arrow := range arrows {
		said := arrow.Label
		if said == "" && len(arrow.Relations) > 0 {
			said = ArrowRelationsSaid(arrow, words["language"])
			// A line of inferences says it is one, not only by its dash (ADR 0119).
			if arrow.Inferred {
				said += words["inferred"]
			}
		} else if said == "" && arrow.Carries != "" {
			said = words["carries:"+arrow.Carries]
		}
		link := " --> "
		switch {
		case arrow.Both:
			link = " <--> "
		case arrow.Inferred, arrow.Label == "" && len(arrow.Relations) == 0 && arrow.Carries != "":
			link = " -.-> "
		}
		if said != "" {
			link = strings.TrimSuffix(link, " ") + "|\"" + mermaidText(said) + "\"| "
		}
		lines = append(lines, "  "+ids[arrow.From]+link+ids[arrow.To])
	}
	return lines
}

// FlowMermaid is a flow as a Mermaid sequence diagram or flowchart of its steps.
func FlowMermaid(flow FlowDiagram) string {
	if flow.Kind == "sequence" {
		lines := []string{"sequenceDiagram"}
		for i, name := range flow.Participants {
			lines = append(lines, "  participant p"+strconv.Itoa(i+1)+" as "+mermaidText(name))
		}
		for _, step := range flow.Steps {
			lines = append(lines, "  p"+strconv.Itoa(step.From+1)+"->>p"+strconv.Itoa(step.To+1)+": "+mermaidText(step.Text))
		}
		return strings.Join(lines, "\n")
	}
	lines := []string{"flowchart TD"}
	for i, step := range flow.Steps {
		lines = append(lines, "  s"+strconv.Itoa(i+1)+"[\""+strconv.Itoa(i+1)+". "+mermaidText(step.Text)+"\"]")
		if i > 0 {
			lines = append(lines, "  s"+strconv.Itoa(i)+" --> s"+strconv.Itoa(i+1))
		}
	}
	return strings.Join(lines, "\n")
}

// Markdown is the wiki as files: README.md with the contents, then a file for each page.
func Markdown(plan Plan, graph *core.Graph, written Written, language string) []MarkdownFile {
	words := markdownWords[language]
	if words == nil {
		words = markdownWords["en"]
	}
	title := func(page Page) string {
		if page.Title != "" {
			return page.Title
		}
		return words["kind:"+page.Kind]
	}
	files := map[string]string{}
	for _, page := range plan.Pages {
		files[page.ID] = fileOf(page, title(page))
	}
	link := func(id string) string {
		page := plan.Page(id)
		if page == nil {
			return ""
		}
		return "[" + page.Number + " " + markdownText(title(*page)) + "](./" + files[id] + ")"
	}
	where := func(evidenceID string) string {
		resolved := graph.Evidence(evidenceID)
		if resolved == nil {
			return ""
		}
		locator := resolved.Record.Locator
		at := locator.Path
		if locator.Lines != nil {
			at += ":" + strconv.Itoa(locator.Lines.Start) + "-" + strconv.Itoa(locator.Lines.End)
		}
		return "`" + codeText(at) + "`"
	}
	name := func(id string) string {
		if entity := graph.Entity(id); entity != nil {
			return markdownText(entity.Name)
		}
		return markdownText(id)
	}
	contents := []string{"# " + words["contents"], "", "> " + words["notice"], ""}
	if len(written.Explanations) > 0 {
		contents = append(contents, words["staleMeaning"], "")
	}
	out := []MarkdownFile{}
	for _, page := range plan.Pages {
		indent := ""
		if page.Parent != "" {
			indent = "  "
		}
		if page.Audience == "operator" && (len(out) == 0 || out[len(out)-1].audience != "operator") {
			contents = append(contents, indent+"- "+words["operators"])
			indent += "  "
		} else if page.Audience == "operator" {
			indent += "  "
		}
		contents = append(contents, indent+"- "+link(page.ID))
		var notes []string
		lines := []string{"# " + page.Number + " " + markdownText(title(page)), ""}
		// The files a page rests on, each once with the lines of it.
		var paths []string
		ranges := map[string][]string{}
		for _, evidenceID := range page.Evidence {
			resolved := graph.Evidence(evidenceID)
			if resolved == nil {
				continue
			}
			locator := resolved.Record.Locator
			if _, known := ranges[locator.Path]; !known {
				paths = append(paths, locator.Path)
				ranges[locator.Path] = nil
			}
			if locator.Lines != nil {
				at := strconv.Itoa(locator.Lines.Start)
				if locator.Lines.End != locator.Lines.Start {
					at += "-" + strconv.Itoa(locator.Lines.End)
				}
				if !contains(ranges[locator.Path], at) {
					ranges[locator.Path] = append(ranges[locator.Path], at)
				}
			}
		}
		if len(paths) > 0 {
			lines = append(lines, "<details><summary>"+words["sources"]+"</summary>", "")
			for _, path := range paths {
				lines = append(lines, "- `"+codeText(path)+"` "+strings.Join(ranges[path], ", "))
			}
			lines = append(lines, "", "</details>", "")
		}
		// What a model wrote, under its headings, each sentence with a footnote of its lines.
		prose := func(explanation *agent.Explanation, under string) {
			heading, paragraph := "", 0
			var text []string
			flush := func() {
				if len(text) > 0 {
					lines = append(lines, strings.Join(text, ""), "")
					text = nil
				}
			}
			for _, sentence := range explanation.Sentences {
				if sentence.Heading != heading {
					flush()
					heading, paragraph = sentence.Heading, sentence.Paragraph
					lines = append(lines, under+" "+markdownText(heading), "")
				} else if sentence.Paragraph != paragraph {
					flush()
					paragraph = sentence.Paragraph
				}
				marks := ""
				for _, citation := range sentence.Citations {
					notes = append(notes, "`"+codeText(citation.Path)+":"+strconv.Itoa(citation.Start)+"-"+strconv.Itoa(citation.End)+"`"+map[bool]string{true: "", false: " — " + markdownText(citation.Quote)}[citation.Quote == ""])
					marks += "[^" + strconv.Itoa(len(notes)) + "]"
				}
				// What a model wrote is text: no tag of HTML or link in it is read as one.
				text = append(text, markdownText(sentence.Text)+marks+map[string]string{"ja": "", "en": " "}[language])
			}
			flush()
		}
		if explanation := written.Explanations[page.ID]; explanation != nil && len(explanation.Sentences) > 0 {
			lines = append(lines, "> "+words["generated"])
			if changed := written.Changed[page.ID]; written.Stale[page.ID] != "" && len(changed) > 0 {
				named := make([]string, len(changed))
				for i, path := range changed {
					named[i] = "`" + codeText(path) + "`"
				}
				lines = append(lines, ">", "> "+strings.Replace(words["stale"], "{sources}", strings.Join(named, words["and"]), 1))
			}
			lines = append(lines, "")
			prose(explanation, "##")
		}
		// Each layer, as a model wrote it from the drawing (ADR 0042).
		if layers := written.Explanations[LayersSubject]; page.Kind == KindArchitecture && layers != nil && len(layers.Sentences) > 0 {
			lines = append(lines, "## "+words["layers"], "")
			prose(layers, "###")
		}
		switch page.Kind {
		case KindOverview, KindArchitecture:
			switch {
			case page.Kind == KindOverview && len(plan.Context.Boxes) > 0:
				// The overview draws who uses the system and what it connects to (ADR 0045).
				lines = append(lines, "## "+words["context"], "", "```mermaid", ContextMermaid(plan.Context, words), "```", "")
			case len(plan.Architecture.Boxes) > 0:
				lines = append(lines, "## "+words["drawing"], "", "```mermaid", ArchitectureMermaid(plan.Architecture, words), "```", "")
				if plan.Architecture.Source == FromDocument {
					lines = append(lines, words["byDocument"], "")
				} else {
					lines = append(lines, words["fromRecords"], "")
				}
			}
			if page.Kind == KindArchitecture && len(plan.Operations.Boxes) > 0 {
				lines = append(lines, "## "+words["operations"], "")
				for _, layer := range plan.Operations.Layers {
					var names []string
					for _, box := range plan.Operations.Boxes {
						if box.Layer == layer.ID {
							names = append(names, markdownText(boxLabel(box, words)))
						}
					}
					title := layer.Title
					if title == "" {
						title = words["role:"+layer.Role]
					}
					lines = append(lines, "- **"+markdownText(title)+"**: "+strings.Join(names, ", "))
				}
				lines = append(lines, "")
			}
			if page.Kind == KindOverview {
				lines = append(lines, environmentsDrawingMarkdown(plan.Environments, words["language"])...)
				var features []string
				for _, other := range plan.Pages {
					if other.Kind == KindFeature {
						features = append(features, "- "+link(other.ID))
					}
				}
				if len(features) > 0 {
					lines = append(lines, "## "+words["features"], "")
					lines = append(append(lines, features...), "")
				}
			}
			if page.Kind == KindArchitecture {
				var decisions []string
				for _, id := range page.Records {
					if entity := graph.Entity(id); entity != nil && (entity.Type == "decision" || entity.Type == domaindocs.SectionDecisionType) {
						decisions = append(decisions, "- **"+markdownText(entity.Name)+"**: "+markdownText(entity.Description)+" "+where(firstOf(entity.EvidenceIDs)))
					}
				}
				if len(decisions) > 0 {
					lines = append(append(append(lines, "## "+words["decisions"], ""), decisions...), "")
				}
			}
		case KindFlows, KindFeatures:
			key := map[string]string{KindFlows: "flows", KindFeatures: "features"}[page.Kind]
			lines = append(lines, "## "+words[key], "")
			for _, child := range page.Children {
				lines = append(lines, "- "+link(child))
			}
			if page.Kind == KindFlows && len(plan.Procedures) > 0 {
				lines = append(lines, "", "## "+words["procedures"], "")
				for _, id := range plan.Procedures {
					lines = append(lines, "- "+name(id)+" "+where(firstOf(entityEvidence(graph, id))))
				}
			}
			lines = append(lines, "")
		case KindFlow:
			for _, flow := range plan.Flows {
				if flow.Page != page.ID {
					continue
				}
				lines = append(lines, "```mermaid", FlowMermaid(flow), "```", "", "## "+words["steps"], "")
				for i, step := range flow.Steps {
					said := markdownText(step.Text)
					if flow.Kind == "sequence" {
						said = markdownText(flow.Participants[step.From]) + " → " + markdownText(flow.Participants[step.To]) + ": " + said
					}
					lines = append(lines, strconv.Itoa(i+1)+". "+said+" "+where(step.EvidenceID))
				}
				lines = append(lines, "")
			}
		case KindFeature:
			var entries []string
			for _, id := range page.Records {
				if entity := graph.Entity(id); entity != nil && entity.Type == "features:entry" {
					entries = append(entries, "- "+markdownText(entity.Description)+": `"+codeText(entity.Name)+"` "+where(firstOf(entity.EvidenceIDs)))
				}
			}
			if len(entries) > 0 {
				lines = append(append(append(lines, "## "+words["entries"], ""), entries...), "")
			}
			// A command of the README: where it is implemented, tested and decided (ADR 0115).
			if page.Command != nil {
				for _, row := range []struct {
					key string
					ids []string
				}{{"packages", page.Command.Packages}, {"files", page.Command.Files}, {"tests", page.Command.Tests}, {"decisions", page.Command.Decisions}} {
					lines = append(lines, "## "+words["command:"+row.key], "")
					if len(row.ids) == 0 {
						lines = append(lines, words["command:none"])
					}
					for _, id := range row.ids {
						entity := graph.Entity(id)
						if entity == nil {
							continue
						}
						// A package and a file are named by their path; a decision record by its title, where it is.
						line := "- `" + codeText(entity.Name) + "`"
						if row.key == "decisions" {
							line += " " + where(firstOf(entity.EvidenceIDs))
						}
						lines = append(lines, line)
					}
					lines = append(lines, "")
				}
			}
		case KindData:
			for _, role := range []string{RoleData, RoleExternal} {
				var listed []string
				for _, box := range plan.Architecture.Boxes {
					if layer := plan.Architecture.LayerOf(box.Layer); layer != nil && layer.Role == role {
						listed = append(listed, "- "+markdownText(box.Label)+map[bool]string{true: "", false: " (" + markdownText(boxDetail(box, words)) + ")"}[box.Detail == ""]+" "+where(firstOf(box.Evidence)))
					}
				}
				if len(listed) > 0 {
					lines = append(append(append(lines, "## "+words[map[string]string{RoleData: "stores", RoleExternal: "external"}[role]], ""), listed...), "")
				}
			}
		case KindOperations:
			lines = append(lines, environmentsMarkdown(plan.Environments, words["language"], words["environments"])...)
			if len(plan.Procedures) > 0 {
				lines = append(lines, "## "+words["procedures"], "")
				for _, id := range plan.Procedures {
					lines = append(lines, "- "+name(id)+" "+where(firstOf(entityEvidence(graph, id))))
				}
				lines = append(lines, "")
			}
		case KindGlossary:
			lines = append(lines, "## "+words["terms"], "")
			for _, id := range page.Records {
				if entity := graph.Entity(id); entity != nil {
					lines = append(lines, "- **"+markdownText(entity.Name)+"**: "+markdownText(entity.Description)+" "+where(firstOf(entity.EvidenceIDs)))
				}
			}
			lines = append(lines, "")
		}
		if len(page.Related) > 0 {
			lines = append(lines, "## "+words["related"], "")
			for _, id := range page.Related {
				lines = append(lines, "- "+link(id))
			}
			lines = append(lines, "")
		}
		for i, note := range notes {
			lines = append(lines, "[^"+strconv.Itoa(i+1)+"]: "+note)
		}
		out = append(out, MarkdownFile{Name: files[page.ID], Text: strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n", audience: page.Audience})
	}
	return append([]MarkdownFile{{Name: "README.md", Text: strings.Join(contents, "\n") + "\n"}}, out...)
}

func contains(list []string, item string) bool {
	for _, known := range list {
		if known == item {
			return true
		}
	}
	return false
}

func firstOf(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

func entityEvidence(graph *core.Graph, id string) []string {
	if entity := graph.Entity(id); entity != nil {
		return entity.EvidenceIDs
	}
	return nil
}

// boxLabel is the name of a box: its label, or, for one of several of one kind, the kind (ADR 0042),
// with how many it stands for.
func boxLabel(box Box, words map[string]string) string {
	label := box.Label
	if strings.HasPrefix(box.Kind, "layer:") {
		label = words["role:"+strings.TrimPrefix(box.Kind, "layer:")]
	} else if box.Kind != "" && words["kind:"+box.Kind] != "" {
		label = words["kind:"+box.Kind]
	}
	if box.Members > 1 {
		label += " (" + strconv.Itoa(box.Members) + ")"
	}
	return label
}
