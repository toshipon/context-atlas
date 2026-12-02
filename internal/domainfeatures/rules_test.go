package domainfeatures

import (
	"reflect"
	"testing"
)

func TestTheNameOfADocumentSaysItsFeature(t *testing.T) {
	rules := DefaultRules()
	for path, want := range map[string]named{
		"docs/02_要件定義/アプリ要件_ポートフォリオ登録要件定義書.md": {role: RoleRequirements, category: "アプリ", name: "ポートフォリオ登録"},
		"docs/02_要件定義/API要件_共通API要件定義書.md":     {role: RoleRequirements, category: "API", name: "共通API"},
		"docs/03_設計/UI_UX設計_ホーム画面設計書.md":       {role: RoleDesign, category: "UI_UX", name: "ホーム画面"},
		"docs/03_設計/コア機能設計_為替取込バッチ設計書.md":      {role: RoleDesign, category: "コア機能", name: "為替取込バッチ"},
		// The folder says what the document is when its name says otherwise.
		"docs/03_設計/非機能要件_システム構成.md": {role: RoleDesign, category: "非機能", name: "システム構成"},
		// A number in front is not part of the name.
		"docs/02_要件定義/01_決済要件_チャージ要件定義書.md":                  {role: RoleRequirements, category: "決済", name: "チャージ"},
		"specs/requirements/billing-requirements_refunds.md": {role: RoleRequirements, category: "billing", name: "refunds"},
	} {
		got, ok := rules.nameOf(path)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v %v, want %+v", path, got, ok, want)
		}
	}
	for _, path := range []string{
		"docs/README.md",
		"docs/02_要件定義/要件定義書.md",
		"docs/adr/0001-コンテナ基盤に-container-apps-を使う.md",
		"docs/03_設計/設計方針.md",
		"infra/main.tf",
	} {
		if got, ok := rules.nameOf(path); ok {
			t.Errorf("%s names a feature: %+v", path, got)
		}
	}
}

func TestAFoundationIsNotAFeatureOfTheUser(t *testing.T) {
	rules := DefaultRules()
	for _, foundation := range [][2]string{{"非機能", "可用性"}, {"インフラ", "ネットワーク"}, {"API", "共通API"}, {"運用", "監視運用"}, {"非機能", "システム構成"}} {
		if !rules.foundation(foundation[0], foundation[1]) {
			t.Errorf("%v is taken for a feature", foundation)
		}
	}
	for _, feature := range [][2]string{{"アプリ", "価格アラート"}, {"決済", "チャージ"}, {"コア機能", "損益計算"}, {"API", "ポートフォリオ登録"}} {
		if rules.foundation(feature[0], feature[1]) {
			t.Errorf("%v is taken for a foundation", feature)
		}
	}
}

func TestRulesAreExtendedByTheConfiguration(t *testing.T) {
	rules := DefaultRules().With(Rules{NameEnds: []string{"仕様メモ"}, CategoryEnds: map[string][]string{RoleRequirements: {"要望"}}})
	got, ok := rules.nameOf("docs/営業要望_見積もり仕様メモ.md")
	if want := (named{role: RoleRequirements, category: "営業", name: "見積もり"}); !ok || got != want {
		t.Errorf("%+v %v", got, ok)
	}
	if _, ok := DefaultRules().nameOf("docs/営業要望_見積もり仕様メモ.md"); ok {
		t.Error("the default rules read a name only the configuration names")
	}
}

func TestAHeadingSaysWhatItsPartsAre(t *testing.T) {
	rules := DefaultRules()
	for heading, want := range map[string]string{
		"4. 機能一覧": partSubFeature, "3. ユースケース": partSubFeature, "Features": partSubFeature,
		"5. 画面": "screen", "画面一覧": "screen", "3. メニュー": "menu", "4. API": "api", "API一覧": "api", "Commands": "command",
		"1. 概要": "", "4. 権限": "",
	} {
		if got := rules.partsOf(heading); got != want {
			t.Errorf("%s: %q, want %q", heading, got, want)
		}
	}
	for heading, want := range map[string]string{"2.1 GET /v1/portfolios": "GET /v1/portfolios", "DELETE /v1/holdings/{id}": "DELETE /v1/holdings/{id}", "1.3 User-Agent": ""} {
		if got := endpointOf(heading); got != want {
			t.Errorf("%s: %q, want %q", heading, got, want)
		}
	}
	if got := plainHeading("5.1 SCR-101 ポートフォリオ一覧画面"); got != "SCR-101 ポートフォリオ一覧画面" {
		t.Errorf("%q", got)
	}
}

func TestACategorySaysWhetherAUserReachesIt(t *testing.T) {
	rules := DefaultRules()
	for category, want := range map[string]string{
		"アプリ": AudienceUser, "決済": AudienceUser, "カード": AudienceUser, "プロセッサー": AudienceUser, "管理画面": AudienceUser, "認証": AudienceUser,
		"App": AudienceUser, "billing": AudienceUser, "Admin": AudienceUser,
		"非機能": AudienceTechnical, "インフラ": AudienceTechnical, "コア機能": AudienceTechnical, "技術": AudienceTechnical, "UIUX": AudienceTechnical,
		"UI_UX": AudienceTechnical, "API": AudienceTechnical, "MODULE": AudienceTechnical, "データ": AudienceTechnical, "運用": AudienceTechnical,
		"core": AudienceTechnical, "Platform": AudienceTechnical,
		// A user-facing word wins over a technical one; a category of neither is neither.
		"決済API": AudienceUser, "営業": AudienceOther, "mapping": AudienceOther,
	} {
		if got, _ := rules.Audience(category); got != want {
			t.Errorf("%s: %q, want %q", category, got, want)
		}
	}
	// User-facing categories come in the order of the table.
	_, app := rules.Audience("アプリ")
	_, payment := rules.Audience("決済")
	if app >= payment {
		t.Errorf("アプリ %d, 決済 %d", app, payment)
	}
}

func TestTheConfigurationOrdersTheCategoriesItNamesFirst(t *testing.T) {
	rules := DefaultRules().With(Rules{UserFacing: []string{"営業", "決済"}, Technical: []string{"アプリ"}})
	if got, rank := rules.Audience("営業"); got != AudienceUser || rank != 0 {
		t.Errorf("営業: %q %d", got, rank)
	}
	_, payment := rules.Audience("決済")
	_, admin := rules.Audience("管理画面")
	if payment != 1 || admin <= payment {
		t.Errorf("決済 %d, 管理画面 %d", payment, admin)
	}
	// Words of the table are not taken away: a user-facing word still wins.
	if got, _ := rules.Audience("アプリ"); got != AudienceUser {
		t.Errorf("アプリ: %q", got)
	}
}

func TestWhatADocumentIsComesFromItsNameAndHeadings(t *testing.T) {
	rules := DefaultRules()
	for _, c := range []struct {
		category, name string
		reached        bool
		want, why      string
	}{
		// A word of the name decides when the headings say nothing against it.
		{"アプリ", "ストア審査対応", false, KindProcedure, "審査"},
		{"運用", "監視運用", false, KindProcedure, "運用"},
		{"インフラ", "コンテナ配備フロー", false, KindProcedure, "配備"},
		{"データ", "為替取込", false, KindMechanism, "取込"},
		{"決済", "取引突合", false, KindMechanism, "突合"},
		{"決済", "Zカード連携", false, KindMechanism, "連携"},
		{"コア機能", "バックエンド", false, KindTechnical, "バックエンド"},
		{"コア機能", "スマホアプリ_技術", false, KindTechnical, "技術"},
		{"データ", "データストア", false, KindTechnical, "データストア"},
		{"MODULE", "モジュールの分け方", false, KindTechnical, "MODULE"},
		{"認証", "組織構成", false, KindTechnical, "構成"},
		{"コア機能", "役割ごとの操作権限", false, KindRule, "権限"},
		{"データ", "会員情報の保管期間", false, KindRule, "保管期間"},
		{"決済", "滞納者の再登録制限", false, KindRule, "制限"},
		// Operators: by the category or a word of the name, whatever the headings say.
		{"管理画面", "問い合わせ対応", true, KindOperator, "管理画面"},
		{"コア機能", "重複口座検知", true, KindOperator, "検知"},
		{"コア機能", "運営画面_お知らせ一斉送信", true, KindOperator, "運営画面"},
		// A foundation, by its category, as before.
		{"非機能", "可用性", false, KindTechnical, "非機能"},
		// A word of the name and headings that say a user reaches it disagree: a model decides.
		{"アプリ", "ギフト券発行フロー", true, KindUndecided, "フロー"},
		{"コア機能", "為替連携の画面", true, KindUndecided, "連携"},
		// A user reaches it, and nothing says otherwise: a candidate a model confirms.
		{"コア機能", "アカウント削除", true, KindFeature, ""},
		// Nothing says either way.
		{"コア機能", "損益計算", false, KindUndecided, ""},
	} {
		if got, why := rules.kindOf(c.category, c.name, c.reached, false); got != c.want || why != c.why {
			t.Errorf("%s / %s (reached %v): %q %q, want %q %q", c.category, c.name, c.reached, got, why, c.want, c.why)
		}
	}
	// A document of an infrastructure repository is technical, whatever its name says.
	if got, _ := rules.kindOf("MODULE", "モジュールの命名規約", false, true); got != KindTechnical {
		t.Errorf("a document of the infrastructure: %q", got)
	}
	for path, want := range map[string]bool{"mirai-infra/docs/MODULE設計_x設計書.md": true, "platform-terraform/docs/a.md": true, "mirai-docs/02_要件定義/a.md": false, "docs/infrastructure-notes.md": false} {
		if got := rules.infrastructure(path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestTheConfigurationSaysWhatADocumentIsBeforeTheTable(t *testing.T) {
	rules := DefaultRules().With(Rules{Kinds: []KindRow{{Kind: KindFeature, Words: []string{"為替取込"}}, {Kind: KindRule, Words: []string{"API利用規約"}}}})
	if got, _ := rules.kindOf("データ", "為替取込", false, false); got != KindFeature {
		t.Errorf("為替取込: %q", got)
	}
	if got, _ := rules.kindOf("共通", "API利用規約", false, false); got != KindRule {
		t.Errorf("API利用規約: %q", got)
	}
	if got, _ := DefaultRules().kindOf("共通", "API利用規約", false, false); got != KindTechnical {
		t.Errorf("API利用規約 by the table: %q", got)
	}
}
