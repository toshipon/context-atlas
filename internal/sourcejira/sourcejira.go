// Package sourcejira is a project in Jira Cloud as a source: its issues, with the links between
// them, and the comments on them, each as a document that can be cited. It reads through the
// REST API and has no way to write.
package sourcejira

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// Options configures a Jira source.
type Options struct {
	SourceID string
	// The key of the project, as in `ORD`. Nothing else of the site is read.
	Project string
	// How the API is asked. It holds the address of the site and the credential, which never
	// come from the configuration of a project.
	Client *sourcehttp.Client
	// Issues asked for at a time. Zero means 100.
	PageSize int
}

var (
	projectPattern  = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,19}$`)
	revisionPattern = regexp.MustCompile(`^[0-9A-Za-z:.+-]{1,64}$`)
	commentID       = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
	linkedKey       = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,19}-[1-9][0-9]{0,14}$`)
)

// The fields of an issue that are asked for. Nothing about a person is among them.
const issueFields = "summary,status,issuetype,labels,description,issuelinks,comment,updated"

const commentsPerRequest = 100

type document struct {
	item core.SourceItem
	text string
}

// Adapter is read-only access to the issues of one project.
//
//   - An issue is a document: a header (key, title, state, type, labels, links) and the
//     description. A comment is a document of its own, beneath its issue. Only what was
//     written is read, never who wrote it.
//   - Listing reads everything once. Reading a document that was listed asks nothing more;
//     reading one without a listing asks for that document alone.
//   - A listing that cannot be finished returns what it has and says why. Comments of one
//     issue that cannot be read are listed as a gap of that issue.
type Adapter struct {
	sourceID string
	project  string
	client   *sourcehttp.Client
	pageSize int

	issueKey    *regexp.Regexp
	issuePath   *regexp.Regexp
	commentPath *regexp.Regexp
	gapPath     *regexp.Regexp

	mutex sync.Mutex
	// What the last listing read, by path.
	listed map[string]document

	// One document at a time is asked for outside a listing, and what was asked for is kept for
	// the life of the adapter, also that it is not there: checking an index reads many evidence
	// records of one document, and each document costs one request however often it is read.
	asking  sync.Mutex
	fetched map[string]*document
}

// New returns a Jira source, or an error for options it cannot honour.
func New(options Options) (*Adapter, error) {
	if !core.Valid(core.IDSchema, options.SourceID) {
		return nil, errors.New("the source ID is not a valid ID")
	}
	if err := CheckProject(options.Project); err != nil {
		return nil, err
	}
	if options.Client == nil {
		return nil, errors.New("there is no client")
	}
	pageSize := options.PageSize
	if pageSize == 0 {
		pageSize = 100
	}
	if pageSize < 1 || pageSize > 100 {
		return nil, errors.New("the page size is out of range")
	}
	// A number has no leading zero, so one issue has one path.
	key := regexp.QuoteMeta(options.Project) + `-[1-9][0-9]{0,14}`
	return &Adapter{
		sourceID: options.SourceID, project: options.Project, client: options.Client, pageSize: pageSize,
		issueKey:    regexp.MustCompile(`^` + key + `$`),
		issuePath:   regexp.MustCompile(`^issues/(` + key + `)\.txt$`),
		commentPath: regexp.MustCompile(`^issues/(` + key + `)/comments/([1-9][0-9]{0,18})\.txt$`),
		gapPath:     regexp.MustCompile(`^issues/` + key + `/unread-comments\.txt$`),
		fetched:     map[string]*document{},
	}, nil
}

// CheckProject reports why text is not the key of a project, or nil.
func CheckProject(project string) error {
	if !projectPattern.MatchString(project) {
		return errors.New("the project must be given by its key")
	}
	return nil
}

// AdapterID returns "jira".
func (a *Adapter) AdapterID() string { return "jira" }

// Capabilities reports that reading this source sends requests off this machine.
func (a *Adapter) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{Network: true}
}

// ---------------------------------------------------------------------------------------------
// What the API answers. Only the fields named here are read.
// ---------------------------------------------------------------------------------------------

type named struct {
	Name string `json:"name"`
}

type apiComment struct {
	ID      string          `json:"id"`
	Body    json.RawMessage `json:"body"`
	Updated string          `json:"updated"`
}

type apiComments struct {
	Comments []apiComment `json:"comments"`
	Total    int          `json:"total"`
}

type apiLink struct {
	Type struct {
		Inward  string `json:"inward"`
		Outward string `json:"outward"`
	} `json:"type"`
	InwardIssue *struct {
		Key string `json:"key"`
	} `json:"inwardIssue"`
	OutwardIssue *struct {
		Key string `json:"key"`
	} `json:"outwardIssue"`
}

type apiIssue struct {
	Key    string `json:"key"`
	Fields struct {
		Summary     string          `json:"summary"`
		Status      *named          `json:"status"`
		IssueType   *named          `json:"issuetype"`
		Labels      []string        `json:"labels"`
		Description json.RawMessage `json:"description"`
		Updated     string          `json:"updated"`
		IssueLinks  []apiLink       `json:"issuelinks"`
		Comment     *apiComments    `json:"comment"`
	} `json:"fields"`
}

type apiSearch struct {
	Issues        []apiIssue `json:"issues"`
	NextPageToken string     `json:"nextPageToken"`
	IsLast        bool       `json:"isLast"`
}

// ---------------------------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------------------------

func revisionOf(updated string) string {
	if revisionPattern.MatchString(updated) {
		return updated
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

func nameOf(value *named) string {
	if value == nil {
		return ""
	}
	return value.Name
}

func (a *Adapter) issueDocument(issue apiIssue) document {
	fields := issue.Fields
	var links []workitem.Link
	for _, link := range fields.IssueLinks {
		// A link reads from this issue to the other one: the inward way when the other is given
		// as the inward issue, as in "is blocked by".
		switch {
		case link.InwardIssue != nil && linkedKey.MatchString(link.InwardIssue.Key):
			links = append(links, workitem.Link{Relation: link.Type.Inward, Key: link.InwardIssue.Key})
		case link.OutwardIssue != nil && linkedKey.MatchString(link.OutwardIssue.Key):
			links = append(links, workitem.Link{Relation: link.Type.Outward, Key: link.OutwardIssue.Key})
		}
	}
	text := workitem.Render(workitem.Document{
		Kind: workitem.KindIssue, Key: issue.Key, Title: fields.Summary, State: nameOf(fields.Status), Type: nameOf(fields.IssueType),
		Labels: fields.Labels, Links: links, Body: textOf(fields.Description),
	})
	return a.document("issues/"+issue.Key+".txt", workitem.ItemMediaType, revisionOf(fields.Updated), text)
}

func (a *Adapter) commentDocument(key string, comment apiComment) document {
	return a.document("issues/"+key+"/comments/"+comment.ID+".txt", workitem.CommentMediaType, revisionOf(comment.Updated), textOf(comment.Body))
}

func (a *Adapter) gapDocument(key, reason string) document {
	text := workitem.Render(workitem.Document{Kind: workitem.KindGap, Key: key + "/unread/comments", On: key, Part: "comments", Reason: reason})
	return a.document("issues/"+key+"/unread-comments.txt", workitem.GapMediaType, "unread", text)
}

// ---------------------------------------------------------------------------------------------
// Asking
// ---------------------------------------------------------------------------------------------

const api = "/rest/api/3/"

// commentsOf reads every comment of an issue, a page at a time.
func (a *Adapter) commentsOf(ctx context.Context, key string) ([]apiComment, error) {
	var all []apiComment
	for {
		var page apiComments
		query := url.Values{"startAt": {strconv.Itoa(len(all))}, "maxResults": {strconv.Itoa(commentsPerRequest)}, "orderBy": {"created"}}
		if _, err := a.client.GetJSON(ctx, api+"issue/"+key+"/comment", query, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Comments...)
		if len(page.Comments) == 0 || len(all) >= page.Total {
			return all, nil
		}
	}
}

// gapReason is the reason code of a part that could not be read.
func gapReason(err error) string {
	if errors.Is(err, sourcehttp.ErrRequestLimit) {
		return "limit"
	}
	return core.ReasonOf(err)
}

// Discover lists the issues of the project in the order of their keys, each followed by its
// comments. It reads all of them as it goes.
func (a *Adapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	return a.search(ctx, "", nil, yield)
}

// List lists as Discover does, with the time the listing began as its mark. Given a listing it
// made, it searches for the issues updated since its mark (a day earlier: the search reads a
// time in the timezone of the account), lists them again with their comments, and lists the rest
// as it was (ADR 0078).
func (a *Adapter) List(ctx context.Context, since *core.Listing, yield func(core.SourceItem) bool) (core.Listing, error) {
	if since != nil && sourcehttp.IsDate(since.Mark) {
		var fresh []core.SourceItem
		var listing core.Listing
		again := map[string]bool{}
		err := a.search(ctx, ` AND updated >= "`+sourcehttp.DateBefore(since.Mark)+`"`, &listing.Mark, func(item core.SourceItem) bool {
			if found := issuePath.FindStringSubmatch(item.Locator.Path); found != nil {
				again[found[1]] = true
			}
			fresh = append(fresh, item)
			return true
		})
		if err != nil {
			return core.Listing{}, err
		}
		listing.Items = since.Merged(fresh, func(path string) bool {
			key, _, _ := strings.Cut(strings.TrimPrefix(path, "issues/"), "/")
			return strings.HasPrefix(path, "issues/") && again[strings.TrimSuffix(key, ".txt")]
		})
		for _, item := range listing.Items {
			if !yield(item) {
				break
			}
		}
		return listing, nil
	}
	var listing core.Listing
	err := a.search(ctx, "", &listing.Mark, func(item core.SourceItem) bool {
		listing.Items = append(listing.Items, item)
		return yield(item)
	})
	return listing, err
}

var issuePath = regexp.MustCompile(`^issues/([A-Z][A-Z0-9_]{1,19}-[1-9][0-9]{0,14})\.txt$`)

// search lists the issues of the project a search finds, with what the query adds to it, and
// keeps in mark the time the site said it answered first.
func (a *Adapter) search(ctx context.Context, condition string, mark *string, yield func(core.SourceItem) bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	listed := map[string]document{}
	defer func() {
		a.mutex.Lock()
		a.listed = listed
		a.mutex.Unlock()
	}()
	emit := func(found document) bool {
		listed[found.item.Locator.Path] = found
		return yield(found.item)
	}

	seen := map[string]bool{}
	// Once a run has made as many requests as it may, comments that would need a request are
	// gaps unasked.
	refused := ""
	query := url.Values{
		// The key is checked to be letters, digits and underscores, so it cannot end the quotes.
		"jql":        {`project = "` + a.project + `"` + condition + ` ORDER BY key ASC`},
		"fields":     {issueFields},
		"maxResults": {strconv.Itoa(a.pageSize)},
	}
	for {
		var page apiSearch
		header, err := a.client.GetJSON(ctx, api+"search/jql", query, &page)
		if err == nil && mark != nil && *mark == "" {
			*mark = sourcehttp.DateOf(header)
		}
		if err != nil {
			// The search is the first thing that is asked. When it is not permitted, nothing of
			// the project is: the credential is refused for this source, which is another thing
			// than the comments of one issue it may not read.
			if core.ReasonOf(err) == core.ReasonPermissionDenied {
				return &core.SourceError{Reason: core.ReasonCredentialRefused}
			}
			return err
		}
		for _, issue := range page.Issues {
			if !a.issueKey.MatchString(issue.Key) || seen[issue.Key] {
				continue
			}
			seen[issue.Key] = true
			if !emit(a.issueDocument(issue)) {
				return nil
			}

			var comments []apiComment
			gap := ""
			switch embedded := issue.Fields.Comment; {
			case embedded != nil && embedded.Total <= len(embedded.Comments):
				comments = embedded.Comments
			case refused != "":
				gap = refused
			default:
				read, err := a.commentsOf(ctx, issue.Key)
				if err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					gap = gapReason(err)
					// A credential that is not accepted any more is not a gap of one issue, and
					// neither is a server that says to stop for now or does not answer: that is
					// the source that cannot be read to the end.
					if gap == core.ReasonCredentialRefused || gap == core.ReasonRateLimited || gap == core.ReasonTimeout {
						return err
					}
					if gap == "limit" {
						refused = gap
					}
				}
				comments = read
			}
			// The document that says the comments could not be read, and, of the place they
			// have, that it could not be listed: what a run before read there is not gone.
			if gap != "" {
				place := core.Locator{SourceID: a.sourceID, Path: "issues/" + issue.Key + "/comments"}
				if !emit(a.gapDocument(issue.Key, gap)) || !yield(core.SourceItem{Locator: place, Unlisted: gap}) {
					return nil
				}
			}
			for _, comment := range comments {
				if commentID.MatchString(comment.ID) && !emit(a.commentDocument(issue.Key, comment)) {
					return nil
				}
			}
		}
		if page.IsLast || page.NextPageToken == "" {
			return nil
		}
		query.Set("nextPageToken", page.NextPageToken)
	}
}

var (
	denied   = core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	notFound = core.SourceFetchResult{Reason: core.ReasonNotFound}
)

// request reads one document that no listing holds. Nil means there is no such document in
// what this source lists.
func (a *Adapter) request(ctx context.Context, path string) (*document, error) {
	absent := func(err error) bool { return core.ReasonOf(err) == core.ReasonNotFound }
	if found := a.issuePath.FindStringSubmatch(path); found != nil {
		var issue apiIssue
		_, err := a.client.GetJSON(ctx, api+"issue/"+found[1], url.Values{"fields": {issueFields}}, &issue)
		// An issue that was moved answers under its new key; that is another document.
		if absent(err) || (err == nil && issue.Key != found[1]) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		made := a.issueDocument(issue)
		return &made, nil
	}
	if found := a.commentPath.FindStringSubmatch(path); found != nil {
		var comment apiComment
		_, err := a.client.GetJSON(ctx, api+"issue/"+found[1]+"/comment/"+found[2], nil, &comment)
		if absent(err) || (err == nil && comment.ID != found[2]) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		made := a.commentDocument(found[1], comment)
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
	if !a.issuePath.MatchString(path) && !a.commentPath.MatchString(path) && !a.gapPath.MatchString(path) {
		return denied, nil
	}
	a.mutex.Lock()
	found, listed := a.listed[path]
	a.mutex.Unlock()
	if !listed {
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
