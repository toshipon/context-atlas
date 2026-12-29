package terms

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// The sentences an extractor or a linker writes into a record in its own voice (ADR 0037), in
// Japanese, for the command line: the same patterns as JAPANESE_PATTERNS of the explorer
// (packages/explorer/src/i18n/sentences.ts), which says them on a page. Each is matched whole,
// and only in a record of the kind it names, so that what a source says is never translated.
// What a pattern takes from a sentence (a path, a name, a word of a source) is kept as it came.
// testdata/sentences.json holds what these say of every record of the golden data documents
// of the explorer, and the explorer's test holds its patterns to the same file (ADR 0106).

// SentenceOf is the record a sentence is of: an entity or a claim, its ID, and the type of the
// entity (of a claim, of its first subject) with its core type, empty when the type is one.
type SentenceOf struct {
	Record   string // entity or claim
	ID       string
	Type     string
	CoreType string
}

type sentencePattern struct {
	id      string
	of      func(SentenceOf) bool
	english *regexp.Regexp
	// The parts that are a source's words, marked as a quote in English when they are one.
	quoted []int
	// The sentence in Japanese, or false when what it took is not something it can say.
	japanese func(parts []string) (string, bool)
}

func (s SentenceOf) kind() string {
	if s.CoreType != "" {
		return s.CoreType
	}
	return s.Type
}

func entityOf(types ...string) func(SentenceOf) bool {
	return func(s SentenceOf) bool { return s.Record == "entity" && slices.Contains(types, s.kind()) }
}

func claimAbout(types ...string) func(SentenceOf) bool {
	return func(s SentenceOf) bool { return s.Record == "claim" && slices.Contains(types, s.kind()) }
}

func claimOf(prefix string) func(SentenceOf) bool {
	return func(s SentenceOf) bool { return s.Record == "claim" && strings.HasPrefix(s.ID, prefix) }
}

// What the front matter of a decision record says of another, in Japanese (ADR 0186).
var relationInJapanese = map[string]string{
	"supersedes":       "を置き換える",
	"is superseded by": "に置き換えられた",
	"relates to":       "に関連する",
}

// A condition of a rule (ADR 0191), as its sentence says it.
var ruleConditionEn = regexp.MustCompile("`([^`]+)` is `([^`]+)`")

func ruleEnvironmentJa(environment string) string {
	if environment == "" {
		return " "
	}
	return "（環境 `" + environment + "`）"
}

// Why a rule was not compared, or not read, in Japanese (ADR 0191).
var ruleReasonsJa = []struct {
	english *regexp.Regexp
	said    string
}{
	{regexp.MustCompile("^nothing in the index is `([^`]+)`$"), "インデックスに `$1` はありません"},
	{regexp.MustCompile("^`([^`]+)` names (\\d+) entities of the index$"), "`$1` に当たるエンティティがインデックスに $2 件あります"},
	{regexp.MustCompile("^the index states no value of `([^`]+)` of `([^`]+)`$"), "インデックスに `$2` の `$1` の値はありません"},
	{regexp.MustCompile("^no environment `([^`]+)` is in the index$"), "インデックスに環境 `$1` はありません"},
	{regexp.MustCompile("^the condition `([^`]+)` is not compared$"), "条件 `$1` は照合しません"},
	{regexp.MustCompile("^`([^`]+)` of a value is what a program does, which the index does not state$"), "値の `$1` はプログラムの振る舞いで、インデックスにはありません"},
	{regexp.MustCompile("^the index states `(.+)`, which cannot be compared with `(.+)`$"), "インデックスの値 `$1` は `$2` と比べられません"},
	{regexp.MustCompile("^its record is superseded$"), "記録が置き換えられています"},
	{regexp.MustCompile("^rule `([^`]+)` replaces it$"), "決まり `$1` に置き換えられています"},
	{regexp.MustCompile("^the index holds no `([^`]+)` of `([^`]+)`$"), "インデックスに `$2` の `$1` はありません"},
	{regexp.MustCompile("^`([^`]+)` cannot be held to the `([^`]+)` of `([^`]+)`$"), "`$1` は `$3` の `$2` には当てはめられません"},
	{regexp.MustCompile("^`([^`]+)` is not in the index$"), "`$1` はインデックスにありません"},
	{regexp.MustCompile("^the names of the tests of `([^`]+)` are not read$"), "`$1` のテストの名前は読み取りの対象外です"},
	{regexp.MustCompile("^`([^`]+)` could not be read$"), "`$1` を読めませんでした"},
	{regexp.MustCompile("^`([^`]+)` has no test of that name$"), "`$1` にその名前のテストはありません"},
	{regexp.MustCompile("^the line cannot be read$"), "その行を読めません"},
	{regexp.MustCompile("^it has no `([^`]+)`$"), "`$1` がありません"},
	{regexp.MustCompile("^`([^`]+)` is not a key of a rule$"), "`$1` は決まりのキーではありません"},
	{regexp.MustCompile("^`([^`]+)` is written twice$"), "`$1` が 2 回書かれています"},
	{regexp.MustCompile("^its `([^`]+)` is not a word, a number, a boolean or a list of them$"), "`$1` が語、数、真偽値、それらのリストのどれでもありません"},
	{regexp.MustCompile("^its `([^`]+)` holds a backtick$"), "`$1` にバッククォートがあります"},
	{regexp.MustCompile("^its `id` is not one word$"), "`id` が 1 語ではありません"},
	{regexp.MustCompile("^its `op` is not one of (.+)$"), "`op` が $1 のどれでもありません"},
	{regexp.MustCompile("^its `when` is not a map$"), "`when` が対応表（map）ではありません"},
	{regexp.MustCompile("^its `replaces` does not name a record and a rule$"), "`replaces` が記録と決まりを指していません"},
	{regexp.MustCompile("^its `unit` has no `value`$"), "`unit` に対する `value` がありません"},
	{regexp.MustCompile("^its quote is not in the Decision section$"), "quote が Decision の節にありません"},
	{regexp.MustCompile(`^its quote is in the Decision section (\d+) times$`), "quote が Decision の節に $1 回あります"},
	{regexp.MustCompile("^the record has no Decision section$"), "記録に Decision の節がありません"},
	{regexp.MustCompile("^another rule of the record has its `id`$"), "同じ記録のほかの決まりが同じ `id` を使っています"},
}

func ruleReasonJa(reason string) (string, bool) {
	for _, one := range ruleReasonsJa {
		if one.english.MatchString(reason) {
			return one.english.ReplaceAllString(reason, one.said), true
		}
	}
	return "", false
}

// said is a pattern that always says what it took.
// commentNameJa is the name a comment is on, in Japanese: where it is first (the ninth
// interviews).
func commentNameJa(name string) string {
	if setting, where, found := strings.Cut(name, " of "); found {
		return where + " の " + setting
	}
	if setting, where, found := strings.Cut(name, " in "); found {
		return where + " の " + setting
	}
	if block, found := strings.CutPrefix(name, "removed "); found {
		return block + " の removed ブロック"
	}
	return name
}

func said(say func(p []string) string) func([]string) (string, bool) {
	return func(p []string) (string, bool) { return say(p), true }
}

// saidBy is where a sentence of what a directory or a file is for comes from (ADR 0065, 0081).
func saidBy(from string) string {
	switch from {
	case "README":
		return "README によると"
	case "file comment":
		return "ファイルの先頭のコメントによると"
	}
	return "パッケージのコメントによると"
}

var kindsOfDocuments = map[string]string{
	"a technical or non-functional document": "技術または非機能の文書",
	"a feature of operators":                 "運用者向けの機能",
	"how a feature works inside":             "機能の内部の仕組み",
	"a rule across features":                 "機能をまたぐルール",
	"a procedure":                            "手続き",
}

// kindAlternation is the kinds of documents in the order the explorer lists them.
const kindAlternation = "a technical or non-functional document|a feature of operators|how a feature works inside|a rule across features|a procedure"

func kindOf(kind string) string {
	if said, ok := kindsOfDocuments[kind]; ok {
		return said
	}
	return kind
}

// withheldBecauseText is why a value is not repeated, as the readers of infrastructure code say it.
var withheldBecauseText = map[string]string{
	"a value that is withheld because its name suggests a secret.":                                                                                        "名前が秘密情報を思わせるためです。",
	"a value that is withheld because it mentions a secret-like name.":                                                                                    "秘密情報らしい名前を含むためです。",
	"a value that is withheld because a variable of that name is declared sensitive.":                                                                     "その名前の変数が sensitive と宣言されているためです。",
	"a value that is withheld because a parameter of that name is declared NoEcho.":                                                                       "その名前のパラメータが NoEcho と宣言されているためです。",
	"a value that is withheld because the template of the stack declares that parameter NoEcho.":                                                          "スタックのテンプレートがそのパラメータを NoEcho と宣言しているためです。",
	"a value that is not repeated here: no variable of that name is declared in this source, so whether it is sensitive cannot be told.":                  "このソースにその名前の変数の宣言がなく、sensitive かどうか分からないためです。",
	"a value that is withheld because the module declares that variable sensitive.":                                                                       "モジュールがその変数を sensitive と宣言しているためです。",
	"a value that is not repeated here: the module declares no variable of that name, so whether it is sensitive cannot be told.":                         "モジュールにその名前の変数の宣言がなく、sensitive かどうか分からないためです。",
	"a value that is not repeated here: a document of this source that may be a template could not be read, so whether it is never shown cannot be told.": "テンプレートかもしれない文書を読めず、表示してよいか分からないためです。",
	"a value that is not repeated here: a document of this source that may be a template could not be read, so whether it may be shown cannot be told.":   "テンプレートかもしれない文書を読めず、表示してよいか分からないためです。",
	"a value that is not repeated here: which template the file is for is not recorded, so whether it is never shown cannot be told.":                     "どのテンプレート用のファイルか記録がなく、表示してよいか分からないためです。",
	"a value that is not repeated here: the template the file is for declares no parameter of that name, so whether it is never shown cannot be told.":    "対象のテンプレートにその名前のパラメータの宣言がなく、表示してよいか分からないためです。",
	"a value that is not repeated here: the template of the stack declares no parameter of that name, so whether it may be shown cannot be told.":         "スタックのテンプレートにその名前のパラメータの宣言がなく、表示してよいか分からないためです。",
}

var spansLines = regexp.MustCompile(`^a value that spans lines (\d+)-(\d+)\. It is not copied here; read the source\.$`)

// withheldBecause is the Japanese of why a value is not repeated, or false for a reason not in
// the table.
func withheldBecause(why string) (string, bool) {
	if spans := spansLines.FindStringSubmatch(why); spans != nil {
		return "値は " + spans[1] + "-" + spans[2] + " 行にわたるため、ここには写していません。ソースを読んでください。", true
	}
	reason, ok := withheldBecauseText[why]
	return reason, ok
}

func withheld(say func(p []string, reason string) string, at int) func([]string) (string, bool) {
	return func(p []string) (string, bool) {
		reason, ok := withheldBecause(p[at])
		if !ok {
			return "", false
		}
		return say(p, reason), true
	}
}

var sentencePatterns = []sentencePattern{
	{id: "module-call", of: entityOf("component"), english: regexp.MustCompile(`^Module call declared in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[0] + " で宣言したモジュールの呼び出し。" })},
	{id: "input-variable", of: entityOf("configuration"), english: regexp.MustCompile(`^Input variable declared in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[0] + " で宣言した入力変数。" })},
	{id: "output-value", of: entityOf("configuration"), english: regexp.MustCompile(`^Output value declared in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[0] + " で宣言した出力値。" })},
	{id: "local-value", of: entityOf("configuration"), english: regexp.MustCompile(`^Local value declared in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[0] + " で宣言したローカル値。" })},
	{id: "resource", of: entityOf("resource"), english: regexp.MustCompile(`^(\S+) resource declared in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[1] + " で宣言した " + p[0] + " のリソース。" })},
	{id: "data-source", of: entityOf("resource"), english: regexp.MustCompile(`^(\S+) data source declared in (\S+): read, not managed here\.$`),
		japanese: said(func(p []string) string {
			return p[1] + " で宣言した " + p[0] + " のデータソース。読むだけで、ここでは管理していません。"
		})},
	{id: "block", of: entityOf("configuration", "resource"), english: regexp.MustCompile(`^(\S+) block declared in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[1] + " で宣言した " + p[0] + " ブロック。" })},
	{id: "setting-of", of: entityOf("configuration"), english: regexp.MustCompile(`^(\S+) of (\S+)\.$`),
		japanese: said(func(p []string) string { return p[1] + " の " + p[0] + "。" })},
	{id: "set-as-in", of: entityOf("configuration"), english: regexp.MustCompile(`^(\S+) as set in (.+)\.$`),
		japanese: said(func(p []string) string { return p[1] + " で設定した " + p[0] + "。" })},
	{id: "sensitive-default", of: claimAbout("configuration"), english: regexp.MustCompile(`^(\S+) has a default, withheld because the variable is sensitive\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の既定値は示しません。変数が sensitive と宣言されているためです。"
		})},
	{id: "sensitive-output", of: claimAbout("configuration"), english: regexp.MustCompile(`^(\S+) has a value, withheld because the output is sensitive\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の値は示しません。output が sensitive と宣言されているためです。"
		})},
	{id: "no-echo-default", of: claimAbout("configuration"), english: regexp.MustCompile(`^(\S+) has a default, withheld because the parameter is declared NoEcho\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の既定値は示しません。パラメータが NoEcho と宣言されているためです。"
		})},
	{id: "set-to-withheld", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is set to (a value .+)$`),
		japanese: withheld(func(p []string, reason string) string { return p[0] + " の値は示しません。" + reason }, 1)},
	{id: "set-in-withheld", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is set in (\S+) to (a value .+)$`),
		japanese: withheld(func(p []string, reason string) string {
			return p[0] + " は " + p[1] + " で設定されていますが、値は示しません。" + reason
		}, 2)},
	{id: "set-in-file", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is (.+) in (\S+\.tfvars(?:\.json)?)\.$`),
		japanese: said(func(p []string) string { return p[2] + " では " + p[0] + " は " + p[1] + "。" })},
	{id: "removed", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is removed from this configuration; lifecycle\.destroy is (not stated|.+)\.$`),
		japanese: said(func(p []string) string {
			if p[1] == "not stated" {
				return p[0] + " はこの構成から取り除かれています。lifecycle.destroy は書かれていません。"
			}
			return p[0] + " はこの構成から取り除かれています。lifecycle.destroy は " + p[1] + " です。"
		})},
	{id: "imported", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is imported from what exists(?:, by the id (.+))?\.$`),
		japanese: said(func(p []string) string {
			if p[1] == "" {
				return p[0] + " は、すでにあるものから import されます。"
			}
			return p[0] + " は、すでにあるものから ID " + p[1] + " で import されます。"
		})},
	{id: "imported-withheld", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is imported from what exists, by an id that is set to (a value .+)$`),
		japanese: withheld(func(p []string, reason string) string {
			return p[0] + " は、すでにあるものから import されます。その ID は示しません。" + reason
		}, 1)},
	{id: "moved", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) was moved(?: from (\S+)|; from where is not stated)\.$`),
		japanese: said(func(p []string) string {
			if p[1] == "" {
				return p[0] + " は移されました。どこから移したかは書かれていません。"
			}
			return p[0] + " は " + p[1] + " から移されました。"
		})},
	{id: "setting-is", of: claimAbout("configuration", "resource", "component"), english: regexp.MustCompile(`^(\S+) is (.+)\.$`),
		japanese: said(func(p []string) string { return p[0] + " は " + p[1] + "。" })},
	{id: "root-directory", of: entityOf("code:directory"), english: regexp.MustCompile(`^Root directory of the source\.$`),
		japanese: said(func([]string) string { return "ソースのいちばん上のディレクトリ。" })},
	{id: "directory", of: entityOf("code:directory"), english: regexp.MustCompile(`^Directory (\S+)\.$`),
		japanese: said(func(p []string) string { return "ディレクトリ " + p[0] + "。" })},
	{id: "directory-said", of: entityOf("code:directory"), quoted: []int{2}, english: regexp.MustCompile(`^Directory (\S+)\. Its (README|package comment) says: (.+)$`),
		japanese: said(func(p []string) string { return "ディレクトリ " + p[0] + "。" + saidBy(p[1]) + "：" + p[2] })},
	{id: "role-said", of: claimAbout("code:directory"), quoted: []int{1}, english: regexp.MustCompile(`^Its (README|package comment) says: (.+)$`),
		japanese: said(func(p []string) string { return saidBy(p[0]) + "：" + p[1] })},
	{id: "file-role-said", of: claimAbout("code:file"), quoted: []int{1}, english: regexp.MustCompile(`^Its (file comment|package comment) says: (.+)$`),
		japanese: said(func(p []string) string { return saidBy(p[0]) + "：" + p[1] })},
	{id: "file-in-directory", of: claimAbout("code:file"), quoted: []int{2}, english: regexp.MustCompile(`^It is in (\S+), whose (README|package comment) says: (.+)$`),
		// Said as what the directory is for, not the file (the interviews of 2026-11-30).
		japanese: said(func(p []string) string {
			if p[1] == "README" {
				return p[0] + " の README の説明です：" + p[2]
			}
			return "package " + p[0] + " の説明です：" + p[2]
		})},
	{id: "file-declares", of: claimAbout("code:file"), english: regexp.MustCompile(`^It declares: (.+) \((\d+) in all\)\.$`),
		japanese: said(func(p []string) string { return "公開している名前：" + p[0] + "（全 " + p[1] + " 件）。" })},
	{id: "constant", of: entityOf("code:constant"), english: regexp.MustCompile(`^Constant (\S+)(?: \(([^)]+)\))? of (\S+)\.$`),
		japanese: said(func(p []string) string { return p[2] + " の定数 " + p[0] + "。" })},
	{id: "constant-is", of: claimAbout("code:constant"), english: regexp.MustCompile(`^(\S+) is (.+) in (\S+)\.$`),
		japanese: said(func(p []string) string { return p[0] + " は " + p[1] + "（" + p[2] + "）。" })},
	{id: "file", of: entityOf("code:file"), english: regexp.MustCompile(`^File (\S+)\.$`),
		japanese: said(func(p []string) string { return "ファイル " + p[0] + "。" })},
	{id: "imports", of: claimAbout("code:file"), english: regexp.MustCompile(`^The imports of (\S+) were not analysed: no import extractor covers it\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の import は解析していません。読める抽出器がありません。"
		})},
	{id: "module-not-read", of: claimAbout("component", "resource"), english: regexp.MustCompile(`^(\S+) is not read from a directory of this source\. What it declares, and what its outputs are, is not recorded\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " は、このソースのディレクトリから読んでいません。何を宣言し、何を出力するかは記録していません。"
		})},
	{id: "stack-not-read", of: claimAbout("component", "resource"), english: regexp.MustCompile(`^(\S+) is a stack whose template is not read from a file of this source\. What it declares, and what its outputs are, is not recorded\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " はスタックで、そのテンプレートをこのソースのファイルから読んでいません。何を宣言し、何を出力するかは記録していません。"
		})},
	{id: "feature-category", of: entityOf("features:category"), english: regexp.MustCompile(`^A category of features, as the names of their documents give it$`),
		japanese: said(func([]string) string { return "文書の名前が示す、機能の分類。" })},
	{id: "taken-by-name", of: claimOf("claim:features/"), english: regexp.MustCompile(`^Taken for (` + kindAlternation + `): its name holds (「.+」)\.$`),
		japanese: said(func(p []string) string {
			return kindOf(p[0]) + "とみなしました。名前に" + p[1] + "を含みます。"
		})},
	{id: "taken-by-repository", of: claimOf("claim:features/"), english: regexp.MustCompile(`^Taken for (` + kindAlternation + `): its documents lie in a repository of infrastructure\.$`),
		japanese: said(func(p []string) string {
			return kindOf(p[0]) + "とみなしました。文書がインフラのリポジトリにあります。"
		})},
	{id: "taken-as-foundation", of: claimOf("claim:features/"), english: regexp.MustCompile(`^Taken for (` + kindAlternation + `): its category or its name is of a foundation of the system\.$`),
		japanese: said(func(p []string) string {
			return kindOf(p[0]) + "とみなしました。分類か名前が、システムの基盤のものです。"
		})},
	{id: "kind-not-recorded-word", of: claimOf("claim:features/"), english: regexp.MustCompile(`^What the documents of (.+) are is not recorded: its name holds (「.+」) and its headings say a user reaches it\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の文書が何かは記録されていません。名前に" + p[1] + "を含みますが、見出しは利用者が使う機能だと示しています。"
		})},
	{id: "kind-not-recorded", of: claimOf("claim:features/"), english: regexp.MustCompile(`^What the documents of (.+) are is not recorded: neither its name nor its headings say whether a user reaches it\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の文書が何かは記録されていません。名前からも見出しからも、利用者が使う機能かどうかがわかりません。"
		})},
	{id: "left-open", of: claimOf("claim:features/"), english: regexp.MustCompile(`^The documents of (.+) leave something open, under (.+)\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の文書には、「" + p[1] + "」に決まっていないことがあります。"
		})},
	{id: "no-design", of: claimOf("claim:features/"), english: regexp.MustCompile(`^No design document of (.+) is recorded: no document named for it is a design\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の設計書は記録されていません。その名前の文書に設計書がありません。"
		})},
	{id: "no-entry", of: claimOf("claim:features/"), english: regexp.MustCompile(`^No entry point of (.+) is recorded: no screen, API endpoint, menu or command is listed in its documents\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の入口は記録されていません。文書に画面、API、メニュー、コマンドが挙がっていません。"
		})},
	{id: "no-parent", of: claimOf("claim:features/"), english: regexp.MustCompile(`^No feature that (.+) works for is recorded: no feature shares its name, none of its headings says it is for one, and no feature lists it\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " が支える機能は記録されていません。名前が同じ機能も、そう示す見出しも、それを挙げる機能もありません。"
		})},
	{id: "named-in", of: func(s SentenceOf) bool { return s.Record == "claim" && strings.Contains(s.ID, "/named-in/") }, quoted: []int{1},
		english: regexp.MustCompile(`(?s)^Named in (.+?): "(.+)"\.$`),
		japanese: said(func(p []string) string {
			if strings.HasPrefix(p[1], "原文（英語）「") {
				return p[0] + " で名前が挙がっています：" + p[1]
			}
			return p[0] + " で名前が挙がっています：「" + p[1] + "」"
		})},
	{id: "decision-context", of: claimAbout("decision"), quoted: []int{0}, english: regexp.MustCompile(`(?s)^Context: (.+)$`),
		japanese: said(func(p []string) string { return "背景：" + p[0] })},
	{id: "decision-status", of: claimAbout("decision"), english: regexp.MustCompile(`^Recorded status: (.+)\.$`),
		japanese: said(func(p []string) string { return "記録された状態：" + p[0] + "。" })},
	{id: "decision-date", of: claimAbout("decision"), english: regexp.MustCompile(`^Recorded date: (\S+)\.$`),
		japanese: said(func(p []string) string { return "記録された日付：" + p[0] + "。" })},
	{id: "decision-tags", of: claimAbout("decision"), english: regexp.MustCompile(`^Tags: (.+)\.$`),
		japanese: said(func(p []string) string { return "タグ：" + p[0] + "。" })},
	{id: "decision-relation", of: claimAbout("decision"), english: regexp.MustCompile(`^The record says it (supersedes|is superseded by|relates to) (\S+)\.$`),
		japanese: said(func(p []string) string {
			return "この記録は " + p[1] + " " + relationInJapanese[p[0]] + "としています。"
		})},
	{id: "decision-relation-unresolved", of: claimAbout("decision"), english: regexp.MustCompile(`^The record says it (supersedes|is superseded by|relates to) (\S+), and no decision record of that ID was indexed\.$`),
		japanese: said(func(p []string) string {
			return "この記録は " + p[1] + " " + relationInJapanese[p[0]] + "としていますが、その ID の決定記録は索引にありません。"
		})},
	{id: "decision-rule", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)`: `([^`]+)` of `([^`]+)` `([^`]+)`(?: `([^`]*)`)?(?: `([^`]+)`)?((?:, when `[^`]+` is `[^`]+`(?: and `[^`]+` is `[^`]+`)*)?)(?:; it replaces `([^`]+)`)?\\.$"),
		japanese: said(func(p []string) string {
			text := "決まり `" + p[0] + "`：`" + p[2] + "` の `" + p[1] + "` が `" + p[3] + "`"
			if p[4] != "" {
				text += " `" + p[4] + "`"
			}
			if p[5] != "" {
				text += " `" + p[5] + "`"
			}
			if p[6] != "" {
				var conditions []string
				for _, pair := range ruleConditionEn.FindAllStringSubmatch(p[6], -1) {
					conditions = append(conditions, "`"+pair[1]+"` が `"+pair[2]+"`")
				}
				text += "（" + strings.Join(conditions, "、") + " のとき）"
			}
			text += "。"
			if p[7] != "" {
				text += "`" + p[7] + "` を置き換えます。"
			}
			return text
		})},
	{id: "decision-rule-holds", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) holds: the index states `([^`]*)`(?: for `([^`]+)`)?\\.$"),
		japanese: said(func(p []string) string {
			return p[1] + " の決まり `" + p[0] + "` は満たされています。インデックスの値は `" + p[2] + "`" + ruleEnvironmentJa(p[3]) + "です。"
		})},
	{id: "decision-rule-conflict", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) does not hold: the index states `([^`]*)`(?: for `([^`]+)`)?\\.$"),
		japanese: said(func(p []string) string {
			return p[1] + " の決まり `" + p[0] + "` は満たされていません。インデックスの値は `" + p[2] + "`" + ruleEnvironmentJa(p[3]) + "です。"
		})},
	{id: "decision-rule-differs", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) asks for what the index does not state: the index states `([^`]*)`(?: for `([^`]+)`)?\\.$"),
		japanese: said(func(p []string) string {
			return p[1] + " の決まり `" + p[0] + "` は、インデックスとは違う値を求めています。インデックスの値は `" + p[2] + "`" + ruleEnvironmentJa(p[3]) + "です。"
		})},
	{id: "decision-rule-unchecked", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) was not checked: (.+)\\.$"),
		japanese: func(p []string) (string, bool) {
			reason, ok := ruleReasonJa(p[2])
			return p[1] + " の決まり `" + p[0] + "` は照合していません。" + reason + "。", ok
		}},
	{id: "decision-rule-replaced", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) is not held to the index: (.+)\\.$"),
		japanese: func(p []string) (string, bool) {
			reason, ok := ruleReasonJa(p[2])
			return p[1] + " の決まり `" + p[0] + "` は置き換え済みで、インデックスの値とは照らしません。" + reason + "。", ok
		}},
	{id: "decision-rule-against", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) and rule `([^`]+)` of (\\S+) cannot both hold\\.$"),
		japanese: said(func(p []string) string {
			return p[1] + " の決まり `" + p[0] + "` と " + p[3] + " の決まり `" + p[2] + "` は両立しません。"
		})},
	{id: "decision-rule-replaces-nothing", of: claimAbout("decision"), english: regexp.MustCompile("^Rule `([^`]+)` of (\\S+) says it replaces `([^`]+)`, and no rule of that ID was indexed\\.$"),
		japanese: said(func(p []string) string {
			return p[1] + " の決まり `" + p[0] + "` は `" + p[2] + "` を置き換えるとしていますが、その ID の決まりは索引にありません。"
		})},
	{id: "decision-rule-unread", of: claimAbout("decision"), english: regexp.MustCompile(`^A rule of the front matter, on line (\d+), was not read: (.+)\.$`),
		japanese: func(p []string) (string, bool) {
			reason, ok := ruleReasonJa(p[1])
			return "front matter の " + p[0] + " 行目の決まりは読みませんでした。" + reason + "。", ok
		}},
	{id: "decision-test", of: claimAbout("decision"), english: regexp.MustCompile("^The record names the test `([^`]+)` of `([^`]+)`\\.$"),
		japanese: said(func(p []string) string {
			return "この記録はテスト `" + p[0] + "`（`" + p[1] + "`）の名前を挙げています。"
		})},
	{id: "decision-test-there", of: claimAbout("decision"), english: regexp.MustCompile("^The test `([^`]+)` the record names is in `([^`]+)`; what it checks and whether it passes were not read\\.$"),
		japanese: said(func(p []string) string {
			return "記録が挙げたテスト `" + p[0] + "` は `" + p[1] + "` にあります。何を確かめるテストか、通るかどうかは読んでいません。"
		})},
	{id: "decision-test-not-found", of: claimAbout("decision"), english: regexp.MustCompile("^The test `([^`]+)` the record names was not found: (.+)\\.$"),
		japanese: func(p []string) (string, bool) {
			reason, ok := ruleReasonJa(p[1])
			return "記録が挙げたテスト `" + p[0] + "` は見つかりません。" + reason + "。", ok
		}},
	{id: "decision-test-unread", of: claimAbout("decision"), english: regexp.MustCompile("^An entry of `held_by` in the front matter, on line (\\d+), was not read: it is not a path, `#` and the name of a test\\.$"),
		japanese: said(func(p []string) string {
			return "front matter の " + p[0] + " 行目の `held_by` の項目は読みませんでした。「パス#テストの名前」の形ではありません。"
		})},
	{id: "command-of", of: entityOf("capability"), english: regexp.MustCompile(`^A command of (.+), as the README shows it\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " のコマンド。README に使い方が書かれています。"
		})},
	{id: "project-described-by", of: entityOf("project"), english: regexp.MustCompile(`^Project described by (\S+), which has a title and no paragraph under it\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " が説明するプロジェクト。題名の下に段落はありません。"
		})},
	{id: "purpose-not-recorded", of: claimAbout("project"), english: regexp.MustCompile(`^What the project is for is not recorded: (\S+) has no paragraph under its title and no section such as 概要, 目的 or Overview\.$`),
		japanese: said(func(p []string) string {
			return "プロジェクトの目的は記録されていません。" + p[0] + " には、題名の下の段落も、概要、目的、Overview のような節もありません。"
		})},
	{id: "issue-state", of: claimAbout("issue"), english: regexp.MustCompile(`^Recorded state: (.+)\.$`),
		japanese: said(func(p []string) string { return "記録された状態：" + p[0] + "。" })},
	{id: "issue-type", of: claimAbout("issue"), english: regexp.MustCompile(`^Recorded type: (.+)\.$`),
		japanese: said(func(p []string) string { return "記録された種類：" + p[0] + "。" })},
	{id: "says-another-value", of: claimAbout("configuration"), english: regexp.MustCompile(`^(\S+) says (\S+) (\S+) at line (\d+); the configuration sets (.+)\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " の " + p[3] + " 行目は " + p[1] + " " + p[2] + " としていますが、設定は " + p[4] + " です。"
		})},
	{id: "decides-another-value", of: claimAbout("configuration"), english: regexp.MustCompile(`^(.+) decides (\S+) (\S+); the configuration sets (.+)\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " は " + p[1] + " " + p[2] + " と決めていますが、設定は " + p[3] + " です。"
		})},
	// An open ticket whose words two or more settings answer to (the ninth interviews).
	{id: "asks-of-several", of: claimAbout("configuration"), english: regexp.MustCompile(`^(\S+) asks for (\S+) (\S+) and is not closed; (\d+) settings answer to its words: (.+)\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " は " + p[1] + " " + p[2] + " を求めていて、閉じていません。その言葉に当たる設定が " + p[3] + " 件あります：" + strings.ReplaceAll(p[4], ", ", "、") + "。"
		})},
	{id: "asks-another-value", of: claimAbout("configuration"), english: regexp.MustCompile(`^(\S+) asks for (\S+) (\S+) and is not closed; the configuration sets (.+)\.$`),
		japanese: said(func(p []string) string {
			return p[0] + " は " + p[1] + " " + p[2] + " を求めていて、閉じていません。設定は " + p[3] + " です。"
		})},
	{id: "decided", of: claimAbout("configuration"), quoted: []int{1}, english: regexp.MustCompile(`(?s)^(.+?) decided: (.+)$`),
		japanese: said(func(p []string) string { return p[0] + " の決定：" + p[1] })},
	// A comment next to a value (ADR 0024): the name said, what the comment says as the source's.
	// The name may say where it is: `x of module.y`, `x in env/dev/terraform.tfvars`, `removed y`
	// (the ninth interviews).
	{id: "comment-says", of: claimAbout("configuration", "resource"), quoted: []int{1}, english: regexp.MustCompile(`(?s)^A comment on (\S+(?: (?:of|in) \S+)?|removed \S+) says: (.+)$`),
		japanese: said(func(p []string) string { return commentNameJa(p[0]) + " のコメント：" + p[1] })},
	{id: "comment-not-repeated", of: claimAbout("configuration", "resource"), english: regexp.MustCompile(`^A comment on (\S+(?: (?:of|in) \S+)?|removed \S+) is not repeated here: it stands on a value that is withheld, or reads as if it gave one\. Read the source\.$`),
		japanese: said(func(p []string) string {
			return commentNameJa(p[0]) + " のコメントはここでは繰り返しません。伏せた値の上にあるか、値を示しているように読めるためです。ソースを読んでください。"
		})},
	// What the scan writes in place of free text that reads as if it gave a secret (ADR 0099).
	{id: "withheld-description", of: func(s SentenceOf) bool { return s.Record == "entity" }, english: regexp.MustCompile(`^The description is not shown: it reads as if it gave a secret\.$`),
		japanese: said(func([]string) string { return "説明は秘密らしいため出しません。" })},
	{id: "withheld-text", of: func(SentenceOf) bool { return true }, english: regexp.MustCompile(`^The text is not shown: it reads as if it gave a secret\.$`),
		japanese: said(func([]string) string { return "秘密らしい文のため出しません。" })},
	// The description of what is declared sensitive or NoEcho (ADR 0099, decision 7).
	{id: "withheld-sensitive-description", of: func(s SentenceOf) bool { return s.Record == "entity" }, english: regexp.MustCompile(`^The description is not shown: what it describes is declared sensitive\.$`),
		japanese: said(func([]string) string {
			return "説明は出しません。sensitive と宣言されているためです。"
		})},
}

var (
	twoLatinLetters = regexp.MustCompile(`[A-Za-z]{2,}`)
	japaneseLetter  = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}]`)
)

// IsEnglishQuote says whether a source's words are in English: Latin letters, and no Japanese
// among them (ADR 0096).
func IsEnglishQuote(text string) bool {
	return twoLatinLetters.MatchString(text) && !japaneseLetter.MatchString(text)
}

// EnglishQuote is a source's words in English, said to be a quote, as the quiz and the explorer
// say them: 原文（英語）「…」.
func EnglishQuote(text string) string { return "原文（英語）「" + text + "」" }

// SentencePattern is the ID of the pattern that says a sentence of a record, with what it says,
// or false. Of the patterns that match, the narrowest says it: the one that takes the fewest
// characters (ADR 0096), so that "X is Y." never takes a sentence a narrower pattern says whole.
func SentencePattern(record SentenceOf, sentence string) (string, string, bool) {
	bestID, bestSaid, bestTaken, found := "", "", 0, false
	for _, pattern := range sentencePatterns {
		if !pattern.of(record) {
			continue
		}
		match := pattern.english.FindStringSubmatch(sentence)
		if match == nil {
			continue
		}
		parts := match[1:]
		shown := make([]string, len(parts))
		for at, part := range parts {
			shown[at] = part
			if slices.Contains(pattern.quoted, at) && IsEnglishQuote(part) {
				shown[at] = EnglishQuote(part)
			}
		}
		said, ok := pattern.japanese(shown)
		if !ok {
			continue
		}
		taken := 0
		for _, part := range parts {
			taken += jstext.Len16(part)
		}
		if !found || taken < bestTaken {
			bestID, bestSaid, bestTaken, found = pattern.id, said, taken, true
		}
	}
	return bestID, bestSaid, found
}

// SentenceInJapanese is a sentence of a record in Japanese when a pattern says it, and the
// sentence as it came otherwise.
func SentenceInJapanese(record SentenceOf, sentence string) string {
	if _, said, ok := SentencePattern(record, sentence); ok {
		return said
	}
	return sentence
}
