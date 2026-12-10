package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// IO is everything the CLI takes from its surroundings, so that tests can stand in for each.
type IO struct {
	Cwd string
	// What `atlas mcp` reads requests from, and `atlas quiz run` answers. Nil is an input that
	// has ended.
	Stdin  io.Reader
	Stdout func(text string)
	Stderr func(text string)
	// The time of the run, as an ISO 8601 timestamp in UTC.
	Now     func() string
	Catalog Catalog
	// The environment of whoever runs the command. Only a source that is read over the network
	// takes anything from it, and only in a command that was allowed the network. Nil means an
	// empty environment.
	Getenv func(name string) string
	// The locale of whoever runs the command: the first of ATLAS_LANG, LC_ALL, LC_MESSAGES and
	// LANG that is set, read once when the program starts. It says only which language the text is in
	// (ADR 0019); empty is English.
	Locale string
	// Runs a program of this machine, with no shell, and returns what it printed. It is used
	// for one thing: to ask the command line of a code host for the token it holds. Nil means
	// no program can be run.
	Output func(name string, args ...string) (string, error)
	// Says which build of atlas this is, so that what one build remembered of the documents is
	// not used by another, whose extractors may read them otherwise. Nil or empty means it
	// cannot be told, and then nothing remembered is used.
	Build func() string
	// The clock by which a source judges how long ago a file was written, which decides whether
	// the file is taken for unchanged without being read (sourcefs.TagOf). Nil means the clock
	// of the machine. It never reaches output; Now does.
	Clock func() time.Time
	// A new key for a learner's file: 64 hex digits. Nil for the system's source of randomness.
	NewKey func() (string, error)
	// The model that may be asked to propose claims, for sources that opted in. Nil when
	// there is none, as in this build: nothing in this repository calls a model (ADR 0011).
	Provider agent.Provider
	// Closed to stop `atlas serve`. Nil: it serves until the process ends.
	Stop <-chan struct{}
}

// output is what a command produced.
type output struct {
	// Printed as one JSON document with `--json`. Holds no absolute path.
	data jsonx.Object
	// Printed line by line otherwise.
	text []string
	// True when the command ran and what it found is a failure: the exit code says so.
	failed bool
}

type input struct {
	// The project directory, resolved.
	directory   string
	io          IO
	arguments   *parsed
	positionals []string
	// Nil for a command that must work before a project is configured.
	project *project
}

type command struct {
	name    string
	summary string
	usage   string
	options map[string]option
	// A command that must work before a project is configured, or when its configuration is
	// broken.
	standalone bool
	run        func(input) (*output, *core.Failure)
}

var commands = []command{initCommand, indexCommand, syncCommand, statusCommand, searchCommand, decisionsCommand, embedCommand, inspectCommand, contextCommand, impactCommand, exploreCommand, exportCommand, featuresCommand, summarizeCommand, askCommand, serveCommand, hooksCommand, quizCommand, mcpCommand, projectsCommand, doctorCommand, diffCommand}

func findCommand(name string) (command, bool) {
	for _, candidate := range commands {
		if candidate.name == name {
			return candidate, true
		}
	}
	return command{}, false
}

var globalOptions = map[string]option{
	"dir":     {takesValue: true},
	"project": {takesValue: true},
	"json":    {},
	"lang":    {takesValue: true},
	"help":    {short: "h"},
}

func helpText() string {
	width := 0
	for _, candidate := range commands {
		width = max(width, len(candidate.usage))
	}
	lines := []string{
		"Context Atlas: index a project and retrieve bounded, evidence-backed context.",
		"",
		"Usage:",
	}
	for _, candidate := range commands {
		lines = append(lines, "  "+candidate.usage+strings.Repeat(" ", width-len(candidate.usage))+"  "+candidate.summary)
	}
	lines = append(lines,
		"",
		"Options for every command:",
		"  --dir <path>  Project directory (default: the current directory)",
		"  --project <name>  The project registered under this name (atlas projects), instead of --dir",
		"  --json        Print one JSON document instead of text",
		"  --lang ja|en  Language of the text (default: from LC_ALL, LC_MESSAGES or LANG)",
		"  --help        Show this text",
		"  --version     Show the commit and the SHA-256 of this build",
		"",
	)
	return strings.Join(lines, "\n")
}

// DefaultIO is the IO of a real run: the working directory, the standard streams, the clock and
// the built-in domains.
func DefaultIO() IO {
	cwd, _ := os.Getwd()
	return IO{
		Cwd:     cwd,
		Stdin:   os.Stdin,
		Stdout:  func(text string) { os.Stdout.WriteString(text) },
		Stderr:  func(text string) { os.Stderr.WriteString(text) },
		Now:     func() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") },
		Catalog: BuiltInDomains,
		Getenv:  os.Getenv,
		Locale:  localeOfThisProcess(),
		Build:   buildOfThisProgram,
		Output: func(name string, args ...string) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			printed, err := exec.CommandContext(ctx, name, args...).Output()
			return string(printed), err
		},
		NewKey: randomKey,
	}
}

// buildOfThisProgram is the SHA-256 of the file this program was started from: the same for the
// same build and for no other. The file is read through, not into memory.
func buildOfThisProgram() string {
	file, err := os.Executable()
	if err != nil {
		return ""
	}
	handle, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer handle.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, handle); err != nil {
		return ""
	}
	return "sha256:" + hex.EncodeToString(digest.Sum(nil))
}

var wholeNumber = regexp.MustCompile(`^\d{1,9}$`)

// integerOption reads a whole number given as an option. It returns nil when the option is
// absent, and false when what was given is not a whole number.
func integerOption(arguments *parsed, name string) (*float64, bool) {
	text, given := arguments.value(name)
	if !given {
		return nil, true
	}
	if !wholeNumber.MatchString(text) {
		return nil, false
	}
	number, _ := strconv.ParseFloat(text, 64)
	return &number, true
}

func errorObject(failure *core.Failure) jsonx.Object {
	return jsonx.Object{{Key: "code", Value: failure.Code}, {Key: "message", Value: failure.Message}}
}

// Main runs one command and returns the process exit code. It never panics for bad input.
func Main(argv []string, io IO) int {
	// The text of a run in Japanese, when it asks for that; what it prints as JSON never is.
	if languageOf(argv, io.Locale) == "ja" && !speaksJSON(argv) {
		stdout, stderr := io.Stdout, io.Stderr
		out, errs := newJapanese(), newJapanese()
		io.Stdout = func(text string) { stdout(out.say(text)) }
		io.Stderr = func(text string) { stderr(errs.say(text)) }
	}
	usageError := func(message string) int {
		io.Stderr("error: " + message + "\nRun \"atlas --help\" for usage.\n")
		return exitUsage
	}

	name, named := "", false
	help := false
	for i := 0; i < len(argv); i++ {
		argument := argv[i]
		// The value of an option of every command, given before the command, is not its name
		// (ADR 0070).
		if option, global := globalOptions[strings.TrimPrefix(argument, "--")]; global && option.takesValue && !named {
			i++
			continue
		}
		if !named && !strings.HasPrefix(argument, "-") {
			name, named = argument, true
		}
		help = help || argument == "--help" || argument == "-h"
	}
	if help {
		io.Stdout(helpText())
		return exitOK
	}
	// Which build this is: the commit and the SHA-256 that doctor --verify-build checks.
	if !named && slices.Contains(argv, "--version") {
		build := io.build()
		if build == "" {
			build = "not known"
		}
		io.Stdout("Context Atlas\nCommit: " + revisionOfThisProgram() + "\nBuild: " + build + "\n")
		return exitOK
	}
	if !named {
		return usageError("No command given")
	}
	chosen, known := findCommand(name)
	if !known {
		return usageError(`Unknown command "` + name + `"`)
	}

	options := map[string]option{}
	for key, spec := range globalOptions {
		options[key] = spec
	}
	for key, spec := range chosen.options {
		options[key] = spec
	}
	arguments, message := parseArguments(argv, options)
	if message != "" {
		return usageError(message)
	}
	asJSON := arguments.flags["json"]
	if lang, given := arguments.value("lang"); given && languageNamed(lang, "") == "" {
		return usageError("--lang must be ja or en")
	}

	failed := func(failure *core.Failure) int {
		if asJSON {
			io.Stdout(jsonx.Stringify(jsonx.Object{{Key: "ok", Value: false}, {Key: "error", Value: errorObject(failure)}}, 2) + "\n")
		} else {
			io.Stderr("error: " + failure.Message + "\n")
		}
		return exitFailed
	}

	if arguments.flags["allow-network"] && offline(io) {
		return failed(fail("offline", offlineMessage))
	}

	directory := resolve(io.Cwd, ".")
	given, byDirectory := arguments.value("dir")
	if byDirectory {
		directory = resolve(io.Cwd, given)
	}
	// A project by the name it was registered under (ADR 0083).
	if name, byName := arguments.value("project"); byName {
		if byDirectory {
			return usageError("--project and --dir name a project each: give one")
		}
		named, failure := projectNamed(io, name)
		if failure != nil {
			return failed(failure)
		}
		directory = named
	}
	request := input{
		directory: directory,
		io:        io,
		arguments: arguments,
		// The first positional is the command's own name.
		positionals: arguments.positionals[min(1, len(arguments.positionals)):],
	}
	if !chosen.standalone {
		opened, failure := openProject(request.directory, io)
		if failure != nil {
			return failed(failure)
		}
		request.project = opened
	}
	result, failure := chosen.run(request)
	if failure != nil {
		if failure.Code == usage {
			return usageError(failure.Message)
		}
		return failed(failure)
	}
	// A command that spoke for itself while it ran has nothing left to print.
	if result == nil {
		return exitOK
	}
	if asJSON {
		io.Stdout(jsonx.Stringify(append(jsonx.Object{{Key: "ok", Value: !result.failed}}, result.data...), 2) + "\n")
	} else {
		io.Stdout(strings.Join(result.text, "\n") + "\n")
	}
	if result.failed {
		return exitFailed
	}
	return exitOK
}

// speaksJSON reports whether a run prints JSON, whose keys and values stay English: with
// `--json`, and `atlas mcp`, which speaks JSON-RPC.
func speaksJSON(argv []string) bool {
	named := false
	for _, argument := range argv {
		if argument == "--" {
			break
		}
		if argument == "--json" {
			return true
		}
		if !named && !strings.HasPrefix(argument, "-") {
			if argument == "mcp" {
				return true
			}
			named = true
		}
	}
	return false
}

// localeOfThisProcess is the first of LC_ALL, LC_MESSAGES and LANG that is set.
func localeOfThisProcess() string {
	// ATLAS_LANG names the language of atlas alone, over the locale of the machine (ADR 0096).
	for _, name := range []string{"ATLAS_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}
	return ""
}
