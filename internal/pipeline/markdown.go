package pipeline

import (
	"strings"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// A reading of Markdown that is just enough to find headings, sections and paragraphs. It keeps
// to what a reader of the rendered page would see: code blocks and HTML comments are not text.

// Heading is one heading of a document.
type Heading struct {
	Level int
	Text  string
	// 1-based.
	Line int
}

// Outline is what a reader sees of a Markdown document.
type Outline struct {
	// The visible text of each line: empty inside a code block, and without HTML comments.
	Visible  []string
	Headings []Heading
}

var markdownPath = jstext.MustCompile(`\.(?:md|markdown)$`, "i")

// IsMarkdown reports whether a path names a Markdown file.
func IsMarkdown(path string) bool { return markdownPath.MatchString(path) }

var (
	openingFence = jstext.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$", "")
	closingFence = jstext.MustCompile("^ {0,3}(`{3,}|~{3,})\\s*$", "")
	indented     = jstext.MustCompile(`^(?: {4}|\t)`, "")
	listItem     = jstext.MustCompile(`^ {0,3}(?:[-*+]|\d{1,9}[.)])\s+`, "")
	headingLine  = jstext.MustCompile(`^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$`, "")
)

// stripComments removes HTML comments from one line. inComment says whether a comment was open
// when the line began. A comment marker inside an inline code span is text, not a comment.
func stripComments(line string, inComment bool) (string, bool) {
	if !inComment && !strings.Contains(line, "<!--") {
		return line, false
	}
	var text strings.Builder
	position := 0
	open := inComment
	for position < len(line) {
		switch {
		case open:
			end := strings.Index(line[position:], "-->")
			if end == -1 {
				return text.String(), true
			}
			position += end + 3
			open = false
		case strings.HasPrefix(line[position:], "<!--"):
			position += 4
			open = true
		case line[position] == '`':
			// An inline code span runs to the next run of exactly as many backticks.
			run := 1
			for position+run < len(line) && line[position+run] == '`' {
				run++
			}
			length := run
			rest := line[position+run:]
			for at := 0; at < len(rest); {
				if rest[at] != '`' {
					at++
					continue
				}
				closing := 1
				for at+closing < len(rest) && rest[at+closing] == '`' {
					closing++
				}
				if closing == run {
					length = run + at + run
					break
				}
				at += closing
			}
			text.WriteString(line[position : position+length])
			position += length
		default:
			text.WriteByte(line[position])
			position++
		}
	}
	return text.String(), open
}

type fence struct {
	character byte
	length    int
}

// opens returns the fence a line opens, if it opens one.
func opens(raw string) (fence, bool) {
	found := openingFence.FindStringSubmatch(raw)
	if found == nil {
		return fence{}, false
	}
	opening, info := found[1], found[2]
	// The info string of a backtick fence cannot hold a backtick; such a line is inline code.
	if opening[0] == '`' && strings.Contains(info, "`") {
		return fence{}, false
	}
	return fence{character: opening[0], length: len(opening)}, true
}

func (f fence) closedBy(raw string) bool {
	found := closingFence.FindStringSubmatch(raw)
	return found != nil && found[1][0] == f.character && len(found[1]) >= f.length
}

// ParseOutline reads a document. It is not a CommonMark parser. It follows the rules that
// decide whether a reader sees a line as text: fenced code (closed only by a fence of the same
// character, at least as long), code indented by four spaces after a blank line, and HTML
// comments.
func ParseOutline(content string) Outline {
	lines := strings.Split(content, "\n")
	outline := Outline{Visible: make([]string, 0, len(lines)), Headings: []Heading{}}
	var open *fence
	inComment := false
	inList := false
	const (
		blank = iota
		code
		prose
	)
	previous := blank

	for position, raw := range lines {
		if open != nil {
			if open.closedBy(raw) {
				open = nil
			}
			outline.Visible = append(outline.Visible, "")
			continue
		}
		if !inComment {
			if opened, ok := opens(raw); ok {
				open = &opened
				outline.Visible = append(outline.Visible, "")
				previous = prose
				continue
			}
			// Under a list item, indented text belongs to the item; elsewhere it is a code block.
			if indented.MatchString(raw) && !jstext.IsBlank(raw) && previous != prose && !inList {
				outline.Visible = append(outline.Visible, "")
				previous = code
				continue
			}
		}

		var text string
		text, inComment = stripComments(raw, inComment)
		outline.Visible = append(outline.Visible, text)
		if jstext.IsBlank(text) {
			// Blank lines do not end an indented code block; the next line decides.
			if previous != code {
				previous = blank
			}
			continue
		}
		if listItem.MatchString(text) {
			inList = true
		} else if !indented.MatchString(text) && previous != prose {
			inList = false
		}
		previous = prose

		if found := headingLine.FindStringSubmatch(text); found != nil && found[2] != "" {
			outline.Headings = append(outline.Headings, Heading{Level: len(found[1]), Text: found[2], Line: position + 1})
		}
	}
	return outline
}

func (o Outline) blankAt(line int) bool {
	return line < 1 || line > len(o.Visible) || jstext.IsBlank(o.Visible[line-1])
}

// SectionEnd returns the last line of a heading's section: before the next heading of its
// level or above.
func SectionEnd(outline Outline, heading Heading) int {
	end := len(outline.Visible)
	for _, other := range outline.Headings {
		if other.Line > heading.Line && other.Level <= heading.Level {
			end = other.Line - 1
			break
		}
	}
	for end > heading.Line && outline.blankAt(end) {
		end--
	}
	return end
}

// FirstParagraph returns the first paragraph among lines from..to (1-based, inclusive):
// consecutive visible lines that are not headings. skip leaves out lines that are not prose,
// such as metadata; it may be nil.
func FirstParagraph(outline Outline, from, to int, skip func(line string) bool) string {
	var paragraph []string
	for line := max(from, 1); line <= min(to, len(outline.Visible)); line++ {
		text := outline.Visible[line-1]
		stops := jstext.IsBlank(text) || headingLine.MatchString(text) || (skip != nil && skip(text))
		if stops && len(paragraph) > 0 {
			break
		}
		if !stops {
			paragraph = append(paragraph, jstext.Trim(text))
		}
	}
	return strings.Join(paragraph, " ")
}

// FirstSentence returns the text up to and including the first full stop, question mark or
// exclamation mark that ends a word, or the first Japanese one (。！？), which ends a sentence
// wherever it stands.
func FirstSentence(text string) string {
	if at := strings.IndexAny(text, "。！？"); at >= 0 {
		_, size := utf8.DecodeRuneInString(text[at:])
		if before := FirstSentence(text[:at]); before != text[:at] {
			return before
		}
		return text[:at+size]
	}
	for i := 0; i < len(text); i++ {
		if c := text[i]; c != '.' && c != '!' && c != '?' {
			continue
		}
		rest := text[i+1:]
		if rest == "" {
			return text
		}
		for _, next := range rest {
			if jstext.IsSpace(next) {
				return text[:i+1]
			}
			break
		}
	}
	return text
}

// WithoutComments returns the lines of a Markdown document without its HTML comments, one for
// one. Code stays: a reader sees it. For readers of documents that care about what is named,
// not about structure.
func WithoutComments(content string) []string {
	raws := strings.Split(content, "\n")
	lines := make([]string, 0, len(raws))
	var open *fence
	inComment := false
	for _, raw := range raws {
		if open != nil {
			if open.closedBy(raw) {
				open = nil
			}
			lines = append(lines, raw)
			continue
		}
		if !inComment {
			if opened, ok := opens(raw); ok {
				open = &opened
				lines = append(lines, raw)
				continue
			}
		}
		var text string
		text, inComment = stripComments(raw, inComment)
		lines = append(lines, text)
	}
	return lines
}
