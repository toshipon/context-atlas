// Package terms is the one table of the words a page, a line of the command line, a draw.io file
// and the wiki say for the names of a record in Japanese (ADR 0096): a status, a kind of gap, a
// type of relationship, a type of entity and a family of resources. The explorer reads the same
// table from packages/explorer/src/i18n/terms.ts, which the test of this package writes with
// -update and holds to it. A name that is not here is shown as it is written; what a source says
// is never here.
package terms

import "strings"

// Japanese holds the words, by what they name.
var Japanese = struct {
	Statuses, Gaps, Relationships, Types, Families map[string]string
}{
	Statuses: map[string]string{
		"confirmed_fact":     "確定した事実",
		"confirmed_decision": "確定した決定",
		"proposal":           "提案",
		"inference":          "推測",
		"conflict":           "矛盾",
		"unknown":            "不明",
	},
	Gaps: map[string]string{
		"conflict":              "矛盾",
		"unknown":               "不明",
		"insufficient_evidence": "確かめられない根拠",
		"stale_evidence":        "変更された根拠",
		"inaccessible_evidence": "読めなくなった根拠",
	},
	// The core types of relationship, and those a vocabulary adds by the name after its prefix.
	Relationships: map[string]string{
		"depends_on":     "依存",
		"implements":     "実装",
		"satisfies":      "要件を満たす",
		"constrained_by": "制約",
		"decided_by":     "決定",
		"justified_by":   "根拠",
		"supersedes":     "置き換え",
		"contradicts":    "矛盾",
		"affects":        "影響",
		"mitigates":      "緩和",
		"references":     "参照",
		"part_of":        "一部",
		"imports":        "import",
		"attached_to":    "割り当て",
		"runs_in":        "実行場所",
		"runs_as":        "実行の権限",
		"grants_on":      "権限の対象",
		"grants_to":      "権限の付与先",
		"monitors":       "監視",
		"sends_to":       "送信先",
		"connects_to":    "接続",
		"linked_to":      "連携",
		"applies_to":     "適用",
		"configured_by":  "設定",
		"allows":         "許可",
	},
	// The core types of entity, and the types of the domains that are not a provider's resource.
	Types: map[string]string{
		"project":                   "プロジェクト",
		"requirement":               "要件",
		"component":                 "コンポーネント",
		"resource":                  "リソース",
		"configuration":             "設定",
		"decision":                  "決定",
		"constraint":                "制約",
		"risk":                      "リスク",
		"issue":                     "課題",
		"capability":                "機能",
		"code:file":                 "ファイル",
		"code:directory":            "ディレクトリ",
		"code:package":              "パッケージ",
		"sections:section":          "文書の節",
		"guide:flow":                "処理の流れ",
		"guide:step":                "手順",
		"guide:term":                "用語",
		"guide:decision":            "文書の決定",
		"guide:diagram":             "図",
		"features:feature":          "機能",
		"features:category":         "機能の分類",
		"features:mechanism":        "仕組み",
		"features:rule":             "ルール",
		"features:procedure":        "運用の手順",
		"features:operator_feature": "運用者向けの機能",
		"features:entry":            "入口",
		"features:foundation":       "基盤",
		"library:collection":        "文書の置き場所",
		"library:document":          "文書",
		"tracker:change":            "変更",
	},
	Families: map[string]string{
		"edge":       "エッジ",
		"networking": "ネットワーク",
		"compute":    "コンピュート",
		"containers": "コンテナ",
		"messaging":  "メッセージング",
		"database":   "データベース",
		"storage":    "ストレージ",
		"secrets":    "シークレット",
		"identity":   "ID と権限",
		"monitoring": "監視",
		"management": "管理",
		"cost":       "費用",
		"other":      "その他",
	},
}

// word is the word of a name in a table, or the name as it is written.
func word(table map[string]string, name string) string {
	if said, found := table[name]; found {
		return said
	}
	return name
}

// Status is a status in Japanese: confirmed_fact is 確定した事実.
func Status(status string) string { return word(Japanese.Statuses, status) }

// Gap is a kind of gap in Japanese.
func Gap(kind string) string { return word(Japanese.Gaps, kind) }

// Relationship is a type of relationship in Japanese, by the name after the prefix of its
// vocabulary (azure:sends_to is 送信先), or the type as it is written.
func Relationship(relationship string) string {
	short := relationship[strings.LastIndexByte(relationship, ':')+1:]
	if said, found := Japanese.Relationships[short]; found {
		return said
	}
	return relationship
}

// relationshipsInEnglish are the words in English of the types of relationship a drawing draws
// (ADR 0079, ADR 0125), by the type without the prefix of its vocabulary.
var relationshipsInEnglish = map[string]string{"depends_on": "depends on", "references": "references", "attached_to": "attached to", "runs_in": "runs in", "runs_as": "runs as",
	"grants_on": "grants on", "grants_to": "grants to", "monitors": "monitors", "sends_to": "sends to", "connects_to": "connects to", "linked_to": "linked to", "applies_to": "applies to", "allows": "allows"}

// RelationshipInEnglish is a type of relationship in the words of an English drawing: those of
// the table, else the type without its prefix, its underscores spaces (`part of`).
func RelationshipInEnglish(relationship string) string {
	short := relationship[strings.LastIndexByte(relationship, ':')+1:]
	if said, found := relationshipsInEnglish[short]; found {
		return said
	}
	return strings.ReplaceAll(short, "_", " ")
}

// Type is a type of entity in Japanese, or the type as it is written.
func Type(entityType string) string { return word(Japanese.Types, entityType) }

// Family is a family of resources in Japanese, or the family as it is written.
func Family(family string) string { return word(Japanese.Families, family) }
