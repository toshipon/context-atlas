package pipeline

import (
	"regexp"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// Deterministic patterns for credentials. They catch well-known token formats and quoted values
// assigned to a secret-sounding name. They do not catch an unlabelled random string; ignore
// rules for files that hold secrets are the first line of defence, and this is the second.
type secretRule struct {
	id         string
	expression *regexp.Regexp
	// The capture group that holds the secret. Zero: the whole match is the secret.
	group int
}

// Values that stand for a secret without being one: a reference, an interpolation, a
// placeholder, or the marker this file writes. Each must be the whole value, in the case it is
// written in practice: text that merely starts like a reference, or `$Passw0rd`, is still a
// secret.
var placeholder = jstext.MustCompile(`^(?:\$\{[^}]*\}|\$[A-Z_][A-Z0-9_]*|(?:var|local|data|module)\.[\w.[\]"'-]+|<[^<>]*>|\*+|[xX]+|\[redacted\])$`, "")

var secretRules = []secretRule{
	{
		id:         "private-key-block",
		expression: jstext.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`, "g"),
	},
	{id: "aws-access-key-id", expression: jstext.MustCompile(`\b(?:AKIA|ASIA|AGPA|AIDA|AROA|ANPA)[0-9A-Z]{16}\b`, "g")},
	{id: "github-token", expression: jstext.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,255}|github_pat_[A-Za-z0-9_]{22,255})\b`, "g")},
	{id: "slack-token", expression: jstext.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`, "g")},
	{id: "stripe-key", expression: jstext.MustCompile(`\b[sr]k_(?:live|test)_[0-9A-Za-z]{16,}\b`, "g")},
	{id: "google-api-key", expression: jstext.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`, "g")},
	{id: "jwt", expression: jstext.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`, "g")},
	{id: "url-credentials", expression: jstext.MustCompile(`\b[a-z][a-z0-9+.-]*:\/\/[^\s/:@]+:([^\s/@]{3,})@`, "gi"), group: 1},
	{
		// A name and a value given as a pair, as in a list of environment variables.
		id:         "named-secret-pair",
		expression: jstext.MustCompile(`name["']?\s*[=:]\s*["'][^"'\n]*(?:`+SecretWordsPattern+`)[^"'\n]*["']\s*,?\s*["']?value["']?\s*[=:]\s*["']([^"'\n]{6,})["']`, "gi"),
		group:      1,
	},
	{
		// `NAME=value` as a shell or an env file writes it. Upper-case names only.
		id:         "env-secret",
		expression: jstext.MustCompile(`\b[A-Z0-9_]*(?:`+strings.ToUpper(SecretWordsPattern)+`)[A-Z0-9_]*=([^\s"'$][^\s"']{5,})`, "g"),
		group:      1,
	},
	{
		id:         "assigned-secret",
		expression: jstext.MustCompile(`(?:`+SecretWordsPattern+`)s?["']?\s*(?:=|:|\bis\b|\bto\b)\s*["']([^"'\s]{6,})["']`, "gi"),
		group:      1,
	},
}

const redactedMarker = "[redacted]"

type secretMatch struct {
	rule       string
	start, end int
}

// What every rule needs to be there, in lower case: a string that holds none of these holds
// no secret a rule could find, and most strings of an index hold none. Each rule is listed
// with what it cannot match without.
var secretMarks = []string{
	"-----begin",                                   // private-key-block
	"akia", "asia", "agpa", "aida", "aroa", "anpa", // aws-access-key-id
	"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", // github-token
	"xoxa-", "xoxb-", "xoxp-", "xoxr-", "xoxs-", // slack-token
	"sk_live_", "sk_test_", "rk_live_", "rk_test_", // stripe-key
	"aiza",                                                // google-api-key
	"eyj",                                                 // jwt
	"://",                                                 // url-credentials
	"pass", "pwd", "secret", "token", "key", "credential", // the three rules that go by a name
}

// marksByFirst lists the marks by their first byte.
var marksByFirst = func() (table [256][]string) {
	for _, mark := range secretMarks {
		table[mark[0]] = append(table[mark[0]], mark)
	}
	return table
}()

// mayHoldSecret is a cheap test that rules out most text before any pattern runs. It may say
// yes for text that holds no secret, and never says no for text that holds one: letters are
// compared without regard to case, which is at least what any rule allows.
func mayHoldSecret(text string) bool {
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'A' && c <= 'Z' {
			c |= 0x20
		}
		for _, mark := range marksByFirst[c] {
			if len(text)-i < len(mark) {
				continue
			}
			matched := true
			for j := 1; j < len(mark); j++ {
				d := text[i+j]
				if d >= 'A' && d <= 'Z' {
					d |= 0x20
				}
				if d != mark[j] {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
		}
	}
	return false
}

func findSecrets(text string) []secretMatch {
	if !mayHoldSecret(text) {
		return nil
	}
	var matches []secretMatch
	for _, rule := range secretRules {
		for _, found := range rule.expression.FindAllStringSubmatchIndex(text, -1) {
			start, end := found[2*rule.group], found[2*rule.group+1]
			if start < 0 {
				continue
			}
			if rule.group != 0 && placeholder.MatchString(text[start:end]) {
				continue
			}
			matches = append(matches, secretMatch{rule.id, start, end})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].start != matches[j].start {
			return matches[i].start < matches[j].start
		}
		return matches[i].end > matches[j].end
	})
	return matches
}

// secretSpans returns where secrets are in a text, each with the text around it that makes it
// recognizable (a name, quotes, the end of a URL's credentials): cut anywhere inside a span and
// the secret may no longer be found.
func secretSpans(text string) [][2]int {
	if !mayHoldSecret(text) {
		return nil
	}
	var spans [][2]int
	for _, rule := range secretRules {
		for _, found := range rule.expression.FindAllStringSubmatchIndex(text, -1) {
			start, end := found[2*rule.group], found[2*rule.group+1]
			if start < 0 || (rule.group != 0 && placeholder.MatchString(text[start:end])) {
				continue
			}
			spans = append(spans, [2]int{found[0], found[1]})
		}
	}
	return spans
}

// RedactText replaces every detected secret. The rules returned name what was found, in order
// of first appearance.
func RedactText(text string) (string, []string) {
	matches := findSecrets(text)
	if len(matches) == 0 {
		return text, nil
	}
	var rules []string
	seen := map[string]bool{}
	for _, match := range matches {
		if !seen[match.rule] {
			seen[match.rule] = true
			rules = append(rules, match.rule)
		}
	}
	// Matches of different rules can overlap. What is replaced is their union, so no part of
	// any match survives between two markers.
	var result strings.Builder
	position := 0
	openStart, openEnd := -1, -1
	for _, match := range matches {
		if openStart >= 0 && match.start <= openEnd {
			openEnd = max(openEnd, match.end)
			continue
		}
		if openStart >= 0 {
			result.WriteString(text[position:openStart])
			result.WriteString(redactedMarker)
			position = openEnd
		}
		openStart, openEnd = match.start, match.end
	}
	if openStart >= 0 {
		result.WriteString(text[position:openStart])
		result.WriteString(redactedMarker)
		position = openEnd
	}
	result.WriteString(text[position:])
	// The marker can be longer than what it replaces; a field's length limit still holds.
	return jstext.Slice16(result.String(), jstext.Len16(text)), rules
}

// SecretFinding says where a secret was detected. The matched text is never reported.
type SecretFinding struct {
	// source, evidence, entity, relationship or claim.
	Kind     string
	RecordID string
	Field    string
	// Which pattern matched.
	Rule string
	// False when the field is an identifier or a path, which cannot be rewritten.
	Redacted bool
}

// JSON returns the finding as a JSON object.
func (f SecretFinding) JSON() any {
	return jsonx.Object{
		{Key: "kind", Value: f.Kind},
		{Key: "recordId", Value: f.RecordID},
		{Key: "field", Value: f.Field},
		{Key: "rule", Value: f.Rule},
		{Key: "redacted", Value: f.Redacted},
	}
}

// The fields that are free text and may be rewritten. Every other string identifies something.
var rewritable = map[string][]string{
	"source":       {"description"},
	"evidence":     {"summary"},
	"entity":       {"name", "description", "configPath"},
	"relationship": {},
	"claim":        {"statement"},
}

// The fields of free text that are written whole in place of one that reads as a secret (ADR 0099,
// decision 6), with what is written: a source's words (a description, a comment, a heading) or a
// sentence that repeats them. A configuration path is a path, not words, and keeps the marker.
var withheldWhole = map[string]map[string]string{
	"source":   {"description": WithheldText},
	"evidence": {"summary": WithheldText},
	"entity":   {"name": WithheldText, "description": WithheldDescription},
	"claim":    {"statement": WithheldText},
}

// WithheldDescription is the description of a record whose description reads as a secret, and
// WithheldText any other free text that does (ADR 0099, decision 6).
const (
	WithheldDescription = "The description is not shown: it reads as if it gave a secret."
	WithheldText        = "The text is not shown: it reads as if it gave a secret."
)

// secretLikeRule is the rule a finding names when a text reads as a secret by a word and a value.
const secretLikeRule = "secret-like-text"

// scanRecord scans every string in a record, wherever it sits. Free text is rewritten through
// rewrite; a secret anywhere else (an ID, a reference to another record, a path) is reported
// with Redacted false.
func scanRecord(kind, id string, record any, findings *[]SecretFinding, rewrite func(field, text string)) {
	// An ID can itself hold the secret, so findings name the record by its redacted ID.
	recordID, _ := RedactText(id)
	seen := map[string]bool{}
	var visit func(value any, field string)
	visit = func(value any, field string) {
		switch v := value.(type) {
		case string:
			text, rules := RedactText(v)
			if replacement, whole := withheldWhole[kind][field]; whole && text != replacement && ReadsAsSecret(text) {
				text = replacement
				if len(rules) == 0 {
					rules = []string{secretLikeRule}
				}
			}
			redacted := false
			for _, name := range rewritable[kind] {
				redacted = redacted || name == field
			}
			for _, rule := range rules {
				if seen[field+"\n"+rule] {
					continue
				}
				seen[field+"\n"+rule] = true
				*findings = append(*findings, SecretFinding{Kind: kind, RecordID: recordID, Field: field, Rule: rule, Redacted: redacted})
			}
			if redacted && len(rules) > 0 {
				rewrite(field, text)
			}
		case []any:
			// Elements of a list share the name of the list.
			for _, element := range v {
				visit(element, field)
			}
		case jsonx.Object:
			for _, member := range v {
				name := member.Key
				if field != "" {
					name = field + "." + member.Key
				}
				visit(member.Value, name)
			}
		}
	}
	visit(record, "")
}

// RedactSecrets returns a copy of the index with every detected secret replaced in its text
// fields, and a finding for each. A secret in an identifier or a path is reported with
// Redacted false; the caller must drop that record.
func RedactSecrets(index *core.Index) (*core.Index, []SecretFinding) {
	findings := []SecretFinding{}
	clean := &core.Index{
		Sources:       append([]core.Source(nil), index.Sources...),
		Evidence:      append([]core.Evidence(nil), index.Evidence...),
		Entities:      append([]core.Entity(nil), index.Entities...),
		Relationships: append([]core.Relationship(nil), index.Relationships...),
		Claims:        append([]core.Claim(nil), index.Claims...),
	}
	for i := range clean.Sources {
		record := &clean.Sources[i]
		scanRecord("source", record.ID, record.JSON(), &findings, func(_, text string) { record.Description = text })
	}
	for i := range clean.Evidence {
		record := &clean.Evidence[i]
		scanRecord("evidence", record.ID, record.JSON(), &findings, func(_, text string) { record.Summary = text })
	}
	for i := range clean.Entities {
		record := &clean.Entities[i]
		scanRecord("entity", record.ID, record.JSON(), &findings, func(field, text string) {
			switch field {
			case "name":
				record.Name = text
			case "description":
				record.Description = text
			case "configPath":
				record.ConfigPath = text
			}
		})
	}
	for i := range clean.Relationships {
		record := &clean.Relationships[i]
		scanRecord("relationship", record.ID, record.JSON(), &findings, func(string, string) {})
	}
	for i := range clean.Claims {
		record := &clean.Claims[i]
		scanRecord("claim", record.ID, record.JSON(), &findings, func(_, text string) { record.Statement = text })
	}
	return clean, findings
}

// ScanForSecrets returns every secret still present. Empty for an index that is safe to write.
func ScanForSecrets(index *core.Index) []SecretFinding {
	_, findings := RedactSecrets(index)
	for i := range findings {
		findings[i].Redacted = false
	}
	return findings
}

// SecretWords are the words by which a name, a comment or a line suggests a secret: the one list
// of them (ADR 0099, amended). The rules of the scan above that go by a name use it, a value under
// such a name is withheld by the readings of Terraform and CloudFormation, a comment that reads as
// if it gave one is not repeated, and a line that holds one is never quoted and never sent to a
// model. A word is matched anywhere, in any case,
// with `_` standing for `_`, `-` or nothing: `api_key` is `API-Key` and `apikey` too. A line that
// holds such a word and no secret is withheld all the same; the owner chose that over a value
// that is quoted.
var SecretWords = []string{"password", "passwd", "pwd", "secret", "token", "api_key", "access_key", "private_key", "credential"}

// SecretWordsPattern is SecretWords as one alternation of a regular expression, without flags.
var SecretWordsPattern = func() string {
	alternatives := make([]string, len(SecretWords))
	for i, word := range SecretWords {
		alternatives[i] = strings.ReplaceAll(regexp.QuoteMeta(word), "_", "[_-]?")
	}
	return strings.Join(alternatives, "|")
}()

// SecretWord matches a word of SecretWords, in any case.
var SecretWord = jstext.MustCompile(SecretWordsPattern, "i")

// wordedSecret is a word of SecretWords and what may be a value after it: across `=`, `:`, "is",
// "was" or "to", or a space alone. The value is the second group.
var wordedSecret = jstext.MustCompile(`(?:`+SecretWordsPattern+`)[\w-]*["'`+"`"+`]?(\s*[=:]\s*|\s+(?:is|was|to)\s+|\s+)["'`+"`"+`]?([^\s"'`+"`"+`,;()<>]{6,})`, "gi")

// ReadsAsSecret is the one judgment of whether a text reads as if it gave a secret (ADR 0099,
// decisions 5 and 6): it holds a secret of a form the scan knows, or a word of SecretWords and a
// value after it.
//
//   - After `=`, `:` and a space, "is", "was" or "to", a value is anything of six characters or
//     more, as the rule for comments had it ("token = abcdefghij", "the password is changeme",
//     and also "DbPassword is declared with Type String": a line that gives no secret is withheld
//     too, as the owner chose). A colon with no space after it is that of an identifier
//     ("box:secrets:support").
//   - After a space alone, it is a word of six characters or more that holds a digit or a sign
//     other than `-`, `_` and `.` ("Master password Inv3nted-77", "use api_key Abc-12 to reach").
//     A name is not one ("MasterUserPassword of OrdersDb", "the token budget").
//   - A reference, a placeholder or the marker of the scan is no value, and neither is an ARN,
//     which names a secret and does not give it.
func ReadsAsSecret(text string) bool {
	if len(findSecrets(text)) > 0 {
		return true
	}
	if !SecretWord.MatchString(text) {
		return false
	}
	for _, found := range wordedSecret.FindAllStringSubmatchIndex(text, -1) {
		value := strings.TrimRight(text[found[4]:found[5]], ".!?")
		connector := text[found[2]:found[3]]
		// After `=`, `:` and a space, "is", "was" or "to", anything of six characters is taken for a
		// value, as the rule for comments had it: the owner chose withholding a line that gives none
		// over showing one that does (decision 5). A colon with no space after it is an identifier's.
		trimmed := strings.TrimSpace(connector)
		assigned := strings.Contains(connector, "=") || strings.Contains(connector, ":") && strings.TrimRight(connector, " \t") != connector ||
			trimmed != "" && trimmed != ":"
		if (assigned && jstext.Len16(value) >= 6 || valueLike(value)) && !placeholder.MatchString(value) && !inARN(text, found[0]) {
			return true
		}
	}
	return false
}

// inARN reports whether the word at start is part of an ARN, which names a secret without giving it.
func inARN(text string, start int) bool {
	begin := strings.LastIndexAny(text[:start], " \t\n\"'`") + 1
	return strings.HasPrefix(strings.ToLower(text[begin:]), "arn:")
}

// valueLike reports whether a word of six characters or more is not one of prose.
func valueLike(value string) bool {
	if jstext.Len16(value) < 6 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
			return true
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-', r == '_', r == '.', r > 0x7f:
		default:
			return true
		}
	}
	return false
}

// SecretsInDocument says where a JSON document holds text that reads as a secret, by
// ReadsAsSecret: the ID of the nearest object around it that has one, and the path of the field
// below it (`config:infra/var.db_password (description)`). An identifier (a field `id`, or one
// whose name ends in `Id` or `Ids`) is a name, not words, and only a secret of a form the scan
// knows counts in it. The text itself is never said.
func SecretsInDocument(document any) []string {
	var places []string
	var visit func(value any, near, field string, depth int)
	visit = func(value any, near, field string, depth int) {
		if depth > 64 {
			return
		}
		switch v := value.(type) {
		case string:
			name := field[strings.LastIndex(field, ".")+1:]
			identifier := name == "id" || strings.HasSuffix(name, "Id") || strings.HasSuffix(name, "Ids")
			if identifier && len(findSecrets(v)) == 0 || !identifier && !ReadsAsSecret(v) {
				return
			}
			place := field
			if near != "" {
				redacted, _ := RedactText(near)
				place = redacted + " (" + field + ")"
			}
			if len(places) == 0 || places[len(places)-1] != place {
				places = append(places, place)
			}
		case []any:
			for _, element := range v {
				visit(element, near, field, depth+1)
			}
		case jsonx.Object:
			if id, ok := v.Get("id"); ok {
				if text, ok := id.(string); ok {
					near, field = text, ""
				}
			}
			for _, member := range v {
				name := member.Key
				if field != "" {
					name = field + "." + member.Key
				}
				visit(member.Value, near, name, depth+1)
			}
		}
	}
	visit(document, "", "", 0)
	return places
}
