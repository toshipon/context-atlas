package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The owner's decision (ADR 0013, section 11): a run whose credential is refused is an error.
// It ends with an exit code that is not 0, says why and what to do, and leaves the index and
// what was remembered as they were. A token that expires must not empty an index.

const otherToken = "another-made-up-token-that-is-refused"

func refuseWith(status int, suffix string) func(w http.ResponseWriter, r *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, suffix) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message": "Bad credentials for token=` + remoteToken + `"}`))
			return true
		}
		return false
	}
}

var refusals = map[string]struct {
	refuse func(p *remoteProject)
	source string
	// What the message must name as the way to put it right.
	remedy string
}{
	"the code host refuses the token":                                         {func(p *remoteProject) { p.env["ATLAS_GITHUB_TOKEN"] = otherToken }, "src:github", "ATLAS_GITHUB_TOKEN"},
	"the code host does not let the token read the repository":                {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusForbidden, "/issues") }, "src:github", "ATLAS_GITHUB_TOKEN"},
	"the code host answers as it does for a repository the token may not see": {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusNotFound, "/issues") }, "src:github", "ATLAS_GITHUB_TOKEN"},
	"the code host refuses the token in the middle of a run":                  {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusUnauthorized, "/issues/comments") }, "src:github", "ATLAS_GITHUB_TOKEN"},
	"the tracker refuses the token":                                           {func(p *remoteProject) { p.env["ATLAS_JIRA_TOKEN"] = otherToken }, "src:jira", "ATLAS_JIRA_TOKEN"},
	"the tracker does not let the account read the project":                   {func(p *remoteProject) { p.jira.Intercept = refuseWith(http.StatusForbidden, "/search/jql") }, "src:jira", "ATLAS_JIRA_EMAIL"},
	"the tracker refuses the token when asked for the comments of an issue": {func(p *remoteProject) {
		p.jira.EmbeddedComments = 0
		p.jira.Intercept = refuseWith(http.StatusUnauthorized, "/comment")
	}, "src:jira", "ATLAS_JIRA_TOKEN"},
}

func TestACredentialThatIsRefusedStopsTheRunAndLeavesTheIndexAsItWas(t *testing.T) {
	for name, check := range refusals {
		for _, arguments := range [][]string{{"index", "--allow-network"}, {"index", "--allow-network", "--full"}} {
			t.Run(name+", "+strings.Join(arguments, " "), func(t *testing.T) {
				project := newRemoteProject(t)
				if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
					t.Fatal(stderr)
				}
				index, state := project.read2(".atlas/atlas-index.json"), project.read2(".atlas/atlas-state.jsonl")
				if !strings.Contains(index, `"id":"issue:ORD-42"`) || !strings.Contains(index, `"id":"change:acme/orders/3"`) {
					t.Fatal("the index of the first run does not hold what the test needs")
				}

				check.refuse(project)
				project.now = "2026-07-01T00:00:00Z"
				code, stdout, stderr := project.atlas(arguments...)
				if code == 0 || !strings.HasPrefix(stderr, "error: ") || stdout != "" {
					t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
				}
				// It says which source, why, and what to do, and shows no credential: neither
				// the one that works, nor the one that was refused, nor what the server said.
				for _, expected := range []string{check.source, "refused the credential", check.remedy, "Nothing was written"} {
					if !strings.Contains(stderr, expected) {
						t.Errorf("the message lacks %q: %s", expected, stderr)
					}
				}
				project.holdsNothingOfTheCaller("the message", stderr)
				if strings.Contains(stderr, otherToken) || strings.Contains(stderr, "Bad credentials") {
					t.Errorf("the message repeats a credential or what the server said: %s", stderr)
				}
				if project.read2(".atlas/atlas-index.json") != index {
					t.Error("the index was written")
				}
				if project.read2(".atlas/atlas-state.jsonl") != state {
					t.Error("what was remembered was written")
				}
				entries, _ := os.ReadDir(filepath.Join(project.directory, ".atlas"))
				// The configuration, .gitignore, the index, the state and the words (ADR 0102).
				if len(entries) != 5 {
					t.Errorf("%d files in the index directory", len(entries))
				}

				// For a program: a code of its own.
				code, data := project.json(arguments...)
				failure, _ := data.Get("error")
				if text := jsonx.Stringify(failure, 0); code != 1 || !strings.Contains(text, `"code":"credential_refused"`) || !strings.Contains(text, check.source) {
					t.Errorf("as JSON: %d %s", code, text)
				}
				if project.read2(".atlas/atlas-index.json") != index || project.read2(".atlas/atlas-state.jsonl") != state {
					t.Error("the index or what was remembered was written")
				}
			})
		}
	}
}

func TestACredentialThatIsRefusedOnTheFirstRunLeavesNoIndex(t *testing.T) {
	for name, check := range refusals {
		project := newRemoteProject(t)
		check.refuse(project)
		code, stdout, stderr := project.atlas("index", "--allow-network")
		if code == 0 || stdout != "" || !strings.Contains(stderr, check.source+" refused the credential") {
			t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", name, code, stdout, stderr)
		}
		if entries, _ := os.ReadDir(filepath.Join(project.directory, ".atlas")); len(entries) != 1 {
			t.Errorf("%s: %d files in the index directory", name, len(entries))
		}
	}
}

// What the decision leaves as it was: a part of a source that the credential may not read is a
// gap of the items it belongs to. The run goes on, and the index says what was not read.
func TestAPartThatMayNotBeReadIsAGapAndNotARefusal(t *testing.T) {
	for name, check := range map[string]struct {
		refuse func(p *remoteProject)
		// An update does not ask again for the commits of a merged pull request, so only a
		// full run meets that refusal.
		arguments []string
		gap       string
	}{
		"the comments of the conversations of the code host": {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusForbidden, "/issues/comments") },
			[]string{"index", "--allow-network"}, "The comments of acme/orders#1 could not be read"},
		"the commits of a pull request": {func(p *remoteProject) { p.github.Intercept = refuseWith(http.StatusForbidden, "/pulls/3/commits") },
			[]string{"index", "--allow-network", "--full"}, "The commits of acme/orders#3 could not be read"},
		"the comments of an issue of the tracker": {func(p *remoteProject) {
			p.jira.EmbeddedComments = 0
			p.jira.Intercept = refuseWith(http.StatusForbidden, "/comment")
		}, []string{"index", "--allow-network"}, "The comments of ORD-42 could not be read"},
	} {
		project := newRemoteProject(t)
		if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
			t.Fatal(stderr)
		}
		check.refuse(project)
		project.now = "2026-07-01T00:00:00Z"
		code, _, stderr := project.atlas(check.arguments...)
		index := project.read2(".atlas/atlas-index.json")
		if code != 0 || stderr != "" {
			t.Errorf("%s: exit %d: %s", name, code, stderr)
		}
		for _, expected := range []string{`"id":"issue:ORD-42"`, `"id":"issue:acme/orders/1"`, `"id":"change:acme/orders/3"`, check.gap} {
			if !strings.Contains(index, expected) {
				t.Errorf("%s: the index lacks %q", name, expected)
			}
		}
	}
}

func TestWhatChangedIsNotToldWithACredentialThatIsRefused(t *testing.T) {
	for name, check := range refusals {
		project := newRemoteProject(t)
		if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
			t.Fatal(stderr)
		}
		index, state := project.read2(".atlas/atlas-index.json"), project.read2(".atlas/atlas-state.jsonl")
		check.refuse(project)
		code, stdout, stderr := project.atlas("status", "--changes", "--allow-network")
		if code == 0 || stdout != "" {
			t.Errorf("%s: exit %d\nstdout: %s", name, code, stdout)
		}
		for _, expected := range []string{check.source + " refused the credential", check.remedy, "What changed since the index was built cannot be told."} {
			if !strings.Contains(stderr, expected) {
				t.Errorf("%s: the message lacks %q: %s", name, expected, stderr)
			}
		}
		project.holdsNothingOfTheCaller("the message", stderr)
		if strings.Contains(stderr, otherToken) || project.read2(".atlas/atlas-index.json") != index || project.read2(".atlas/atlas-state.jsonl") != state {
			t.Errorf("%s: the message repeats a credential, or something was written: %s", name, stderr)
		}
	}
}

// A credential that is not there is found before anything is asked, and stops the run in the
// same way: with what is needed, and with the index as it was.
func TestACredentialThatIsMissingLeavesTheIndexAsItWas(t *testing.T) {
	for name, check := range map[string]struct {
		forget func(p *remoteProject)
		needs  string
	}{
		"the token of the code host": {func(p *remoteProject) { delete(p.env, "ATLAS_GITHUB_TOKEN") }, "src:github needs"},
		"the token of the tracker":   {func(p *remoteProject) { delete(p.env, "ATLAS_JIRA_TOKEN") }, "src:jira needs ATLAS_JIRA_TOKEN"},
	} {
		project := newRemoteProject(t)
		if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
			t.Fatal(stderr)
		}
		index, state, before := project.read2(".atlas/atlas-index.json"), project.read2(".atlas/atlas-state.jsonl"), project.requests()
		check.forget(project)
		for _, arguments := range [][]string{{"index", "--allow-network"}, {"index", "--allow-network", "--full"}} {
			code, stdout, stderr := project.atlas(arguments...)
			if code == 0 || stdout != "" || !strings.Contains(stderr, check.needs) {
				t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", name, code, stdout, stderr)
			}
			project.holdsNothingOfTheCaller("the message", stderr)
		}
		if project.requests() != before || project.read2(".atlas/atlas-index.json") != index || project.read2(".atlas/atlas-state.jsonl") != state {
			t.Errorf("%s: a request was made, or something was written", name)
		}
	}
}

// Checking evidence writes nothing whatever happens. With a credential that is refused it
// counts the evidence of that source as not reachable, and that of the others as it is.
func TestEvidenceOfASourceThatRefusesTheCredentialIsNotReachable(t *testing.T) {
	project := newRemoteProject(t)
	if code, _, stderr := project.atlas("index", "--allow-network"); code != 0 {
		t.Fatal(stderr)
	}
	index, state := project.read2(".atlas/atlas-index.json"), project.read2(".atlas/atlas-state.jsonl")
	project.env["ATLAS_GITHUB_TOKEN"] = otherToken
	code, data := project.json("status", "--verify", "--allow-network")
	verification, _ := data.Get("verification")
	text := jsonx.Stringify(verification, 0)
	if code != 0 || !strings.Contains(text, `"evidence":{"fetched":12,"stale":0,"inaccessible":8}`) {
		t.Errorf("%d %s", code, text)
	}
	project.holdsNothingOfTheCaller("the output", jsonx.Stringify(data, 0))
	if strings.Contains(jsonx.Stringify(data, 0), otherToken) || project.read2(".atlas/atlas-index.json") != index || project.read2(".atlas/atlas-state.jsonl") != state {
		t.Error("a credential is repeated, or something was written")
	}
}
