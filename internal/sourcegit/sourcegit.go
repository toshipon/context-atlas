// Package sourcegit is a Git working tree as a source: files with the revision they are at,
// what changed since a commit, and commit messages as documents.
package sourcegit

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/sourcefs"
)

// CommitMediaType marks a commit message, listed as a document of its own. A source gives a
// media type only to what is not a file of its tree, so that nothing takes it for one.
const CommitMediaType = "text/x-git-commit-message"

// Where a commit message is addressed. Git itself never tracks a path under `.git/`.
const commitPrefix = ".git/commit/"

// NotAFilePrefix is the prefix of locators that name something of the repository that is not a
// file of its tree. A view that links locators to files must leave them out.
const NotAFilePrefix = ".git/"

var (
	commitPath = regexp.MustCompile(`^\.git/commit/([0-9a-f]{40,64})$`)
	revision   = regexp.MustCompile(`^([0-9a-f]{40,64})(?:\+dirty)?$`)
	version    = regexp.MustCompile(`(\d+)\.(\d+)`)
	// The driver of a `filter.<driver>.<key>` setting. A driver's name may hold dots and line
	// breaks.
	filterKey = regexp.MustCompile(`(?s)^filter\.(.+)\.[^.]+$`)
)

// The revision of a repository that has no commit yet.
const uncommitted = "uncommitted"

type setting struct{ key, value string }

// Settings through which a repository's own configuration could make Git run a program, each
// set to something harmless. A repository handed over as an archive carries its `.git/config`,
// so that file is input like any other.
var fixedSettings = []setting{
	{"core.fsmonitor", "false"},
	{"core.hooksPath", "/dev/null"},
	{"core.pager", "cat"},
	{"log.showSignature", "false"},
	{"diff.external", ""},
	{"diff.ignoreSubmodules", "all"},
	{"submodule.recurse", "false"},
	// Nothing here talks to a remote. A repository can make Git do so on its own (see
	// noRemote), and then these would name programs too.
	{"protocol.allow", "never"},
	{"core.sshCommand", "false"},
	{"core.askPass", ""},
	{"credential.helper", ""},
}

// noRemote keeps Git from reaching a remote, whatever the repository's configuration says. A
// repository can declare itself a partial clone: Git then fetches any object it lacks from the
// "promisor" remote the moment a command needs it, and a remote's address can be a command
// line (`ext::`), or a scheme whose helper program Git looks up by name. The first variable
// switches that fetching off (Git 2.45 and later). The second allows no transport at all, on
// every version, and unlike the settings above it cannot be outvoted by a more specific
// `protocol.<name>.allow` in the repository. The rest keep Git from asking for a password
// through a program.
var noRemote = []string{
	"GIT_NO_LAZY_FETCH=1",
	"GIT_ALLOW_PROTOCOL=",
	"GIT_ASKPASS=",
	"SSH_ASKPASS=",
}

const (
	commandTimeout = 30 * time.Second
	maxOutputBytes = 64 * 1024 * 1024
	defaultCommits = 200
	maxCommits     = 5000
)

// Options configures a Git source.
type Options struct {
	SourceID string
	// A directory inside a working tree. Local configuration; never stored in an index.
	Root string
	// Patterns to skip, in addition to what Git ignores and to sourcefs.DefaultIgnore.
	Ignore []string
	// Lists and reads the variable files of Terraform (`*.tfvars`), which no source does
	// unless it is told to (sourcefs.IgnoreOf).
	VariableFiles bool
	// Zero means 1 MiB.
	MaxFileBytes int
	// How many of the most recent commit messages are listed. Nil means 200; 0 lists none.
	Commits *int
	// The clock, for tests. Nil means the clock of the machine.
	Now func() time.Time
}

// CommitLabel returns `commit 1a2b3c4` for an item that is a commit message.
func CommitLabel(item core.SourceItem) (string, bool) {
	found := commitPath.FindStringSubmatch(item.Locator.Path)
	if item.MediaType != CommitMediaType || found == nil {
		return "", false
	}
	return "commit " + found[1][:7], true
}

var (
	denied   = core.SourceFetchResult{Reason: core.ReasonPermissionDenied}
	notFound = core.SourceFetchResult{Reason: core.ReasonNotFound}
)

// ErrSizeLimit is returned by Fetch for a commit message that is larger than it may read.
var ErrSizeLimit = errors.New("the commit message exceeds the size limit")

type state struct {
	head string
	// Paths that differ from HEAD: modified, added, deleted or untracked.
	dirty map[string]string
	// The paths of dirty, in the order Git reported them.
	order []string
}

// Adapter is read-only access to a Git working tree.
//
//   - Files are read from the working tree, through the filesystem adapter and under its
//     rules: contained in the root, no symbolic links, nothing on the ignore list. What Git
//     ignores is not listed either.
//   - A file's revision is the commit of HEAD, with `+dirty` when the file differs from it.
//   - Commit messages are listed as documents, so that a message can be cited as evidence.
//     Only the message is read, never the author, and only for commits that HEAD contains and
//     that touch the root.
//   - DetectChanges reports what differs from an earlier commit, committed or not.
//
// It runs `git` with fixed arguments and never through a shell. Settings through which a
// repository's own configuration could make Git run a program are overridden, filter drivers
// included; Git may reach no remote, so a repository cannot have it fetch through a program
// either; and Git is told to take no locks. Reading a repository runs nothing it names and
// changes nothing in it. Submodules are not entered. Git 2.31 or later is needed.
type Adapter struct {
	sourceID     string
	root         string
	maxFileBytes int
	commits      int
	now          func() time.Time
	isIgnored    func(path string, isDirectory bool) bool
	files        *sourcefs.Adapter

	prepare     sync.Once
	settings    []setting
	settingsErr error

	load     sync.Once
	state    state
	stateErr error
}

// New returns a Git source, or an error for options it cannot honour.
func New(options Options) (*Adapter, error) {
	files, err := sourcefs.New(sourcefs.Options{SourceID: options.SourceID, Root: options.Root, Ignore: options.Ignore, VariableFiles: options.VariableFiles, MaxFileBytes: options.MaxFileBytes})
	if err != nil {
		return nil, err
	}
	commits := defaultCommits
	if options.Commits != nil {
		commits = *options.Commits
	}
	if commits < 0 || commits > maxCommits {
		return nil, errors.New("the number of commits is out of range")
	}
	maxFileBytes := options.MaxFileBytes
	if maxFileBytes == 0 {
		maxFileBytes = 1024 * 1024
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Adapter{
		now:          now,
		sourceID:     options.SourceID,
		root:         options.Root,
		maxFileBytes: maxFileBytes,
		commits:      commits,
		isIgnored:    sourcefs.NewIgnoreMatcher(append(sourcefs.IgnoreOf(options.VariableFiles), options.Ignore...)),
		files:        files,
	}, nil
}

// AdapterID returns "git".
func (a *Adapter) AdapterID() string { return "git" }

// Capabilities reports that this adapter stays on the machine and can say what changed.
func (a *Adapter) Capabilities() core.SourceCapabilities {
	return core.SourceCapabilities{DetectChanges: true}
}

type gitFailure struct {
	exitCode int
	stdout   string
}

func (*gitFailure) Error() string { return "git failed" }

// execute runs Git with the given settings forced. They are passed in the environment, where
// a key is taken exactly as it is, and from where they reach any Git that Git itself starts.
func (a *Adapter) execute(ctx context.Context, args []string, settings []setting) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-C", a.root}, args...)...)
	environment := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	environment = append(environment, noRemote...)
	environment = append(environment, "GIT_CONFIG_COUNT="+strconv.Itoa(len(settings)))
	for position, forced := range settings {
		environment = append(environment,
			"GIT_CONFIG_KEY_"+strconv.Itoa(position)+"="+forced.key,
			"GIT_CONFIG_VALUE_"+strconv.Itoa(position)+"="+forced.value)
	}
	command.Env = environment
	output, err := command.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := command.Start(); err != nil {
		return "", err
	}
	var stdout bytes.Buffer
	_, readErr := io.Copy(&stdout, io.LimitReader(output, maxOutputBytes+1))
	if stdout.Len() > maxOutputBytes {
		cancel()
		_ = command.Wait()
		return "", errors.New("git printed more than this adapter reads")
	}
	waitErr := command.Wait()
	text := jstext.BufferToString(stdout.Bytes())
	if waitErr != nil || readErr != nil {
		failure := &gitFailure{exitCode: -1, stdout: text}
		var exit *exec.ExitError
		if errors.As(waitErr, &exit) {
			failure.exitCode = exit.ExitCode()
		}
		return "", failure
	}
	return text, nil
}

// fields splits NUL-separated output, as `-z` gives it.
func fields(output string) []string {
	var out []string
	for _, field := range strings.Split(output, "\x00") {
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

// forcedSettings returns the fixed settings, plus an empty command for every filter driver
// that any configuration defines. Comparing a file with the index runs its `clean` filter, and
// a filter is a command line, so every driver is emptied before anything is compared. A file
// under a filter may then be reported as changed when it is not; that is the price of running
// nothing.
func (a *Adapter) forcedSettings() ([]setting, error) {
	a.prepare.Do(func() {
		// Asked once and remembered, so not under the deadline of whoever asked first.
		ctx := context.Background()
		// Configuration in the environment needs Git 2.31. An older Git would ignore it, and
		// with it every protection here, so it is refused.
		printed, err := a.execute(ctx, []string{"--version"}, nil)
		if err != nil {
			a.settingsErr = err
			return
		}
		major, minor := 0, 0
		if found := version.FindStringSubmatch(printed); found != nil {
			major, _ = strconv.Atoi(found[1])
			minor, _ = strconv.Atoi(found[2])
		}
		if major < 2 || (major == 2 && minor < 31) {
			a.settingsErr = errors.New("git 2.31 or later is needed")
			return
		}
		// Reading configuration runs nothing. Git exits with 1 and prints nothing when no key
		// matches. Any other failure means the drivers are not known, and then nothing may be
		// compared: the adapter refuses the repository instead of going on unprotected.
		listed, err := a.execute(ctx, []string{"config", "--includes", "-z", "--name-only", "--get-regexp", `^filter\.`}, nil)
		if err != nil {
			var failure *gitFailure
			if !errors.As(err, &failure) || failure.exitCode != 1 || failure.stdout != "" {
				a.settingsErr = errors.New("the configuration of the repository could not be read")
				return
			}
		}
		settings := append([]setting{}, fixedSettings...)
		seen := map[string]bool{}
		for _, key := range fields(listed) {
			found := filterKey.FindStringSubmatch(jstext.Trim(key))
			if found == nil || seen[found[1]] {
				continue
			}
			seen[found[1]] = true
			driver := found[1]
			settings = append(settings,
				setting{"filter." + driver + ".clean", ""},
				setting{"filter." + driver + ".smudge", ""},
				setting{"filter." + driver + ".process", ""},
				setting{"filter." + driver + ".required", "false"})
		}
		a.settings = settings
	})
	return a.settings, a.settingsErr
}

func (a *Adapter) git(ctx context.Context, args ...string) (string, error) {
	settings, err := a.forcedSettings()
	if err != nil {
		return "", err
	}
	return a.execute(ctx, args, settings)
}

// current returns HEAD and the uncommitted changes, read once for the life of the adapter.
func (a *Adapter) current() (state, error) {
	a.load.Do(func() {
		// Read once and remembered, so not under the deadline of whoever asked first.
		ctx := context.Background()
		head := uncommitted
		if printed, err := a.git(ctx, "rev-parse", "--verify", "--quiet", "HEAD"); err == nil {
			head = jstext.Trim(printed)
		} else if _, err := a.git(ctx, "rev-parse", "--is-inside-work-tree"); err != nil {
			// No commit yet is fine. Not a repository at all is not.
			a.stateErr = err
			return
		}
		// `XY path`, with the path relative to the top of the repository.
		status, err := a.git(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--ignore-submodules=all", ".")
		if err != nil {
			a.stateErr = err
			return
		}
		printed, err := a.git(ctx, "rev-parse", "--show-prefix")
		if err != nil {
			a.stateErr = err
			return
		}
		prefix := jstext.Trim(printed)
		dirty := map[string]string{}
		var order []string
		for _, entry := range fields(status) {
			if len(entry) < 3 {
				continue
			}
			code, path := entry[:2], entry[3:]
			if !strings.HasPrefix(path, prefix) {
				continue
			}
			change := "modified"
			if code == "??" || strings.Contains(code, "A") {
				change = "added"
			} else if strings.Contains(code, "D") {
				change = "removed"
			}
			path = path[len(prefix):]
			if _, known := dirty[path]; !known {
				order = append(order, path)
			}
			dirty[path] = change
		}
		a.state = state{head: head, dirty: dirty, order: order}
	})
	return a.state, a.stateErr
}

func (s state) revisionOf(path string) string {
	if _, dirty := s.dirty[path]; dirty && s.head != uncommitted {
		return s.head + "+dirty"
	}
	return s.head
}

func (a *Adapter) locator(path string) (core.Locator, bool) {
	locator := core.Locator{SourceID: a.sourceID, Path: path}
	return locator, utf8.ValidString(path) && core.Valid(core.LocatorSchema, locator.JSON())
}

// Discover lists the files Git tracks or does not ignore, then the commit messages.
func (a *Adapter) Discover(ctx context.Context, yield func(core.SourceItem) bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := a.current()
	if err != nil {
		return err
	}
	listed, err := a.git(ctx, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	paths := fields(listed)
	// Code-unit order, so that listing does not depend on the machine's locale.
	sort.SliceStable(paths, func(i, j int) bool { return jstext.Less(paths[i], paths[j]) })
	previous := ""
	for position, path := range paths {
		if position > 0 && path == previous {
			continue
		}
		previous = path
		if err := ctx.Err(); err != nil {
			return err
		}
		locator, valid := a.locator(path)
		if !valid || a.isIgnored(path, false) {
			continue
		}
		info, err := os.Lstat(filepath.Join(a.root, filepath.FromSlash(path)))
		// A link is tracked as a link; what it points at is not part of this source.
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		// The revision of a file is the commit of HEAD and moves with every commit. Its tag is
		// that of the file in the working tree, and stays while the file does.
		if !yield(core.SourceItem{Locator: locator, Revision: current.revisionOf(path), SizeBytes: info.Size(), ContentTag: sourcefs.TagOf(info, a.now()), Written: sourcefs.WrittenOf(info)}) {
			return nil
		}
	}

	if a.commits == 0 || current.head == uncommitted {
		return nil
	}
	// Only commits that touch the root: a source confined to a directory does not read the
	// history of the rest of the repository.
	log, err := a.git(ctx, "log", "--max-count="+strconv.Itoa(a.commits), "--no-show-signature", "--format=%H", "--", ".")
	if err != nil {
		return err
	}
	for _, sha := range strings.Split(log, "\n") {
		path := commitPrefix + sha
		if !commitPath.MatchString(path) {
			continue
		}
		// A commit is named by what it holds, so its ID says what its message is.
		if !yield(core.SourceItem{Locator: core.Locator{SourceID: a.sourceID, Path: path}, Revision: sha, MediaType: CommitMediaType, SizeBytes: -1, ContentTag: sha}) {
			return nil
		}
	}
	return nil
}

var trailingLineBreaks = regexp.MustCompile(`\n+$`)

// Fetch returns the text of a file of the working tree, or the message of a commit.
func (a *Adapter) Fetch(ctx context.Context, locator core.Locator, maxBytes int) (core.SourceFetchResult, error) {
	if !utf8.ValidString(locator.Path) || !core.Valid(core.LocatorSchema, locator.JSON()) || locator.SourceID != a.sourceID {
		return denied, nil
	}
	path := locator.Path

	if path == ".git" || strings.HasPrefix(path, ".git/") {
		// The one thing under `.git` that is readable: the message of a commit, by its full ID.
		found := commitPath.FindStringSubmatch(path)
		if found == nil {
			return denied, nil
		}
		sha := found[1]
		// Only a commit this adapter would list: one that HEAD contains and that touches the
		// root. Anything else in the object store is not this source's to read.
		if _, err := a.git(ctx, "merge-base", "--is-ancestor", sha, "HEAD"); err != nil {
			return notFound, nil
		}
		nearest, err := a.git(ctx, "rev-list", "--max-count=1", sha, "--", ".")
		if err != nil || jstext.Trim(nearest) != sha {
			return notFound, nil
		}
		message, err := a.git(ctx, "show", "--no-patch", "--no-notes", "--no-show-signature", "--format=%B", sha+"^{commit}")
		if err != nil {
			return notFound, nil
		}
		// `%B` is followed by a line break of Git's own; the message ends with one of its own.
		text := trailingLineBreaks.ReplaceAllString(message, "") + "\n"
		if len(text) > a.maxFileBytes {
			return core.SourceFetchResult{}, ErrSizeLimit
		}
		return core.SourceFetchResult{OK: true, Text: core.SelectLines(text, locator.Lines), Revision: sha}, nil
	}

	result, err := a.files.Fetch(ctx, locator, maxBytes)
	if err != nil || !result.OK {
		return result, err
	}
	current, err := a.current()
	if err != nil {
		return core.SourceFetchResult{}, err
	}
	result.Revision = current.revisionOf(path)
	return result, nil
}

// DetectChanges reports what differs from an earlier commit, committed or not, ordered by
// path.
func (a *Adapter) DetectChanges(ctx context.Context, sinceRevision string) ([]core.SourceChange, error) {
	found := revision.FindStringSubmatch(sinceRevision)
	if found == nil {
		return nil, errors.New("not a revision this adapter gave out")
	}
	since := found[1]
	current, err := a.current()
	if err != nil {
		return nil, err
	}
	changes := map[string]core.SourceChange{}
	record := func(path, change, revision string) {
		if locator, valid := a.locator(path); valid && !a.isIgnored(path, false) {
			changes[path] = core.SourceChange{Locator: locator, Change: change, Revision: revision}
		}
	}

	// `status\0path\0` pairs, relative to the root.
	printed, err := a.git(ctx, "diff", "--name-status", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all", "--relative", since, "HEAD", "--", ".")
	if err != nil {
		return nil, err
	}
	diff := fields(printed)
	for position := 0; position+1 < len(diff); position += 2 {
		change := "modified"
		if strings.HasPrefix(diff[position], "A") {
			change = "added"
		} else if strings.HasPrefix(diff[position], "D") {
			change = "removed"
		}
		record(diff[position+1], change, current.head)
	}
	// What is not committed yet overrides: it is the state a reader will find.
	for _, path := range current.order {
		change := current.dirty[path]
		if committed, known := changes[path]; known && committed.Change == "added" && change != "removed" {
			change = "added"
		}
		record(path, change, current.head+"+dirty")
	}
	out := make([]core.SourceChange, 0, len(changes))
	for _, change := range changes {
		out = append(out, change)
	}
	sort.Slice(out, func(i, j int) bool { return jstext.Less(out[i].Locator.Path, out[j].Locator.Path) })
	return out, nil
}

var (
	_ core.SourceAdapter  = (*Adapter)(nil)
	_ core.ChangeDetector = (*Adapter)(nil)
)
