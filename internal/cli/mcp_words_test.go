package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A tool of `atlas mcp` reads no word of a text whose source does not let an agent read it
// (`agentAccess`), and the command line, which a person reads, reads them all: the one place a
// tool returns something else than its command prints (ADR 0102). "Failover is automatic." is a
// line of ADR 0005 of the AWS fixture that no record says.
func TestAToolReadsOnlyTheWordsOfTextsAnAgentMayRead(t *testing.T) {
	found := func(data jsonx.Object) bool {
		hits, _ := at(data, "hits").([]any)
		return len(hits) > 0 && at(hits[0], "id") == "decision:adr-0005"
	}
	seeded := func(data jsonx.Object) bool {
		seeds, _ := at(data, "seeds").([]any)
		return len(seeds) > 0 && at(seeds[0], "id") == "decision:adr-0005"
	}
	for _, access := range []bool{false, true} {
		config := `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","description":"Fixture","agentAccess":` + map[bool]string{false: "false", true: "true"}[access] + `}]}`
		p := fixture(t, "synthetic-aws-project", config)
		label := map[bool]string{false: "without agentAccess", true: "with agentAccess"}[access]

		_, command := p.printed("search", "failover")
		_, question := p.printed("context", "failover")
		if !found(command) || !seeded(question) {
			t.Errorf("%s: the command does not read the text: %v / %v", label, at(command, "hits"), at(question, "seeds"))
		}

		s := p.mcp(BuiltInDomains)
		tool := s.call("search", jsonx.Object{{Key: "query", Value: "failover"}})
		asked := s.call("context", jsonx.Object{{Key: "question", Value: "failover"}})
		s.end()
		if found(tool.data) != access {
			t.Errorf("%s: the search tool finds by a word of the text: %v", label, found(tool.data))
		}
		if !asked.isError && seeded(asked.data) != access {
			t.Errorf("%s: the context tool starts from a word of the text: %v", label, at(asked.data, "seeds"))
		}
		if access && jsonx.Stringify(tool.data, 0) != jsonx.Stringify(command, 0) {
			t.Errorf("with agentAccess the tool is not what the command prints:\n%s", firstDifference(jsonx.Stringify(tool.data, 1), jsonx.Stringify(command, 1)))
		}
		if !access && strings.Contains(jsonx.Stringify(tool.data, 0), `"field":"text"`) {
			t.Errorf("the tool says it read a text: %s", jsonx.Stringify(tool.data, 0))
		}
	}
}
