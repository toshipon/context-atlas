package sourcefs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// HardMaxFileBytes is the size above which a file is never read, whatever the caller asks for.
const HardMaxFileBytes = 4 * 1024 * 1024

const defaultMaxFileBytes = 1024 * 1024

// Options configures a filesystem source.
type Options struct {
	SourceID string
	// The directory this source is confined to. Local configuration; never stored in an index.
	Root string
	// Patterns to skip, in addition to DefaultIgnore.
	Ignore []string
	// Lists and reads the variable files of Terraform (`*.tfvars`), which no source does
	// unless it is told to (IgnoreOf).
	VariableFiles bool
	// Larger files are listed with their size and never read. Zero means 1 MiB.
	MaxFileBytes int
	// A filesystem has no versions. Callers that know one (a fixture, a release) can name it.
	// Empty means "unversioned".
	Revision string
	// The clock, for tests. Nil means the clock of the machine.
	Now func() time.Time
}

// ErrSizeLimit is returned by Fetch for a file that is larger than it may read.
var ErrSizeLimit = errors.New("the file exceeds the size limit")

// CheckIgnore reports why a list of ignore patterns is refused, or nil.
func CheckIgnore(patterns []string) error {
	if len(patterns) > 500 {
		return errors.New("too many ignore patterns")
	}
	for _, pattern := range patterns {
		if pattern == "" || utf8.RuneCountInString(pattern) > 200 {
			return errors.New("an ignore pattern must have 1 to 200 characters")
		}
		if strings.HasPrefix(pattern, "!") {
			return errors.New("negation is not supported")
		}
	}
	return nil
}

// A file that was written this recently has no tag. A tag is the size of a file and the time
// it was last written, and a file system may note that time no finer than to two seconds: a
// file written twice within that, to the same size, would keep its tag.
const settleTime = 3 * time.Second

// TagOf says what a file holds without reading it, as a file system can: its size and the time
// it was last written. It is empty for a file written within the last seconds, or with a time
// that has not come yet, because for those the two do not tell. A file that is written again to
// the same size and then given its old time keeps its tag; so does `make`, and so does Git.
func TagOf(info fs.FileInfo, now time.Time) string {
	written := info.ModTime()
	if written.After(now.Add(-settleTime)) {
		return ""
	}
	return strconv.FormatInt(info.Size(), 10) + "-" + WrittenOf(info)
}

// WrittenOf is the time a file was last written, however recently (core.SourceItem.Written).
func WrittenOf(info fs.FileInfo) string {
	return strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// Adapter is read-only access to one directory tree.
//
//   - Containment: a path is opened one segment at a time, each beneath the one before, by the
//     operating system's own rules for that, so nothing outside the root is reachable.
//   - Symbolic links are never followed, whether they point inside or outside the root. That
//     is checked on what is opened, at the time it is opened.
//   - Ignored paths (DefaultIgnore plus the caller's patterns) are neither listed nor read.
type Adapter struct {
	sourceID     string
	root         string
	maxFileBytes int64
	revision     string
	now          func() time.Time
	isIgnored    func(path string, isDirectory bool) bool

	once     sync.Once
	realRoot string
	rootErr  error

	mutex sync.Mutex
	// Directory, relative to the root, to the names in it as it lists them. Used only to
	// compare spellings, and read again whenever the directory has changed.
	listings map[string]listing
}

type listing struct {
	modified time.Time
	names    map[string]struct{}
}

// New returns a filesystem source, or an error for options it cannot honour.
func New(options Options) (*Adapter, error) {
	if !core.Valid(core.IDSchema, options.SourceID) {
		return nil, errors.New("the source ID is not a valid ID")
	}
	if options.Root == "" {
		return nil, errors.New("the root is empty")
	}
	if err := CheckIgnore(options.Ignore); err != nil {
		return nil, err
	}
	maxFileBytes := options.MaxFileBytes
	if maxFileBytes == 0 {
		maxFileBytes = defaultMaxFileBytes
	}
	if maxFileBytes < 1 || maxFileBytes > HardMaxFileBytes {
		return nil, errors.New("the size limit is out of range")
	}
	revision := options.Revision
	if revision == "" {
		revision = "unversioned"
	}
	if utf8.RuneCountInString(revision) > 200 {
		return nil, errors.New("the revision is too long")
	}
	patterns := append(IgnoreOf(options.VariableFiles), options.Ignore...)
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Adapter{
		now:          now,
		sourceID:     options.SourceID,
		root:         options.Root,
		maxFileBytes: int64(maxFileBytes),
		revision:     revision,
		isIgnored:    NewIgnoreMatcher(patterns),
		listings:     map[string]listing{},
	}, nil
}

// AdapterID returns "filesystem".
func (a *Adapter) AdapterID() string { return "filesystem" }

// Capabilities reports that this adapter stays on the machine and only lists and reads.
func (a *Adapter) Capabilities() core.SourceCapabilities { return core.SourceCapabilities{} }

// resolvedRoot is the real location of the root. The root itself may be reached through a
// link; nothing beneath it may.
func (a *Adapter) resolvedRoot() (string, error) {
	a.once.Do(func() {
		absolute, err := filepath.Abs(a.root)
		if err == nil {
			absolute, err = filepath.EvalSymlinks(absolute)
		}
		a.realRoot, a.rootErr = absolute, err
	})
	return a.realRoot, a.rootErr
}

// list reads a directory beneath the root, in code-unit order of the names, so that discovery
// does not depend on the machine's locale.
func list(base, directory string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(filepath.Join(base, filepath.FromSlash(directory)))
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool { return jstext.Less(entries[i].Name(), entries[j].Name()) })
	return entries, nil
}

// spelled reports whether a directory, already open, lists exactly this name. On a filesystem
// that ignores case or normalization a path spelled another way reaches the same file; it must
// not get past the ignore list that way, so only the spelling the directory itself gives is
// accepted. The names are remembered until the directory changes.
func (a *Adapter) spelled(directory string, opened *os.Root, name string) bool {
	info, err := opened.Stat(".")
	if err != nil {
		return false
	}
	a.mutex.Lock()
	known, found := a.listings[directory]
	a.mutex.Unlock()
	if !found || !known.modified.Equal(info.ModTime()) {
		handle, err := opened.Open(".")
		if err != nil {
			return false
		}
		names, err := handle.Readdirnames(-1)
		handle.Close()
		if err != nil {
			return false
		}
		known = listing{modified: info.ModTime(), names: make(map[string]struct{}, len(names))}
		for _, entry := range names {
			known.names[entry] = struct{}{}
		}
		a.mutex.Lock()
		a.listings[directory] = known
		a.mutex.Unlock()
	}
	_, ok := known.names[name]
	return ok
}

var errStopped = errors.New("stopped")

func (a *Adapter) walk(ctx context.Context, base, directory string, yield func(core.SourceItem) bool) error {
	entries, err := list(base, directory)
	if err != nil {
		// A directory this process may not read is a part of the tree that could not be listed.
		// It is said, not left out: what is left out is taken for gone. One whose name the
		// index cannot hold is left out, as its files would be.
		if directory != "" && errors.Is(err, fs.ErrPermission) {
			locator := core.Locator{SourceID: a.sourceID, Path: directory}
			if utf8.ValidString(directory) && core.Valid(core.LocatorSchema, locator.JSON()) && !yield(core.SourceItem{Locator: locator, Unlisted: core.ReasonPermissionDenied}) {
				return errStopped
			}
			return nil
		}
		// One that went away while the tree was walked is not there.
		if directory != "" && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		path := entry.Name()
		if directory != "" {
			path = directory + "/" + entry.Name()
		}
		isDirectory := entry.IsDir()
		// A symbolic link is neither a directory nor a regular file here, so links stop here.
		if (!isDirectory && !entry.Type().IsRegular()) || a.isIgnored(path, isDirectory) {
			continue
		}
		if isDirectory {
			if err := a.walk(ctx, base, path, yield); err != nil {
				return err
			}
			continue
		}
		// A name the index cannot hold (a backslash, a control character, bytes that are not
		// UTF-8) is not listed.
		locator := core.Locator{SourceID: a.sourceID, Path: path}
		if !utf8.ValidString(path) || !core.Valid(core.LocatorSchema, locator.JSON()) {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			// Gone since the directory was read.
			continue
		}
		if err != nil {
			return err
		}
		if !yield(core.SourceItem{Locator: locator, Revision: a.revision, SizeBytes: info.Size(), ContentTag: TagOf(info, a.now()), Written: WrittenOf(info)}) {
			return errStopped
		}
	}
	return nil
}

// Discover lists every regular file beneath the root that is not ignored, in code-unit order
// of its path segments.
func (a *Adapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	base, err := a.resolvedRoot()
	if err != nil {
		return whyNot(err)
	}
	if err := a.walk(ctx, base, "", yield); err != nil && err != errStopped {
		return whyNot(err)
	}
	return nil
}

// whyNot names the reason a tree could not be listed, where there is a name for it. The error
// of the system is not passed on: it holds a path of the machine.
func whyNot(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, fs.ErrPermission):
		return &core.SourceError{Reason: core.ReasonPermissionDenied}
	case errors.Is(err, fs.ErrNotExist):
		return &core.SourceError{Reason: core.ReasonNotFound}
	}
	return errors.New("the tree could not be listed")
}

var (
	denied   = core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	notFound = core.SourceFetchResult{Reason: core.ReasonNotFound}
)

// Fetch returns the text of a file, or the lines of it a locator names.
func (a *Adapter) Fetch(ctx context.Context, locator core.Locator, maxBytes int) (core.SourceFetchResult, error) {
	// A locator can come from an index file, so it is checked again here.
	if !utf8.ValidString(locator.Path) || !core.Valid(core.LocatorSchema, locator.JSON()) || locator.SourceID != a.sourceID {
		return denied, nil
	}
	if a.isIgnored(locator.Path, false) {
		return denied, nil
	}
	base, err := a.resolvedRoot()
	if err != nil {
		return denied, nil
	}

	// The path is walked one segment at a time, each opened beneath the one before. A segment
	// must be listed under exactly this name, must not be a link, and what is opened must be
	// the very directory that was looked at: a directory swapped for a link in between is
	// refused. Nothing here relies on what an earlier call saw.
	current, err := os.OpenRoot(base)
	if err != nil {
		return denied, nil
	}
	defer func() { current.Close() }()
	missing := func(name string) core.SourceFetchResult {
		// Not there, or there under another spelling.
		if _, err := current.Lstat(name); err == nil {
			return denied
		}
		return notFound
	}
	segments := strings.Split(locator.Path, "/")
	directory := ""
	for _, name := range segments[:len(segments)-1] {
		if !a.spelled(directory, current, name) {
			return missing(name), nil
		}
		seen, err := current.Lstat(name)
		switch {
		case err != nil:
			return notFound, nil
		case seen.Mode()&fs.ModeSymlink != 0:
			return denied, nil
		case !seen.IsDir():
			return notFound, nil
		}
		next, err := current.OpenRoot(name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return notFound, nil
			}
			return denied, nil
		}
		opened, err := next.Stat(".")
		if err != nil || !os.SameFile(seen, opened) {
			next.Close()
			return denied, nil
		}
		current.Close()
		current = next
		if directory == "" {
			directory = name
		} else {
			directory += "/" + name
		}
	}
	name := segments[len(segments)-1]
	if !a.spelled(directory, current, name) {
		return missing(name), nil
	}
	seen, err := current.Lstat(name)
	switch {
	case err != nil:
		return notFound, nil
	case !seen.Mode().IsRegular():
		// A link, a directory, a device or a pipe.
		return denied, nil
	}
	// Not through a link, whatever happened since the look. Not blocking, in case what is
	// there now is a pipe.
	handle, err := current.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return notFound, nil
		}
		return denied, nil
	}
	defer handle.Close()
	info, err := handle.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(seen, info) {
		return denied, nil
	}
	// A line range is small even when its file is not, so only a whole document is held to the
	// caller's limit here. Core measures the returned text either way.
	if info.Size() > a.maxFileBytes || (locator.Lines == nil && info.Size() > int64(maxBytes)) {
		return core.SourceFetchResult{}, ErrSizeLimit
	}
	if err := ctx.Err(); err != nil {
		return core.SourceFetchResult{}, err
	}
	data, err := io.ReadAll(io.LimitReader(handle, a.maxFileBytes+1))
	if err != nil {
		return denied, nil
	}
	if int64(len(data)) > a.maxFileBytes {
		return core.SourceFetchResult{}, ErrSizeLimit
	}
	text := jstext.DecodeUTF8(data)
	return core.SourceFetchResult{OK: true, Text: core.SelectLines(text, locator.Lines), Revision: a.revision}, nil
}

var _ core.SourceAdapter = (*Adapter)(nil)
