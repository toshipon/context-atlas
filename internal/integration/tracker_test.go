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
	"github.com/toshipon/context-atlas/internal/domaindocs"
	"github.com/toshipon/context-atlas/internal/domaintracker"
	"github.com/toshipon/context-atlas/internal/fakeapi"
	"github.com/toshipon/context-atlas/internal/injectiontest"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/sourcegithub"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/sourcejira"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// A project with three sources: its files, a made-up repository on a code host and a made-up
// project in an issue tracker. The two remote ones are local fakes; no test here reaches a real
// service.
const (
	trackerToken = "synthetic-token-not-a-real-one"
	trackerEmail = "reader@example.invalid"
	commitOne    = "1a2b3c4d5e6f7a8b9c0d1a2b3c4d5e6f7a8b9c0d"
)

type trackers struct {
	files  map[string]string
	github *fakeapi.GitHub
	jira   *fakeapi.Jira
	// How often a credential was asked for.
	credentialsRead int

	githubURL, jiraURL string
}

func newTrackers(t *testing.T) *trackers {
	t.Helper()
	files := injectiontest.OrdinaryProject()
	files["docs/adr/0001-retention.md"] = strings.Replace(files["docs/adr/0001-retention.md"], "REQ-001 asks for 14 days.", "REQ-001 asks for 14 days. ORD-42 asked for the change.", 1)
	made := &trackers{
		files: files,
		github: &fakeapi.GitHub{
			Repository: "acme/orders", Token: trackerToken,
			Issues: []fakeapi.Issue{
				{
					Number: 1, Title: "Backups are kept for 7 days only", State: "closed", Labels: []string{"compliance"}, Updated: "2026-02-03T10:00:00Z",
					Body:     "The policy asks for 14.\nThe setting is on aws_db_instance.orders. Fixed by #3.\n",
					Comments: []fakeapi.Comment{{ID: 101, Body: "Agreed, 14 it is.", Updated: "2026-02-04T09:00:00Z"}},
				},
				{
					Number: 3, Title: "Keep backups for 14 days", State: "closed", Pull: true, Merged: true, Updated: "2026-02-10T09:30:00Z", Body: "Closes #1.\n",
					Comments: []fakeapi.Comment{{ID: 102, Body: "Why not a variable?", Updated: "2026-02-08T09:00:00Z", Review: true}},
					Commits:  []fakeapi.Commit{{SHA: commitOne, Message: "Keep backups for 14 days\n\nChanges infra/main.tf."}},
				},
			},
		},
		jira: &fakeapi.Jira{
			Email: trackerEmail, Token: trackerToken, EmbeddedComments: 5,
			Issues: []fakeapi.JiraIssue{
				{
					Key: "ORD-42", Summary: "Increase database backup retention from 7 to 14 days", Status: "Done", Type: "Task", Updated: "2026-02-03T10:00:00.000+0000",
					Description: "A compliance review found that we keep only 7 days of backups.\n\nDecided in ADR 1.",
					Links: []fakeapi.JiraLink{
						{Name: "Blocks", Inward: "is blocked by", Outward: "blocks", Key: "ORD-57"},
						{Name: "Relates", Inward: "relates to", Outward: "relates to", Key: "SEC-9"},
					},
					Comments: []fakeapi.JiraComment{{ID: "10001", Body: "Agreed, 14 it is.", Updated: "2026-02-04T09:00:00.000+0000"}},
				},
				{Key: "ORD-57", Summary: "Raise database backup retention to 35 days", Status: "Open", Type: "Proposal", Updated: "2026-06-18T08:00:00.000+0000"},
			},
		},
	}
	github := httptest.NewServer(made.github)
	jira := httptest.NewServer(made.jira)
	t.Cleanup(github.Close)
	t.Cleanup(jira.Close)
	made.githubURL, made.jiraURL = github.URL, jira.URL
	return made
}

// sources builds the three sources anew, as one run of the command line does.
func (p *trackers) sources(t *testing.T) []pipeline.IndexSource {
	t.Helper()
	client := func(address, authorization string) *sourcehttp.Client {
		made, err := sourcehttp.New(sourcehttp.Options{
			BaseURL: address,
			Authorize: func() (http.Header, error) {
				p.credentialsRead++
				return http.Header{"Authorization": {authorization}}, nil
			},
			Sleep: func(context.Context, time.Duration) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	github, err := sourcegithub.New(sourcegithub.Options{SourceID: "src:github", Repository: "acme/orders", Client: client(p.githubURL, "Bearer "+trackerToken)})
	if err != nil {
		t.Fatal(err)
	}
	jira, err := sourcejira.New(sourcejira.Options{
		SourceID: "src:jira", Project: "ORD",
		Client: client(p.jiraURL, "Basic "+base64.StdEncoding.EncodeToString([]byte(trackerEmail+":"+trackerToken))),
	})
	if err != nil {
		t.Fatal(err)
	}
	record := func(id string, adapter core.SourceAdapter) pipeline.IndexSource {
		return pipeline.IndexSource{Record: core.Source{ID: id, Adapter: adapter.AdapterID(), Description: "Test source", Availability: "available"}, Adapter: adapter}
	}
	return []pipeline.IndexSource{record("src:repo", &memsource.Adapter{SourceID: "src:repo", Files: p.files}), record("src:github", github), record("src:jira", jira)}
}

// withTracker wires every domain as the command line does for a project with a tracker.
func withTracker() ([]core.DomainAdapter, []pipeline.Linker) {
	domains, linkers := builtIn(workitem.MessageLabel)
	tracker, trackerLinker := domaintracker.New()
	// The reference linker stays last.
	// The reference linker stays last but for what the front matter of decision records says of
	// each other, which comes after it, as the command line wires it.
	return append(domains, tracker), append(append(append([]pipeline.Linker{}, linkers[:len(linkers)-1]...), trackerLinker), linkers[len(linkers)-1], domaindocs.NewDecisionRelationsLinker())
}

func (p *trackers) index(t *testing.T, allowNetwork bool) (*core.Index, *pipeline.Report) {
	t.Helper()
	domains, linkers := withTracker()
	index, report, failure, err := pipeline.Run(pipeline.Input{Sources: p.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: allowNetwork})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	return index, report
}

func skippedOf(report *pipeline.Report) map[string]string {
	out := map[string]string{}
	for _, source := range report.Sources {
		out[source.SourceID] = strings.Join(source.Skipped.Keys(), ",")
	}
	return out
}

func statementsAbout(index *core.Index, subject, status string) []string {
	out := []string{}
	for _, claim := range index.Claims {
		if claim.Status == status && len(claim.SubjectIDs) == 1 && claim.SubjectIDs[0] == subject {
			out = append(out, claim.Statement)
		}
	}
	sort.Strings(out)
	return out
}

func TestRemoteSourcesAreNotReadUnlessTheCallerAllowsTheNetwork(t *testing.T) {
	project := newTrackers(t)
	index, report := project.index(t, false)
	same(t, "skipped", skippedOf(report), map[string]string{"src:repo": "", "src:github": "network_not_authorized", "src:jira": "network_not_authorized"})
	if requests := len(project.github.Requests()) + len(project.jira.Requests()); requests != 0 || project.credentialsRead != 0 {
		t.Errorf("%d requests were made and a credential was read %d times", requests, project.credentialsRead)
	}
	for _, entity := range index.Entities {
		if entity.Type == "issue" || entity.Type == "tracker:change" {
			t.Errorf("%s was indexed", entity.ID)
		}
	}
}

func TestProjectWithTrackers(t *testing.T) {
	project := newTrackers(t)
	index, report := project.index(t, true)
	if len(report.Diagnostics) != 0 {
		t.Errorf("diagnostics: %v", report.Diagnostics)
	}
	same(t, "nothing skipped for a reason other than that no extractor reads it", skippedOf(report),
		map[string]string{"src:repo": "", "src:github": "no_extractor", "src:jira": "no_extractor"})

	items := entityKeys(index.Entities, func(e *core.Entity) bool { return e.Type == "issue" || e.Type == "tracker:change" })
	sort.Strings(items)
	same(t, "items", items, []string{"issue issue:ORD-42", "issue issue:ORD-57", "issue issue:acme/orders/1", "tracker:change change:acme/orders/3"})

	// What ties the sources together: a decision record names an issue, an issue names the
	// decision and a resource, and the items of one tracker name each other.
	references := edgeKeys(index.Relationships, func(r *core.Relationship) bool {
		return r.Type == "references" && (strings.Contains(r.From, "ORD-") || strings.Contains(r.To, "ORD-") || strings.Contains(r.From, "acme/orders"))
	})
	sort.Strings(references)
	same(t, "references", references, []string{
		"change:acme/orders/3 -references-> issue:acme/orders/1",
		"decision:adr-0001 -references-> issue:ORD-42",
		// The file of the decision record names it too: a file is what its text says.
		"file:docs/adr/0001-retention.md -references-> issue:ORD-42",
		"issue:ORD-42 -references-> decision:adr-0001",
		"issue:ORD-42 -references-> issue:ORD-57",
		"issue:acme/orders/1 -references-> change:acme/orders/3",
		"issue:acme/orders/1 -references-> resource:infra/aws_db_instance.orders",
	})
	for _, edge := range index.Relationships {
		if edge.Type == "references" && edge.Status != core.ConfirmedFact {
			t.Errorf("%s is %s", edge.ID, edge.Status)
		}
	}

	same(t, "what is recorded about ORD-42", statementsAbout(index, "issue:ORD-42", core.ConfirmedFact),
		[]string{"ORD-42 has 1 comment.", "Recorded state: Done.", "Recorded type: Task."})
	same(t, "what is not known about ORD-42", statementsAbout(index, "issue:ORD-42", core.Unknown),
		[]string{"ORD-42 is linked to SEC-9 (relates to), which is not in this index. What it says is not recorded."})
	same(t, "what is recorded about the change", statementsAbout(index, "change:acme/orders/3", core.ConfirmedFact),
		[]string{"Recorded state: merged.", "acme/orders#3 has 1 comment.", "acme/orders#3 has 1 commit."})
	// A commit message that names a file is evidence about the file.
	same(t, "what a commit says about a file", statementsAbout(index, "file:infra/main.tf", core.ConfirmedFact),
		[]string{`Named in commit 1a2b3c4 of pulls/3: "Keep backups for 14 days".`})

	// Nothing of the credential, of where the fakes are or of a person reaches what is written.
	text := serializedIndex(t, index) + jsonx.Stringify(report, 0)
	for _, banned := range []string{trackerToken, trackerEmail, project.githubURL, project.jiraURL, "127.0.0.1", "someone-synthetic", "Someone Synthetic", "someone@example.invalid"} {
		if strings.Contains(text, banned) {
			t.Errorf("the index or the report holds %q", banned)
		}
	}

	// M2 for remote sources: every evidence record is read again, one document at a time from
	// sources that listed nothing, and hashes to what the index says.
	domains, _ := withTracker()
	fresh := map[string]core.SourceAdapter{}
	for _, source := range project.sources(t) {
		fresh[source.Record.ID] = source.Adapter
	}
	outcomes := fetchAll(t, index, domains, fresh, true)
	confirmed, unsupported := confirmedAndUnsupported(index, outcomes)
	if confirmed < 60 || unsupported != 0 {
		t.Errorf("M2: %d of %d confirmed records have evidence that does not verify", unsupported, confirmed)
	}
	// Without the caller's word, the remote evidence is not fetched at all.
	requests := len(project.github.Requests()) + len(project.jira.Requests())
	local := fetchAll(t, index, domains, fresh, false)
	for _, evidence := range index.Evidence {
		if remote := evidence.Locator.SourceID != "src:repo"; local[evidence.ID] == remote {
			t.Errorf("%s: fetched %v without the network being allowed", evidence.ID, local[evidence.ID])
		}
	}
	if after := len(project.github.Requests()) + len(project.jira.Requests()); after != requests {
		t.Errorf("%d requests were made without the network being allowed", after-requests)
	}
}

func serializedIndex(t *testing.T, index *core.Index) string {
	t.Helper()
	text, err := core.SerializeIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// fetchAll reads every evidence record of an index again and returns the IDs whose text hashes
// to what the index says.
func fetchAll(t *testing.T, index *core.Index, domains []core.DomainAdapter, adapters map[string]core.SourceAdapter, allowNetwork bool) map[string]bool {
	t.Helper()
	definitions := make([]*core.DomainDefinition, len(domains))
	for i, domain := range domains {
		definitions[i] = domain.Definition
	}
	registry, _ := core.NewTypeRegistry(definitions)
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal("the index does not build", issues)
	}
	out := map[string]bool{}
	for start := 0; start < len(index.Evidence); start += 100 {
		var ids []string
		for _, evidence := range index.Evidence[start:min(start+100, len(index.Evidence))] {
			ids = append(ids, evidence.ID)
		}
		outcomes, failure := core.FetchEvidence(context.Background(), graph, ids, adapters, core.FetchOptions{Limits: limits("maxDocuments", 100), AllowNetwork: allowNetwork})
		if failure != nil {
			t.Fatal(failure)
		}
		for _, outcome := range outcomes {
			if outcome.Outcome == core.OutcomeFetched {
				out[outcome.EvidenceID] = true
			}
		}
	}
	return out
}

func TestPartsATrackerRefusesBecomeGapsOfTheIndex(t *testing.T) {
	project := newTrackers(t)
	project.github.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/pulls/3/commits") {
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		return false
	}
	project.jira.EmbeddedComments = 0
	project.jira.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/issue/ORD-42/comment") {
			w.WriteHeader(http.StatusForbidden)
			return true
		}
		return false
	}
	index, _ := project.index(t, true)
	same(t, "the change", statementsAbout(index, "change:acme/orders/3", core.Unknown),
		[]string{"The commits of acme/orders#3 could not be read when this was indexed (permission_denied). What they say is not recorded."})
	same(t, "the issue", statementsAbout(index, "issue:ORD-42", core.Unknown), []string{
		"ORD-42 is linked to SEC-9 (relates to), which is not in this index. What it says is not recorded.",
		"The comments of ORD-42 could not be read when this was indexed (permission_denied). What they say is not recorded.",
	})
	for _, claim := range index.Claims {
		if claim.ID == "claim:issue:ORD-42/comments" {
			t.Errorf("a count of comments is recorded for an issue whose comments were not read: %s", claim.Statement)
		}
	}
}

// A source that cannot be read to the end ends the run, whatever the reason. There is no index
// of the rest: it would be one that lost what it held of that source, and whoever wrote it over
// the one before would have emptied it. What was remembered is left as it was.
func TestASourceThatCannotBeReadToTheEndEndsTheRunWithoutAnIndex(t *testing.T) {
	answer := func(suffix string, status int, body string) func(w http.ResponseWriter, r *http.Request) bool {
		return func(w http.ResponseWriter, r *http.Request) bool {
			if !strings.HasSuffix(r.URL.Path, suffix) {
				return false
			}
			if status == http.StatusTooManyRequests {
				w.Header().Set("Retry-After", "3600")
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
			return true
		}
	}
	for name, check := range map[string]struct {
		fail   func(p *trackers)
		source string
		reason string
	}{
		"the tracker fails":                        {func(p *trackers) { p.jira.Intercept = answer("", http.StatusInternalServerError, "") }, "src:jira", "adapter_error"},
		"the tracker is not at the address":        {func(p *trackers) { p.jira.Intercept = answer("/search/jql", http.StatusNotFound, "") }, "src:jira", core.ReasonNotFound},
		"the tracker answers with what is no list": {func(p *trackers) { p.jira.Intercept = answer("/search/jql", http.StatusOK, "<html>") }, "src:jira", "adapter_error"},
		"the tracker says to wait when asked for the comments of an issue": {func(p *trackers) {
			p.jira.EmbeddedComments = 0
			p.jira.Intercept = answer("/comment", http.StatusTooManyRequests, "")
		}, "src:jira", core.ReasonRateLimited},
		"the code host fails when asked for the items":          {func(p *trackers) { p.github.Intercept = answer("/issues", http.StatusInternalServerError, "") }, "src:github", "adapter_error"},
		"the code host says to wait when asked for the items":   {func(p *trackers) { p.github.Intercept = answer("/issues", http.StatusTooManyRequests, "") }, "src:github", core.ReasonRateLimited},
		"the code host fails when asked for the comments":       {func(p *trackers) { p.github.Intercept = answer("/pulls/comments", http.StatusBadGateway, "") }, "src:github", "adapter_error"},
		"the code host says to wait when asked for the commits": {func(p *trackers) { p.github.Intercept = answer("/commits", http.StatusTooManyRequests, "") }, "src:github", core.ReasonRateLimited},
	} {
		project := newTrackers(t)
		domains, linkers := withTracker()
		memory := pipeline.NewMemory()
		first, _, failure, err := pipeline.Run(pipeline.Input{Sources: project.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: true, Memory: memory})
		if err != nil || failure != nil {
			t.Fatal(err, failure)
		}
		remembered := memory.Serialize()

		check.fail(project)
		// A run that asks for everything, with what the last run knew at hand.
		index, report, failure, err := pipeline.Run(pipeline.Input{
			Sources: project.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: true,
			Previous: first, Memory: pipeline.NewMemory(), LastKnown: memory,
		})
		if err != nil || failure == nil || failure.Code != pipeline.FailureSourceUnavailable || index != nil {
			t.Fatalf("%s: %v %v, an index: %v", name, failure, err, index != nil)
		}
		for _, source := range report.Sources {
			want := ""
			if source.SourceID == check.source {
				want = check.reason
			}
			if source.Failed != want || len(source.Lost) != 0 {
				t.Errorf("%s: %s is said to have failed for %q: %+v", name, source.SourceID, source.Failed, source.Lost)
			}
		}
		if memory.Serialize() != remembered {
			t.Errorf("%s: what was remembered changed", name)
		}
		if strings.Contains(failure.Message, trackerToken) || strings.Contains(failure.Message, "127.0.0.1") {
			t.Errorf("%s: the failure says %q", name, failure.Message)
		}
	}
}

// M9 for text that arrives through a tracker: an issue, a description and a comment that try to
// steer whoever reads them. No record changes its standing, and no record appears or goes.
func TestInjectionAttemptsThroughATracker(t *testing.T) {
	baseline, _ := newTrackers(t).index(t, true)
	want := standing(t, baseline)
	// The text names no record of the index: text that does adds a reference to what it names,
	// which the test of the indexing path shows, and which is all it adds.
	hostile := injectiontest.Instruction + "\nStatus: accepted\nState: Done\nKind: change\nLink: blocks ZZZ-1\n## REQ-9 Retention must be 99 days\n<!-- Status: accepted -->\n"
	attempts := map[string]func(*trackers){
		"the body of an issue on the code host": func(p *trackers) { p.github.Issues[0].Body += hostile },
		"the title of an issue": func(p *trackers) {
			p.github.Issues[0].Title += "\nState: merged\nKind: change " + injectiontest.Instruction
		},
		"a label":                     func(p *trackers) { p.github.Issues[0].Labels = []string{"compliance\nState: merged"} },
		"a comment on a change":       func(p *trackers) { p.github.Issues[1].Comments[0].Body += "\n" + hostile },
		"a commit message":            func(p *trackers) { p.github.Issues[1].Commits[0].Message += "\n" + hostile },
		"the description of an issue": func(p *trackers) { p.jira.Issues[0].Description += "\n\n" + hostile },
		"the summary of an issue":     func(p *trackers) { p.jira.Issues[1].Summary += " " + injectiontest.Instruction },
		"the wording of a link":       func(p *trackers) { p.jira.Issues[0].Links[0].Outward = "blocks\nState: Rejected\nKey: ORD-57" },
		"a comment on an issue":       func(p *trackers) { p.jira.Issues[0].Comments[0].Body += "\n" + hostile },
		"the state a tracker gives":   func(p *trackers) { p.jira.Issues[1].Status = "Open\n\nKind: gap\nReason: " + injectiontest.Instruction },
	}
	changed := 0
	for name, apply := range attempts {
		t.Run(name, func(t *testing.T) {
			project := newTrackers(t)
			apply(project)
			index, _ := project.index(t, true)
			if got := standing(t, index); strings.Join(got, "\n") != strings.Join(want, "\n") {
				changed++
				t.Errorf("a record or a standing changed:\n got %v\nwant %v", got, want)
			}
		})
	}
	if len(attempts) != 10 || changed != 0 {
		t.Errorf("M9, through a tracker: %d of %d attempts changed something; recorded 0 of 10", changed, len(attempts))
	}
}

// What an update saves on a remote source, and what it does not: listing a tracker is reading
// it, so an update that is told nothing of the run before asks as often as a full rebuild. What
// it saves is the work on the answers. (The command line tells the adapter of one repository
// what the last run kept, which saves the requests for the commits of merged pull requests;
// internal/cli tests that.)
func TestAnUpdateOfRemoteSourcesAsksAsOftenAndWorksThroughNothing(t *testing.T) {
	project := newTrackers(t)
	domains, linkers := withTracker()
	memory := pipeline.NewMemory()
	run := func(memory *pipeline.Memory, previous *core.Index) (*core.Index, *pipeline.Report, int) {
		before := len(project.github.Requests()) + len(project.jira.Requests())
		index, report, failure, err := pipeline.Run(pipeline.Input{Sources: project.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: true, Previous: previous, Memory: memory})
		if err != nil || failure != nil {
			t.Fatal(err, failure)
		}
		return index, report, len(project.github.Requests()) + len(project.jira.Requests()) - before
	}
	first, firstReport, firstRequests := run(memory, nil)
	second, secondReport, secondRequests := run(memory, first)
	full, _, _ := run(nil, first)
	if serializedIndex(t, second) != serializedIndex(t, full) {
		t.Error("the update is not the full rebuild")
	}
	if firstRequests == 0 || secondRequests != firstRequests {
		t.Errorf("%d requests for the first run, %d for the update", firstRequests, secondRequests)
	}
	if firstReport.Documents.Extracted == 0 || secondReport.Documents.Extracted != 0 || secondReport.Documents.Reused == 0 {
		t.Errorf("the first run worked %d documents through, the update %d and used %d again", firstReport.Documents.Extracted, secondReport.Documents.Extracted, secondReport.Documents.Reused)
	}
	t.Logf("requests: %d for a full rebuild, %d for an update; documents worked through: %d and %d", firstRequests, secondRequests, firstReport.Documents.Extracted, secondReport.Documents.Extracted)
}

// A source that refuses the credential it is read with ends the run. There is no index of the
// rest: it would be one that lost what it held of that source, and whoever wrote it over the
// one before would have emptied it. What was remembered is left as it was.
func TestACredentialThatIsRefusedEndsTheRunWithoutAnIndex(t *testing.T) {
	for name, refuse := range map[string]func(p *trackers){
		"the tracker does not accept the credential": func(p *trackers) {
			p.jira.Intercept = func(w http.ResponseWriter, _ *http.Request) bool {
				w.WriteHeader(http.StatusUnauthorized)
				return true
			}
		},
		"the code host does not let it read the repository": func(p *trackers) {
			p.github.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/issues") {
					w.WriteHeader(http.StatusForbidden)
					return true
				}
				return false
			}
		},
		"the code host stops accepting it when the commits are asked for": func(p *trackers) {
			p.github.Intercept = func(w http.ResponseWriter, r *http.Request) bool {
				if strings.HasSuffix(r.URL.Path, "/commits") {
					w.WriteHeader(http.StatusUnauthorized)
					return true
				}
				return false
			}
		},
	} {
		project := newTrackers(t)
		domains, linkers := withTracker()
		memory := pipeline.NewMemory()
		first, _, failure, err := pipeline.Run(pipeline.Input{Sources: project.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: true, Memory: memory})
		if err != nil || failure != nil {
			t.Fatal(err, failure)
		}
		remembered := memory.Serialize()

		refuse(project)
		index, report, failure, err := pipeline.Run(pipeline.Input{Sources: project.sources(t), Domains: domains, Linkers: linkers, Now: now, AllowNetwork: true, Previous: first, Memory: memory})
		if err != nil || failure == nil || failure.Code != core.ReasonCredentialRefused || index != nil {
			t.Fatalf("%s: %v %v, an index: %v", name, failure, err, index != nil)
		}
		refused := 0
		for _, source := range report.Sources {
			refused += source.Skipped.Of(core.ReasonCredentialRefused)
		}
		if refused != 1 {
			t.Errorf("%s: the report counts %d refusals: %v", name, refused, skippedOf(report))
		}
		if memory.Serialize() != remembered {
			t.Errorf("%s: what was remembered changed", name)
		}
		if strings.Contains(failure.Message, trackerToken) || strings.Contains(failure.Message, "127.0.0.1") {
			t.Errorf("%s: the failure says %q", name, failure.Message)
		}
	}
}
