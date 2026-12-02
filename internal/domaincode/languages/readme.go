package languages

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Readme says what a directory is for by the first sentence of the first paragraph of its
// README after the title: not a heading, a list, a table, a fence, a quote, an image or a line
// of HTML (ADR 0065). A README comes before every other file of its directory.
type Readme struct{}

// AppliesTo reports whether a path is the README of its directory.
func (Readme) AppliesTo(path string) bool {
	return strings.EqualFold(path[strings.LastIndexByte(path, '/')+1:], "README.md")
}

// Rank puts a README first.
func (Readme) Rank(string) int { return 0 }

// From is how the claim names where its sentence comes from.
func (Readme) From() string { return "README" }

// Describe returns the first sentence of the first paragraph, and its lines.
func (Readme) Describe(content core.UntrustedText) (string, int, int, bool) {
	lines := strings.Split(string(content), "\n")
	fenced := false
	for at := 0; at < len(lines); at++ {
		line := strings.TrimSpace(lines[at])
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fenced = !fenced
			continue
		}
		if at+1 < len(lines) && underline(lines[at+1]) && line != "" {
			// A title or a heading underlined.
			at++
			continue
		}
		if fenced || line == "" || !prose(line) {
			continue
		}
		var words []string
		for end := at; end < len(lines); end++ {
			current := strings.TrimSpace(lines[end])
			if cut := strings.Index(current, "。"); cut >= 0 {
				words = append(words, current[:cut+len("。")])
				return strings.Join(words, " "), at + 1, end + 1, true
			}
			for _, word := range strings.Fields(current) {
				words = append(words, word)
				if strings.HasSuffix(word, ".") {
					return strings.Join(words, " "), at + 1, end + 1, true
				}
			}
			if end+1 == len(lines) || !prose(strings.TrimSpace(lines[end+1])) {
				return strings.Join(words, " "), at + 1, end + 1, true
			}
		}
	}
	return "", 0, 0, false
}

// prose says whether a line of Markdown is a line of a paragraph.
func prose(line string) bool {
	if line == "" || orderedItem.MatchString(line) {
		return false
	}
	for _, mark := range []string{"#", "-", "*", "+", "|", ">", "<", "![", "[!["} {
		if strings.HasPrefix(line, mark) {
			return false
		}
	}
	return true
}

// underline says whether a line underlines the one above it as a heading.
func underline(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed != "" && (strings.Trim(trimmed, "=") == "" || strings.Trim(trimmed, "-") == "")
}

var orderedItem = jstext.MustCompile(`^\d+[.)]\s`, "")
