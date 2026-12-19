package domaindocs

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const rulesLinkerID = "decision-rules"

// RulesLinker compares the rules of decision records (ADR 0191) with the values the index
// states, and with each other. It calls no model and reads no document: it reads the claims
// the extractors wrote, so an update writes what a full rebuild writes.
//
// Of each rule it writes one claim, `claim:<record>/rule/<id>/<outcome>`:
//   - `holds`: the index states a value the rule allows: `confirmed_decision` of an adopted
//     record, whose subject is then `decided_by` it, and `confirmed_fact` of another;
//   - `conflict`: the record is adopted and the index states a value the rule does not allow.
//     The record `contradicts` the subject; neither side is called right;
//   - `differs`: the same, of a record that is not adopted: it asks for what is not so;
//   - `unchecked`: the index holds nothing to compare with, and the claim says why;
//   - `replaced`: another rule `replaces` it, or another record supersedes its record, whatever
//     the standing of the one that replaces it (as `supersedes` is, ADR 0186). It is not held
//     to the index: a value that moved on is no conflict.
//
// Two rules of adopted records that are not replaced, of one subject, attribute and condition,
// that cannot both hold give a `conflict` claim that cites both.
type RulesLinker struct{}

// NewRulesLinker returns the linker. It runs after the linker of decision relations, whose
// `supersedes` edges say which records are replaced.
func NewRulesLinker() pipeline.Linker { return RulesLinker{} }

// LinkerID returns "decision-rules".
func (RulesLinker) LinkerID() string { return rulesLinkerID }

// RuleOutcomes are the outcomes of a rule, as the last part of the ID of their claims.
var RuleOutcomes = []string{"holds", "conflict", "differs", "unchecked", "replaced"}

// What a status says of a record that was replaced.
var replacedStatus = jstext.MustCompile(`^(?:superseded|replaced|deprecated|廃止|置き換え|置換)`, "i")

type ruleAt struct {
	rule     Rule
	claim    *core.Claim
	record   string
	adopted  bool
	replaced string   // the rule that replaces it, or "superseded"
	why      []string // the evidence of what replaced it
}

type ruleIndex struct {
	entities   map[string]*core.Entity
	byName     map[string][]string
	claims     map[string]*core.Claim
	paths      map[string]string
	parts      map[string][]string // owner -> the configurations that are part of it
	references map[string][]string
	dependsOn  map[string][]string
	edges      map[string][]*core.Relationship // type -> edges
	edgeIDs    map[string]bool
	types      map[string]bool
}

// Link compares the rules.
func (RulesLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	records := input.Records
	var rules []*ruleAt
	for i := range records.Claims {
		claim := &records.Claims[i]
		if len(claim.SubjectIDs) != 1 || !strings.HasPrefix(claim.SubjectIDs[0], "decision:") {
			continue
		}
		record := claim.SubjectIDs[0]
		id, ok := strings.CutPrefix(claim.ID, "claim:"+record+"/rule/")
		if !ok || strings.Contains(id, "/") {
			continue
		}
		rule, ok := RuleOfStatement(claim.Statement)
		if !ok || rule.ID != id {
			continue
		}
		rules = append(rules, &ruleAt{rule: rule, claim: claim, record: record, adopted: claim.Status == core.ConfirmedDecision})
	}
	if len(rules) == 0 {
		return core.ExtractionResult{}, nil
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].claim.ID < rules[j].claim.ID })

	index := ruleIndex{
		entities: map[string]*core.Entity{}, byName: map[string][]string{}, claims: map[string]*core.Claim{},
		paths: map[string]string{}, parts: map[string][]string{}, references: map[string][]string{},
		dependsOn: map[string][]string{}, edges: map[string][]*core.Relationship{}, edgeIDs: map[string]bool{}, types: map[string]bool{},
	}
	locators := map[string]string{}
	for _, evidence := range records.Evidence {
		locators[evidence.ID] = evidence.Locator.Path
	}
	for i := range records.Entities {
		entity := &records.Entities[i]
		index.entities[entity.ID] = entity
		index.byName[entity.Name] = append(index.byName[entity.Name], entity.ID)
		if len(entity.EvidenceIDs) > 0 {
			index.paths[entity.ID] = locators[entity.EvidenceIDs[0]]
		}
	}
	for i := range records.Claims {
		index.claims[records.Claims[i].ID] = &records.Claims[i]
	}
	superseded := map[string][]string{} // record -> the evidence of the edges that supersede it
	for i := range records.Relationships {
		edge := &records.Relationships[i]
		index.edgeIDs[edge.ID] = true
		index.types[edge.Type] = true
		index.edges[edge.Type] = append(index.edges[edge.Type], edge)
		from, to := index.entities[edge.From], index.entities[edge.To]
		switch {
		case edge.Type == "supersedes":
			superseded[edge.To] = append(superseded[edge.To], edge.EvidenceIDs...)
		case from == nil || to == nil || from.Type != "configuration":
		case edge.Type == "part_of" && to.Type != "configuration":
			index.parts[edge.To] = append(index.parts[edge.To], edge.From)
		case edge.Type == "references" && to.Type == "configuration":
			index.references[edge.From] = append(index.references[edge.From], edge.To)
		case edge.Type == "depends_on" && to.Type == "configuration":
			index.dependsOn[edge.From] = append(index.dependsOn[edge.From], edge.To)
		}
	}

	// Which rules are replaced: by a rule that says so, or with their record.
	byKey := map[string]*ruleAt{}
	for _, one := range rules {
		byKey[strings.TrimPrefix(one.record, "decision:")+"/"+one.rule.ID] = one
		status := index.claims["claim:"+one.record+"/status"]
		if by, ok := superseded[one.record]; ok {
			one.replaced, one.why = "superseded", by
		} else if status != nil && replacedStatus.MatchString(strings.TrimPrefix(status.Statement, "Recorded status: ")) {
			one.replaced, one.why = "superseded", status.EvidenceIDs
		}
	}
	out := pipeline.NewRecordBuilder(rulesLinkerID, core.SourceItem{}, "")
	// An edge is written once: two records of one ID would both be dropped.
	edge := func(kind, from, to string, asserted pipeline.Asserted) {
		id := pipeline.RelationshipID(kind, from, to)
		if index.edgeIDs[id] || from == to {
			return
		}
		index.edgeIDs[id] = true
		out.Relationship(kind, from, to, asserted)
	}
	cited := func(ids ...[]string) pipeline.Asserted {
		seen := map[string]bool{}
		var evidence []core.Evidence
		for _, list := range ids {
			for _, id := range list {
				if !seen[id] {
					seen[id] = true
					evidence = append(evidence, core.Evidence{ID: id})
				}
			}
		}
		return pipeline.Asserted{Evidence: evidence}
	}
	for _, one := range rules {
		if one.rule.Replaces == "" {
			continue
		}
		target := byKey[one.rule.Replaces]
		if target == nil {
			out.Claim(one.claim.ID+"/replaces-nothing", []string{one.record},
				"Rule `"+one.rule.ID+"` of "+recordKey(one.record)+" says it replaces `"+one.rule.Replaces+"`, and no rule of that ID was indexed.",
				pipeline.Asserted{Status: core.Unknown})
			continue
		}
		// A rule replaced in its turn still replaces the one before it; a superseded record's do not.
		if one.replaced != "superseded" && target.replaced == "" && target != one {
			target.replaced, target.why = strings.TrimPrefix(one.record, "decision:")+"/"+one.rule.ID, one.claim.EvidenceIDs
		}
	}

	for _, one := range rules {
		if one.replaced != "" {
			reason := "its record is superseded"
			if one.replaced != "superseded" {
				reason = "rule `" + one.replaced + "` replaces it"
			}
			asserted := cited(one.claim.EvidenceIDs, one.why)
			asserted.Status = core.ConfirmedFact
			out.Claim(one.claim.ID+"/replaced", []string{one.record},
				"Rule `"+one.rule.ID+"` of "+recordKey(one.record)+" is not held to the index: "+reason+".", asserted)
			continue
		}
		outcome := index.compare(one)
		subjects := []string{one.record}
		if outcome.subject != "" {
			subjects = append(subjects, outcome.subject)
		}
		where := ""
		if environment := one.rule.Environment(); environment != "" {
			where = " for `" + environment + "`"
		}
		said := "Rule `" + one.rule.ID + "` of " + recordKey(one.record)
		switch {
		case outcome.reason != "" || (!outcome.holds && len(outcome.evidence) == 0):
			reason := outcome.reason
			if reason == "" {
				reason = "the index holds no `" + one.rule.Attribute + "` of `" + one.rule.Subject + "`"
			}
			out.Claim(one.claim.ID+"/unchecked", subjects, said+" was not checked: "+reason+".", pipeline.Asserted{Status: core.Unknown})
		case outcome.holds:
			// Of an adopted record, what is so is what was decided; of another, only what is so.
			asserted := cited(one.claim.EvidenceIDs, outcome.evidence)
			if one.adopted {
				asserted.Status = core.ConfirmedDecision
			}
			out.Claim(one.claim.ID+"/holds", subjects, said+" holds: the index states `"+outcome.value+"`"+where+".", asserted)
			if one.adopted {
				edge("decided_by", outcome.subject, one.record, asserted)
			}
		case one.adopted:
			asserted := cited(one.claim.EvidenceIDs, outcome.evidence)
			asserted.Status = core.Conflict
			out.Claim(one.claim.ID+"/conflict", subjects, said+" does not hold: the index states `"+outcome.value+"`"+where+".", asserted)
			edge("contradicts", one.record, outcome.subject, asserted)
		default:
			asserted := cited(one.claim.EvidenceIDs, outcome.evidence)
			asserted.Status, asserted.Confidence = one.claim.Status, one.claim.Confidence
			out.Claim(one.claim.ID+"/differs", subjects, said+" asks for what the index does not state: the index states `"+outcome.value+"`"+where+".", asserted)
		}
	}

	// Rules held to each other.
	groups := map[string][]*ruleAt{}
	var order []string
	for _, one := range rules {
		if !one.adopted || one.replaced != "" {
			continue
		}
		key := one.rule.Subject + "\x00" + one.rule.Attribute + "\x00" + conditionKey(one.rule.When)
		if groups[key] == nil {
			order = append(order, key)
		}
		groups[key] = append(groups[key], one)
	}
	for _, key := range order {
		group := groups[key]
		for i := 0; i < len(group); i++ {
			for j := i + 1; j < len(group); j++ {
				a, b := group[i], group[j]
				if bothHold(a.rule, b.rule) {
					continue
				}
				asserted := cited(a.claim.EvidenceIDs, b.claim.EvidenceIDs)
				if len(asserted.Evidence) < 2 {
					continue
				}
				asserted.Status = core.Conflict
				out.Claim(a.claim.ID+"/against/"+b.record+"/"+b.rule.ID, []string{a.record, b.record},
					"Rule `"+a.rule.ID+"` of "+recordKey(a.record)+" and rule `"+b.rule.ID+"` of "+recordKey(b.record)+" cannot both hold.", asserted)
			}
		}
	}
	return out.Result(), nil
}

func recordKey(record string) string { return strings.TrimPrefix(record, "decision:") }

func conditionKey(when [][2]string) string {
	pairs := make([]string, len(when))
	for i, pair := range when {
		pairs[i] = pair[0] + "=" + jstext.ToLower(pair[1])
	}
	sort.Strings(pairs)
	return strings.Join(pairs, "&")
}

// compared is what a rule came to: a reason it was not compared, or whether it holds, the
// value the index states, the entity it states it of and the evidence of the value.
type compared struct {
	reason   string
	holds    bool
	value    string
	subject  string
	evidence []string
}

func (x ruleIndex) compare(one *ruleAt) compared {
	rule := one.rule
	for _, pair := range rule.When {
		if pair[0] != "environment" {
			return compared{reason: "the condition `" + pair[0] + "` is not compared"}
		}
	}
	candidates := x.byName[rule.Subject]
	if x.entities[rule.Subject] != nil {
		candidates = []string{rule.Subject}
	}
	if len(candidates) == 0 {
		return compared{reason: "nothing in the index is `" + rule.Subject + "`"}
	}
	// A name several sets of records share is the one beside the record (ADR 0186: a set of
	// records that is not at the top of its source is named by where it is).
	key := recordKey(one.record)
	if scope := key[:strings.LastIndexByte(key, '/')+1]; len(candidates) > 1 && scope != "" {
		var near []string
		for _, candidate := range candidates {
			if strings.HasPrefix(x.paths[candidate], scope) {
				near = append(near, candidate)
			}
		}
		if len(near) > 0 {
			candidates = near
		}
	}
	environment := rule.Environment()
	missing := environment != "" && !x.hasEnvironment(environment)
	if kind := x.edgeType(rule.Attribute); kind != "" {
		if missing {
			return compared{reason: "no environment `" + environment + "` is in the index"}
		}
		if len(candidates) > 1 {
			return compared{reason: "`" + rule.Subject + "` names " + strconv.Itoa(len(candidates)) + " entities of the index"}
		}
		return x.compareEdges(rule, candidates[0], kind)
	}
	if rule.Op == "must" || rule.Op == "must-not" {
		return compared{reason: "`" + rule.Op + "` of a value is what a program does, which the index does not state"}
	}
	// The setting: the subject itself when the attribute is its value, else its part of that name.
	var settings []string
	for _, candidate := range candidates {
		if rule.Attribute == "value" && (x.claims["claim:"+candidate+"/value"] != nil || x.claims["claim:"+candidate+"/default"] != nil) {
			settings = append(settings, candidate)
			continue
		}
		for _, part := range x.parts[candidate] {
			if x.entities[part].Name == rule.Attribute {
				settings = append(settings, part)
			}
		}
	}
	if len(settings) == 0 {
		return compared{reason: "the index states no value of `" + rule.Attribute + "` of `" + rule.Subject + "`"}
	}
	if len(settings) > 1 {
		return compared{reason: "`" + rule.Subject + "` names " + strconv.Itoa(len(settings)) + " entities of the index"}
	}
	setting := settings[0]
	// A value read through a variable may be another in each environment; one written out is the
	// same in all of them.
	var value string
	var evidence []string
	var ok bool
	throughVariable := x.claims["claim:"+setting+"/value"] == nil
	if throughVariable {
		value, evidence, ok = x.variable(setting, environment, 1, &throughVariable)
	} else {
		value, evidence, ok = x.valueOf(setting, environment, 0, &throughVariable)
	}
	if missing && throughVariable {
		return compared{reason: "no environment `" + environment + "` is in the index", subject: setting}
	}
	if !ok {
		return compared{reason: "the index states no value of `" + rule.Attribute + "` of `" + rule.Subject + "`", subject: setting}
	}
	scale := 1.0
	if factor, isBytes := byteUnits[rule.Unit]; isBytes && rule.Attribute == "value" {
		// A size in KiB, MiB or GiB, held to a constant written in bytes.
		scale = factor
	}
	holds, comparable := holdsFor(rule, normalValue(value), scale)
	if !comparable {
		return compared{reason: "the index states `" + value + "`, which cannot be compared with `" + rule.ValueText() + "`", subject: setting}
	}
	return compared{holds: holds, value: value, subject: setting, evidence: evidence}
}

var byteUnits = map[string]float64{"B": 1, "bytes": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30}

// edgeType is the type of the edges an attribute names: `imports` names `code:imports`.
func (x ruleIndex) edgeType(attribute string) string {
	if attribute == "part_of" || attribute == "value" {
		return ""
	}
	for _, kind := range []string{attribute, "code:" + attribute} {
		if x.types[kind] {
			return kind
		}
	}
	return ""
}

// compareEdges holds the targets of the edges of one type from a subject, and from what lies
// under it when it is a directory, to a rule. A target under the subject itself is not counted.
func (x ruleIndex) compareEdges(rule Rule, subject, kind string) compared {
	_, path, _ := strings.Cut(subject, ":")
	under := func(id string) bool {
		_, at, _ := strings.Cut(id, ":")
		return path != "" && (at == path || strings.HasPrefix(at, path+"/"))
	}
	targets := map[string][]string{}
	for _, edge := range x.edges[kind] {
		if edge.From != subject && !under(edge.From) || under(edge.To) {
			continue
		}
		_, name, _ := strings.Cut(edge.To, ":")
		targets[name] = append(targets[name], edge.EvidenceIDs...)
	}
	names := make([]string, 0, len(targets))
	for name := range targets {
		names = append(names, name)
	}
	sort.Strings(names)
	wanted := map[string]bool{}
	for _, value := range rule.Value {
		wanted[value] = true
	}
	var outside, inside []string
	for _, name := range names {
		if wanted[name] {
			inside = append(inside, name)
		} else {
			outside = append(outside, name)
		}
	}
	var holds bool
	var against []string // the targets that make it fail
	switch {
	case rule.Op == "in":
		holds, against = len(outside) == 0, outside
	case rule.Op == "not-in" || (rule.Op == "must-not" && len(rule.Value) > 0):
		holds, against = len(inside) == 0, inside
	case rule.Op == "must-not":
		holds, against = len(names) == 0, names
	case rule.Op == "must" && len(rule.Value) == 0:
		holds = len(names) > 0
	case rule.Op == "contains" || rule.Op == "must":
		holds = len(inside) == len(wanted)
		against = names
	case rule.Op == "=" && rule.IsList:
		holds = len(outside) == 0 && len(inside) == len(wanted)
		against = outside
		if len(outside) == 0 {
			against = names
		}
	default:
		return compared{reason: "`" + rule.Op + "` cannot be held to the `" + rule.Attribute + "` of `" + rule.Subject + "`"}
	}
	shown := names
	if !holds {
		shown = against
	}
	var evidence []string
	for i, name := range shown {
		if i == 8 {
			break
		}
		evidence = append(evidence, targets[name]...)
	}
	if len(evidence) > 32 {
		evidence = evidence[:32]
	}
	value := "[" + strings.Join(shown, ", ") + "]"
	if len(shown) > 8 {
		value = "[" + strings.Join(shown[:8], ", ") + ", and " + strconv.Itoa(len(shown)-8) + " more]"
	}
	return compared{holds: holds, value: value, subject: subject, evidence: evidence}
}

// hasEnvironment reports whether a file of the index lies in an environment of that name.
func (x ruleIndex) hasEnvironment(environment string) bool {
	for _, path := range x.paths {
		if inEnvironment(path, environment) {
			return true
		}
	}
	return false
}

// inEnvironment reports whether a path is of an environment: a directory of its name, or a file
// named for it (`env/prod/terraform.tfvars`, `infra/env/prod.tfvars`), as ADR 0060 reads them.
func inEnvironment(path, environment string) bool {
	segments := strings.Split(jstext.ToLower(path), "/")
	name := segments[len(segments)-1]
	if stem, _, found := strings.Cut(name, "."); found && stem == jstext.ToLower(environment) {
		return true
	}
	for _, segment := range segments[:len(segments)-1] {
		if segment == jstext.ToLower(environment) {
			return true
		}
	}
	return false
}

// valueOf is the value of a setting, in an environment when one is named: what it is set to,
// or, when that is a variable it reads, what the environment sets the variable to, else the
// variable's default.
func (x ruleIndex) valueOf(id, environment string, depth int, throughVariable *bool) (string, []string, bool) {
	stated := x.claims["claim:"+id+"/value"]
	if stated == nil || depth > 8 || !strings.HasPrefix(stated.Status, "confirmed_") {
		return "", nil, false
	}
	found := valueStatement.FindStringSubmatch(stated.Statement)
	if found == nil {
		return "", nil, false
	}
	value := strings.TrimSuffix(found[1], " in "+x.paths[id])
	for _, variable := range x.references[id] {
		if x.entities[variable].Name != value {
			continue
		}
		*throughVariable = true
		set, evidence, ok := x.variable(variable, environment, depth+1, throughVariable)
		return set, append(append([]string{}, stated.EvidenceIDs...), evidence...), ok
	}
	return value, stated.EvidenceIDs, true
}

func (x ruleIndex) variable(id, environment string, depth int, throughVariable *bool) (string, []string, bool) {
	if environment != "" {
		for _, target := range x.dependsOn[id] {
			if !inEnvironment(x.paths[target], environment) {
				continue
			}
			if value, evidence, ok := x.valueOf(target, environment, depth, throughVariable); ok {
				return value, evidence, true
			}
		}
	}
	if fallback := x.claims["claim:"+id+"/default"]; fallback != nil && strings.HasPrefix(fallback.Status, "confirmed_") {
		if found := defaultStatement.FindStringSubmatch(fallback.Statement); found != nil {
			return found[1], fallback.EvidenceIDs, true
		}
	}
	return "", nil, false
}

// A number worked out of numbers, as a constant of code is often written: `16 << 10`,
// `256 * 1024 * 1024`. Go gives `*` and `<<` one precedence, from the left.
var product = regexp.MustCompile(`^\d+(?:\s*(?:\*|<<)\s*\d+)*$`)
var productPart = regexp.MustCompile(`\*|<<|\d+`)

// normalValue is a value as the index states it, without the quotes of a string, and a number
// worked out of numbers worked out.
func normalValue(value string) string {
	value = strings.TrimSpace(value)
	if unquoted, err := strconv.Unquote(value); err == nil && strings.HasPrefix(value, `"`) {
		return unquoted
	}
	if product.MatchString(value) && strings.ContainsAny(value, "*<") {
		parts := productPart.FindAllString(value, -1)
		total, _ := strconv.ParseFloat(parts[0], 64)
		for i := 1; i+1 < len(parts); i += 2 {
			number, _ := strconv.ParseFloat(parts[i+1], 64)
			if parts[i] == "*" {
				total *= number
			} else {
				total *= math.Pow(2, number)
			}
		}
		return strconv.FormatFloat(total, 'f', -1, 64)
	}
	return value
}

func numberOf(text string) (float64, bool) {
	number, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(text), "_", ""), 64)
	return number, err == nil && !math.IsInf(number, 0) && !math.IsNaN(number)
}

func sameValue(a, b string, scale float64) bool {
	if x, ok := numberOf(a); ok {
		if y, ok := numberOf(b); ok {
			return x == y*scale
		}
	}
	return jstext.ToLower(a) == jstext.ToLower(b) && (isBoolean(a) || a == b)
}

func isBoolean(text string) bool {
	lower := jstext.ToLower(text)
	return lower == "true" || lower == "false"
}

// holdsFor compares a value the index states with a rule. The second result is false when they
// cannot be compared.
func holdsFor(rule Rule, value string, scale float64) (bool, bool) {
	switch rule.Op {
	case "=", "!=":
		if rule.IsList || len(rule.Value) != 1 {
			return false, false
		}
		return sameValue(value, rule.Value[0], scale) == (rule.Op == "="), true
	case "<", "<=", ">", ">=":
		have, ok := numberOf(value)
		want, wanted := numberOf(rule.ValueText())
		if !ok || !wanted || rule.IsList {
			return false, false
		}
		want *= scale
		switch rule.Op {
		case "<":
			return have < want, true
		case "<=":
			return have <= want, true
		case ">":
			return have > want, true
		}
		return have >= want, true
	case "in", "not-in":
		found := false
		for _, one := range rule.Value {
			found = found || sameValue(value, one, scale)
		}
		return found == (rule.Op == "in"), true
	}
	return false, false
}

// bothHold reports whether some value could hold to two rules of the same subject, attribute
// and condition. What it cannot tell, it takes for yes.
func bothHold(a, b Rule) bool {
	if (a.Op == "must" && b.Op == "must-not") || (a.Op == "must-not" && b.Op == "must") {
		return a.ValueText() != b.ValueText()
	}
	scale := 1.0
	if a.Unit != b.Unit {
		from, isA := byteUnits[a.Unit]
		to, isB := byteUnits[b.Unit]
		if !isA || !isB {
			return true
		}
		scale = to / from
	}
	// a's values in b's unit: a value of b, times scale, is in a's unit.
	if b.Op == "=" && !b.IsList && len(b.Value) == 1 {
		a, b = b, a
		scale = 1 / scale
	}
	if a.Op == "=" && !a.IsList && len(a.Value) == 1 {
		// Is the value of a one b allows? b's value is scaled into a's unit.
		holds, comparable := holdsFor(b, a.Value[0], scale)
		return holds || !comparable
	}
	lowA, highA, okA := boundsOf(a, 1)
	lowB, highB, okB := boundsOf(b, scale)
	if okA && okB {
		low, high := maxBound(lowA, lowB), minBound(highA, highB)
		return low.value < high.value || (low.value == high.value && !low.strict && !high.strict)
	}
	if a.Op == "in" && b.Op == "in" {
		for _, one := range a.Value {
			for _, other := range b.Value {
				if sameValue(one, other, scale) {
					return true
				}
			}
		}
		return false
	}
	return true
}

type bound struct {
	value  float64
	strict bool
}

func boundsOf(rule Rule, scale float64) (bound, bound, bool) {
	value, ok := numberOf(rule.ValueText())
	if !ok || rule.IsList {
		return bound{}, bound{}, false
	}
	value *= scale
	low, high := bound{value: math.Inf(-1)}, bound{value: math.Inf(1)}
	switch rule.Op {
	case "<":
		high = bound{value, true}
	case "<=":
		high = bound{value, false}
	case ">":
		low = bound{value, true}
	case ">=":
		low = bound{value, false}
	default:
		return bound{}, bound{}, false
	}
	return low, high, true
}

func maxBound(a, b bound) bound {
	if a.value > b.value || (a.value == b.value && a.strict) {
		return a
	}
	return b
}

func minBound(a, b bound) bound {
	if a.value < b.value || (a.value == b.value && a.strict) {
		return a
	}
	return b
}
