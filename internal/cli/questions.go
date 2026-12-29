package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
	"github.com/toshipon/context-atlas/internal/terms"
	"github.com/toshipon/context-atlas/internal/wiki"
)

// ---------------------------------------------------------------------------------------------
// The disagreements and the unknowns as questions to send to a person (ADR 0193)
// ---------------------------------------------------------------------------------------------

// openQuestion is a disagreement, or something not recorded, that a person can be asked about.
type openQuestion struct {
	kind string // core.Conflict or core.Unknown
	// What it is about, by ID, in the order of the index.
	about []string
	// What each side says, with its lines. Of a disagreement no rule here can split into a
	// document and a setting, and of an unknown, only stated is filled.
	written, set, stated []sideSaid
	// What else is recorded about the same document and the same setting, such as a rule that holds
	// in one environment.
	also []sideSaid
	// The decisions recorded and the tickets still open, as the audit lists them (ADR 0077).
	decisions, tickets []string
}

type sideSaid struct {
	text     string
	evidence []string
}

var (
	settingsConflict = regexp.MustCompile(`^(.+); the configuration sets (.+)\.$`)
	documentSays     = regexp.MustCompile(`^(.+) says (\S+ \S+) at line \d+$`)
	decisionDecides  = regexp.MustCompile(`^(.+) decides (\S+ \S+)$`)
	indexStates      = regexp.MustCompile("the index states `([^`]*)`(?: for `([^`]+)`)?\\.$")
)

// openQuestions are the questions of an index: its disagreements, then what is not recorded
// and a document could say, each once. They are worked out from the records by fixed rules; no
// model is called, and which side of a disagreement is right is not said.
func openQuestions(opened *openedIndex, words recordWords) []openQuestion {
	index, graph := opened.index, opened.graph
	claims := map[string]*core.Claim{}
	for i := range index.Claims {
		claims[index.Claims[i].ID] = &index.Claims[i]
	}
	relationships := map[string]*core.Relationship{}
	for i := range index.Relationships {
		relationships[index.Relationships[i].ID] = &index.Relationships[i]
	}
	listed, _ := query.Audit(index, graph, auditRules, nil).Get("items")
	var conflicts, unknowns []openQuestion
	byKey := map[string]int{} // of a disagreement: what it is between -> its place in conflicts
	byStatement := map[string]int{}
	for _, value := range listed.([]any) {
		item := value.(jsonx.Object)
		text := func(key string) string { found, _ := item.Get(key); said, _ := found.(string); return said }
		list := func(key string) []string { found, _ := item.Get(key); return stringsOf(found) }
		id, kind := text("recordId"), text("kind")
		one := openQuestion{kind: kind, decisions: list("decisions"), tickets: list("openIssues")}
		claim := claims[id]
		switch {
		case kind == core.Conflict && claim != nil:
			one.about = betweenOf(index, claim)
			one.sides(claim, claims, words)
		case kind == core.Conflict && relationships[id] != nil:
			edge := relationships[id]
			one.about = []string{edge.From, edge.To}
			one.stated = []sideSaid{{nameOfRecord(graph, edge.From) + " → " + nameOfRecord(graph, edge.To) + ": " + relationshipWord(edge.Type, words.japanese), edge.EvidenceIDs}}
		case kind == core.Unknown && claim != nil && !auditRules.AboutCoverage(claim):
			one.about = claim.SubjectIDs
			one.stated = []sideSaid{{words.claim(claim), claim.EvidenceIDs}}
			// The same thing not recorded of the same name in several places, as a module each
			// environment calls, is one question.
			same := claim.Statement
			if len(claim.SubjectIDs) > 0 {
				same += "\n" + nameOfRecord(graph, claim.SubjectIDs[0])
			}
			if at, seen := byStatement[same]; seen {
				unknowns[at].about = withEach(unknowns[at].about, one.about)
				unknowns[at].decisions = withEach(unknowns[at].decisions, one.decisions)
				unknowns[at].tickets = withEach(unknowns[at].tickets, one.tickets)
				continue
			}
			byStatement[same] = len(unknowns)
			unknowns = append(unknowns, one)
			continue
		default:
			continue
		}
		// Two records of one disagreement between the same document and the same setting (the words
		// of a decision, ADR 0057, and a rule of it, ADR 0191) are one question.
		key := strings.Join(slices.Sorted(slices.Values(one.about)), "\n")
		if at, seen := byKey[key]; seen && len(one.about) > 1 {
			into := &conflicts[at]
			into.written, into.stated = append(into.written, one.written...), append(into.stated, one.stated...)
			for _, side := range one.set {
				if !slices.ContainsFunc(into.set, func(known sideSaid) bool { return known.text == side.text }) {
					into.set = append(into.set, side)
				}
			}
			into.decisions, into.tickets = withEach(into.decisions, one.decisions), withEach(into.tickets, one.tickets)
			continue
		}
		byKey[key] = len(conflicts)
		if len(one.about) > 1 {
			for i := range index.Claims {
				other := &index.Claims[i]
				if (other.Status == core.ConfirmedFact || other.Status == core.ConfirmedDecision) && containsAll(other.SubjectIDs, one.about) {
					one.also = append(one.also, sideSaid{words.claim(other), other.EvidenceIDs})
				}
			}
		}
		conflicts = append(conflicts, one)
	}
	return append(conflicts, unknowns...)
}

// betweenOf is what a disagreement is between: the subjects of its claim, and the document or the
// decision whose lines it cites, where an edge says it contradicts them.
func betweenOf(index *core.Index, claim *core.Claim) []string {
	out := slices.Clone(claim.SubjectIDs)
	if len(out) != 1 {
		return out
	}
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		// The first line a disagreement of the settings linker cites is the line of the document.
		if edge.Type == "contradicts" && edge.To == out[0] && len(claim.EvidenceIDs) > 0 && containsAll(claim.EvidenceIDs, edge.EvidenceIDs) {
			return append(out, edge.From)
		}
	}
	// A rule of the same record may have written the edge already (ADR 0191).
	for i := range index.Relationships {
		edge := &index.Relationships[i]
		if edge.Type == "contradicts" && edge.To == out[0] && strings.Contains(claim.ID, "/conflict/"+edge.From+"/") {
			return append(out, edge.From)
		}
	}
	return out
}

// sides splits what a disagreement says into what is written and what is set, for the claims
// this build writes; any other is shown whole.
func (q *openQuestion) sides(claim *core.Claim, claims map[string]*core.Claim, words recordWords) {
	if rule := claims[strings.TrimSuffix(claim.ID, "/conflict")]; rule != nil && rule != claim {
		if found := indexStates.FindStringSubmatch(claim.Statement); found != nil {
			set := "`" + found[1] + "`"
			if found[2] != "" {
				set += " (`" + found[2] + "`)"
			}
			q.written = []sideSaid{{words.claim(rule), rule.EvidenceIDs}}
			q.set = []sideSaid{{set, apartFrom(claim.EvidenceIDs, rule.EvidenceIDs)}}
			return
		}
	}
	if parent, other, cut := strings.Cut(claim.ID, "/against/"); cut {
		if at := strings.LastIndexByte(other, '/'); at > 0 && claims[parent] != nil {
			if second := claims[domaindocs.RuleClaimID(other[:at], other[at+1:])]; second != nil {
				q.written = []sideSaid{{words.claim(claims[parent]), claims[parent].EvidenceIDs}, {words.claim(second), second.EvidenceIDs}}
				return
			}
		}
	}
	if found := settingsConflict.FindStringSubmatch(claim.Statement); found != nil && claim.AssertedBy.Kind == "extractor" {
		says := found[1]
		for _, shape := range []*regexp.Regexp{documentSays, decisionDecides} {
			if parts := shape.FindStringSubmatch(found[1]); parts != nil {
				says = parts[1] + ": " + parts[2]
				break
			}
		}
		// The evidence of the value is what the claims about settings cite.
		setting := map[string]bool{}
		for _, other := range claims {
			if other.Status == core.ConfirmedFact && len(other.SubjectIDs) == 1 && words.graph.Entity(other.SubjectIDs[0]) != nil &&
				words.graph.CoreTypeOf(words.graph.Entity(other.SubjectIDs[0]).Type) == "configuration" {
				for _, id := range other.EvidenceIDs {
					setting[id] = true
				}
			}
		}
		var ofDocument, ofSetting []string
		for _, id := range claim.EvidenceIDs {
			if setting[id] {
				ofSetting = append(ofSetting, id)
			} else {
				ofDocument = append(ofDocument, id)
			}
		}
		q.written = []sideSaid{{says, ofDocument}}
		q.set = []sideSaid{{"`" + found[2] + "`", ofSetting}}
		return
	}
	q.stated = []sideSaid{{words.claim(claim), claim.EvidenceIDs}}
}

func stringsOf(value any) []string {
	list, _ := value.([]any)
	var out []string
	for _, item := range list {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

func containsAll(list, wanted []string) bool {
	for _, one := range wanted {
		if !slices.Contains(list, one) {
			return false
		}
	}
	return true
}

func apartFrom(list, taken []string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(id string) bool { return slices.Contains(taken, id) })
}

// withEach is the first list with what the second adds to it.
func withEach(first, second []string) []string {
	out := slices.Clone(first)
	for _, one := range second {
		if !slices.Contains(out, one) {
			out = append(out, one)
		}
	}
	return out
}

func nameOfRecord(graph *core.Graph, id string) string {
	entity := graph.Entity(id)
	if entity == nil {
		return id
	}
	if graph.CoreTypeOf(entity.Type) == "configuration" {
		// A setting is named with what it is a setting of.
		for _, edge := range graph.RelationshipsOf(id) {
			if owner := graph.Entity(edge.To); edge.Type == "part_of" && edge.From == id && owner != nil && graph.CoreTypeOf(owner.Type) != "configuration" {
				return owner.Name + " " + entity.Name
			}
		}
	}
	return entity.Name
}

func relationshipWord(kind string, japanese bool) string {
	if japanese {
		return terms.Relationship(kind)
	}
	return strings.ReplaceAll(kind, "_", " ")
}

// What a sheet of questions says in its own voice: fixed words, in English and in Japanese.
var questionWords = map[string]map[string]string{
	"en": {
		"title":     "Questions to ask",
		"lead":      "Written by atlas from the records of the index, by a fixed form. No model wrote it. It does not say which side of a disagreement is right, and it does not know whom to ask.",
		"private":   "It holds names, values and paths of the project. Read it through, and take out what the reader may not see, before you send it.",
		"back":      "Atlas does not read the answers back. Write an answer into the document it belongs to, and run `atlas index`.",
		"indexed":   "Index of: ",
		"none":      "No disagreement is recorded, and nothing a document could answer is recorded as unknown.",
		"conflicts": "What does not agree",
		"unknowns":  "What is not recorded",
		"written":   "What is written: ",
		"set":       "What the configuration or the code holds: ",
		"stated":    "What the records say: ",
		"also":      "Also recorded: ",
		"decisions": "Decisions recorded about it: ",
		"tickets":   "Tickets still open about it: ",
		"about":     "About: ",
		"ask":       "Not asked yet: ",
		"askSet":    "What is written and what the configuration or the code holds are not the same. Is the difference meant? If it is, what is the reason? If it is not, which of the two is to change?",
		"askTwo":    "These cannot both hold. Is each meant for a different case? If not, which one is to change?",
		"askKnown":  "Do you know the answer, or where it is written?",
		"whom":      "Whom to ask:",
		"answer":    "Answer:",
		"by":        "Answered by, and when:",
		"noLine":    "no line is cited",
		"more":      "and % more",
		"replaced":  "replaced by ",
	},
	"ja": {
		"title":     "確認したいこと",
		"lead":      "atlas がインデックスの記録から、決まった形で書き出したものです。モデルは使っていません。食い違いのどちらが正しいかは書いていません。誰に聞けばよいかも atlas には分かりません。",
		"private":   "プロジェクトの名前・値・パスが入っています。送る前に読み、相手に見せられないものを消してください。",
		"back":      "atlas は回答を読み戻しません。答えは、それを書くべき文書に書き、`atlas index` を実行してください。",
		"indexed":   "インデックスの時刻：",
		"none":      "食い違いの記録も、文書で答えられる不明点の記録もありません。",
		"conflicts": "一致していないこと",
		"unknowns":  "記録されていないこと",
		"written":   "書かれていること：",
		"set":       "設定・コードの値：",
		"stated":    "記録にあること：",
		"also":      "ほかに記録されていること：",
		"decisions": "関係する決定の記録：",
		"tickets":   "関係する未完了のチケット：",
		"about":     "対象：",
		"ask":       "まだ聞いていないこと：",
		"askSet":    "書かれていることと、設定・コードの値が違います。この違いは意図したものですか。意図したものなら、理由は何ですか。意図したものでないなら、どちらを直しますか。",
		"askTwo":    "この 2 つは同時には成り立ちません。それぞれ別の場合についての決まりですか。そうでないなら、どちらを直しますか。",
		"askKnown":  "答えをご存じですか。または、どこに書かれているかをご存じですか。",
		"whom":      "聞く相手：",
		"answer":    "回答：",
		"by":        "回答した人と日付：",
		"noLine":    "行の引用なし",
		"more":      "ほか % 件",
		"replaced":  "置き換え先：",
	},
}

// placesOfQuestion is how many places a line of the sheet names; how many more there are is said.
const placesOfQuestion = 5

// questionsMarkdown is the sheet of the questions in Markdown.
func questionsMarkdown(questions []openQuestion, graph *core.Graph, language, indexedAt string) string {
	words := questionWords[language]
	where := func(ids []string) string {
		var places []string
		for _, id := range ids {
			cited := graph.Evidence(id)
			if cited == nil {
				continue
			}
			at := cited.Record.Locator.Path
			if lines := cited.Record.Locator.Lines; lines != nil {
				at += ":" + number(lines.Start)
				if lines.End != lines.Start {
					at += "-" + number(lines.End)
				}
			}
			if at = wiki.CodeText(at); !slices.Contains(places, "`"+at+"`") {
				places = append(places, "`"+at+"`")
			}
		}
		if more := len(places) - placesOfQuestion; more > 0 {
			places = append(places[:placesOfQuestion], strings.ReplaceAll(words["more"], "%", number(more)))
		}
		if len(places) == 0 {
			return " (" + words["noLine"] + ")"
		}
		return " (" + strings.Join(places, ", ") + ")"
	}
	lines := []string{"# " + words["title"], "", words["lead"], "", words["private"], "", words["back"]}
	if indexedAt != "" {
		lines = append(lines, "", words["indexed"]+indexedAt)
	}
	if len(questions) == 0 {
		lines = append(lines, "", words["none"])
	}
	kind := ""
	for i, one := range questions {
		if one.kind != kind {
			kind = one.kind
			heading := words["conflicts"]
			if kind == core.Unknown {
				heading = words["unknowns"]
			}
			lines = append(lines, "", "## "+heading)
		}
		names := make([]string, len(one.about))
		for j, id := range one.about {
			names[j] = nameOfRecord(graph, id)
		}
		title := names[0]
		if one.kind == core.Conflict {
			title = strings.Join(names, " / ")
		}
		lines = append(lines, "", "### "+number(i+1)+". "+wiki.MarkdownText(title), "")
		if one.kind == core.Unknown {
			for _, id := range one.about {
				lines = append(lines, "- "+words["about"]+wiki.MarkdownText(nameOfRecord(graph, id))+where(evidenceOfEntity(graph, id)))
			}
		}
		said := func(label string, sides []sideSaid) {
			for _, side := range sides {
				at := ""
				if len(side.evidence) > 0 || label != "stated" {
					at = where(side.evidence)
				}
				lines = append(lines, "- "+words[label]+wiki.MarkdownText(side.text)+at)
			}
		}
		said("written", one.written)
		said("set", one.set)
		said("stated", one.stated)
		said("also", one.also)
		for label, ids := range [][]string{one.decisions, one.tickets} {
			for _, id := range ids {
				// What the question is about is named above.
				if slices.Contains(one.about, id) {
					continue
				}
				// A decision that was replaced is not given as the rule (ADR 0187).
				replaced := ""
				if entity := graph.Entity(id); entity != nil && label == 0 {
					for _, by := range query.DecisionOf(graph, entity).SupersededBy {
						replaced += " [" + words["replaced"] + wiki.MarkdownText(nameOfRecord(graph, by)) + "]"
					}
				}
				lines = append(lines, "- "+words[[]string{"decisions", "tickets"}[label]]+wiki.MarkdownText(nameOfRecord(graph, id))+replaced+where(evidenceOfEntity(graph, id)))
			}
		}
		ask := words["askTwo"]
		switch {
		case one.kind == core.Unknown:
			ask = words["askKnown"]
		case len(one.set) > 0:
			ask = words["askSet"]
		}
		lines = append(lines, "- "+words["ask"]+ask, "- "+words["whom"], "- "+words["answer"], "- "+words["by"])
	}
	return strings.Join(lines, "\n") + "\n"
}

func evidenceOfEntity(graph *core.Graph, id string) []string {
	if entity := graph.Entity(id); entity != nil && len(entity.EvidenceIDs) > 0 {
		return entity.EvidenceIDs[:1]
	}
	return nil
}

// sheetToSend refuses a sheet that holds text that reads as a secret, by the judgment the index is
// written with (ADR 0099). Every record of an index was judged by it alone when the index was
// opened; here a name and a value stand in one line, and are judged so. A sheet is made to be
// sent, so there is no option to write it all the same.
func sheetToSend(text string) *core.Failure {
	if places := textSecretPlaces(text); len(places) > 0 {
		return fail("secret_detected", "The questions would hold text that reads as a secret, in "+namedPlaces(places)+". Nothing was written.")
	}
	return nil
}

// writeQuestions writes the sheet of the questions of a project (ADR 0193).
func writeQuestions(in input, file, shown string) (*output, *core.Failure) {
	opened, failure := openIndex(in.project)
	if failure != nil {
		return nil, failure
	}
	language := languageNamed(in.io.Locale, "en")
	if lang, given := in.arguments.value("lang"); given {
		language = languageNamed(lang, "en")
	}
	indexedAt := ""
	if last := lastRunOf(in.project); last != nil {
		indexedAt = last.At
	}
	questions := openQuestions(opened, recordWords{japanese: language == "ja", graph: opened.graph})
	text := questionsMarkdown(questions, opened.graph, language, indexedAt)
	if failure := sheetToSend(text); failure != nil {
		return nil, failure
	}
	if err := writeWhole(file, text); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+": the target must be a file")
	}
	conflicts := 0
	for _, one := range questions {
		if one.kind == core.Conflict {
			conflicts++
		}
	}
	return &output{
		data: jsonx.Object{
			{Key: "file", Value: shown}, {Key: "format", Value: "questions"}, {Key: "language", Value: language},
			{Key: "conflicts", Value: conflicts}, {Key: "unknowns", Value: len(questions) - conflicts},
		},
		text: []string{
			"Wrote " + shown + ": " + countOf(len(questions), "question", "questions") + ", " + number(conflicts) + " about what does not agree and " + number(len(questions)-conflicts) + " about what is not recorded",
			"It holds names, values and paths of the project: read it through before you send it.",
		},
	}, nil
}
