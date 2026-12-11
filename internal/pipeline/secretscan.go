package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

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
	// When set, what the group holds is a secret only if accept says so.
	accept func(string) bool
	// A broad rule: a match of it that meets one of a narrower rule is that match, not another.
	broad bool
	// A rule of prose: it goes by a word near a value, and does not judge an identifier, a
	// reference or a path, which only a form does (ADR 0099, decision 8).
	prose bool
	// When set, it finds in place of expression: each match is start, end, from and to.
	find func(string) [][4]int
}

// Values that stand for a secret without being one: a reference, an interpolation, a
// placeholder, or the marker this file writes. Each must be the whole value, in the case it is
// written in practice: text that merely starts like a reference, or `$Passw0rd`, is still a
// secret.
var placeholder = jstext.MustCompile(`^(?:\$\{[^}]*\}|\$[A-Z_][A-Z0-9_]*|(?:var|local|data|module)\.[\w.[\]"'-]+|<[^<>]*>|\*+|[xX]+|\[redacted\])$`, "")

var secretRules = []secretRule{
	{
		// Any block of PEM that holds a key: a private key, an encrypted one, one of OpenSSH.
		id:         "private-key-block",
		expression: jstext.MustCompile(`-----BEGIN [A-Z0-9 ]*KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z0-9 ]*KEY(?: BLOCK)?-----|$)`, "g"),
	},
	{id: "aws-access-key-id", expression: jstext.MustCompile(`\b(?:AKIA|ASIA|AGPA|AIDA|AROA|ANPA)[0-9A-Z]{16,}\b`, "g")},
	{id: "github-token", expression: jstext.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9_]{16,255}|github_pat_[A-Za-z0-9_]{16,255})`, "g")},
	{id: "slack-token", expression: jstext.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`, "g")},
	{id: "stripe-key", expression: jstext.MustCompile(`\b[sr]k_(?:live|test)_[0-9A-Za-z]{16,}\b`, "g")},
	{id: "google-api-key", expression: jstext.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`, "g")},
	// The header and the claims of a token, with or without its signature.
	{id: "jwt", expression: jstext.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{4,}(?:\.[A-Za-z0-9_-]*)?`, "g")},
	{id: "url-credentials", expression: jstext.MustCompile(`\b[a-z][a-z0-9+.-]*:\/\/[^\s/:@]+:([^\s/@]{3,})@`, "gi"), group: 1},
	// A key of a connection string of Azure Storage or of Service Bus.
	{id: "azure-account-key", expression: jstext.MustCompile(`\b(?:AccountKey|SharedAccessKey)\s*=\s*([^;\s"'<>]{8,})`, "gi"), group: 1},
	// A shared access signature: the token whole, or its signature in a URL.
	{id: "azure-sas", expression: jstext.MustCompile(`\bSharedAccessSignature\s*[=:]?\s*[^\s"'<>;]+`, "gi")},
	{id: "azure-sas", expression: jstext.MustCompile(`\bsig=([A-Za-z0-9%+/=_-]{8,})`, "gi"), group: 1},
	// What an Authorization header carries, and a Basic or Bearer credential where it is written.
	{id: "auth-header", expression: jstext.MustCompile(`\bAuthorization["']?\s*[:=]\s*["']?[A-Za-z]+\s+([^\s"'<>]{6,})`, "gi"), group: 1},
	{id: "auth-header", expression: jstext.MustCompile(`\b(?:Basic|Bearer)\s+([A-Za-z0-9+/=._~-]{8,})`, "g"), group: 1, accept: digitOrSign},
	// A user and a password given together: `login admin/…`, `user:password@host`.
	{id: "login-pair", expression: jstext.MustCompile(`\blog ?in\s+[^\s/]{1,64}/([^\s/]{4,})`, "gi"), group: 1, accept: digitOrSign},
	{id: "user-pass-at", expression: jstext.MustCompile(`\b[A-Za-z0-9._%+-]{1,64}:([^\s/@:"'<>]{3,})@[A-Za-z0-9-]+\.[A-Za-z0-9.-]+`, "g"), group: 1, broad: true},
	// A long string of letters and digits that looks random. Some that are not secrets are taken
	// for one: the owner chose a line withheld wrongly over a secret kept (ADR 0099, decision 7).
	{id: "high-entropy", expression: jstext.MustCompile(`[A-Za-z0-9+_-]{`+highEntropyLength+`,}={0,2}`, "g"), accept: looksRandom, broad: true},
	// A value near a word such as login, user, pass or key, across `:`, `/`, `,`, `、`, `=` or a
	// space (ADR 0099, decision 8): `login: svc / …`, `ID svc, PW …`, `ユーザー svc、パスワード …`.
	{id: "worded-value", find: wordedValues, prose: true, broad: true},
	{id: "worded-value", expression: jstext.MustCompile(`(?:パスワード|暗証番号|暗証|合言葉)[はがを：: \t　]*([!-~]{6,})`, "g"), group: 1, prose: true, broad: true},
	// A value said to be the password: `… is the root passphrase`.
	{id: "value-before-word", expression: jstext.MustCompile(`([^\s"'<>]{6,})[ \t]+(?:is|was)[ \t]+(?:(?:the|our|a|an|my)[ \t]+)?(?:[A-Za-z-]+[ \t]+)?(?:passphrase|password|passwd|passcode|pw)\b`, "gi"), group: 1, prose: true},
	// What an ssh command is given with: `ssh svc@host with …`.
	{id: "ssh-with", expression: jstext.MustCompile(`\bssh[ \t]+[^\s@]+@\S+[ \t]+(?:with|using)[ \t]+(?:(?:the[ \t]+)?(?:password|pass|pw)[ \t]+)?([^\s"'<>]{6,})`, "gi"), group: 1, prose: true},
	// A user and a password joined by a colon, standing alone: `svc:Pw…`. The password mixes
	// capitals, small letters and digits, which an identifier of this project does not.
	{id: "colon-pair", expression: jstext.MustCompile(`(?:^|[\s"'(（「])[A-Za-z][A-Za-z0-9._-]{1,31}:([^\s:/@"'<>,;)#.]{6,})`, "g"), group: 1, accept: mixedCase, prose: true},
	// A string of about 40 characters of base64 with `/` or `+` in it, as a secret access key of
	// AWS is written, with no word near it.
	{id: "base64-40", expression: jstext.MustCompile(`(?:^|[^A-Za-z0-9/+=])([A-Za-z0-9/+]{36,44}={0,2})(?:[^A-Za-z0-9/+=]|$)`, "g"), group: 1, accept: looksLikeBase64Key, broad: true},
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

// highEntropyMinimum is how long a run of letters and digits must be to be taken for a random
// string, and highEntropyLength the same in a pattern.
const (
	highEntropyMinimum = 24
	highEntropyLength  = "24"
)

// looksRandom says whether a long run of letters and digits looks random rather than like a name:
// it mixes capitals, small letters and digits, at least two of each, its letters are spread (at
// least four bits of entropy a character), and `_` and `-` are rare in it. A hash in hexadecimal
// has no capitals; a name in camel case has few digits; words joined by `_` or `-` (a key made of
// a sentence) have one every few letters.
func looksRandom(value string) bool {
	value = strings.TrimRight(value, "=")
	if separators := strings.Count(value, "_") + strings.Count(value, "-"); separators*12 > len(value) {
		return false
	}
	var upper, lower, digits int
	counts := map[rune]int{}
	for _, r := range value {
		switch {
		case r >= 'A' && r <= 'Z':
			upper++
		case r >= 'a' && r <= 'z':
			lower++
		case r >= '0' && r <= '9':
			digits++
		}
		counts[r]++
	}
	if upper < 2 || lower < 2 || digits < 2 {
		return false
	}
	entropy, length := 0.0, float64(len(value))
	for _, count := range counts {
		p := float64(count) / length
		entropy -= p * math.Log2(p)
	}
	return entropy >= 4
}

// mixedCase says whether a value holds a capital, a small letter and a digit.
func mixedCase(value string) bool {
	return strings.ContainsAny(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && strings.ContainsAny(value, "abcdefghijklmnopqrstuvwxyz") && strings.ContainsAny(value, "0123456789")
}

// looksLikeBase64Key says whether a string of about 40 characters of base64 looks random: it holds
// `/` or `+`, at most three `/` (a path has more of them, or a dot), two capitals, two small letters
// and a digit, and four bits of entropy a character.
func looksLikeBase64Key(value string) bool {
	value = strings.TrimRight(value, "=")
	if !strings.ContainsAny(value, "/+") || strings.Count(value, "/") > 3 || !mixedCase(value) {
		return false
	}
	var upper, lower int
	counts := map[rune]int{}
	for _, r := range value {
		if r >= 'A' && r <= 'Z' {
			upper++
		} else if r >= 'a' && r <= 'z' {
			lower++
		}
		counts[r]++
	}
	entropy, length := 0.0, float64(len(value))
	for _, count := range counts {
		p := float64(count) / length
		entropy -= p * math.Log2(p)
	}
	return upper >= 2 && lower >= 2 && entropy >= 4
}

// The words near which a value is a secret (ADR 0099, decision 8). After a strong word any word of
// six characters or more is taken; after a weak one, which prose and names say often, only a word
// that holds a digit or a sign.
var (
	credentialStrong = []string{"password", "passwd", "pwd", "pw", "pass", "passphrase", "passcode", "パスワード", "暗証番号", "暗証", "合言葉"}
	credentialWeak   = []string{"login", "logon", "user", "username", "userid", "id", "secret", "key", "apikey", "token", "credential", "credentials", "ユーザー名", "ユーザー", "ユーザ", "ログイン"}
)

// How far after a word a value is looked for, in words: `login: svc / …` puts the user between.
const wordedWindow = 2

// credentialSeparator says whether a character separates the words of wordedValues.
func credentialSeparator(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(":,、=：，", r)
}

// credentialStrength is 2 for a token that is a strong word or ends with one in its parts (`db_password`),
// 1 for a weak one (`x-functions-key`, `ID`), 0 otherwise.
func credentialStrength(token string) int {
	trimmed := strings.ToLower(strings.Trim(token, "\"'`()[]<>{}.;!?「」『』（）"))
	strength := 0
	consider := func(part string) {
		if slices.Contains(credentialStrong, part) {
			strength = 2
		} else if strength == 0 && slices.Contains(credentialWeak, part) {
			strength = 1
		}
	}
	consider(trimmed)
	for _, part := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == '-' || r == '_' || r == '.' }) {
		consider(part)
	}
	for _, word := range credentialStrong {
		if word[0] >= 0x80 && strings.Contains(trimmed, word) {
			strength = 2
		}
	}
	for _, word := range credentialWeak {
		if strength == 0 && word[0] >= 0x80 && strings.Contains(trimmed, word) {
			strength = 1
		}
	}
	return strength
}

// wordedValues finds a value of six characters or more within wordedWindow words after a word of
// credentialStrong or credentialWeak, in the same sentence and on the same line. A word that holds `/` is a path or the
// ID of a record, neither a word nor a value; a `/` alone, as in `login: svc / …`, separates.
func wordedValues(text string) [][4]int {
	type token struct{ start, end int }
	var tokens []token
	start := -1
	for i, r := range text {
		if credentialSeparator(r) {
			if start >= 0 {
				tokens = append(tokens, token{start, i})
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		tokens = append(tokens, token{start, len(text)})
	}
	// `sha256:` and what follows it are one word: a hash.
	for i := len(tokens) - 2; i >= 0; i-- {
		if tokens[i+1].start == tokens[i].end+1 && contentHash.MatchString(text[tokens[i].start:tokens[i+1].end]) {
			tokens[i].end = tokens[i+1].end
			tokens = slices.Delete(tokens, i+1, i+2)
		}
	}
	// What is neither a word nor a value: a sign alone, such as the `/` between a user and a password.
	tokens = slices.DeleteFunc(tokens, func(t token) bool {
		return !strings.ContainsFunc(text[t.start:t.end], func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
	})
	var found [][4]int
	for i, word := range tokens {
		raw := text[word.start:word.end]
		if strings.Contains(raw, "/") || credentialStrength(raw) == 0 || strings.HasSuffix(raw, ".") || strings.HasSuffix(raw, "。") {
			continue
		}
		strength := credentialStrength(raw)
		// A member of JSON named "key" or "id" (`"key": "doc-0001"`) names a record, as what a run
		// remembers writes them; `"x-functions-key": …` is still looked after.
		if raw == `"key"` || raw == `"id"` {
			continue
		}
		for j := i + 1; j < len(tokens) && j <= i+wordedWindow; j++ {
			raw := text[tokens[j].start:tokens[j].end]
			// A value is looked for on the line of its word only.
			if strings.Contains(raw, "/") || strings.ContainsAny(text[tokens[j-1].end:tokens[j].start], "\n\r") {
				break
			}
			if credentialStrength(raw) > 0 {
				break
			}
			value := strings.TrimLeft(raw, "\"'`(「（[{")
			valueStart := tokens[j].start + len(raw) - len(value)
			value = strings.TrimRight(value, "\"'`).,;!?」）。]}")
			quoted := strings.Trim(raw, "\"'`.,;!?()")
			if !placeholder.MatchString(raw) && !placeholder.MatchString(quoted) && !placeholder.MatchString(value) && jstext.Len16(value) >= 6 && !inARN(text, tokens[j].start) &&
				!notAValue.MatchString(value) && (strength == 2 || valueLike(value)) &&
				// The hash of a text names the text and is no password, but right after a strong word
				// it may be what a password is kept as. `["KEY_HEADER",16,"sha256:…"]` is how a run
				// keeps the name of a constant, its line and the hash of it.
				(!contentHash.MatchString(value) || strength == 2 && j == i+1) {
				found = append(found, [4]int{valueStart, valueStart + len(value), word.start, valueStart + len(value)})
			}
			if strings.HasSuffix(raw, ".") || strings.HasSuffix(raw, ";") || strings.HasSuffix(raw, "。") {
				break
			}
		}
	}
	return found
}

// contentHash is the hash of a text as atlas writes it, and as images and lock files name one.
var contentHash = regexp.MustCompile("^[\"'`]?sha256:[0-9a-f]{64}\\b")

// The words of credentialWeak that name a person, not what lets one in: a line that holds one is
// not taken for one to look at (HeldLines).
var personWords = []string{"user", "username", "userid", "id", "ユーザー名", "ユーザー", "ユーザ"}

// What follows a word and is no value: the name of a record or of code (`aws_db_instance.orders`), a
// UUID and the key of an issue (`ORD-60`), which identify, and a tag of a CloudFormation function
// (`!ImportValue`).
var notAValue = regexp.MustCompile(`^(?:[a-z][a-z0-9]*(?:[._][a-z0-9]+)+|[A-Z][A-Z0-9]*-[0-9]+|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|![A-Z][A-Za-z]+)$`)

// digitOrSign says whether a value holds a digit or a sign: a word of prose holds neither.
func digitOrSign(value string) bool {
	return strings.ContainsFunc(value, func(r rune) bool {
		return r >= '0' && r <= '9' || strings.ContainsRune("+/=._~!@#$%^&*", r)
	})
}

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
	"sharedaccess", "sig=", // azure-account-key (by "key"), azure-sas
	"authorization", "basic", "bearer", // auth-header
	"login", "log in", // login-pair
	"@", // user-pass-at
	// worded-value, value-before-word, ssh-with (by "pass", "key", "token", "secret", "login" above)
	// colon-pair: looked for apart
	"pw", "id", "user", "logon", "ssh", "パスワード", "暗証", "合言葉", "ユーザ", "ログイン",
	// high-entropy: a run of highEntropyLength letters and digits, looked for apart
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
	run := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '_' || c == '-' || c == '/' {
			if run++; run >= highEntropyMinimum {
				return true
			}
		} else {
			run = 0
		}
		if c == ':' && colonPairAt(text[i+1:]) {
			return true
		}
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

// colonPairAt says whether what follows a colon may be the password of colon-pair: six characters
// or more up to a separator, with a capital, a small letter and a digit among them.
func colonPairAt(rest string) bool {
	end := strings.IndexFunc(rest, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(colonPairStops, r) })
	if end < 0 {
		end = len(rest)
	}
	return end >= 6 && mixedCase(rest[:end])
}

// What ends the password of colon-pair.
const colonPairStops = `:/@"'<>,;)#.`

// ruleMatch is where a rule found a secret (start, end) and the text around it that makes it
// recognizable (from, to).
type ruleMatch struct {
	rule                 *secretRule
	start, end, from, to int
}

// ruleMatches lists what every rule finds in a text. A match of a broad rule that meets one of a
// narrower rule is left out: the narrower rule says what it is.
func ruleMatches(text string) []ruleMatch {
	return ruleMatchesOf(text, true)
}

// ruleMatchesOf is ruleMatches, with the rules of prose or without them (an identifier).
func ruleMatchesOf(text string, prose bool) []ruleMatch {
	if !mayHoldSecret(text) {
		return nil
	}
	var narrow, broad []ruleMatch
	for i := range secretRules {
		rule := &secretRules[i]
		if rule.prose && !prose {
			continue
		}
		var matches [][4]int
		if rule.find != nil {
			matches = rule.find(text)
		} else {
			for _, found := range rule.expression.FindAllStringSubmatchIndex(text, -1) {
				start, end := found[2*rule.group], found[2*rule.group+1]
				if start < 0 {
					continue
				}
				if rule.group != 0 && placeholder.MatchString(text[start:end]) || rule.accept != nil && !rule.accept(text[start:end]) {
					continue
				}
				matches = append(matches, [4]int{start, end, found[0], found[1]})
			}
		}
		for _, found := range matches {
			match := ruleMatch{rule, found[0], found[1], found[2], found[3]}
			if rule.broad {
				broad = append(broad, match)
			} else {
				narrow = append(narrow, match)
			}
		}
	}
	for _, match := range broad {
		if !slices.ContainsFunc(narrow, func(other ruleMatch) bool { return other.start < match.end && match.start < other.end }) {
			narrow = append(narrow, match)
		}
	}
	return narrow
}

func findSecrets(text string) []secretMatch {
	return findSecretsOf(text, true)
}

// findSecretsOf is findSecrets, with the rules of prose or without them (an identifier).
func findSecretsOf(text string, prose bool) []secretMatch {
	var matches []secretMatch
	for _, found := range ruleMatchesOf(text, prose) {
		matches = append(matches, secretMatch{found.rule.id, found.start, found.end})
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
	var spans [][2]int
	for _, found := range ruleMatches(text) {
		spans = append(spans, [2]int{found.from, found.to})
	}
	return spans
}

// SecretRuleNames are the names of what the scan looks for, each once, in order, and last the rule
// of text that reads as a secret by a word and a value: what doctor says it checked.
func SecretRuleNames() []string {
	var names []string
	for _, rule := range secretRules {
		if !slices.Contains(names, rule.id) {
			names = append(names, rule.id)
		}
	}
	return append(names, secretLikeRule)
}

// secretRulesRevision is raised when what a rule finds changes in code, not in its pattern, or when
// what is kept of a text with a secret does (10, 11: no hash of it, ADR 0189): the version of the rules
// is made of both.
const secretRulesRevision = 11

// SecretRulesVersion names the rules the scan has: it changes whenever a rule, a word or the
// revision does. An index written by other rules is written again by the next full run, and doctor
// asks for one (ADR 0099, decision 8).
var SecretRulesVersion = func() string {
	digest := sha256.New()
	fmt.Fprintf(digest, "revision %d\n", secretRulesRevision)
	for _, rule := range secretRules {
		pattern := ""
		if rule.expression != nil {
			pattern = rule.expression.String()
		}
		fmt.Fprintf(digest, "%s %s %d %v %v\n", rule.id, pattern, rule.group, rule.broad, rule.prose)
	}
	fmt.Fprintf(digest, "%q %q %q %d\n", SecretWords, credentialStrong, credentialWeak, wordedWindow)
	return "rules-" + hex.EncodeToString(digest.Sum(nil))[:12]
}()

// RedactText replaces every detected secret. The rules returned name what was found, in order
// of first appearance.
func RedactText(text string) (string, []string) {
	return redactText(text, true)
}

// RedactIdentifier is RedactText for an identifier, a reference or a path: only a form is
// looked for, not a word near a value (ADR 0099, decision 8).
func RedactIdentifier(text string) (string, []string) {
	return redactText(text, false)
}

func redactText(text string, prose bool) (string, []string) {
	matches := findSecretsOf(text, prose)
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
	// WithheldSensitiveDescription is the description of a variable or an output declared
	// sensitive, or of a parameter declared NoEcho, that has one (ADR 0099, decision 7).
	WithheldSensitiveDescription = "The description is not shown: what it describes is declared sensitive."
)

// WithheldInIndex says whether a text of a record was withheld where the index was written: a
// sentence that stands for a text written whole, or the marker of a secret redacted in place.
func WithheldInIndex(text string) bool {
	return text == WithheldDescription || text == WithheldText || text == WithheldSensitiveDescription || strings.Contains(text, redactedMarker)
}

// byProse says whether one of the rules named goes by a word near a value: what it found is written
// whole, as text that reads as a secret is (ADR 0099, decisions 6 and 8).
func byProse(rules []string) bool {
	for _, rule := range secretRules {
		if rule.prose && slices.Contains(rules, rule.id) {
			return true
		}
	}
	return false
}

// secretLikeRule is the rule a finding names when a text reads as a secret by a word and a value.
const secretLikeRule = "secret-like-text"

// scanRecord scans every string in a record, wherever it sits. Free text is rewritten through
// rewrite; a secret anywhere else (an ID, a reference to another record, a path) is reported
// with Redacted false.
func scanRecord(kind, id string, record any, findings *[]SecretFinding, rewrite func(field, text string)) {
	// An ID can itself hold the secret, so findings name the record by its redacted ID.
	recordID, _ := RedactIdentifier(id)
	seen := map[string]bool{}
	var visit func(value any, field string)
	visit = func(value any, field string) {
		switch v := value.(type) {
		case string:
			redacted := false
			for _, name := range rewritable[kind] {
				redacted = redacted || name == field
			}
			text, rules := RedactIdentifier(v)
			if redacted {
				text, rules = RedactText(v)
			}
			if replacement, whole := withheldWhole[kind][field]; whole && text != replacement && (ReadsAsSecret(text) || byProse(rules)) {
				text = replacement
				if len(rules) == 0 {
					rules = []string{secretLikeRule}
				}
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
	return len(findSecrets(text)) > 0 || len(wordedSecrets(text)) > 0
}

// secretValues is where ReadsAsSecret finds secrets in a text: the values alone. One of a known form
// is given as a secret; one that goes by a word near it when surenessOf says so.
func secretValues(text, path string) []foundValue {
	var out []foundValue
	for _, span := range wordedSecrets(text) {
		out = append(out, foundValue{span, surenessOf(text, path, span)})
	}
	for _, match := range ruleMatches(text) {
		span := [2]int{match.start, match.end}
		switch {
		case match.rule.prose:
			out = append(out, foundValue{span, surenessOf(text, path, span)})
		case match.rule.id == "env-secret":
			// `PASSWORD=…` without quotes: in a file of code what follows may be a name.
			out = append(out, foundValue{span, surenessOfForm(text, path, span)})
		default:
			// An address, a header, a token or a literal in quotes: no name of code.
			sure := surenessOfForm(text, "", span)
			if sure == givenSurely {
				sure = givenByForm
			}
			out = append(out, foundValue{span, sure})
		}
	}
	return out
}

// wordedSecrets is where a value stands after a word of SecretWords (ReadsAsSecret).
func wordedSecrets(text string) [][2]int {
	if !SecretWord.MatchString(text) {
		return nil
	}
	var spans [][2]int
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
			spans = append(spans, [2]int{found[4], found[4] + len(value)})
		}
	}
	return spans
}

// SuggestsSecret is the judgment of what a model wrote, a sentence or a quote of it: it holds a word
// of SecretWords, or it reads as a secret (ReadsAsSecret). Such a sentence is not shown (ADR 0099,
// decisions 3 and 5). A text read behind evidence is judged by HeldLines (decision 9).
func SuggestsSecret(text string) bool {
	return SecretWord.MatchString(text) || ReadsAsSecret(text)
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
	return secretsInDocument(document, false)
}

// FormsInDocument is SecretsInDocument for a document of atlas's own words and identifiers, such as
// what doctor says: every string of it is judged as an identifier is, by a known form only.
func FormsInDocument(document any) []string {
	return secretsInDocument(document, true)
}

func secretsInDocument(document any, formsOnly bool) []string {
	var places []string
	var visit func(value any, near, field string, depth int)
	visit = func(value any, near, field string, depth int) {
		if depth > 64 {
			return
		}
		switch v := value.(type) {
		case string:
			name := field[strings.LastIndex(field, ".")+1:]
			identifier := formsOnly || name == "id" || strings.HasSuffix(name, "Id") || strings.HasSuffix(name, "Ids")
			if identifier && len(findSecretsOf(v, false)) == 0 || !identifier && !ReadsAsSecret(v) {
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
