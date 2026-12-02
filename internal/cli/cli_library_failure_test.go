package cli

import (
	"net/http"
	"strings"
	"testing"
)

// ADR 0016 for the library sources: a wiki or a drive that cannot be read to the end stops the
// run and leaves the index and what was remembered as they were; a part that cannot be read this
// time keeps what was read of it before, marked as not readable now.

// listingOf answers a request for what is in one folder of the drive.
func listingOf(folder string, status int, body string, headers ...string) func(w http.ResponseWriter, r *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/drive/v3/files" || !strings.Contains(r.URL.Query().Get("q"), folder) {
			return false
		}
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
		return true
	}
}

const driveTooOften = `{"error":{"code":403,"message":"not repeated","errors":[{"domain":"usageLimits","reason":"userRateLimitExceeded"}]}}`

var libraryFailures = map[string]struct {
	fail   func(p *libraryProject)
	source string
	reason string
	// Only a run that asks for everything meets it.
	full bool
}{
	"the wiki fails when asked for the pages": {func(p *libraryProject) {
		p.wiki.Intercept = answerWith("/pages", http.StatusInternalServerError, "")
	}, "src:wiki", "adapter_error", false},
	"the wiki says to wait when asked for the labels of a page": {func(p *libraryProject) {
		p.wiki.Intercept = answerWith("/labels", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:wiki", "rate_limited", false},
	"the wiki says to wait when asked for the comments of a page": {func(p *libraryProject) {
		p.wiki.Intercept = answerWith("/footer-comments", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:wiki", "rate_limited", false},
	"the drive fails when asked what is in a folder": {func(p *libraryProject) {
		p.drive.Intercept = listingOf("fld-decisions1", http.StatusInternalServerError, "")
	}, "src:drive", "adapter_error", false},
	"the drive says to wait when asked what is in a folder": {func(p *libraryProject) {
		p.drive.Intercept = listingOf("fld-decisions1", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:drive", "rate_limited", false},
	"the drive says to wait when asked for the content of a file": {func(p *libraryProject) {
		p.drive.Intercept = answerWith("/export", http.StatusTooManyRequests, "", "Retry-After", "3600")
	}, "src:drive", "rate_limited", true},
	"the drive says to wait, in its answer only, when asked for the content of a file": {func(p *libraryProject) {
		p.drive.Intercept = answerWith("/export", http.StatusForbidden, driveTooOften, "Retry-After", "3600")
	}, "src:drive", "rate_limited", true},
}

func TestALibraryThatCannotBeReadToTheEndStopsTheRunAndLeavesTheIndexAsItWas(t *testing.T) {
	for name, check := range libraryFailures {
		for _, arguments := range [][]string{{"index", "--allow-network"}, {"index", "--allow-network", "--full"}} {
			if check.full && len(arguments) == 2 {
				continue
			}
			t.Run(name+", "+strings.Join(arguments, " "), func(t *testing.T) {
				project := newLibraryProject(t)
				project.settle()
				if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
					t.Fatal(stderr)
				}
				index, state := project.read(".atlas/atlas-index.json"), project.read(".atlas/atlas-state.jsonl")
				check.fail(project)
				project.now = "2026-07-01T00:00:00Z"
				stopped(t, name, project.atlas, project.read, arguments, check.source, check.reason, index, state)
				_, _, stderr := project.atlas(arguments...)
				project.holdsNothingOfTheCaller("the message", stderr)
			})
		}
	}
}

func TestAPartOfALibraryThatCannotBeReadKeepsWhatWasReadOfItBefore(t *testing.T) {
	for name, check := range map[string]struct {
		refuse    func(p *libraryProject)
		arguments []string
		source    string
		path      string
		evidence  string
		gap       string
	}{
		"the comments of a page": {func(p *libraryProject) { p.wiki.Intercept = refuseWith(http.StatusForbidden, "/footer-comments") },
			[]string{"index", "--allow-network"}, "src:wiki", "pages/111/comments/9001.md", "ev:pages/111/comments/9001.md", "The comments of ENG/111 could not be read"},
		"what is in a folder": {func(p *libraryProject) { p.drive.Intercept = listingOf("fld-decisions1", http.StatusForbidden, "") },
			[]string{"index", "--allow-network"}, "src:drive", "files/doc-adr-000008.md", "ev:files/doc-adr-000008.md#L8-18", "The contents of fld-decisions1 could not be read"},
		"the content of a file": {func(p *libraryProject) {
			p.drive.Intercept = answerWith("doc-adr-000008/export", http.StatusInternalServerError, "")
		},
			[]string{"index", "--allow-network", "--full"}, "src:drive", "files/doc-adr-000008.md", "ev:files/doc-adr-000008.md#L8-18", ""},
	} {
		t.Run(name, func(t *testing.T) {
			project := newLibraryProject(t)
			project.settle()
			if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
				t.Fatal(stderr)
			}
			first := project.read(".atlas/atlas-index.json")
			if evidenceAt(t, first, check.source, check.path)[check.evidence] != "available" {
				t.Fatalf("the index of the first run does not hold what the test needs: %v", evidenceAt(t, first, check.source, check.path))
			}
			check.refuse(project)
			project.now = "2026-07-01T00:00:00Z"
			code, _, stderr := project.atlas(check.arguments...)
			index := project.read(".atlas/atlas-index.json")
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if check.gap != "" && !strings.Contains(index, check.gap) {
				t.Errorf("the index does not say what could not be read: %q", check.gap)
			}
			// Every record that cites the document is kept, its evidence marked.
			marked := map[string]string{}
			for id := range evidenceAt(t, first, check.source, check.path) {
				marked[id] = "inaccessible"
			}
			same(t, "what was read of the part before", evidenceAt(t, index, check.source, check.path), marked)
			// The decision the file of the drive holds is not lost.
			if !strings.Contains(index, `"id":"decision:doc-adr-000008"`) || !strings.Contains(index, `"id":"decision:ENG/111"`) {
				t.Error("a decision was lost")
			}

			// Read again, it is as it was.
			project.wiki.Intercept, project.drive.Intercept = nil, nil
			if code, _, stderr := project.atlas(check.arguments...); code != 0 {
				t.Fatal(stderr)
			}
			after := project.read(".atlas/atlas-index.json")
			same(t, "what is read of the part again", evidenceAt(t, after, check.source, check.path), evidenceAt(t, first, check.source, check.path))
			if check.gap != "" && strings.Contains(after, check.gap) {
				t.Errorf("the index still says %q", check.gap)
			}
		})
	}
}
