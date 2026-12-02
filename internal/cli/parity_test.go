package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

// The scenarios were recorded from the TypeScript command line, which is gone (ADR 0010). When
// the output of the command line is changed on purpose, `go test ./internal/cli -run
// TestCommandLineEqualsTheReference -accept` records what it prints now in its place. Read the
// diff of testdata/parity/cli before committing it: every line of it is a change of behaviour.
var accept = flag.Bool("accept", false, "record what the command line prints now as the reference")

// One step of a recorded scenario (tools/parity/generate-cli.ts at 0bfaffe wrote them).
type step struct {
	Kind string `json:"kind"`
	// copy
	From string `json:"from"`
	// write, remove
	Path string `json:"path"`
	Text string `json:"text"`
	// git
	Args []string `json:"args"`
	Date string   `json:"date"`
	// atlas
	Argv         []string `json:"argv"`
	Now          string   `json:"now"`
	ExitCode     int      `json:"exitCode"`
	Stdout       *string  `json:"stdout"`
	StdoutSha256 string   `json:"stdoutSha256"`
	Stderr       string   `json:"stderr"`
	IndexSha256  string   `json:"indexSha256"`
	// The explorer file the step wrote, and the SHA-256 of what it holds.
	Written *struct {
		Path   string `json:"path"`
		Sha256 string `json:"sha256"`
	} `json:"written"`
}

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(from, path)
		target := filepath.Join(to, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The reference said which Node it ran on. This implementation says which Go it was built
// with (ADR 0010, section 7). Nothing else in the output may differ.
var runtimeOfReference = regexp.MustCompile(`(?:Node|Go) \d+\.\d+(?:\.\d+)?`)

func withThisRuntime(text string) string {
	return runtimeOfReference.ReplaceAllString(text, "Go "+strings.TrimPrefix(runtime.Version(), "go"))
}

// recordOf is what a step of a scenario records about one run of the command line: the exit
// code, what was printed (or its SHA-256, where the scenario keeps only that), and the SHA-256
// of the file the command wrote.
func recordOf(s step, project string, exitCode int, stdout, stderr string) jsonx.Object {
	record := jsonx.Object{{Key: "exitCode", Value: exitCode}}
	if s.Stdout != nil {
		record = append(record, jsonx.Member{Key: "stdout", Value: stdout})
	} else {
		record = append(record, jsonx.Member{Key: "stdoutSha256", Value: hashOf(stdout)})
	}
	record = append(record, jsonx.Member{Key: "stderr", Value: stderr})
	if exitCode != 0 || len(s.Argv) == 0 {
		return record
	}
	hashed := func(path string) (string, bool) {
		written, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(path)))
		return hashOf(string(written)), err == nil
	}
	switch s.Argv[0] {
	case "index":
		if hash, found := hashed(".atlas/atlas-index.json"); found {
			record = append(record, jsonx.Member{Key: "indexSha256", Value: hash})
		}
	case "explore", "export":
		path := ".atlas/explorer.html"
		if s.Argv[0] == "export" {
			path = ""
			for i, argument := range s.Argv[:len(s.Argv)-1] {
				if argument == "--out" {
					path = s.Argv[i+1]
					break
				}
			}
		}
		// A command that only printed its help wrote nothing.
		if hash, found := hashed(path); found && path != "" {
			record = append(record, jsonx.Member{Key: "written", Value: jsonx.Object{{Key: "path", Value: path}, {Key: "sha256", Value: hash}}})
		}
	}
	return record
}

// writeAccepted writes a scenario again with what its steps printed this time. Everything else
// of the file stays as it is, in the form it was written in.
func writeAccepted(t *testing.T, file, text string, accepted map[int]jsonx.Object) {
	t.Helper()
	parsed, err := jsonx.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	steps := parsed.([]any)
	for position, record := range accepted {
		recorded := map[string]bool{"exitCode": true, "stdout": true, "stdoutSha256": true, "stderr": true, "indexSha256": true, "written": true}
		kept := jsonx.Object{}
		for _, member := range steps[position].(jsonx.Object) {
			if !recorded[member.Key] {
				kept = append(kept, member)
			}
		}
		steps[position] = append(kept, record...)
	}
	if err := os.WriteFile(file, []byte(jsonx.Stringify(steps, 1)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func firstDifference(got, want string) string {
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		g, w := "<nothing>", "<nothing>"
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			return fmt.Sprintf("line %d:\n   got: %.300s\n  want: %.300s", i+1, g, w)
		}
	}
	return "no difference"
}

// Replays what was done to the reference implementation and compares what this one prints,
// byte for byte: exit code, standard output, standard error, and the index after every
// `atlas index`.
func TestCommandLineEqualsTheReference(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// The scenarios were recorded with whatever Git configuration the machine had; nothing in
	// them depends on it. Here it is switched off, so that the test says the same everywhere.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)

	directory := filepath.Join(paritytest.Root(), "testdata", "parity", "cli")
	files, err := filepath.Glob(filepath.Join(directory, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	scenarios := 0
	for _, file := range files {
		if strings.HasSuffix(file, ".atlas-index.json") {
			continue
		}
		scenarios++
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var steps []step
			if err := json.Unmarshal(data, &steps); err != nil {
				t.Fatal(err)
			}
			project, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			home := t.TempDir()
			actual := os.Getenv("PARITY_ACTUAL")
			invocations, different := 0, 0
			// What each step printed, by its position, when the output is being recorded.
			accepted := map[int]jsonx.Object{}
			for position, s := range steps {
				switch s.Kind {
				case "copy", "write", "remove", "git":
					applyStep(t, project, s)
				case "atlas":
					invocations++
					var stdout, stderr strings.Builder
					exitCode := Main(s.Argv, parityIO(project, home, s, &stdout, &stderr, ""))
					if actual != "" {
						out := filepath.Join(actual, name, fmt.Sprintf("%04d.txt", invocations))
						_ = os.MkdirAll(filepath.Dir(out), 0o755)
						_ = os.WriteFile(out, []byte(fmt.Sprintf("$ atlas %s\n[exit %d]\n%s%s", strings.Join(s.Argv, " "), exitCode, stdout.String(), stderr.String())), 0o644)
					}
					var problems []string
					if exitCode != s.ExitCode {
						problems = append(problems, fmt.Sprintf("exit code %d, want %d", exitCode, s.ExitCode))
					}
					if want := withThisRuntime(s.Stderr); stderr.String() != want {
						problems = append(problems, "standard error differs, "+firstDifference(stderr.String(), want))
					}
					if s.Stdout != nil {
						if want := withThisRuntime(*s.Stdout); stdout.String() != want {
							problems = append(problems, "standard output differs, "+firstDifference(stdout.String(), want))
						}
					} else if hashOf(stdout.String()) != s.StdoutSha256 {
						problems = append(problems, "standard output differs (only its SHA-256 is recorded)")
					}
					if s.IndexSha256 != "" {
						index, err := os.ReadFile(filepath.Join(project, ".atlas", "atlas-index.json"))
						if err != nil || hashOf(string(index)) != s.IndexSha256 {
							problems = append(problems, "the index written differs")
						}
					}
					if s.Written != nil {
						written, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(s.Written.Path)))
						if err != nil || hashOf(string(written)) != s.Written.Sha256 {
							problems = append(problems, "the file written, "+s.Written.Path+", differs")
						}
					}
					if *accept {
						// Only a step that differs is recorded again, so that the diff of the records
						// is the change of behaviour and nothing else: a step that is equal but for
						// the runtime it names stays as the reference wrote it.
						if len(problems) > 0 {
							accepted[position] = recordOf(s, project, exitCode, stdout.String(), stderr.String())
						}
						continue
					}
					if len(problems) > 0 {
						different++
						if different <= 5 {
							t.Errorf("step %d, atlas %q:\n  %s", position, s.Argv, strings.Join(problems, "\n  "))
						}
					}
				default:
					t.Fatalf("step %d: unknown kind %q", position, s.Kind)
				}
			}
			if invocations < 100 {
				t.Errorf("only %d invocations were replayed", invocations)
			}
			if different > 0 {
				t.Errorf("%d of %d invocations differ from the reference", different, invocations)
			}
			// The index the scenario ends with is also stored whole.
			got, err := os.ReadFile(filepath.Join(project, ".atlas", "atlas-index.json"))
			if *accept {
				if err != nil {
					t.Fatal(err)
				}
				if len(accepted) > 0 {
					writeAccepted(t, file, string(data), accepted)
				}
				if want, _ := os.ReadFile(filepath.Join(directory, name+".atlas-index.json")); string(got) != string(want) {
					if err := os.WriteFile(filepath.Join(directory, name+".atlas-index.json"), got, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			want, err := os.ReadFile(filepath.Join(directory, name+".atlas-index.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err != nil || string(got) != string(want) {
				t.Errorf("the final index differs, %s", firstDifference(string(got), string(want)))
			}
		})
	}
	if scenarios != 7 {
		t.Errorf("%d scenarios, want 7", scenarios)
	}
}

// applyStep does to the project what a step of a scenario that is not an invocation did.
func applyStep(t *testing.T, project string, s step) {
	t.Helper()
	switch s.Kind {
	case "copy":
		copyTree(t, filepath.Join(paritytest.Root(), filepath.FromSlash(s.From)), project)
	case "write":
		target := filepath.Join(project, filepath.FromSlash(s.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(s.Text), 0o644); err != nil {
			t.Fatal(err)
		}
	case "remove":
		if err := os.RemoveAll(filepath.Join(project, filepath.FromSlash(s.Path))); err != nil {
			t.Fatal(err)
		}
	case "git":
		command := exec.Command("git", s.Args...)
		command.Dir = project
		command.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Fixture Author",
			"GIT_AUTHOR_EMAIL=author@example.invalid", "GIT_COMMITTER_NAME=Fixture Author",
			"GIT_COMMITTER_EMAIL=author@example.invalid", "GIT_AUTHOR_DATE=" + s.Date, "GIT_COMMITTER_DATE=" + s.Date,
			"LC_ALL=C", "TZ=UTC",
		}
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", s.Args, err, out)
		}
	}
}

// parityIO is the IO an invocation of a scenario is replayed with, in a locale, with
// XDG_CONFIG_HOME at home: the learner's file is kept there (ADR 0097, amended).
func parityIO(project, home string, s step, stdout, stderr *strings.Builder, locale string) IO {
	return IO{
		Getenv: func(name string) string {
			if name == "XDG_CONFIG_HOME" {
				return home
			}
			return ""
		},
		Cwd:     project,
		Stdout:  func(text string) { stdout.WriteString(text) },
		Stderr:  func(text string) { stderr.WriteString(text) },
		Now:     func() string { return s.Now },
		Catalog: BuiltInDomains,
		Locale:  locale,
		// One build throughout, so that every `atlas index` after the first is an update:
		// the indexes the reference wrote from scratch must come out of updates too.
		Build: func() string { return "the-build-under-test" },
		// A file counts as written just now, whenever the replay runs and however long it
		// takes: no file is taken for unchanged without being read, so that what is printed
		// about reading does not depend on the clock of the machine.
		Clock: func() time.Time { return time.Unix(0, 0) },
		// A real key is random. The files a scenario writes are compared by
		// their hash, so every replay uses this one.
		NewKey: func() (string, error) { return testLearningKey, nil },
	}
}
