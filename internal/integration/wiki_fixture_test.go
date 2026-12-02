package integration

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/jsonx"
	wikiplan "github.com/toshipon/context-atlas/internal/wiki"
)

// The wiki of the big-picture fixture (ADR 0039), against what ground-truth/wiki.json says by
// hand: the drawing of how the system is built as the documents draw it, and as the records
// alone give it when that drawing is not there; and the pages a wiki plans. The numbers are
// explained in docs/measurements/wiki.md.

// The flowchart of the whole system the documents draw, as a path of the fixture.
const drawingOfTheSystem = "mirai-docs/03_設計/図/システム構成図.mmd"

type wikiTruth struct {
	Architecture map[string]struct {
		Boxes  []struct{ Label, Layer string }
		Arrows []struct{ From, To, Label string }
	}
	Pages struct {
		Kinds, Flows, Features []string
		Sequence               string
		FlowTitles             map[string]string
	}
}

// wikiDocumentOf indexes the fixture, without the files given, and returns the data document of
// its explorer.
func wikiDocumentOf(t *testing.T, without ...string) (jsonx.Object, string) {
	t.Helper()
	return wikiDocumentWith(t, nil, without...)
}

// wikiDocumentWith is wikiDocumentOf with a step run before the explorer is written.
func wikiDocumentWith(t *testing.T, step []string, without ...string) (jsonx.Object, string) {
	t.Helper()
	directory := copyFixture(t, bigPictureFixture, bigPictureConfig)
	for _, file := range without {
		if err := os.Remove(filepath.Join(directory, filepath.FromSlash(file))); err != nil {
			t.Fatal(err)
		}
	}
	steps := [][]string{{"index"}}
	if step != nil {
		steps = append(steps, step)
	}
	for _, argv := range append(steps, []string{"export", "--out", "explorer.html"}) {
		cli.Main(argv, cli.IO{Cwd: directory, Stdout: func(string) {}, Stderr: func(string) {}, Now: func() string { return now },
			Catalog: cli.BuiltInDomains, Build: func() string { return "the-build-under-test" }, Getenv: configHome(t)})
	}
	page := readText(t, filepath.Join(directory, "explorer.html"))
	const open = `<script type="application/json" id="atlas-data">`
	start := strings.Index(page, open)
	end := strings.Index(page[start:], "</script>")
	document, err := jsonx.Parse(page[start+len(open) : start+end])
	if err != nil {
		t.Fatal(err)
	}
	return document.(jsonx.Object), directory
}

func readWikiTruth(t *testing.T) wikiTruth {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, bigPictureFixture, "ground-truth", "wiki.json")))
	if err != nil {
		t.Fatal(err)
	}
	truth := wikiTruth{Architecture: map[string]struct {
		Boxes  []struct{ Label, Layer string }
		Arrows []struct{ From, To, Label string }
	}{}}
	text := func(o any, key string) string {
		value, _ := o.(jsonx.Object).Get(key)
		s, _ := value.(string)
		return s
	}
	for _, form := range member(parsed.(jsonx.Object), "architecture").(jsonx.Object) {
		var entry struct {
			Boxes  []struct{ Label, Layer string }
			Arrows []struct{ From, To, Label string }
		}
		for _, box := range member(form.Value.(jsonx.Object), "boxes").([]any) {
			entry.Boxes = append(entry.Boxes, struct{ Label, Layer string }{text(box, "label"), text(box, "layer")})
		}
		for _, arrow := range member(form.Value.(jsonx.Object), "arrows").([]any) {
			entry.Arrows = append(entry.Arrows, struct{ From, To, Label string }{text(arrow, "from"), text(arrow, "to"), text(arrow, "label")})
		}
		truth.Architecture[form.Key] = entry
	}
	pages := member(parsed.(jsonx.Object), "pages").(jsonx.Object)
	list := func(key string) []string {
		var out []string
		for _, item := range member(pages, key).([]any) {
			out = append(out, item.(string))
		}
		return out
	}
	truth.Pages.Kinds, truth.Pages.Flows, truth.Pages.Features = list("kinds"), list("flows"), list("features")
	truth.Pages.Sequence = member(pages, "sequence").(string)
	truth.Pages.FlowTitles = map[string]string{}
	for _, entry := range member(pages, "flowTitles").(jsonx.Object) {
		truth.Pages.FlowTitles[entry.Key] = entry.Value.(string)
	}
	return truth
}

// drawingMeasured is how a drawing compares with the truth.
type drawingMeasured struct {
	Source string
	// Boxes of the truth drawn in their layer, of how many; boxes drawn that the truth does not
	// hold.
	Boxes, BoxesOf int
	ExtraBoxes     string
	// Arrows of the truth drawn (with their words, when the truth gives them), of how many;
	// arrows drawn that the truth does not hold.
	Arrows, ArrowsOf int
	ExtraArrows      string
	// Boxes on the way of a request and outside, the parts of operations aside (what supports the
	// rest and the layers of no role; ADR 0045), and whether every box and arrow cites evidence.
	MainBoxes int
	Cited     bool
	// Whether the layers are drawn in the order of their roles, the way of a request first, and
	// whether what a box of several says under its label names parts of the drawing, never a group
	// they are drawn in (ADR 0045); the names that are not parts.
	InOrder  bool
	NotParts string
}

// The order of the roles of the layers (ADR 0045).
var roleOrder = []string{"users", "edge", "gateway", "apps", "messaging", "data", "external", "other", "support"}

func measureDrawing(t *testing.T, document jsonx.Object, key string, truth struct {
	Boxes  []struct{ Label, Layer string }
	Arrows []struct{ From, To, Label string }
}) drawingMeasured {
	t.Helper()
	wiki := member(document, "wiki").(jsonx.Object)
	architecture := member(wiki, key).(jsonx.Object)
	text := func(o any, key string) string {
		value, _ := o.(jsonx.Object).Get(key)
		s, _ := value.(string)
		return s
	}
	// The drawing a reader is shown is its containers and, apart, the parts of operations (ADR 0045).
	layersOf, boxesOf := member(architecture, "layers").([]any), member(architecture, "boxes").([]any)
	if operations, found := wiki.Get("operations"); found && key == "architecture" {
		layersOf = append(append([]any{}, layersOf...), member(operations.(jsonx.Object), "layers").([]any)...)
		boxesOf = append(append([]any{}, boxesOf...), member(operations.(jsonx.Object), "boxes").([]any)...)
	}
	roles := map[string]string{}
	measured := drawingMeasured{Source: text(architecture, "source"), BoxesOf: len(truth.Boxes), ArrowsOf: len(truth.Arrows), Cited: true, InOrder: true}
	last := 0
	for _, layer := range layersOf {
		roles[text(layer, "id")] = text(layer, "role")
		rank := slices.Index(roleOrder, text(layer, "role"))
		measured.InOrder = measured.InOrder && rank >= last
		last = rank
	}
	parts := map[string]bool{}
	if detail, found := wiki.Get("architectureDetail"); found && detail != nil {
		for _, box := range member(detail.(jsonx.Object), "boxes").([]any) {
			parts[text(box, "label")] = true
		}
	} else {
		for _, box := range boxesOf {
			parts[text(box, "label")] = true
		}
	}
	var notParts []string
	labels := map[string]string{"system": "system"}
	drawn := map[string]bool{}
	for _, box := range boxesOf {
		// A box that stands for several of one kind is named by its kind (ADR 0042).
		name := text(box, "label")
		if kind := text(box, "kind"); kind != "" {
			name = "kind:" + kind
		}
		labels[text(box, "id")] = name
		drawn[name+"@"+roles[text(box, "layer")]] = true
		if role := roles[text(box, "layer")]; role != "support" && role != "other" {
			measured.MainBoxes++
		}
		if members, _ := box.(jsonx.Object).Get("members"); members != nil {
			for _, name := range strings.Split(text(box, "detail"), ", ") {
				if name != "…" && !parts[name] {
					notParts = append(notParts, name)
				}
			}
		}
		measured.Cited = measured.Cited && len(member(box.(jsonx.Object), "evidence").([]any)) > 0
	}
	var extra []string
	held := map[string]bool{}
	for _, box := range truth.Boxes {
		held[box.Label+"@"+box.Layer] = true
		if drawn[box.Label+"@"+box.Layer] {
			measured.Boxes++
		}
	}
	for key := range drawn {
		if !held[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	measured.ExtraBoxes = strings.Join(extra, " ")
	measured.NotParts = strings.Join(notParts, " | ")
	arrows := map[string]bool{}
	for _, arrow := range member(architecture, "arrows").([]any) {
		from, to := labels[text(arrow, "from")], labels[text(arrow, "to")]
		arrows[from+">"+to] = true
		arrows[from+">"+to+":"+text(arrow, "label")] = true
		measured.Cited = measured.Cited && len(member(arrow.(jsonx.Object), "evidence").([]any)) > 0
	}
	expected := map[string]bool{}
	for _, arrow := range truth.Arrows {
		key := arrow.From + ">" + arrow.To
		expected[key] = true
		if arrow.Label != "" {
			key += ":" + arrow.Label
		}
		if arrows[key] {
			measured.Arrows++
		}
	}
	extra = nil
	for key := range arrows {
		if !strings.Contains(key, ":") && !expected[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	measured.ExtraArrows = strings.Join(extra, " ")
	return measured
}

func TestTheDrawingOfTheSystemIsTheOneTheDocumentsDraw(t *testing.T) {
	truth := readWikiTruth(t)
	document, _ := wikiDocumentOf(t)
	// The drawing as the document draws it is kept whole, to be opened.
	got := measureDrawing(t, document, "architectureDetail", truth.Architecture["document"])
	want := drawingMeasured{Source: "document", Boxes: 50, BoxesOf: 50, Arrows: 44, ArrowsOf: 44, MainBoxes: 36, Cited: true, InOrder: true}
	if got != want {
		t.Errorf("the drawing of the documents:\n got %+v\nwant %+v", got, want)
	}
	// What a reader is shown: 15 boxes at most outside the supporting parts, the boxes of one kind
	// as one, one arrow for each pair (ADR 0040).
	// Every arrow a reader is shown says what goes along it (ADR 0041).
	silent := 0
	for _, arrow := range member(member(member(document, "wiki").(jsonx.Object), "architecture").(jsonx.Object), "arrows").([]any) {
		if label, _ := arrow.(jsonx.Object).Get("label"); label == nil {
			if carries, _ := arrow.(jsonx.Object).Get("carries"); carries == nil {
				silent++
			}
		}
	}
	if silent != 0 {
		t.Errorf("arrows shown without words: %d", silent)
	}
	got = measureDrawing(t, document, "architecture", truth.Architecture["grouped"])
	want = drawingMeasured{Source: "document", Boxes: 31, BoxesOf: 31, Arrows: 25, ArrowsOf: 25, MainBoxes: 17, Cited: true, InOrder: true}
	if got != want {
		t.Errorf("the drawing a reader is shown:\n got %+v\nwant %+v", got, want)
	}
	// The containers draw no part of operations: those are apart (ADR 0045).
	for _, layer := range member(member(member(document, "wiki").(jsonx.Object), "architecture").(jsonx.Object), "layers").([]any) {
		if role, _ := layer.(jsonx.Object).Get("role"); role == "support" || role == "other" {
			t.Errorf("a layer of operations among the containers: %v", role)
		}
	}
	// The context: who uses the system and the systems outside, one by one, a line for each.
	got = measureDrawing(t, document, "context", truth.Architecture["context"])
	want = drawingMeasured{Source: "document", Boxes: 12, BoxesOf: 12, Arrows: 12, ArrowsOf: 12, MainBoxes: 12, Cited: true, InOrder: true}
	if got != want {
		t.Errorf("the context:\n got %+v\nwant %+v", got, want)
	}
}

func TestWithoutADrawingTheSystemIsDrawnFromTheRecords(t *testing.T) {
	truth := readWikiTruth(t)
	document, _ := wikiDocumentOf(t, drawingOfTheSystem)
	got := measureDrawing(t, document, "architecture", truth.Architecture["records"])
	want := drawingMeasured{Source: "records", Boxes: 19, BoxesOf: 19, Arrows: 17, ArrowsOf: 17, MainBoxes: 15, Cited: true, InOrder: true}
	if got != want {
		t.Errorf("the drawing of the records:\n got %+v\nwant %+v", got, want)
	}
}

func TestThePagesOfTheWiki(t *testing.T) {
	truth := readWikiTruth(t)
	// The features are those the map shows: what a model judged them is part of it (ADR 0040).
	document, _ := wikiDocumentWith(t, []string{"summarize", "--provider", "fake", "--lang", "ja"})
	plan := member(document, "wiki").(jsonx.Object)
	index := member(document, "index").(jsonx.Object)
	text := func(o any, key string) string {
		value, _ := o.(jsonx.Object).Get(key)
		s, _ := value.(string)
		return s
	}
	evidence := map[string]string{}
	for _, item := range member(index, "evidence").([]any) {
		evidence[text(item, "id")] = text(member(item.(jsonx.Object), "locator"), "path")
	}
	flowName, name := map[string]string{}, map[string]string{}
	for _, entity := range member(index, "entities").([]any) {
		name[text(entity, "id")] = text(entity, "name")
		if text(entity, "type") == "guide:flow" {
			flowName[text(entity, "id")] = text(entity, "name")
			ids := member(entity.(jsonx.Object), "evidenceIds").([]any)
			flowName[text(entity, "id")] = evidence[ids[0].(string)] + " › " + text(entity, "name")
		}
	}
	var kinds, flows, features []string
	for _, page := range member(plan, "pages").([]any) {
		switch text(page, "kind") {
		case "flow":
			flows = append(flows, flowName[text(page, "subject")])
			if want := truth.Pages.FlowTitles[flowName[text(page, "subject")]]; text(page, "title") != want {
				t.Errorf("the title of %s: %q, want %q", flowName[text(page, "subject")], text(page, "title"), want)
			}
		case "feature":
			// By the name of the feature in the map; the page reads it with の for an underscore.
			features = append(features, name[text(page, "subject")])
		default:
			kinds = append(kinds, text(page, "kind"))
		}
	}
	if strings.Join(kinds, " ") != strings.Join(truth.Pages.Kinds, " ") {
		t.Errorf("kinds of page: %v, want %v", kinds, truth.Pages.Kinds)
	}
	count := func(got, want []string) (int, []string) {
		held := map[string]bool{}
		for _, item := range want {
			held[item] = true
		}
		n := 0
		var extra []string
		for _, item := range got {
			if held[item] {
				n++
			} else {
				extra = append(extra, item)
			}
		}
		return n, extra
	}
	if n, extra := count(flows, truth.Pages.Flows); n != 8 || len(extra) != 0 {
		t.Errorf("flows with a page: %d of %d, and %v", n, len(truth.Pages.Flows), extra)
	}
	// The rules take 損益計算 for a feature and leave 口座開設フロー undecided (ADR 0032); the fake
	// judges the first a mechanism and the second a feature, and the map shows them so.
	// The features of operators come last, said apart (ADR 0041).
	var audiences []string
	for _, page := range member(plan, "pages").([]any) {
		if text(page, "kind") == "feature" {
			audiences = append(audiences, text(page, "audience"))
		}
	}
	if strings.Join(audiences, " ") != strings.Repeat("user ", 12)+"operator operator operator operator" {
		t.Errorf("the audiences of the pages of features: %v", audiences)
	}
	if n, extra := count(features, truth.Pages.Features); n != 16 || len(extra) != 0 {
		t.Errorf("features with a page: %d of %d, and %v", n, len(truth.Pages.Features), extra)
	}
	sequences := 0
	for _, flow := range member(plan, "flows").([]any) {
		if text(flow, "kind") == "sequence" {
			sequences++
			if name := flowName[text(flow, "flow")]; name != truth.Pages.Sequence {
				t.Errorf("a sequence: %s", name)
			}
		}
	}
	if sequences != 1 {
		t.Errorf("sequences: %d", sequences)
	}
}

// wikiMeasured is what `atlas summarize` made of the pages of the wiki.
type wikiMeasured struct {
	// Pages planned to be written, and written with at least one sentence.
	Planned, Written int
	// Sentences proposed and kept; citations kept, and those whose lines are in their file and
	// hold what they quote.
	Proposed, Kept, Citations, Valid int
	// Sentences the check dropped because they said what a document is.
	AboutDocuments int
}

func measureWikiPages(t *testing.T, directory string, plan jsonx.Object) wikiMeasured {
	t.Helper()
	var measured wikiMeasured
	for _, item := range member(plan, "plan").([]any) {
		if kind := member(item.(jsonx.Object), "kind").(string); kind == "wiki-page" || kind == "wiki-section" {
			measured.Planned++
		}
	}
	explanations, err := jsonx.Parse(readText(t, filepath.Join(directory, ".atlas", "atlas-explanations.json")))
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range member(explanations.(jsonx.Object), "explanations").([]any) {
		explanation := item.(jsonx.Object)
		if kind := member(explanation, "kind").(string); kind != "wiki-page" && kind != "wiki-section" {
			continue
		}
		sentences := member(explanation, "sentences").([]any)
		if len(sentences) > 0 {
			measured.Written++
		}
		measured.Proposed += int(member(explanation, "proposed").(float64))
		measured.Kept += len(sentences)
		if about, found := member(explanation, "dropped").(jsonx.Object).Get("about_documents"); found {
			measured.AboutDocuments += int(about.(float64))
		}
		for _, sentence := range sentences {
			if member(sentence.(jsonx.Object), "heading") == nil {
				t.Errorf("a sentence of a page without its heading: %v", sentence)
			}
			for _, cited := range member(sentence.(jsonx.Object), "citations").([]any) {
				citation := cited.(jsonx.Object)
				measured.Citations++
				lines := strings.Split(readText(t, filepath.Join(directory, filepath.FromSlash(member(citation, "path").(string)))), "\n")
				at := member(citation, "lines").(jsonx.Object)
				start, end := int(member(at, "start").(float64)), int(member(at, "end").(float64))
				quote, _ := citation.Get("quote")
				if start >= 1 && end <= len(lines) && (quote == nil || strings.Contains(strings.Join(lines[start-1:end], "\n"), quote.(string))) {
					measured.Valid++
				}
			}
		}
	}
	return measured
}

// Every page of the wiki that has excerpts is written, every citation kept points at lines of
// its file that hold what it quotes, and the sentences the fake writes to be dropped are.
func TestThePagesOfTheWikiAreWrittenAndCited(t *testing.T) {
	directory := copyFixture(t, bigPictureFixture, bigPictureConfig)
	atlasIn(t, directory, "index")
	plan := atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	got := measureWikiPages(t, directory, plan)
	// Three flows are headings only (連携の手順, 手順 of Yペイ, 申込の手順): the fake finds no line of
	// prose to write their pages from, and writes none.
	// 30, with what each layer of the drawing is (ADR 0042): the first round plans the pages of the features the rules give, 損益計算 among them; once
	// the fake judged the candidates, the page of 口座開設フロー is asked in the same run (ADR 0040).
	// 31 with the main decisions (ADR 0055): 8 sentences, 5 kept.
	// 133 kept since the variable files are read by default (ADR 0095): the page of the
	// environments is sent what each one sets (log_retention_days, 2 sentences kept) in place of
	// the two procedures that came last (テスト実行フロー, 主要障害パターン別の対応手順; 6).
	want := wikiMeasured{Planned: 31, Written: 28, Proposed: 216, Kept: 133, Citations: 133, Valid: 133, AboutDocuments: 27}
	if got != want {
		t.Errorf("the pages of the wiki:\n got %+v\nwant %+v", got, want)
	}
	// A second run asks for nothing that did not change.
	again := atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	if asked := member(again, "asked").(float64); asked != 0 {
		t.Errorf("asked again: %v", asked)
	}
	// A change to the sequence of the charge leaves its page stale until it is asked again, and
	// then only the pages that rest on it are.
	file := filepath.Join(directory, "mirai-docs", "03_設計", "図", "決済設計_プレミアムプラン課金_申込フロー_シーケンス図.mmd")
	text := readText(t, file)
	if err := os.WriteFile(file, []byte(strings.Replace(text, "カードに課金する", "カードに月額を課金する", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	atlasIn(t, directory, "index")
	atlasIn(t, directory, "explore")
	page := readText(t, filepath.Join(directory, ".atlas", "explorer.html"))
	const open = `<script type="application/json" id="atlas-data">`
	start := strings.Index(page, open)
	end := strings.Index(page[start:], "</script>")
	document, err := jsonx.Parse(page[start+len(open) : start+end])
	if err != nil {
		t.Fatal(err)
	}
	var stale []string
	for _, item := range member(member(document.(jsonx.Object), "explanations").(jsonx.Object), "items").([]any) {
		explanation := item.(jsonx.Object)
		if why, found := explanation.Get("stale"); found && strings.HasPrefix(member(explanation, "kind").(string), "wiki") {
			stale = append(stale, member(explanation, "title").(string)+":"+why.(string))
		}
	}
	sort.Strings(stale)
	if strings.Join(stale, " ") != "プレミアムプラン課金:changed プレミアムプラン課金の申込:changed" {
		t.Errorf("stale pages: %v", stale)
	}
	asked := 0
	for _, item := range member(atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja"), "plan").([]any) {
		if entry := item.(jsonx.Object); member(entry, "state") == "ask" && strings.HasPrefix(member(entry, "kind").(string), "wiki") {
			asked++
		}
	}
	if asked != 2 {
		t.Errorf("pages asked again: %d", asked)
	}
}

// The wiki as Markdown: a file for each page planned and the contents, the diagrams as Mermaid,
// every generated sentence with a footnote of its lines, and nothing of this machine.
func TestTheWikiAsMarkdown(t *testing.T) {
	directory := copyFixture(t, bigPictureFixture, bigPictureConfig)
	atlasIn(t, directory, "index")
	atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	report := atlasIn(t, directory, "export", "--format", "wiki", "--out", "wiki", "--lang", "ja")
	if member(report, "pages") != float64(31) || member(report, "generated") != float64(25) {
		t.Errorf("report: %v", report)
	}
	entries, err := os.ReadDir(filepath.Join(directory, "wiki"))
	if err != nil {
		t.Fatal(err)
	}
	mermaid, footnotes, sequences := 0, 0, 0
	for _, entry := range entries {
		text := readText(t, filepath.Join(directory, "wiki", entry.Name()))
		mermaid += strings.Count(text, "```mermaid")
		footnotes += strings.Count(text, "\n[^")
		sequences += strings.Count(text, "sequenceDiagram")
		if strings.Contains(text, directory) || strings.Contains(text, "file:") {
			t.Errorf("%s names this machine", entry.Name())
		}
	}
	readme := readText(t, filepath.Join(directory, "wiki", "README.md"))
	// 32 files: the contents and 31 pages; a drawing of the system on the overview and the
	// architecture, a diagram on each of the 8 flows, one of them a sequence; the environments
	// and the modules they call on the overview and on page 6 (ADR 0091); a footnote for each
	// of the 123 citations kept on the 31 pages the plan has, those of each layer on the architecture among them
	// (127 before the variable files were read by default, ADR 0095).
	if !strings.Contains(readme, "運用者向けの機能") || len(entries) != 32 || mermaid != 12 || sequences != 1 || footnotes != 123 || !strings.Contains(readme, "[2 システム構成](./2-システム構成.md)") {
		t.Errorf("%d files, %d diagrams, %d sequences, %d footnotes:\n%s", len(entries), mermaid, sequences, footnotes, readme)
	}
	// The notice is in the language of the wiki (ADR 0096).
	if !strings.Contains(readme, wikiplan.NoticeJa) || strings.Contains(readme, wikiplan.Notice) {
		t.Errorf("the notice of the contents is not in Japanese:\n%s", readme)
	}
	// The overview draws the system in its context, the systems outside one by one (ADR 0045).
	overview := readText(t, filepath.Join(directory, "wiki", "1-概要.md"))
	for _, want := range []string{"## 使う人とつながる外部システム", `system[["システム"]]`, `["Google Play<br/>アプリ内課金"]`, `system <-->|"Charge"|`} {
		if !strings.Contains(overview, want) {
			t.Errorf("the context does not hold %q:\n%s", want, overview)
		}
	}
	architecture := readText(t, filepath.Join(directory, "wiki", "2-システム構成.md"))
	for _, want := range []string{"flowchart TB", `subgraph l1["利用者"]`, `["Service Bus"]`, `["アプリストア (2)<br/>App Store, Google Play"]`, `["ストレージ (11)<br/>yp-requests, app-assets コンテナ, $web コンテナ, …"]`, `subgraph system["システム"]`, "- **支える部分**: Entra ID External ID", `-->|"Origin Route"|`, "## 層ごとの流れ"} {
		if !strings.Contains(architecture, want) {
			t.Errorf("the drawing does not hold %q", want)
		}
	}
}
