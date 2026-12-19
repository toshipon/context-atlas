package domaindocs

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const ruled = `---
status: accepted
rules:
  - id: db-logs
    quote: Keep the audit logs of the database for 30 days
    subject: db
    attribute: log_retention_days
    op: '>='
    value: 30
    unit: days
    when: { environment: prod }
  - id: engines
    quote: "in production, and the engine is one of"
    subject: db
    attribute: engine
    op: in
    value:
      - postgres
      - mysql
  - id: no-value
    quote: Keep
    subject: db
    attribute: port
    op: '='
---
# Logs

## Decision

Keep the audit logs of the database for 30 days in production, and
the engine is one of two.

## Context

An audit asks for a month.
`

func ruleClaims(result core.ExtractionResult) map[string]core.Claim {
	out := map[string]core.Claim{}
	for _, claim := range result.Claims {
		if strings.Contains(claim.ID, "/rule") {
			out[claim.ID] = claim
		}
	}
	return out
}

func TestTheRulesOfARecordAreClaimsOnTheLinesTheyQuote(t *testing.T) {
	claims := ruleClaims(extract(t, DecisionRecordExtractor{}, "docs/adr/0007-logs.md", ruled))
	logs := claims["claim:decision:adr-0007/rule/db-logs"]
	if logs.Statement != "Rule `db-logs`: `log_retention_days` of `db` `>=` `30` `days`, when `environment` is `prod`." ||
		logs.Status != core.ConfirmedDecision || strings.Join(logs.EvidenceIDs, ",") != "ev:docs/adr/0007-logs.md#L30" {
		t.Errorf("db-logs: %+v", logs)
	}
	// A quote that runs over a line break is found, and cites both lines.
	engines := claims["claim:decision:adr-0007/rule/engines"]
	if engines.Statement != "Rule `engines`: `engine` of `db` `in` `[postgres, mysql]`." || strings.Join(engines.EvidenceIDs, ",") != "ev:docs/adr/0007-logs.md#L30-31" {
		t.Errorf("engines: %+v", engines)
	}
	// A rule says the value it needs; the record says on which line it was not read.
	unread := claims["claim:decision:adr-0007/rule-unread/20"]
	if unread.Status != core.Unknown || unread.Statement != "A rule of the front matter, on line 20, was not read: it has no `value`." {
		t.Errorf("unread: %+v", unread)
	}
	if len(claims) != 3 {
		t.Errorf("claims: %v", claims)
	}
	for _, claim := range claims {
		if rule, ok := RuleOfStatement(claim.Statement); ok && rule.Statement() != claim.Statement {
			t.Errorf("%q is read back as %q", claim.Statement, rule.Statement())
		}
	}
}

func TestARuleThatCannotBeReadIsAWarningAndNotARule(t *testing.T) {
	for _, test := range []struct{ rule, said string }{
		{"  - id: a\n    subject: db\n    attribute: port\n    op: '='\n    value: 1", "on line 3, was not read: it has no `quote`"},
		{"  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: about\n    value: 1", "on line 7, was not read: its `op` is not one of =, !=, <, <=, >, >=, in, not-in, contains, must, must-not"},
		{"  - id: a b\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: 1", "on line 3, was not read: its `id` is not one word"},
		{"  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: 1\n    owner: me", "on line 9, was not read: `owner` is not a key of a rule"},
		{"  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: 1\n    when: prod", "on line 9, was not read: its `when` is not a map"},
		{"  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: { a: 1 }", "on line 8, was not read: its `value` is not a word, a number, a boolean or a list of them"},
		{"  - id: a\n    quote: Keep\n    subject: db `x`\n    attribute: port\n    op: '='\n    value: 1", "on line 5, was not read: its `subject` holds a backtick"},
		{"  - id: a\n    quote: nowhere\n    subject: db\n    attribute: port\n    op: '='\n    value: 1", "on line 4, was not read: its quote is not in the Decision section"},
		{"  - id: a\n    quote: the\n    subject: db\n    attribute: port\n    op: '='\n    value: 1", "on line 4, was not read: its quote is in the Decision section 2 times"},
		{"  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: 1\n    replaces: 0003", "on line 9, was not read: its `replaces` does not name a record and a rule"},
		{"  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: 1\n  - id: a\n    quote: Keep\n    subject: db\n    attribute: port\n    op: '='\n    value: 2", "on line 9, was not read: another rule of the record has its `id`"},
		{"  - id: a\n   quote: Keep", "on line 4, was not read: the line cannot be read"},
	} {
		text := "---\nrules:\n" + test.rule + "\n---\n# T\n\n## Decision\n\nKeep the port of the database.\n"
		claims := ruleClaims(extract(t, DecisionRecordExtractor{}, "docs/adr/0001-t.md", text))
		var said []string
		for _, claim := range claims {
			if strings.Contains(claim.ID, "/rule-unread/") {
				said = append(said, claim.Statement)
			}
		}
		if len(said) != 1 || said[0] != "A rule of the front matter, "+test.said+"." {
			t.Errorf("%q:\n got %q\nwant %q", test.rule, said, test.said)
		}
	}
}

// rulesProject is the project of the settings linker's tests with decision records beside it.
func rulesProject(t *testing.T, documents map[string]string) core.ExtractionResult {
	t.Helper()
	p := newSettingsProject()
	// A file of values sets the variable in production.
	p.entity("config:env/prod.tfvars/log_days", "configuration", "log_days", "log_days of env/prod.tfvars.", evidenceOn("env/prod.tfvars", 1))
	p.edge("depends_on", "config:var.log_days", "config:env/prod.tfvars/log_days")
	p.claim("claim:config:env/prod.tfvars/log_days/value", "config:env/prod.tfvars/log_days", "log_days is 30 in env/prod.tfvars.", evidenceOn("env/prod.tfvars", 1))
	p.entity("config:env/dev.tfvars/other", "configuration", "other", "other of env/dev.tfvars.", evidenceOn("env/dev.tfvars", 1))
	// A constant, and the imports of a directory.
	p.entity("const:store/limits.go/MaxBytes", "code:constant", "MaxBytes", "A constant.", evidenceOn("store/limits.go", 3))
	p.claim("claim:const:store/limits.go/MaxBytes/value", "const:store/limits.go/MaxBytes", "MaxBytes is 16 * 1024 * 1024 in store/limits.go.", evidenceOn("store/limits.go", 3))
	for _, path := range []string{"dir:core", "dir:text", "dir:query", "file:core/a.go", "file:core/b.go"} {
		p.entity(path, "code:directory", path[strings.Index(path, ":")+1:], "A part.", evidenceOn(path[strings.Index(path, ":")+1:], 1))
	}
	for _, edge := range [][2]string{{"file:core/a.go", "dir:text"}, {"file:core/b.go", "dir:query"}, {"file:core/b.go", "file:core/a.go"}} {
		p.records.Relationships = append(p.records.Relationships, core.Relationship{ID: pipeline.RelationshipID("code:imports", edge[0], edge[1]), Type: "code:imports", From: edge[0], To: edge[1], Assertion: asserted(core.ConfirmedFact, evidenceOn(edge[0][5:], 2))})
	}
	decisions := recordsOf(t, documents)
	p.records.Evidence = append(p.records.Evidence, decisions.Evidence...)
	p.records.Entities = append(p.records.Entities, decisions.Entities...)
	p.records.Claims = append(p.records.Claims, decisions.Claims...)
	p.records.Relationships = append(p.records.Relationships, decisions.Relationships...)
	relations := link(t, p.records)
	p.records.Relationships = append(p.records.Relationships, relations.Relationships...)
	result, err := NewRulesLinker().Link(pipeline.LinkInput{Records: p.records})
	if err != nil {
		t.Fatal(err)
	}
	for _, claim := range result.Claims {
		if !core.Valid(core.ClaimSchema, claim.JSON()) {
			t.Errorf("%s breaks the schema: %+v", claim.ID, claim)
		}
		if rule := core.EvidenceRules[claim.Status]; len(claim.EvidenceIDs) < rule.Min || len(claim.EvidenceIDs) > rule.Max {
			t.Errorf("%s has %d evidence as %s", claim.ID, len(claim.EvidenceIDs), claim.Status)
		}
	}
	for _, edge := range result.Relationships {
		if !core.Valid(core.RelationshipSchema, edge.JSON()) {
			t.Errorf("%s breaks the schema: %+v", edge.ID, edge)
		}
	}
	return result
}

// record writes a decision record with rules: each rule is the lines of its keys, the quote
// being the whole Decision section.
func record(status, decision string, rules ...string) string {
	text := "---\nstatus: " + status + "\nrules:\n"
	for _, rule := range rules {
		text += "  - quote: " + decision + "\n"
		for _, line := range strings.Split(rule, "; ") {
			text += "    " + line + "\n"
		}
	}
	return text + "---\n# A record\n\n## Decision\n\n" + decision + "\n"
}

func outcomes(result core.ExtractionResult) []string {
	var out []string
	for _, claim := range result.Claims {
		out = append(out, claim.ID+" "+claim.Status+": "+claim.Statement)
	}
	for _, edge := range result.Relationships {
		out = append(out, edge.From+" "+edge.Type+" "+edge.To+" "+edge.Status)
	}
	sort.Strings(out)
	return out
}

func TestARuleIsHeldToTheValueTheIndexStates(t *testing.T) {
	result := rulesProject(t, map[string]string{
		"docs/adr/0001-a.md": record("accepted", "Keep logs a month in production, a week elsewhere.",
			"id: prod; subject: db; attribute: log_retention_days; op: '='; value: 30; unit: days; when: { environment: prod }",
			"id: default; subject: db; attribute: log_retention_days; op: '='; value: 7; unit: days",
			"id: stg; subject: db; attribute: log_retention_days; op: '='; value: 7; when: { environment: stg }",
			"id: port; subject: resource:db; attribute: port; op: '!='; value: 5432",
			"id: size; subject: MaxBytes; attribute: value; op: '<='; value: 8; unit: MiB",
			"id: core; subject: dir:core; attribute: imports; op: in; value: [text]",
			"id: never; subject: dir:core; attribute: imports; op: not-in; value: [store]",
			"id: nothing; subject: queue; attribute: depth; op: '<'; value: 5",
			"id: engine; subject: cache; attribute: engine; op: '<'; value: 5",
			"id: behaviour; subject: db; attribute: port; op: must",
		),
		"docs/adr/0002-b.md": record("proposed", "Raise the port.", "id: port; subject: db; attribute: port; op: '='; value: 6000"),
	})
	want := []string{
		"claim:decision:adr-0001/rule/behaviour/unchecked unknown: Rule `behaviour` of adr-0001 was not checked: `must` of a value is what a program does, which the index does not state.",
		"claim:decision:adr-0001/rule/core/conflict conflict: Rule `core` of adr-0001 does not hold: the index states `[query]`.",
		"claim:decision:adr-0001/rule/default/holds confirmed_decision: Rule `default` of adr-0001 holds: the index states `7`.",
		"claim:decision:adr-0001/rule/engine/unchecked unknown: Rule `engine` of adr-0001 was not checked: the index states `\"x\"`, which cannot be compared with `5`.",
		"claim:decision:adr-0001/rule/never/holds confirmed_decision: Rule `never` of adr-0001 holds: the index states `[query, text]`.",
		"claim:decision:adr-0001/rule/nothing/unchecked unknown: Rule `nothing` of adr-0001 was not checked: nothing in the index is `queue`.",
		"claim:decision:adr-0001/rule/port/conflict conflict: Rule `port` of adr-0001 does not hold: the index states `5432`.",
		"claim:decision:adr-0001/rule/prod/holds confirmed_decision: Rule `prod` of adr-0001 holds: the index states `30` for `prod`.",
		"claim:decision:adr-0001/rule/size/conflict conflict: Rule `size` of adr-0001 does not hold: the index states `16 * 1024 * 1024`.",
		"claim:decision:adr-0001/rule/stg/unchecked unknown: Rule `stg` of adr-0001 was not checked: no environment `stg` is in the index.",
		"claim:decision:adr-0002/rule/port/differs proposal: Rule `port` of adr-0002 asks for what the index does not state: the index states `5432`.",
		"config:db/log_retention_days decided_by decision:adr-0001 confirmed_decision",
		"decision:adr-0001 contradicts config:db/port conflict",
		"decision:adr-0001 contradicts const:store/limits.go/MaxBytes conflict",
		"decision:adr-0001 contradicts dir:core conflict",
		"dir:core decided_by decision:adr-0001 confirmed_decision",
	}
	if got := outcomes(result); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("outcomes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The conflict cites the rule and the lines that set the value.
	for _, claim := range result.Claims {
		if claim.ID == "claim:decision:adr-0001/rule/port/conflict" && strings.Join(claim.EvidenceIDs, ",") != "ev:docs/adr/0001-a.md#L73,ev:main.tf#L5" {
			t.Errorf("evidence of the conflict: %v", claim.EvidenceIDs)
		}
	}
}

func TestRulesAreHeldToEachOther(t *testing.T) {
	result := rulesProject(t, map[string]string{
		"docs/adr/0001-a.md": record("accepted", "Ports below 6000.", "id: port; subject: db; attribute: port; op: '<'; value: 6000", "id: size; subject: MaxBytes; attribute: value; op: '<='; value: 16; unit: MiB"),
		// Says another value, and does not say it replaces the first.
		"docs/adr/0002-b.md": record("accepted", "Port 7000.", "id: port; subject: db; attribute: port; op: '='; value: 7000"),
		// Says it replaces it: the first is not compared, and neither are two rules of it.
		"docs/adr/0003-c.md": record("accepted", "Sizes of 32 MiB.", "id: size; subject: MaxBytes; attribute: value; op: '='; value: 32768; unit: KiB; replaces: adr-0001/size", "id: gone; subject: db; attribute: ttl; op: '='; value: 1; replaces: adr-0009/port"),
		// A proposal is compared with nothing.
		"docs/adr/0004-d.md": record("proposed", "Port 8000.", "id: port; subject: db; attribute: port; op: '='; value: 8000"),
		// A record another supersedes is not compared, with the index or with others.
		"docs/adr/0005-e.md": record("superseded", "Port 9000.", "id: port; subject: db; attribute: port; op: '='; value: 9000"),
	})
	var got []string
	for _, line := range outcomes(result) {
		if strings.Contains(line, "/against/") || strings.Contains(line, "/size/") || strings.Contains(line, "replaces-nothing") || strings.Contains(line, "adr-0005") {
			got = append(got, line)
		}
	}
	want := []string{
		"claim:decision:adr-0001/rule/port/against/decision:adr-0002/port conflict: Rule `port` of adr-0001 and rule `port` of adr-0002 cannot both hold.",
		"claim:decision:adr-0001/rule/size/replaced confirmed_fact: Rule `size` of adr-0001 is not held to the index: rule `adr-0003/size` replaces it.",
		"claim:decision:adr-0003/rule/gone/replaces-nothing unknown: Rule `gone` of adr-0003 says it replaces `adr-0009/port`, and no rule of that ID was indexed.",
		"claim:decision:adr-0003/rule/size/conflict conflict: Rule `size` of adr-0003 does not hold: the index states `16 * 1024 * 1024`.",
		"claim:decision:adr-0005/rule/port/replaced confirmed_fact: Rule `port` of adr-0005 is not held to the index: its record is superseded.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("outcomes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A rule another replaces is not held to the index whatever the standing of the record that
// replaces it, as a record another supersedes is not (ADR 0186): a value that moved on is no
// conflict. The rule that replaces it is held to the index as any other.
func TestARuleAProposalReplacesIsNotHeldToTheIndex(t *testing.T) {
	result := rulesProject(t, map[string]string{
		"docs/adr/0001-a.md": record("accepted", "Sizes of 16 MiB.", "id: size; subject: MaxBytes; attribute: value; op: '<='; value: 8; unit: MiB"),
		"docs/adr/0002-b.md": record("proposed", "Sizes of 16 MiB.", "id: size; subject: MaxBytes; attribute: value; op: '<='; value: 16; unit: MiB; replaces: adr-0001/size"),
	})
	var got []string
	for _, line := range outcomes(result) {
		if strings.Contains(line, "/size/") {
			got = append(got, line)
		}
	}
	want := []string{
		"claim:decision:adr-0001/rule/size/replaced confirmed_fact: Rule `size` of adr-0001 is not held to the index: rule `adr-0002/size` replaces it.",
		"claim:decision:adr-0002/rule/size/holds confirmed_fact: Rule `size` of adr-0002 holds: the index states `16 * 1024 * 1024`.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("outcomes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, edge := range result.Relationships {
		if edge.From == "decision:adr-0001" || edge.To == "decision:adr-0001" {
			t.Errorf("an edge of the replaced rule: %s %s %s", edge.From, edge.Type, edge.To)
		}
	}
}

func TestTwoRulesCanBothHoldOrNot(t *testing.T) {
	for _, test := range []struct {
		a, b string
		both bool
	}{
		{"= 5", "= 5", true}, {"= 5", "= 6", false}, {"= 5", "<= 5", true}, {"= 5", "< 5", false},
		{">= 5", "<= 5", true}, {"> 5", "<= 5", false}, {"> 5", "< 9", true}, {"!= 5", "= 5", false},
		{"= Retain", "= retain", false}, {"= true", "= TRUE", true}, {"in a,b", "= c", false}, {"in a,b", "in b,c", true},
		{"in a", "in b", false}, {"must x", "must-not x", false}, {"must x", "must-not y", true},
	} {
		rule := func(text string) Rule {
			op, value, _ := strings.Cut(text, " ")
			out := Rule{Op: op, Value: []string{value}}
			if op == "in" {
				out.Value, out.IsList = strings.Split(value, ","), true
			}
			return out
		}
		if got := bothHold(rule(test.a), rule(test.b)); got != test.both {
			t.Errorf("%s and %s: both hold %v", test.a, test.b, got)
		}
	}
	// Sizes in two units are compared in one.
	if bothHold(Rule{Op: "<=", Value: []string{"1"}, Unit: "MiB"}, Rule{Op: "=", Value: []string{"1024"}, Unit: "KiB"}) != true ||
		bothHold(Rule{Op: "<", Value: []string{"1"}, Unit: "MiB"}, Rule{Op: "=", Value: []string{"1024"}, Unit: "KiB"}) != false {
		t.Error("units")
	}
}

// A name two sets of records share is the one beside the record whose rule names it.
func TestTheSubjectOfARuleIsTheOneBesideItsRecord(t *testing.T) {
	p := &settingsProject{documents: map[string]string{}}
	for _, at := range []string{"shop", "bank"} {
		p.entity("resource:"+at+"/db", "test:store", "db", "A store", evidenceOn(at+"/main.tf", 1))
		p.entity("config:"+at+"/db/port", "configuration", "port", "port of db.", evidenceOn(at+"/main.tf", 2))
		p.edge("part_of", "config:"+at+"/db/port", "resource:"+at+"/db")
	}
	p.claim("claim:config:shop/db/port/value", "config:shop/db/port", "port is 5432.", evidenceOn("shop/main.tf", 2))
	p.claim("claim:config:bank/db/port/value", "config:bank/db/port", "port is 6000.", evidenceOn("bank/main.tf", 2))
	decisions := recordsOf(t, map[string]string{
		"bank/docs/adr/0001-a.md": record("accepted", "Port 6000.", "id: port; subject: db; attribute: port; op: '='; value: 6000"),
		"docs/adr/0001-a.md":      record("accepted", "Port 6000.", "id: port; subject: db; attribute: port; op: '='; value: 6000"),
	})
	p.records.Evidence = append(p.records.Evidence, decisions.Evidence...)
	p.records.Entities = append(p.records.Entities, decisions.Entities...)
	p.records.Claims = append(p.records.Claims, decisions.Claims...)
	result, err := NewRulesLinker().Link(pipeline.LinkInput{Records: p.records})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, claim := range result.Claims {
		said = append(said, claim.Statement)
	}
	sort.Strings(said)
	want := []string{
		"Rule `port` of adr-0001 was not checked: `db` names 2 entities of the index.",
		"Rule `port` of bank/adr-0001 holds: the index states `6000`.",
	}
	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Errorf("said:\n%s\nwant:\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
}

// A value written out is the same in every environment, so a rule of an environment the index
// does not know holds to it; a variable is a subject of its own; a shift is a number.
func TestValuesARuleIsHeldTo(t *testing.T) {
	result := rulesProject(t, map[string]string{
		"docs/adr/0001-a.md": record("accepted", "Values.",
			"id: port; subject: db; attribute: port; op: '='; value: 5432; when: { environment: stg }",
			"id: days; subject: config:var.log_days; attribute: value; op: '>='; value: 7",
			"id: days-prod; subject: var.log_days; attribute: value; op: '='; value: 30; when: { environment: prod }",
		),
	})
	var got []string
	for _, line := range outcomes(result) {
		if strings.HasPrefix(line, "claim:") {
			got = append(got, line)
		}
	}
	want := []string{
		"claim:decision:adr-0001/rule/days-prod/holds confirmed_decision: Rule `days-prod` of adr-0001 holds: the index states `30` for `prod`.",
		"claim:decision:adr-0001/rule/days/holds confirmed_decision: Rule `days` of adr-0001 holds: the index states `7`.",
		"claim:decision:adr-0001/rule/port/holds confirmed_decision: Rule `port` of adr-0001 holds: the index states `5432` for `stg`.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("outcomes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for value, want := range map[string]string{"16 << 10": "16384", "256 * 1024 * 1024": "268435456", "2 * 3 << 1": "12", `"x"`: "x", "var.a": "var.a"} {
		if got := normalValue(value); got != want {
			t.Errorf("%s is %s, want %s", value, got, want)
		}
	}
}
