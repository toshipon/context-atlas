package agent

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// FakeExplainerID is the ID of the fake that writes explanations.
const FakeExplainerID = "fake:explainer"

var (
	fakeIdentifier = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_.-]*[_.][A-Za-z0-9_.-]*[A-Za-z0-9]`)
	fakeWord       = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]{3,}`)
	fakeRun        = regexp.MustCompile(`[\p{Han}\p{Katakana}]{2,6}`)
)

// NewFakeExplainer is a provider that calls no model and writes explanations deterministically
// from the excerpts it is shown: for each excerpt a sentence that quotes a term of its lines and
// cites them, and two sentences that the check must drop, one citing an excerpt it was not
// shown and one quoting a term its lines do not hold. It is how explanations are run and
// measured without a model, and what `atlas summarize --provider fake` uses.
func NewFakeExplainer() *Fake {
	return &Fake{ID: FakeExplainerID, Answer: fakeExplanation}
}

func fakeExplanation(request Request) (string, error) {
	start := strings.Index(request.Prompt, query.DataOpen+"\n")
	end := strings.LastIndex(request.Prompt, "\n"+query.DataClose)
	if start < 0 || end < start {
		return `{"sentences":[]}`, nil
	}
	parsed, err := jsonx.Parse(request.Prompt[start+len(query.DataOpen)+1 : end])
	if err != nil {
		return `{"sentences":[]}`, nil
	}
	japanese := strings.Contains(request.Prompt, "Write in Japanese.")
	excerpts, _ := parsed.(jsonx.Object).Get("excerpts")
	if task, _ := parsed.(jsonx.Object).Get("task"); IsWiki(text(task.(jsonx.Object), "kind")) {
		if text(task.(jsonx.Object), "subject") == "layers" {
			facts, _ := parsed.(jsonx.Object).Get("facts")
			return fakeLayers(excerpts.([]any), facts.(jsonx.Object), japanese), nil
		}
		return fakeWikiPage(excerpts.([]any), japanese), nil
	}
	sentences := []any{}
	for _, item := range excerpts.([]any) {
		excerpt := item.(jsonx.Object)
		lines, _ := excerpt.Get("lines")
		for _, entry := range lines.([]any) {
			line := entry.(jsonx.Object)
			term := termOf(text(line, "text"))
			if term == "" {
				continue
			}
			said := "`" + term + "` is set out in these lines."
			if japanese {
				said = "`" + term + "` についてここに記述がある。"
			}
			n := whole(line, "n")
			sentences = append(sentences, jsonx.Object{
				{Key: "text", Value: said},
				{Key: "citations", Value: []any{jsonx.Object{{Key: "excerpt", Value: text(excerpt, "id")}, {Key: "start", Value: n}, {Key: "end", Value: n}, {Key: "quote", Value: term}}}},
			})
			break
		}
		if len(sentences) >= maxSentences-2 {
			break
		}
	}
	if len(sentences) > 0 {
		cited, _ := sentences[0].(jsonx.Object).Get("citations")
		sentences = append(sentences,
			jsonx.Object{{Key: "text", Value: "`made-up-term` is nowhere in the lines."}, {Key: "citations", Value: cited}},
			jsonx.Object{{Key: "text", Value: "`anything` cites an excerpt that was not shown."}, {Key: "citations", Value: []any{jsonx.Object{{Key: "excerpt", Value: "e999"}, {Key: "start", Value: 1}, {Key: "end", Value: 1}}}}},
		)
	}
	// Asked for the summary of the project, the first sentence names the service as a line of
	// the excerpts says it, without what that line says of upkeep (ADR 0035).
	if task, _ := parsed.(jsonx.Object).Get("task"); text(task.(jsonx.Object), "kind") == ExplainProject {
		if named := namingTheService(parsed.(jsonx.Object), excerpts.([]any)); named != nil {
			sentences = append([]any{named}, sentences...)
			if len(sentences) > maxSentences {
				// Room for it: the last sentence before the two made up to be dropped goes.
				sentences = append(sentences[:maxSentences-3], sentences[maxSentences-2:]...)
			}
		}
	}
	answer := jsonx.Object{{Key: "sentences", Value: sentences}}
	// Asked what the documents of a feature are (ADR 0031, 0032): by the first of a few words
	// its lines hold, a feature otherwise. A fake's word, not a judgment.
	if strings.Contains(request.Prompt, judgeTask) {
		// What the overview of its documents says, when it has one.
		var overview []string
		for _, item := range excerpts.([]any) {
			lines, _ := item.(jsonx.Object).Get("lines")
			inside := false
			for _, entry := range lines.([]any) {
				line := text(entry.(jsonx.Object), "text")
				if strings.HasPrefix(line, "#") {
					inside = strings.Contains(line, "概要") || strings.Contains(strings.ToLower(line), "overview")
					continue
				}
				if inside {
					overview = append(overview, line)
				}
			}
		}
		said := strings.Join(overview, "\n")
		kind := "feature"
		for _, word := range fakeKinds {
			if word.pattern.MatchString(said) {
				kind = word.kind
				break
			}
		}
		judged := jsonx.Object{{Key: "kind", Value: kind}}
		// A mechanism works for the feature of the list its overview names first, cited (ADR 0033).
		if kind == "mechanism" {
			facts, _ := parsed.(jsonx.Object).Get("facts")
			features, _ := facts.(jsonx.Object).Get("features")
			list, _ := features.([]any)
			best, at := "", -1
			for _, item := range list {
				name, _ := item.(string)
				if found := strings.Index(said, name); name != "" && found >= 0 && (at < 0 || found < at) {
					best, at = name, found
				}
			}
			if cited := citing(excerpts.([]any), best); best != "" && cited != nil {
				judged = append(judged, jsonx.Member{Key: "partOf", Value: best})
				listed, _ := answer.Get("sentences")
				answer = jsonx.Object{{Key: "sentences", Value: append([]any{jsonx.Object{
					{Key: "text", Value: "`" + best + "` のための仕組みである。"},
					{Key: "citations", Value: []any{cited}},
				}}, listed.([]any)...)}}
			}
		}
		answer = append(judged, answer...)
	}
	return jsonx.Stringify(answer, 0), nil
}

// namingTheService is a sentence that names the service, from the first line of the excerpts that
// holds the name of a project and a word of what a service is, or nil.
func namingTheService(data jsonx.Object, excerpts []any) jsonx.Object {
	facts, _ := data.Get("facts")
	projects, _ := facts.(jsonx.Object).Get("projects")
	listed, _ := projects.([]any)
	// A project's name, and its first word: a README titled `ミライ資産ノート ドキュメント` is of
	// the service `ミライ資産ノート`.
	var names []any
	for _, value := range listed {
		name, _ := value.(string)
		names = append(names, name, strings.Fields(name + " ")[0])
	}
	for _, item := range excerpts {
		excerpt := item.(jsonx.Object)
		lines, _ := excerpt.Get("lines")
		for _, entry := range lines.([]any) {
			line := entry.(jsonx.Object)
			said := withoutUpkeepClauses(text(line, "text"))
			for _, value := range names {
				name, _ := value.(string)
				if name == "" || strings.HasPrefix(said, "#") || !strings.Contains(said, name) || !serviceText.MatchString(said) {
					continue
				}
				n := whole(line, "n")
				return jsonx.Object{
					{Key: "text", Value: strings.Replace(said, name, "`"+name+"`", 1)},
					{Key: "citations", Value: []any{jsonx.Object{{Key: "excerpt", Value: text(excerpt, "id")}, {Key: "start", Value: n}, {Key: "end", Value: n}, {Key: "quote", Value: name}}}},
				}
			}
		}
	}
	return nil
}

// citing is a citation of the first line of an excerpt that names something, or nil.
func citing(excerpts []any, name string) jsonx.Object {
	for _, item := range excerpts {
		excerpt := item.(jsonx.Object)
		lines, _ := excerpt.Get("lines")
		for _, entry := range lines.([]any) {
			line := entry.(jsonx.Object)
			if name != "" && strings.Contains(text(line, "text"), name) {
				n := whole(line, "n")
				return jsonx.Object{{Key: "excerpt", Value: text(excerpt, "id")}, {Key: "start", Value: n}, {Key: "end", Value: n}, {Key: "quote", Value: name}}
			}
		}
	}
	return nil
}

var fakeKinds = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"mechanism", regexp.MustCompile(`計算する|突き合わせ|バッチ|取り込む|仕組み|(?i)calculates|reconcil`)},
	{"procedure", regexp.MustCompile(`審査|配備|手順|(?i)deploy`)},
	// A restriction the service imposes on its users is a rule (ADR 0034).
	{"rule", regexp.MustCompile(`決まり|受け付けない|できないようにする|(?i)\bpolicy\b`)},
	{"operator", regexp.MustCompile(`運用担当者|(?i)\boperators?\b`)},
	{"technical", regexp.MustCompile(`ライブラリ|作り方|使い分け|名前の付け方|(?i)library`)},
}

// termOf is a term of a line a sentence can quote: an identifier, a word, or a run of kanji or
// katakana.
func termOf(line string) string {
	for _, pattern := range []*regexp.Regexp{fakeIdentifier, fakeWord, fakeRun} {
		if found := pattern.FindString(line); found != "" {
			return found
		}
	}
	return ""
}

var (
	fakeListMark    = regexp.MustCompile(`^\s*(?:[-*+]|\d{1,3}[.)])\s+`)
	fakeEmphasis    = regexp.MustCompile(`\*\*|__`)
	fakeDiagramLine = regexp.MustCompile(`^(?:flowchart|graph|sequenceDiagram|subgraph|end$|participant|actor|classDef|class |style )`)
	fakeNumbering   = regexp.MustCompile(`^[0-9０-９]+(?:\.[0-9０-９]+)*\.?\s*`)
)

// fakeWikiPage is a page of the wiki the fake writes (ADR 0039): a section for each of the
// first excerpts, headed by what the excerpt is of, whose paragraph is the first lines of prose
// the excerpt holds, each a sentence that quotes itself. Then three sentences the check must drop:
// one quoting a term its lines do not hold, one citing an excerpt it was not shown, and one that
// says what a document is.
func fakeWikiPage(excerpts []any, japanese bool) string {
	var sections []any
	var first jsonx.Object
	for _, item := range excerpts {
		if len(sections) >= maxWikiSections-1 {
			break
		}
		excerpt := item.(jsonx.Object)
		// A diagram is drawn on the page, not written: its lines are not prose.
		if strings.HasSuffix(strings.ToLower(text(excerpt, "path")), ".mmd") {
			continue
		}
		label := text(excerpt, "of")
		if at := strings.LastIndex(label, " › "); at >= 0 {
			label = label[at+len(" › "):]
		}
		label = strings.TrimSpace(fakeNumbering.ReplaceAllString(label, ""))
		if label == "" {
			label = text(excerpt, "path")
		}
		lines, _ := excerpt.Get("lines")
		var sentences []any
		for _, entry := range lines.([]any) {
			line := entry.(jsonx.Object)
			raw := text(line, "text")
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "```") ||
				strings.HasPrefix(trimmed, "%%") || fakeDiagramLine.MatchString(trimmed) || strings.Contains(trimmed, "->") || strings.Contains(trimmed, "<") || len([]rune(trimmed)) < 8 ||
				// A quote is kept with its spaces folded, and the lines are not: a line aligned
				// with runs of spaces is not quoted.
				strings.Contains(trimmed, "  ") || strings.Contains(trimmed, "\t") {
				continue
			}
			said := strings.TrimSpace(fakeEmphasis.ReplaceAllString(fakeListMark.ReplaceAllString(trimmed, ""), ""))
			if strings.Count(said, "`")%2 == 1 || !strings.Contains(normal(raw), normal(said)) {
				continue
			}
			n := whole(line, "n")
			citation := jsonx.Object{{Key: "excerpt", Value: text(excerpt, "id")}, {Key: "start", Value: n}, {Key: "end", Value: n}, {Key: "quote", Value: string([]rune(said)[:min(len([]rune(said)), 60)])}}
			if !strings.HasSuffix(said, "。") && !strings.HasSuffix(said, ".") {
				said += map[bool]string{true: "。", false: "."}[japanese]
			}
			sentences = append(sentences, jsonx.Object{{Key: "text", Value: said}, {Key: "citations", Value: []any{citation}}})
			if first == nil {
				first = citation
			}
			if len(sentences) == 3 {
				break
			}
		}
		if len(sentences) == 0 {
			continue
		}
		sections = append(sections, jsonx.Object{{Key: "heading", Value: label}, {Key: "paragraphs", Value: []any{jsonx.Object{{Key: "sentences", Value: sentences}}}}})
	}
	if first != nil {
		about := "This document defines `" + text(first, "quote") + "`."
		if japanese {
			about = "この文書は「" + text(first, "quote") + "」を定めている。"
		}
		sections = append(sections, jsonx.Object{{Key: "heading", Value: map[bool]string{true: "補足", false: "Notes"}[japanese]}, {Key: "paragraphs", Value: []any{jsonx.Object{{Key: "sentences", Value: []any{
			jsonx.Object{{Key: "text", Value: "`made-up-term` is nowhere in the lines."}, {Key: "citations", Value: []any{first}}},
			jsonx.Object{{Key: "text", Value: "`anything` cites an excerpt that was not shown."}, {Key: "citations", Value: []any{jsonx.Object{{Key: "excerpt", Value: "e999"}, {Key: "start", Value: 1}, {Key: "end", Value: 1}}}}},
			jsonx.Object{{Key: "text", Value: about}, {Key: "citations", Value: []any{first}}},
		}}}}}})
	}
	if sections == nil {
		sections = []any{}
	}
	return jsonx.Stringify(jsonx.Object{{Key: "sections", Value: sections}}, 0)
}

// The names of the layers as the fake heads them.
var fakeLayerNames = map[string][2]string{
	"users": {"Users", "利用者"}, "edge": {"Edge", "入口"}, "gateway": {"Gateway", "ゲートウェイ"}, "apps": {"Apps", "アプリ"},
	"messaging": {"Messaging", "メッセージング"}, "data": {"Data", "データ"}, "external": {"Outside systems", "外部システム"},
	"support": {"Supporting", "支える部分"}, "other": {"Other", "その他"},
}

// fakeLayers is what the fake writes of each layer of the drawing (ADR 0042): for each layer of
// the facts, headed by the layer, up to three lines of prose of the excerpts that name a part of
// it, each a sentence that quotes itself.
func fakeLayers(excerpts []any, facts jsonx.Object, japanese bool) string {
	layers, _ := facts.Get("layers")
	list, _ := layers.([]any)
	used := map[string]bool{}
	var sections []any
	for _, item := range list {
		layer := item.(jsonx.Object)
		heading := fakeLayerNames[text(layer, "role")][map[bool]int{true: 1, false: 0}[japanese]]
		if heading == "" {
			heading = text(layer, "layer")
		}
		parts, _ := layer.Get("parts")
		var names []string
		for _, part := range parts.([]any) {
			name, _ := part.(string)
			candidates := []string{name}
			if at := strings.Index(name, " ("); at >= 0 {
				// A part of several of one kind is named by its kind and how many, which no document
				// writes; one named by its group, by what it stands for too.
				candidates = nil
				if inside := strings.TrimSuffix(name[at+2:], ")"); strings.Trim(inside, "0123456789") != "" {
					candidates = append([]string{name[:at]}, strings.Split(inside, ", ")...)
				}
			}
			for _, candidate := range candidates {
				if candidate = strings.TrimSpace(candidate); len([]rune(candidate)) >= 3 && candidate != "…" {
					names = append(names, normal(candidate))
				}
			}
		}
		var sentences []any
		for _, entry := range excerpts {
			excerpt := entry.(jsonx.Object)
			if strings.HasSuffix(strings.ToLower(text(excerpt, "path")), ".mmd") {
				continue
			}
			lines, _ := excerpt.Get("lines")
			for _, raw := range lines.([]any) {
				line := raw.(jsonx.Object)
				said := strings.TrimSpace(fakeEmphasis.ReplaceAllString(fakeListMark.ReplaceAllString(strings.TrimSpace(text(line, "text")), ""), ""))
				key := text(excerpt, "id") + ":" + strconv.Itoa(whole(line, "n"))
				if used[key] || len([]rune(said)) < 8 || strings.HasPrefix(said, "#") || strings.HasPrefix(said, "|") || strings.Contains(said, "  ") ||
					strings.Count(said, "`")%2 == 1 || !strings.Contains(normal(text(line, "text")), normal(said)) {
					continue
				}
				named := false
				for _, name := range names {
					named = named || strings.Contains(normal(said), name)
				}
				if !named || len(sentences) >= 3 {
					continue
				}
				used[key] = true
				n := whole(line, "n")
				citation := jsonx.Object{{Key: "excerpt", Value: text(excerpt, "id")}, {Key: "start", Value: n}, {Key: "end", Value: n}, {Key: "quote", Value: string([]rune(said)[:min(len([]rune(said)), 60)])}}
				sentences = append(sentences, jsonx.Object{{Key: "text", Value: said}, {Key: "citations", Value: []any{citation}}})
			}
		}
		if len(sentences) > 0 && len(sections) < maxWikiSections {
			sections = append(sections, jsonx.Object{{Key: "heading", Value: heading}, {Key: "paragraphs", Value: []any{jsonx.Object{{Key: "sentences", Value: sentences}}}}})
		}
	}
	if sections == nil {
		sections = []any{}
	}
	return jsonx.Stringify(jsonx.Object{{Key: "sections", Value: sections}}, 0)
}
