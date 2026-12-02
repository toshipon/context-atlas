package query

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// A question asked in Japanese is searched by its words: the kana that join them say nothing
// of its subject, and a phrase of the vocabulary is kept whole (ADR 0085).
func TestTheWordsOfAQuestion(t *testing.T) {
	for question, want := range map[string]string{
		"なぜ検索は日本語と英語をまたいで探すのですか":            "検索 日本語 英語 探",
		"切り戻しの手順はどこにありますか":                  "切り戻し 手順",
		"バックアップの保持期間は？":                     "バックアップ 保持期間",
		"why is the backup kept for 7 days": "why is the backup kept for 7 days",
		"key_vault の設定":                     "key_vault 設定",
		"なぜですか":                             "なぜですか",
	} {
		same(t, question, QuestionQuery(question), want)
	}
}

// Ask finds by a question what search finds by its words: the Japanese of the question answers
// the English of a record (ADR 0085).
func TestAQuestionInJapaneseFindsTheRecordInEnglish(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("decision:adr-0001", "decision", "ADR 0001: Search across the two languages", "Search finds Japanese words where a record says English."),
			entity("decision:adr-0002", "decision", "ADR 0002: 図の線", "線はまたいで引かない。なぜならですから。"),
		},
	}
	ids := hitIDs(search(t, index, QuestionQuery("なぜ検索は日本語と英語をまたいで探すのですか"), 0))
	if len(ids) == 0 || ids[0] != "decision:adr-0001" {
		t.Errorf("the question finds %v", ids)
	}
}

// The words of operations a reader asks for in Japanese answer the English words of a record
// (ADR 0085).
func TestTheWordsOfOperationsAnswerAcrossTheLanguages(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("decision:release", "decision", "Releases go out on Tuesdays", "A release is deployed by the pipeline."),
			entity("decision:incident", "decision", "Incident response", "An outage is reported to the team."),
			entity("decision:rollback", "decision", "Rollback in one step", "A rollback restores the previous version."),
			entity("config:stg", "configuration", "staging.instance_count", "Instances in staging."),
		},
	}
	for query, want := range map[string]string{"リリース": "decision:release", "障害": "decision:incident", "切り戻し": "decision:rollback", "検証環境": "config:stg"} {
		if ids := hitIDs(search(t, index, query, 0)); len(ids) == 0 || ids[0] != want {
			t.Errorf("%s finds %v", query, ids)
		}
	}
}

// A hit answers the words of its query it was found by; a phrase is one word (ADR 0085).
func TestHowMuchOfAQueryAHitAnswers(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("decision:adr-0001", "decision", "ADR 0001: Search across the two languages", "Search finds Japanese words where a record says English."),
			entity("decision:adr-0002", "decision", "ADR 0002: Invoices", "Invoices are sent at night."),
		},
	}
	result := search(t, index, QuestionQuery("なぜ検索は日本語と英語をまたいで探すのですか"), 0)
	answered, asked := Answered(result, result.Hits[0])
	same(t, "the first hit", []int{answered, asked}, []int{3, 4})
	result = search(t, index, "how are the vacation invoices approved", 0)
	answered, asked = Answered(result, result.Hits[0])
	same(t, "a hit by one word", []int{answered, asked}, []int{1, 3})
}

// A query is read without the words of Japanese it says of anything (の扱い), and a part of a
// document, a test, a script and a log rank below a decision for a reader (ADR 0152); the seeds
// of a context are chosen without the kind.
func TestAReaderIsShownTheDecisionBeforeTheNotes(t *testing.T) {
	index := &core.Index{
		Entities: []core.Entity{
			entity("decision:adr-0019", "decision", "ADR 0019: Japanese", "Search reads full-width letters and half-width kana."),
			entity("section:notes.md:1.2", "sections:section", "14. 補助的なパッケージ（全角の扱い）", ""),
			entity("file:scripts/count-障害.sh", "code:file", "scripts/count-障害.sh", ""),
			entity("decision:adr-0038", "decision", "ADR 0038: Sources that fail", "障害の扱い"),
		},
	}
	limit := 5.0
	for query, want := range map[string]string{"全角と半角の扱い": "decision:adr-0019", "障害": "decision:adr-0038"} {
		result, failure := SearchIndex(index, SearchRequest{Query: query, Limit: &limit, ForReader: true})
		if failure != nil || len(result.Hits) == 0 || result.Hits[0].Entity.ID != want {
			t.Errorf("%s finds %v", query, hitIDs(result))
		}
		for _, term := range result.Terms {
			if strings.Contains(term, "扱") {
				t.Errorf("%s is searched by %q", query, term)
			}
		}
	}
	result, _ := SearchIndex(index, SearchRequest{Query: "障害", Limit: &limit})
	if ids := hitIDs(result); len(ids) == 0 || ids[0] != "file:scripts/count-障害.sh" {
		t.Errorf("without the kind: %v", ids)
	}
}
