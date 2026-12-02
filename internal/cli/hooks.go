package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// ---------------------------------------------------------------------------------------------
// hooks (ADR 0073)
// ---------------------------------------------------------------------------------------------

// hookMarker is the second line of a hook this command wrote, by which it knows its own.
const hookMarker = "# Written by atlas hooks install (Context Atlas). Delete this file to stop it."

// The hooks of Git that are written, and what each runs on before the commands.
var gitHooks = []struct{ name, guard string }{
	{"post-merge", ""},
	// Run for a checkout of a branch, not of files.
	{"post-checkout", `[ "$3" = "1" ] || exit 0` + "\n"},
}

var hooksCommand = command{
	name:    "hooks",
	summary: "Write hooks of Git that bring the explorer file up to date after a merge or a checkout",
	usage:   "atlas hooks install",
	options: map[string]option{},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) != 1 || in.positionals[0] != "install" {
			return nil, fail(usage, "The only action is install: atlas hooks install")
		}
		directory, err := hooksDirectory(in.project.directory)
		if err != nil {
			return nil, fail("not_a_repository", "The project is not in a Git repository: there is nowhere to write hooks")
		}
		if err := os.MkdirAll(directory, 0o777); err != nil {
			return nil, fail("write_failed", "Could not make the directory of the hooks")
		}
		var listed []any
		text := []string{}
		for _, hook := range gitHooks {
			file := filepath.Join(directory, hook.name)
			said := jsonx.Object{{Key: "name", Value: hook.name}}
			if existing, err := os.ReadFile(file); err == nil && !strings.Contains(string(existing), hookMarker) {
				listed = append(listed, append(said, jsonx.Member{Key: "written", Value: false}, jsonx.Member{Key: "reason", Value: "not_ours"}))
				text = append(text, "Left "+hook.name+" alone: it is not one atlas wrote. Add the lines of docs/keeping-up-to-date.md to it by hand.")
				continue
			}
			if err := writeWhole(file, hookScript(in.project.directory, hook.guard)); err != nil || os.Chmod(file, 0o700) != nil {
				return nil, fail("write_failed", "Could not write the hook "+hook.name)
			}
			listed = append(listed, append(said, jsonx.Member{Key: "written", Value: true}))
			text = append(text, "Wrote "+hook.name+": after it, atlas index and atlas explore run in the background.")
		}
		text = append(text, "A hook does nothing where atlas is not on the path. Delete the file to stop it.")
		return &output{data: jsonx.Object{{Key: "hooks", Value: listed}}, text: text}, nil
	},
}

// hooksDirectory is where Git runs the hooks of the repository the directory is in, as Git says.
func hooksDirectory(directory string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	printed, err := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", directory, "rev-parse", "--path-format=absolute", "--git-path", "hooks").Output()
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(string(printed))
	if !filepath.IsAbs(path) {
		return "", errors.New("not absolute")
	}
	return path, nil
}

// hookScript runs atlas index and then atlas explore for the project, in the background and
// quietly, so that Git does not wait for them.
func hookScript(directory, guard string) string {
	quoted := "'" + strings.ReplaceAll(directory, "'", `'\''`) + "'"
	return "#!/bin/sh\n" + hookMarker + "\n" + guard +
		"command -v atlas >/dev/null 2>&1 || exit 0\n" +
		"( atlas index --dir " + quoted + " && atlas explore --dir " + quoted + " ) </dev/null >/dev/null 2>&1 &\n" +
		"exit 0\n"
}
