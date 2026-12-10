// Package query is the read path over an index: search, inspection, bounded context for a
// question, and impact. It reads no source and uses no model.
package query

import (
	"slices"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsmath"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/schema"
)

// SearchRequestSchema is what a search may be asked.
var SearchRequestSchema = schema.Object(
	schema.Field{Key: "query", Schema: schema.String().Trim().Min(1).Max(200)},
	schema.Field{Key: "limit", Schema: schema.Default(schema.Int().Min(1).Max(100), 10.0)},
	// Only entities of these types.
	schema.Field{Key: "types", Schema: schema.Optional(schema.Array(core.TypeNameSchema).Max(20))},
	// Only entities whose front matter gives every one of these tags (ADR 0187).
	schema.Field{Key: "tags", Schema: schema.Optional(schema.Array(schema.String().Trim().Min(1).Max(40)).Max(10))},
)

// SearchRequest asks for entities by what the index says about them.
type SearchRequest struct {
	Query string
	// Zero means the default of 10. Validated.
	Limit *float64
	// Nil means every type.
	Types []string
	// Only entities whose front matter gives every one of these tags (ADR 0187). Nil means
	// every entity.
	Tags []string
	// The words of the texts behind the evidence (ADR 0102); nil when they are not known.
	Words Words
	// The hits are ranked for a reader to choose from: a part of a document, a test, a script
	// and a log count less than a decision, a setting or a document (ADR 0152). The seeds of a
	// context are chosen without it, for the walk from them.
	ForReader bool
}

// SearchHit is one entity a search found.
type SearchHit struct {
	Entity *core.Entity
	// Comparable within one search only.
	Score float64
	// Where the terms were found, so that a reader can judge the hit: id, name, configPath,
	// description, claim, part.
	Matched []string
	// Claims about the entity whose statement matched, at most three.
	ClaimIDs []string
	// Claims about the parts of the entity whose statement matched, at most three.
	PartClaimIDs []string
	// For each term that was found, where it was found best.
	Why []Why
	// Whether, for a reader, the entity is of the kind a term of the query names.
	named bool
}

// Why says where a term of a query was found best: the field, the word of the index that
// answered it and how (same, prefix, related, stem).
type Why struct {
	Term, Field, Word, Match string
}

// SearchResult is what a search found.
type SearchResult struct {
	Query string
	// The words searched for, after removing those that carry no meaning.
	Terms []string
	Hits  []SearchHit
	// Entities that matched, before the limit.
	Total int
}

// How much a match in each field says about what the entity is. What a part of an entity says
// (a property of a resource, an argument of a call) says less about the whole than what is
// said of the whole.
var fieldWeight = map[string]float64{"name": 5, "id": 4, "configPath": 4, "description": 2, "claim": 1.5, "part": 0.5, "text": 1}

var fieldOrder = []string{"id", "name", "configPath", "description", "claim", "part", "text"}

// inRecords says whether a word is a word of what the records of some entity say.
func inRecords(word string, indexed []indexedEntity) bool {
	for _, entry := range indexed {
		for _, words := range entry.words {
			if slices.Contains(words, word) {
				return true
			}
		}
		for _, claim := range entry.claims {
			if slices.Contains(claim.words, word) {
				return true
			}
		}
	}
	return false
}

// genericWords are words of Japanese a query says of anything it asks about: how a thing is
// handled, what it is about, how it is done (ADR 0152). They are taken out of a query before it
// is read, with the particle before them; a query of nothing else is searched as it is. Every
// other pair of characters stays a term, the particles too: "ログの保存" is found best where a
// record says it whole.
var genericWords = []string{"の扱い", "の扱", "扱い", "について", "の方法", "の仕組み", "とは"}

// withoutGenericWords is a query without its generic words of Japanese.
func withoutGenericWords(query string) string {
	out := query
	for _, word := range genericWords {
		out = strings.ReplaceAll(out, word, " ")
	}
	if strings.TrimSpace(out) == "" {
		return query
	}
	return out
}

// lesserKind is how much a hit counts that is a part of a document, a test, a script or a log:
// what a project runs or wrote down on the way, below the decisions, the settings, the claims
// and the documents it is described by (ADR 0152).
const lesserKind = 0.1

// lesserPath is the path of a test, a script or a log, or of what a run wrote down as its
// evidence.
var lesserPath = jstext.MustCompile(`(_test\.go|\.(test|spec|e2e)\.[cm]?[jt]sx?|_test\.py|\.(sh|bash|ps1|log))$|(^|\/)(test|tests|__tests__|testdata|scripts|([^/]*-)?evidence)\/`, "i")

// kindWeight is how much a hit of an entity counts for its kind (ADR 0152).
func kindWeight(entity *core.Entity) float64 {
	if entity.Type == "sections:section" {
		return lesserKind
	}
	if path, isFile := strings.CutPrefix(entity.ID, "file:"); isFile && lesserPath.MatchString(path) {
		return lesserKind
	}
	return 1
}

// textField is the place of the text behind the evidence in fieldOrder (ADR 0102).
const textField = 6

// Words that answer each other, in groups: a switch is named for what it turns on and asked
// about by what turning it off is called; an environment is written short in a path, in full in
// a question, and in the other language of the project in a comment. Every word of a group
// answers every other. They are spelled out, and the explorer spells out the same ones
// (ADR 0023).
var relatedGroups = [][]string{
	{"enable", "disable", "有効", "無効"},
	{"enabled", "disabled"},
	{"allow", "deny", "許可", "拒否"},
	{"prod", "production", "本番"},
	{"stg", "staging"},
	{"dev", "development", "開発"},
}

var related = func() map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, group := range append(append([][]string{}, relatedGroups...), VocabularyGroups...) {
		for _, word := range group {
			word = conceptWord(word)
			if out[word] == nil {
				out[word] = map[string]bool{}
			}
			for _, other := range group {
				if other = conceptWord(other); other != word {
					out[word][other] = true
				}
			}
		}
	}
	return out
}()

// Words of a question that say nothing about its subject.
var stopwords = func() map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.Fields("a an the is are was were be been of in on to for and or what why how does do did which who when where it its this that by with as at from about into has have had not i we you they our there can should would will if than then so") {
		out[word] = true
	}
	return out
}()

const (
	maxClaimsPerHit = 3
	// A term shorter than this is matched whole, not as the start of a longer word.
	minPrefixLength = 3
	// A word shorter than this is not taken as the stem of a longer term.
	minStemLength = 4
	// A hit whose score is below this share of the best score of its search is left out.
	weakHit = 0.1
)

var (
	word = jstext.MustCompile(`[\p{L}\p{N}]+`, "gu")
	// Words joined by hyphens, as in the name of a resource.
	joined = jstext.MustCompile(`[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)+`, "gu")
)

// unspaced reports whether a character belongs to a script that is written without spaces
// between its words: kana, and the ideographs of Chinese and Japanese. The ranges are spelled
// out so that the explorer, which searches by the same rule, can spell out the same ones.
func unspaced(r rune) bool {
	switch {
	case r >= 0x3005 && r <= 0x3007, // 々 〆 〇
		r >= 0x3040 && r <= 0x30FF,   // hiragana, katakana
		r >= 0x31F0 && r <= 0x31FF,   // katakana, phonetic extensions
		r >= 0x3400 && r <= 0x4DBF,   // ideographs, extension A
		r >= 0x4E00 && r <= 0x9FFF,   // ideographs
		r >= 0xF900 && r <= 0xFAFF,   // compatibility ideographs
		r >= 0xFF66 && r <= 0xFF9F,   // half-width katakana
		r >= 0x20000 && r <= 0x2FA1F: // ideographs, the supplementary planes
		return true
	}
	return false
}

// tokenize returns the words of a text, in lower case.
//
//   - A run of letters and digits is a word: `backup_retention_period` is three words.
//   - Where such a run is written in a script without spaces, a word cannot be told from the
//     next, so every pair of neighbouring characters is a word: `保持日数` is 保持, 持日 and 日数. A
//     single such character is a word by itself.
//   - Words joined by hyphens are one more word, after the others: `rg-app-prod` is rg, app,
//     prod and rg-app-prod, so that the name as a whole can be asked for.
//   - Full-width letters and digits are read as ASCII, and half-width kana at full width
//     (`jstext.FoldWidth`): `ＲＤＳ` is rds and `ﾊﾞｯｸｱｯﾌﾟ` is バックアップ. Nothing else is
//     folded: hiragana and katakana are different words.
//   - A phrase of the vocabulary the text holds is one more word: `key_vault` is also keyvault,
//     and バックアップ is also バックアップ (ADR 0074).
func tokenize(text string) []string {
	lower := jstext.ToLower(jstext.FoldWidth(text))
	pieces := piecesOf(lower)
	var words []string
	for _, p := range pieces {
		words = append(words, wordsOf(p)...)
	}
	words = append(words, joined.FindAllString(lower, -1)...)
	// A phrase of the vocabulary is one more word, after the others (ADR 0074).
	return append(words, concepts(pieces)...)
}

// nameWords are the words of an entity's name and the types it is of (typeWords).
func nameWords(entity *core.Entity) []string {
	words := wordSet(entity.Name)
	for _, typeWord := range typeWords(entity) {
		if !slices.Contains(words, typeWord) {
			words = append(words, typeWord)
		}
	}
	return words
}

// wordSet is the distinct words of a text, in the order they first appear.
func wordSet(text string) []string {
	words := tokenize(text)
	if len(words) < 2 {
		return words
	}
	seen := make(map[string]bool, len(words))
	out := words[:0]
	for _, w := range words {
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// closeness says how well a word of the index answers a term of the query, and how: 1 for the
// same word, 0.7 for a word it begins, 0.6 for a word that answers it (`related`), 0.5 for the
// stem of it, unless it is a phrase of the vocabulary. Lengths are in UTF-16 code units, as the reference counted them.
func closeness(term string, termLength int, candidate string) (float64, string) {
	switch {
	case candidate == term:
		return 1, "same"
	case termLength >= minPrefixLength && strings.HasPrefix(candidate, term):
		return 0.7, "prefix"
	case related[term][candidate]:
		return 0.6, "related"
	// A phrase has no stem: service is not a stem of servicebus.
	case strings.HasPrefix(term, candidate) && jstext.Len16(candidate) >= minStemLength && !isPhrase[term]:
		return 0.5, "stem"
	}
	return 0, ""
}

// bestIn returns how well the best word answers the term, the first such word and how.
func bestIn(term string, termLength int, words []string) (float64, string, string) {
	best, word, how := 0.0, "", ""
	for _, candidate := range words {
		if quality, kind := closeness(term, termLength, candidate); quality > best {
			best, word, how = quality, candidate, kind
			if best == 1 {
				break
			}
		}
	}
	return best, word, how
}

type indexedClaim struct {
	id    string
	words []string
}

type indexedEntity struct {
	entity *core.Entity
	// In the order id, name, configPath, description.
	words  [4][]string
	claims []*indexedClaim
	// Claims about the parts of the entity.
	parts []*indexedClaim
	// The words of the texts its evidence points to (ADR 0102).
	text []map[string]bool
}

// SearchIndex searches what the index holds about entities: IDs, names, descriptions,
// configuration paths and the statements of claims about them. It is the way in to the graph
// for a reader who does not know an ID.
func SearchIndex(index *core.Index, request SearchRequest) (*SearchResult, *core.Failure) {
	input := jsonx.Object{{Key: "query", Value: request.Query}}
	if request.Limit != nil {
		input = append(input, jsonx.Member{Key: "limit", Value: *request.Limit})
	}
	if request.Types != nil {
		types := make([]any, len(request.Types))
		for i, name := range request.Types {
			types[i] = name
		}
		input = append(input, jsonx.Member{Key: "types", Value: types})
	}
	parsed, issues := schema.Parse(SearchRequestSchema, input)
	if len(issues) > 0 {
		return nil, &core.Failure{Code: "invalid_request", Message: schema.Prettify(issues)}
	}
	valid := parsed.(jsonx.Object)
	queryValue, _ := valid.Get("query")
	query := queryValue.(string)
	limitValue, _ := valid.Get("limit")
	limit := int(limitValue.(float64))
	var types map[string]bool
	if request.Types != nil {
		types = map[string]bool{}
		for _, name := range request.Types {
			types[name] = true
		}
	}

	terms := []string{}
	seenTerm := map[string]bool{}
	words, owners := queryTerms(withoutGenericWords(query))
	for _, w := range words {
		if !stopwords[w] && !seenTerm[w] {
			seenTerm[w] = true
			terms = append(terms, w)
		}
	}
	termLengths := make([]int, len(terms))
	textTerms := make([]textTerm, len(terms))
	whole := map[string]bool{}
	if request.Words != nil {
		whole = wholeTerms(query)
	}
	for i, term := range terms {
		termLengths[i] = jstext.Len16(term)
		if whole[term] {
			textTerms[i] = textTermOf(term)
		}
	}

	claimsBySubject := map[string][]*indexedClaim{}
	for i := range index.Claims {
		claim := &index.Claims[i]
		entry := &indexedClaim{id: claim.ID, words: wordSet(claim.Statement)}
		for _, subjectID := range claim.SubjectIDs {
			claimsBySubject[subjectID] = append(claimsBySubject[subjectID], entry)
		}
	}
	partClaims := map[string][]*indexedClaim{}
	for i := range index.Relationships {
		if edge := &index.Relationships[i]; edge.Type == "part_of" {
			partClaims[edge.To] = append(partClaims[edge.To], claimsBySubject[edge.From]...)
		}
	}
	hashes := map[string]string{}
	if request.Words != nil {
		for i := range index.Evidence {
			hashes[index.Evidence[i].ID] = index.Evidence[i].ContentHash
		}
	}
	var tagged map[string]bool
	if len(request.Tags) > 0 {
		tagged = taggedWithEvery(index, request.Tags)
	}
	indexed := make([]indexedEntity, 0, len(index.Entities))
	for i := range index.Entities {
		entity := &index.Entities[i]
		if types != nil && !types[entity.Type] {
			continue
		}
		if tagged != nil && !tagged[entity.ID] {
			continue
		}
		indexed = append(indexed, indexedEntity{
			entity: entity,
			words:  [4][]string{wordSet(entity.ID), nameWords(entity), wordSet(entity.ConfigPath), wordSet(entity.Description)},
			claims: claimsBySubject[entity.ID],
			parts:  partClaims[entity.ID],
			text:   textOf(entity, hashes, request.Words),
		})
	}

	// A term that most entities contain tells them apart less than one that few contain.
	rarity := make([]float64, len(terms))
	textRarity := make([]float64, len(terms))
	for i, term := range terms {
		containing := 0
	entities:
		for _, entry := range indexed {
			for _, words := range entry.words {
				if quality, _, _ := bestIn(term, termLengths[i], words); quality > 0 {
					containing++
					continue entities
				}
			}
			// What the parts say does not count here: a word of a property is in the record of
			// the property, and counting it again for the whole would make it common.
			for _, claim := range entry.claims {
				if quality, _, _ := bestIn(term, termLengths[i], claim.words); quality > 0 {
					containing++
					continue entities
				}
			}
		}
		rarity[i] = jsmath.Log(1 + float64(len(indexed))/float64(1+containing))
		// A term found in the text behind the evidence alone is weighed by how many entities
		// it is found in, the texts counted too: a word every document says tells little
		// (ADR 0102).
		textTerms[i] = textTerms[i].without(func(word string) bool { return inRecords(word, indexed) })
		if len(textTerms[i].hashes) > 0 {
			inText := containing
			for _, entry := range indexed {
				if len(entry.text) > 0 {
					if quality, _, _ := bestInText(textTerms[i], entry.text); quality > 0 {
						inText++
					}
				}
			}
			textRarity[i] = jsmath.Log(1 + float64(len(indexed))/float64(1+inText))
		}
	}

	exact := jstext.ToLower(query)
	hits := []SearchHit{}
	// The score of each hit before an exact name is added to it.
	bases := []float64{}
	for _, entry := range indexed {
		var matched [7]bool
		claimIDs, partClaimIDs := []string{}, []string{}
		why := []Why{}
		score := 0.0
		termsFound := 0
		// Terms found in the text behind the evidence alone (ADR 0102): each counts half.
		textOnly := 0

		// The phrases of the query this entity answers: a word of a phrase counts only where the
		// phrase does.
		answers := map[string]bool{}
		for i, term := range terms {
			if !isPhrase[term] {
				continue
			}
			for _, words := range entry.words {
				if quality, _, _ := bestIn(term, termLengths[i], words); quality > 0 {
					answers[term] = true
				}
			}
			for _, claim := range append(append([]*indexedClaim{}, entry.claims...), entry.parts...) {
				if quality, _, _ := bestIn(term, termLengths[i], claim.words); quality > 0 {
					answers[term] = true
				}
			}
			if len(entry.text) > 0 {
				if quality, _, _ := bestInText(textTerms[i], entry.text); quality > 0 {
					answers[term] = true
				}
			}
		}
		bests := make([]float64, len(terms))
		reasons := make([]Why, len(terms))
		for i, term := range terms {
			if owner, owned := owners[term]; owned && !answers[owner] {
				continue
			}
			best := 0.0
			var reason Why
			consider := func(field int, quality float64, word, how string) {
				matched[field] = true
				if weighted := float64(quality * fieldWeight[fieldOrder[field]]); weighted > best {
					best = weighted
					reason = Why{Term: term, Field: fieldOrder[field], Word: word, Match: how}
				}
			}
			// The fields in the order id, name, configPath, description.
			for field, words := range entry.words {
				if quality, word, how := bestIn(term, termLengths[i], words); quality > 0 {
					consider(field, quality, word, how)
				}
			}
			for _, group := range []struct {
				field  int
				claims []*indexedClaim
				ids    *[]string
			}{{4, entry.claims, &claimIDs}, {5, entry.parts, &partClaimIDs}} {
				for _, claim := range group.claims {
					quality, word, how := bestIn(term, termLengths[i], claim.words)
					if quality == 0 {
						continue
					}
					consider(group.field, quality, word, how)
					listed := false
					for _, id := range *group.ids {
						listed = listed || id == claim.id
					}
					if !listed && len(*group.ids) < maxClaimsPerHit {
						*group.ids = append(*group.ids, claim.id)
					}
				}
			}
			// What the text behind the evidence says, read last and weighed least (ADR 0102).
			if len(entry.text) > 0 {
				if quality, word, how := bestInText(textTerms[i], entry.text); quality > 0 {
					consider(textField, quality, word, how)
				}
			}
			bests[i], reasons[i] = best, reason
		}
		wordsFound := map[string]bool{}
		for i, term := range terms {
			if owner, owned := owners[term]; owned && bests[i] > 0 {
				wordsFound[owner] = true
			}
		}
		for i, term := range terms {
			if bests[i] > 0 {
				why = append(why, reasons[i])
			}
			if owner, owned := owners[term]; owned {
				// A word of a phrase is scored with the phrase. It is found when it was, or, when
				// none of the words of the phrase was, when the phrase was: a word of the other
				// language or a type stands for all of them.
				if bests[i] > 0 || (answers[owner] && !wordsFound[owner]) {
					termsFound++
				}
				if bests[i] > 0 && reasons[i].Field == "text" {
					textOnly++
				}
				continue
			}
			// Each product is rounded before it is added, as the reference's arithmetic did.
			weight := rarity[i]
			if bests[i] > 0 && reasons[i].Field == "text" {
				weight = textRarity[i]
			}
			contribution := float64(bests[i] * weight)
			if answers[term] {
				// A phrase counts once: as well as its words answered it, or as well as it did.
				ofWords := 0.0
				for j, other := range terms {
					if owners[other] == term {
						ofWords += float64(bests[j] * rarity[j])
					}
				}
				contribution = max(contribution, ofWords)
			}
			if bests[i] > 0 {
				termsFound++
				if reasons[i].Field == "text" {
					textOnly++
				}
			}
			score += contribution
		}
		if termsFound == 0 {
			continue
		}

		// An entity that answers every term outranks one that answers a part of the query well;
		// a term only the text behind its evidence holds is half an answer (ADR 0102).
		found := float64(termsFound)
		if textOnly > 0 {
			found -= float64(textOnly) / 2
		}
		score = float64(score * (found / float64(len(terms))))
		if request.ForReader {
			score = float64(score * kindWeight(entry.entity))
		}
		bases = append(bases, score)
		if jstext.ToLower(entry.entity.ID) == exact || jstext.ToLower(entry.entity.Name) == exact {
			score += 1000
		}
		hit := SearchHit{Entity: entry.entity, Score: jsmath.Round(float64(score*1000)) / 1000, Matched: []string{}, ClaimIDs: claimIDs, PartClaimIDs: partClaimIDs, Why: why}
		// Of hits that count the same for a reader, what is of the kind a term names comes before
		// what only names it, such as a setting that holds its ID (the seventh interviews).
		if request.ForReader {
			for i, term := range terms {
				if quality, _, _ := bestIn(term, termLengths[i], typeWords(entry.entity)); quality > 0 {
					hit.named = true
					break
				}
			}
		}
		for field, found := range matched {
			if found {
				hit.Matched = append(hit.Matched, fieldOrder[field])
			}
		}
		hits = append(hits, hit)
	}

	// A hit far below the best is left out: it matched a word of the query, not what the query
	// asks for (ADR 0074). Compare the printed millesimal scores: Math.log vs jsmath.Log can
	// differ by 1 ULP across architectures (ADR 0010), which otherwise drops a hit that sits
	// exactly on the weak-share boundary.
	best := 0.0
	for _, base := range bases {
		best = max(best, base)
	}
	threshold := jsmath.Round(best * weakHit * 1000)
	kept := hits[:0]
	for i, hit := range hits {
		if jsmath.Round(bases[i]*1000) >= threshold {
			kept = append(kept, hit)
		}
	}
	hits = kept

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		if hits[i].named != hits[j].named {
			return hits[i].named
		}
		return jstext.Less(hits[i].Entity.ID, hits[j].Entity.ID)
	})
	total := len(hits)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return &SearchResult{Query: query, Terms: terms, Hits: hits, Total: total}, nil
}

// JSON returns what the search found as a JSON object.
func (r *SearchResult) JSON() any {
	hits := make([]any, len(r.Hits))
	for i, hit := range r.Hits {
		hits[i] = jsonx.Object{
			{Key: "id", Value: hit.Entity.ID},
			{Key: "type", Value: hit.Entity.Type},
			{Key: "name", Value: hit.Entity.Name},
			{Key: "description", Value: hit.Entity.Description},
			{Key: "status", Value: hit.Entity.Status},
			{Key: "score", Value: hit.Score},
			{Key: "matched", Value: hit.Matched},
			{Key: "claimIds", Value: hit.ClaimIDs},
			{Key: "partClaimIds", Value: hit.PartClaimIDs},
			{Key: "why", Value: WhyJSON(hit.Why)},
		}
	}
	return jsonx.Object{{Key: "query", Value: r.Query}, {Key: "terms", Value: r.Terms}, {Key: "total", Value: r.Total}, {Key: "hits", Value: hits}}
}

// WhyJSON returns where each term was found, as JSON.
func WhyJSON(reasons []Why) []any {
	out := make([]any, len(reasons))
	for i, reason := range reasons {
		out[i] = jsonx.Object{{Key: "term", Value: reason.Term}, {Key: "field", Value: reason.Field}, {Key: "word", Value: reason.Word}, {Key: "match", Value: reason.Match}}
	}
	return out
}
