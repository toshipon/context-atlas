package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A decision record that names the tests that go with it (ADR 0194), in three languages, and
// names that lead to none.
var heldByFiles = []string{
	"go.mod", "module example.com/shop\n\ngo 1.26\n",
	"src/queue/queue_test.go", "package queue\n\nimport \"testing\"\n\nfunc TestKeepsTheOrder(t *testing.T) {}\n",
	"web/queue.test.ts", "import { it } from 'vitest';\n\nit('keeps the order, always', () => {});\nit('drops the oldest', () => {});\n",
	"tools/test_queue.py", "def test_keeps_the_order():\n    pass\n",
	"tools/queue_test.rb", "it 'keeps the order' do\nend\n",
	"docs/adr/0001-queue.md", "---\nstatus: accepted\nheld_by:\n" +
		"  - src/queue/queue_test.go#TestKeepsTheOrder\n" +
		"  - \"web/queue.test.ts#keeps the order, always\"\n" +
		"  - tools/test_queue.py#test_keeps_the_order\n" +
		"  - src/queue/queue_test.go#TestIsNotThere\n" +
		"  - src/queue/gone_test.go#TestKeepsTheOrder\n" +
		"  - tools/queue_test.rb#keeps the order\n" +
		"  - TestKeepsTheOrder\n" +
		"---\n\n# ADR 0001: The queue\n\n## Context\n\nOrders come in order.\n\n## Decision\n\nThe queue keeps the order.\n",
}

// testsNamed are the claims of the index on the tests a record names, by the end of their ID.
func (p *testProject) testsNamed() map[string]string {
	p.t.Helper()
	index, err := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	if err != nil {
		p.t.Fatal(err)
	}
	out := map[string]string{}
	for _, claim := range at(index, "claims").([]any) {
		if id, ok := strings.CutPrefix(at(claim, "id").(string), "claim:decision:adr-0001/held-by"); ok {
			var evidence []string
			for _, one := range at(claim, "evidenceIds").([]any) {
				evidence = append(evidence, strings.TrimPrefix(one.(string), "ev:"))
			}
			out[id] = at(claim, "status").(string) + ": " + at(claim, "statement").(string) + " " + strings.Join(evidence, " ")
		}
	}
	return out
}

func TestTheTestsARecordNamesAreLookedUp(t *testing.T) {
	p := builtProject(t, heldByFiles...)
	claims := p.testsNamed()
	const unread = "; what it checks and whether it passes were not read. docs/adr/0001-queue.md#L"
	for id, want := range map[string]string{
		"/1":           "confirmed_fact: The record names the test `TestKeepsTheOrder` of `src/queue/queue_test.go`. docs/adr/0001-queue.md#L4",
		"/1/there":     "confirmed_fact: The test `TestKeepsTheOrder` the record names is in `src/queue/queue_test.go`" + unread + "4 src/queue/queue_test.go#L5",
		"/2/there":     "confirmed_fact: The test `keeps the order, always` the record names is in `web/queue.test.ts`" + unread + "5 web/queue.test.ts#L3",
		"/3/there":     "confirmed_fact: The test `test_keeps_the_order` the record names is in `tools/test_queue.py`" + unread + "6 tools/test_queue.py#L1",
		"/4/not-found": "unknown: The test `TestIsNotThere` the record names was not found: `src/queue/queue_test.go` has no test of that name. ",
		"/5/not-found": "unknown: The test `TestKeepsTheOrder` the record names was not found: `src/queue/gone_test.go` is not in the index. ",
		"/6/not-found": "unknown: The test `keeps the order` the record names was not found: the names of the tests of `tools/queue_test.rb` are not read. ",
		"-unread/10":   "unknown: An entry of `held_by` in the front matter, on line 10, was not read: it is not a path, `#` and the name of a test. ",
	} {
		if claims[id] != want {
			t.Errorf("%s:\n got %q\nwant %q", id, claims[id], want)
		}
	}
	expect(t, "claims", len(claims), 13)
	// The evidence of the test is a line that can be checked.
	if _, text, _ := p.atlas("status", "--verify"); !strings.Contains(text, "(0 stale, 0 inaccessible)") {
		t.Errorf("the evidence does not verify: %s", text)
	}
}

// A decision is never said to be kept, or held, because a test of the name is there.
func TestATestThatIsThereDoesNotSayThatTheDecisionIsKept(t *testing.T) {
	p := builtProject(t, heldByFiles...)
	for _, argv := range [][]string{{"inspect", "decision:adr-0001"}, {"--lang", "ja", "inspect", "decision:adr-0001"}} {
		_, text, _ := p.atlas(argv...)
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "TestKeepsTheOrder") && (strings.Contains(line, "守られて") || strings.Contains(line, "holds") || strings.Contains(line, "is held")) {
				t.Errorf("%v says it is kept: %s", argv, line)
			}
		}
	}
	if _, text, _ := p.atlas("--lang", "ja", "inspect", "decision:adr-0001"); !strings.Contains(text, "何を確かめるテストか、通るかどうかは読んでいません") {
		t.Errorf("it does not say what was not read: %s", text)
	}
}

func TestATestThatGetsAnotherNameIsOpen(t *testing.T) {
	p := builtProject(t, heldByFiles...)
	p.settle()
	p.index()
	path := "src/queue/queue_test.go"
	p.write(path, strings.Replace(p.read(path), "TestKeepsTheOrder", "TestKeepsOrder", 1))
	p.settle()
	if got := p.index(); got.mode != "incremental" || got.reused == 0 {
		t.Errorf("%+v", got)
	}
	claims := p.testsNamed()
	if claims["/1/there"] != "" || !strings.HasPrefix(claims["/1/not-found"], "unknown: The test `TestKeepsTheOrder` the record names was not found: `"+path+"` has no test of that name.") {
		t.Errorf("after the test got another name: %q %q", claims["/1/there"], claims["/1/not-found"])
	}
	p.equalsFull()
	// It is on the page of what is open, for a person to fill.
	p.atlas("explore")
	found := false
	for _, item := range at(dataOfPage(t, p.read(".atlas/explorer.html")), "audit.items").([]any) {
		found = found || at(item, "recordId") == "claim:decision:adr-0001/held-by/1/not-found" && at(item, "fillable") == true
	}
	expect(t, "listed as open", found, true)
	// The name of a test no record names is not kept in the clear.
	if strings.Contains(p.read(".atlas/atlas-state.jsonl"), "drops the oldest") {
		t.Error("the state keeps the name of a test")
	}
	// What a superseded record names is not looked up.
	p.write("docs/adr/0002-no-queue.md", "---\nstatus: accepted\nsupersedes: [adr-0001]\n---\n\n# ADR 0002: No queue\n\n## Decision\n\nNo queue.\n")
	p.index()
	for id := range p.testsNamed() {
		if strings.HasSuffix(id, "/not-found") || strings.HasSuffix(id, "/there") {
			t.Errorf("of a superseded record: %s", id)
		}
	}
}
