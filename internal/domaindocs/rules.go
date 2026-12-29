package domaindocs

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// The rules of a decision record (ADR 0191): a list of maps under `rules:` in its front matter,
// each the words of the Decision section it rests on and what they decide of one value of the
// project. The author writes a rule and the pull request reviews it beside the words it
// quotes; nothing here derives one from the prose.
//
// The reader learns a list of maps whose values are scalars, lists and one level of map, and
// nothing more. A rule it cannot read is not read: the record gets an `unknown` claim that says
// on which line and why, and the run goes on.

// RuleOps are the operators a rule may have.
var RuleOps = []string{"=", "!=", "<", "<=", ">", ">=", "in", "not-in", "contains", "must", "must-not"}

// ruleKeys are the keys of a rule.
var ruleKeys = map[string]bool{"id": true, "quote": true, "subject": true, "attribute": true, "op": true, "value": true, "unit": true, "when": true, "replaces": true}

var (
	ruleID       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	ruleKeyLine  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*)\s*:(?:\s+(.*?))?\s*$`)
	ruleItemLine = regexp.MustCompile(`^-(?:\s+(.*?))?\s*$`)
	// What a rule names another by: a record and the ID of one of its rules.
	ruleReference = regexp.MustCompile(`^([^/\s]+)/([A-Za-z0-9][A-Za-z0-9._-]{0,63})$`)
)

// ruleValue is a value of a rule as written: a scalar, a list of scalars or a map of scalars.
type ruleValue struct {
	kind    string // "scalar", "list", "map", or "" while its lines are still to come
	scalar  string
	list    []string
	mapping [][2]string
	line    int
}

type writtenRule struct {
	// The first line and the last, a comment under it included.
	line, end int
	fields    map[string]*ruleValue
	// The first thing that could not be read, and on which line.
	problem     string
	problemLine int
}

func (r *writtenRule) fail(line int, problem string) {
	if r.problem == "" {
		r.problem, r.problemLine = problem, line
	}
}

// Rule is a rule as a claim says it.
type Rule struct {
	ID, Subject, Attribute, Op string
	// The value: one item for a scalar, several for a list; none for `must` and `must-not`
	// without one.
	Value    []string
	IsList   bool
	Unit     string
	When     [][2]string
	Replaces string
}

// readRules reads the lines under `rules:`.
func readRules(lines []frontValue) []*writtenRule { return readMaps(lines, ruleKeys, "a rule") }

// readMaps reads a list of maps with the keys given; of is what a map is, as a reader is told
// of a key it does not have.
func readMaps(lines []frontValue, keys map[string]bool, of string) []*writtenRule {
	var out []*writtenRule
	var current *writtenRule
	itemIndent, keyIndent := -1, -1
	var open *ruleValue // a key whose value is on the lines below it
	var openKey string
	orphan := func(line int) {
		out = append(out, &writtenRule{line: line, fields: map[string]*ruleValue{}, problem: "the line cannot be read", problemLine: line})
	}
	key := func(text string, line int) {
		found := ruleKeyLine.FindStringSubmatch(text)
		if found == nil {
			current.fail(line, "the line cannot be read")
			return
		}
		name := found[1]
		if !keys[name] {
			current.fail(line, "`"+name+"` is not a key of "+of)
			return
		}
		if current.fields[name] != nil {
			current.fail(line, "`"+name+"` is written twice")
			return
		}
		value, ok := inlineValue(found[2])
		if !ok {
			current.fail(line, "its `"+name+"` is not a word, a number, a boolean or a list of them")
			return
		}
		value.line = line
		current.fields[name] = value
		open, openKey = nil, ""
		if value.kind == "" {
			open, openKey = value, name
		}
	}
	for _, raw := range lines {
		text := strings.TrimRight(raw.value, " \t\r")
		trimmed := strings.TrimLeft(text, " ")
		if strings.HasPrefix(trimmed, "#") && current != nil && len(text)-len(trimmed) > itemIndent {
			current.end = raw.line
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(text, "\t") {
			if current == nil {
				orphan(raw.line)
			} else {
				current.fail(raw.line, "the line cannot be read")
			}
			continue
		}
		indent := len(text) - len(trimmed)
		if item := ruleItemLine.FindStringSubmatch(trimmed); item != nil && (itemIndent < 0 || indent == itemIndent) {
			itemIndent = indent
			current = &writtenRule{line: raw.line, end: raw.line, fields: map[string]*ruleValue{}}
			out = append(out, current)
			open, openKey = nil, ""
			keyIndent = -1
			if item[1] != "" {
				keyIndent = indent + strings.Index(trimmed, item[1])
				key(item[1], raw.line)
			}
			continue
		}
		if current == nil {
			orphan(raw.line)
			continue
		}
		current.end = raw.line
		if keyIndent < 0 && indent > itemIndent {
			keyIndent = indent
		}
		switch {
		case indent == keyIndent:
			key(trimmed, raw.line)
		case indent > keyIndent && open != nil:
			if item := ruleItemLine.FindStringSubmatch(trimmed); item != nil && open.kind != "map" {
				scalar, ok := scalarOf(item[1])
				if !ok || item[1] == "" {
					current.fail(raw.line, "its `"+openKey+"` is not a word, a number, a boolean or a list of them")
					continue
				}
				open.kind = "list"
				open.list = append(open.list, scalar)
				continue
			}
			found := ruleKeyLine.FindStringSubmatch(trimmed)
			if found == nil || open.kind == "list" {
				current.fail(raw.line, "the line cannot be read")
				continue
			}
			scalar, ok := scalarOf(found[2])
			if !ok {
				current.fail(raw.line, "its `"+openKey+"` is not a word, a number, a boolean or a list of them")
				continue
			}
			open.kind = "map"
			open.mapping = append(open.mapping, [2]string{found[1], scalar})
		default:
			current.fail(raw.line, "the line cannot be read")
		}
	}
	return out
}

// inlineValue reads the value written after a key on its line.
func inlineValue(text string) (*ruleValue, bool) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return &ruleValue{}, true
	case strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]"):
		value := &ruleValue{kind: "list", list: []string{}}
		inner := strings.TrimSpace(text[1 : len(text)-1])
		if inner == "" {
			return value, true
		}
		for _, part := range strings.Split(inner, ",") {
			scalar, ok := scalarOf(part)
			if !ok || scalar == "" {
				return nil, false
			}
			value.list = append(value.list, scalar)
		}
		return value, true
	case strings.HasPrefix(text, "{") && strings.HasSuffix(text, "}"):
		value := &ruleValue{kind: "map"}
		inner := strings.TrimSpace(text[1 : len(text)-1])
		if inner == "" {
			return value, true
		}
		for _, part := range strings.Split(inner, ",") {
			name, said, found := strings.Cut(part, ":")
			name = strings.TrimSpace(name)
			scalar, ok := scalarOf(said)
			if !found || !ok || !ruleID.MatchString(name) {
				return nil, false
			}
			value.mapping = append(value.mapping, [2]string{name, scalar})
		}
		return value, true
	}
	scalar, ok := scalarOf(text)
	if !ok {
		return nil, false
	}
	return &ruleValue{kind: "scalar", scalar: scalar}, true
}

// scalarOf reads a scalar: quoted in single or double quotes, or plain up to a comment.
func scalarOf(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", true
	}
	switch text[0] {
	case '\'':
		if len(text) < 2 || text[len(text)-1] != '\'' {
			return "", false
		}
		return strings.ReplaceAll(text[1:len(text)-1], "''", "'"), true
	case '"':
		if len(text) < 2 || text[len(text)-1] != '"' {
			return "", false
		}
		unquoted, err := strconv.Unquote(text)
		if err != nil {
			return "", false
		}
		return unquoted, true
	case '[', '{', '&', '*', '!', '|', '>', '%', '@':
		return "", false
	}
	if at := strings.Index(text, " #"); at >= 0 {
		text = strings.TrimSpace(text[:at])
	}
	return text, true
}

// ruleOf checks a rule as written and turns it into a rule. The second result says what is
// wrong with it, when something is.
func ruleOf(written *writtenRule, scope, prefix string) (Rule, int, string) {
	if written.problem != "" {
		return Rule{}, written.problemLine, written.problem
	}
	line := written.line
	scalar := func(name string) (string, int, string) {
		value := written.fields[name]
		if value == nil || value.kind == "" {
			return "", line, ""
		}
		if value.kind != "scalar" {
			return "", value.line, "its `" + name + "` is not a word, a number, a boolean or a list of them"
		}
		if strings.ContainsAny(value.scalar, "`\n") {
			return "", value.line, "its `" + name + "` holds a backtick"
		}
		return value.scalar, value.line, ""
	}
	var out Rule
	for _, name := range []string{"id", "quote", "subject", "attribute", "op"} {
		if value := written.fields[name]; value == nil || value.kind == "" || (value.kind == "scalar" && value.scalar == "") {
			return Rule{}, line, "it has no `" + name + "`"
		}
	}
	var problem string
	var at int
	for _, one := range []struct {
		name string
		into *string
	}{{"id", &out.ID}, {"subject", &out.Subject}, {"attribute", &out.Attribute}, {"op", &out.Op}, {"unit", &out.Unit}, {"replaces", &out.Replaces}} {
		if *one.into, at, problem = scalar(one.name); problem != "" {
			return Rule{}, at, problem
		}
	}
	if value := written.fields["quote"]; value.kind != "scalar" {
		return Rule{}, value.line, "its `quote` is not a word, a number, a boolean or a list of them"
	}
	if !ruleID.MatchString(out.ID) {
		return Rule{}, written.fields["id"].line, "its `id` is not one word"
	}
	known := false
	for _, op := range RuleOps {
		known = known || op == out.Op
	}
	if !known {
		return Rule{}, written.fields["op"].line, "its `op` is not one of " + strings.Join(RuleOps, ", ")
	}
	if value := written.fields["value"]; value != nil {
		switch value.kind {
		case "":
		case "scalar":
			if value.scalar != "" {
				out.Value = []string{value.scalar}
			}
		case "list":
			out.Value, out.IsList = value.list, true
		default:
			return Rule{}, value.line, "its `value` is not a word, a number, a boolean or a list of them"
		}
		for _, item := range out.Value {
			if strings.ContainsAny(item, "`\n[],") {
				return Rule{}, value.line, "its `value` is not a word, a number, a boolean or a list of them"
			}
		}
	}
	if len(out.Value) == 0 && !out.IsList && out.Op != "must" && out.Op != "must-not" {
		return Rule{}, line, "it has no `value`"
	}
	if out.Unit != "" && len(out.Value) == 0 {
		return Rule{}, written.fields["unit"].line, "its `unit` has no `value`"
	}
	if value := written.fields["when"]; value != nil && value.kind != "" {
		if value.kind != "map" || len(value.mapping) == 0 {
			return Rule{}, value.line, "its `when` is not a map"
		}
		for _, pair := range value.mapping {
			if !ruleID.MatchString(pair[0]) || pair[1] == "" || strings.ContainsAny(pair[1], "`\n") {
				return Rule{}, value.line, "its `when` is not a map"
			}
		}
		out.When = value.mapping
	}
	if out.Replaces != "" {
		found := ruleReference.FindStringSubmatch(out.Replaces)
		if found == nil {
			return Rule{}, written.fields["replaces"].line, "its `replaces` does not name a record and a rule"
		}
		name, ok := recordName(found[1], prefix)
		if !ok {
			return Rule{}, written.fields["replaces"].line, "its `replaces` does not name a record and a rule"
		}
		out.Replaces = pipeline.RecordKey(scope+name) + "/" + found[2]
	}
	return out, 0, ""
}

// Statement is the sentence of the claim of a rule. RuleOfStatement reads it back.
func (r Rule) Statement() string {
	text := "Rule `" + r.ID + "`: `" + r.Attribute + "` of `" + r.Subject + "` `" + r.Op + "`"
	if len(r.Value) > 0 || r.IsList {
		text += " `" + r.ValueText() + "`"
	}
	if r.Unit != "" {
		text += " `" + r.Unit + "`"
	}
	for i, pair := range r.When {
		if i == 0 {
			text += ", when"
		} else {
			text += " and"
		}
		text += " `" + pair[0] + "` is `" + pair[1] + "`"
	}
	if r.Replaces != "" {
		text += "; it replaces `" + r.Replaces + "`"
	}
	return text + "."
}

// ValueText is the value as a rule says it: a list in brackets.
func (r Rule) ValueText() string {
	if r.IsList {
		return "[" + strings.Join(r.Value, ", ") + "]"
	}
	return strings.Join(r.Value, "")
}

// Environment is the environment a rule holds in, or empty.
func (r Rule) Environment() string {
	for _, pair := range r.When {
		if pair[0] == "environment" {
			return pair[1]
		}
	}
	return ""
}

var (
	ruleStatement = regexp.MustCompile("^Rule `([^`]+)`: `([^`]+)` of `([^`]+)` `([^`]+)`(?: `([^`]*)`)?(?: `([^`]+)`)?((?:, when `[^`]+` is `[^`]+`(?: and `[^`]+` is `[^`]+`)*)?)(?:; it replaces `([^`]+)`)?\\.$")
	ruleCondition = regexp.MustCompile("`([^`]+)` is `([^`]+)`")
)

// RuleOfStatement reads the claim of a rule.
func RuleOfStatement(statement string) (Rule, bool) {
	found := ruleStatement.FindStringSubmatch(statement)
	if found == nil {
		return Rule{}, false
	}
	out := Rule{ID: found[1], Attribute: found[2], Subject: found[3], Op: found[4], Unit: found[6], Replaces: found[8]}
	value := found[5]
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		out.IsList = true
		out.Value = []string{}
		if inner := value[1 : len(value)-1]; inner != "" {
			out.Value = strings.Split(inner, ", ")
		}
	} else if value != "" {
		out.Value = []string{value}
	}
	for _, pair := range ruleCondition.FindAllStringSubmatch(found[7], -1) {
		out.When = append(out.When, [2]string{pair[1], pair[2]})
	}
	return out, true
}

// RuleClaimID is the ID of the claim of a rule of a record.
func RuleClaimID(record, id string) string { return "claim:" + record + "/rule/" + id }

// quoteLines finds the words of a quote in the lines of a section, with the spaces and the
// line breaks between words as one space. The second result is how often they stand there.
func quoteLines(visible []string, start, end int, quote string) (core.Lines, int) {
	var text strings.Builder
	var lineAt []int
	for line := start; line <= end && line <= len(visible); line++ {
		for _, word := range strings.Fields(visible[line-1]) {
			if text.Len() > 0 {
				text.WriteByte(' ')
				lineAt = append(lineAt, line)
			}
			text.WriteString(word)
			for range len(word) {
				lineAt = append(lineAt, line)
			}
		}
	}
	wanted := strings.Join(strings.Fields(quote), " ")
	whole := text.String()
	count := strings.Count(whole, wanted)
	if count != 1 || wanted == "" {
		return core.Lines{}, count
	}
	at := strings.Index(whole, wanted)
	return core.Lines{Start: lineAt[at], End: lineAt[at+len(wanted)-1]}, 1
}

// ruleRecords writes the claims of the rules of a record: one for each rule it could read, with
// the lines its quote stands on as evidence and the standing of the record as its status, and
// one `unknown` claim for each it could not.
func ruleRecords(records *pipeline.RecordBuilder, outline pipeline.Outline, id string, front frontMatter, decision *pipeline.Heading, standing string, confidence float64) {
	if len(front.rules) == 0 {
		return
	}
	key := strings.TrimPrefix(id, "decision:")
	scope := key[:strings.LastIndexByte(key, '/')+1]
	prefix := prefixOf(key)
	unread := func(line int, problem string) {
		records.Claim("claim:"+id+"/rule-unread/"+strconv.Itoa(line), []string{id},
			"A rule of the front matter, on line "+strconv.Itoa(line)+", was not read: "+problem+".", pipeline.Asserted{Status: core.Unknown})
	}
	seen := map[string]bool{}
	for _, written := range readRules(front.rules) {
		rule, line, problem := ruleOf(written, scope, prefix)
		if problem != "" {
			unread(line, problem)
			continue
		}
		if seen[rule.ID] {
			unread(written.fields["id"].line, "another rule of the record has its `id`")
			continue
		}
		seen[rule.ID] = true
		if decision == nil {
			unread(written.line, "the record has no Decision section")
			continue
		}
		lines, count := quoteLines(outline.Visible, decision.Line+1, pipeline.SectionEnd(outline, *decision), written.fields["quote"].scalar)
		if count == 0 {
			unread(written.fields["quote"].line, "its quote is not in the Decision section")
			continue
		}
		if count > 1 {
			unread(written.fields["quote"].line, "its quote is in the Decision section "+strconv.Itoa(count)+" times")
			continue
		}
		records.Claim(RuleClaimID(id, rule.ID), []string{id}, rule.Statement(), pipeline.Asserted{
			Evidence:   []core.Evidence{records.Evidence(&lines, "Rule "+rule.ID)},
			Status:     standing,
			Confidence: confidence,
		})
	}
}
