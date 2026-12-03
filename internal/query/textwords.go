package query

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// ---------------------------------------------------------------------------------------------
// The words of the text behind evidence (ADR 0102)
//
// Search reads what the records say. The text a piece of evidence points to is read once, when
// the index is written, into the words search would read in it, each kept as a short hash: a
// search can ask whether a text holds a word, and nothing of the text can be read back. They are
// kept by the content hash of the text, next to the index and never in it.
// ---------------------------------------------------------------------------------------------

// Words are the hashed words of texts, by the content hash of each text.
type Words map[string]map[string]bool

// wordHashBytes is how much of the SHA-256 of a word is kept: 48 bits, so that two words of a
// project share one with a chance of about one in ten million.
const wordHashBytes = 6

// WordHash is what is kept of a word.
func WordHash(word string) string {
	sum := sha256.Sum256([]byte(word))
	return base64.RawURLEncoding.EncodeToString(sum[:wordHashBytes])
}

// TextWords are the distinct words search reads in a text (tokenize), hashed, in order.
func TextWords(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, word := range tokenize(text) {
		if hash := WordHash(word); !seen[hash] {
			seen[hash] = true
			out = append(out, hash)
		}
	}
	slices.Sort(out)
	return out
}

// textOf are the sets of words of the texts an entity's evidence points to.
func textOf(entity *core.Entity, hashes map[string]string, words Words) []map[string]bool {
	var out []map[string]bool
	for _, id := range entity.EvidenceIDs {
		if set := words[hashes[id]]; set != nil {
			out = append(out, set)
		}
	}
	return out
}

// wholeTerms are the terms of a query that are words as written: a word of letters, a phrase of
// the vocabulary, or a whole stretch of a script written without spaces. Only these are asked of
// the text behind evidence: in the text of a whole document the pairs of characters a longer
// stretch is cut into are found everywhere, and say nothing (ADR 0102).
func wholeTerms(query string) map[string]bool {
	out := map[string]bool{}
	for _, p := range piecesOf(jstext.ToLower(jstext.FoldWidth(query))) {
		out[p.text] = true
	}
	for word := range isPhrase {
		out[word] = true
	}
	return out
}

// textTerm is a term of a query as the words of a text are asked for it: hashed once, the term,
// the words that answer it and its stems.
type textTerm struct {
	words, hashes, hows []string
	qualities           []float64
}

// textTermOf asks for the term itself (1), a word that answers it (`related`, 0.6) and a stem of
// it (0.5), in that order. The word said is the query's, as only the hashes of a text are known.
func textTermOf(term string) textTerm {
	var out textTerm
	add := func(word, how string, quality float64) {
		out.words = append(out.words, word)
		out.hashes = append(out.hashes, WordHash(word))
		out.hows = append(out.hows, how)
		out.qualities = append(out.qualities, quality)
	}
	add(term, "same", 1)
	others := make([]string, 0, len(related[term]))
	for word := range related[term] {
		others = append(others, word)
	}
	slices.SortFunc(others, jstext.Compare)
	for _, word := range others {
		add(word, "related", 0.6)
	}
	if !isPhrase[term] {
		units := []rune(term)
		for length := len(units) - 1; length > 0; length-- {
			stem := string(units[:length])
			if jstext.Len16(stem) < minStemLength {
				break
			}
			add(stem, "stem", 0.5)
		}
	}
	return out
}

// without is the term without the words it is asked by that leave out says: the text is asked
// only for what no record says (ADR 0102).
func (t textTerm) without(leaveOut func(word string) bool) textTerm {
	var out textTerm
	for i, word := range t.words {
		if !leaveOut(word) {
			out.words = append(out.words, word)
			out.hashes = append(out.hashes, t.hashes[i])
			out.hows = append(out.hows, t.hows[i])
			out.qualities = append(out.qualities, t.qualities[i])
		}
	}
	return out
}

// bestInText says how well the words of the texts answer a term, the word and how.
func bestInText(term textTerm, texts []map[string]bool) (float64, string, string) {
	for i, hash := range term.hashes {
		for _, set := range texts {
			if set[hash] {
				return term.qualities[i], term.words[i], term.hows[i]
			}
		}
	}
	return 0, "", ""
}

// SerializeWords is the text of the words file: each content hash with its hashed words, in
// order, a space between them.
func SerializeWords(words map[string][]string) string {
	keys := make([]string, 0, len(words))
	for key := range words {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := jsonx.Object{}
	for _, key := range keys {
		out = append(out, jsonx.Member{Key: key, Value: strings.Join(words[key], " ")})
	}
	return jsonx.Stringify(jsonx.Object{{Key: "version", Value: wordsVersion}, {Key: "words", Value: out}}, 0) + "\n"
}

// wordsVersion is the version of the words file. 2 since a text that holds a word that suggests
// a secret keeps no words (ADR 0099, amended): a file of an earlier version may hold the words of
// such a text, and is read as no words at all. 3 since a text with a line held by the judgment of
// ADR 0099, decision 9 (a word of a key, a value on the lines after its word) keeps none either.
const wordsVersion = 3

// ParseWords reads a words file. False when it is not one: it is then read as no words at all.
func ParseWords(text string) (map[string][]string, bool) {
	value, err := jsonx.Parse(text)
	object, isObject := value.(jsonx.Object)
	if err != nil || !isObject {
		return nil, false
	}
	if version, _ := object.Get("version"); version != float64(wordsVersion) {
		return nil, false
	}
	listed, _ := object.Get("words")
	byHash, isObject := listed.(jsonx.Object)
	if !isObject {
		return nil, false
	}
	out := make(map[string][]string, len(byHash))
	for _, member := range byHash {
		text, isText := member.Value.(string)
		if !isText {
			return nil, false
		}
		out[member.Key] = strings.Fields(text)
	}
	return out, true
}

// AsWords are the words of a words file as search asks them.
func AsWords(listed map[string][]string) Words {
	out := make(Words, len(listed))
	for key, words := range listed {
		set := make(map[string]bool, len(words))
		for _, word := range words {
			set[word] = true
		}
		out[key] = set
	}
	return out
}
