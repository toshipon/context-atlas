package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What the last run made is said by kind the first time, and as records added, changed and
// removed after (the interviews of 2026-11-30: "949 records made or changed" said nothing).
func TestTheListOfProjectsSaysTheFirstIndexByKindAndAnUpdateByWhatChanged(t *testing.T) {
	config := home(t)
	p := newProject(t, "", "README.md", "# Kura\n\nStock.\n", "docs/adr/0001-one.md", "# ADR 0001: One\n\n## Status\n\nAccepted\n\n## Decision\n\nOne.\n")
	p.catalog = BuiltInDomains
	for _, argv := range [][]string{{"init", "--adapter", "filesystem"}, {"index"}, {"projects", "add", "kura"}} {
		if code, _, stderr := p.inHome(config, argv...); code != 0 {
			t.Fatalf("%v: %s", argv, stderr)
		}
	}
	_, text, _ := p.inHome(config, "projects", "list", "--lang", "ja")
	if !strings.Contains(text, "（初回 index）：エンティティ ") || !strings.Contains(text, "・関係 ") || !strings.Contains(text, "・主張 ") {
		t.Errorf("the first index by kind:\n%s", text)
	}
	p.write("docs/adr/0002-two.md", "# ADR 0002: Two\n\n## Status\n\nAccepted\n\n## Decision\n\nTwo.\n")
	if err := os.Remove(filepath.Join(p.directory, "docs", "adr", "0001-one.md")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := p.inHome(config, "index"); code != 0 {
		t.Fatal(stderr)
	}
	_, text, _ = p.inHome(config, "projects", "list", "--lang", "ja")
	if !strings.Contains(text, "）：追加 ") || !strings.Contains(text, "・変更 ") || strings.Contains(text, "・削除 0") {
		t.Errorf("an update by what changed, with what was removed:\n%s", text)
	}
	_, english, _ := p.inHome(config, "projects", "list")
	if !strings.Contains(english, " added, ") || !strings.Contains(english, " removed") {
		t.Errorf("in English:\n%s", english)
	}
}
