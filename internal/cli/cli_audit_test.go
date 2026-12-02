package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A snapshot lists every record with its status and every evidence with what checking it found,
// with no text of a document (ADR 0109).
func TestASnapshotListsItsRecordsAndEvidence(t *testing.T) {
	p := awsFixtureProject(t)
	if code, output := p.json("export", "--format", "snapshot", "--out", "audit/snapshot.json"); code != 0 {
		t.Fatalf("export: %v", output)
	}
	value, _ := jsonx.Parse(p.read("audit/snapshot.json"))
	expect(t, "version", at(value, "version"), 3.0)
	records, _ := at(value, "list.records").([]any)
	evidence, _ := at(value, "list.evidence").([]any)
	all := at(value, "records.entities").(float64) + at(value, "records.relationships").(float64) + at(value, "records.claims").(float64)
	if float64(len(records)) != all || float64(len(evidence)) != at(value, "records.evidence").(float64) {
		t.Fatalf("%d records and %d evidence listed: %v", len(records), len(evidence), at(value, "records"))
	}
	first := records[0].(jsonx.Object)
	for _, key := range []string{"id", "kind", "status", "evidenceIds"} {
		if _, ok := first.Get(key); !ok {
			t.Errorf("a listed record has no %s: %v", key, first)
		}
	}
	if at(evidence[0], "state") != "fetched" || at(evidence[0], "path") == nil {
		t.Errorf("a listed evidence: %v", evidence[0])
	}
	// No statement of a record is in it.
	index, _ := jsonx.Parse(p.read(".atlas/atlas-index.json"))
	snapshot := p.read("audit/snapshot.json")
	for _, claim := range at(index, "claims").([]any) {
		if statement := at(claim, "statement").(string); len(statement) > 12 && strings.Contains(snapshot, statement) {
			t.Errorf("the snapshot holds the statement %q", statement)
		}
	}
}

// diff says what changed between two snapshots: records added and removed, statuses changed,
// evidence that changed state, each with its ID and where it is (ADR 0109).
func TestAtlasDiffComparesTwoSnapshots(t *testing.T) {
	p := awsFixtureProject(t)
	p.atlas("export", "--format", "snapshot", "--out", "a.json")
	// One line changes, a decision is added and a file goes.
	p.write("docs/runbook.md", strings.Replace(p.read("docs/runbook.md"), "7 days", "8 days", 1))
	p.write("docs/adr/0099-invented.md", "# ADR 0099: Keep the invented queue\n\n- Status: accepted\n\n## Decision\n\nThe invented queue is kept.\n")
	p.atlas("index")
	p.write("docs/runbook.md", strings.Replace(p.read("docs/runbook.md"), "8 days", "9 days", 1))
	p.atlas("export", "--format", "snapshot", "--out", "b.json")

	code, output := p.json("diff", "a.json", "b.json")
	if code != 0 {
		t.Fatalf("diff: %v", output)
	}
	added, _ := at(output, "records.added").([]any)
	if len(added) == 0 || !strings.Contains(jsonx.Stringify(added, 0), "docs/adr/0099-invented.md:") {
		t.Errorf("added: %v", added)
	}
	changed, _ := at(output, "evidence.changed").([]any)
	found := false
	for _, entry := range changed {
		if at(entry, "from") == "fetched" && at(entry, "to") == "stale" && strings.HasPrefix(at(entry, "at").(string), "docs/runbook.md:") {
			found = true
		}
	}
	if !found {
		t.Errorf("the stale line of the runbook is not said: %v", changed)
	}
	_, text, _ := p.atlas("diff", "a.json", "b.json")
	for _, want := range []string{"Records: ", "+ decision:", "Evidence that changed state:", "fetched -> stale"} {
		if !strings.Contains(text, want) {
			t.Errorf("the text lacks %q:\n%s", want, text)
		}
	}
	_, ja, _ := p.atlas("diff", "a.json", "b.json", "--lang", "ja")
	if !strings.Contains(ja, "状態が変わった根拠：") {
		t.Errorf("in Japanese:\n%s", ja)
	}

	// The same snapshot twice: nothing changed.
	_, output = p.json("diff", "a.json", "a.json")
	if len(at(output, "records.added").([]any))+len(at(output, "records.removed").([]any))+len(at(output, "records.changed").([]any))+len(at(output, "evidence.changed").([]any)) != 0 {
		t.Errorf("a snapshot differs from itself: %v", output)
	}
	// A snapshot of version 1 has no list.
	p.write("old.json", `{"format":"atlas-snapshot","version":1}`)
	code, _, stderr := p.atlas("diff", "old.json", "a.json")
	if code == 0 || !strings.Contains(stderr, "export it again") {
		t.Errorf("version 1: %d %s", code, stderr)
	}
	if code, _, _ := p.atlas("diff", "a.json"); code != 2 {
		t.Errorf("one snapshot: exit %d", code)
	}
}

// An audit pack is one directory: the page, the wiki, the drawing, the snapshot, what doctor
// said, a reference to the latest log of what was sent, and the SHA-256 of each (ADR 0109).
func TestAtlasExportWritesAnAuditPack(t *testing.T) {
	p := awsFixtureProject(t)
	code, output := p.json("export", "--format", "audit-pack", "--out", "pack")
	if code != 0 {
		t.Fatalf("export: %v", output)
	}
	directory := filepath.Join(p.directory, "pack")
	var names []string
	_ = filepath.WalkDir(directory, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			relative, _ := filepath.Rel(directory, path)
			names = append(names, filepath.ToSlash(relative))
		}
		return err
	})
	sort.Strings(names)
	for _, want := range []string{"SHA256SUMS", "doctor.json", "explorer.html", "send-log.json", "snapshot.json", "structure.drawio", "wiki/README.md"} {
		if !contains(names, want) {
			t.Errorf("the pack lacks %s: %v", want, names)
		}
	}
	// Every other file is a line of SHA256SUMS, with its hash.
	sums := strings.Split(strings.TrimSpace(p.read("pack/SHA256SUMS")), "\n")
	if len(sums) != len(names)-1 {
		t.Errorf("%d lines for %d files", len(sums), len(names)-1)
	}
	for _, line := range sums {
		hash, name, _ := strings.Cut(line, "  ")
		digest := sha256.Sum256([]byte(p.read("pack/" + name)))
		if hex.EncodeToString(digest[:]) != hash {
			t.Errorf("%s: %s", name, line)
		}
	}
	doctor, _ := jsonx.Parse(p.read("pack/doctor.json"))
	if checks, _ := at(doctor, "checks").([]any); len(checks) == 0 {
		t.Errorf("doctor.json: %v", doctor)
	}
	log, _ := jsonx.Parse(p.read("pack/send-log.json"))
	expect(t, "no log yet", at(log, "latest"), nil)

	// A log of summarize is referred to, not copied.
	p.write(".atlas/summarize-log/2026-01-01T00-00-00-000Z.jsonl", `{"prompt":"invented prompt text"}`+"\n")
	p.write(".atlas/summarize-log/2026-02-01T00-00-00-000Z.jsonl", `{"prompt":"invented later prompt"}`+"\n")
	if code, output := p.json("export", "--format", "audit-pack", "--out", "pack2", "--confirmed-only"); code != 0 {
		t.Fatalf("export: %v", output)
	}
	log, _ = jsonx.Parse(p.read("pack2/send-log.json"))
	expect(t, "the latest log", at(log, "latest.path"), ".atlas/summarize-log/2026-02-01T00-00-00-000Z.jsonl")
	snapshot, _ := jsonx.Parse(p.read("pack2/snapshot.json"))
	expect(t, "confirmed only", at(snapshot, "confirmedOnly"), true)
	for _, file := range filesUnder(t, filepath.Join(p.directory, "pack2")) {
		if strings.Contains(file, "invented later prompt") || strings.Contains(file, p.directory) {
			t.Error("the pack holds a prompt or a path of this machine")
		}
	}

	// A directory that holds something is not written into.
	if code, _, stderr := p.atlas("export", "--format", "audit-pack", "--out", "pack"); code == 0 || !strings.Contains(stderr, "empty") {
		t.Errorf("a pack over a pack: %d %s", code, stderr)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
