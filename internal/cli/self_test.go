package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/paritytest"
)

// The last commit that holds the reference implementation, and the SHA-256 of the index this
// build makes of its tree at that commit. The reference built 946,448 bytes through the
// filesystem adapter (79eb2623...) and 977,885 through the Git adapter (1ca685e4...)
// (tools/parity/index-directory.ts, there). Since ADR 0021 the index holds two records more,
// the project the README names and that the package at the root is part of it, and the package
// is described as its manifest describes it, citing that line too; and 15 capabilities, the
// items of its "What exists" and the commands its usage shows. Since ADR 0028 the index is
// written one record to a line, so the bytes differ from the reference's, not the records.
// Since ADR 0057 it holds what the settings linker writes of the AWS fixture copied in the tree
// (examples/synthetic-aws-project/source) and nothing else: 3 entities, 15 relationships and 7
// claims more. Since ADR 0065 seven directories under examples/ are described by their README:
// 7 claims and 7 evidence more, and the description of those 7 directories. Since ADR 0081
// what 57 files of TypeScript declare: 57 claims and 176 evidence more. Since ADR 0095 the
// sections of its documents are recorded by default: 146 sections, 116 of them part of the
// section above, with 121 evidence more for their lines. Since ADR 0091 the relationship the
// Terraform linker reads from the name of a variable of the AWS fixture, an inference, and the
// line it cites. Since ADR 0095, decision 6, atlas init turns features on: 8 relationships more,
// each an inference that packages/cli/bin/atlas.js implements a command its README shows. Since ADR
// 0189, 47 of its 992 evidence have no hash, for what reads as a secret on their lines.
const (
	referenceCommit     = "0bfaffe0faf5f0ec89eaa1efc2234fafd310809a"
	referenceFilesIndex = "61c92fff2f3f33d47342fa6d9a23c25039ecc14820639c2205645ea017eaefc1"
	referenceGitIndex   = "a25cad3042d8fc66d24bc2d15a291bd7c90f30c3e849fb45cf30de9b42483430"
)

func run(t *testing.T, directory, name string, args ...string) {
	t.Helper()
	command := exec.Command(name, args...)
	command.Dir = directory
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func indexWith(t *testing.T, directory, adapter string) string {
	t.Helper()
	io := IO{
		Cwd:     directory,
		Stdout:  func(string) {},
		Stderr:  func(text string) { t.Log(text) },
		Now:     func() string { return "2026-11-27T00:00:00.000Z" },
		Catalog: BuiltInDomains,
	}
	if code := Main([]string{"init", "--adapter", adapter}, io); code != 0 {
		t.Fatalf("init: exit %d", code)
	}
	if code := Main([]string{"index"}, io); code != 0 {
		t.Fatalf("index: exit %d", code)
	}
	index, err := os.ReadFile(filepath.Join(directory, ".atlas", "atlas-index.json"))
	if err != nil {
		t.Fatal(err)
	}
	return hashOf(string(index))
}

// A real project, not a fixture: this repository as it was when the reference implementation
// was last in it, some 270 files of TypeScript, Markdown, JSON and Terraform. Both
// implementations build the same index of it, to the byte.
func TestThisRepositoryIndexesAsTheReferenceDid(t *testing.T) {
	root := paritytest.Root()
	if err := exec.Command("git", "-C", root, "cat-file", "-e", referenceCommit+"^{commit}").Run(); err != nil {
		t.Skip("the commit of the reference implementation is not in this clone")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)

	t.Run("filesystem", func(t *testing.T) {
		directory, _ := filepath.EvalSymlinks(t.TempDir())
		archive := filepath.Join(directory, "tree.tar")
		run(t, root, "git", "archive", "--output", archive, referenceCommit)
		tree := filepath.Join(directory, "tree")
		if err := os.Mkdir(tree, 0o755); err != nil {
			t.Fatal(err)
		}
		run(t, tree, "tar", "-xf", archive)
		if got := indexWith(t, tree, "filesystem"); got != referenceFilesIndex {
			t.Errorf("the index of this repository has SHA-256 %s, the reference's had %s", got, referenceFilesIndex)
		}
	})
	t.Run("git", func(t *testing.T) {
		directory, _ := filepath.EvalSymlinks(t.TempDir())
		clone := filepath.Join(directory, "clone")
		run(t, directory, "git", "clone", "--quiet", "--no-hardlinks", root, clone)
		run(t, clone, "git", "-c", "advice.detachedHead=false", "checkout", "--quiet", referenceCommit)
		if got := indexWith(t, clone, "git"); got != referenceGitIndex {
			t.Errorf("the index of this repository has SHA-256 %s, the reference's had %s", got, referenceGitIndex)
		}
	})
	if !strings.HasPrefix(referenceCommit, "0bfaffe") {
		t.Fatal("the reference commit changed")
	}
}
