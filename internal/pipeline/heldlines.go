package pipeline

import (
	"regexp"
	"slices"
	"strings"
)

// HeldLine is a line of a text read behind evidence that is neither quoted nor sent (ADR 0099,
// decision 9), and why: a line that suggests a secret, or one to look at first (Review).
type HeldLine struct {
	// From 1.
	Line int
	// True for a line that no rule takes for a secret but that is near a word of one, next to a
	// line held for one, or a value alone on the lines after such a line.
	Review bool
	// The word or the rule the line was held for, as a reader is told it; never the value. Empty
	// for a line held for the line it follows or is next to.
	Word string
}

// HeldLines is the one judgment of the lines of a text read behind evidence (ADR 0099, decision
// 9). What ask sends leaves every one of these lines out; every output that quotes a text or sends
// it whole (context --evidence-text, the explorer and export with evidence text, the tools of atlas
// mcp, summarize) withholds a text that has one that may give a value (WithholdsText), and the words
// kept for search are not kept of it.
//
//   - A line that suggests a secret: it reads as one (a known form, a word and a value), or it holds
//     a word of SecretWords as a word of prose. A word that is a part of a name of code (askSecret,
//     secretscan, db_password) on a line that gives no value is no reason.
//   - A line to look at first: one that holds a word near which the scan looks for a secret (but
//     the words of a person, and as a word of prose), or that is next to a line that suggests one.
//   - The lines after either that hold a value alone (a few words of letters and digits, no sign),
//     as a value given on the lines after the line that says what it is.
//   - Every line a secret of a known form spans (the lines of a key in PEM).
func HeldLines(text string) []HeldLine {
	lines := strings.Split(text, "\n")
	held := make([]*HeldLine, len(lines))
	for n, line := range lines {
		if word, found := secretWordOf(line); found {
			held[n] = &HeldLine{Line: n + 1, Word: word}
		}
	}
	starts := make([]int, len(lines))
	for n, position := 1, 0; n < len(lines); n++ {
		position += len(lines[n-1]) + 1
		starts[n] = position
	}
	lineAt := func(offset int) int {
		n, _ := slices.BinarySearch(starts, offset+1)
		return n - 1
	}
	for _, found := range ruleMatches(text) {
		for n := lineAt(found.from); n <= lineAt(max(found.from, found.to-1)); n++ {
			if held[n] == nil {
				held[n] = &HeldLine{Line: n + 1, Word: found.rule.id}
			}
		}
	}
	secret := func(n int) bool { return n >= 0 && n < len(lines) && held[n] != nil && !held[n].Review }
	for n, line := range lines {
		if held[n] != nil || strings.TrimSpace(line) == "" {
			continue
		}
		if word := nearWordOf(line); word != "" {
			held[n] = &HeldLine{Line: n + 1, Review: true, Word: word}
		} else if secret(n-1) || secret(n+1) {
			held[n] = &HeldLine{Line: n + 1, Review: true}
		}
	}
	// A value alone on the lines after a line held for a word: "社外秘のキーは次の通り。" and the key on
	// the next line.
	for n := 1; n < len(lines); n++ {
		if held[n] == nil && held[n-1] != nil && valueAlone(lines[n]) {
			held[n] = &HeldLine{Line: n + 1, Review: true}
		}
	}
	var out []HeldLine
	for _, line := range held {
		if line != nil {
			out = append(out, *line)
		}
	}
	return out
}

// WithholdsText says whether a text read behind evidence has a line HeldLines holds that may give a
// value: one that suggests a secret, one next to it, or a value alone after a word. Such a text is
// never quoted, never sent whole and keeps no words for search. A line held only for a word near
// it, which gives no value ("the login screen"), is left out of what ask sends and does not withhold
// the text.
func WithholdsText(text string) bool {
	for _, line := range HeldLines(text) {
		if !line.Review || line.Word == "" {
			return true
		}
	}
	return false
}

// secretWordOf says whether a line suggests a secret, and by which word or rule.
func secretWordOf(line string) (string, bool) {
	if found := findSecrets(line); len(found) > 0 {
		return found[0].rule, true
	}
	matches := SecretWord.FindAllStringIndex(line, -1)
	if matches == nil {
		return "", false
	}
	if ReadsAsSecret(line) {
		return canonicalWord(line[matches[0][0]:matches[0][1]]), true
	}
	names := make([][2]int, 0, len(matches))
	for _, match := range matches {
		name, isName := nameAround(line, match[0], match[1])
		if !isName {
			return canonicalWord(line[match[0]:match[1]]), true
		}
		names = append(names, name)
	}
	// Names of code alone are no reason; a value next to them is (`"DbPassword", "ParameterValue":
	// "…"`).
	if givesValue(line, names) {
		return canonicalWord(line[matches[0][0]:matches[0][1]]), true
	}
	return "", false
}

// canonicalWord is a word of SecretWords as the list writes it: `API-Key` is `api_key`.
func canonicalWord(matched string) string {
	lower := strings.ToLower(matched)
	for _, word := range SecretWords {
		if strings.ReplaceAll(word, "_", "") == strings.NewReplacer("_", "", "-", "").Replace(lower) {
			return word
		}
	}
	return lower
}

// nameAround says whether a word found at [start, end) of a line is a part of a name of code
// (askSecret, secretscan, db_password, pipeline.SecretWords), and where the name is: the name is
// more than the word, written in letters, `_`, `-` or `.`. A word alone, in quotes or plural, is
// prose, and a name that holds a digit is taken for a value.
func nameAround(line string, start, end int) ([2]int, bool) {
	nameRune := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '-' || b == '.'
	}
	from, to := start, end
	for from > 0 && nameRune(line[from-1]) {
		from--
	}
	for to < len(line) && nameRune(line[to]) {
		to++
	}
	name := strings.TrimRight(line[from:to], ".-")
	word := line[start:end]
	rest := strings.ToLower(strings.TrimPrefix(name, word))
	// A digit joined to the word makes a value of it (`Secret2024`, `db_password_2024`), not a name:
	// the judgment fails closed.
	if strings.ContainsAny(name, "0123456789") {
		return [2]int{from, to}, false
	}
	return [2]int{from, to}, len(name) > len(word) && !(strings.HasPrefix(name, word) && (rest == "s" || rest == "es"))
}

// A literal in quotes, and what follows `=` or `:`: where a line gives a value.
var (
	quotedLiteral = regexp.MustCompile(`"([^"]{6,})"|'([^']{6,})'`)
	assignedValue = regexp.MustCompile(`[=:]\s*([^\s"',;{}()\[\]]{6,})`)
	// What points elsewhere and gives no value: a reference of Terraform or CloudFormation, a path.
	pointsElsewhere = regexp.MustCompile(`^(?:var|data|local|module|each|self)\.|^\$\{|^!|^arn:|/`)
)

// givesValue says whether a line, but for the names given, gives a value: a literal in quotes of
// six characters or more, or a word after `=` or `:` that holds a digit or a sign, neither of which
// points elsewhere.
func givesValue(line string, names [][2]int) bool {
	rest := []byte(line)
	for _, name := range names {
		for i := name[0]; i < name[1]; i++ {
			rest[i] = ' '
		}
	}
	for _, found := range quotedLiteral.FindAllStringSubmatch(string(rest), -1) {
		literal := found[1] + found[2]
		if strings.TrimSpace(literal) != "" && !pointsElsewhere.MatchString(literal) {
			return true
		}
	}
	for _, found := range assignedValue.FindAllStringSubmatch(string(rest), -1) {
		if valueLike(found[1]) && !pointsElsewhere.MatchString(found[1]) {
			return true
		}
	}
	return false
}

// nearWordOf is the word near which the scan looks for a secret (credentialStrong, credentialWeak
// but the words of a person, nearWords) that a line holds as a word of prose, or "".
func nearWordOf(line string) string {
	tokens := strings.FieldsFunc(line, credentialSeparator)
	for i, token := range tokens {
		trimmed := strings.ToLower(strings.Trim(token, "\"'`()[]<>{}.;!?「」『』（）"))
		// A member of JSON named "key" or "id" names a record (`"key": "ORD-42"`), as in the scan.
		if token == `"key"` || token == `"id"` {
			continue
		}
		// A weak word written as the first of a proper name is part of the name (`Key Vault`).
		if i+1 < len(tokens) && properName(token, tokens[i+1]) && !slices.Contains(credentialStrong, trimmed) {
			continue
		}
		for _, word := range slices.Concat(credentialStrong, credentialWeak, nearWords) {
			if slices.Contains(personWords, word) {
				continue
			}
			if word[0] >= 0x80 {
				if strings.Contains(trimmed, word) {
					return word
				}
				continue
			}
			if trimmed == word || trimmed == word+"s" {
				return word
			}
		}
	}
	return ""
}

// properName says whether two words written with a capital each are a name, such as `Key Vault`.
func properName(word, next string) bool {
	capital := func(s string) bool {
		s = strings.TrimLeft(s, "\"'`(「")
		return s != "" && s[0] >= 'A' && s[0] <= 'Z'
	}
	return capital(word) && capital(next) && strings.ToLower(next) != next
}

// The words near which a line is looked at before it is sent that no rule of the scan goes by: a
// key said in Japanese.
var nearWords = []string{"キー"}

// valueAlone says whether a line holds a value alone: one to three words of letters and digits,
// with no sign (`Fh5Dg8`).
func valueAlone(line string) bool {
	words := strings.Fields(line)
	if len(words) == 0 || len(words) > 3 {
		return false
	}
	for _, word := range words {
		for _, r := range word {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
				return false
			}
		}
	}
	return true
}
