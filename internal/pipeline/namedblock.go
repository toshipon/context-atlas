package pipeline

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// The default of what a block declares under a name that suggests a secret stands on another line
// than the name, so no rule that goes by a word near a value finds it: a variable of Terraform, a
// parameter of a template in JSON or in YAML. What opens such a block, and where a default is given.
var (
	namedBlock     = jstext.MustCompile(`(?:`+SecretWordsPattern+`)[\w-]*["']?\s*:?\s*\{`, "gi")
	namedYAMLBlock = regexp.MustCompile(`(?im)^([ \t]*)["']?[\w-]*(?:` + SecretWordsPattern + `)[\w-]*["']?:[ \t]*(?:#.*)?\r?$`)
	defaultGiven   = regexp.MustCompile(`(?i)(?:^|[\s{,])["']?default["']?[ \t]*[=:][ \t]*`)
	yamlDefault    = regexp.MustCompile(`(?i)^[ \t]*["']?default["']?:[ \t]*`)
	heredocOpened  = regexp.MustCompile(`^<<-?[ \t]*([A-Za-z_]\w*)[^\n]*\n`)
	yamlBlockText  = regexp.MustCompile(`^[|>][-+0-9]*[ \t]*(?:#.*)?$`)
	// A default that names what is given elsewhere, whole: a reference of Terraform, a function of
	// CloudFormation, an ARN, an address or a path from a root. Any other `/` or `!` is of a value.
	givenElsewhere = regexp.MustCompile(`^(?:(?:var|data|local|module|each|self)\.[\w.-]+|\$\{[^}]*\}|!(?:Ref|Sub|GetAtt|ImportValue|FindInMap|Select|Join|If)|arn:[\w:/.*-]+|\.{0,2}/[\w./-]+)$`)
	aWord          = regexp.MustCompile(`[^\s"',;{}()\[\]]{6,}`)
)

// namedDefaults is where the defaults of such blocks stand in a text. It reads no language whole: it
// takes what stands after `default` within the block, and rather too much than too little.
func namedDefaults(text string) [][2]int {
	if !SecretWord.MatchString(text) {
		return nil
	}
	var spans [][2]int
	words := func(start, end int) {
		for _, found := range aWord.FindAllStringIndex(text[start:end], -1) {
			spans = append(spans, [2]int{start + found[0], start + found[1]})
		}
	}
	reached := 0
	for _, opened := range namedBlock.FindAllStringIndex(text, -1) {
		if opened[0] < reached {
			continue
		}
		reached = blockEnd(text, opened[1]-1)
		block := text[opened[1]:reached]
		for _, given := range defaultGiven.FindAllStringIndex(block, -1) {
			start := opened[1] + given[1]
			words(start, valueEnd(text, start, reached))
		}
	}
	for _, opened := range namedYAMLBlock.FindAllStringSubmatchIndex(text, -1) {
		outside := opened[3] - opened[2]
		// The indentation of a default whose text stands on the lines after it; -1 outside of one.
		given := -1
		for start := opened[1] + 1; start < len(text); {
			end := start + strings.IndexByte(text[start:]+"\n", '\n')
			line := text[start:end]
			indent := len(line) - len(strings.TrimLeft(line, " \t"))
			if trimmed := strings.TrimSpace(line); trimmed != "" && trimmed[0] != '#' {
				if indent <= outside {
					break
				}
				if found := yamlDefault.FindStringIndex(line); given >= 0 && indent > given {
					words(start, end)
				} else if found != nil {
					given = -1
					if rest := strings.TrimSpace(line[found[1]:]); rest == "" || yamlBlockText.MatchString(rest) {
						given = indent
					} else {
						words(start+found[1], end)
					}
				} else {
					given = -1
				}
			}
			start = end + 1
		}
	}
	return spans
}

// blockEnd is where the block that opens with the brace or bracket at start ends, its last character
// left out: braces in a string and in a comment do not count. The end of the text when it does not.
func blockEnd(text string, start int) int {
	depth := 0
	for i := start; i < len(text); i++ {
		switch c := text[i]; {
		case c == '"':
			i = stringEnd(text, i)
		case c == '#' || c == '/' && strings.HasPrefix(text[i:], "//"):
			if next := strings.IndexByte(text[i:], '\n'); next >= 0 {
				i += next
			} else {
				return len(text)
			}
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(text)
}

// stringEnd is where the string that opens with the quote at start closes, or its line ends.
func stringEnd(text string, start int) int {
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"', '\n':
			return i
		}
	}
	return len(text)
}

// valueEnd is where the value that starts at start ends, within a block that ends at limit: a
// heredoc, a list or an object, a string, or what the line holds.
func valueEnd(text string, start, limit int) int {
	rest := text[start:limit]
	if opened := heredocOpened.FindStringSubmatchIndex(rest); opened != nil {
		closing := regexp.MustCompile(`(?m)^[ \t]*` + rest[opened[2]:opened[3]] + `[ \t]*\r?$`)
		if closed := closing.FindStringIndex(rest[opened[1]:]); closed != nil {
			return start + opened[1] + closed[0]
		}
		return limit
	}
	if strings.HasPrefix(rest, "{") || strings.HasPrefix(rest, "[") {
		return min(limit, blockEnd(text, start))
	}
	if strings.HasPrefix(rest, `"`) {
		return min(limit, stringEnd(text, start))
	}
	if line := strings.IndexByte(rest, '\n'); line >= 0 {
		return start + line
	}
	return limit
}
