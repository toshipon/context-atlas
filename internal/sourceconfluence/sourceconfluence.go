// Package sourceconfluence is a space of Confluence Cloud as a source: the space, its pages in
// their tree, and the comments on them, each as a document that can be cited. It reads through
// the REST API (version 2) and has no way to write.
package sourceconfluence

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// Options configures a Confluence source.
type Options struct {
	SourceID string
	// The key of the space, as in `ENG`. Nothing else of the site is read.
	Space string
	// How the API is asked. It holds the address of the site and the credential, which never
	// come from the configuration of a project.
	Client *sourcehttp.Client
	// The host of the site, as in `example.atlassian.net`. A link to an address on it that has
	// the shape of a page's is read as a link to that page. Empty means any host.
	Host string
	// Pages asked for at a time, with their bodies. Zero means 50; the API gives at most 250.
	PageSize int
}

var (
	// The key of a space that is not a person's own: those start with `~` and name an account.
	spacePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,254}$`)
	hostPattern  = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}(?::[0-9]{1,5})?$`)
	idPattern    = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

	// The documents of this source. An ID has no leading zero, so one page has one path.
	pagePath    = regexp.MustCompile(`^pages/([1-9][0-9]{0,18})\.md$`)
	commentPath = regexp.MustCompile(`^pages/([1-9][0-9]{0,18})/(comments|inline-comments)/([1-9][0-9]{0,18})\.md$`)
	gapPath     = regexp.MustCompile(`^pages/[1-9][0-9]{0,18}/unread-(?:content|parent|labels|attachments|more-attachments|comments|inline-comments|replies)\.md$`)
)

const (
	spacePathName = "space.md"
	// Entries of any other list that are asked for at a time: the most the API gives.
	perRequest = 250
)

type document struct {
	item core.SourceItem
	text string
}

// Adapter is read-only access to the pages of one space.
//
//   - A page is a document: a header (key, what it lies in, title, labels, attachments) and
//     the body as a reader sees it, with the title as its first heading. A comment is a
//     document of its own, beneath its page. Only what was written is read, never who wrote it,
//     and of an attachment only that it is there.
//   - Listing reads everything once. Reading a document that was listed asks nothing more;
//     reading one without a listing asks for that document alone.
//   - A listing that cannot be finished says why. A part of one page that cannot be read (its
//     labels, its attachments, its comments) is listed as a gap of that page.
type Adapter struct {
	sourceID  string
	space     string
	client    *sourcehttp.Client
	converter converter
	pageSize  int

	mutex sync.Mutex
	// What the last listing read, by path.
	listed map[string]document

	// One document at a time is asked for outside a listing, and what was asked for is kept for
	// the life of the adapter, also that it is not there.
	asking  sync.Mutex
	fetched map[string]*document
	// The space, once it was asked for outside a listing.
	known *apiSpace
}

// New returns a Confluence source, or an error for options it cannot honour.
func New(options Options) (*Adapter, error) {
	if !core.Valid(core.IDSchema, options.SourceID) {
		return nil, errors.New("the source ID is not a valid ID")
	}
	if err := CheckSpace(options.Space); err != nil {
		return nil, err
	}
	if options.Client == nil {
		return nil, errors.New("there is no client")
	}
	if options.Host != "" && !hostPattern.MatchString(options.Host) {
		return nil, errors.New("the host is not the name of one")
	}
	pageSize := options.PageSize
	if pageSize == 0 {
		pageSize = 50
	}
	if pageSize < 1 || pageSize > perRequest {
		return nil, errors.New("the page size is out of range")
	}
	return &Adapter{
		sourceID: options.SourceID, space: options.Space, client: options.Client, pageSize: pageSize,
		converter: converter{space: options.Space, host: options.Host},
		fetched:   map[string]*document{},
	}, nil
}

// CheckSpace reports why text is not the key of a space this source reads, or nil.
func CheckSpace(space string) error {
	if !spacePattern.MatchString(space) {
		return errors.New("the space must be given by its key")
	}
	return nil
}

// AdapterID returns "confluence".
func (a *Adapter) AdapterID() string { return "confluence" }

// Capabilities reports that reading this source sends requests off this machine.
func (a *Adapter) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{Network: true}
}

// ---------------------------------------------------------------------------------------------
// What the API answers. Only the fields named here are read: nothing about a person is among
// them, and of an attachment only what describes it.
// ---------------------------------------------------------------------------------------------

type apiSpace struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

type apiVersion struct {
	Number int64 `json:"number"`
}

type apiBody struct {
	Storage *struct {
		Value string `json:"value"`
	} `json:"storage"`
}

func (b apiBody) value() string {
	if b.Storage == nil {
		return ""
	}
	return b.Storage.Value
}

type apiPage struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	Title      string     `json:"title"`
	SpaceID    string     `json:"spaceId"`
	ParentID   *string    `json:"parentId"`
	ParentType *string    `json:"parentType"`
	Version    apiVersion `json:"version"`
	Body       apiBody    `json:"body"`
}

func (p apiPage) parent() (id string, isPage bool) {
	if p.ParentID == nil || *p.ParentID == "" {
		return "", false
	}
	return *p.ParentID, p.ParentType == nil || *p.ParentType == "page"
}

type apiComment struct {
	ID      string     `json:"id"`
	Status  string     `json:"status"`
	PageID  string     `json:"pageId"`
	Version apiVersion `json:"version"`
	Body    apiBody    `json:"body"`
}

type apiLabel struct {
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
}

type apiAttachment struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	MediaType string `json:"mediaType"`
	FileSize  int64  `json:"fileSize"`
}

type apiList[T any] struct {
	Results []T `json:"results"`
	Links   struct {
		Next string `json:"next"`
	} `json:"_links"`
}

// ---------------------------------------------------------------------------------------------
// Asking
// ---------------------------------------------------------------------------------------------

const api = "/wiki/api/v2/"

var (
	errStopped = errors.New("stopped")
	errFailed  = errors.New("the answer cannot be used")
)

// pages asks for a list part by part and calls each for every entry, until each returns false.
// Whether a part follows is read from the answer, and so is the mark it starts at; where it
// is, is not: the next address is made here, never taken from the server.
func pages[T any](ctx context.Context, a *Adapter, path string, query url.Values, size int, each func(T) bool) error {
	return pagesAt(ctx, a, api+path, query, size, nil, each)
}

// pagesAt is pages for a path of the site, and keeps in date the time the site said it answered
// the first part.
func pagesAt[T any](ctx context.Context, a *Adapter, path string, query url.Values, size int, date *string, each func(T) bool) error {
	asked := url.Values{"limit": {strconv.Itoa(size)}}
	for name, values := range query {
		asked[name] = values
	}
	for first := true; ; first = false {
		var part apiList[T]
		header, err := a.client.GetJSON(ctx, path, asked, &part)
		if err != nil {
			return err
		}
		if first && date != nil {
			*date = sourcehttp.DateOf(header)
		}
		for _, entry := range part.Results {
			if !each(entry) {
				return errStopped
			}
		}
		if part.Links.Next == "" {
			return nil
		}
		next, err := url.Parse(part.Links.Next)
		if err != nil {
			return errFailed
		}
		cursor := next.Query().Get("cursor")
		// A list that goes on from where it is would never end.
		if cursor == "" || cursor == asked.Get("cursor") {
			return errFailed
		}
		asked.Set("cursor", cursor)
	}
}

func all[T any](ctx context.Context, a *Adapter, path string, query url.Values) ([]T, error) {
	var out []T
	err := pages(ctx, a, path, query, perRequest, func(entry T) bool {
		out = append(out, entry)
		return true
	})
	return out, err
}

// atTheDoor reads the refusal of what is asked first for what it is. When the space or the
// list of its pages is not permitted, nothing of the space is: the credential is refused for
// this source, which is another thing than the comments of one page it may not read.
func atTheDoor(err error) error {
	if core.ReasonOf(err) == core.ReasonPermissionDenied {
		return &core.SourceError{Reason: core.ReasonCredentialRefused}
	}
	return err
}

// theSpace asks for the space. The site answers with no space for one the account may not
// see, as it does for one that is not there; that is read as a refused credential, so that a
// run does not take it for a space that holds nothing.
func (a *Adapter) theSpace(ctx context.Context) (apiSpace, error) {
	return a.theSpaceSaying(ctx, nil)
}

// theSpaceSaying is theSpace, and keeps in date when the site said it answered.
func (a *Adapter) theSpaceSaying(ctx context.Context, date *string) (apiSpace, error) {
	var found []apiSpace
	err := pagesAt(ctx, a, api+"spaces", url.Values{"keys": {a.space}}, perRequest, date, func(space apiSpace) bool {
		if space.Key == a.space && idPattern.MatchString(space.ID) {
			found = append(found, space)
		}
		return true
	})
	if err != nil {
		return apiSpace{}, atTheDoor(err)
	}
	if len(found) != 1 {
		return apiSpace{}, &core.SourceError{Reason: core.ReasonCredentialRefused}
	}
	return found[0], nil
}

func (a *Adapter) labelsOf(ctx context.Context, id string) ([]string, error) {
	found, err := all[apiLabel](ctx, a, "pages/"+id+"/labels", nil)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var names []string
	for _, label := range found {
		// A label with another prefix is one a person keeps for themselves.
		if (label.Prefix == "" || label.Prefix == "global") && label.Name != "" && !seen[label.Name] {
			seen[label.Name] = true
			names = append(names, label.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func (a *Adapter) attachmentsOf(ctx context.Context, id string) ([]apiAttachment, error) {
	found, err := all[apiAttachment](ctx, a, "pages/"+id+"/attachments", url.Values{"status": {"current"}})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Title != found[j].Title {
			return found[i].Title < found[j].Title
		}
		return found[i].ID < found[j].ID
	})
	return found, nil
}

func (a *Adapter) commentsOf(ctx context.Context, id, kind string) ([]apiComment, error) {
	found, err := all[apiComment](ctx, a, "pages/"+id+"/"+kind, url.Values{"body-format": {"storage"}})
	if err != nil {
		return nil, err
	}
	var out []apiComment
	for _, comment := range found {
		if idPattern.MatchString(comment.ID) && (comment.Status == "" || comment.Status == "current") {
			out = append(out, comment)
		}
	}
	sort.Slice(out, func(i, j int) bool { return numerically(out[i].ID, out[j].ID) })
	return out, nil
}

// numerically orders IDs, which are numbers without a leading zero.
func numerically(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// ---------------------------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------------------------

func revisionOf(version apiVersion) string {
	if version.Number > 0 {
		return "v" + strconv.FormatInt(version.Number, 10)
	}
	return "unversioned"
}

// document is a document whose text is in hand, tagged by it: a listing that finds it the same
// need not be read (ADR 0078).
func (a *Adapter) document(path, mediaType, revision, text string) document {
	return document{
		item: core.SourceItem{Locator: core.Locator{SourceID: a.sourceID, Path: path}, Revision: revision, MediaType: mediaType, SizeBytes: int64(len(text)), ContentTag: core.ContentHashOf(text)},
		text: text,
	}
}

func (a *Adapter) keyOf(id string) string { return a.space + "/" + id }

func (a *Adapter) spaceDocument(space apiSpace) document {
	text := workitem.Render(workitem.Document{Kind: workitem.KindCollection, Key: a.space, Title: space.Name, Type: "space"})
	return a.document(spacePathName, workitem.CollectionMediaType, "current", text)
}

// place is what a page lies in: a page of the space, or the space itself.
type place struct{ key, title string }

// pageDocument writes a page. The second result says what is missing of its body when it was
// not read whole.
func (a *Adapter) pageDocument(page apiPage, in place, labels []string, attachments []apiAttachment) (document, string) {
	body, missing := textOf(page.Body.value(), a.converter)
	title := oneLine(page.Title)
	if title != "" {
		// The title of a page is not part of its body. A reader sees it above the body.
		heading := "# " + title + "\n"
		if body != "" {
			heading += "\n"
		}
		body = heading + body
	}
	described := make([]string, 0, min(len(attachments), workitem.MaxAttachments))
	for _, attachment := range attachments[:min(len(attachments), workitem.MaxAttachments)] {
		described = append(described, attachment.Title+" ("+attachment.MediaType+", "+strconv.FormatInt(attachment.FileSize, 10)+" bytes)")
	}
	text := workitem.Render(workitem.Document{
		Kind: workitem.KindDocument, Key: a.keyOf(page.ID), In: in.key, Container: in.title, Title: page.Title,
		Labels: labels, Attachments: described, Body: body,
	})
	return a.document("pages/"+page.ID+".md", workitem.DocumentMediaType, revisionOf(page.Version), text), missing
}

func (a *Adapter) commentDocument(pageID, directory string, comment apiComment) document {
	body, _ := textOf(comment.Body.value(), a.converter)
	return a.document("pages/"+pageID+"/"+directory+"/"+comment.ID+".md", workitem.CommentMediaType, revisionOf(comment.Version), body)
}

// The parts of a page that are read apart from it, by the name of the document that says one
// could not be read.
var gapParts = map[string]string{
	"content": "rest of the content", "parent": "parent", "labels": "labels", "attachments": "attachments",
	"more-attachments": "attachments after the first " + strconv.Itoa(workitem.MaxAttachments),
	"comments":         "comments", "inline-comments": "comments on passages", "replies": "replies to comments",
}

// The order in which the gaps of a page are listed.
var gapOrder = []string{"content", "parent", "labels", "attachments", "more-attachments", "comments", "inline-comments", "replies"}

func (a *Adapter) gapDocument(pageID, name, reason string) document {
	key, part := a.keyOf(pageID), gapParts[name]
	text := workitem.Render(workitem.Document{
		Kind: workitem.KindGap, Key: key + "/unread/" + strings.ReplaceAll(part, " ", "-"), On: key, Part: part, Reason: reason,
	})
	return a.document("pages/"+pageID+"/unread-"+name+".md", workitem.GapMediaType, "unread", text)
}

// gapReason is the reason code of a part that could not be read.
func gapReason(err error) string {
	if errors.Is(err, sourcehttp.ErrRequestLimit) {
		return "limit"
	}
	return core.ReasonOf(err)
}

func current(page apiPage) bool { return page.Status == "" || page.Status == "current" }

// Discover lists the space, then its pages in the order of their IDs, each followed by what
// could not be read of it and by its comments. It reads all of them as it goes.
func (a *Adapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	_, err := a.list(ctx, nil, false, yield)
	return err
}

// List lists as Discover does, with the time the listing began as its mark. Given a listing it
// made, it lists the pages of the space again (a request for many pages, with their bodies) and
// asks for the labels, the attachments and the comments of a page only when the page is new,
// its version or its parent's changed, or a search in CQL finds it, a comment or an attachment
// of it changed since the mark. The rest is listed as it was (ADR 0078).
func (a *Adapter) List(ctx context.Context, since *core.Listing, yield func(core.SourceItem) bool) (core.Listing, error) {
	return a.list(ctx, since, true, yield)
}

// contentPath reads the ID of the page a document of the space belongs to.
var contentPath = regexp.MustCompile(`^pages/([1-9][0-9]{0,18})(?:\.md$|/)`)

// changedSince searches for the pages whose comments, attachments or text changed since a mark,
// a day earlier: CQL reads a time in the timezone of the account.
func (a *Adapter) changedSince(ctx context.Context, mark string) (map[string]bool, error) {
	type found struct {
		ID        string `json:"id"`
		Type      string `json:"type"`
		Container *struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"container"`
	}
	// The key is checked to be letters, digits and underscores, so it cannot end the quotes.
	cql := `space = "` + a.space + `" and type in (page, comment, attachment) and lastmodified >= "` + sourcehttp.DateBefore(mark) + `"`
	changed := map[string]bool{}
	err := pagesAt(ctx, a, "/wiki/rest/api/content/search", url.Values{"cql": {cql}, "expand": {"container"}}, perRequest, nil, func(result found) bool {
		switch {
		case result.Type == "page" && idPattern.MatchString(result.ID):
			changed[result.ID] = true
		case result.Container != nil && result.Container.Type == "page" && idPattern.MatchString(result.Container.ID):
			changed[result.Container.ID] = true
		}
		return true
	})
	return changed, err
}

func (a *Adapter) list(ctx context.Context, since *core.Listing, marked bool, yield func(core.SourceItem) bool) (core.Listing, error) {
	if err := ctx.Err(); err != nil {
		return core.Listing{}, err
	}
	listed := map[string]document{}
	defer func() {
		a.mutex.Lock()
		a.listed = listed
		a.mutex.Unlock()
	}()
	var listing core.Listing
	delta := marked && since != nil && sourcehttp.IsDate(since.Mark)
	out := func(item core.SourceItem) bool {
		listing.Items = append(listing.Items, item)
		if delta {
			return true
		}
		return yield(item)
	}
	emit := func(found document) bool {
		listed[found.item.Locator.Path] = found
		return out(found.item)
	}

	var date *string
	if marked {
		date = &listing.Mark
	}
	space, err := a.theSpaceSaying(ctx, date)
	if err != nil {
		return core.Listing{}, err
	}
	if !emit(a.spaceDocument(space)) {
		return listing, nil
	}

	// Every page is read before any is listed: what a page lies in is another page.
	var found []apiPage
	byID := map[string]*apiPage{}
	query := url.Values{"body-format": {"storage"}, "status": {"current"}, "sort": {"id"}}
	err = pages(ctx, a, "spaces/"+space.ID+"/pages", query, a.pageSize, func(page apiPage) bool {
		if idPattern.MatchString(page.ID) && current(page) && page.SpaceID == space.ID && byID[page.ID] == nil {
			found = append(found, page)
			byID[page.ID] = &found[len(found)-1]
		}
		return true
	})
	if err != nil {
		return core.Listing{}, atTheDoor(err)
	}
	// Appending moved the pages; the map is made again over where they are now.
	sort.Slice(found, func(i, j int) bool { return numerically(found[i].ID, found[j].ID) })
	for position := range found {
		byID[found[position].ID] = &found[position]
	}

	// The pages whose parts are asked for again: every page, unless the listing goes on from a
	// mark.
	var again map[string]bool
	if delta {
		again, err = a.changedSince(ctx, since.Mark)
		if err != nil {
			if reason := core.ReasonOf(err); reason == core.ReasonCredentialRefused || reason == core.ReasonRateLimited || reason == core.ReasonTimeout || ctx.Err() != nil {
				return core.Listing{}, err
			}
			// A site that cannot search: every page is asked for.
			delta, again = false, nil
		}
	}
	if delta {
		revisions := map[string]string{}
		for _, item := range since.Items {
			if found := pagePath.FindStringSubmatch(item.Locator.Path); found != nil {
				revisions[found[1]] = item.Revision
			}
		}
		renamed := map[string]bool{}
		for _, page := range found {
			if known, listed := revisions[page.ID]; !listed || known != revisionOf(page.Version) {
				again[page.ID], renamed[page.ID] = true, true
			}
		}
		// What a page lies in is written into it: the pages beneath a page whose version changed
		// (its title may have) are written again.
		for _, page := range found {
			if parentID, isPage := page.parent(); isPage && renamed[parentID] {
				again[page.ID] = true
			}
		}
	}

	// Once the requests this run may make are used up, parts that would need one are gaps
	// unasked.
	refused := ""
	// ask makes the requests for one part. It returns the reason of a gap, or an error that
	// ends the listing.
	ask := func(request func() error) (string, error) {
		if refused != "" {
			return refused, nil
		}
		err := request()
		if err == nil {
			return "", nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		switch reason := gapReason(err); reason {
		case core.ReasonCredentialRefused, core.ReasonRateLimited, core.ReasonTimeout:
			// Not a gap of one page: a credential that is not accepted any more, or a site that
			// cannot be read to the end now (ADR 0016).
			return "", err
		case "limit":
			refused = reason
			return reason, nil
		default:
			return reason, nil
		}
	}

	for _, page := range found {
		if again != nil && !again[page.ID] {
			continue
		}
		gaps := map[string]string{}
		in := place{key: a.space, title: space.Name}
		if parentID, isPage := page.parent(); parentID != "" {
			switch parent := byID[parentID]; {
			case isPage && parent != nil:
				in = place{key: a.keyOf(parent.ID), title: parent.Title}
			case isPage:
				// A page that is not listed: one the account may not see, or one that is not
				// current.
				gaps["parent"] = core.ReasonNotFound
			default:
				// Something that is not a page, such as a folder, which this source does not read.
				gaps["parent"] = workitem.ReasonUnsupported
			}
		}

		var labels []string
		var attachments []apiAttachment
		var comments, inline []apiComment
		for _, part := range []struct {
			name    string
			request func() error
		}{
			{"labels", func() (err error) { labels, err = a.labelsOf(ctx, page.ID); return }},
			{"attachments", func() (err error) { attachments, err = a.attachmentsOf(ctx, page.ID); return }},
			{"comments", func() (err error) { comments, err = a.commentsOf(ctx, page.ID, "footer-comments"); return }},
			{"inline-comments", func() (err error) { inline, err = a.commentsOf(ctx, page.ID, "inline-comments"); return }},
		} {
			reason, err := ask(part.request)
			if err != nil {
				return core.Listing{}, err
			}
			if reason != "" {
				gaps[part.name] = reason
			}
		}
		if _, missing := gaps["labels"]; missing {
			labels = nil
		}
		if _, missing := gaps["attachments"]; missing {
			attachments = nil
		}
		if len(attachments) > workitem.MaxAttachments {
			gaps["more-attachments"] = "limit"
		}
		if _, missing := gaps["comments"]; missing {
			comments = nil
		}
		if _, missing := gaps["inline-comments"]; missing {
			inline = nil
		}
		if len(comments)+len(inline) > 0 {
			// The API lists the comments that start a conversation. What was answered to them
			// is not read.
			gaps["replies"] = workitem.ReasonUnsupported
		}

		made, missing := a.pageDocument(page, in, labels, attachments)
		if missing != "" {
			gaps["content"] = missing
		}
		if !emit(made) {
			return listing, nil
		}
		for _, name := range gapOrder {
			reason, present := gaps[name]
			if !present {
				continue
			}
			if !emit(a.gapDocument(page.ID, name, reason)) {
				return listing, nil
			}
			// Comments are documents of their own. The place they are listed in says that it
			// could not be listed, so that what was read of them before is not taken for gone.
			if name == "comments" || name == "inline-comments" {
				place := core.Locator{SourceID: a.sourceID, Path: "pages/" + page.ID + "/" + name}
				if !out(core.SourceItem{Locator: place, Unlisted: reason}) {
					return listing, nil
				}
			}
		}
		for _, comment := range comments {
			if !emit(a.commentDocument(page.ID, "comments", comment)) {
				return listing, nil
			}
		}
		for _, comment := range inline {
			if !emit(a.commentDocument(page.ID, "inline-comments", comment)) {
				return listing, nil
			}
		}
	}
	if delta {
		fresh := listing.Items
		listing.Items = since.Merged(fresh, func(path string) bool {
			found := contentPath.FindStringSubmatch(path)
			return found != nil && (again[found[1]] || byID[found[1]] == nil)
		})
		for _, item := range listing.Items {
			if !yield(item) {
				break
			}
		}
	}
	return listing, nil
}

var (
	denied   = core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	notFound = core.SourceFetchResult{Reason: core.ReasonNotFound}
)

// spaceOutsideAListing asks for the space once in the life of the adapter.
func (a *Adapter) spaceOutsideAListing(ctx context.Context) (apiSpace, error) {
	if a.known == nil {
		space, err := a.theSpace(ctx)
		if err != nil {
			return apiSpace{}, err
		}
		a.known = &space
	}
	return *a.known, nil
}

// request reads one document that no listing holds. Nil means there is no such document in
// what this source lists.
func (a *Adapter) request(ctx context.Context, path string) (*document, error) {
	absent := func(err error) bool { return core.ReasonOf(err) == core.ReasonNotFound }
	space, err := a.spaceOutsideAListing(ctx)
	if err != nil {
		return nil, err
	}
	// pageOf asks for a page of the space that is current. Nil means there is none.
	pageOf := func(id string, withBody bool) (*apiPage, error) {
		var page apiPage
		query := url.Values{}
		if withBody {
			query.Set("body-format", "storage")
		}
		_, err := a.client.GetJSON(ctx, api+"pages/"+id, query, &page)
		if absent(err) || (err == nil && (page.ID != id || page.SpaceID != space.ID || !current(page))) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &page, nil
	}

	if path == spacePathName {
		made := a.spaceDocument(space)
		return &made, nil
	}
	if found := pagePath.FindStringSubmatch(path); found != nil {
		page, err := pageOf(found[1], true)
		if page == nil || err != nil {
			return nil, err
		}
		in := place{key: a.space, title: space.Name}
		if parentID, isPage := page.parent(); isPage && idPattern.MatchString(parentID) {
			parent, err := pageOf(parentID, false)
			if err != nil {
				return nil, err
			}
			if parent != nil {
				in = place{key: a.keyOf(parent.ID), title: parent.Title}
			}
		}
		labels, err := a.labelsOf(ctx, page.ID)
		if err != nil {
			return nil, err
		}
		attachments, err := a.attachmentsOf(ctx, page.ID)
		if err != nil {
			return nil, err
		}
		made, _ := a.pageDocument(*page, in, labels, attachments)
		return &made, nil
	}
	if found := commentPath.FindStringSubmatch(path); found != nil {
		kind := "footer-comments"
		if found[2] == "inline-comments" {
			kind = "inline-comments"
		}
		var comment apiComment
		_, err := a.client.GetJSON(ctx, api+kind+"/"+found[3], url.Values{"body-format": {"storage"}}, &comment)
		if absent(err) || (err == nil && (comment.ID != found[3] || comment.PageID != found[1] || (comment.Status != "" && comment.Status != "current"))) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		// A comment of a page that is not of this space is not one of its documents.
		if page, err := pageOf(found[1], false); page == nil || err != nil {
			return nil, err
		}
		made := a.commentDocument(found[1], found[2], comment)
		return &made, nil
	}
	return nil, nil
}

// Fetch returns the text of a document, or the lines of it a locator names.
func (a *Adapter) Fetch(ctx context.Context, locator core.Locator, _ int) (core.SourceFetchResult, error) {
	// A locator can come from an index file, so it is checked again here.
	if !core.Valid(core.LocatorSchema, locator.JSON()) || locator.SourceID != a.sourceID {
		return denied, nil
	}
	path := locator.Path
	if path != spacePathName && !pagePath.MatchString(path) && !commentPath.MatchString(path) && !gapPath.MatchString(path) {
		return denied, nil
	}
	a.mutex.Lock()
	found, listed := a.listed[path]
	a.mutex.Unlock()
	if !listed {
		// That a part could not be read is only ever said by a listing.
		if gapPath.MatchString(path) {
			return notFound, nil
		}
		a.asking.Lock()
		requested, asked := a.fetched[path]
		if !asked {
			var err error
			if requested, err = a.request(ctx, path); err != nil {
				a.asking.Unlock()
				// What failed is asked for again the next time; what is not there is not.
				if reason := core.ReasonOf(err); reason != "adapter_error" {
					return core.SourceFetchResult{Reason: reason}, nil
				}
				return core.SourceFetchResult{}, err
			}
			a.fetched[path] = requested
		}
		a.asking.Unlock()
		if requested == nil {
			return notFound, nil
		}
		found = *requested
	}
	return core.SourceFetchResult{OK: true, Text: core.SelectLines(found.text, locator.Lines), Revision: found.item.Revision}, nil
}

var _ core.SourceAdapter = (*Adapter)(nil)
