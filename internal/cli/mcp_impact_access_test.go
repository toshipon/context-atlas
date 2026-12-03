package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The tool impact of the server reads no file of a source that lacks agentAccess (ADR 0102): the
// impact of a constant says that its uses are not analysed and names no line that uses it, and the
// file is not read at all. The command line, which a person reads, reads it as before.
func TestTheImpactOfTheServerReadsNoFileWithoutAgentAccess(t *testing.T) {
	p := builtProject(t, changeStartFiles...)
	if strings.Contains(p.read(".atlas/config.json"), `"agentAccess": true`) {
		t.Fatal("the source gives agentAccess: the test sees nothing")
	}
	id := "const:internal/cli/ask.go/defaultAskTimeout"
	if _, data := p.json("impact", id); at(data, "usedAt") == nil {
		t.Fatal("the command line names no use: the test sees nothing")
	}

	var read []string
	textRead = func(fileID string) { read = append(read, fileID) }
	defer func() { textRead = func(string) {} }()
	session := p.mcp(BuiltInDomains)
	session.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	result := session.call("impact", jsonx.Object{{Key: "entityId", Value: id}})
	session.end()
	if len(read) != 0 {
		t.Errorf("the server read %v", read)
	}
	if result.data.Has("usedAt") {
		t.Errorf("usedAt = %s", jsonx.Stringify(at(result.data, "usedAt"), 0))
	}
	reasons, _ := at(result.data, "incomplete").([]any)
	if len(reasons) != 1 || at(reasons[0], "reason") != "usage_not_analysed" {
		t.Errorf("incomplete = %v", at(result.data, "incomplete"))
	}

	// Given agentAccess, the server names the lines as the command line does.
	p.write(".atlas/config.json", strings.Replace(p.read(".atlas/config.json"), `"adapter": "filesystem",`, `"adapter": "filesystem", "agentAccess": true,`, 1))
	read = nil
	session = p.mcp(BuiltInDomains)
	session.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	result = session.call("impact", jsonx.Object{{Key: "entityId", Value: id}})
	session.end()
	if got := jsonx.Stringify(at(result.data, "usedAt"), 0); got != `[{"path":"internal/cli/ask.go","line":9}]` || len(read) == 0 {
		t.Errorf("with agentAccess: usedAt = %s, read %v", got, read)
	}
}
