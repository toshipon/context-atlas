package cli

import (
	"strings"
	"testing"
)

// A document is read again by the limits it was indexed with. A file the index took in whole,
// but that is larger than a smaller limit of reading again, was reported as a source that could
// not be read: `status --verify` named the evidence that cites it whole inaccessible,
// `status --changes` named it stale, and `--evidence-text` did not quote it.
func largeJSON() string {
	// Larger than 256 KiB, smaller than the 1 MiB an index takes in.
	return "{\n  \"rows\": [\n" + strings.Repeat("    \"a row of a large recorded output that no record repeats\",\n", 6000) + "    \"last\"\n  ]\n}\n"
}

func TestADocumentTheIndexTookInIsReadAgainByTheSameLimit(t *testing.T) {
	large := largeJSON()
	if len(large) <= 256*1024 || len(large) >= 1024*1024 {
		t.Fatalf("the document has %d bytes", len(large))
	}
	p := newProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","description":"Test project","agentAccess":true}]}`,
		"recorded/big.json", large, "README.md", "# A project\n")
	p.catalog = BuiltInDomains
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	_, status := p.json("status")
	evidence := at(status, "records.evidence")

	code, output := p.json("status", "--verify")
	expect(t, "exit code", code, 0)
	expect(t, "fetched", at(output, "verification.evidence.fetched"), evidence)
	expect(t, "inaccessible", at(output, "verification.evidence.inaccessible"), 0.0)
	expect(t, "unverified", at(output, "verification.confirmed.unverified"), 0.0)

	_, output = p.json("explore", "--evidence-text")
	expect(t, "not quoted", at(output, "evidenceText.inaccessible"), 0.0)

	// The document changes: the evidence that cites it whole is stale, and nothing else is.
	p.write("recorded/big.json", strings.Replace(large, "\"last\"", "\"changed\"", 1))
	_, output = p.json("status", "--changes")
	expect(t, "stale evidence", at(output, "changes.evidence.stale"), 1.0)
}
