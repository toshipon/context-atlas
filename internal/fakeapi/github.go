// Package fakeapi holds stand-ins for the remote APIs the tracker sources read, for tests and
// for measurements: a handler over data a test makes up. Nothing here talks to a real service,
// and only tests and tools import it.
package fakeapi

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Comment is a comment on an issue or on a change.
type Comment struct {
	ID      int
	Body    string
	Updated string
	// A comment on a line of a change, as opposed to one in its conversation.
	Review bool
}

// Commit is a commit of a change.
type Commit struct {
	SHA     string
	Message string
}

// Issue is an issue, or a pull request when Pull is set.
type Issue struct {
	Number  int
	Title   string
	Body    string
	State   string
	Labels  []string
	Updated string
	Pull    bool
	Merged  bool
	// In the order of their IDs.
	Comments []Comment
	Commits  []Commit
}

// GitHub is a made-up repository behind the part of the REST API that the source reads.
type GitHub struct {
	// As in `acme/orders`.
	Repository string
	// The token a request must carry.
	Token  string
	Issues []Issue
	// Lets a test answer a request before the fake does. It returns true when it has.
	Intercept func(w http.ResponseWriter, r *http.Request) bool
	// The time the fake says it answers at (RFC 3339), when it is not the clock's.
	Now string

	mutex    sync.Mutex
	requests []string
}

// Requests returns what was asked so far, as `GET /path?query`.
func (g *GitHub) Requests() []string {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	return append([]string{}, g.requests...)
}

// Count returns how many requests were made whose path holds the text.
func (g *GitHub) Count(part string) int {
	count := 0
	for _, request := range g.Requests() {
		if strings.Contains(request, part) {
			count++
		}
	}
	return count
}

// sayNow says when the fake answers, when a test fixed that.
func sayNow(w http.ResponseWriter, now string) {
	if at, err := time.Parse(time.RFC3339, now); err == nil {
		w.Header().Set("Date", at.UTC().Format(http.TimeFormat))
	}
}

// since reports whether something changed at a time is asked for: the request names no time
// (`since`), or one at or before it.
func since(r *http.Request, updated string) bool {
	asked := r.URL.Query().Get("since")
	if asked == "" {
		return true
	}
	at, err := time.Parse(time.RFC3339, asked)
	changed, bad := time.Parse(time.RFC3339, updated)
	return err == nil && bad == nil && !changed.Before(at)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// page cuts a list as `per_page` and `page` ask, and says in the `Link` header whether more
// follows, as the real API does.
func page[T any](w http.ResponseWriter, r *http.Request, all []T) []T {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if size <= 0 || size > 100 {
		size = 30
	}
	number, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if number <= 0 {
		number = 1
	}
	start := min((number-1)*size, len(all))
	end := min(start+size, len(all))
	if end < len(all) {
		w.Header().Set("Link", `<https://elsewhere.example.invalid/next>; rel="next"`)
	}
	return all[start:end]
}

func (g *GitHub) issueJSON(issue Issue) map[string]any {
	labels := []any{}
	for _, name := range issue.Labels {
		labels = append(labels, map[string]any{"name": name})
	}
	out := map[string]any{
		"number":     issue.Number,
		"title":      issue.Title,
		"body":       issue.Body,
		"state":      issue.State,
		"labels":     labels,
		"updated_at": issue.Updated,
		// What the source must never copy: who wrote it.
		"user": map[string]any{"login": "someone-synthetic"},
	}
	if issue.Body == "" {
		out["body"] = nil
	}
	if issue.Pull {
		pull := map[string]any{"merged_at": nil}
		if issue.Merged {
			pull["merged_at"] = issue.Updated
		}
		out["pull_request"] = pull
	}
	return out
}

func (g *GitHub) commentJSON(issue Issue, comment Comment) map[string]any {
	out := map[string]any{"id": comment.ID, "body": comment.Body, "updated_at": comment.Updated, "user": map[string]any{"login": "someone-synthetic"}}
	base := "https://api.example.invalid/repos/" + g.Repository
	if comment.Review {
		out["pull_request_url"] = base + "/pulls/" + strconv.Itoa(issue.Number)
		out["path"] = "infra/main.tf"
	} else {
		out["issue_url"] = base + "/issues/" + strconv.Itoa(issue.Number)
	}
	return out
}

func commitJSON(commit Commit) map[string]any {
	return map[string]any{"sha": commit.SHA, "commit": map[string]any{"message": commit.Message, "author": map[string]any{"name": "Someone Synthetic"}}}
}

// ServeHTTP answers the requests the source makes, and nothing else.
func (g *GitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mutex.Lock()
	asked := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		asked += "?" + r.URL.RawQuery
	}
	g.requests = append(g.requests, asked)
	g.mutex.Unlock()

	sayNow(w, g.Now)
	if g.Intercept != nil && g.Intercept(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"message": "this fake only reads"})
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+g.Token {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "Bad credentials"})
		return
	}
	rest, found := strings.CutPrefix(r.URL.Path, "/repos/"+g.Repository+"/")
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	issues := append([]Issue{}, g.Issues...)
	sort.Slice(issues, func(i, j int) bool { return issues[i].Number < issues[j].Number })
	byNumber := func(text string) (Issue, bool) {
		number, err := strconv.Atoi(text)
		for _, issue := range issues {
			if err == nil && issue.Number == number {
				return issue, true
			}
		}
		return Issue{}, false
	}
	comments := func(review bool) []map[string]any {
		type owned struct {
			issue   Issue
			comment Comment
		}
		var all []owned
		for _, issue := range issues {
			for _, comment := range issue.Comments {
				if comment.Review == review && since(r, comment.Updated) {
					all = append(all, owned{issue, comment})
				}
			}
		}
		sort.Slice(all, func(i, j int) bool { return all[i].comment.ID < all[j].comment.ID })
		out := []map[string]any{}
		for _, entry := range all {
			out = append(out, g.commentJSON(entry.issue, entry.comment))
		}
		return out
	}
	oneComment := func(list []map[string]any, id string) {
		for _, comment := range list {
			if strconv.Itoa(comment["id"].(int)) == id {
				writeJSON(w, http.StatusOK, comment)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
	}

	segments := strings.Split(rest, "/")
	switch {
	case rest == "issues":
		all := []map[string]any{}
		for _, issue := range issues {
			if since(r, issue.Updated) {
				all = append(all, g.issueJSON(issue))
			}
		}
		writeJSON(w, http.StatusOK, page(w, r, all))
	case rest == "issues/comments":
		writeJSON(w, http.StatusOK, page(w, r, comments(false)))
	case rest == "pulls/comments":
		writeJSON(w, http.StatusOK, page(w, r, comments(true)))
	case len(segments) == 3 && segments[0] == "issues" && segments[1] == "comments":
		oneComment(comments(false), segments[2])
	case len(segments) == 3 && segments[0] == "pulls" && segments[1] == "comments":
		oneComment(comments(true), segments[2])
	case len(segments) == 2 && segments[0] == "issues":
		if issue, found := byNumber(segments[1]); found {
			writeJSON(w, http.StatusOK, g.issueJSON(issue))
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
	case len(segments) == 3 && segments[0] == "pulls" && segments[2] == "commits":
		issue, found := byNumber(segments[1])
		if !found || !issue.Pull {
			writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
			return
		}
		all := []map[string]any{}
		for _, commit := range issue.Commits {
			all = append(all, commitJSON(commit))
		}
		writeJSON(w, http.StatusOK, page(w, r, all))
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
	}
}
