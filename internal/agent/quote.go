package agent

import (
	"strings"
)

// maxWholeQuote is the longest a quote is made by completing its sentence; a longer sentence is
// shown as the model quoted it.
const maxWholeQuote = 300

// wholeQuote is the quote of a citation completed to the sentence it is in, in the lines it
// cites (ADR 0074): a model copies a few words, and "A repository can" says nothing to a reader.
// The sentence is source text of those lines, so what is shown is still what they say. A quote
// that is not found as it is written there is left as it is.
func wholeQuote(citation Citation, excerpts []Excerpt) string {
	if citation.Quote == "" {
		return ""
	}
	var cited []string
	// The lines of the excerpt just before and just after those cited, when there are.
	before, after := "", ""
	for _, excerpt := range excerpts {
		if excerpt.EvidenceID != citation.EvidenceID {
			continue
		}
		for at, line := range excerpt.Lines {
			switch number := excerpt.Start + at; {
			case number >= citation.Start && number <= citation.End:
				cited = append(cited, strings.TrimSpace(line))
			case number == citation.Start-1:
				before = strings.TrimSpace(line)
			case number == citation.End+1:
				after = strings.TrimSpace(line)
			}
		}
	}
	// A heading, an item of a list and a blank line stand apart: a sentence does not run on
	// across them.
	text := ""
	for i, line := range cited {
		if i > 0 {
			if apart(cited[i-1]) || apart(line) {
				text += "\n"
			} else {
				text += " "
			}
		}
		text += line
	}
	at := strings.Index(text, citation.Quote)
	if at < 0 {
		return citation.Quote
	}
	start, begun := 0, false
	for i := at - 1; i >= 0; i-- {
		if mark := sentenceEnd(text, i); mark > 0 && i+mark <= at {
			start, begun = i+mark, true
			break
		}
	}
	end, ended := len(text), false
	for i := at + len(citation.Quote) - 1; i < len(text); i++ {
		if mark := sentenceEnd(text, i); mark > 0 {
			end, ended = i+mark, true
			break
		}
	}
	// The sentence began in the line before those cited, or runs on into the line after them:
	// what is shown is marked as cut, not ended where the lines end (ADR 0085).
	cutBefore := !begun && runsOn(before, cited[0])
	cutAfter := !ended && runsOn(cited[len(cited)-1], after)
	whole := strings.TrimSpace(text[start:end])
	if len([]rune(whole)) > maxWholeQuote {
		whole = citation.Quote
		cutBefore, cutAfter = !strings.HasPrefix(text[start:], citation.Quote), true
	}
	if cutBefore {
		whole = "…" + whole
	}
	if cutAfter && !strings.HasSuffix(whole, "…") {
		whole += "…"
	}
	return whole
}

// runsOn says whether a sentence of Markdown runs on from one line into the next: neither stands
// apart, and the first does not end a sentence.
func runsOn(line, next string) bool {
	if line == "" || next == "" || apart(line) || apart(next) {
		return false
	}
	for _, mark := range []string{"。", "！", "？"} {
		if strings.HasSuffix(line, mark) {
			return false
		}
	}
	return sentenceEnd(line, len(line)-1) == 0
}

// sentenceEnd is the length in bytes of the mark that ends a sentence at byte i, or 0: a full
// stop of Japanese, or a full stop, a question or an exclamation mark followed by a space or the
// end.
func sentenceEnd(text string, i int) int {
	if text[i] == '\n' {
		return 1
	}
	rest := text[i:]
	for _, mark := range []string{"。", "！", "？"} {
		if strings.HasPrefix(rest, mark) {
			return len(mark)
		}
	}
	switch text[i] {
	case '.', '!', '?':
		if i+1 == len(text) || text[i+1] == ' ' {
			return 1
		}
	}
	return 0
}

// apart says whether a line of Markdown stands apart from the lines next to it.
func apart(line string) bool {
	return line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "|")
}

// withWholeQuotes returns the sentences with each quote completed to its sentence.
func withWholeQuotes(sentences []Sentence, excerpts []Excerpt) []Sentence {
	out := make([]Sentence, len(sentences))
	for i, sentence := range sentences {
		citations := make([]Citation, len(sentence.Citations))
		for j, citation := range sentence.Citations {
			citation.Quote = wholeQuote(citation, excerpts)
			citations[j] = citation
		}
		sentence.Citations = citations
		out[i] = sentence
	}
	return out
}
