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
	// Of the cards, and the number of features `atlas features` lists.
	count func(c query.Cards, features int) int
	// How the sentence names a count of it, in each language, and where every one is listed.
	en    func(n int) string
	ja    string
	place string
	// The command that lists every one, when one does.
	command string
}

// The kinds in the order the sentence says them: what is open first.
var wholeKinds = []wholeKind{
	{"proposal", regexp.MustCompile(`(?i)提案|未確認|確認していない|確認されていない|未決|決まっていない|propos|not (yet )?(confirmed|decided)|unconfirmed|undecided`),
		func(c query.Cards, _ int) int { return c.Proposals }, func(n int) string { return plural(n, "proposal", "proposals") + " not decided" }, "未決の提案", "#/gaps", ""},
	{"conflict", regexp.MustCompile(`(?i)矛盾|食い違|不一致|conflict|disagree|contradict`),
		func(c query.Cards, _ int) int { return c.Conflicts }, func(n int) string { return plural(n, "disagreement", "disagreements") }, "矛盾", "#/gaps", ""},
	{"unknown", regexp.MustCompile(`(?i)不明|分からない|わからない|記録されていない|unknown|not known|not recorded`),
		func(c query.Cards, _ int) int { return c.Unknowns }, func(n int) string { return plural(n, "unknown", "unknowns") }, "不明", "#/gaps", ""},
	{"decision", regexp.MustCompile(`(?i)決定|決め|決まった|\bADRs?\b|decision|decided`),
		func(c query.Cards, _ int) int { return c.Decisions }, func(n int) string { return plural(n, "decision", "decisions") }, "確定した決定", "#/decisions", ""},
	// The features, or the commands the README shows where no document names one (the eighth
	// interviews).
	{"feature", regexp.MustCompile(`(?i)機能|コマンド|\bcommands?\b|\bfeatures?\b`),
		func(_ query.Cards, features int) int { return features }, func(n int) string { return plural(n, "feature", "features") }, "機能", "#/overview", "atlas features"},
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
func wholeOf(question string, cards query.Cards, features func() int) []wholeCount {
	if !asksForEveryOne.MatchString(question) {
		return nil
	}
	var out []wholeCount
	for i := range wholeKinds {
		if kind := &wholeKinds[i]; kind.words.MatchString(question) {
			count := 0
			if kind.kind == "feature" {
				count = features()
			}
			out = append(out, wholeCount{kind, kind.count(cards, count)})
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
// of the answer: after an answer, that it may name only some of them; when nothing answered,
// where to read them all (the eighth interviews).
func wholeSentence(counts []wholeCount, language string, answered bool) string {
	var places, commands []string
	for _, count := range counts {
		if !slices.Contains(places, count.kind.place) {
			places = append(places, count.kind.place)
		}
		if count.kind.command != "" && !slices.Contains(commands, count.kind.command) {
			commands = append(commands, count.kind.command)
		}
	}
	if language == "ja" {
		said := make([]string, len(counts))
		for i, count := range counts {
			said[i] = count.kind.ja + "が " + number(count.count) + " 件"
		}
		where := "すべては explorer の " + strings.Join(places, " と ") + " にあり、atlas status で数えられます。"
		if len(commands) > 0 {
			where = "すべては " + strings.Join(commands, " と ") + " と explorer の " + strings.Join(places, " と ") + " で一覧できます。"
		}
		lead := ""
		if answered {
			lead = "この答えは一部かもしれません。"
		}
		return lead + "記録には" + strings.Join(said, "、") + "あります。" + where
	}
	said := make([]string, len(counts))
	for i, count := range counts {
		said[i] = count.kind.en(count.count)
	}
	where := "the explorer lists every one on " + joinedEnglish(places) + ", and atlas status counts them."
	if len(commands) > 0 {
		where = joinedEnglish(commands) + " and the explorer on " + joinedEnglish(places) + " list every one."
	}
	if answered {
		return "This answer may name only some of them: the records hold " + joinedEnglish(said) + ". " + strings.ToUpper(where[:1]) + where[1:]
	}
	return "The records hold " + joinedEnglish(said) + ": " + where
}

func joinedEnglish(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}
