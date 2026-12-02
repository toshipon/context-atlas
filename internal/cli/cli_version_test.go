package cli

import (
	"strings"
	"testing"
)

// atlas --version names the commit it was built from and the SHA-256 of the build, which
// doctor --verify-build checks (the interviews of 2026-11-30).
func TestVersionNamesTheCommitAndTheBuild(t *testing.T) {
	var stdout strings.Builder
	io := IO{Cwd: t.TempDir(), Stdout: func(text string) { stdout.WriteString(text) }, Stderr: func(string) {}, Build: func() string { return "sha256:" + strings.Repeat("ab", 32) }}
	if code := Main([]string{"--version"}, io); code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"Commit: " + revisionOfThisProgram(), "Build: sha256:" + strings.Repeat("ab", 32)} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("%q is not in %q", want, stdout.String())
		}
	}
	stdout.Reset()
	io.Locale = "ja"
	Main([]string{"--version"}, io)
	if !strings.Contains(stdout.String(), "コミット：") || !strings.Contains(stdout.String(), "ビルド：sha256:") {
		t.Errorf("in Japanese: %q", stdout.String())
	}
}
