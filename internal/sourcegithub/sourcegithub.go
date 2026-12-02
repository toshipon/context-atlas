// Package sourcegithub is a repository on GitHub as a source: its issues and pull requests, the
// comments on them, and the commits of each pull request, each as a document that can be cited.
// It reads through the REST API and has no way to write.
package sourcegithub

import (
	"context"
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

// Options configures a GitHub source.
type Options struct {
	SourceID string
	// As in `acme/orders`.
	Repository string
	// How the API is asked. It holds the address and the credential, which never come from the
	// configuration of a project.
	Client *sourcehttp.Client
	// Items asked for at a time. Zero means 100, the most the API gives.
	PageSize int
	// What a run before listed of this source, when its caller kept that; asked at the start of
	// every listing. It saves asking for the commits of a pull request that is merged: they do
	// not change. Nil when nothing was kept.
	Remembered func() []Remembered
}

// Remembered is a document a run before listed: where it is, how large, and what it hashed to.
type Remembered struct {
	Path        string
	SizeBytes   int64
	ContentHash string
}

var (
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	revisionPattern   = regexp.MustCompile(`^[0-9A-Za-z:.+-]{1,64}$`)

	// The documents of this source. A number has no leading zero, so one item has one path.
	itemPath    = regexp.MustCompile(`^(issues|pulls)/([1-9][0-9]{0,14})\.md$`)
	commentPath = regexp.MustCompile(`^(issues|pulls)/([1-9][0-9]{0,14})/comments/([1-9][0-9]{0,14})\.md$`)
	reviewPath  = regexp.MustCompile(`^pulls/([1-9][0-9]{0,14})/reviews/([1-9][0-9]{0,14})\.md$`)
	commitPath  = regexp.MustCompile(`^pulls/([1-9][0-9]{0,14})/commits/([0-9a-f]{40,64})\.md$`)
	gapPath     = regexp.MustCompile(`^(?:issues|pulls)/[1-9][0-9]{0,14}/unread-comments\.md$|^pulls/[1-9][0-9]{0,14}/unread-(?:commits|reviews)\.md$`)
	shaPattern  = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
)

type document struct {
	item core.SourceItem
	text string
}

// Adapter is read-only access to the issues and pull requests of one repository.
//
//   - An issue and a pull request are each a document: a header (key, kind, title, state,
//     labels) and the body. A comment and the message of a commit are documents of their own,
//     beneath the item they belong to. Only what was written is read, never who wrote it.
//   - Listing reads everything once. Reading a document that was listed asks nothing more;
//     reading one without a listing asks for that document alone.
//   - A listing that cannot be finished returns what it has and says why. Commits of one pull
//     request that cannot be read are listed as a gap of that pull request.
type Adapter struct {
	sourceID   string
	repository string
	client     *sourcehttp.Client
	pageSize   int

	mutex sync.Mutex
	// What the last listing read, by path.
	listed map[string]document

	// One document at a time is asked for outside a listing: checking an index reads many
	// evidence records of one document, several at once, and the API asks to be asked
	// serially. What was asked for is kept for the life of the adapter, also that it is not
	// there, so each document costs one request however often it is read.
	remembered func() []Remembered

	asking  sync.Mutex
	fetched map[string]*document
	issues  map[string]*apiIssue
	// The pull requests whose commits were asked for: every one of them is in fetched.
	commits map[string]bool
}

// New returns a GitHub source, or an error for options it cannot honour.
func New(options Options) (*Adapter, error) {
	if !core.Valid(core.IDSchema, options.SourceID) {
		return nil, errors.New("the source ID is not a valid ID")
	}
	if err := CheckRepository(options.Repository); err != nil {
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
	return &Adapter{
		remembered: options.Remembered,
		sourceID:   options.SourceID, repository: options.Repository, client: options.Client, pageSize: pageSize,
		fetched: map[string]*document{}, issues: map[string]*apiIssue{}, commits: map[string]bool{},
	}, nil
}

// CheckRepository reports why text does not name a repository, or nil.
func CheckRepository(repository string) error {
	name := repository[strings.LastIndexByte(repository, '/')+1:]
	if !repositoryPattern.MatchString(repository) || name == "." || name == ".." {
		return errors.New("the repository must be given as owner/name")
	}
	return nil
}

// AdapterID returns "github".
func (a *Adapter) AdapterID() string { return "github" }

// Capabilities reports that reading this source sends requests off this machine.
func (a *Adapter) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{Network: true}
}

// ---------------------------------------------------------------------------------------------
// What the API answers. Only the fields named here are read.
// ---------------------------------------------------------------------------------------------

type apiIssue struct {
	Number int64   `json:"number"`
	Title  string  `json:"title"`
	Body   *string `json:"body"`
	State  string  `json:"state"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	UpdatedAt   string `json:"updated_at"`
	PullRequest *struct {
		MergedAt *string `json:"merged_at"`
	} `json:"pull_request"`
}

type apiComment struct {
	ID             int64   `json:"id"`
	Body           *string `json:"body"`
	UpdatedAt      string  `json:"updated_at"`
	IssueURL       string  `json:"issue_url"`
	PullRequestURL string  `json:"pull_request_url"`
}

type apiCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
	} `json:"commit"`
}

// ---------------------------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------------------------

// bodyOf is text as a document holds it: lines end with a line feed, the last one too.
func bodyOf(text *string) string {
	if text == nil {
		return ""
	}
	body := strings.ReplaceAll(strings.ReplaceAll(*text, "\r\n", "\n"), "\r", "\n")
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body
}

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

func (a *Adapter) keyOf(number int64) string {
	return a.repository + "#" + strconv.FormatInt(number, 10)
}

// collection is the directory of an item: `pulls` for a pull request, `issues` for an issue.
func collection(issue apiIssue) string {
	if issue.PullRequest != nil {
		return "pulls"
	}
	return "issues"
}

func (a *Adapter) itemDocument(issue apiIssue) document {
	kind, state := workitem.KindIssue, issue.State
	if issue.PullRequest != nil {
		kind = workitem.KindChange
		if issue.PullRequest.MergedAt != nil {
			state = "merged"
		}
	}
	labels := make([]string, 0, len(issue.Labels))
	for _, label := range issue.Labels {
		labels = append(labels, label.Name)
	}
	text := workitem.Render(workitem.Document{
		Kind: kind, Key: a.keyOf(issue.Number), Title: issue.Title, State: state, Labels: labels, Body: bodyOf(issue.Body),
	})
	return a.document(collection(issue)+"/"+strconv.FormatInt(issue.Number, 10)+".md", workitem.ItemMediaType, revisionOf(issue.UpdatedAt), text)
}

func (a *Adapter) commentDocument(parent string, directory string, comment apiComment) document {
	path := parent + "/" + directory + "/" + strconv.FormatInt(comment.ID, 10) + ".md"
	return a.document(path, workitem.CommentMediaType, revisionOf(comment.UpdatedAt), bodyOf(comment.Body))
}

func (a *Adapter) commitDocument(number int64, commit apiCommit) document {
	path := "pulls/" + strconv.FormatInt(number, 10) + "/commits/" + commit.SHA + ".md"
	made := a.document(path, workitem.CommitMediaType, commit.SHA, bodyOf(&commit.Commit.Message))
	// A commit is named by what it holds, so its ID says what its message is.
	made.item.ContentTag = commit.SHA
	return made
}

// The parts of an item that are read apart from it, by the name of the document that says one
// could not be read.
var gapParts = map[string]string{"commits": "commits", "comments": "comments", "reviews": "review comments"}

// gapDocument says that a part of an item could not be read, and why: `comments`, `reviews`
// or `commits` of the item in a directory (`issues` or `pulls`).
func (a *Adapter) gapDocument(directory string, number int64, name, reason string) document {
	key, part := a.keyOf(number), gapParts[name]
	text := workitem.Render(workitem.Document{
		Kind: workitem.KindGap, Key: key + "/unread/" + strings.ReplaceAll(part, " ", "-"), On: key, Part: part, Reason: reason,
	})
	return a.document(directory+"/"+strconv.FormatInt(number, 10)+"/unread-"+name+".md", workitem.GapMediaType, "unread", text)
}

// ---------------------------------------------------------------------------------------------
// Asking
// ---------------------------------------------------------------------------------------------

func (a *Adapter) path(rest string) string { return "/repos/" + a.repository + "/" + rest }

var errStopped = errors.New("stopped")

// pages asks for a list page by page and calls each for every entry, until each returns false.
// Whether a page follows is read from the answer; where it is, is not: the next address is
// made here, never taken from the server.
func pages[T any](ctx context.Context, a *Adapter, rest string, query url.Values, each func(T) bool) error {
	return pagesSaying(ctx, a, rest, query, nil, each)
}

// pagesSaying is pages, and keeps in date the time the server said it answered the first page,
// as RFC 3339 in UTC: empty when it said none.
func pagesSaying[T any](ctx context.Context, a *Adapter, rest string, query url.Values, date *string, each func(T) bool) error {
	for page := 1; ; page++ {
		asked := url.Values{"per_page": {strconv.Itoa(a.pageSize)}, "page": {strconv.Itoa(page)}}
		for name, values := range query {
			asked[name] = values
		}
		var batch []T
		header, err := a.client.GetJSON(ctx, a.path(rest), asked, &batch)
		if err != nil {
			return err
		}
		if date != nil && page == 1 {
			*date = sourcehttp.DateOf(header)
		}
		for _, entry := range batch {
			if !each(entry) {
				return errStopped
			}
		}
		if len(batch) == 0 || !strings.Contains(header.Get("Link"), `rel="next"`) {
			return nil
		}
	}
}

// numberAfter reads the number an address ends with, after a marker such as `/issues/`.
func numberAfter(address, marker string) (int64, bool) {
	at := strings.LastIndex(address, marker)
	if at < 0 {
		return 0, false
	}
	digits := address[at+len(marker):]
	if len(digits) == 0 || len(digits) > 15 || digits[0] == '0' {
		return 0, false
	}
	number, err := strconv.ParseInt(digits, 10, 64)
	return number, err == nil
}

// gapReason is the reason code of a part that could not be read.
func gapReason(err error) string {
	if errors.Is(err, sourcehttp.ErrRequestLimit) {
		return "limit"
	}
	return core.ReasonOf(err)
}

var oldestFirst = url.Values{"sort": {"created"}, "direction": {"asc"}}

// atTheDoor reads the refusal of the list of items, the first thing that is asked, for what it
// is. When that list is not permitted, nothing of the repository is: the credential is refused
// for this source, which is another thing than one list of comments it may not read. GitHub
// also answers "not found" for a repository the credential may not see, so that answer is read
// the same way: a run must not take it for a repository that holds nothing.
func atTheDoor(err error) error {
	if reason := core.ReasonOf(err); reason == core.ReasonPermissionDenied || reason == core.ReasonNotFound {
		return &core.SourceError{Reason: core.ReasonCredentialRefused}
	}
	return err
}

// Discover lists the issues and pull requests, then the comments, then the commits of every
// pull request. It reads all of them as it goes.
func (a *Adapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	return a.discover(ctx, nil, yield)
}

// List lists as Discover does, with the time the listing began as its mark. Given a listing it
// made, it asks for the issues, the pull requests and the comments that changed since its mark,
// and for the commits of a pull request that changed, and lists the rest as it was (ADR 0078).
func (a *Adapter) List(ctx context.Context, since *core.Listing, yield func(core.SourceItem) bool) (core.Listing, error) {
	if since != nil && sourcehttp.IsDate(since.Mark) {
		if listing, whole, err := a.changedSince(ctx, since, yield); !whole {
			return listing, err
		}
	}
	var listing core.Listing
	err := a.discover(ctx, &listing.Mark, func(item core.SourceItem) bool {
		listing.Items = append(listing.Items, item)
		return yield(item)
	})
	return listing, err
}

// changedSince lists what changed since the mark of a listing, and the rest as it was. whole is
// true when the source must be listed whole: a list of comments could not be read, now or then.
func (a *Adapter) changedSince(ctx context.Context, since *core.Listing, yield func(core.SourceItem) bool) (core.Listing, bool, error) {
	collections := map[int64]string{}
	for _, item := range since.Items {
		if gapPath.MatchString(item.Locator.Path) && !strings.HasSuffix(item.Locator.Path, "/unread-commits.md") {
			return core.Listing{}, true, nil
		}
		if found := itemPath.FindStringSubmatch(item.Locator.Path); found != nil {
			number, _ := strconv.ParseInt(found[2], 10, 64)
			collections[number] = found[1]
		}
	}
	listed := map[string]document{}
	var fresh []core.SourceItem
	emit := func(found document) bool {
		listed[found.item.Locator.Path] = found
		fresh = append(fresh, found.item)
		return true
	}
	mark := ""
	query := url.Values{"state": {"all"}, "since": {since.Mark}}
	for name, values := range oldestFirst {
		query[name] = values
	}
	var pulls []int64
	again := map[int64]bool{}
	err := pagesSaying(ctx, a, "issues", query, &mark, func(issue apiIssue) bool {
		if issue.Number <= 0 || again[issue.Number] {
			return true
		}
		again[issue.Number] = true
		collections[issue.Number] = collection(issue)
		if issue.PullRequest != nil {
			pulls = append(pulls, issue.Number)
		}
		return emit(a.itemDocument(issue))
	})
	if err != nil {
		return core.Listing{}, false, atTheDoor(err)
	}
	for _, list := range []struct{ rest, name, marker string }{{"issues/comments", "comments", "/issues/"}, {"pulls/comments", "reviews", "/pulls/"}} {
		asked := url.Values{"since": {since.Mark}}
		for name, values := range oldestFirst {
			asked[name] = values
		}
		var found []document
		err := pages(ctx, a, list.rest, asked, func(comment apiComment) bool {
			address := comment.IssueURL
			if list.name == "reviews" {
				address = comment.PullRequestURL
			}
			number, ok := numberAfter(address, list.marker)
			directory, known := collections[number]
			if ok && known && comment.ID > 0 && (list.name == "comments" || directory == "pulls") {
				found = append(found, a.commentDocument(directory+"/"+strconv.FormatInt(number, 10), list.name, comment))
			}
			return true
		})
		if reason := core.ReasonOf(err); err != nil && (reason == core.ReasonPermissionDenied || reason == core.ReasonNotFound) && ctx.Err() == nil {
			return core.Listing{}, true, nil
		} else if err != nil {
			return core.Listing{}, false, err
		}
		for _, document := range found {
			emit(document)
		}
	}
	for _, number := range pulls {
		var commits []document
		err := pages(ctx, a, "pulls/"+strconv.FormatInt(number, 10)+"/commits", nil, func(commit apiCommit) bool {
			if shaPattern.MatchString(commit.SHA) {
				commits = append(commits, a.commitDocument(number, commit))
			}
			return true
		})
		if err != nil {
			if ctx.Err() != nil {
				return core.Listing{}, false, ctx.Err()
			}
			reason := gapReason(err)
			if reason == core.ReasonCredentialRefused || reason == core.ReasonRateLimited || reason == core.ReasonTimeout {
				return core.Listing{}, false, err
			}
			emit(a.gapDocument("pulls", number, "commits", reason))
			fresh = append(fresh, core.SourceItem{Locator: core.Locator{SourceID: a.sourceID, Path: "pulls/" + strconv.FormatInt(number, 10) + "/commits"}, Unlisted: reason})
			continue
		}
		for _, found := range commits {
			emit(found)
		}
	}
	listing := core.Listing{Mark: mark, Items: since.Merged(fresh, func(path string) bool {
		for _, number := range pulls {
			at := "pulls/" + strconv.FormatInt(number, 10)
			if path == at+"/commits" || strings.HasPrefix(path, at+"/commits/") || path == at+"/unread-commits.md" {
				return true
			}
		}
		return false
	})}
	a.mutex.Lock()
	a.listed = listed
	a.mutex.Unlock()
	for _, item := range listing.Items {
		if !yield(item) {
			break
		}
	}
	return listing, false, nil
}

func (a *Adapter) discover(ctx context.Context, mark *string, yield func(core.SourceItem) bool) error {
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
	// Stopped by whoever listens is not a failure.
	finished := func(err error) (bool, error) {
		if err == errStopped {
			return true, nil
		}
		return err != nil, err
	}

	collections := map[int64]string{}
	var numbers, pulls []int64
	// The pull requests that are merged, with the hash of their document as it is now.
	merged := map[int64]string{}
	issues := url.Values{"state": {"all"}}
	for name, values := range oldestFirst {
		issues[name] = values
	}
	err := pagesSaying(ctx, a, "issues", issues, mark, func(issue apiIssue) bool {
		if issue.Number <= 0 {
			return true
		}
		if _, twice := collections[issue.Number]; twice {
			return true
		}
		collections[issue.Number] = collection(issue)
		numbers = append(numbers, issue.Number)
		made := a.itemDocument(issue)
		if issue.PullRequest != nil {
			pulls = append(pulls, issue.Number)
			if issue.PullRequest.MergedAt != nil {
				merged[issue.Number] = core.ContentHashOf(made.text)
			}
		}
		return emit(made)
	})
	if done, err := finished(err); done {
		return atTheDoor(err)
	}

	// The comments of the whole repository, in two lists: those of conversations, and those on
	// the lines of a pull request. One that belongs to nothing listed is left out. A list is
	// read whole before anything of it is listed: half a list would be a count that is wrong.
	//
	// A list the credential may not read is a gap of every item it would have comments for, and
	// the rest is read. Any other failure ends the listing: after a server said to stop for now
	// it is asked nothing more.
	//
	// gap lists the document that says a part of an item could not be read, and says of the
	// place the documents of that part have that it could not be listed: what a run before
	// read there is not gone.
	gap := func(directory string, number int64, name, reason string) bool {
		place := core.Locator{SourceID: a.sourceID, Path: directory + "/" + strconv.FormatInt(number, 10) + "/" + name}
		return emit(a.gapDocument(directory, number, name, reason)) && yield(core.SourceItem{Locator: place, Unlisted: reason})
	}
	comments := func(rest, name string, parentOf func(apiComment) (string, bool)) (bool, error) {
		var found []document
		err := pages(ctx, a, rest, oldestFirst, func(comment apiComment) bool {
			if parent, ok := parentOf(comment); ok && comment.ID > 0 {
				found = append(found, a.commentDocument(parent, name, comment))
			}
			return true
		})
		if reason := core.ReasonOf(err); err != nil && (reason == core.ReasonPermissionDenied || reason == core.ReasonNotFound) && ctx.Err() == nil {
			for _, number := range numbers {
				if directory := collections[number]; (name == "comments" || directory == "pulls") && !gap(directory, number, name, reason) {
					return true, nil
				}
			}
			return false, nil
		} else if err != nil {
			return true, err
		}
		for _, document := range found {
			if !emit(document) {
				return true, nil
			}
		}
		return false, nil
	}
	if done, err := comments("issues/comments", "comments", func(comment apiComment) (string, bool) {
		number, ok := numberAfter(comment.IssueURL, "/issues/")
		directory, known := collections[number]
		return directory + "/" + strconv.FormatInt(number, 10), ok && known
	}); done {
		return err
	}
	if done, err := comments("pulls/comments", "reviews", func(comment apiComment) (string, bool) {
		number, ok := numberAfter(comment.PullRequestURL, "/pulls/")
		return "pulls/" + strconv.FormatInt(number, 10), ok && collections[number] == "pulls"
	}); done {
		return err
	}

	// Commits are asked for one pull request at a time. One that cannot be read is a gap of that
	// pull request. A server that says to stop for now, or does not answer, ends the listing:
	// that is the source that cannot be read to the end, not one pull request. Once a run has
	// made as many requests as it may, the rest are gaps unasked.
	// What a run before listed: the hash of each pull request's document, and the commits of
	// each pull request, by its number.
	rememberedHash, rememberedCommits := map[string]string{}, map[string][]Remembered{}
	if a.remembered != nil {
		for _, kept := range a.remembered() {
			if found := commitPath.FindStringSubmatch(kept.Path); found != nil {
				rememberedCommits[found[1]] = append(rememberedCommits[found[1]], kept)
			} else if found := itemPath.FindStringSubmatch(kept.Path); found != nil && found[1] == "pulls" {
				rememberedHash[found[2]] = kept.ContentHash
			}
		}
	}
	refused := ""
	for _, number := range pulls {
		// A pull request that is merged, and reads as it did when a run before listed its
		// commits, was merged then too: its document says so. Its commits are those of that
		// run. They are listed without their text, which is asked for if anyone reads them.
		key := strconv.FormatInt(number, 10)
		if hash, isMerged := merged[number]; isMerged && hash == rememberedHash[key] && len(rememberedCommits[key]) > 0 {
			for _, kept := range rememberedCommits[key] {
				sha := commitPath.FindStringSubmatch(kept.Path)[2]
				item := core.SourceItem{Locator: core.Locator{SourceID: a.sourceID, Path: kept.Path}, Revision: sha, MediaType: workitem.CommitMediaType, SizeBytes: kept.SizeBytes, ContentTag: sha}
				if !yield(item) {
					return nil
				}
			}
			continue
		}
		if refused != "" {
			if !gap("pulls", number, "commits", refused) {
				return nil
			}
			continue
		}
		var commits []document
		err := pages(ctx, a, "pulls/"+strconv.FormatInt(number, 10)+"/commits", nil, func(commit apiCommit) bool {
			if shaPattern.MatchString(commit.SHA) {
				commits = append(commits, a.commitDocument(number, commit))
			}
			return true
		})
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			reason := gapReason(err)
			// A credential that is not accepted any more is not a gap of one pull request, and
			// neither is a server that stopped answering.
			if reason == core.ReasonCredentialRefused || reason == core.ReasonRateLimited || reason == core.ReasonTimeout {
				return err
			}
			if reason == "limit" {
				refused = reason
			}
			if !gap("pulls", number, "commits", reason) {
				return nil
			}
			continue
		}
		for _, found := range commits {
			if !emit(found) {
				return nil
			}
		}
	}
	return nil
}

var (
	denied   = core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	notFound = core.SourceFetchResult{Reason: core.ReasonNotFound}
)

// one asks for a single resource.
func one[T any](ctx context.Context, a *Adapter, rest string) (T, error) {
	var into T
	_, err := a.client.GetJSON(ctx, a.path(rest), nil, &into)
	return into, err
}

// absent reports whether an error says that what was asked for is not there, which is an
// answer and not a failure.
func absent(err error) bool { return core.ReasonOf(err) == core.ReasonNotFound }

// issueOf asks for an issue or a pull request by its number, once. Nil when there is none.
func (a *Adapter) issueOf(ctx context.Context, number string) (*apiIssue, error) {
	if known, asked := a.issues[number]; asked {
		return known, nil
	}
	issue, err := one[apiIssue](ctx, a, "issues/"+number)
	switch {
	case absent(err) || (err == nil && strconv.FormatInt(issue.Number, 10) != number):
		a.issues[number] = nil
		return nil, nil
	case err != nil:
		return nil, err
	}
	a.issues[number] = &issue
	return &issue, nil
}

// request reads one document that no listing holds, and whatever comes with the same answer.
// Nil means there is no such document in what this source lists.
func (a *Adapter) request(ctx context.Context, path string) (*document, error) {
	if found := itemPath.FindStringSubmatch(path); found != nil {
		issue, err := a.issueOf(ctx, found[2])
		if err != nil || issue == nil || collection(*issue) != found[1] {
			return nil, err
		}
		made := a.itemDocument(*issue)
		return &made, nil
	}
	if found := commentPath.FindStringSubmatch(path); found != nil {
		comment, err := one[apiComment](ctx, a, "issues/comments/"+found[3])
		if absent(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if number, ok := numberAfter(comment.IssueURL, "/issues/"); !ok || strconv.FormatInt(number, 10) != found[2] || strconv.FormatInt(comment.ID, 10) != found[3] {
			return nil, nil
		}
		// Whether the item is an issue or a pull request decides where its comments are.
		issue, err := a.issueOf(ctx, found[2])
		if err != nil || issue == nil || collection(*issue) != found[1] {
			return nil, err
		}
		made := a.commentDocument(found[1]+"/"+found[2], "comments", comment)
		return &made, nil
	}
	if found := reviewPath.FindStringSubmatch(path); found != nil {
		comment, err := one[apiComment](ctx, a, "pulls/comments/"+found[2])
		if absent(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if number, ok := numberAfter(comment.PullRequestURL, "/pulls/"); !ok || strconv.FormatInt(number, 10) != found[1] || strconv.FormatInt(comment.ID, 10) != found[2] {
			return nil, nil
		}
		made := a.commentDocument("pulls/"+found[1], "reviews", comment)
		return &made, nil
	}
	if found := commitPath.FindStringSubmatch(path); found != nil {
		number, _ := strconv.ParseInt(found[1], 10, 64)
		// Only a commit this source would list: one of this pull request. They come in one
		// answer, so all of them are kept, and a commit that is not among them is not there.
		if a.commits[found[1]] {
			return a.fetched[path], nil
		}
		var commits []document
		err := pages(ctx, a, "pulls/"+found[1]+"/commits", nil, func(commit apiCommit) bool {
			if shaPattern.MatchString(commit.SHA) {
				commits = append(commits, a.commitDocument(number, commit))
			}
			return true
		})
		if absent(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		a.commits[found[1]] = true
		var wanted *document
		for position := range commits {
			a.fetched[commits[position].item.Locator.Path] = &commits[position]
			if commits[position].item.Locator.Path == path {
				wanted = &commits[position]
			}
		}
		return wanted, nil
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
	if !itemPath.MatchString(path) && !commentPath.MatchString(path) && !reviewPath.MatchString(path) && !commitPath.MatchString(path) && !gapPath.MatchString(path) {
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
