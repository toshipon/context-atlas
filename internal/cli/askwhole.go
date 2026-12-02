package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// A question that asks for every one of a kind of record is told, after its answer, how many the
// records hold and where they are all listed (the interviews of 2026-12-03): the answer names
// what the lines sent hold, which may be a few of them.

// wholeKind is a kind of record a question may ask for every one of, by the words that name it.
type wholeKind struct {
	kind  string
	words *regexp.Regexp
	count func(query.Cards) int
	// How the sentence names a count of it, in each language, and where every one is listed.
	en    func(n int) string
	ja    string
	place string
}

// The kinds in the order the sentence says them: what is open first.
var wholeKinds = []wholeKind{
	{"proposal", regexp.MustCompile(`(?i)提案|未確認|確認していない|確認されていない|未決|決まっていない|propos|not (yet )?(confirmed|decided)|unconfirmed|undecided`),
		func(c query.Cards) int { return c.Proposals }, func(n int) string { return plural(n, "proposal", "proposals") + " not decided" }, "未決の提案", "#/gaps"},
	{"conflict", regexp.MustCompile(`(?i)矛盾|食い違|不一致|conflict|disagree|contradict`),
		func(c query.Cards) int { return c.Conflicts }, func(n int) string { return plural(n, "disagreement", "disagreements") }, "矛盾", "#/gaps"},
	{"unknown", regexp.MustCompile(`(?i)不明|分からない|わからない|記録されていない|unknown|not known|not recorded`),
		func(c query.Cards) int { return c.Unknowns }, func(n int) string { return plural(n, "unknown", "unknowns") }, "不明", "#/gaps"},
	{"decision", regexp.MustCompile(`(?i)決定|決め|決まった|\bADRs?\b|decision|decided`),
		func(c query.Cards) int { return c.Decisions }, func(n int) string { return plural(n, "decision", "decisions") }, "確定した決定", "#/decisions"},
}

// asksForEveryOne is the shape of a question that asks for all of something rather than one.
var asksForEveryOne = regexp.MustCompile(`(?i)どれ|どの|すべて|全て|全部|一覧|何件|いくつ|挙げ|\bwhich\b|\ball\b|\bevery\b|\blist\b|how many`)

// wholeCount is how many records of a kind the index holds.
type wholeCount struct {
	kind  *wholeKind
	count int
}

// wholeOf is how many records the index holds of each kind a question asks for every one of, or
// nothing for a question that asks for one thing.
func wholeOf(question string, cards query.Cards) []wholeCount {
	if !asksForEveryOne.MatchString(question) {
		return nil
	}
	var out []wholeCount
	for i := range wholeKinds {
		if kind := &wholeKinds[i]; kind.words.MatchString(question) {
			out = append(out, wholeCount{kind, kind.count(cards)})
		}
	}
	return out
}

// decisionsLine counts the decisions and the proposals of an index as the explorer lists them,
// for status, which a reader of an answer that names some of them is pointed to.
func decisionsLine(cards query.Cards) string {
	return "Decisions: " + number(cards.Decisions) + " confirmed, " + plural(cards.Proposals, "proposal", "proposals") + " not decided (the explorer lists them on #/decisions and #/gaps)."
}

func wholeJSON(counts []wholeCount) []any {
	out := make([]any, len(counts))
	for i, count := range counts {
		out[i] = jsonx.Object{{Key: "kind", Value: count.kind.kind}, {Key: "count", Value: count.count}}
	}
	return out
}

// wholeSentence says how many the records hold and where every one is listed, in the language
// of the answer.
func wholeSentence(counts []wholeCount, language string) string {
	var places []string
	for _, count := range counts {
		if !slices.Contains(places, count.kind.place) {
			places = append(places, count.kind.place)
		}
	}
	if language == "ja" {
		said := make([]string, len(counts))
		for i, count := range counts {
			said[i] = count.kind.ja + "が " + number(count.count) + " 件"
		}
		return "この答えは一部かもしれません。記録には" + strings.Join(said, "、") + "あります。すべては explorer の " + strings.Join(places, " と ") + " にあり、atlas status で数えられます。"
	}
	said := make([]string, len(counts))
	for i, count := range counts {
		said[i] = count.kind.en(count.count)
	}
	return "This answer may name only some of them: the records hold " + joinedEnglish(said) + ". The explorer lists every one on " + joinedEnglish(places) + ", and atlas status counts them."
}

func joinedEnglish(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
