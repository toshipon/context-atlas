package cli

import (
	"errors"
	"math/rand/v2"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A project with its files, a space of a wiki and a folder of a drive. The wiki and the drive
// are local fakes over made-up data: no test here reaches a real service, and every credential
// is made up.
const libraryConfig = `{"version":1,"sources":[
  {"id":"src:repo","adapter":"filesystem","description":"Project files"},
  {"id":"src:wiki","adapter":"confluence","space":"ENG","description":"The ENG space"},
  {"id":"src:drive","adapter":"gdrive","folder":"fld-root-0001","description":"Platform docs"}
]}`

type libraryProject struct {
	*testProject
	wiki  *fakeapi.Confluence
	drive *fakeapi.Drive
	env   map[string]string
	asked map[string]int
	// What `gcloud auth application-default print-access-token` prints; empty when the program
	// is not there.
	gcloud string
	ran    [][]string
	// What the keychain holds under the name of a variable; empty when nothing.
	keychain string
}

func newLibraryProject(t *testing.T) *libraryProject {
	t.Helper()
	wiki := &fakeapi.Confluence{
		Email: remoteEmail, Token: remoteToken, SpaceID: "4001", SpaceKey: "ENG", SpaceName: "Engineering",
		Pages: []fakeapi.ConfluencePage{
			{ID: "100", Title: "Engineering home", Version: 3, Body: `<p>Start here.</p>`},
			{ID: "110", Title: "Decisions", ParentID: "100", Version: 1, Body: `<p>What was decided, and why.</p>`},
			{
				ID: "111", Title: "ADR 7: Keep 35 days of backups", ParentID: "110", Version: 4, Labels: []string{"backup"},
				Body: `<p>Status: accepted</p><h1>Context</h1><p>A review found 7 days. Asked for in ORD-42.</p>` +
					`<h1>Decision</h1><p>Keep 35 days, as <ac:link><ri:page ri:content-title="Backup policy" /></ac:link> asks.</p>`,
				Attachments: []fakeapi.ConfluenceAttachment{{ID: "att1", Title: "diagram.png", MediaType: "image/png", Size: 1024}},
				Comments:    []fakeapi.ConfluenceComment{{ID: "9001", Body: `<p>Agreed.</p>`, Version: 1}},
			},
			{ID: "120", Title: "Backup policy", ParentID: "100", Version: 9, Body: `<h2>Retention</h2><p>35 days.</p>`},
		},
	}
	drive := &fakeapi.Drive{
		Token: remoteToken,
		Files: []fakeapi.DriveFile{
			{ID: "fld-root-0001", Name: "Platform docs", MimeType: fakeapi.DriveFolder, Modified: "2026-01-05T09:00:00.000Z", Version: 1},
			{ID: "fld-decisions1", Name: "Decisions", MimeType: fakeapi.DriveFolder, Parent: "fld-root-0001", Modified: "2026-01-06T09:00:00.000Z", Version: 2},
			{ID: "doc-adr-000008", Name: "ADR 8: Restore every quarter", MimeType: fakeapi.DriveDocument, Parent: "fld-decisions1", Modified: "2026-02-03T10:00:00.000Z", Version: 12,
				Content: "# ADR 8: Restore every quarter\n\nStatus: proposed\n\n## Context\n\nRestores were never tested.\n\n## Decision\n\nTest a restore every quarter.\n"},
			{ID: "sht-retention1", Name: "Retention by system", MimeType: fakeapi.DriveSpreadsheet, Parent: "fld-root-0001", Modified: "2026-02-05T10:00:00.000Z", Version: 40, Content: "system,days\norders,35\n"},
			{ID: "pdf-report0001", Name: "report.pdf", MimeType: "application/pdf", Parent: "fld-root-0001", Modified: "2026-02-08T10:00:00.000Z", Version: 1, Content: "%PDF-1.7"},
		},
	}
	wikiServer, driveServer := httptest.NewServer(wiki), httptest.NewServer(drive)
	t.Cleanup(wikiServer.Close)
	t.Cleanup(driveServer.Close)
	return &libraryProject{
		testProject: newProject(t, libraryConfig, "docs/notes.md", "# Notes\n\nSee ENG/111.\n"),
		wiki:        wiki, drive: drive,
		env: map[string]string{
			"ATLAS_CONFLUENCE_URL": wikiServer.URL, "ATLAS_CONFLUENCE_EMAIL": remoteEmail, "ATLAS_CONFLUENCE_TOKEN": remoteToken,
			"ATLAS_GDRIVE_API_URL": driveServer.URL, "ATLAS_GDRIVE_TOKEN": remoteToken,
		},
		asked: map[string]int{},
	}
}

func (p *libraryProject) atlas(argv ...string) (int, string, string) {
	var stdout, stderr strings.Builder
	code := Main(argv, p.io(&stdout, &stderr))
	return code, stdout.String(), stderr.String()
}

// io is what a run of this project takes from its surroundings.
func (p *libraryProject) io(stdout, stderr *strings.Builder) IO {
	return IO{
		Cwd:     p.directory,
		Stdout:  func(text string) { stdout.WriteString(text) },
		Stderr:  func(text string) { stderr.WriteString(text) },
		Now:     func() string { return p.now },
		Catalog: BuiltInDomains,
		Build:   func() string { return "a-build-for-tests" },
		Getenv: func(name string) string {
			if name == "XDG_CONFIG_HOME" {
				return p.home
			}
			p.asked[name]++
			return p.env[name]
		},
		Output: func(name string, args ...string) (string, error) {
			p.ran = append(p.ran, append([]string{name}, args...))
			if name == keychainProgram() && p.keychain != "" {
				return p.keychain + "\n", nil
			}
			if p.gcloud == "" || name != "gcloud" {
				return "", errors.New("executable file not found")
			}
			return p.gcloud + "\n", nil
		},
	}
}

func (p *libraryProject) json(argv ...string) (int, jsonx.Object) {
	p.t.Helper()
	code, stdout, _ := p.atlas(append(argv, "--json")...)
	value, err := jsonx.Parse(stdout)
	if err != nil {
		p.t.Fatalf("atlas %v printed something that is not JSON: %q", argv, stdout)
	}
	return code, value.(jsonx.Object)
}

func (p *libraryProject) requests() int { return len(p.wiki.Requests()) + len(p.drive.Requests()) }

func (p *libraryProject) holdsNothingOfTheCaller(name, text string) {
	p.t.Helper()
	banned := []string{remoteToken, remoteEmail, "127.0.0.1", "Someone Synthetic", "someone@example.invalid", "elsewhere.example.invalid"}
	for _, value := range p.env {
		banned = append(banned, value)
	}
	for _, value := range banned {
		if value != "" && strings.Contains(text, value) {
			p.t.Errorf("%s holds %q", name, value)
		}
	}
}

func TestLibrarySourcesThroughTheCommandLine(t *testing.T) {
	project := newLibraryProject(t)

	// Without the caller's word nothing is asked, and nothing of the caller's is read.
	code, data := project.json("index")
	if code != 0 || skippedIn(data, "src:wiki") != `{"network_not_authorized":1}` || skippedIn(data, "src:drive") != `{"network_not_authorized":1}` {
		t.Fatalf("index without the network: %d %s", code, jsonx.Stringify(data, 0))
	}
	if project.requests() != 0 || len(project.asked) != 0 || len(project.ran) != 0 {
		t.Fatalf("%d requests, read %v, ran %v", project.requests(), project.asked, project.ran)
	}

	code, stdout, stderr := project.atlas("index", "--allow-network")
	if code != 0 || stderr != "" {
		t.Fatalf("index: %d %s %s", code, stdout, stderr)
	}
	index := project.read(".atlas/atlas-index.json")
	project.holdsNothingOfTheCaller("the output of index", stdout)
	project.holdsNothingOfTheCaller("the index", index)
	for _, expected := range []string{
		`"id":"collection:ENG"`, `"id":"document:ENG/111"`, `"id":"decision:ENG/111"`,
		`"id":"collection:fld-decisions1"`, `"id":"document:doc-adr-000008"`, `"id":"decision:doc-adr-000008"`, `"id":"document:pdf-report0001"`,
		`"adapter":"confluence"`, `"adapter":"gdrive"`,
	} {
		if !strings.Contains(index, expected) {
			t.Errorf("the index lacks %s", expected)
		}
	}

	// A decision page is a decision, where it lies and what it names are known, and the
	// project's own notes that name it reference it.
	before := project.requests()
	code, inspected := project.json("inspect", "decision:ENG/111")
	text := jsonx.Stringify(inspected, 0)
	for _, expected := range []string{"Recorded status: accepted.", "Context: A review found 7 days. Asked for in ORD-42.", "confirmed_decision"} {
		if code != 0 || !strings.Contains(text, expected) {
			t.Errorf("inspect of the decision lacks %q: %s", expected, text)
		}
	}
	code, inspected = project.json("inspect", "document:ENG/111")
	text = jsonx.Stringify(inspected, 0)
	for _, expected := range []string{`"part_of"`, "document:ENG/110", "document:ENG/120", "ENG/111 has 1 comment.", "ENG/111 has 1 attachment: diagram.png (image/png, 1024 bytes)."} {
		if code != 0 || !strings.Contains(text, expected) {
			t.Errorf("inspect of the page lacks %q: %s", expected, text)
		}
	}
	code, inspected = project.json("inspect", "decision:doc-adr-000008")
	if text := jsonx.Stringify(inspected, 0); code != 0 || !strings.Contains(text, `"proposal"`) || !strings.Contains(text, "Test a restore every quarter.") {
		t.Errorf("inspect of the decision of the drive: %s", text)
	}
	code, inspected = project.json("inspect", "document:pdf-report0001")
	if text := jsonx.Stringify(inspected, 0); code != 0 || !strings.Contains(text, "The content of pdf-report0001 could not be read when this was indexed (unsupported).") {
		t.Errorf("inspect of a file that is not read: %s", text)
	}
	for _, argv := range [][]string{{"search", "backups"}, {"context", "why 35 days"}, {"impact", "document:ENG/111"}, {"status"}, {"explore"}, {"doctor"}} {
		if code, stdout, stderr := project.atlas(argv...); code != 0 {
			t.Errorf("%v: %d %s %s", argv, code, stdout, stderr)
		} else {
			project.holdsNothingOfTheCaller("the output of "+argv[0], stdout)
		}
	}
	project.holdsNothingOfTheCaller("the explorer file", project.read(".atlas/explorer.html"))
	if project.requests() != before {
		t.Errorf("%d requests were made by commands that only read the index", project.requests()-before)
	}

	// Checking the evidence asks the sources again, and finds it as it was.
	code, data = project.json("status", "--verify", "--allow-network")
	verification, _ := data.Get("verification")
	if code != 0 || !strings.Contains(jsonx.Stringify(verification, 0), `"stale":0,"inaccessible":0`) {
		t.Errorf("verify: %s", jsonx.Stringify(verification, 0))
	}
}

func TestAnUpdateOfALibraryIsWhatAFullRebuildWrites(t *testing.T) {
	project := newLibraryProject(t)
	// The files of the project are given the time of a file nobody touched for an hour: one
	// written within the last seconds has no tag (sourcefs.TagOf), and whether it has one would
	// depend on when each run starts.
	project.settle()
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	firstDrive, firstWiki := len(project.drive.Requests()), len(project.wiki.Requests())

	// Nothing changed: the drive is listed again and no file is asked for; the wiki is asked
	// for all of it, as its comments and labels change without its version.
	code, data := project.json("index", "--allow-network")
	update, _ := data.Get("update")
	if code != 0 || !strings.Contains(jsonx.Stringify(update, 0), `"mode":"incremental"`) {
		t.Fatalf("the second run: %s", jsonx.Stringify(data, 0))
	}
	driveUpdate, wikiUpdate := len(project.drive.Requests())-firstDrive, len(project.wiki.Requests())-firstWiki
	t.Logf("requests: drive %d in a full run, %d in an update with nothing changed; wiki %d and %d", firstDrive, driveUpdate, firstWiki, wikiUpdate)
	if driveUpdate >= firstDrive || project.drive.Count("/export") != 2 || wikiUpdate != firstWiki {
		t.Errorf("requests of the update: drive %d of %d, %d exports, wiki %d of %d", driveUpdate, firstDrive, project.drive.Count("/export"), wikiUpdate, firstWiki)
	}
	updated := project.read(".atlas/atlas-index.json")
	if code, _, stderr := project.atlas("index", "--allow-network", "--full"); code != 0 {
		t.Fatal(stderr)
	}
	if project.read(".atlas/atlas-index.json") != updated {
		t.Error("the updated index is not the one a full rebuild writes")
	}

	unchanged := updated
	// A page is edited and one is moved; a file is renamed, one is edited and one is deleted.
	project.wiki.Pages[3].Version, project.wiki.Pages[3].Body = 10, `<h2>Retention</h2><p>40 days.</p>`
	project.wiki.Pages[2].ParentID = "100"
	project.drive.Files[2].Name, project.drive.Files[2].Version = "ADR 8: Restore twice a year", 13
	project.drive.Files[3].Content, project.drive.Files[3].Version, project.drive.Files[3].Modified = "system,days\norders,40\n", 41, "2026-03-01T10:00:00.000Z"
	project.drive.Files = project.drive.Files[:4]
	exports := project.drive.Count("/export")
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	if asked := project.drive.Count("/export") - exports; asked != 2 {
		t.Errorf("an update asked for %d exports, not for the two files that changed", asked)
	}
	updated = project.read(".atlas/atlas-index.json")
	if updated == unchanged || strings.Contains(updated, "pdf-report0001") || !strings.Contains(updated, "ADR 8: Restore twice a year") {
		t.Error("the update did not take in what changed")
	}
	if code, _, stderr := project.atlas("index", "--allow-network", "--full"); code != 0 {
		t.Fatal(stderr)
	}
	if project.read(".atlas/atlas-index.json") != updated {
		t.Error("the updated index is not the one a full rebuild writes")
	}
}

func TestWhereTheTokenForTheDriveComesFrom(t *testing.T) {
	for name, check := range map[string]struct {
		env      map[string]string
		gcloud   string
		keychain string
		works    bool
		ran      int
	}{
		"its own variable first":          {env: map[string]string{"ATLAS_GDRIVE_TOKEN": remoteToken, "GOOGLE_OAUTH_ACCESS_TOKEN": "wrong"}, gcloud: "wrong", works: true},
		"then the usual variable":         {env: map[string]string{"GOOGLE_OAUTH_ACCESS_TOKEN": remoteToken}, gcloud: "wrong", works: true},
		"then the keychain":               {env: map[string]string{}, keychain: remoteToken, gcloud: "wrong", works: true, ran: 1},
		"then the default credentials":    {env: map[string]string{}, gcloud: remoteToken, works: true, ran: 2},
		"and nothing when there are none": {env: map[string]string{}, works: false, ran: 2},
		"a value that is not a token":     {env: map[string]string{"ATLAS_GDRIVE_TOKEN": "two words\nand a line"}, works: false},
	} {
		t.Run(name, func(t *testing.T) {
			project := newLibraryProject(t)
			project.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:drive","adapter":"gdrive","folder":"fld-root-0001","description":"x"}]}`)
			delete(project.env, "ATLAS_GDRIVE_TOKEN")
			for variable, value := range check.env {
				project.env[variable] = value
			}
			project.gcloud, project.keychain = check.gcloud, check.keychain
			code, data := project.json("index", "--allow-network")
			if check.works {
				if code != 0 || len(project.drive.Requests()) == 0 {
					t.Errorf("index: %d %s", code, jsonx.Stringify(data, 0))
				}
			} else if failure, _ := data.Get("error"); code != 1 || !strings.Contains(jsonx.Stringify(failure, 0), `"code":"source_not_configured"`) ||
				!strings.Contains(jsonx.Stringify(failure, 0), "src:drive") || len(project.drive.Requests()) != 0 {
				t.Errorf("index: %d %s", code, jsonx.Stringify(data, 0))
			}
			if len(project.ran) != check.ran {
				t.Errorf("ran %v", project.ran)
			}
			// The keychain first, under the name of the variable; then the default credentials.
			if check.ran >= 1 && strings.Join(project.ran[0], " ") != strings.Join(keychainArguments("ATLAS_GDRIVE_TOKEN"), " ") {
				t.Errorf("ran %q", strings.Join(project.ran[0], " "))
			}
			if check.ran == 2 && strings.Join(project.ran[1], " ") != "gcloud auth application-default print-access-token" {
				t.Errorf("ran %q", strings.Join(project.ran[1], " "))
			}
			project.holdsNothingOfTheCaller("the output", jsonx.Stringify(data, 0))
		})
	}
}

func TestALibrarySourceThatLacksWhatItNeeds(t *testing.T) {
	project := newLibraryProject(t)
	code, data := project.json("doctor")
	text := jsonx.Stringify(data, 0)
	for _, expected := range []string{
		`{"id":"source:src:wiki","status":"ok","message":"Read over the network with the confluence adapter, and only by a command given --allow-network. Not asked now.",`,
		`{"id":"source:src:drive","status":"ok","message":"Read over the network with the gdrive adapter, and only by a command given --allow-network. Not asked now.",`,
		`"docs, aws, azure, code, library, sections, guide"`,
	} {
		if code != 0 || !strings.Contains(text, expected) {
			t.Errorf("doctor lacks %s:\n%s", expected, text)
		}
	}
	if project.requests() != 0 || len(project.ran) != 0 {
		t.Errorf("doctor made %d requests and ran %v", project.requests(), project.ran)
	}

	delete(project.env, "ATLAS_CONFLUENCE_URL")
	delete(project.env, "ATLAS_CONFLUENCE_TOKEN")
	_, data = project.json("doctor")
	if text := jsonx.Stringify(data, 0); !strings.Contains(text, `{"id":"source:src:wiki","status":"warning","message":"Read over the network with the confluence adapter. It needs ATLAS_CONFLUENCE_URL and ATLAS_CONFLUENCE_TOKEN in the environment, which are not set. A token may be kept in the keychain under the name of its variable instead.",`) {
		t.Errorf("doctor: %s", text)
	}
	code, data = project.json("index", "--allow-network")
	failure, _ := data.Get("error")
	if text := jsonx.Stringify(failure, 0); code != 1 || !strings.Contains(text, "src:wiki needs ATLAS_CONFLUENCE_URL and ATLAS_CONFLUENCE_TOKEN in the environment") {
		t.Errorf("index: %d %s", code, text)
	}
	if project.requests() != 0 || exists(filepath.Join(project.directory, ".atlas", "atlas-index.json")) {
		t.Errorf("%d requests were made, or an index was written", project.requests())
	}
}

func TestARefusedCredentialOfALibraryStopsTheRun(t *testing.T) {
	for source, variables := range map[string]string{"src:wiki": "ATLAS_CONFLUENCE_EMAIL and ATLAS_CONFLUENCE_TOKEN", "src:drive": "ATLAS_GDRIVE_TOKEN"} {
		project := newLibraryProject(t)
		if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
			t.Fatal(stderr)
		}
		before := project.read(".atlas/atlas-index.json")
		if source == "src:wiki" {
			project.wiki.Token = "another"
		} else {
			project.drive.Token = "another"
		}
		code, data := project.json("index", "--allow-network")
		failure, _ := data.Get("error")
		text := jsonx.Stringify(failure, 0)
		if code != 1 || !strings.Contains(text, `"code":"credential_refused"`) || !strings.Contains(text, source+" refused the credential") || !strings.Contains(text, variables) {
			t.Errorf("%s: %d %s", source, code, text)
		}
		if project.read(".atlas/atlas-index.json") != before {
			t.Errorf("%s: the index was written", source)
		}
		project.holdsNothingOfTheCaller("the output", text)
	}
}

func TestTheConfigurationOfALibrarySource(t *testing.T) {
	for name, check := range map[string]struct{ source, message string }{
		"a wiki without a space":          {`{"id":"src:wiki","adapter":"confluence","description":"x"}`, "space"},
		"a space of a person":             {`{"id":"src:wiki","adapter":"confluence","space":"~5b10ac8d","description":"x"}`, "space"},
		"a space that is a query":         {`{"id":"src:wiki","adapter":"confluence","space":"ENG\" OR 1=1","description":"x"}`, "space"},
		"a drive without a folder":        {`{"id":"src:drive","adapter":"gdrive","description":"x"}`, "folder"},
		"all of someone's drive":          {`{"id":"src:drive","adapter":"gdrive","folder":"root","description":"x"}`, "folder"},
		"a folder given by its address":   {`{"id":"src:drive","adapter":"gdrive","folder":"https://drive.google.com/drive/folders/abcdefghij","description":"x"}`, "folder"},
		"a folder that would end a query": {`{"id":"src:drive","adapter":"gdrive","folder":"abcdefgh' or 'x","description":"x"}`, "folder"},
	} {
		project := newProject(t, `{"version":1,"sources":[`+check.source+`]}`)
		code, data := project.json("status")
		failure, _ := data.Get("error")
		if text := jsonx.Stringify(failure, 0); code != 1 || !strings.Contains(text, `"code":"invalid_config"`) || !strings.Contains(text, check.message) {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}
}

// equalsFull checks that the index, and what was remembered, are byte for byte what a full
// rebuild writes. It returns the requests the rebuild made of each source.
func (p *libraryProject) equalsFull() (int, int) {
	p.t.Helper()
	updated, state := p.read(".atlas/atlas-index.json"), p.read(".atlas/atlas-state.jsonl")
	wiki, drive := len(p.wiki.Requests()), len(p.drive.Requests())
	if code, _, stderr := p.atlas("index", "--allow-network", "--full"); code != 0 {
		p.t.Fatal(stderr)
	}
	if p.read(".atlas/atlas-index.json") != updated {
		p.t.Error("the updated index is not the one a full rebuild writes")
	}
	if memoryOf(p.read(".atlas/atlas-state.jsonl")) != memoryOf(state) {
		p.t.Error("what was remembered differs from what a full rebuild remembers")
	}
	return len(p.wiki.Requests()) - wiki, len(p.drive.Requests()) - drive
}

// A larger library, made up: a tree of pages with comments and labels, and folders of files of
// every kind the drive source reads.
func (p *libraryProject) grow(pages, files int) {
	for n := 0; n < pages; n++ {
		id := strconv.Itoa(1000 + n)
		parent := "100"
		if n >= 10 {
			parent = strconv.Itoa(1000 + n%10)
		}
		page := fakeapi.ConfluencePage{ID: id, Title: "Page " + id, ParentID: parent, Version: 1,
			Body: "<h2>About " + id + "</h2><p>Links to <ac:link><ri:page ri:content-title=\"Page " + strconv.Itoa(1000+(n+1)%pages) + "\" /></ac:link>.</p>"}
		if n%3 == 0 {
			page.Comments = []fakeapi.ConfluenceComment{{ID: strconv.Itoa(50000 + n), Body: "<p>Seen.</p>", Version: 1}}
			page.Labels = []string{"generated"}
		}
		p.wiki.Pages = append(p.wiki.Pages, page)
	}
	kinds := []string{fakeapi.DriveDocument, fakeapi.DriveSpreadsheet, fakeapi.DrivePresentation, "text/plain", "text/markdown", "application/pdf"}
	for n := 0; n < 5; n++ {
		p.drive.Files = append(p.drive.Files, fakeapi.DriveFile{ID: "fld-gen-" + strconv.Itoa(10+n), Name: "Folder " + strconv.Itoa(n), MimeType: fakeapi.DriveFolder, Parent: "fld-root-0001", Modified: "2026-01-05T09:00:00.000Z", Version: 1})
	}
	for n := 0; n < files; n++ {
		p.drive.Files = append(p.drive.Files, fakeapi.DriveFile{
			ID: "gen-file-" + strconv.Itoa(1000+n), Name: "File " + strconv.Itoa(n), MimeType: kinds[n%len(kinds)], Parent: "fld-gen-" + strconv.Itoa(10+n%5),
			Modified: "2026-02-01T10:00:00.000Z", Version: 1, Content: "line one of " + strconv.Itoa(n) + "\nline two\n",
		})
	}
}

func TestUpdatesOfALibraryOverGeneratedChanges(t *testing.T) {
	project := newLibraryProject(t)
	// The files of the project are given the time of a file nobody touched for an hour: one
	// written within the last seconds has no tag (sourcefs.TagOf), and whether it has one would
	// depend on when each run starts.
	project.settle()
	project.grow(60, 120)
	random := rand.New(rand.NewPCG(7, 11))
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	pages, files := len(project.wiki.Pages), len(project.drive.Files)
	wikiFull, driveFull := project.equalsFull()

	changes := map[string]func(){
		"a page is edited": func() {
			page := &project.wiki.Pages[4+random.IntN(len(project.wiki.Pages)-4)]
			page.Version++
			page.Body += "<p>Edited " + strconv.Itoa(page.Version) + ".</p>"
		},
		"a page is moved": func() {
			page := &project.wiki.Pages[14+random.IntN(len(project.wiki.Pages)-14)]
			page.ParentID = project.wiki.Pages[4+random.IntN(10)].ID
		},
		"a comment is added": func() {
			page := &project.wiki.Pages[4+random.IntN(len(project.wiki.Pages)-4)]
			page.Comments = append(page.Comments, fakeapi.ConfluenceComment{ID: strconv.Itoa(60000 + random.IntN(10000)), Body: "<p>Later.</p>", Version: 1})
		},
		"a page is deleted": func() {
			at := 14 + random.IntN(len(project.wiki.Pages)-14)
			project.wiki.Pages = append(project.wiki.Pages[:at], project.wiki.Pages[at+1:]...)
		},
		"a file is edited": func() {
			file := &project.drive.Files[10+random.IntN(len(project.drive.Files)-10)]
			file.Version++
			file.Modified = "2026-03-" + strconv.Itoa(10+file.Version%18) + "T10:00:00.000Z"
			file.Content += "edited " + strconv.Itoa(file.Version) + "\n"
		},
		"a file is renamed": func() {
			file := &project.drive.Files[10+random.IntN(len(project.drive.Files)-10)]
			file.Name += " (renamed)"
			file.Version++
		},
		"a file is moved": func() {
			file := &project.drive.Files[10+random.IntN(len(project.drive.Files)-10)]
			file.Parent = "fld-gen-" + strconv.Itoa(10+random.IntN(5))
			file.Version++
		},
		"a file is deleted": func() {
			at := 10 + random.IntN(len(project.drive.Files)-10)
			project.drive.Files = append(project.drive.Files[:at], project.drive.Files[at+1:]...)
		},
		"a folder is renamed": func() {
			folder := &project.drive.Files[5+random.IntN(5)]
			folder.Name += "+"
			folder.Version++
		},
	}
	var names []string
	for name := range changes {
		names = append(names, name)
	}
	sort.Strings(names)
	wikiUpdates, driveUpdates, wikiRebuilds, driveRebuilds := 0, 0, 0, 0
	var updating, rebuilding time.Duration
	const steps = 24
	for step := 0; step < steps; step++ {
		name := names[random.IntN(len(names))]
		changes[name]()
		wiki, drive := len(project.wiki.Requests()), len(project.drive.Requests())
		started := time.Now()
		code, data := project.json("index", "--allow-network")
		updating += time.Since(started)
		if update, _ := data.Get("update"); code != 0 || !strings.Contains(jsonx.Stringify(update, 0), `"mode":"incremental"`) {
			t.Fatalf("step %d (%s): %d %s", step, name, code, jsonx.Stringify(data, 0))
		}
		wikiUpdates += len(project.wiki.Requests()) - wiki
		driveUpdates += len(project.drive.Requests()) - drive
		started = time.Now()
		wikiRebuild, driveRebuild := project.equalsFull()
		rebuilding += time.Since(started)
		wikiRebuilds += wikiRebuild
		driveRebuilds += driveRebuild
		if t.Failed() {
			t.Fatalf("step %d: %s", step, name)
		}
	}
	t.Logf("a full run of %d pages and %d files: %d requests of the wiki, %d of the drive", pages, files, wikiFull, driveFull)
	t.Logf("over %d changes: updates made %d requests of the wiki and %d of the drive, in %v; full rebuilds %d and %d, in %v",
		steps, wikiUpdates, driveUpdates, updating.Round(time.Millisecond), wikiRebuilds, driveRebuilds, rebuilding.Round(time.Millisecond))
	if driveUpdates*3 > driveRebuilds {
		t.Errorf("updates of the drive asked for %d, full rebuilds for %d", driveUpdates, driveRebuilds)
	}
}
