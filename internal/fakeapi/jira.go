package fakeapi

import (
	"encoding/base64"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// JiraLink is a link of an issue to another.
type JiraLink struct {
	// The name of the sort of link, and how it reads from either end, as in "Blocks",
	// "is blocked by", "blocks".
	Name, Inward, Outward string
	// True when the other issue is given as the inward one: the link then reads the inward
	// way from this issue, as in "is blocked by".
	OtherIsInward bool
	// The key of the other issue.
	Key string
}

// JiraComment is a comment on an issue.
type JiraComment struct {
	ID      string
	Body    string
	Updated string
}

// JiraIssue is an issue. Text is given plain; the fake answers with it as a document tree, as
// the real API does.
type JiraIssue struct {
	Key         string
	Summary     string
	Status      string
	Type        string
	Labels      []string
	Description string
	Updated     string
	Links       []JiraLink
	Comments    []JiraComment
}

// Jira is a made-up site behind the part of the REST API that the source reads.
type Jira struct {
	// The account and the token a request must carry.
	Email, Token string
	Issues       []JiraIssue
	// How many issues a page of a search holds. Zero means what was asked for.
	PageSize int
	// How many comments an issue carries in a search result; the rest must be asked for.
	// Negative means none, and no count either.
	EmbeddedComments int
	// Lets a test answer a request before the fake does. It returns true when it has.
	Intercept func(w http.ResponseWriter, r *http.Request) bool
	// The time the fake says it answers at (RFC 3339), when it is not the clock's.
	Now string

	mutex    sync.Mutex
	requests []string
}

// Requests returns what was asked so far, as `GET /path?query`.
func (j *Jira) Requests() []string {
	j.mutex.Lock()
	defer j.mutex.Unlock()
	return append([]string{}, j.requests...)
}

// Count returns how many requests were made whose address holds the text.
func (j *Jira) Count(part string) int {
	count := 0
	for _, request := range j.Requests() {
		if strings.Contains(request, part) {
			count++
		}
	}
	return count
}

// Document returns plain text as a document tree: a paragraph for each run of lines, with a
// line break between the lines of one.
func Document(text string) any {
	if text == "" {
		return nil
	}
	blocks := []any{}
	for _, paragraph := range strings.Split(strings.TrimRight(text, "\n"), "\n\n") {
		inline := []any{}
		for position, line := range strings.Split(paragraph, "\n") {
			if position > 0 {
				inline = append(inline, map[string]any{"type": "hardBreak"})
			}
			inline = append(inline, map[string]any{"type": "text", "text": line})
		}
		blocks = append(blocks, map[string]any{"type": "paragraph", "content": inline})
	}
	return map[string]any{"type": "doc", "version": 1, "content": blocks}
}

func commentJSON(comment JiraComment) map[string]any {
	return map[string]any{
		"id": comment.ID, "body": Document(comment.Body), "updated": comment.Updated, "created": comment.Updated,
		// What the source must never copy: who wrote it.
		"author": map[string]any{"displayName": "Someone Synthetic", "emailAddress": "someone@example.invalid"},
	}
}

func (j *Jira) issueJSON(issue JiraIssue) map[string]any {
	links := []any{}
	for _, link := range issue.Links {
		other := map[string]any{"key": link.Key, "fields": map[string]any{"summary": "A summary the source does not read"}}
		entry := map[string]any{"type": map[string]any{"name": link.Name, "inward": link.Inward, "outward": link.Outward}}
		if link.OtherIsInward {
			entry["inwardIssue"] = other
		} else {
			entry["outwardIssue"] = other
		}
		links = append(links, entry)
	}
	fields := map[string]any{
		"summary":     issue.Summary,
		"status":      map[string]any{"name": issue.Status},
		"issuetype":   map[string]any{"name": issue.Type},
		"labels":      append([]string{}, issue.Labels...),
		"description": Document(issue.Description),
		"updated":     issue.Updated,
		"issuelinks":  links,
		"reporter":    map[string]any{"displayName": "Someone Synthetic", "emailAddress": "someone@example.invalid"},
	}
	if j.EmbeddedComments >= 0 {
		embedded := []any{}
		for _, comment := range issue.Comments[:min(j.EmbeddedComments, len(issue.Comments))] {
			embedded = append(embedded, commentJSON(comment))
		}
		fields["comment"] = map[string]any{"comments": embedded, "total": len(issue.Comments), "startAt": 0, "maxResults": j.EmbeddedComments}
	}
	return map[string]any{"key": issue.Key, "id": "1" + strings.TrimLeft(issue.Key, "ABCDEFGHIJKLMNOPQRSTUVWXYZ-_"), "fields": fields}
}

// projectOf reads the project a query names: `project = "ORD" ORDER BY key ASC`.
func projectOf(jql string) string {
	rest, found := strings.CutPrefix(jql, `project = "`)
	if !found {
		return ""
	}
	key, _, _ := strings.Cut(rest, `"`)
	return key
}

// updatedSince reads the time a query asks for issues updated since: `... AND updated >=
// "2026/01/02 15:04" ORDER BY ...`, in UTC, as the account of this fake has it.
func updatedSince(jql string) (time.Time, bool) {
	_, rest, found := strings.Cut(jql, ` AND updated >= "`)
	if !found {
		return time.Time{}, false
	}
	date, _, _ := strings.Cut(rest, `"`)
	at, err := time.Parse("2006/01/02 15:04", date)
	return at, err == nil
}

func numberOf(key string) int {
	number, _ := strconv.Atoi(key[strings.LastIndexByte(key, '-')+1:])
	return number
}

// ServeHTTP answers the requests the source makes, and nothing else.
func (j *Jira) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	j.mutex.Lock()
	asked := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		asked += "?" + r.URL.RawQuery
	}
	j.requests = append(j.requests, asked)
	j.mutex.Unlock()

	sayNow(w, j.Now)
	if j.Intercept != nil && j.Intercept(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"errorMessages": []string{"this fake only reads"}})
		return
	}
	if r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(j.Email+":"+j.Token)) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"errorMessages": []string{"Unauthorized"}})
		return
	}
	rest, found := strings.CutPrefix(r.URL.Path, "/rest/api/3/")
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{})
		return
	}
	issues := append([]JiraIssue{}, j.Issues...)
	sort.Slice(issues, func(a, b int) bool { return numberOf(issues[a].Key) < numberOf(issues[b].Key) })
	byKey := func(key string) (JiraIssue, bool) {
		for _, issue := range issues {
			if issue.Key == key {
				return issue, true
			}
		}
		return JiraIssue{}, false
	}
	missing := func() {
		writeJSON(w, http.StatusNotFound, map[string]any{"errorMessages": []string{"Issue does not exist or you do not have permission to see it."}})
	}

	segments := strings.Split(rest, "/")
	query := r.URL.Query()
	switch {
	case rest == "search/jql":
		project := projectOf(query.Get("jql"))
		after, dated := updatedSince(query.Get("jql"))
		var matching []JiraIssue
		for _, issue := range issues {
			updated, err := time.Parse("2006-01-02T15:04:05.000-0700", issue.Updated)
			if dated && (err != nil || updated.Before(after)) {
				continue
			}
			if strings.HasPrefix(issue.Key, project+"-") {
				matching = append(matching, issue)
			}
		}
		size, _ := strconv.Atoi(query.Get("maxResults"))
		if size <= 0 {
			size = 50
		}
		if j.PageSize > 0 {
			size = min(size, j.PageSize)
		}
		start, _ := strconv.Atoi(strings.TrimPrefix(query.Get("nextPageToken"), "page-at-"))
		start = min(max(start, 0), len(matching))
		end := min(start+size, len(matching))
		found := []any{}
		for _, issue := range matching[start:end] {
			found = append(found, j.issueJSON(issue))
		}
		answer := map[string]any{"issues": found, "isLast": end >= len(matching)}
		if end < len(matching) {
			answer["nextPageToken"] = "page-at-" + strconv.Itoa(end)
		}
		writeJSON(w, http.StatusOK, answer)
	case len(segments) == 2 && segments[0] == "issue":
		if issue, found := byKey(segments[1]); found {
			writeJSON(w, http.StatusOK, j.issueJSON(issue))
			return
		}
		missing()
	case len(segments) == 3 && segments[0] == "issue" && segments[2] == "comment":
		issue, found := byKey(segments[1])
		if !found {
			missing()
			return
		}
		start, _ := strconv.Atoi(query.Get("startAt"))
		size, _ := strconv.Atoi(query.Get("maxResults"))
		if size <= 0 {
			size = 100
		}
		start = min(max(start, 0), len(issue.Comments))
		end := min(start+size, len(issue.Comments))
		comments := []any{}
		for _, comment := range issue.Comments[start:end] {
			comments = append(comments, commentJSON(comment))
		}
		writeJSON(w, http.StatusOK, map[string]any{"comments": comments, "startAt": start, "maxResults": size, "total": len(issue.Comments)})
	case len(segments) == 4 && segments[0] == "issue" && segments[2] == "comment":
		issue, _ := byKey(segments[1])
		for _, comment := range issue.Comments {
			if comment.ID == segments[3] {
				writeJSON(w, http.StatusOK, commentJSON(comment))
				return
			}
		}
		missing()
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{})
	}
}
