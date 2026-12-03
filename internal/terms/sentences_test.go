package terms

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/paritytest"
)

// The file both readings of the sentences of a record are held to (ADR 0106): what the command
// line says in Japanese of each sentence an extractor wrote into a record of the golden data
// documents of the explorer. packages/explorer/test/sentences-conformance.test.ts holds the
// explorer's patterns to it.
var sentencesFile = filepath.Join("testdata", "sentences.json")

type sentenceCase struct {
	Record string `json:"record"`
	// The ID, where a pattern reads it (claimOf); empty otherwise.
	ID       string `json:"id,omitempty"`
	Type     string `json:"type"`
	CoreType string `json:"coreType,omitempty"`
	English  string `json:"english"`
	Pattern  string `json:"pattern,omitempty"`
	Japanese string `json:"japanese"`
}

// golden is the part of a data document this test reads.
type golden struct {
	Index struct {
		Entities []struct {
			ID, Type, Description string
			AssertedBy            struct{ Kind string } `json:"assertedBy"`
		}
		Claims []struct {
			ID, Statement string
			SubjectIDs    []string              `json:"subjectIds"`
			AssertedBy    struct{ Kind string } `json:"assertedBy"`
		}
	}
	Domains []struct {
		EntityTypes []struct{ Name, Extends string } `json:"entityTypes"`
	}
}

// idRead is what a pattern reads of an ID: whether it is of the features (claimOf), or what a
// commit or an item that names a record says (named-in).
func idRead(id string) string {
	switch {
	case strings.HasPrefix(id, "claim:features/"):
		return "claim:features/"
	case strings.Contains(id, "/named-in/"):
		return "claim:/named-in/"
	}
	return ""
}

func sentenceCases(t *testing.T) []sentenceCase {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(paritytest.Root(), "packages", "explorer", "test", "golden", "*.data.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no golden data documents: %v", err)
	}
	seen := map[sentenceCase]bool{}
	var out []sentenceCase
	add := func(record SentenceOf, english string) {
		pattern, said, ok := SentencePattern(record, english)
		if !ok {
			said = english
		}
		c := sentenceCase{Record: record.Record, ID: idRead(record.ID), Type: record.Type, CoreType: record.CoreType, English: english, Pattern: pattern, Japanese: said}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var data golden
		if err := json.Unmarshal(text, &data); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		extends := map[string]string{}
		for _, domain := range data.Domains {
			for _, entityType := range domain.EntityTypes {
				extends[entityType.Name] = entityType.Extends
			}
		}
		coreOf := func(entityType string) string {
			if slices.Contains(core.CoreEntityTypes, entityType) {
				return ""
			}
			return extends[entityType]
		}
		types := map[string]string{}
		for _, entity := range data.Index.Entities {
			types[entity.ID] = entity.Type
		}
		for _, entity := range data.Index.Entities {
			if entity.AssertedBy.Kind == "extractor" {
				add(SentenceOf{Record: "entity", ID: entity.ID, Type: entity.Type, CoreType: coreOf(entity.Type)}, entity.Description)
			}
		}
		for _, claim := range data.Index.Claims {
			if claim.AssertedBy.Kind != "extractor" || len(claim.SubjectIDs) == 0 {
				continue
			}
			entityType := types[claim.SubjectIDs[0]]
			add(SentenceOf{Record: "claim", ID: claim.ID, Type: entityType, CoreType: coreOf(entityType)}, claim.Statement)
		}
	}
	// Sentences no golden document holds: what a commit and an item that names a record say.
	for _, extra := range []struct{ id, english string }{
		{"claim:file:internal/wiki/architecture.go/named-in/.git/commit/6f07964", `Named in commit 6f07964: "feat(code): a file says what it is for by its first comment".`},
		{"claim:config:a/named-in/issues/ORD-57", `Named in ORD-57: "保持期間を 35 日に延ばす".`},
	} {
		add(SentenceOf{Record: "claim", ID: extra.id, Type: "code:file"}, extra.english)
	}
	// An open ticket two settings of one name answer to (the ninth interviews).
	add(SentenceOf{Record: "claim", ID: "claim:config:a/proposal/issue:ORD-57", Type: "configuration"},
		"ORD-57 asks for 35 days and is not closed; 2 settings answer to its words: 21 (infra/main.tf), 30 (envs/prod/main.tf).")
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if out[i].Record != out[j].Record {
			return out[i].Record < out[j].Record
		}
		return out[i].English < out[j].English
	})
	return out
}

// What the command line says of every sentence of the golden documents is the file the explorer
// is held to: run go test ./internal/terms -update when a pattern changes on purpose, and read
// the diff.
func TestTheSentencesOfTheGoldenDocumentsInJapanese(t *testing.T) {
	cases := sentenceCases(t)
	var buffer bytes.Buffer
	// One case a line: the file is read by a test, and a diff of it by a person.
	buffer.WriteString("[\n")
	for at, c := range cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		buffer.Write(bytes.ReplaceAll(bytes.ReplaceAll(bytes.ReplaceAll(line, []byte(`\u003c`), []byte("<")), []byte(`\u003e`), []byte(">")), []byte(`\u0026`), []byte("&")))
		if at < len(cases)-1 {
			buffer.WriteString(",")
		}
		buffer.WriteString("\n")
	}
	buffer.WriteString("]\n")
	if *update {
		if err := os.WriteFile(sentencesFile, buffer.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(sentencesFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, buffer.Bytes()) {
		t.Errorf("%s is not what the patterns say: run go test ./internal/terms -update", sentencesFile)
	}
	said := 0
	for _, c := range cases {
		if c.Pattern != "" {
			said++
		}
	}
	if said < 500 {
		t.Errorf("only %d of %d sentences said in Japanese", said, len(cases))
	}
}

// The sentences of item 5 of the interviews of 2026-11-30, as atlas inspect printed them in
// English with --lang ja.
func TestTheSentencesOfInspectInJapanese(t *testing.T) {
	file := SentenceOf{Record: "entity", ID: "file:infra/envs/prod/terraform.tfvars", Type: "code:file"}
	for _, c := range []struct {
		record     SentenceOf
		english    string
		japanese   string
		patternWas string
	}{
		{file, "File infra/envs/prod/terraform.tfvars.", "ファイル infra/envs/prod/terraform.tfvars。", "file"},
		{SentenceOf{Record: "claim", ID: "claim:file:x/imports-not-analysed", Type: "code:file"},
			"The imports of infra/envs/prod/terraform.tfvars were not analysed: no import extractor covers it.",
			"infra/envs/prod/terraform.tfvars の import は解析していません。読める抽出器がありません。", "imports"},
		{SentenceOf{Record: "claim", ID: "claim:config:x/value", Type: "configuration"},
			"db_admin_password is set in infra/envs/prod/terraform.tfvars to a value that is withheld because a variable of that name is declared sensitive.",
			"db_admin_password は infra/envs/prod/terraform.tfvars で設定されていますが、値は示しません。その名前の変数が sensitive と宣言されているためです。", "set-in-withheld"},
		{SentenceOf{Record: "claim", ID: "claim:config:x/value", Type: "configuration"},
			"log_retention_days is 365 in infra/envs/prod/terraform.tfvars.",
			"infra/envs/prod/terraform.tfvars では log_retention_days は 365。", "set-in-file"},
		// What a source says is not translated, even when it reads like a sentence of a pattern.
		{SentenceOf{Record: "claim", ID: "claim:requirement:REQ-1/text", Type: "requirement"}, "File a.md.", "File a.md.", ""},
	} {
		id, said, _ := SentencePattern(c.record, c.english)
		if said == "" {
			said = c.english
		}
		if said != c.japanese || id != c.patternWas {
			t.Errorf("%q: %s %q, want %s %q", c.english, id, said, c.patternWas, c.japanese)
		}
	}
}
