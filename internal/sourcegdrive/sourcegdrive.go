// Package sourcegdrive is a folder of Google Drive as a source: the folder, the folders in it,
// and the files in them, each as a document that can be cited. A folder can be the top of a
// shared drive. It reads through the REST API (version 3) and has no way to write.
package sourcegdrive

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/sourcehttp"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// Options configures a Drive source.
type Options struct {
	SourceID string
	// The ID of the folder that is read, with the folders in it. The ID of a shared drive is
	// the ID of the folder at its top. Nothing outside the folder is read.
	Folder string
	// How the API is asked. It holds the address and the credential, which never come from the
	// configuration of a project.
	Client *sourcehttp.Client
	// Files asked for at a time. Zero means 1000, the most the API gives.
	PageSize int
	// What a run before listed of this source, when its caller kept that; asked at the start of
	// every listing. A file that is tagged as it was then is not asked for again. Nil when
	// nothing was kept.
	Remembered func() []Remembered
	// Whether a document says when it was last changed (`Modified:` in its header): the source
	// holds minutes of meetings, whose date is when they were changed when they state none
	// (ADR 0078).
	Dated bool
}

// Remembered is a document a run before listed: where it is, how large, what it was tagged
// with and what it hashed to.
type Remembered struct {
	Path        string
	SizeBytes   int64
	ContentTag  string
	ContentHash string
}

const (
	// How many folders deep beneath the folder files are read. What is in a folder at this
	// depth is not listed, and the folder says so.
	maxDepth = 20
	// Of the text that is kept of one file. The rest is left out, at the end of a line, and the
	// file says so.
	maxContentBytes = 512 * 1024
	// Of what is asked for of one file. An export of a document carries its pictures as text,
	// which is left out again; this bounds what is downloaded to find the text among them.
	maxDownloadBytes = 4 * 1024 * 1024

	folderType   = "application/vnd.google-apps.folder"
	shortcutType = "application/vnd.google-apps.shortcut"
	// What a tag is made of changes with this, so that nothing tagged before is taken for what
	// it is now.
	tagVersion = "1"
)

// reading is how a kind of file is read as text.
type reading struct {
	// What the path of its document ends in.
	extension string
	// The media type an export is asked as. Empty for a file whose content is downloaded as
	// it is.
	export string
}

// The kinds of file that are read: the documents, sheets and slides of the editors, exported
// as text, and files that are plain text. Of a sheet the export gives the first sheet. A file
// of any other kind is listed and says that it was not read.
var readings = map[string]reading{
	"application/vnd.google-apps.document":     {".md", "text/markdown"},
	"application/vnd.google-apps.spreadsheet":  {".csv", "text/csv"},
	"application/vnd.google-apps.presentation": {".txt", "text/plain"},
	"text/markdown":   {".md", ""},
	"text/x-markdown": {".md", ""},
	"text/plain":      {".txt", ""},
	"text/csv":        {".csv", ""},
}

var (
	idPattern       = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)
	revisionPattern = regexp.MustCompile(`^[0-9A-Za-z:.+-]{1,64}$`)

	filePath   = regexp.MustCompile(`^files/([A-Za-z0-9_-]{8,128})(\.md|\.csv|\.txt)$`)
	folderPath = regexp.MustCompile(`^folders/([A-Za-z0-9_-]{8,128})\.txt$`)
	gapPath    = regexp.MustCompile(`^(?:files/[A-Za-z0-9_-]{8,128}/unread-content|folders/[A-Za-z0-9_-]{8,128}/unread-contents)\.txt$`)

	// A picture as an export of a document writes it: a line of its own that holds the picture
	// as text.
	pictureLine = regexp.MustCompile(`^\[[^\]]{1,80}\]: <data:[A-Za-z0-9.+/-]{1,80};base64,[A-Za-z0-9+/=]*>$`)
	// A link an export writes to another file of the drive, by its address. It becomes a link
	// by ID, as the library domain reads one: `[text](doc:<ID>)`.
	driveLink = regexp.MustCompile(`\]\(https://(?:docs\.google\.com/(?:document|spreadsheets|presentation)/d|drive\.google\.com/(?:file/d|drive/folders))/([A-Za-z0-9_-]{8,128})(?:[/?#][^)\s]*)?\)`)
)

// The fields of a file that are asked for. Nothing about a person is among them: not who owns
// a file, who changed it or who it is shared with.
const (
	fileFields = "id,name,mimeType,modifiedTime,version,size,md5Checksum,parents,trashed,driveId,capabilities/canDownload"
	listFields = "nextPageToken,incompleteSearch,files(" + fileFields + ")"
)

type apiFile struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	MimeType     string   `json:"mimeType"`
	ModifiedTime string   `json:"modifiedTime"`
	Version      string   `json:"version"`
	Size         string   `json:"size"`
	MD5          string   `json:"md5Checksum"`
	Parents      []string `json:"parents"`
	Trashed      bool     `json:"trashed"`
	// The shared drive it lies in; empty for one of an account's own drive.
	DriveID      string `json:"driveId"`
	Capabilities *struct {
		CanDownload *bool `json:"canDownload"`
	} `json:"capabilities"`
}

func (f apiFile) isFolder() bool { return f.MimeType == folderType }

func (f apiFile) mayDownload() bool {
	return f.Capabilities == nil || f.Capabilities.CanDownload == nil || *f.Capabilities.CanDownload
}

type apiFiles struct {
	Files            []apiFile `json:"files"`
	NextPageToken    string    `json:"nextPageToken"`
	IncompleteSearch bool      `json:"incompleteSearch"`
}

// place is the folder something lies in.
type place struct{ key, title string }

// entry is a document of the last listing.
type entry struct {
	item core.SourceItem
	text string
	// False for a file that was not asked for because it is tagged as it was: its text is asked
	// for when it is read after all.
	read bool
	file apiFile
	in   place
	// The reason its content could not be read in this listing, for a file that cannot be read
	// now: what a run before made of it is kept (ADR 0016).
	failed string
}

// Adapter is read-only access to the files beneath one folder.
//
//   - A folder is a document that says what it is called and what it lies in. A file is a
//     document: a header (its ID, what it lies in, its name, its kind) and its text, for the
//     kinds that are read. Only what a file holds is read, never who owns it or who may see it.
//   - In what a document is exported as, a picture is left out and a link to another file of
//     the drive is written as a link by its ID (`doc:<ID>`).
//   - A file that is not text, that is too long, or that the account may not download is
//     listed without its text, and a gap says why. A shortcut is not followed.
//   - Listing reads every file once, except one a run before read and that is tagged as it was
//     then. Reading a document without a listing asks for it alone, and only when it lies
//     beneath the folder.
type Adapter struct {
	sourceID   string
	folder     string
	client     *sourcehttp.Client
	pageSize   int
	remembered func() []Remembered
	dated      bool

	mutex sync.Mutex
	// What the last listing listed, by path.
	listed map[string]*entry

	// One document at a time is asked for outside a listing, and what was asked for is kept for
	// the life of the adapter, also that it is not there.
	asking  sync.Mutex
	fetched map[string]*entry
	// What is known of a file or a folder by its ID, also that it is not there.
	known map[string]*apiFile
}

// New returns a Drive source, or an error for options it cannot honour.
func New(options Options) (*Adapter, error) {
	if !core.Valid(core.IDSchema, options.SourceID) {
		return nil, errors.New("the source ID is not a valid ID")
	}
	if err := CheckFolder(options.Folder); err != nil {
		return nil, err
	}
	if options.Client == nil {
		return nil, errors.New("there is no client")
	}
	pageSize := options.PageSize
	if pageSize == 0 {
		pageSize = 1000
	}
	if pageSize < 1 || pageSize > 1000 {
		return nil, errors.New("the page size is out of range")
	}
	return &Adapter{
		sourceID: options.SourceID, folder: options.Folder, client: options.Client, pageSize: pageSize, remembered: options.Remembered, dated: options.Dated,
		fetched: map[string]*entry{}, known: map[string]*apiFile{},
	}, nil
}

// CheckFolder reports why text is not the ID of a folder, or nil. The name the API has for
// the top of an account's own drive is not one: a source reads a folder that was chosen.
func CheckFolder(folder string) error {
	if !idPattern.MatchString(folder) {
		return errors.New("the folder must be given by its ID")
	}
	return nil
}

// AdapterID returns "gdrive".
func (a *Adapter) AdapterID() string { return "gdrive" }

// Capabilities reports that reading this source sends requests off this machine.
func (a *Adapter) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{Network: true}
}

// Throttled reports whether a refusal of the API says that it is asked too often. The API
// answers "forbidden" for that as it does for a file that may not be read, and tells them
// apart only in what it says. For sourcehttp.Options.Throttled.
func Throttled(body []byte) bool {
	var said struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &said) != nil {
		return false
	}
	for _, entry := range said.Error.Errors {
		if entry.Reason == "rateLimitExceeded" || entry.Reason == "userRateLimitExceeded" {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------------------------
// Asking
// ---------------------------------------------------------------------------------------------

const api = "/drive/v3/"

var errFailed = errors.New("the answer cannot be used")

// meta asks for what is known of one file or folder.
func (a *Adapter) meta(ctx context.Context, id string) (apiFile, error) {
	var file apiFile
	_, err := a.client.GetJSON(ctx, api+"files/"+id, url.Values{"fields": {fileFields}, "supportsAllDrives": {"true"}}, &file)
	if err == nil && file.ID != id {
		return apiFile{}, errFailed
	}
	return file, err
}

// children lists what is in a folder and not in the bin, in the order of the IDs. Whether a
// page follows is read from the answer, and so is the mark it starts at; the address is made
// here.
func (a *Adapter) children(ctx context.Context, id string) ([]apiFile, error) {
	query := url.Values{
		// An ID is checked to be letters, digits, hyphens and underscores, so it cannot end
		// the quotes.
		"q":                         {"'" + id + "' in parents and trashed = false"},
		"fields":                    {listFields},
		"pageSize":                  {strconv.Itoa(a.pageSize)},
		"supportsAllDrives":         {"true"},
		"includeItemsFromAllDrives": {"true"},
	}
	var found []apiFile
	seen := map[string]bool{}
	for {
		var page apiFiles
		if _, err := a.client.GetJSON(ctx, api+"files", query, &page); err != nil {
			return nil, err
		}
		// A list the service could not make whole is not a list of what is there.
		if page.IncompleteSearch {
			return nil, errFailed
		}
		for _, file := range page.Files {
			if idPattern.MatchString(file.ID) && !file.Trashed && !seen[file.ID] {
				seen[file.ID] = true
				found = append(found, file)
			}
		}
		if page.NextPageToken == "" {
			break
		}
		if page.NextPageToken == query.Get("pageToken") {
			return nil, errFailed
		}
		query.Set("pageToken", page.NextPageToken)
	}
	sort.Slice(found, func(i, j int) bool { return found[i].ID < found[j].ID })
	return found, nil
}

// startToken asks for the mark of the changes of the drive the folder lies in, as of now. Empty
// when the drive gives none: the next listing is whole.
func (a *Adapter) startToken(ctx context.Context, top apiFile) string {
	var answer struct {
		StartPageToken string `json:"startPageToken"`
	}
	if _, err := a.client.GetJSON(ctx, api+"changes/startPageToken", a.ofDrive(top, url.Values{}), &answer); err != nil || !tokenPattern.MatchString(answer.StartPageToken) {
		return ""
	}
	return answer.StartPageToken
}

// ofDrive adds to a query of the changes what says which drive they are of.
func (a *Adapter) ofDrive(top apiFile, query url.Values) url.Values {
	query.Set("supportsAllDrives", "true")
	if idPattern.MatchString(top.DriveID) {
		query.Set("driveId", top.DriveID)
	}
	return query
}

var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_.:~-]{1,256}$`)

type apiChanges struct {
	Changes []struct {
		FileID  string   `json:"fileId"`
		Removed bool     `json:"removed"`
		File    *apiFile `json:"file"`
	} `json:"changes"`
	NextPageToken     string `json:"nextPageToken"`
	NewStartPageToken string `json:"newStartPageToken"`
}

// changes reads what changed in the drive since the mark of a listing: the files of the source
// that changed, each with the folder it lies in, and the IDs of the files that are gone from it
// (removed, in the bin, moved out, or no longer to be seen). whole is true when the source must
// be listed whole: a folder of it changed, or the drive no longer knows the mark.
func (a *Adapter) changes(ctx context.Context, top apiFile, since *core.Listing) (changed []changedFile, gone map[string]bool, mark string, whole bool, err error) {
	folders, files := map[string]bool{}, map[string]bool{}
	for _, item := range since.Items {
		if found := folderPath.FindStringSubmatch(item.Locator.Path); found != nil {
			folders[found[1]] = true
		} else if found := filePath.FindStringSubmatch(item.Locator.Path); found != nil {
			files[found[1]] = true
		}
	}
	latest := map[string]*apiFile{}
	var order []string
	query := a.ofDrive(top, url.Values{
		"pageToken": {since.Mark}, "pageSize": {strconv.Itoa(a.pageSize)}, "includeItemsFromAllDrives": {"true"},
		"fields": {"nextPageToken,newStartPageToken,changes(fileId,removed,file(" + fileFields + "))"},
	})
	for {
		var page apiChanges
		if _, err := a.client.GetJSON(ctx, api+"changes", query, &page); err != nil {
			switch core.ReasonOf(err) {
			case core.ReasonCredentialRefused, core.ReasonRateLimited, core.ReasonTimeout:
				return nil, nil, "", false, err
			}
			if ctx.Err() != nil {
				return nil, nil, "", false, ctx.Err()
			}
			// A mark the drive does not take any more, or changes that cannot be read: the
			// listing is made whole.
			return nil, nil, "", true, nil
		}
		for _, change := range page.Changes {
			if !idPattern.MatchString(change.FileID) {
				continue
			}
			if _, seen := latest[change.FileID]; !seen {
				order = append(order, change.FileID)
			}
			if change.Removed || change.File == nil || change.File.ID != change.FileID {
				latest[change.FileID] = nil
			} else {
				latest[change.FileID] = change.File
			}
		}
		if page.NewStartPageToken != "" {
			if !tokenPattern.MatchString(page.NewStartPageToken) {
				return nil, nil, "", true, nil
			}
			mark = page.NewStartPageToken
			break
		}
		if page.NextPageToken == "" || page.NextPageToken == query.Get("pageToken") || !tokenPattern.MatchString(page.NextPageToken) {
			return nil, nil, "", true, nil
		}
		query.Set("pageToken", page.NextPageToken)
	}
	sort.Strings(order)
	// Not nil, so that walk lists these files and nothing else.
	changed, gone = []changedFile{}, map[string]bool{}
	titles := map[string]string{top.ID: top.Name}
	for _, id := range order {
		file := latest[id]
		parent := ""
		if file != nil && len(file.Parents) > 0 {
			parent = file.Parents[0]
		}
		switch {
		case folders[id] || (file != nil && file.isFolder() && folders[parent]):
			// What a folder is called is written into every document in it, and what is in a
			// new folder has not been listed.
			return nil, nil, "", true, nil
		case file == nil || file.Trashed || file.isFolder():
			if files[id] {
				gone[id] = true
			}
		case folders[parent]:
			title, known := titles[parent]
			if !known {
				above, err := a.meta(ctx, parent)
				if err != nil {
					return nil, nil, "", true, nil
				}
				title, titles[parent] = above.Name, above.Name
			}
			changed = append(changed, changedFile{file: *file, in: place{key: parent, title: title}})
		case files[id]:
			// Moved out of the folder of the source.
			gone[id] = true
		}
	}
	return changed, gone, mark, false, nil
}

// textOf makes text of what a download gave. The second result says what is missing when that
// is not all of the file: it is not text (unsupported), or it goes on (too_large).
func textOf(raw string, more, exported bool) (string, string) {
	missing := ""
	if more {
		// What was cut ends in the middle of a line.
		missing = workitem.ReasonTooLarge
		raw = raw[:strings.LastIndexByte(raw, '\n')+1]
	}
	raw = strings.TrimPrefix(raw, "\uFEFF")
	if !utf8.ValidString(raw) || strings.IndexByte(raw, 0) >= 0 {
		return "", workitem.ReasonUnsupported
	}
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	if exported {
		lines := strings.Split(raw, "\n")
		kept := lines[:0]
		for _, line := range lines {
			if !pictureLine.MatchString(line) {
				kept = append(kept, driveLink.ReplaceAllString(line, "](doc:$1)"))
			}
		}
		raw = strings.Join(kept, "\n")
	}
	raw = strings.Trim(raw, "\n")
	if len(raw) > maxContentBytes {
		missing = workitem.ReasonTooLarge
		raw = strings.TrimRight(raw[:strings.LastIndexByte(raw[:maxContentBytes], '\n')+1], "\n")
	}
	if raw != "" {
		raw += "\n"
	}
	return raw, missing
}

// content asks for the text of a file.
func (a *Adapter) content(ctx context.Context, file apiFile, how reading) (string, string, error) {
	path, query := api+"files/"+file.ID, url.Values{"alt": {"media"}, "supportsAllDrives": {"true"}}
	if how.export != "" {
		path, query = path+"/export", url.Values{"mimeType": {how.export}, "supportsAllDrives": {"true"}}
	}
	raw, more, err := a.client.GetText(ctx, path, query, maxDownloadBytes)
	if err != nil {
		return "", "", err
	}
	text, missing := textOf(raw, more, how.export == "text/markdown")
	return text, missing, nil
}

// ---------------------------------------------------------------------------------------------
// Documents
// ---------------------------------------------------------------------------------------------

func revisionOf(file apiFile) string {
	if revisionPattern.MatchString(file.ModifiedTime) {
		return file.ModifiedTime
	}
	return "unversioned"
}

func (a *Adapter) item(path, mediaType, revision string, size int64) core.SourceItem {
	return core.SourceItem{Locator: core.Locator{SourceID: a.sourceID, Path: path}, Revision: revision, MediaType: mediaType, SizeBytes: size}
}

func (a *Adapter) folderEntry(folder apiFile, in *place) *entry {
	document := workitem.Document{Kind: workitem.KindCollection, Key: folder.ID, Title: folder.Name, Type: "folder"}
	if in != nil {
		document.In, document.Container = in.key, in.title
	}
	text := workitem.Render(document)
	made := &entry{item: a.item("folders/"+folder.ID+".txt", workitem.CollectionMediaType, revisionOf(folder), int64(len(text))), text: text, read: true, file: folder}
	// Its text is in hand: a listing that finds it the same need not be read (ADR 0078).
	made.item.ContentTag = core.ContentHashOf(text)
	return made
}

func pathOf(file apiFile) string {
	if how, readable := readings[file.MimeType]; readable {
		return "files/" + file.ID + how.extension
	}
	return "files/" + file.ID + ".txt"
}

func fileGapPath(id string) string { return "files/" + id + "/unread-content.txt" }

// tagOf says what the document of a file holds without its text being asked for: everything
// its header is written from, and what the service says of its content.
func (a *Adapter) tagOf(file apiFile, in place) string {
	parts := []string{tagVersion, file.ID, file.Name, file.MimeType, file.ModifiedTime, file.Version, file.Size, file.MD5, strconv.FormatBool(file.mayDownload()), in.key, in.title}
	if a.dated {
		// A dated document says more in its header.
		parts = append(parts, "dated")
	}
	for position, part := range parts {
		parts[position] = strconv.Quote(part)
	}
	return core.ContentHashOf(strings.Join(parts, " "))
}

func (a *Adapter) fileText(file apiFile, in place, body string) string {
	document := workitem.Document{
		Kind: workitem.KindDocument, Key: file.ID, In: in.key, Container: in.title, Title: file.Name, Type: file.MimeType, Body: body,
	}
	if a.dated && revisionPattern.MatchString(file.ModifiedTime) {
		document.Modified = file.ModifiedTime
	}
	return workitem.Render(document)
}

// gap is what could not be read of a file or a folder.
type gap struct{ part, reason string }

func (a *Adapter) gapEntry(path, on string, missing gap) *entry {
	text := workitem.Render(workitem.Document{
		Kind: workitem.KindGap, Key: on + "/unread/" + strings.ReplaceAll(missing.part, " ", "-"), On: on, Part: missing.part, Reason: missing.reason,
	})
	made := &entry{item: a.item(path, workitem.GapMediaType, "unread", int64(len(text))), text: text, read: true}
	made.item.ContentTag = core.ContentHashOf(text)
	return made
}

// What is missing of a file whose text was read, and stays missing while the file is what it
// was: it is not text, or it goes on.
var (
	notText = gap{"content", workitem.ReasonUnsupported}
	theRest = gap{"rest of the content", workitem.ReasonTooLarge}
)

func missingOf(reason string) *gap {
	switch reason {
	case workitem.ReasonUnsupported:
		return &notText
	case workitem.ReasonTooLarge:
		return &theRest
	}
	return nil
}

// gapReason is the reason code of a part that could not be read.
func gapReason(err error) string {
	if errors.Is(err, sourcehttp.ErrRequestLimit) {
		return "limit"
	}
	return core.ReasonOf(err)
}

// atTheDoor reads the refusal of what is asked first for what it is. When the folder or the
// list of what is in it is not permitted, nothing of the source is: the credential is refused
// for it. The service also answers "not found" for a folder the account may not see, so that
// answer is read the same way: a run must not take it for a folder that holds nothing.
func atTheDoor(err error) error {
	if reason := core.ReasonOf(err); reason == core.ReasonPermissionDenied || reason == core.ReasonNotFound {
		return &core.SourceError{Reason: core.ReasonCredentialRefused}
	}
	return err
}

// Discover lists the folder, then what is in it in the order of the IDs, each folder followed
// by what is in it. It reads every file that is read as text, except one that is tagged as a
// run before found it.
func (a *Adapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	_, err := a.list(ctx, nil, false, yield)
	return err
}

// List lists as Discover does, and returns the listing with a page token of the changes of the
// drive as its mark. Given a listing it made, it asks for the changes since its mark and lists
// again only the files that changed (ADR 0078). A change of a folder, or a mark the drive no
// longer knows, lists everything.
func (a *Adapter) List(ctx context.Context, since *core.Listing, yield func(core.SourceItem) bool) (core.Listing, error) {
	return a.list(ctx, since, true, yield)
}

// changedFile is a file a change names, with the folder of the source it lies in.
type changedFile struct {
	file apiFile
	in   place
}

func (a *Adapter) list(ctx context.Context, since *core.Listing, marked bool, yield func(core.SourceItem) bool) (core.Listing, error) {
	if err := ctx.Err(); err != nil {
		return core.Listing{}, err
	}
	listed := map[string]*entry{}
	defer func() {
		a.mutex.Lock()
		a.listed = listed
		a.mutex.Unlock()
	}()
	var listing core.Listing
	before := map[string]Remembered{}
	if a.remembered != nil {
		for _, kept := range a.remembered() {
			before[kept.Path] = kept
		}
	}

	top, err := a.meta(ctx, a.folder)
	if err != nil {
		return listing, atTheDoor(err)
	}
	if !top.isFolder() || top.Trashed {
		return listing, &core.SourceError{Reason: core.ReasonNotFound}
	}

	if marked && since != nil && since.Mark != "" {
		changed, gone, mark, whole, err := a.changes(ctx, top, since)
		if err != nil {
			return listing, err
		}
		if !whole {
			var fresh []core.SourceItem
			err := a.walk(ctx, top, before, changed, func(found *entry) bool {
				listed[found.item.Locator.Path] = found
				fresh = append(fresh, found.item)
				return true
			}, func(item core.SourceItem) bool {
				fresh = append(fresh, item)
				return true
			})
			if err != nil {
				return listing, err
			}
			again := map[string]bool{}
			for _, found := range changed {
				again[found.file.ID] = true
			}
			for id := range gone {
				again[id] = true
			}
			listing = core.Listing{Mark: mark, Items: since.Merged(fresh, func(path string) bool {
				id, _, _ := strings.Cut(strings.TrimPrefix(path, "files/"), ".")
				id, _, _ = strings.Cut(id, "/")
				return strings.HasPrefix(path, "files/") && again[id]
			})}
			for _, item := range listing.Items {
				if !yield(item) {
					break
				}
			}
			return listing, nil
		}
	}
	if marked {
		// The mark is asked for before the listing: what changes while it lists is asked for
		// the next time. A drive that gives none is listed whole the next time.
		listing.Mark = a.startToken(ctx, top)
	}
	err = a.walk(ctx, top, before, nil, func(found *entry) bool {
		listed[found.item.Locator.Path] = found
		listing.Items = append(listing.Items, found.item)
		return yield(found.item)
	}, func(item core.SourceItem) bool {
		listing.Items = append(listing.Items, item)
		return yield(item)
	})
	return listing, err
}

// walk lists the folder of the source and what is in it, or, given the files that changed, those
// files alone.
func (a *Adapter) walk(ctx context.Context, top apiFile, before map[string]Remembered, changed []changedFile, emit func(*entry) bool, yield func(core.SourceItem) bool) error {
	// Once the requests this run may make are used up, a file that would need one is a gap
	// unasked.
	refused := ""
	errStopped := errors.New("stopped")
	// Whether the places that could not be listed were said.
	placed := false

	file := func(found apiFile, in place) error {
		tag, path := a.tagOf(found, in), pathOf(found)
		made := &entry{file: found, in: in, read: true}
		var missing *gap
		how, readable := readings[found.MimeType]
		switch prior, known := before[path]; {
		case !readable:
			// A shortcut among them: where it leads may be outside the folder, and it is not
			// followed.
			missing = &notText
		case !found.mayDownload():
			missing = &gap{"content", core.ReasonPermissionDenied}
		case known && prior.ContentTag == tag && prior.SizeBytes >= 0:
			// It is what it was. If something was missing of it then, the same is missing now.
			said, had := before[fileGapPath(found.ID)]
			for _, stable := range []*gap{&notText, &theRest} {
				if had && core.ContentHashOf(a.gapEntry(fileGapPath(found.ID), found.ID, *stable).text) == said.ContentHash {
					missing = stable
				}
			}
			if had && missing == nil {
				break
			}
			made.read = false
			made.item = a.item(path, workitem.DocumentMediaType, revisionOf(found), prior.SizeBytes)
		}
		if made.read && readable && found.mayDownload() {
			body, reason := "", refused
			if reason == "" {
				var err error
				if body, reason, err = a.content(ctx, found, how); err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					// What could not be asked for this time is asked for again the next time.
					tag = ""
					switch reason = gapReason(err); reason {
					case core.ReasonCredentialRefused, core.ReasonRateLimited, core.ReasonTimeout:
						// Not a gap of one file: a credential that is not accepted any more, or a
						// service that cannot be read to the end now (ADR 0016).
						return err
					case "limit":
						refused = reason
						missing = &gap{"content", reason}
					case core.ReasonNotFound:
						// Gone since it was listed.
						missing = &gap{"content", reason}
					default:
						// Refused or failed: the file cannot be read now.
						made.failed = reason
					}
				} else {
					missing = missingOf(reason)
				}
			} else {
				tag, missing = "", &gap{"content", reason}
			}
			made.text = a.fileText(found, in, body)
		} else if made.read {
			made.text = a.fileText(found, in, "")
		}
		if made.read {
			made.item = a.item(path, workitem.DocumentMediaType, revisionOf(found), int64(len(made.text)))
		}
		made.item.ContentTag = tag
		if !emit(made) {
			return errStopped
		}
		if missing != nil && !emit(a.gapEntry(fileGapPath(found.ID), found.ID, *missing)) {
			return errStopped
		}
		return nil
	}

	var folder func(found apiFile, in *place, depth int) error
	folder = func(found apiFile, in *place, depth int) error {
		if !emit(a.folderEntry(found, in)) {
			return errStopped
		}
		contents := func(reason string) error {
			if !emit(a.gapEntry("folders/"+found.ID+"/unread-contents.txt", found.ID, gap{"contents", reason})) {
				return errStopped
			}
			return nil
		}
		// A path does not say which folder a file lies in, so a folder that could not be looked
		// into is every place: what a run before knew of a file or a folder and does not see now
		// is kept, not taken for gone (ADR 0016).
		unlisted := func(reason string) error {
			if err := contents(reason); err != nil || placed {
				return err
			}
			placed = true
			for _, path := range []string{"files", "folders"} {
				if !yield(core.SourceItem{Locator: core.Locator{SourceID: a.sourceID, Path: path}, Unlisted: reason}) {
					return errStopped
				}
			}
			return nil
		}
		if depth >= maxDepth {
			return contents("limit")
		}
		inside, err := a.children(ctx, found.ID)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			reason := core.ReasonOf(err)
			switch {
			case depth == 0:
				return atTheDoor(err)
			case reason == core.ReasonPermissionDenied || reason == core.ReasonNotFound:
				// A folder the account may not look into: what is in it is not known.
				return unlisted(reason)
			}
			// A listing that cannot be finished is not a list of what is there.
			return err
		}
		here := place{key: found.ID, title: found.Name}
		for _, child := range inside {
			var err error
			if child.isFolder() {
				err = folder(child, &here, depth+1)
			} else {
				err = file(child, here)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if changed != nil {
		for _, found := range changed {
			if err := file(found.file, found.in); err != nil && err != errStopped {
				return err
			} else if err == errStopped {
				return nil
			}
		}
		return nil
	}
	if err := folder(top, nil, 0); err != nil && err != errStopped {
		return err
	}
	return nil
}

var (
	denied   = core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	notFound = core.SourceFetchResult{Reason: core.ReasonNotFound}
)

// one asks for a file or a folder by its ID, once in the life of the adapter. Nil means it is
// not there, or in the bin.
func (a *Adapter) one(ctx context.Context, id string) (*apiFile, error) {
	if found, asked := a.known[id]; asked {
		return found, nil
	}
	file, err := a.meta(ctx, id)
	switch {
	case core.ReasonOf(err) == core.ReasonNotFound, err == nil && file.Trashed:
		a.known[id] = nil
		return nil, nil
	case err != nil:
		return nil, err
	}
	a.known[id] = &file
	return &file, nil
}

// folderOf returns a folder by its ID and how deep beneath the folder of this source it lies.
// Nil means it does not lie beneath it, or deeper than is read.
func (a *Adapter) folderOf(ctx context.Context, id string) (*apiFile, int, error) {
	found, err := a.one(ctx, id)
	if found == nil || err != nil || !found.isFolder() {
		return nil, 0, err
	}
	depth := 0
	for at := found; at.ID != a.folder; depth++ {
		if depth >= maxDepth || len(at.Parents) == 0 || !idPattern.MatchString(at.Parents[0]) {
			return nil, 0, nil
		}
		above, err := a.one(ctx, at.Parents[0])
		if above == nil || err != nil || !above.isFolder() {
			return nil, 0, err
		}
		at = above
	}
	return found, depth, nil
}

// request reads one document that no listing holds. Nil means there is no such document in
// what this source lists: a file is one of its documents only when it lies beneath its folder.
func (a *Adapter) request(ctx context.Context, path string) (*entry, error) {
	if found := folderPath.FindStringSubmatch(path); found != nil {
		folder, depth, err := a.folderOf(ctx, found[1])
		if folder == nil || err != nil {
			return nil, err
		}
		if depth == 0 {
			return a.folderEntry(*folder, nil), nil
		}
		above, _, err := a.folderOf(ctx, folder.Parents[0])
		if above == nil || err != nil {
			return nil, err
		}
		return a.folderEntry(*folder, &place{key: above.ID, title: above.Name}), nil
	}
	found := filePath.FindStringSubmatch(path)
	if found == nil {
		return nil, nil
	}
	file, err := a.one(ctx, found[1])
	if file == nil || err != nil || file.isFolder() || pathOf(*file) != path || len(file.Parents) == 0 || !idPattern.MatchString(file.Parents[0]) {
		return nil, err
	}
	above, depth, err := a.folderOf(ctx, file.Parents[0])
	if above == nil || err != nil || depth >= maxDepth {
		return nil, err
	}
	made := &entry{file: *file, in: place{key: above.ID, title: above.Name}}
	if err := a.readNow(ctx, made); err != nil {
		return nil, err
	}
	return made, nil
}

// readNow asks for the text of a file whose document is known but for its text.
func (a *Adapter) readNow(ctx context.Context, found *entry) error {
	body := ""
	if how, readable := readings[found.file.MimeType]; readable && found.file.mayDownload() {
		text, _, err := a.content(ctx, found.file, how)
		if err != nil {
			return err
		}
		body = text
	}
	found.text = a.fileText(found.file, found.in, body)
	if found.item.Locator.Path == "" {
		found.item = a.item(pathOf(found.file), workitem.DocumentMediaType, revisionOf(found.file), int64(len(found.text)))
	}
	found.read = true
	return nil
}

// Fetch returns the text of a document, or the lines of it a locator names.
func (a *Adapter) Fetch(ctx context.Context, locator core.Locator, _ int) (core.SourceFetchResult, error) {
	// A locator can come from an index file, so it is checked again here.
	if !core.Valid(core.LocatorSchema, locator.JSON()) || locator.SourceID != a.sourceID {
		return denied, nil
	}
	path := locator.Path
	if !filePath.MatchString(path) && !folderPath.MatchString(path) && !gapPath.MatchString(path) {
		return denied, nil
	}
	failed := func(err error) (core.SourceFetchResult, error) {
		if reason := core.ReasonOf(err); reason != "adapter_error" {
			return core.SourceFetchResult{Reason: reason}, nil
		}
		return core.SourceFetchResult{}, err
	}
	a.mutex.Lock()
	found, listed := a.listed[path]
	a.mutex.Unlock()

	a.asking.Lock()
	defer a.asking.Unlock()
	switch {
	case listed && found.failed != "":
		// What could not be read in the listing is not read now either: a run reads a document
		// once, and the listing said why.
		return core.SourceFetchResult{Reason: found.failed}, nil
	case listed && !found.read:
		// A file that was listed as what it was before, and is read after all.
		if err := a.readNow(ctx, found); err != nil {
			return failed(err)
		}
	case !listed:
		// That something could not be read is only ever said by a listing.
		if gapPath.MatchString(path) {
			return notFound, nil
		}
		requested, asked := a.fetched[path]
		if !asked {
			var err error
			// What failed is asked for again the next time; what is not there is not.
			if requested, err = a.request(ctx, path); err != nil {
				return failed(err)
			}
			a.fetched[path] = requested
		}
		if requested == nil {
			return notFound, nil
		}
		found = requested
	}
	return core.SourceFetchResult{OK: true, Text: core.SelectLines(found.text, locator.Lines), Revision: found.item.Revision}, nil
}

var _ core.SourceAdapter = (*Adapter)(nil)
