package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A server started with --lang ja says in Japanese what it refuses of the protocol too (the
// ninth interviews): a method it does not have (-32601) and a message that is not JSON (-32700).
func TestTheServerSaysInJapaneseAMethodItLacksAndAMessageItCannotRead(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	s := p.mcpWith(BuiltInDomains, nil, "--lang", "ja")
	answer := s.request("resources/nosuch", nil)
	message, _ := at(answer, "error.message").(string)
	if at(answer, "error.code") != -32601.0 || len(englishSentences(message)) > 0 || !japaneseLetter.MatchString(message) {
		t.Errorf("an unknown method: %s", jsonx.Stringify(answer, 0))
	}
	if _, err := io.WriteString(s.in, "{not json\n"); err != nil {
		t.Fatal(err)
	}
	line, err := s.out.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := jsonx.Parse(line)
	message, _ = at(parsed, "error.message").(string)
	if at(parsed, "error.code") != -32700.0 || len(englishSentences(message)) > 0 || !japaneseLetter.MatchString(message) {
		t.Errorf("a message that is not JSON: %s", line)
	}
	s.end()
}

// What an impact says to resolve, and what each gap of it is, are said in Japanese by a server
// started with --lang ja (the ninth interviews): `incomplete.resolve` was English, and a gap was
// an ID only.
func TestTheImpactOfAServerInJapaneseSaysHowToResolveAndEachGap(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	s := p.mcpWith(BuiltInDomains, nil, "--lang", "ja")
	s.request("initialize", jsonx.Object{{Key: "protocolVersion", Value: "2025-06-18"}})
	data := s.call("impact", jsonx.Object{{Key: "entityId", Value: "resource:infra/aws_security_group.db"}}).data
	reasons, _ := at(data, "incomplete").([]any)
	if len(reasons) == 0 {
		t.Fatalf("no reason: %v", data)
	}
	for _, reason := range reasons {
		resolve, _ := at(reason, "resolve").(string)
		if !japaneseLetter.MatchString(resolve) || strings.HasPrefix(resolve, "atlas inspect <id> on each") {
			t.Errorf("resolve in English: %q", resolve)
		}
	}
	gaps, _ := at(data, "gaps").([]any)
	if len(gaps) == 0 {
		t.Fatal("no gap")
	}
	for _, gap := range gaps {
		said, _ := at(gap, "said").(string)
		if !japaneseLetter.MatchString(said) {
			t.Errorf("a gap not said in Japanese: %v", gap)
		}
	}
	s.end()
}
