package wiki

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
)

// A label is written into Mermaid as text: a quote, a bar or a hash in it cannot end the label
// or start a statement of its own.
func TestALabelIsTextInMermaid(t *testing.T) {
	architecture := Architecture{
		Source: FromRecords,
		Layers: []Layer{{ID: RoleApps, Role: RoleApps}, {ID: RoleData, Role: RoleData}},
		Boxes: []Box{
			{ID: "a", Label: `api "v2"`, Detail: "a|b", Layer: RoleApps},
			{ID: "d", Label: "db; drop", Layer: RoleData},
		},
		Arrows: []Arrow{{From: "a", To: "d", Carries: CarriesData}, {From: "d", To: "a", Label: "#1 結果"}},
	}
	got := ArchitectureMermaid(architecture, markdownWords["ja"])
	want := strings.Join([]string{
		"flowchart TB",
		`  subgraph system["システム"]`,
		`  subgraph l1["アプリ"]`,
		`    b1["api #quot;v2#quot;<br/>a#124;b"]`,
		"  end",
		`  subgraph l2["データ"]`,
		`    b2["db#59; drop"]`,
		"  end",
		"  end",
		`  b1 -.->|"データの読み書き"| b2`,
		`  b2 -->|"#35;1 結果"| b1`,
	}, "\n")
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	steps := FlowMermaid(FlowDiagram{Kind: "steps", Steps: []Step{{Text: "受け付ける", From: -1, To: -1}, {Text: "書く", From: -1, To: -1}}})
	if steps != "flowchart TD\n  s1[\"1. 受け付ける\"]\n  s2[\"2. 書く\"]\n  s1 --> s2" {
		t.Errorf("steps:\n%s", steps)
	}
}

// Text of a source or a model shows in Markdown as text: no tag, link or image, no new line, and
// no backtick that ends a code span. It is escaped for Markdown, never for HTML: a reader of the
// file reads `<name>` and `->`, not `&lt;name&gt;` and `-&gt;`; a backslash goes only where
// Markdown would otherwise read a tag, an entity, a link or a quote.
func TestTextIsTextInMarkdown(t *testing.T) {
	if got := markdownText("<img src=x onerror=a>[link](http://x)\n# heading &"); got != `\<img src=x onerror=a>\[link\](http://x) # heading &` {
		t.Errorf("markdown: %q", got)
	}
	// What is between backticks is code, and Markdown shows it as it is (ADR 0096). A backtick
	// without its pair starts no code.
	if got := markdownText("`--out <file>` & <b> `[x]` a`b <c>"); got != "`--out <file>` & \\<b> `[x]` a\\`b \\<c>" {
		t.Errorf("markdown with code: %q", got)
	}
	// Only a span CommonMark reads as code is left as it is, and outside one every backslash and
	// backtick is escaped, so that a reader finds the same spans: a run the next run of the same
	// length does not close starts none.
	for given, want := range map[string]string{
		"\\`<img src=x onerror=a>`":        "\\\\`<img src=x onerror=a>`",
		"\\`a `<img src=x>`":               "\\\\`a `\\<img src=x>\\`",
		"``<img src=x onerror=a>`":         "\\`\\`\\<img src=x onerror=a>\\`",
		"``a`<b>`` <c>":                    "``a`<b>`` \\<c>",
		"`a` <b> `c`":                      "`a` \\<b> `c`",
		"a\\[x](u)":                        "a\\\\\\[x\\](u)",
		"a -> b < 3 & c":                   "a -> b < 3 & c",
		"&amp; &#60; &#x3c; &copy":         "\\&amp; \\&#60; \\&#x3c; &copy",
		"A comment on <name> says: <text>": "A comment on \\<name> says: \\<text>",
		"> not a quote":                    "\\> not a quote",
		"</b><!-- c --><?x?>":              "\\</b>\\<!-- c -->\\<?x?>",
	} {
		if got := markdownText(given); got != want {
			t.Errorf("markdown of %q: %q, want %q", given, got, want)
		}
	}
	if got := codeText("a`b\nc"); got != "a'b c" {
		t.Errorf("code: %q", got)
	}
	if got := mermaidText("a\u2028b`[c]{d}%e<f>"); got != "a b#96;#91;c#93;#123;d#125;#37;e#lt;f#gt;" {
		t.Errorf("mermaid: %q", got)
	}
}

// A box named under it by the family of resources its component is of says the family in the
// words of the table, in Japanese (ADR 0096); a component named otherwise keeps its name.
func TestTheFamilyOfABoxInJapanese(t *testing.T) {
	for _, c := range []struct {
		box  Box
		want string
	}{
		{Box{Label: "aws_ecs_service.api", Detail: "containers", Component: "containers"}, "aws_ecs_service.api<br/>コンテナ"},
		{Box{Label: "aws_db_instance.orders", Detail: "orders-db", Component: "orders-db"}, "aws_db_instance.orders<br/>orders-db"},
	} {
		box, want := c.box, c.want
		if got := boxText(box, markdownWords["ja"]); got != want {
			t.Errorf("%q, want %q", got, want)
		}
		if got := boxText(box, markdownWords["en"]); got != box.Label+"<br/>"+box.Detail {
			t.Errorf("in English: %q", got)
		}
	}
}

// Only what people use is a user (ADR 0042): a service of the server is not, whatever words of
// users it holds.
func TestOnlyWhatPeopleUseIsAUser(t *testing.T) {
	for label, want := range map[string]bool{
		"個人投資家のアプリ": true, "運営画面": true, "Web ブラウザ": true, "Mobile client": true,
		"User API": false, "Admin Service": false, "API Services": false, "User Backend": false, "Zカード 決済 API": false,
	} {
		if got := isUser(Box{Label: label}); got != want {
			t.Errorf("%s: %t, want %t", label, got, want)
		}
	}
}

// A box of several of one kind is named by the kind; one no kind says is not grouped by one.
func TestTheKindOfAPart(t *testing.T) {
	for label, want := range map[string]string{
		"Zカード Webhook": "payment", "APNs": "notification", "BigQuery": "analytics", "raw Blob Storage": "storage",
		"PostgreSQL": "database", "Redis": "cache", "Service Bus": "queue", "Akamai": "",
	} {
		if got := kindOf(Box{Label: label}); got != want {
			t.Errorf("%s: %q, want %q", label, got, want)
		}
	}
}

// A part outside the system carries what it is, so that a sentence can say it (ADR 0043); a part
// of the system keeps its name alone.
func TestAPartOutsideSaysWhatItIs(t *testing.T) {
	got := withKinds(Architecture{
		Layers: []Layer{{ID: "external", Role: RoleExternal}, {ID: "data", Role: RoleData}},
		Boxes: []Box{
			{ID: "a", Label: "Google Play", Layer: "external"},
			{ID: "b", Label: "Akamai", Layer: "external"},
			{ID: "c", Label: "kind:payment", Layer: "external", Members: 2, Kind: "payment"},
			{ID: "d", Label: "PostgreSQL", Layer: "data"},
		},
	})
	kinds := map[string][]string{}
	for _, box := range got.Boxes {
		kinds[box.ID] = box.Kinds
	}
	if !slices.Equal(kinds["a"], []string{"store"}) || kinds["b"] != nil || kinds["c"] != nil || kinds["d"] != nil {
		t.Errorf("kinds: %v", kinds)
	}
	if kindOf(Box{Label: "App Store"}) != "store" || kindOf(Box{Label: "Apple Pay"}) != "payment" || kindOf(Box{Label: "app-assets コンテナ"}) != "storage" || kindOf(Box{Label: "API", Detail: "Container Apps"}) == "storage" {
		t.Error("the kinds of the parts the documents draw among their clients")
	}
}

// What a part is decides its layer, not the group it is drawn in nor the words of its role
// (ADR 0044).
func TestWhatAPartIsDecidesItsLayer(t *testing.T) {
	for _, box := range []Box{
		{Label: "App Store", Detail: "アプリ内課金"}, {Label: "Firebase Cloud Messaging", Detail: "Androidプッシュ通知"},
		{Label: "$web コンテナ", Detail: "Web アプリの CDN 配信"}, {Label: "images", Detail: "iOS アプリの画像", Store: true},
	} {
		if isUser(box) {
			t.Errorf("%s / %s is not someone who uses the system", box.Label, box.Detail)
		}
	}
	if !isUser(Box{Label: "個人投資家のアプリ", Detail: "iOS・Android"}) || !isUser(Box{Label: "運営画面", Detail: "Web ブラウザ"}) {
		t.Error("the clients people use are users")
	}
	for title, want := range map[string]string{
		"外部の分析基盤": RoleExternal, "Security/Management": RoleSupport, "Notification Layer": RoleApps,
		"Storage Account (st)": RoleData, "Application Gateway Subnet": RoleGateway, "Virtual Network（東日本リージョン）": RoleOther,
	} {
		if got := roleOfGroup(title); got != want {
			t.Errorf("%s: %s, want %s", title, got, want)
		}
	}
	drawn := Architecture{
		Layers: []Layer{{ID: "net", Role: RoleOther}, {ID: "internet", Role: RoleOther}},
		Boxes: []Box{
			{ID: "job", Label: "Migration Job", Detail: "DB マイグレーション", Layer: "net"},
			{ID: "logic", Label: "Logic Apps", Detail: "メール送信", Layer: "net"},
			{ID: "cdn", Label: "CDN", Layer: "net"},
			{ID: "box", Label: "assets", Layer: "net", Store: true},
			{ID: "app", Label: "個人投資家のアプリ", Layer: "internet"},
			{ID: "play", Label: "Google Play", Detail: "アプリ内課金", Layer: "internet"},
		},
	}
	placeByWhatItIs(&drawn, map[string][]string{"job": {"Data Layer"}, "logic": {"Notification Layer"}}, map[string]bool{"net": true})
	splitMixed(&drawn)
	placeByKind(&drawn)
	oneLayerARole(&drawn)
	got := map[string]string{}
	for _, box := range drawn.Boxes {
		got[box.ID] = drawn.LayerOf(box.Layer).Role
	}
	want := map[string]string{"job": RoleApps, "logic": RoleApps, "cdn": RoleEdge, "box": RoleData, "app": RoleUsers, "play": RoleExternal}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("layers:\n got %v\nwant %v", got, want)
	}
}

// A model is told what a part of several named by its group stands for, so that it can say what
// the layer does (ADR 0044); a part of several of one kind is told by its kind and how many.
func TestALayerToldWithWhatItsPartsStandFor(t *testing.T) {
	facts := layersFacts(Architecture{
		Layers: []Layer{{ID: "apps", Role: RoleApps}, {ID: "data", Role: RoleData}},
		Boxes: []Box{
			{ID: "a", Label: "API Services", Detail: "User API, api", Members: 2, Layer: "apps"},
			{ID: "b", Label: "", Kind: "storage", Detail: "raw, archive", Members: 2, Layer: "data"},
		},
	}, func(...string) bool { return true })
	got := fmt.Sprint(facts)
	if !strings.Contains(got, "API Services (User API, api)") || !strings.Contains(got, "storage (2)") {
		t.Errorf("layers: %s", got)
	}
}

// A store of a system outside drawn among the data is outside; a cache is the system's wherever it
// is drawn; a store named for no system outside stays (ADR 0046).
func TestAStoreOfASystemOutsideIsOutside(t *testing.T) {
	drawn := Architecture{
		Layers: []Layer{{ID: "data", Role: RoleData}, {ID: "external", Role: RoleExternal}},
		Boxes: []Box{
			{ID: "pay", Label: "Zカード 決済 API", Layer: "external"},
			{ID: "app", Label: "App Store", Layer: "external"},
			{ID: "vault", Label: "Zカード API", Detail: "クレカ・個人情報保存", Layer: "data", Group: "Zカード API", Store: true},
			{ID: "cache", Label: "Redis", Detail: "Zカード トークンのキャッシュ", Layer: "data", Group: "Zカード API", Store: true},
			{ID: "table", Label: "yp-requests", Detail: "Table Storage", Layer: "data", Group: "Yペイ API", Store: true},
			{ID: "apps", Label: "App Data", Layer: "data", Store: true},
		},
	}
	outsideByName(&drawn)
	got := map[string]string{}
	for _, box := range drawn.Boxes {
		got[box.ID] = drawn.LayerOf(box.Layer).Role
	}
	want := map[string]string{"pay": RoleExternal, "app": RoleExternal, "vault": RoleExternal, "cache": RoleData, "table": RoleData, "apps": RoleData}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("layers:\n got %v\nwant %v", got, want)
	}
}

// A page of environments and operations that would cite no file, for one environment and no part
// of operations, is not planned, and the pages are numbered without a hole (ADR 0077). Since the
// sections of documents are recorded by default (ADR 0095), no fixture's index shows it.
func TestNoPageOfOperationsThatWouldHoldOneLink(t *testing.T) {
	index := &core.Index{}
	registry, failure := core.NewTypeRegistry(nil)
	if failure != nil {
		t.Fatal(failure.Message)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	plan := Build(index, graph, components.Architecture{}, Options{})
	var numbers []string
	for _, page := range plan.Pages {
		if page.Kind == KindOperations {
			t.Error("a page of operations with nothing to say")
		}
		numbers = append(numbers, page.Number)
	}
	if want := []string{"1", "2", "3", "4", "5", "6"}; !slices.Equal(numbers, want) {
		t.Errorf("pages numbered %v", numbers)
	}
}

// A box whose settings the sources contradict was marked in the explorer and not in the Mermaid of
// the wiki (the eighth interviews): the drawing says it too, in words and in a class.
func TestAContradictedBoxIsMarkedInMermaid(t *testing.T) {
	architecture := Architecture{
		Layers: []Layer{{ID: "data", Role: RoleData}},
		Boxes: []Box{
			{ID: "box:resource:db", Label: "aws_db_instance.orders", Layer: "data", Contradicted: true},
			{ID: "box:resource:bucket", Label: "aws_s3_bucket.assets", Layer: "data"},
		},
	}
	for language, word := range map[string]string{"ja": "矛盾する記述あり", "en": "sources contradict"} {
		got := ArchitectureMermaid(architecture, markdownWords[language])
		if strings.Count(got, word) != 1 || !strings.Contains(got, "classDef conflict ") || !strings.Contains(got, "class b1 conflict") || strings.Contains(got, "class b2") {
			t.Errorf("%s:\n%s", language, got)
		}
	}
	if got := ArchitectureMermaid(Architecture{Layers: architecture.Layers, Boxes: architecture.Boxes[1:]}, markdownWords["ja"]); strings.Contains(got, "conflict") {
		t.Errorf("a drawing with nothing contradicted:\n%s", got)
	}
}
