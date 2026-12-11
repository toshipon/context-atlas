package pipeline

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// secretText is what a run knows of a document in whose text a secret was detected. No hash of
// the document, of a line or of a range that meets the secret is kept, nor one of a word of it:
// whoever knows the rest, or guesses at a short secret, could try values until one hashes to it
// (ADR 0189).
type secretText struct {
	// Where the secrets stand, in order; one may meet the next.
	spans [][2]int
	// The lines they stand on, from 1.
	lines map[int]bool
	// What was found, in lower case, and of it what is taken out of the records (givenSurely).
	values, given []string
	// Every way the text writes a value that was found, in the case it has there.
	written map[string]bool
}

// foundValue is where a value was found, and how sure the text is of it.
type foundValue struct {
	span [2]int
	sureness
}

// sureness says what is done where a document says a value again.
type sureness int

const (
	// A word near it made it one: it is hidden where it stands.
	nearWord sureness = iota
	// It is given as a secret: a line that says it again has no hash.
	givenOnce
	// And it is no word of a sentence or name of code: it is taken out of the records too.
	givenSurely
	// And what stands around it has the form of a secret, so that it is no name in a file of code.
	givenByForm
)

// secretIn looks for secrets in the text of a document, by the judgment of ReadsAsSecret: in the
// whole of it, for one that spans lines, and line by line; and for the default of what is declared
// under a name that suggests one (namedDefaults). A value that was found is one wherever the document
// says it again, in any case, also with no word near it (saidAgain). Nil when it holds none. What the path of the
// document holds is none: the index names the document by it, as the header of an item of a tracker
// or a drive does (`Key: …`).
func secretIn(text, path string) *secretText {
	// Across lines, what ends with a colon is the next name of a block (`Password:`, `  Type: …`).
	found := slices.DeleteFunc(secretValues(text, path), func(value foundValue) bool { return text[value.span[1]-1] == ':' })
	for _, span := range namedDefaults(text) {
		if !placeholder.MatchString(text[span[0]:span[1]]) && !givenElsewhere.MatchString(text[span[0]:span[1]]) {
			found = append(found, foundValue{span, surenessOfForm(text, path, span)})
		}
	}
	offset := 0
	for line := range strings.SplitSeq(text, "\n") {
		for _, value := range secretValues(line, path) {
			found = append(found, foundValue{[2]int{offset + value.span[0], offset + value.span[1]}, value.sureness})
		}
		offset += len(line) + 1
	}
	found = slices.DeleteFunc(found, func(value foundValue) bool { return strings.Contains(path, text[value.span[0]:value.span[1]]) })
	if len(found) == 0 {
		return nil
	}
	out := &secretText{lines: map[int]bool{}}
	values, again, given := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, value := range found {
		out.spans = append(out.spans, value.span)
		lower := lowerASCII(text[value.span[0]:value.span[1]])
		values[lower] = true
		if value.sureness >= givenOnce && !strings.Contains(lower, "\n") {
			again[lower] = true
		}
		// A name in code stands for a value (`token: accessToken`): the records hold the name itself.
		// In a file of settings or of prose the same is the value.
		if value.sureness >= givenSurely && !strings.Contains(lower, "\n") && !(value.sureness == givenSurely && codeFile.MatchString(path) && nameOfCode(text, value.span)) {
			given[lower] = true
		}
	}
	out.written = map[string]bool{}
	for value := range values {
		for _, span := range occurrences(lowerASCII(text), value) {
			out.written[text[span[0]:span[1]]] = true
		}
	}
	out.values, out.given = slices.Sorted(maps.Keys(values)), slices.Sorted(maps.Keys(given))
	out.spans = append(out.spans, saidAgain(text, out.values, again)...)
	spans := out.spans
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	line, position := 1, 0
	for _, span := range spans {
		line += strings.Count(text[position:span[0]], "\n")
		position = span[0]
		for n := range strings.Count(text[span[0]:span[1]], "\n") + 1 {
			out.lines[line+n] = true
		}
	}
	return out
}

// SecretLines are the lines of a document, from 1, that a detected secret stands on: those of which
// the index holds no hash. text is the whole of it.
func SecretLines(text, path string) map[int]bool {
	if found := secretIn(text, path); found != nil {
		return found.lines
	}
	return nil
}

// saidAgain is where a text repeats a value that was found in it, in any case: a linker hashes a word
// in lower case. A value of letters alone may be a word of prose, so it is looked for only when the
// text gives it as a secret, and only as a whole word.
func saidAgain(text string, values []string, given map[string]bool) [][2]int {
	var again [][2]int
	lower := lowerASCII(text)
	for _, value := range values {
		if !strings.Contains(value, "\n") && (valueLike(value) || given[value]) {
			again = append(again, saidIn(lower, value)...)
		}
	}
	return again
}

// saidIn is where a text says a value, both in lower case: one of letters alone as a whole word, one
// with a digit or a sign anywhere. It is the one judgment of that, for the lines and for the records.
func saidIn(text, value string) [][2]int {
	spans := occurrences(text, value)
	if valueLike(value) {
		return spans
	}
	return slices.DeleteFunc(spans, func(span [2]int) bool { return !wholeWord(text, span) })
}

func occurrences(text, value string) [][2]int {
	var out [][2]int
	for position := 0; ; {
		next := strings.Index(text[position:], value)
		if next < 0 {
			return out
		}
		out = append(out, [2]int{position + next, position + next + len(value)})
		position += next + len(value)
	}
}

// wholeWord says whether no letter of ASCII, digit or `_` runs on at either end of a span.
func wholeWord(text string, span [2]int) bool {
	return (span[0] == 0 || !wordCharacter(text[span[0]-1])) && (span[1] == len(text) || !wordCharacter(text[span[1]]))
}

// What stands before a value that is given: a word, in quotes or not, and what joins the two.
var givenBy = regexp.MustCompile("([^\\s\"'`=:：,;()\\[\\]{}<>|]+)[\"'`]?\\s*(=|:|：|(?i:\\bis\\b|\\bwas\\b|\\bto\\b))?[\\s\"'`]*$")

// surenessOf says how sure a text is that a value a rule found by a word near it is a secret. It is
// given right after a strong word of a login (`password correcthorse`, `パスワードは …`), surely so when
// something joins the two or the value ends what is said; and surely when it is assigned with `=` or
// `:` to a name with a word of SecretWords (`api_token = …`). A word that only follows a weak one ("the
// token is withheld") is not given, and neither is an ordinary one. A name with its number may be one of
// the project ("the password of adr-0046"), which the records need.
func surenessOf(text, path string, span [2]int) sureness {
	// `AWS::SecretsManager::Secret`: what follows two colons goes on a name.
	if text[span[0]] == ':' {
		return nearWord
	}
	before := givenBy.FindStringSubmatch(text[max(0, span[0]-200):span[0]])
	if before == nil {
		return nearWord
	}
	word, joint := before[1], strings.ToLower(before[2])
	strong, named := credentialStrength(word) == 2, SecretWord.MatchString(word)
	// A value with a digit or a sign is no word of a sentence, so what a sentence joins it with is
	// enough ("the token is …", "set the secret to …"); one of letters may go on the sentence.
	signed := valueLike(text[span[0]:span[1]])
	assigned := joint == "=" || joint == ":" || joint == "："
	if ordinary(text, path, span, assigned && (strong || named)) {
		return nearWord
	}
	switch {
	case numberedName.MatchString(text[span[0]:span[1]]) && !assigned:
		return givenOnce
	case named && (assigned || signed && joint != ""), strong && (assigned || signed || joint == "is" || joint == "was" || word[len(word)-1] >= 0x80),
		strong && joint == "" && endsWhatIsSaid(text[span[1]:]):
		return givenSurely
	case strong:
		return givenOnce
	}
	return nearWord
}

// surenessOfForm is the sureness of a value that was found by its form or by where it stands.
func surenessOfForm(text, path string, span [2]int) sureness {
	if ordinary(text, path, span, true) {
		return nearWord
	}
	return givenSurely
}

var numberedName = regexp.MustCompile(`^[A-Za-z]+[-_][0-9]+$`)

// endsWhatIsSaid says whether nothing of a sentence follows a value: "a password opens it" has no
// value, and `password correcthorse.` has one.
func endsWhatIsSaid(rest string) bool {
	rest = strings.TrimLeft(rest, " \t\"'`)")
	return rest == "" || strings.ContainsRune("\r\n.,;|", rune(rest[0]))
}

// The words that follow a name in code and in a schema, and say what kind of value it has or how it
// stands (`password: string`), and those that go on a sentence ("a password without digits"). One is
// hidden where it stands after a word of a login, and nowhere else.
var ordinaryWords = []string{
	"string", "strings", "number", "integer", "boolean", "object", "unknown", "undefined", "nothing", "readonly",
	"required", "optional", "default", "disabled", "enabled", "missing", "another", "withheld", "redacted", "refused", "detected",
	"without", "before", "between", "through", "because", "should", "cannot", "either", "neither", "during", "itself",
}

// ordinary says whether the value at a span is a word of code or prose and no value: one of
// ordinaryWords, a tag of a template, what is called (`token = append(`), or what names something else
// (notAValue), but for words joined by `_` alone, which a password may be as well as a name. What is
// assigned to a name for a secret is a value also when it has the form of an ID or of a name with dots,
// unless it is an expression of code.
func ordinary(text, path string, span [2]int, assigned bool) bool {
	value := text[span[0]:span[1]]
	quoted := span[0] > 0 && strings.ContainsRune("\"'`", rune(text[span[0]-1]))
	expression := codeFile.MatchString(path) && !quoted
	switch {
	case slices.Contains(ordinaryWords, strings.ToLower(value)):
		return true
	case notAValue.MatchString(value):
		return value[0] == '!' || (!assigned || expression) && (strings.Contains(value, ".") || !strings.Contains(value, "_"))
	}
	called := span[1] < len(text) && text[span[1]] == '('
	return called && (expression || !strings.HasSuffix(strings.TrimRight(text[:span[0]], " \t"), ":"))
}

// The files in which a word without quotes is a name and no value.
var codeFile = regexp.MustCompile(`(?i)\.(?:[cm]?[jt]sx?|go|py|rb|java|kts?|swift|cs|php|rs|scala|dart|c|h|cc|cpp|hpp|tf|hcl|vue|svelte)$`)

var codeName = regexp.MustCompile(`^[A-Za-z_]\w*(?:[a-z][A-Z]|_)\w*$|[()\[\]{}]`)

// nameOfCode says whether a value is written as code writes a name or what it works out: of several
// words run together, or with brackets in it, and with no quote before it.
func nameOfCode(text string, span [2]int) bool {
	return codeName.MatchString(text[span[0]:span[1]]) && (span[0] == 0 || !strings.ContainsRune("\"'`", rune(text[span[0]-1])))
}

// withoutGiven is a text of a record with every secret its document gives replaced by the marker of
// the scan, also where no word is near it, as in a heading. A text of which the scan leaves none of
// them is left to it (RedactSecrets): it says what it found.
func (s *secretText) withoutGiven(text string) string {
	out := s.takenOut(text)
	if out == text {
		return text
	}
	scanned, rules := RedactText(text)
	if ReadsAsSecret(scanned) || byProse(rules) || s.takenOut(scanned) == scanned {
		return text
	}
	return out
}

// takenOut is a text with every secret its document gives replaced, whatever else it holds.
func (s *secretText) takenOut(text string) string {
	if s == nil || len(s.given) == 0 || text == "" {
		return text
	}
	// Two values may meet, one found in part and whole: what is replaced is their union.
	lower := lowerASCII(text)
	var spans [][2]int
	for _, value := range s.given {
		spans = append(spans, saidIn(lower, value)...)
		if left := leftByCut(lower, value); left >= 0 {
			spans = append(spans, [2]int{left, len(lower) - len(cutMark)})
		}
	}
	slices.SortFunc(spans, func(a, b [2]int) int { return a[0] - b[0] })
	var out strings.Builder
	position := 0
	for i := 0; i < len(spans); {
		start, end := spans[i][0], spans[i][1]
		for i++; i < len(spans) && spans[i][0] <= end; i++ {
			end = max(end, spans[i][1])
		}
		out.WriteString(text[position:start] + redactedMarker)
		position = end
	}
	out.WriteString(text[position:])
	// The marker can be longer than what it replaces; the limit of a field still holds.
	return jstext.Slice16(out.String(), jstext.Len16(text))
}

// lowerASCII is a text of the same length with its ASCII letters in lower case.
func lowerASCII(text string) string {
	out := []byte(text)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c | 0x20
		}
	}
	return string(out)
}

// masked is the text with every letter and digit of its secrets replaced by another.
func (s *secretText) masked(text string) string {
	var out strings.Builder
	position := 0
	for _, span := range s.spans {
		start := max(span[0], position)
		if span[1] <= position {
			continue
		}
		out.WriteString(text[position:start])
		out.WriteString(strings.Map(maskRune, text[start:span[1]]))
		position = span[1]
	}
	return out.String() + text[position:]
}

// maskRune is another letter for a letter and another digit for a digit, so that no word of a
// secret is what it was, and what reads the text still reads its form.
func maskRune(r rune) rune {
	switch {
	case r == 'x':
		return 'y'
	case r == '1':
		return '2'
	case unicode.IsDigit(r):
		return '1'
	case unicode.IsLetter(r):
		return 'x'
	}
	return r
}

// hashOf is the hash of a range of lines of a text as evidence states it, or empty when a secret
// stands on one of them. s is what secretIn says of the text.
func (s *secretText) hashOf(text string, lines *core.Lines) string {
	if s != nil {
		if lines == nil {
			return ""
		}
		for line := range s.lines {
			if line >= lines.Start && line <= lines.End {
				return ""
			}
		}
	}
	return core.ContentHashOf(core.SelectLines(text, lines))
}

// A hash as a linker keeps one: of a text, whole, or of a name or a word, its first 64 bits; and a
// number, which one keeps as it is.
var keptHash = regexp.MustCompile(`^(?:sha256:[0-9a-f]{64}|[0-9a-f]{16}|[0-9][0-9.,]*)$`)

// cutMark ends a text that was cut to its limit (SafeText).
const cutMark = "…"

// minLeftByCut is how much of a value a cut must leave for what is left to be taken for it.
const minLeftByCut = 4

// leftByCut is where the beginning of a value stands at the end of a text that was cut, or -1: an
// extractor cuts a text before its document is known to give the secret that the cut goes through.
func leftByCut(text, value string) int {
	whole, cut := strings.CutSuffix(text, cutMark)
	if !cut {
		return -1
	}
	for length := min(len(value)-1, len(whole)); length >= minLeftByCut; length-- {
		start := len(whole) - length
		if strings.HasSuffix(whole, value[:length]) && (valueLike(value) || start == 0 || !wordCharacter(whole[start-1])) {
			return start
		}
	}
	return -1
}

// inID says whether an ID holds a secret the document gives, as IDs are written: in any case, and
// with any sign for another (RecordKey). What joins the words of an ID joins no word to a secret.
func (s *secretText) inID(id string) bool {
	if s == nil {
		return false
	}
	words := "-" + wordsOfID(id) + "-"
	return slices.ContainsFunc(s.given, func(value string) bool {
		plain := wordsOfID(value)
		// One whose signs are gone may be a word that others begin or end with.
		if strings.ContainsAny(plain, "0123456789") && len(plain) >= minSignedInID {
			return strings.Contains(words, plain)
		}
		return plain != "" && strings.Contains(words, "-"+plain+"-")
	})
}

// A value of which an ID shows fewer letters and digits than this is looked for as a whole word.
const minSignedInID = 6

// A fingerprint in an ID is made of the name as it was, with a secret in it too (RecordKey).
var fingerprintInID = regexp.MustCompile(`@[0-9a-f]{16}(?:[^0-9a-f]|$)`)

var betweenWords = regexp.MustCompile(`[^a-z0-9]+`)

func wordsOfID(id string) string {
	return strings.Trim(betweenWords.ReplaceAllString(lowerASCII(id), "-"), "-")
}

// withoutHashesOfSecrets empties in what a linker worked out of a text every hash, and every number,
// that it does not work out of the text with its secrets masked too: that is a hash of a secret, or
// of a text one stands in, or a secret of digits alone. The hash of a value that was found is emptied
// also when the masked text gives it, where an ordinary word is one. The run puts in the hash of a
// line that lacks one (see validate). Of any other text the secrets the document gives are taken out.
func (s *secretText) withoutHashesOfSecrets(worked, ofMasked any) any {
	clean := map[string]bool{}
	var visit func(value any, leaf func(string) string) any
	visit = func(value any, leaf func(string) string) any {
		switch v := value.(type) {
		case string:
			return leaf(v)
		case []any:
			out := make([]any, len(v))
			for i, element := range v {
				out[i] = visit(element, leaf)
			}
			return out
		case jsonx.Object:
			out := make(jsonx.Object, len(v))
			for i, member := range v {
				out[i] = jsonx.Member{Key: member.Key, Value: visit(member.Value, leaf)}
			}
			return out
		}
		return value
	}
	visit(ofMasked, func(text string) string { clean[text] = true; return text })
	hashed := slices.Collect(maps.Keys(s.written))
	for _, value := range s.values {
		hashed = append(hashed, hashedForms(value)...)
	}
	for _, form := range hashed {
		delete(clean, core.ContentHashOf(form))
		delete(clean, keyHash(form))
	}
	return visit(worked, func(text string) string {
		if !keptHash.MatchString(text) {
			return s.withoutGiven(text)
		}
		if !clean[text] {
			return ""
		}
		return text
	})
}

var asciiWords = regexp.MustCompile(`[a-z][a-z0-9]*`)

// hashedForms are the forms in which linkers hash a value in lower case: as it is, without a final
// s, and its words run together.
func hashedForms(value string) []string {
	return []string{value, strings.TrimSuffix(value, "s"), strings.Join(asciiWords.FindAllString(value, -1), "")}
}

// givenSecrets are what the documents behind a record give as secrets: those of one document for what
// an extractor made, those of every document a record cites for what a linker did.
type givenSecrets []*secretText

func (g givenSecrets) takenOut(text string) string {
	for _, secret := range g {
		text = secret.takenOut(text)
	}
	return text
}

func (g givenSecrets) withoutGiven(text string) string {
	for _, secret := range g {
		text = secret.withoutGiven(text)
	}
	return text
}

// withoutGivenSecrets is what an extractor or a linker made without the secrets the documents behind
// each record give: taken out of every text of it, and no record that has one in an ID, which
// cannot be rewritten. behind says what those are, by the evidence of a record; dropped is called for
// each record that is left out.
func withoutGivenSecrets(raw core.ExtractionResult, behind func(evidenceIDs []string) givenSecrets, dropped func()) core.ExtractionResult {
	var out core.ExtractionResult
	// made is the text an ID may have been made of.
	named := func(secrets givenSecrets, made string, ids ...string) bool {
		for _, id := range ids {
			// One of a known form is left to the scan, which says where it was.
			form, _ := RedactIdentifier(id)
			shows := slices.ContainsFunc(secrets, func(secret *secretText) bool { return secret.inID(id) })
			if form == id && (shows || fingerprintInID.MatchString(id) && secrets.takenOut(made) != made) {
				dropped()
				return true
			}
		}
		return false
	}
	for _, record := range raw.Evidence {
		record.Summary = behind([]string{record.ID}).withoutGiven(record.Summary)
		out.Evidence = append(out.Evidence, record)
	}
	for _, record := range raw.Entities {
		if secrets := behind(record.EvidenceIDs); !named(secrets, record.Name, record.ID) {
			record.Name, record.Description = secrets.withoutGiven(record.Name), secrets.withoutGiven(record.Description)
			record.ConfigPath = secrets.takenOut(record.ConfigPath)
			out.Entities = append(out.Entities, record)
		}
	}
	for _, record := range raw.Relationships {
		if !named(behind(record.EvidenceIDs), "", record.ID, record.From, record.To) {
			out.Relationships = append(out.Relationships, record)
		}
	}
	for _, record := range raw.Claims {
		if secrets := behind(record.EvidenceIDs); !named(secrets, record.Statement, append([]string{record.ID}, record.SubjectIDs...)...) {
			record.Statement = secrets.withoutGiven(record.Statement)
			out.Claims = append(out.Claims, record)
		}
	}
	return out
}
