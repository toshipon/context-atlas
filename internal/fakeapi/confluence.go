package fakeapi

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ConfluenceComment is a comment on a page: beneath it, or on a passage of it when Inline is
// set. The body is in the storage format.
type ConfluenceComment struct {
	ID      string
	Body    string
	Version int
	Inline  bool
}

// ConfluenceAttachment is a file attached to a page. The fake has no content for it: the
// source never asks for one.
type ConfluenceAttachment struct {
	ID        string
	Title     string
	MediaType string
	Size      int64
}

// ConfluencePage is a page. The body is in the storage format.
type ConfluencePage struct {
	ID    string
	Title string
	// Empty for a page at the top of its space.
	ParentID string
	// What the parent is, when it is not a page: `folder`, `whiteboard`, `database`.
	ParentType string
	Version    int
	Body       string
	// `current` when empty.
	Status string
	// The space the page is in, when it is not the one of the fake: a page that was moved away.
	SpaceID     string
	Labels      []string
	Attachments []ConfluenceAttachment
	Comments    []ConfluenceComment
}

// Confluence is a made-up site with one space, behind the part of the REST API (version 2)
// that the source reads.
type Confluence struct {
	// The account and the token a request must carry.
	Email, Token string
	// The space: its ID, its key and what it is called.
	SpaceID, SpaceKey, SpaceName string
	Pages                        []ConfluencePage
	// How many entries a page of any list holds at most. Zero means what was asked for.
	PageSize int
	// Lets a test answer a request before the fake does. It returns true when it has.
	Intercept func(w http.ResponseWriter, r *http.Request) bool
	// The time the fake says it answers at (RFC 3339), when it is not the clock's.
	Now string
	// When a page, a comment or an attachment was last changed (RFC 3339), by its ID: what a
	// search in CQL by lastmodified finds. What is not here was changed long ago.
	Modified map[string]string

	mutex    sync.Mutex
	requests []string
}

// Requests returns what was asked so far, as `GET /path?query`.
func (c *Confluence) Requests() []string {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return append([]string{}, c.requests...)
}

// Count returns how many requests were made whose address holds the text.
func (c *Confluence) Count(part string) int {
	count := 0
	for _, request := range c.Requests() {
		if strings.Contains(request, part) {
			count++
		}
	}
	return count
}

// What the source must never copy: who wrote something.
const confluencePerson = "5b10ac8d82e05b22cc7d4ef5"

func (c *Confluence) statusOf(page ConfluencePage) string {
	if page.Status == "" {
		return "current"
	}
	return page.Status
}

func (c *Confluence) spaceOf(page ConfluencePage) string {
	if page.SpaceID == "" {
		return c.SpaceID
	}
	return page.SpaceID
}

func versionJSON(number int) map[string]any {
	return map[string]any{
		"number": number, "createdAt": "2026-02-03T10:00:00.000Z", "minorEdit": false, "authorId": confluencePerson,
		"message": "A note about an edit, which the source does not read",
	}
}

func storageJSON(body string, withBody bool) map[string]any {
	if !withBody {
		return map[string]any{}
	}
	return map[string]any{"storage": map[string]any{"representation": "storage", "value": body}}
}

func (c *Confluence) pageJSON(page ConfluencePage, withBody bool) map[string]any {
	out := map[string]any{
		"id": page.ID, "status": c.statusOf(page), "title": page.Title, "spaceId": c.spaceOf(page), "position": 0,
		"authorId": confluencePerson, "ownerId": confluencePerson, "createdAt": "2026-01-05T09:00:00.000Z",
		"version": versionJSON(page.Version), "body": storageJSON(page.Body, withBody),
		"parentId": nil, "parentType": nil,
		"_links": map[string]any{"webui": "/spaces/" + c.SpaceKey + "/pages/" + page.ID},
	}
	if page.ParentID != "" {
		out["parentId"] = page.ParentID
		out["parentType"] = "page"
		if page.ParentType != "" {
			out["parentType"] = page.ParentType
		}
	}
	return out
}

func commentOfPageJSON(page ConfluencePage, comment ConfluenceComment, withBody bool) map[string]any {
	out := map[string]any{
		"id": comment.ID, "status": "current", "title": "Re: " + page.Title, "pageId": page.ID,
		"version": versionJSON(comment.Version), "body": storageJSON(comment.Body, withBody),
	}
	if comment.Inline {
		out["resolutionStatus"] = "open"
		out["properties"] = map[string]any{"inlineMarkerRef": "marker-" + comment.ID, "inlineOriginalSelection": "a passage"}
	}
	return out
}

// cut answers with a part of a list, as `limit` and `cursor` ask, and says where the next
// part is: in the answer and in the `Link` header, as the real API does. The address it names
// is one the source must not follow as it is.
func (c *Confluence) cut(w http.ResponseWriter, r *http.Request, all []any) {
	query := r.URL.Query()
	size, _ := strconv.Atoi(query.Get("limit"))
	if size <= 0 {
		size = 25
	}
	size = min(size, 250)
	if c.PageSize > 0 {
		size = min(size, c.PageSize)
	}
	start, _ := strconv.Atoi(strings.TrimPrefix(query.Get("cursor"), "at-"))
	start = min(max(start, 0), len(all))
	end := min(start+size, len(all))
	links := map[string]any{"base": "https://elsewhere.example.invalid/wiki"}
	if end < len(all) {
		next := url.Values{"cursor": {"at-" + strconv.Itoa(end)}, "limit": {strconv.Itoa(size)}}
		address := "/wiki/api/v2/elsewhere?" + next.Encode()
		links["next"] = address
		w.Header().Set("Link", "<"+address+`>; rel="next"`)
	}
	results := all[start:end]
	if results == nil {
		results = []any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "_links": links})
}

// search answers a search in CQL of what changed in the space since a time: `space = "KEY" and
// type in (page, comment, attachment) and lastmodified >= "2026/01/02 15:04"`, with the page a
// comment or an attachment lies in as its container. The time is read in UTC, as the account of
// this fake has it.
func (c *Confluence) search(w http.ResponseWriter, r *http.Request) {
	cql := r.URL.Query().Get("cql")
	_, rest, dated := strings.Cut(cql, ` and lastmodified >= "`)
	date, _, _ := strings.Cut(rest, `"`)
	after, err := time.Parse("2006/01/02 15:04", date)
	if !strings.HasPrefix(cql, `space = "`+c.SpaceKey+`" and type in (page, comment, attachment)`) || !dated || err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Could not parse cql"})
		return
	}
	changed := func(id string) bool {
		at, err := time.Parse(time.RFC3339, c.Modified[id])
		return err == nil && !at.Before(after)
	}
	results := []any{}
	for _, page := range c.Pages {
		if c.spaceOf(page) != c.SpaceID {
			continue
		}
		container := map[string]any{"id": page.ID, "type": "page", "title": page.Title}
		if changed(page.ID) {
			results = append(results, map[string]any{"id": page.ID, "type": "page", "status": "current", "title": page.Title})
		}
		for _, comment := range page.Comments {
			if changed(comment.ID) {
				results = append(results, map[string]any{"id": comment.ID, "type": "comment", "status": "current", "container": container})
			}
		}
		for _, attachment := range page.Attachments {
			if changed(attachment.ID) {
				results = append(results, map[string]any{"id": attachment.ID, "type": "attachment", "status": "current", "title": attachment.Title, "container": container})
			}
		}
	}
	c.cut(w, r, results)
}

func numeric(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// ServeHTTP answers the requests the source makes, and nothing else.
func (c *Confluence) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mutex.Lock()
	asked := r.Method + " " + r.URL.Path
	if r.URL.RawQuery != "" {
		asked += "?" + r.URL.RawQuery
	}
	c.requests = append(c.requests, asked)
	c.mutex.Unlock()

	sayNow(w, c.Now)
	if c.Intercept != nil && c.Intercept(w, r) {
		return
	}
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"errors": []any{map[string]any{"title": "this fake only reads"}}})
		return
	}
	if r.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte(c.Email+":"+c.Token)) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"errors": []any{map[string]any{"status": 401, "title": "Unauthorized"}}})
		return
	}
	if r.URL.Path == "/wiki/rest/api/content/search" {
		c.search(w, r)
		return
	}
	rest, found := strings.CutPrefix(r.URL.Path, "/wiki/api/v2/")
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{})
		return
	}
	missing := func() {
		writeJSON(w, http.StatusNotFound, map[string]any{"errors": []any{map[string]any{"status": 404, "title": "Not Found"}}})
	}
	pages := append([]ConfluencePage{}, c.Pages...)
	sort.Slice(pages, func(a, b int) bool { return numeric(pages[a].ID, pages[b].ID) })
	byID := func(id string) (ConfluencePage, bool) {
		for _, page := range pages {
			if page.ID == id {
				return page, true
			}
		}
		return ConfluencePage{}, false
	}
	query := r.URL.Query()
	withBody := query.Get("body-format") == "storage"
	segments := strings.Split(rest, "/")

	switch {
	case rest == "spaces":
		results := []any{}
		for _, key := range strings.Split(query.Get("keys"), ",") {
			if key == c.SpaceKey {
				results = append(results, map[string]any{
					"id": c.SpaceID, "key": c.SpaceKey, "name": c.SpaceName, "type": "global", "status": "current",
					"authorId": confluencePerson, "spaceOwnerId": confluencePerson, "homepageId": "1",
				})
			}
		}
		c.cut(w, r, results)
	case len(segments) == 3 && segments[0] == "spaces" && segments[2] == "pages":
		if segments[1] != c.SpaceID {
			missing()
			return
		}
		wanted := query.Get("status")
		results := []any{}
		for _, page := range pages {
			if c.spaceOf(page) == c.SpaceID && (wanted == "" || strings.Contains(","+wanted+",", ","+c.statusOf(page)+",")) {
				results = append(results, c.pageJSON(page, withBody))
			}
		}
		c.cut(w, r, results)
	case len(segments) == 2 && segments[0] == "pages":
		page, found := byID(segments[1])
		if !found {
			missing()
			return
		}
		out := c.pageJSON(page, withBody)
		out["_links"].(map[string]any)["base"] = "https://elsewhere.example.invalid/wiki"
		writeJSON(w, http.StatusOK, out)
	case len(segments) == 3 && segments[0] == "pages":
		page, found := byID(segments[1])
		if !found {
			missing()
			return
		}
		results := []any{}
		switch segments[2] {
		case "labels":
			labels := append([]string{}, page.Labels...)
			sort.Strings(labels)
			for position, name := range labels {
				prefix, plain, personal := strings.Cut(name, ":")
				if !personal {
					prefix, plain = "global", name
				}
				results = append(results, map[string]any{"id": strconv.Itoa(9000 + position), "name": plain, "prefix": prefix})
			}
		case "attachments":
			for _, attachment := range page.Attachments {
				results = append(results, map[string]any{
					"id": attachment.ID, "status": "current", "title": attachment.Title, "pageId": page.ID, "mediaType": attachment.MediaType,
					"fileSize": attachment.Size, "comment": "A note the source does not read", "version": versionJSON(1),
					"downloadLink": "/download/attachments/" + page.ID + "/" + url.PathEscape(attachment.Title),
				})
			}
		case "footer-comments", "inline-comments":
			for _, comment := range page.Comments {
				if comment.Inline == (segments[2] == "inline-comments") {
					results = append(results, commentOfPageJSON(page, comment, withBody))
				}
			}
		default:
			missing()
			return
		}
		c.cut(w, r, results)
	case len(segments) == 2 && (segments[0] == "footer-comments" || segments[0] == "inline-comments"):
		for _, page := range pages {
			for _, comment := range page.Comments {
				if comment.ID == segments[1] && comment.Inline == (segments[0] == "inline-comments") {
					writeJSON(w, http.StatusOK, commentOfPageJSON(page, comment, withBody))
					return
				}
			}
		}
		missing()
	default:
		missing()
	}
}
