package query

import (
	"slices"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Words of a question that ask rather than name what is asked about (ADR 0151): how many, what,
// which value; and the words of a value a question names (on, off).
var askingWords = func() map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.Fields("何 何秒 何分 何日 何時間 何件 何個 何回 何故 何処 理由 根拠 方法 場合 扱 意味 内容 教 " +
		"many much long kept set value values on off true false yes no please tell explain run runs use used uses work works mean means need needs happen happens") {
		out[word] = true
	}
	return out
}()

// topicUnits are the words of a question a record must hold to answer it (ADR 0151): its
// words as a search reads them (QuestionQuery), without those that carry no meaning, those that
// ask and a single character of Japanese. A word of Japanese that is not a phrase of the
// vocabulary is held when every pair of its characters is.
func topicUnits(question string) [][]string {
	var out [][]string
	for _, field := range strings.Fields(QuestionQuery(question)) {
		lower := jstext.ToLower(jstext.FoldWidth(field))
		for _, p := range piecesOf(lower) {
			if stopwords[p.text] || askingWords[p.text] {
				continue
			}
			if !p.unspaced {
				out = append(out, []string{p.text})
				continue
			}
			if len([]rune(p.text)) < 2 {
				continue
			}
			if concepts := concepts([]piece{p}); len(concepts) > 0 && conceptWord(concepts[0]) == p.text {
				out = append(out, []string{p.text})
				continue
			}
			out = append(out, wordsOf(p))
		}
	}
	return out
}

// topic is what a claim is compared with: the words of each part of a question that name what
// is asked (ADR 0151), and of each part, which words some record of the context holds.
type topic struct {
	parts   [][][]string
	context [][]bool
}

// topicOf is the topic of the question of a context.
func topicOf(found *GroundedContext) topic {
	var words []string
	for _, entity := range found.Entities {
		words = append(words, nameWords(entity)...)
		words = append(words, wordSet(entity.ID+" "+entity.Description)...)
	}
	for _, claim := range found.Claims {
		words = append(words, wordSet(claim.Statement)...)
	}
	out := topic{}
	for _, part := range QuestionParts(found.Question) {
		if units := topicUnits(part); len(units) > 0 {
			out.parts = append(out.parts, units)
			out.context = append(out.context, heldBy(units, words))
		}
	}
	return out
}

// answers says whether a confirmed claim answers the question (ADR 0151): for some part of it
// whose words some record of the context all holds, what the claim says, with the names, IDs,
// descriptions and types of what it is about, holds at least half of them. When a word of a
// part is held by no record of the context, what that part asks about is not in it. A question
// with no word that names what is asked is answered by any claim.
func (t topic) answers(claim *core.Claim, subjects []*core.Entity) bool {
	if len(t.parts) == 0 {
		return true
	}
	text := claim.Statement
	var words []string
	for _, entity := range subjects {
		text += " " + entity.ID + " " + entity.Description
		words = append(words, nameWords(entity)...)
	}
	words = append(words, wordSet(text)...)
	for i, units := range t.parts {
		if slices.Contains(t.context[i], false) {
			continue
		}
		count := 0
		for _, held := range heldBy(units, words) {
			if held {
				count++
			}
		}
		if 2*count >= len(units) {
			return true
		}
	}
	return false
}

// heldBy says which of the words of a question some words hold.
func heldBy(units [][]string, words []string) []bool {
	held := make([]bool, len(units))
	for i, unit := range units {
		held[i] = true
		for _, term := range unit {
			if quality, _, _ := bestIn(term, jstext.Len16(term), words); quality == 0 {
				held[i] = false
				break
			}
		}
	}
	return held
}

// QuestionWords are the words of a question that name what it asks, each with the words the
// vocabulary answers it by, in lower case (ADR 0161): what a line of a text that answers it holds.
// A word of Japanese that is not a phrase of the vocabulary is left out.
func QuestionWords(question string) []string {
	var out []string
	for _, unit := range topicUnits(question) {
		if len(unit) != 1 {
			continue
		}
		out = append(out, unit[0])
		for word := range related[unit[0]] {
			if !strings.ContainsAny(word, ":_") {
				out = append(out, word)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
