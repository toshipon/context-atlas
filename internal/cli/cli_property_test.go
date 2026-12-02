package cli

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/paritytest"
)

// M7 through the command line, on real directories and real repositories: two copies of one
// project are changed alike, step by step. In one, `atlas index` updates; in the other it
// always rebuilds in full. After every step the two index files are the same bytes.
//
// The clock by which a source judges the age of a file is the test's, and so is the time each
// file is written at: sometimes every file counts as settled and is taken for unchanged by its
// size and time, sometimes none does and every file is read.

type twins struct {
	t       *testing.T
	random  *rand.Rand
	updated *testProject
	full    *testProject
	corpus  []map[string]string
	files   map[string]string
	git     bool
	// Counts writes and commits, so that each has a time of its own.
	ticks int
}

var writtenFrom = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func (w *twins) both(do func(p *testProject)) {
	do(w.updated)
	do(w.full)
}

func (w *twins) write(path, text string) {
	w.files[path] = text
	w.ticks++
	when := writtenFrom.Add(time.Duration(w.ticks) * time.Minute)
	w.both(func(p *testProject) {
		p.write(path, text)
		if err := os.Chtimes(filepath.Join(p.directory, filepath.FromSlash(path)), when, when); err != nil {
			w.t.Fatal(err)
		}
	})
}

func (w *twins) remove(path string) {
	delete(w.files, path)
	w.both(func(p *testProject) { os.Remove(filepath.Join(p.directory, filepath.FromSlash(path))) })
}

func (w *twins) run(args ...string) {
	w.ticks++
	date := writtenFrom.Add(time.Duration(w.ticks) * time.Minute).Format(time.RFC3339)
	w.both(func(p *testProject) {
		command := exec.Command("git", args...)
		command.Dir = p.directory
		command.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Fixture Author", "GIT_AUTHOR_EMAIL=author@example.invalid",
			"GIT_COMMITTER_NAME=Fixture Author", "GIT_COMMITTER_EMAIL=author@example.invalid",
			"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date, "LC_ALL=C", "TZ=UTC",
		}
		if out, err := command.CombinedOutput(); err != nil {
			w.t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	})
}

func (w *twins) pick() string {
	paths := make([]string, 0, len(w.files))
	for path := range w.files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return ""
	}
	return paths[w.random.Intn(len(paths))]
}

var namedInChanges = []string{"aws_db_instance.orders", "REQ-001", "ADR 2", "infra/main.tf", "docs/requirements.md", "packages/web/src/main.ts"}

// change does one thing to both copies and says what.
func (w *twins) change() string {
	other := w.corpus[w.random.Intn(len(w.corpus))]
	paths := make([]string, 0, len(other))
	for path := range other {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	choices := 9
	if w.git {
		choices = 11
	}
	switch w.random.Intn(choices) {
	case 0:
		return "nothing"
	case 1, 2:
		if len(paths) > 0 {
			path := paths[w.random.Intn(len(paths))]
			w.write(path, other[path])
			return "a file as another project has it"
		}
	case 3:
		if path := w.pick(); path != "" {
			w.remove(path)
			return "a file removed"
		}
	case 4, 5:
		if path := w.pick(); path != "" {
			w.write(path, w.files[path]+"See "+namedInChanges[w.random.Intn(len(namedInChanges))]+".\n")
			return "a line that names something added"
		}
	case 6, 7:
		// The change a size does not show.
		if path := w.pick(); path != "" {
			text := []byte(w.files[path])
			var letters []int
			for position, c := range text {
				if c >= 'a' && c <= 'y' {
					letters = append(letters, position)
				}
			}
			if len(letters) > 0 {
				text[letters[w.random.Intn(len(letters))]]++
				w.write(path, string(text))
				return "a letter changed, the size the same"
			}
		}
	case 8:
		if from := w.pick(); from != "" {
			to := "moved/" + from
			text := w.files[from]
			w.remove(from)
			w.write(to, text)
			return "a file moved"
		}
	case 9, 10:
		w.run("add", "-A")
		w.run("commit", "-q", "--allow-empty", "-m", fmt.Sprintf("Change %d\n\nTouches %s.", w.ticks, namedInChanges[w.random.Intn(len(namedInChanges))]))
		return "a commit"
	}
	return "nothing"
}

func TestAnUpdateEqualsAFullRebuildOnDirectoriesAndRepositories(t *testing.T) {
	var corpus []map[string]string
	for _, input := range paritytest.Load(t, "domains.json", "projects").Inputs() {
		files := map[string]string{}
		path := "README.md"
		for _, line := range strings.Split(input, "\n") {
			if rest, ok := strings.CutPrefix(line, "@@ "); ok {
				path = rest
				continue
			}
			files[path] += line + "\n"
		}
		corpus = append(corpus, files)
	}
	_, lookErr := exec.LookPath("git")

	for _, kind := range []struct {
		adapter          string
		sequences, steps int
	}{{adapterFiles, 6, 10}, {adapterGit, 4, 8}} {
		if kind.adapter == adapterGit && lookErr != nil {
			t.Log("git is not installed; the repositories are left out")
			continue
		}
		compared, updates, reused, kinds := 0, 0, 0, map[string]bool{}
		for sequence := 0; sequence < kind.sequences; sequence++ {
			random := rand.New(rand.NewSource(int64(1000*len(kind.adapter) + sequence)))
			config := `{"version":1,"sources":[{"id":"src:project","adapter":"` + kind.adapter + `","description":"Project files"}]}`
			w := &twins{
				t: t, random: random, corpus: corpus, files: map[string]string{}, git: kind.adapter == adapterGit,
				updated: newProject(t, config), full: newProject(t, config),
			}
			// The index directory ignores itself, as `atlas init` makes it: what is in it differs
			// between the two copies and must not be committed.
			w.both(func(p *testProject) {
				p.catalog = BuiltInDomains
				p.write(".atlas/.gitignore", "*\n")
			})
			if w.git {
				w.run("init", "-q", "-b", "main")
			}
			start := corpus[random.Intn(len(corpus))]
			paths := make([]string, 0, len(start))
			for path := range start {
				paths = append(paths, path)
			}
			sort.Strings(paths)
			for _, path := range paths {
				w.write(path, start[path])
			}
			if w.git {
				w.run("add", "-A")
				w.run("commit", "-q", "--allow-empty", "-m", "Start")
			}
			for step := 0; step < kind.steps; step++ {
				what := "the first index"
				if step > 0 {
					what = w.change()
				}
				kinds[what] = true
				// Either every file counts as settled, or none does.
				clock := func() time.Time { return time.Unix(0, 0) }
				if random.Intn(3) > 0 {
					clock = func() time.Time { return writtenFrom.AddDate(1, 0, 0) }
				}
				now := fmt.Sprintf("2026-06-%02dT%02d:00:00Z", 1+sequence, step)
				w.both(func(p *testProject) { p.now, p.clock = now, clock })
				got := w.updated.index()
				w.full.index("--full")
				compared++
				if got.mode == "incremental" {
					updates++
				}
				reused += got.reused
				if w.updated.read(".atlas/atlas-index.json") != w.full.read(".atlas/atlas-index.json") {
					t.Fatalf("%s, sequence %d, step %d (%s): the updated index is not the one a full rebuild writes", kind.adapter, sequence, step, what)
				}
			}
		}
		if compared != kind.sequences*kind.steps || updates != compared-kind.sequences || reused == 0 || len(kinds) < 6 {
			t.Errorf("%s: %d comparisons, %d updates, %d documents used again, %d kinds of change", kind.adapter, compared, updates, reused, len(kinds))
		}
		t.Logf("M7, %s: %d of %d updated indexes equal a full rebuild (%d sequences of %d steps)", kind.adapter, compared, compared, kind.sequences, kind.steps)
	}
}
