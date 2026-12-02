package terms

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

var update = flag.Bool("update", false, "write the table of the explorer again")

// The file of the explorer that holds this table, in TypeScript.
var explorerFile = filepath.Join(paritytest.Root(), "packages", "explorer", "src", "i18n", "terms.ts")

// identifier is a key TypeScript takes without quotes.
var identifier = regexp.MustCompile(`^[a-z_]+$`)

// typeScript is the table as the explorer reads it: the same words in the same order.
func typeScript() string {
	section := func(name string, table map[string]string) string {
		keys := make([]string, 0, len(table))
		for key := range table {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		lines := []string{"  " + name + ": {"}
		for _, key := range keys {
			name := key
			if !identifier.MatchString(key) {
				name = "'" + key + "'"
			}
			lines = append(lines, "    "+name+": '"+table[key]+"',")
		}
		return strings.Join(append(lines, "  },"), "\n")
	}
	return strings.Join([]string{
		"// Written by `go test ./internal/terms -update` from internal/terms/terms.go (ADR 0096): the",
		"// words of the names of a record in Japanese, the same for the explorer, the command line, the",
		"// draw.io file and the wiki. Change them there, not here.",
		"",
		"export const TERMS = {",
		section("statuses", Japanese.Statuses),
		section("gaps", Japanese.Gaps),
		section("relationships", Japanese.Relationships),
		section("types", Japanese.Types),
		section("families", Japanese.Families),
		"} as const;",
		"",
	}, "\n")
}

func TestTheExplorerReadsTheSameTable(t *testing.T) {
	want := typeScript()
	if *update {
		if err := os.WriteFile(explorerFile, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(explorerFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s is not the table of internal/terms: run go test ./internal/terms -update", explorerFile)
	}
}

// Every core status, kind of gap, type of relationship and type of entity has a word, and no two
// statuses or two kinds of gap share one.
func TestEveryCoreNameHasAWord(t *testing.T) {
	// The kinds of gap a retrieval reports (core/retrieval.go).
	gapKinds := []string{"unknown", "conflict", "insufficient_evidence", "stale_evidence", "inaccessible_evidence"}
	for _, set := range []struct {
		names []string
		table map[string]string
	}{
		{core.ClaimStatuses, Japanese.Statuses},
		{gapKinds, Japanese.Gaps},
		{core.CoreRelationshipTypes, Japanese.Relationships},
		{core.CoreEntityTypes, Japanese.Types},
	} {
		said := map[string]string{}
		for _, name := range set.names {
			word, found := set.table[name]
			if !found {
				t.Errorf("%s has no word", name)
			}
			if other, taken := said[word]; taken {
				t.Errorf("%s and %s are both %s", other, name, word)
			}
			said[word] = name
		}
	}
	japanese := regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}]`)
	for _, table := range []map[string]string{Japanese.Statuses, Japanese.Gaps, Japanese.Relationships, Japanese.Types, Japanese.Families} {
		for name, word := range table {
			if !japanese.MatchString(word) && name != "imports" {
				t.Errorf("%s is said %q, which is not Japanese", name, word)
			}
		}
	}
}

func TestANameNotInTheTableIsShownAsItIs(t *testing.T) {
	for got, want := range map[string]string{
		Status("confirmed_fact"):           "確定した事実",
		Gap("insufficient_evidence"):       "確かめられない根拠",
		Relationship("part_of"):            "一部",
		Relationship("azure:sends_to"):     "送信先",
		Relationship("research:tests"):     "research:tests",
		Type("code:file"):                  "ファイル",
		Type("aws:db_instance"):            "aws:db_instance",
		Family("containers"):               "コンテナ",
		Family("a family nobody wrote of"): "a family nobody wrote of",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
