package domainfeatures

import (
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------------------------
// The rules (ADR 0029)
//
// What a document is about is read from its name and its headings, by a table: the words that
// end the category of a name and say whether it is a requirement or a design, the words that end
// the name of a feature, the folders that say what their documents are, the categories that cut
// across features, the words of a foundation of the system, and the headings whose parts are
// sub-features or entry points. The table is data; a configuration adds rows to it.
// ---------------------------------------------------------------------------------------------

// What a document of a feature is.
const (
	RoleRequirements = "requirements"
	RoleDesign       = "design"
)

// What the parts under a heading are: sub-features, or entry points of a kind.
const (
	partSubFeature = "sub_feature"
	EntryScreen    = "screen"
	EntryAPI       = "api"
	EntryMenu      = "menu"
	EntryCommand   = "command"
)

// Rules is the table a document is read by.
type Rules struct {
	// For each role, the words that end the category of a name: `アプリ要件_` is a requirement of
	// the category `アプリ`.
	CategoryEnds map[string][]string
	// The words that end the name of a feature: `ポートフォリオ登録要件定義書` names
	// `ポートフォリオ登録`.
	NameEnds []string
	// For each role, the words of a folder whose documents are of that role, whatever their
	// names say.
	Folders map[string][]string
	// Categories that cut across features: one is the category of a feature only when it has no
	// other.
	CrossCutting []string
	// Words of a category or a name that make a foundation of the system, not a feature a user
	// reaches.
	Foundations []string
	// Headings whose parts are sub-features, and for each kind of entry point, headings whose
	// parts are entry points of it. A heading is compared whole, without its number.
	SubFeatureLists []string
	EntryLists      map[string][]string
	// Headings of what the documents leave open.
	OpenQuestions []string
	// Words of a category whose features a user reaches, in the order the map shows them, and
	// words of a category of how the system is built (with the cross-cutting categories and the
	// words of a foundation). A category of neither comes after the first and before the second.
	UserFacing []string
	Technical  []string
	// What a document is, by a word of the name of its feature (ADR 0031): the first row whose
	// word the name holds decides. A row that gives way to users decides only when no user is
	// seen to reach the feature (an entry point, a heading of UserHeadings).
	Kinds []KindRow
	// Headings that say a user reaches a feature: its users, use cases, user stories, operations.
	UserHeadings []string
	// Words of a directory of a repository of infrastructure, as a word of its name.
	InfrastructureFolders []string
	// What follows the name of a feature in a heading of a mechanism that says it is for that
	// feature (`模擬売買への反映`).
	ForAFeature []string
}

// KindRow is a row of what a document is: a kind, and the words of a name that say it.
type KindRow struct {
	Kind  string
	Words []string
	// The row decides even when a user is seen to reach the feature. Otherwise a word of the
	// name and headings that say a user reaches it disagree, and the kind is not decided: a
	// model is asked (ADR 0032).
	EvenWhenReached bool
	// The words are looked for in the category too, not only in the name.
	InCategory bool
}

// What the documents of a feature are (ADR 0031).
const (
	// A feature a user reaches.
	KindFeature = "feature"
	// How a feature works inside: a batch, an integration, a process behind it.
	KindMechanism = "mechanism"
	// A rule across features: permissions, terms, what is common.
	KindRule = "rule"
	// A procedure: a review, a release, a test, operations.
	KindProcedure = "procedure"
	// Technical and non-functional: how the system is built.
	KindTechnical = "technical"
	// A feature that operators of the service use: an admin screen, an alert (ADR 0032).
	KindOperator = "operator"
	// Neither the name nor the headings say, or they disagree.
	KindUndecided = "undecided"
)

// Who a category of features is for.
const (
	AudienceUser      = "user"
	AudienceOther     = "other"
	AudienceTechnical = "technical"
)

// DefaultRules is the table of this build: Japanese and English names of requirements and
// designs.
func DefaultRules() Rules {
	return Rules{
		CategoryEnds: map[string][]string{
			RoleRequirements: {"要件", "要求", "requirements", "requirement"},
			RoleDesign:       {"設計", "design"},
		},
		NameEnds: []string{"要件定義書", "要件定義", "要求仕様書", "要求定義書", "要求定義", "要件書", "仕様書", "設計書", "設計", "requirements", "requirement", "design", "spec"},
		Folders: map[string][]string{
			RoleRequirements: {"要件", "要求", "requirements"},
			RoleDesign:       {"設計", "design"},
		},
		CrossCutting: []string{"API", "UIUX", "UI_UX", "UI", "UX"},
		Foundations: []string{"非機能", "インフラ", "運用", "共通", "基盤", "システム構成", "全体", "ネットワーク", "セキュリティ", "監視",
			"non-functional", "nonfunctional", "infrastructure", "operations", "common", "platform", "network", "security"},
		SubFeatureLists: []string{"機能一覧", "主要機能", "機能", "機能概要", "ユースケース", "ユースケース一覧", "features", "feature list", "use cases", "capabilities"},
		EntryLists: map[string][]string{
			EntryScreen:  {"画面", "画面一覧", "screens", "screen list", "pages"},
			EntryMenu:    {"メニュー", "メニュー一覧", "menu", "menus"},
			EntryAPI:     {"API", "API一覧", "エンドポイント", "エンドポイント一覧", "endpoints", "api endpoints"},
			EntryCommand: {"コマンド", "コマンド一覧", "commands", "cli"},
		},
		OpenQuestions: []string{"未決事項", "課題", "検討事項", "未定事項", "open questions", "open issues", "tbd"},
		UserFacing: []string{"アプリ", "決済", "カード", "プロセッサー", "管理画面", "認証", "会員", "顧客", "通知", "利用者", "ユーザー",
			"app", "apps", "mobile", "web", "payment", "payments", "billing", "checkout", "card", "cards", "processor", "admin", "console", "auth", "login", "account", "accounts", "member", "customer", "notification", "notifications", "user", "users"},
		Kinds: []KindRow{
			{Kind: KindTechnical, InCategory: true, Words: []string{"技術", "構成", "API", "アーキテクチャ", "フロントエンド", "バックエンド", "インフラ", "基盤", "非機能", "SDK", "ライブラリ", "スペック", "性能", "OS",
				"データストア", "データベース", "DB", "テーブル", "スキーマ", "MODULE",
				"technical", "technology", "architecture", "frontend", "backend", "infrastructure", "library", "stack", "spec", "database", "datastore", "schema"}},
			{Kind: KindOperator, InCategory: true, EvenWhenReached: true, Words: []string{"管理画面", "運営画面", "運用担当", "オペレーター", "検知",
				"admin", "console", "operator", "operators", "backoffice"}},
			{Kind: KindProcedure, Words: []string{"審査", "計画", "テスト", "試験", "選定", "リリース", "申請", "移行", "運用", "手順", "調査", "配備", "デプロイ", "障害",
				"plan", "test", "testing", "selection", "release", "migration", "operations", "runbook", "procedure", "research", "deploy", "deployment"}},
			{Kind: KindRule, Words: []string{"権限", "ロール", "用語", "共通仕様", "規約", "ルール", "ポリシー", "ガイドライン", "命名", "保管期間", "保管", "保持", "制限", "禁止", "防止",
				"permission", "permissions", "role", "roles", "glossary", "terminology", "policy", "guideline", "guidelines", "convention", "conventions", "retention", "restriction"}},
			{Kind: KindMechanism, Words: []string{"バッチ", "取込", "取り込み", "ジョブ", "同期", "突合", "照合", "連携", "フロー",
				"batch", "job", "jobs", "import", "sync", "webhook", "worker", "reconcile", "reconciliation", "integration", "flow", "pipeline"}},
		},
		// The directories of a repository of infrastructure: what its documents say is how the
		// system is built (ADR 0032).
		InfrastructureFolders: []string{"infra", "infrastructure", "terraform", "iac", "platform"},
		// What follows the name of a feature in a heading that says a part is for it.
		ForAFeature: []string{"への反映", "に反映", "への連携", "のため", "の一部", "向け", "用", "for"},
		UserHeadings: []string{"利用者", "対象ユーザー", "対象者", "ユースケース", "ユースケース一覧", "ユーザーストーリー", "操作", "操作の流れ", "画面", "画面一覧",
			"設定", "設定項目", "申込の流れ", "申し込みの流れ", "利用の流れ",
			"users", "user", "use cases", "user stories", "operations", "screens"},
		Technical: []string{"技術", "コア", "モジュール", "データ", "バッチ", "開発", "アーキテクチャ", "原則", "方針", "テスト", "移行",
			"tech", "technical", "core", "module", "modules", "data", "batch", "development", "architecture", "principles", "test", "testing", "migration", "backend", "frontend"},
	}
}

// With is the table with the rows of another added.
func (r Rules) With(more Rules) Rules {
	out := Rules{
		CategoryEnds: map[string][]string{}, Folders: map[string][]string{}, EntryLists: map[string][]string{},
		NameEnds: append(append([]string{}, r.NameEnds...), more.NameEnds...), CrossCutting: append(append([]string{}, r.CrossCutting...), more.CrossCutting...),
		Foundations:     append(append([]string{}, r.Foundations...), more.Foundations...),
		SubFeatureLists: append(append([]string{}, r.SubFeatureLists...), more.SubFeatureLists...),
		OpenQuestions:   append(append([]string{}, r.OpenQuestions...), more.OpenQuestions...),
		// What a configuration says a document is comes before the table.
		Kinds:                 append(append([]KindRow{}, more.Kinds...), r.Kinds...),
		UserHeadings:          append(append([]string{}, r.UserHeadings...), more.UserHeadings...),
		InfrastructureFolders: append(append([]string{}, r.InfrastructureFolders...), more.InfrastructureFolders...),
		ForAFeature:           append(append([]string{}, r.ForAFeature...), more.ForAFeature...),
		// What a configuration names comes first: it orders the map.
		UserFacing: append(append([]string{}, more.UserFacing...), r.UserFacing...),
		Technical:  append(append([]string{}, r.Technical...), more.Technical...),
	}
	for _, table := range []struct{ into, a, b map[string][]string }{{out.CategoryEnds, r.CategoryEnds, more.CategoryEnds}, {out.Folders, r.Folders, more.Folders}, {out.EntryLists, r.EntryLists, more.EntryLists}} {
		for key, words := range table.a {
			table.into[key] = append(table.into[key], words...)
		}
		for key, words := range table.b {
			table.into[key] = append(table.into[key], words...)
		}
	}
	return out
}

// lowerASCII lowers the ASCII letters of a text and nothing else, so that what is found in it
// is found at the same place in the text.
func lowerASCII(text string) string {
	out := []byte(text)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + 'a' - 'A'
		}
	}
	return string(out)
}

const separators = "_- ・"

var (
	documentExtension = regexp.MustCompile(`(?i)\.(md|markdown|txt|adoc|rst)$`)
	ordinalPrefix     = regexp.MustCompile(`^[0-9]+[_\-. ]+`)
)

// named is what the name of a document says.
type named struct {
	role, category, name string
}

// nameOf reads the role, the category and the feature of a document from its path:
// `<category><role word>_<feature><name end>`, after a number in front. The folder decides the
// role when its name says one. The second result is false for a document named otherwise.
func (r Rules) nameOf(path string) (named, bool) {
	directory, file := "", path
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		directory, file = path[:slash], path[slash+1:]
	}
	if !documentExtension.MatchString(file) {
		return named{}, false
	}
	base := ordinalPrefix.ReplaceAllString(documentExtension.ReplaceAllString(file, ""), "")
	lower := lowerASCII(base)
	at, role, word := -1, "", ""
	for _, candidate := range []string{RoleRequirements, RoleDesign} {
		for _, end := range r.CategoryEnds[candidate] {
			end = lowerASCII(end)
			for from := 0; from < len(lower); {
				found := strings.Index(lower[from:], end)
				if found < 0 {
					break
				}
				found += from
				after := found + len(end)
				if found > 0 && after < len(lower) && strings.ContainsRune(separators, rune(lower[after])) && (at < 0 || found < at) {
					at, role, word = found, candidate, end
				}
				from = found + 1
			}
		}
	}
	if at < 0 {
		return named{}, false
	}
	category := strings.TrimRight(base[:at], separators)
	name := strings.Trim(base[at+len(word)+1:], separators)
	for trimmed := true; trimmed; {
		trimmed = false
		for _, end := range r.NameEnds {
			if strings.HasSuffix(lowerASCII(name), lowerASCII(end)) && len(name) > len(end) {
				name, trimmed = strings.TrimRight(name[:len(name)-len(end)], separators), true
			}
		}
	}
	if category == "" || name == "" {
		return named{}, false
	}
	// The nearest folder that says a role decides it.
	folders := strings.Split(directory, "/")
	for i := len(folders) - 1; i >= 0; i-- {
		if folderRole := r.roleOfFolder(folders[i]); folderRole != "" {
			role = folderRole
			break
		}
	}
	return named{role: role, category: category, name: name}, true
}

func (r Rules) roleOfFolder(folder string) string {
	lower := lowerASCII(folder)
	for _, role := range []string{RoleRequirements, RoleDesign} {
		for _, word := range r.Folders[role] {
			if strings.Contains(lower, lowerASCII(word)) {
				return role
			}
		}
	}
	return ""
}

// normal is a name as names are compared: lower case, without separators.
func normal(text string) string {
	var out strings.Builder
	for _, r := range lowerASCII(text) {
		if !strings.ContainsRune(separators+"./", r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// kindOf says what the documents of a feature are, from its name, its category, whether a user
// is seen to reach it and whether its documents lie in a repository of infrastructure, and why:
// the word that decided, or that disagreed with the headings, or empty. A foundation of ADR 0029
// (by its category or its name) is technical when no row decided before it (ADR 0031, 0032).
func (r Rules) kindOf(category, name string, reached, infrastructure bool) (string, string) {
	if infrastructure {
		return KindTechnical, ""
	}
	// The name first, then the category: a document of the category インフラ named for a
	// deployment is a procedure.
	for _, inCategory := range []bool{false, true} {
		for _, row := range r.Kinds {
			if inCategory && !row.InCategory {
				continue
			}
			for _, word := range row.Words {
				if (!inCategory && !holds(name, word)) || (inCategory && !holds(category, word)) {
					continue
				}
				if reached && !row.EvenWhenReached {
					return KindUndecided, word
				}
				return row.Kind, word
			}
		}
	}
	if r.foundation(category, name) {
		return KindTechnical, ""
	}
	if reached {
		return KindFeature, ""
	}
	return KindUndecided, ""
}

// infrastructure says whether a document lies in a directory of a repository of
// infrastructure: a directory a word of whose name is one of InfrastructureFolders.
func (r Rules) infrastructure(path string) bool {
	directories := strings.Split(path, "/")
	for _, directory := range directories[:len(directories)-1] {
		for _, word := range asciiToken.FindAllString(lowerASCII(directory), -1) {
			for _, folder := range r.InfrastructureFolders {
				if word == lowerASCII(folder) {
					return true
				}
			}
		}
	}
	return false
}

// forAFeature says whether what follows the name of a feature in a heading says that the part is
// for it.
func (r Rules) forAFeature(after string) bool {
	for _, word := range r.ForAFeature {
		if strings.HasPrefix(after, normal(word)) {
			return true
		}
	}
	return false
}

// userHeading says whether a heading says that a user reaches a feature.
func (r Rules) userHeading(heading string) bool { return matchesWhole(heading, r.UserHeadings) }

func (r Rules) foundation(category, name string) bool {
	for _, word := range r.Foundations {
		if word := normal(word); strings.Contains(normal(category), word) || strings.Contains(normal(name), word) {
			return true
		}
	}
	return false
}

// Audience says who a category is for, and for a category a user reaches, where the map puts
// it: the place of the first word of UserFacing it holds. A word in ASCII is matched whole, as a
// word of the category; another is matched where it stands in it.
func (r Rules) Audience(category string) (string, int) {
	for rank, word := range r.UserFacing {
		if holds(category, word) {
			return AudienceUser, rank
		}
	}
	technical := append(append(append([]string{}, r.Technical...), r.CrossCutting...), r.Foundations...)
	for _, word := range technical {
		if holds(category, word) {
			return AudienceTechnical, -1
		}
	}
	return AudienceOther, -1
}

var asciiOnly = regexp.MustCompile(`^[A-Za-z0-9 _\-]+$`)
var asciiToken = regexp.MustCompile(`[A-Za-z0-9]+`)

// holds says whether a category holds a word: a word in ASCII as one of the category's words in
// ASCII, or as all of them run together (`UI_UX` holds `UIUX`), another anywhere in it.
func holds(category, word string) bool {
	if !asciiOnly.MatchString(word) {
		return strings.Contains(normal(category), normal(word))
	}
	tokens := asciiToken.FindAllString(lowerASCII(category), -1)
	want := normal(word)
	for _, token := range tokens {
		if token == want {
			return true
		}
	}
	return len(tokens) > 1 && strings.Join(tokens, "") == want
}

func (r Rules) crossCutting(category string) bool {
	for _, word := range r.CrossCutting {
		if normal(word) == normal(category) {
			return true
		}
	}
	return false
}

var (
	headingNumber = regexp.MustCompile(`^(第[0-9０-９]+章|[0-9]+(\.[0-9]+)*\.?)\s*`)
	endpoint      = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+(/\S*)`)
)

// plainHeading is a heading without its number.
func plainHeading(heading string) string {
	return strings.TrimSpace(headingNumber.ReplaceAllString(strings.TrimSpace(heading), ""))
}

func matchesWhole(heading string, words []string) bool {
	plain := lowerASCII(plainHeading(heading))
	for _, word := range words {
		if plain == lowerASCII(word) {
			return true
		}
	}
	return false
}

// partsOf says what the parts under a heading are: sub-features, entry points of a kind, or
// nothing.
func (r Rules) partsOf(heading string) string {
	if matchesWhole(heading, r.SubFeatureLists) {
		return partSubFeature
	}
	for _, kind := range []string{EntryScreen, EntryMenu, EntryAPI, EntryCommand} {
		if matchesWhole(heading, r.EntryLists[kind]) {
			return kind
		}
	}
	return ""
}

// endpointOf is the method and the path a heading names, or empty.
func endpointOf(heading string) string {
	found := endpoint.FindStringSubmatch(plainHeading(heading))
	if found == nil {
		return ""
	}
	return found[1] + " " + found[2]
}

func (r Rules) openQuestions(heading string) bool { return matchesWhole(heading, r.OpenQuestions) }
