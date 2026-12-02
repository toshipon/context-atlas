package query

import (
	"strings"
	"unicode"
)

// QuestionQuery is what a question is searched by (ADR 0085): its words, without the kana that
// join them. Japanese writes a question without spaces, and every pair of its characters is a
// word of a search, so "をまたいで" would find any record that says "また". A phrase of the
// vocabulary is kept whole, kana and all (切り戻し). A question of kana only is searched as it
// is. A text with no Japanese is returned as it is.
func QuestionQuery(question string) string {
	characters := []rune(question)
	var words []string
	current := []rune{}
	flush := func() {
		if len(current) > 0 {
			words = append(words, string(current))
			current = current[:0]
		}
	}
	for at := 0; at < len(characters); {
		if length := phraseLengthAt(characters, at); length > 0 {
			flush()
			words = append(words, string(characters[at:at+length]))
			at += length
			continue
		}
		if r := characters[at]; joining(r) {
			flush()
		} else {
			current = append(current, r)
		}
		at++
	}
	flush()
	if len(words) == 0 {
		return question
	}
	return strings.Join(words, " ")
}

// phraseLengthAt is the length of the longest phrase of the vocabulary written without spaces
// that starts at a position, or 0.
func phraseLengthAt(characters []rune, at int) int {
	for _, candidate := range phrases {
		w := []rune(candidate.words[0])
		if len(candidate.words) == 1 && unspaced(w[0]) && at+len(w) <= len(characters) && string(characters[at:at+len(w)]) == candidate.words[0] {
			return len(w)
		}
	}
	return 0
}

// joining says whether a character joins the words of a question rather than being one: a
// space, hiragana, or a mark of Japanese punctuation.
func joining(r rune) bool {
	switch {
	case unicode.IsSpace(r),
		r >= 0x3041 && r <= 0x309F,                             // hiragana
		r >= 0x3000 && r <= 0x3004, r >= 0x3008 && r <= 0x303F, // 、。「」 and the like
		r == 0xFF01, r == 0xFF08, r == 0xFF09, r == 0xFF0C, r == 0xFF1A, r == 0xFF1F: // ！（），：？
		return true
	}
	return false
}

// Answered says how many of the words of a search's query a hit answers, and how many there
// are: a phrase of the vocabulary is one word, answered by itself or by a word it is written in
// (ADR 0085). A reader is offered a record as near a question only when it answers enough of
// it.
func Answered(result *SearchResult, hit SearchHit) (answered, asked int) {
	_, owners := queryTerms(result.Query)
	units := map[string]bool{}
	for _, term := range result.Terms {
		if owner, owned := owners[term]; owned {
			units[owner] = true
		} else {
			units[term] = true
		}
	}
	found := map[string]bool{}
	for _, why := range hit.Why {
		if owner, owned := owners[why.Term]; owned {
			found[owner] = true
		} else {
			found[why.Term] = true
		}
	}
	for unit := range found {
		if units[unit] {
			answered++
		}
	}
	return answered, len(units)
}

// QuestionParts are the parts of a question that asks several things (ADR 0151): it is cut
// where a comma, a semicolon, a question mark or a full stop of either language ends one. A
// question that asks one thing is one part.
func QuestionParts(question string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(question, func(r rune) bool {
		return strings.ContainsRune(",;?、，；？。", r)
	}) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return []string{question}
	}
	return out
}
