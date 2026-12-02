package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// awsFixtureProject is the synthetic AWS fixture's files, indexed: a conflict, a proposal,
// inferences and confirmed records.
func awsFixtureProject(t *testing.T) *testProject {
	t.Helper()
	root := filepath.Join("..", "..", "examples", "synthetic-aws-project", "source")
	var files []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		relative, _ := filepath.Rel(root, path)
		files = append(files, filepath.ToSlash(relative), string(text))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	p := newProject(t, "", files...)
	p.catalog = BuiltInDomains
	for _, argv := range [][]string{{"init", "--adapter", "filesystem"}, {"index"}} {
		if code, _, stderr := p.atlas(argv...); code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
	}
	return p
}

// dataOfPage is the data document a page written by export holds.
func dataOfPage(t *testing.T, page string) jsonx.Object {
	t.Helper()
	const open = `<script type="application/json" id="atlas-data">`
	start := strings.Index(page, open)
	end := strings.Index(page[start:], "</script>")
	if start < 0 || end < 0 {
		t.Fatal("the page holds no data")
	}
	value, err := jsonx.Parse(page[start+len(open) : start+end])
	if err != nil {
		t.Fatal(err)
	}
	return value.(jsonx.Object)
}

var confirmedStatuses = map[string]bool{"confirmed_fact": true, "confirmed_decision": true}

// What an auditor exports (ADR 0077): only what is confirmed, with the evidence it cites.
func TestAtlasExportWritesConfirmedRecordsOnly(t *testing.T) {
	p := awsFixtureProject(t)
	code, output := p.json("export", "--confirmed-only", "--out", "confirmed.html")
	if code != 0 {
		t.Fatalf("export: %d %v", code, output)
	}
	index := at(dataOfPage(t, p.read("confirmed.html")), "index").(jsonx.Object)
	cited := map[string]bool{}
	kept := map[string]bool{}
	for _, kind := range []string{"entities", "relationships", "claims"} {
		records, _ := index.Get(kind)
		if len(records.([]any)) == 0 {
			t.Errorf("no %s kept", kind)
		}
		for _, record := range records.([]any) {
			object := record.(jsonx.Object)
			status, _ := object.Get("status")
			id, _ := object.Get("id")
			if !confirmedStatuses[status.(string)] {
				t.Errorf("%v is %v", id, status)
			}
			kept[id.(string)] = true
			evidence, _ := object.Get("evidenceIds")
			for _, evidenceID := range evidence.([]any) {
				cited[evidenceID.(string)] = true
			}
		}
	}
	relationships, _ := index.Get("relationships")
	for _, record := range relationships.([]any) {
		for _, end := range []string{"from", "to"} {
			if id, _ := record.(jsonx.Object).Get(end); !kept[id.(string)] {
				t.Errorf("a relationship goes to %v, which is not kept", id)
			}
		}
	}
	evidence, _ := index.Get("evidence")
	for _, item := range evidence.([]any) {
		if id, _ := item.(jsonx.Object).Get("id"); !cited[id.(string)] {
			t.Errorf("evidence %v is cited by nothing kept", id)
		}
	}
	if at(output, "confirmedOnly") != true {
		t.Errorf("the output does not say the page is confirmed only: %v", output)
	}
	// In Japanese too (ADR 0070).
	if _, stdout, _ := p.atlas("export", "--confirmed-only", "--out", "confirmed.html", "--lang", "ja"); !strings.Contains(stdout, "確定した記録") {
		t.Errorf("the text is not in Japanese:\n%s", stdout)
	}
	if code, _, stderr := p.atlas("export", "--format", "feature-map", "--confirmed-only", "--out", "x.md"); code != exitUsage || !strings.Contains(stderr, "--confirmed-only") {
		t.Errorf("--confirmed-only for a feature map: %d %s", code, stderr)
	}
}

// What is handed to a customer is a drawing (ADR 0085): the draw.io file and the wiki are drawn
// from the confirmed records only, when asked to be.
func TestTheDrawingsOfConfirmedRecordsOnly(t *testing.T) {
	p := awsFixtureProject(t)
	status := regexp.MustCompile(`status="([a-z_]+)"`)
	for _, level := range []string{"components", "resources"} {
		code, output := p.json("export", "--format", "drawio", "--level", level, "--out", level+".drawio")
		if code != 0 || len(status.FindAllString(p.read(level+".drawio"), -1)) == 0 {
			t.Fatalf("%s: %d %v", level, code, output)
		}
		all := p.read(level + ".drawio")
		code, output = p.json("export", "--format", "drawio", "--level", level, "--confirmed-only", "--out", level+"-confirmed.drawio")
		if code != 0 || at(output, "confirmedOnly") != true {
			t.Fatalf("%s confirmed only: %d %v", level, code, output)
		}
		confirmed := p.read(level + "-confirmed.drawio")
		for _, found := range status.FindAllStringSubmatch(confirmed, -1) {
			if !confirmedStatuses[found[1]] {
				t.Errorf("%s: a record of status %s is drawn", level, found[1])
			}
		}
		if level == "resources" && len(status.FindAllString(confirmed, -1)) >= len(status.FindAllString(all, -1)) {
			t.Errorf("%s: nothing was left out", level)
		}
	}
	code, output := p.json("export", "--format", "wiki", "--confirmed-only", "--out", "wiki")
	if code != 0 || at(output, "confirmedOnly") != true {
		t.Fatalf("wiki: %d %v", code, output)
	}
	if _, stdout, _ := p.atlas("export", "--format", "wiki", "--confirmed-only", "--out", "wiki", "--lang", "ja"); !strings.Contains(stdout, "確定した記録と、その間の関係だけを描いています。") {
		t.Errorf("the text is not in Japanese:\n%s", stdout)
	}
}

// A record of what was exported (ADR 0077): when, by which build of the tool, of which index,
// how its records stand and whether its evidence still matched the sources.
func TestAtlasExportWritesASnapshotForAnAudit(t *testing.T) {
	p := awsFixtureProject(t)
	code, output := p.json("export", "--format", "snapshot", "--out", "audit/snapshot.json")
	if code != 0 {
		t.Fatalf("export: %d %v", code, output)
	}
	value, err := jsonx.Parse(p.read("audit/snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := value.(jsonx.Object)
	digest := sha256.Sum256([]byte(p.read(".atlas/atlas-index.json")))
	for path, want := range map[string]any{
		"format":                        "atlas-snapshot",
		"writtenAt":                     testNow,
		"tool.name":                     "atlas",
		"tool.build":                    "a-build-for-tests",
		"index.file":                    ".atlas/atlas-index.json",
		"index.sha256":                  "sha256:" + hex.EncodeToString(digest[:]),
		"records.byStatus.conflict":     2.0,
		"verification.evidence.fetched": at(snapshot, "records.evidence"),
		"verification.evidence.stale":   0.0,
		"confirmedOnly":                 false,
	} {
		if got := at(snapshot, path); got != want {
			t.Errorf("%s = %v, want %v", path, got, want)
		}
	}
	if revision, _ := at(snapshot, "tool.revision").(string); revision == "" {
		t.Error("the snapshot names no revision of the tool")
	}
	_, stdout, _ := p.atlas("export", "--format", "snapshot", "--out", "audit/snapshot.json", "--lang", "ja")
	for _, want := range []string{"audit/snapshot.json を書き出しました", "インデックス .atlas/atlas-index.json sha256:", "文書の本文は含みません"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the Japanese text lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(p.read("audit/snapshot.json"), p.directory) {
		t.Error("the snapshot names this machine")
	}
	expect(t, "mode", modeOf(t, filepath.Join(p.directory, "audit/snapshot.json")), os.FileMode(0o600))

	// Changed evidence is said.
	p.write("docs/runbook.md", strings.Replace(p.read("docs/runbook.md"), "7 days", "8 days", 1))
	_, output = p.json("export", "--format", "snapshot", "--out", "audit/after.json")
	value, _ = jsonx.Parse(p.read("audit/after.json"))
	if stale := at(value, "verification.evidence.stale"); stale == 0.0 || stale == nil {
		t.Errorf("a changed line is not said: %v", value)
	}
	if at(output, "format") != "snapshot" {
		t.Errorf("output: %v", output)
	}

	// Confirmed only: the IDs of what is kept.
	if code, _ := p.json("export", "--format", "snapshot", "--confirmed-only", "--out", "audit/confirmed.json"); code != 0 {
		t.Fatal("snapshot --confirmed-only failed")
	}
	value, _ = jsonx.Parse(p.read("audit/confirmed.json"))
	ids, _ := at(value, "recordIds").([]any)
	if at(value, "confirmedOnly") != true || len(ids) == 0 {
		t.Fatalf("confirmed-only snapshot: %v", value)
	}
	for _, id := range ids {
		if strings.Contains(id.(string), "/conflict/") || strings.Contains(id.(string), "/proposal/") {
			t.Errorf("%v is kept", id)
		}
	}
}
