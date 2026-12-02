package cli

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The minutes fixture (testdata/minutes, ADR 0078): the files of a project, and the minutes of
// two invented meetings in a folder of a made-up drive, a source of minutes.
const minutesConfig = `{"version":1,"sources":[
  {"id":"src:repo","adapter":"filesystem","description":"Project files"},
  {"id":"src:minutes","adapter":"gdrive","folder":"fld-minutes-001","kind":"minutes","description":"Minutes of the platform meetings"}
]}`

func newMinutesProject(t *testing.T) *libraryProject {
	t.Helper()
	p := newLibraryProject(t)
	p.write(".atlas/config.json", minutesConfig)
	os.Remove(filepath.Join(p.directory, "docs", "notes.md"))
	for _, path := range []string{"docs/adr/0003-backup-retention.md", "infra/variables.tf", "infra/main.tf"} {
		data, err := os.ReadFile(filepath.Join("testdata", "minutes", "source", filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		p.write(path, string(data))
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join("testdata", "minutes", "drive", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	p.drive = &fakeapi.Drive{Token: remoteToken, Files: []fakeapi.DriveFile{
		{ID: "fld-minutes-001", Name: "Minutes", MimeType: fakeapi.DriveFolder, Modified: "2026-09-01T09:00:00.000Z", Version: 1},
		{ID: "doc-meeting-1001", Name: "定例会議 2026-10-01", MimeType: fakeapi.DriveDocument, Parent: "fld-minutes-001", Modified: "2026-10-01T12:00:00.000Z", Version: 3, Content: read("2026-10-01.md")},
	}}
	server := httptest.NewServer(p.drive)
	t.Cleanup(server.Close)
	p.env["ATLAS_GDRIVE_API_URL"] = server.URL
	return p
}

func conflictsOf(t *testing.T, data jsonx.Object) []string {
	t.Helper()
	conflicts, _ := data.Get("conflicts")
	claims, _ := conflicts.(jsonx.Object).Get("claims")
	var out []string
	for _, entry := range claims.([]any) {
		statement, _ := entry.(jsonx.Object).Get("statement")
		out = append(out, statement.(string))
	}
	sort.Strings(out)
	return out
}

func TestTheMinutesOfAMeetingBecomeRecordsAndDisagreeWithAnOlderDecision(t *testing.T) {
	p := newMinutesProject(t)
	code, first := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatal(first)
	}
	same(t, "no conflict while the meeting agrees", conflictsOf(t, first), []string(nil))
	index := p.read(".atlas/atlas-index.json")
	for _, expected := range []string{
		`"id":"decision:minutes/doc-meeting-1001/1"`,
		`"name":"2026-10-01 定例会議 2026-10-01: Keep the backup retention period at 14 days."`,
		`"id":"issue:minutes/doc-meeting-1001/2"`,
		"Decided at the meeting of 2026-10-01 (定例会議 2026-10-01), as its minutes say.",
	} {
		if !strings.Contains(index, expected) {
			t.Errorf("the index lacks %s", expected)
		}
	}
	for _, person := range []string{"花子", "太郎", "次郎", "Hana", "Taro", "担当"} {
		if strings.Contains(index, person) {
			t.Errorf("the index names %s", person)
		}
	}

	// The minutes of a newer meeting decide another value.
	data, err := os.ReadFile(filepath.Join("testdata", "minutes", "drive", "2026-11-20.md"))
	if err != nil {
		t.Fatal(err)
	}
	p.drive.Files = append(p.drive.Files, fakeapi.DriveFile{ID: "doc-meeting-1120", Name: "Weekly platform meeting", MimeType: fakeapi.DriveDocument,
		Parent: "fld-minutes-001", Modified: "2026-11-20T15:00:00.000Z", Version: 2, Content: string(data)})
	p.drive.Changed("doc-meeting-1120")
	code, second := p.json("sync", "--allow-network")
	if code != 0 {
		t.Fatal(second)
	}
	same(t, "taken in", takenIn(t, second), []string{"src:minutes 1 0 0"})
	same(t, "the new conflicts", conflictsOf(t, second), []string{
		"2026-11-20 Weekly platform meeting: Set the backup retention period to 30 days, because the audit asks for a month of backups. decides 30 days; 2026-10-01 定例会議 2026-10-01: Keep the backup retention period at 14 days. decided 14 days.",
		"2026-11-20 Weekly platform meeting: Set the backup retention period to 30 days, because the audit asks for a month of backups. decides 30 days; ADR 0003: Database backup retention decided 14 days.",
		"2026-11-20 Weekly platform meeting: Set the backup retention period to 30 days, because the audit asks for a month of backups. decides 30 days; the configuration sets 14.",
	})
	index = p.read(".atlas/atlas-index.json")
	for _, expected := range []string{
		`"name":"2026-11-20 Weekly platform meeting: Move old reports to the archive bucket."`,
		`"name":"2026-11-20 Weekly platform meeting: Update the restore runbook"`,
		"Context, as the minutes state it: Set the backup retention period to 30 days, because the audit asks for a month of backups.",
	} {
		if !strings.Contains(index, expected) {
			t.Errorf("the index lacks %s", expected)
		}
	}
	for _, person := range []string{"Hana", "Taro", "owner"} {
		if strings.Contains(index, person) {
			t.Errorf("the index names %s", person)
		}
	}

	// Nothing new the next time.
	code, third := p.json("sync", "--allow-network")
	if code != 0 || len(takenIn(t, third)) != 0 || len(conflictsOf(t, third)) != 0 {
		t.Errorf("exit %d: %v %v", code, takenIn(t, third), conflictsOf(t, third))
	}
}
