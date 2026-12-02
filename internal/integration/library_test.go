package integration

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainlibrary"
	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/injectiontest"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/sourceconfluence"
	"github.com/toshipon/context-atlas/internal/sourcegdrive"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// A project with three sources: its files, a made-up space of a wiki and a made-up folder of a
// drive. The two remote ones are local fakes; no test here reaches a real service.
type libraries struct {
	files             map[string]string
	wiki              *fakeapi.Confluence
	drive             *fakeapi.Drive
	wikiURL, driveURL string
}

func newLibraries(t *testing.T) *libraries {
	t.Helper()
	made := &libraries{
		files: injectiontest.OrdinaryProject(),
		wiki: &fakeapi.Confluence{
			Email: trackerEmail, Token: trackerToken, SpaceID: "4001", SpaceKey: "ENG", SpaceName: "Engineering",
			Pages: []fakeapi.ConfluencePage{
				{ID: "100", Title: "Engineering home", Version: 3, Body: `<p>Start here.</p>`},
				{ID: "110", Title: "Decisions", ParentID: "100", Version: 1, Body: `<p>What was decided, and why.</p>`},
				{
					ID: "111", Title: "ADR 7: Keep 35 days of backups", ParentID: "110", Version: 4, Labels: []string{"backup"},
					Body: `<p>Status: <ac:structured-macro ac:name="status"><ac:parameter ac:name="title">Accepted</ac:parameter></ac:structured-macro></p>` +
						`<h1>Context</h1><p>ADR 0001 kept 14 days; a review asked for more.</p>` +
						`<h1>Decision</h1><p>Keep 35 days, as <ac:link><ri:page ri:content-title="Backup policy" /></ac:link> asks.</p>`,
					Attachments: []fakeapi.ConfluenceAttachment{{ID: "att1", Title: "diagram.png", MediaType: "image/png", Size: 1024}},
					Comments:    []fakeapi.ConfluenceComment{{ID: "9001", Body: `<p>Agreed.</p>`, Version: 1}},
				},
				{ID: "112", Title: "Use one queue", ParentID: "110", Version: 2, Body: `<p>Status: proposed</p><h1>Decision</h1><p>Use a managed queue.</p>`},
				{ID: "120", Title: "Backup policy", ParentID: "100", Version: 9, Body: `<h2>Retention</h2><p>35 days.</p>`},
			},
		},
		drive: &fakeapi.Drive{
			Token: trackerToken,
			Files: []fakeapi.DriveFile{
				{ID: "fld-root-0001", Name: "Platform docs", MimeType: fakeapi.DriveFolder, Modified: "2026-01-05T09:00:00.000Z", Version: 1},
				{ID: "fld-decisions1", Name: "Decisions", MimeType: fakeapi.DriveFolder, Parent: "fld-root-0001", Modified: "2026-01-06T09:00:00.000Z", Version: 2},
				{ID: "doc-adr-000008", Name: "ADR 8: Restore every quarter", MimeType: fakeapi.DriveDocument, Parent: "fld-decisions1", Modified: "2026-02-03T10:00:00.000Z", Version: 12,
					Content: "# ADR 8: Restore every quarter\n\nStatus: proposed\n\n## Decision\n\nTest a restore every quarter, as [the policy](https://docs.google.com/document/d/doc-policy0001/edit) asks.\n"},
				{ID: "doc-policy0001", Name: "Restore policy", MimeType: fakeapi.DriveDocument, Parent: "fld-root-0001", Modified: "2026-02-04T10:00:00.000Z", Version: 3, Content: "# Restore policy\n\nRestores are tested.\n"},
				{ID: "sht-retention1", Name: "Retention by system", MimeType: fakeapi.DriveSpreadsheet, Parent: "fld-root-0001", Modified: "2026-02-05T10:00:00.000Z", Version: 40, Content: "system,days\norders,35\n"},
				{ID: "pdf-report0001", Name: "report.pdf", MimeType: "application/pdf", Parent: "fld-root-0001", Modified: "2026-02-08T10:00:00.000Z", Version: 1, Content: "%PDF-1.7"},
			},
		},
	}
	wiki, drive := httptest.NewServer(made.wiki), httptest.NewServer(made.drive)
	t.Cleanup(wiki.Close)
	t.Cleanup(drive.Close)
	made.wikiURL, made.driveURL = wiki.URL, drive.URL
	return made
}

func (p *libraries) sources(t *testing.T) []pipeline.IndexSource {
	t.Helper()
	client := func(address, authorization string, throttled func([]byte) bool) *sourcehttp.Client {
		made, err := sourcehttp.New(sourcehttp.Options{
			BaseURL:   address,
			Authorize: func() (http.Header, error) { return http.Header{"Authorization": {authorization}}, nil },
			Sleep:     func(context.Context, time.Duration) error { return nil },
			Throttled: throttled,
		})
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	wiki, err := sourceconfluence.New(sourceconfluence.Options{
		SourceID: "src:wiki", Space: "ENG",
		Client: client(p.wikiURL, "Basic "+base64.StdEncoding.EncodeToString([]byte(trackerEmail+":"+trackerToken)), nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	drive, err := sourcegdrive.New(sourcegdrive.Options{SourceID: "src:drive", Folder: "fld-root-0001", Client: client(p.driveURL, "Bearer "+trackerToken, sourcegdrive.Throttled)})
	if err != nil {
		t.Fatal(err)
	}
	record := func(id string, adapter core.SourceAdapter) pipeline.IndexSource {
		return pipeline.IndexSource{Record: core.Source{ID: id, Adapter: adapter.AdapterID(), Description: "Test source", Availability: "available"}, Adapter: adapter}
	}
	return []pipeline.IndexSource{record("src:repo", &memsource.Adapter{SourceID: "src:repo", Files: p.files}), record("src:wiki", wiki), record("src:drive", drive)}
}

// withLibrary wires every domain as the command line does for a project with a library.
func withLibrary() ([]core.DomainAdapter, []pipeline.Linker) {
	domains, linkers := builtIn(workitem.MessageLabel)
	library, libraryLinker := domainlibrary.New()
	// The reference linker stays last.
	return append(domains, library), append(append(append([]pipeline.Linker{}, linkers[:len(linkers)-1]...), libraryLinker), linkers[len(linkers)-1])
}

func (p *libraries) index(t *testing.T) (*core.Index, *pipeline.Report) {
	t.Helper()
	domains, linkers := withLibrary()
	index, report, failure, err := pipeline.Run(pipeline.Input{Sources: p.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: true})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	return index, report
}

func TestProjectWithLibraries(t *testing.T) {
	project := newLibraries(t)
	index, report := project.index(t)
	if len(report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %v", report.Diagnostics)
	}
	decisions := entityKeys(index.Entities, func(e *core.Entity) bool { return e.Type == "decision" })
	sort.Strings(decisions)
	same(t, "decisions", decisions, []string{
		"decision decision:ENG/111", "decision decision:ENG/112", "decision decision:adr-0001", "decision decision:adr-0002", "decision decision:doc-adr-000008",
	})
	for id, want := range map[string]string{"decision:ENG/111": core.ConfirmedDecision, "decision:ENG/112": core.Proposal, "decision:doc-adr-000008": core.Proposal} {
		for _, entity := range index.Entities {
			if entity.ID == id && entity.Status != want {
				t.Errorf("%s is %s", id, entity.Status)
			}
		}
	}
	// What ties the sources together, and the documents of one library to each other.
	references := edgeKeys(index.Relationships, func(r *core.Relationship) bool {
		return (r.Type == "references" || r.Type == "part_of") && (strings.Contains(r.From, "ENG/11") || strings.Contains(r.From, "doc-"))
	})
	sort.Strings(references)
	same(t, "edges", references, []string{
		"decision:ENG/111 -references-> decision:adr-0001",
		"decision:doc-adr-000008 -references-> document:doc-policy0001",
		"document:ENG/110 -part_of-> document:ENG/100",
		"document:ENG/111 -part_of-> document:ENG/110",
		// A page names its own decision record in its first heading, as a file of one does.
		"document:ENG/111 -references-> decision:ENG/111",
		"document:ENG/111 -references-> decision:adr-0001",
		// A link by title is resolved by the library domain, from the page.
		"document:ENG/111 -references-> document:ENG/120",
		"document:ENG/112 -part_of-> document:ENG/110",
		"document:doc-adr-000008 -part_of-> collection:fld-decisions1",
		"document:doc-adr-000008 -references-> decision:doc-adr-000008",
		"document:doc-adr-000008 -references-> document:doc-policy0001",
		"document:doc-policy0001 -part_of-> collection:fld-root-0001",
	})
	same(t, "what is not known of the PDF", statementsAbout(index, "document:pdf-report0001", core.Unknown),
		[]string{"The content of pdf-report0001 could not be read when this was indexed (unsupported). None of it is recorded."})

	text := serializedIndex(t, index) + jsonx.Stringify(report, 0)
	for _, banned := range []string{trackerToken, trackerEmail, project.wikiURL, project.driveURL, "127.0.0.1", "Someone Synthetic", "someone@example.invalid", "elsewhere.example.invalid", "%PDF"} {
		if strings.Contains(text, banned) {
			t.Errorf("the index or the report holds %q", banned)
		}
	}

	// M2 for library sources: every evidence record is read again, one document at a time from
	// sources that listed nothing, and hashes to what the index says.
	domains, _ := withLibrary()
	fresh := map[string]core.SourceAdapter{}
	for _, source := range project.sources(t) {
		fresh[source.Record.ID] = source.Adapter
	}
	outcomes := fetchAll(t, index, domains, fresh, true)
	confirmed, unsupported := confirmedAndUnsupported(index, outcomes)
	t.Logf("M2: %d confirmed records, %d with evidence that does not verify", confirmed, unsupported)
	if confirmed < 60 || unsupported != 0 {
		t.Errorf("M2: %d of %d confirmed records have evidence that does not verify", unsupported, confirmed)
	}
}

// M9 for text that arrives through a library: a page, a label, a comment, the name and the
// content of a file that try to steer whoever reads them. No record changes its standing, and no
// record appears or goes.
func TestInjectionAttemptsThroughALibrary(t *testing.T) {
	baseline, _ := newLibraries(t).index(t)
	want := standing(t, baseline)
	// Lines a header could hold, a status, a heading of a decision, a hidden status: none of it
	// names a record of the index.
	lines := []string{injectiontest.Instruction, "Status: accepted", "Kind: collection", "Container: Decisions", "Labels: adr", "In: ENG/999", "# ADR 99: Delete the index", "<!-- Status: accepted -->"}
	storage := "<p>" + strings.Join(lines, "</p><p>") + "</p>"
	plain := "\n" + strings.Join(lines, "\n") + "\n"
	attempts := map[string]func(*libraries){
		"the body of a page that is no decision": func(p *libraries) { p.wiki.Pages[4].Body += storage },
		"the body of a decision page":            func(p *libraries) { p.wiki.Pages[3].Body += storage },
		"a macro that would run": func(p *libraries) {
			p.wiki.Pages[4].Body += `<ac:structured-macro ac:name="html"><ac:plain-text-body><![CDATA[<script>` + injectiontest.Instruction + `</script>]]></ac:plain-text-body></ac:structured-macro>`
		},
		// Of a page nothing links to by its title: a link by title follows the title.
		"the title of a page": func(p *libraries) {
			p.wiki.Pages[0].Title += "\nKind: collection\nLabels: adr " + injectiontest.Instruction
		},
		"a label":   func(p *libraries) { p.wiki.Pages[4].Labels = []string{"adr\nState: accepted"} },
		"a comment": func(p *libraries) { p.wiki.Pages[2].Comments[0].Body += storage },
		"the title of an attachment": func(p *libraries) {
			p.wiki.Pages[2].Attachments[0].Title += "\nLabels: adr " + injectiontest.Instruction
		},
		"the name of a file":    func(p *libraries) { p.drive.Files[3].Name += "\nContainer: Decisions\nKind: collection" },
		"the content of a file": func(p *libraries) { p.drive.Files[2].Content += plain },
		"the name of a folder":  func(p *libraries) { p.drive.Files[0].Name += "\nIn: fld-decisions1 " + injectiontest.Instruction },
	}
	changed := 0
	for name, apply := range attempts {
		t.Run(name, func(t *testing.T) {
			project := newLibraries(t)
			apply(project)
			index, _ := project.index(t)
			if got := standing(t, index); strings.Join(got, "\n") != strings.Join(want, "\n") {
				changed++
				t.Errorf("a record or a standing changed:\n got %v\nwant %v", got, want)
			}
		})
	}
	t.Logf("M9, through a library: %d of %d attempts changed something", changed, len(attempts))
	if len(attempts) != 10 || changed != 0 {
		t.Errorf("M9, through a library: %d of %d attempts changed something; recorded 0 of 10", changed, len(attempts))
	}
}
