package integration

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainfeatures"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The features of the big-picture fixture (ADR 0029), against a truth written by hand from its
// documents (ground-truth/features.json): which features and foundations there are, the
// documents of each, their sub-features, their entry points, the components their documents
// name and what is not recorded. Each is a set of pairs, measured as precision and recall. The
// numbers are pinned here and explained in docs/measurements/big-picture.md.

const featuresConfig = `{"version":1,"sources":[{"id":"src:mirai","adapter":"filesystem","root":".","description":"Mirai workspace (synthetic)","features":true,"agentExtraction":true}]}`

// matched is how many of a set were found, of how many, and how many found are in the truth.
type matched struct {
	Truth, Found, Right int
}

func measure(truth, found []string) matched {
	in := map[string]bool{}
	for _, pair := range truth {
		in[pair] = true
	}
	out := matched{Truth: len(truth), Found: len(found)}
	for _, pair := range found {
		if in[pair] {
			out.Right++
		}
	}
	return out
}

type featuresMeasured struct {
	Features, Categories, Documents, SubFeatures, Entries, Uses, Caveats matched
	// What the documents of each are (ADR 0031), the feature a mechanism is part of, and the
	// features a user reaches: what the map shows as features.
	Kinds, Parents, UserFacing matched
}

// kindOfType is the kind of a record of the features domain; a feature whose kind is not
// decided counts as a feature, as the map shows it.
var kindOfType = map[string]string{
	domainfeatures.FeatureType: "feature", domainfeatures.OperatorType: "operator", domainfeatures.MechanismType: "mechanism", domainfeatures.RuleType: "rule",
	domainfeatures.ProcedureType: "procedure", domainfeatures.FoundationType: "technical",
}

// featureTruth is ground-truth/features.json as sets of pairs.
func featureTruth(t *testing.T) map[string][]string {
	t.Helper()
	parsed, err := jsonx.Parse(readText(t, filepath.Join(examples, bigPictureFixture, "ground-truth", "features.json")))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, item := range member(parsed.(jsonx.Object), "features").([]any) {
		feature := item.(jsonx.Object)
		name := member(feature, "name").(string)
		out["features"] = append(out["features"], name)
		out["kinds"] = append(out["kinds"], name+" "+member(feature, "kind").(string))
		if member(feature, "kind") == "feature" {
			out["userFacing"] = append(out["userFacing"], name)
		}
		if parent := member(feature, "partOf"); parent != nil {
			out["parents"] = append(out["parents"], name+" "+parent.(string))
		}
		out["categories"] = append(out["categories"], name+" "+member(feature, "category").(string))
		for _, role := range []string{"requirements", "designs"} {
			for _, path := range stringsOf(member(feature, role)) {
				// A path that leaves mirai-docs names a file of another repository of the workspace.
				out["documents"] = append(out["documents"], name+" "+role+" "+strings.TrimPrefix("mirai-docs/"+path, "mirai-docs/../"))
			}
		}
		for _, part := range stringsOf(member(feature, "subFeatures")) {
			out["subFeatures"] = append(out["subFeatures"], name+" "+part)
		}
		for _, entry := range member(feature, "entries").([]any) {
			out["entries"] = append(out["entries"], name+" "+member(entry.(jsonx.Object), "kind").(string)+" "+member(entry.(jsonx.Object), "name").(string))
		}
		for _, key := range stringsOf(member(feature, "uses")) {
			out["uses"] = append(out["uses"], name+" "+key)
		}
		if caveats := member(feature, "caveats"); caveats != nil {
			for _, caveat := range stringsOf(caveats) {
				out["caveats"] = append(out["caveats"], name+" "+caveat)
			}
		}
	}
	return out
}

// featuresFound is what the index holds of the features, as the same sets of pairs.
func featuresFound(index *core.Index) map[string][]string {
	byID := map[string]core.Entity{}
	for _, entity := range index.Entities {
		byID[entity.ID] = entity
	}
	sections := map[string]string{}
	for _, evidence := range index.Evidence {
		sections[evidence.ID] = evidence.Locator.Path
	}
	out := map[string][]string{}
	seen := map[string]bool{}
	add := func(set, pair string) {
		if !seen[set+"\n"+pair] {
			seen[set+"\n"+pair] = true
			out[set] = append(out[set], pair)
		}
	}
	for _, entity := range index.Entities {
		if kind, found := kindOfType[entity.Type]; found {
			add("features", entity.Name)
			add("kinds", entity.Name+" "+kind)
			if kind == "feature" {
				add("userFacing", entity.Name)
			}
		}
		switch entity.Type {
		case domainfeatures.SubFeatureType:
			add("subFeatures", entity.Description+" "+entity.Name)
		}
	}
	for _, edge := range index.Relationships {
		from, to := byID[edge.From], byID[edge.To]
		switch edge.Type {
		case "part_of":
			if to.Type == domainfeatures.CategoryType {
				add("categories", from.Name+" "+to.Name)
			}
			if from.Type == domainfeatures.MechanismType && (to.Type == domainfeatures.FeatureType || to.Type == domainfeatures.OperatorType) {
				add("parents", from.Name+" "+to.Name)
			}
		case domainfeatures.SpecifiedIn, domainfeatures.DesignedIn:
			role := map[string]string{domainfeatures.SpecifiedIn: "requirements", domainfeatures.DesignedIn: "designs"}[edge.Type]
			add("documents", from.Name+" "+role+" "+sections[to.EvidenceIDs[0]])
		case domainfeatures.ReachedBy:
			add("entries", from.Name+" "+to.Description+" "+to.Name)
		case domainfeatures.Uses:
			add("uses", from.Name+" "+strings.TrimPrefix(to.Name, "module."))
		}
	}
	for _, claim := range index.Claims {
		if !strings.HasPrefix(claim.ID, "claim:features/") {
			continue
		}
		subject := byID[claim.SubjectIDs[0]].Name
		switch {
		case strings.HasPrefix(claim.Statement, "No design document"):
			add("caveats", subject+" no_design")
		case strings.HasPrefix(claim.Statement, "No entry point"):
			add("caveats", subject+" no_entry")
		case strings.Contains(claim.Statement, "leave something open"):
			add("caveats", subject+" open_questions")
		}
	}
	for _, list := range out {
		sort.Strings(list)
	}
	return out
}

func TestTheFeaturesOfTheFixtureAreWhatItsDocumentsName(t *testing.T) {
	directory := copyFixture(t, bigPictureFixture, featuresConfig)
	atlasIn(t, directory, "index")
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	truth, found := featureTruth(t), featuresFound(index)
	measured := featuresMeasured{
		Features: measure(truth["features"], found["features"]), Categories: measure(truth["categories"], found["categories"]),
		Documents: measure(truth["documents"], found["documents"]), SubFeatures: measure(truth["subFeatures"], found["subFeatures"]),
		Entries: measure(truth["entries"], found["entries"]), Uses: measure(truth["uses"], found["uses"]), Caveats: measure(truth["caveats"], found["caveats"]),
		Kinds: measure(truth["kinds"], found["kinds"]), Parents: measure(truth["parents"], found["parents"]),
		UserFacing: measure(truth["userFacing"], found["userFacing"]),
	}
	t.Logf("measured: %+v", measured)
	for set, pairs := range found {
		in := map[string]bool{}
		for _, pair := range truth[set] {
			in[pair] = true
		}
		for _, pair := range pairs {
			if !in[pair] {
				t.Logf("%s: found and not in the truth: %s", set, pair)
			}
		}
	}
	// Before ADR 0029 the index held no feature: every set found nothing. Before ADR 0030 a
	// design named for a longer name that ends with a feature's (`Pyバックエンド`), and
	// requirements named for a longer name than a feature with only a design, were features of
	// their own. Before ADR 0031 a document was a feature or a foundation by the words of a
	// foundation alone: on this fixture 17 of 28 kinds right, and 22 features shown, 12 of them
	// a user reaches (a review, a batch, a rule and seven technical documents among them).
	// Then 27 of 28. Before ADR 0032 (the binary of 88cc44d on this fixture as it is now) a word
	// decided alone and a mechanism took the feature its headings mentioned most: 25 of 37 kinds,
	// 19 features shown of which 10 a user reaches (operators' screens and alerts, a data store,
	// two rules and a reconciliation among them), and 3 parents of which 1 right (Zカード連携 and
	// コンテナ配備フロー under 運営画面). Now 36 of 37: 損益計算 says nothing either way and is
	// shown as a feature whose kind is not decided until a model judges it.
	// ADR 0033 adds two features a user operates whose names hold a word of a mechanism and of a
	// rule (口座開設フロー, with no heading of users; 取引銘柄の制限設定, with one): by the rules
	// alone the first is a mechanism (its claims of no design and no entry are not made) and the
	// second is not decided; a model is asked about both.
	same(t, "the features of the big-picture fixture", measured, featuresMeasured{
		Features: matched{40, 40, 40}, Categories: matched{40, 40, 40}, Documents: matched{52, 52, 52}, SubFeatures: matched{14, 14, 14},
		Entries: matched{28, 28, 28}, Uses: matched{25, 25, 25}, Caveats: matched{14, 12, 12},
		Kinds: matched{40, 40, 38}, Parents: matched{2, 1, 1}, UserFacing: matched{12, 12, 11},
	})
}

// An update writes what a full rebuild writes (ADR 0014), with features on: a heading added
// under a list of API endpoints, a design document deleted, a requirement renamed into another
// category and a line that names a component.
func TestAnUpdateOfTheFeaturesEqualsAFullRebuild(t *testing.T) {
	updated := copyFixture(t, bigPictureFixture, featuresConfig)
	atlasIn(t, updated, "index")
	edit := func(directory string) {
		t.Helper()
		docs := filepath.Join(directory, "mirai-docs")
		alert := filepath.Join(docs, "02_要件定義", "アプリ要件_価格アラート要件定義書.md")
		text := readText(t, alert) + "\n### 5.4 PUT /v1/alerts/{id}\n"
		if err := os.WriteFile(alert, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(docs, "03_設計", "アプリ設計_評価額表示設計書.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(docs, "02_要件定義", "UIUX要件_ホーム画面要件定義書.md"), filepath.Join(docs, "02_要件定義", "アプリ要件_ホーム画面要件定義書.md")); err != nil {
			t.Fatal(err)
		}
		design := filepath.Join(docs, "03_設計", "UI_UX設計_問い合わせ対応設計書.md")
		if err := os.WriteFile(design, []byte(readText(t, design)+"\n利用者の検索結果は Redis に置く。\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit(updated)
	report := atlasIn(t, updated, "index")
	if member(member(report, "update").(jsonx.Object), "mode") == "full" {
		t.Fatalf("the second run was not an update: %v", member(report, "update"))
	}
	full := copyFixture(t, bigPictureFixture, featuresConfig)
	edit(full)
	atlasIn(t, full, "index")
	got, want := readText(t, filepath.Join(updated, ".atlas", "atlas-index.json")), readText(t, filepath.Join(full, ".atlas", "atlas-index.json"))
	if got != want {
		t.Errorf("the update is not the full rebuild (%d and %d bytes)", len(got), len(want))
	}
	index, _, _ := storage.LoadIndex(filepath.Join(updated, ".atlas"))
	found := featuresFound(index)
	for set, pair := range map[string]string{"entries": "価格アラート api PUT /v1/alerts/{id}", "categories": "ホーム画面 アプリ", "uses": "問い合わせ対応 redis"} {
		if !slices.Contains(found[set], pair) {
			t.Errorf("the update does not hold %q: %v", pair, found[set])
		}
	}
	if slices.Contains(found["documents"], "評価額表示 designs mirai-docs/03_設計/アプリ設計_評価額表示設計書.md") {
		t.Error("the update holds a design that was deleted")
	}
}

// The categories of the map in the order a reader is shown them (ADR 0030): those a user reaches
// first, in the order of the table, then those of neither, then those of how the system is built,
// the categories of most features first. A configuration that names a category puts it first.
func TestTheCategoriesOfTheFixtureAreOrderedForAReader(t *testing.T) {
	ordered := func(config string) []string {
		var out []string
		document := explorerDocumentOf(t, bigPictureFixture, config)
		categories, _ := document.Get("featureCategories")
		for _, item := range categories.([]any) {
			category := item.(jsonx.Object)
			out = append(out, member(category, "name").(string)+" "+member(category, "audience").(string))
		}
		return out
	}
	same(t, "the categories by default", ordered(featuresConfig), []string{
		"アプリ user", "決済 user", "管理画面 user", "認証 user",
		"コア機能 technical", "UIUX technical",
		"API technical", "MODULE technical", "インフラ technical", "データ technical", "技術 technical", "運用 technical", "非機能 technical",
	})
	configured := strings.Replace(featuresConfig, `"features":true`, `"features":true,"featureRules":{"userFacingCategories":["管理画面","データ"]}`, 1)
	same(t, "the categories as a configuration orders them", ordered(configured), []string{
		"管理画面 user", "データ user", "アプリ user", "決済 user", "認証 user",
		"コア機能 technical", "UIUX technical",
		"API technical", "MODULE technical", "インフラ technical", "技術 technical", "運用 technical", "非機能 technical",
	})
}

// Every candidate of the map, a feature a user reaches or one of operators, and every feature
// the rules could not decide, is one a model is asked what its documents are (ADR 0031, 0032);
// nothing the rules took for a mechanism, a rule, a procedure or a technical document is. The
// fake answers by a word of the overview; on this fixture it agrees with the truth.
func TestEveryCandidateOfTheMapIsJudged(t *testing.T) {
	directory := copyFixture(t, bigPictureFixture, `{"version":1,"sources":[{"id":"src:mirai","adapter":"filesystem","root":".","description":"Mirai workspace (synthetic)","sections":true,"features":true,"agentExtraction":true}]}`)
	atlasIn(t, directory, "index")
	atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	text, err := os.ReadFile(filepath.Join(directory, ".atlas", "atlas-explanations.json"))
	if err != nil {
		t.Fatal(err)
	}
	verdicts := map[string]string{}
	for _, explanation := range agent.ParseExplanations(string(text)) {
		if explanation.Verdict != "" {
			verdicts[explanation.Subject] = explanation.Verdict
		}
	}
	same(t, "the verdicts", verdicts, map[string]string{
		"アカウント削除": "feature", "ギフト券発行フロー": "feature", "プレミアムプラン課金": "feature", "ホーム画面": "feature",
		"ポートフォリオ登録": "feature", "ログイン": "feature", "価格アラート": "feature", "模擬売買": "feature", "評価額表示": "feature",
		"配当カレンダー": "feature", "損益計算": "mechanism",
		"問い合わせ対応": "operator", "運営画面": "operator", "運営画面_お知らせ一斉送信": "operator", "重複口座検知": "operator",
		// A mechanism or a rule a word of the name decided is asked too (ADR 0033): what a user
		// does with it is said in the text.
		"口座開設フロー": "feature", "取引銘柄の制限設定": "feature", "為替取込": "mechanism", "取引突合": "mechanism",
		"Zカード連携": "mechanism", "役割ごとの操作権限": "rule", "会員情報の保管期間": "rule", "滞納者の再登録制限": "rule",
		// A restriction the service imposes on its users is a rule, though no word of a rule is
		// in its overview (ADR 0034).
		"延滞解約者の再加入防止": "rule",
	})
}

// A configuration says what a document is before the table does (ADR 0031).
func TestTheConfigurationSaysWhatADocumentIs(t *testing.T) {
	configured := strings.Replace(featuresConfig, `"features":true`, `"features":true,"featureRules":{"userFacingNames":["為替取込"],"mechanismNames":["損益計算"],"userHeadings":["役割"]}`, 1)
	directory := copyFixture(t, bigPictureFixture, configured)
	atlasIn(t, directory, "index")
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	kinds := map[string]string{}
	for _, entity := range index.Entities {
		if kind, found := kindOfType[entity.Type]; found {
			kinds[entity.Name] = kind
		}
	}
	// 役割ごとの操作権限 has a heading 役割, which is now one of users: its name says a rule,
	// and its headings disagree, so it is not decided (recorded as a feature, ADR 0032).
	same(t, "the kinds as configured", []string{kinds["為替取込"], kinds["損益計算"], kinds["役割ごとの操作権限"]}, []string{"feature", "mechanism", "feature"})
}

// What a model judged to be a mechanism is put under a feature only on strong evidence or on the
// model's own word, which the check found in a line it cites (ADR 0033): 損益計算, whose
// overview says 評価額表示 uses it.
func TestAJudgedMechanismIsPutUnderItsFeature(t *testing.T) {
	document := explorerDocumentOf(t, bigPictureFixture, featuresConfig, []string{"summarize", "--provider", "fake", "--lang", "ja"})
	index, _ := document.Get("index")
	entities, _ := index.(jsonx.Object).Get("entities")
	name := map[string]string{}
	for _, item := range entities.([]any) {
		entity := item.(jsonx.Object)
		name[member(entity, "id").(string)] = member(entity, "name").(string)
	}
	var found []string
	parents, _ := document.Get("featureParents")
	list, _ := parents.([]any)
	for _, item := range list {
		parent := item.(jsonx.Object)
		found = append(found, name[member(parent, "id").(string)]+" -> "+name[member(parent, "parentId").(string)]+" by "+member(parent, "by").(string))
	}
	same(t, "the parents of judged mechanisms", found, []string{"損益計算 -> 評価額表示 by model"})
}

// What a run before a check kept is checked when it is shown (ADR 0034): a sentence of the
// summary of the project about upkeep, in the file of explanations from an earlier run, is not in
// what the explorer shows.
func TestACachedSentenceAboutUpkeepIsNotShown(t *testing.T) {
	directory := copyFixture(t, bigPictureFixture, featuresConfig)
	atlasIn(t, directory, "index")
	atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	file := filepath.Join(directory, ".atlas", "atlas-explanations.json")
	explanations := agent.ParseExplanations(readText(t, file))
	planted := false
	for _, explanation := range explanations {
		if explanation.Kind == agent.ExplainProject && len(explanation.Sentences) > 0 {
			explanation.Sentences = append([]agent.Sentence{{Text: "Word の文書は Markdown から pandoc で自動生成している。", Citations: explanation.Sentences[0].Citations}}, explanation.Sentences...)
			explanation.Proposed++
			planted = true
		}
	}
	if !planted {
		t.Fatal("no summary of the project to plant a sentence in")
	}
	if err := os.WriteFile(file, []byte(agent.ExplanationsFile(explanations, agent.ParseGaps(readText(t, file)))), 0o644); err != nil {
		t.Fatal(err)
	}
	atlasIn(t, directory, "export", "--out", "explorer.html")
	page := readText(t, filepath.Join(directory, "explorer.html"))
	if strings.Contains(page, "pandoc で自動生成") {
		t.Error("the explorer shows a cached sentence about upkeep")
	}
	if !strings.Contains(readText(t, file), "pandoc で自動生成") {
		t.Error("showing changed the file of explanations")
	}
}
