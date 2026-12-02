package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/evaluation"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// The synthetic big-picture project (ADR 0029): a workspace of Terraform for Azure and Japanese
// documents in numbered folders, in the shape of a real project whose summary drifted into the
// details of one API requirements document and whose architecture drifted into one batch flow.
// A rubric written by hand (ground-truth/big-picture.json) says which facts a summary of the
// project and an explanation of the architecture must hold. A summary cannot say what its
// excerpts do not hold, so this measures the excerpts a model is given, with the fake provider,
// through the command line. The numbers are pinned here and explained in
// docs/measurements/big-picture.md.

const bigPictureFixture = "synthetic-big-picture-project"

const bigPictureConfig = `{"version":1,"sources":[{"id":"src:mirai","adapter":"filesystem","root":".","description":"Mirai workspace (synthetic)","sections":true,"features":true,"agentExtraction":true}]}`

type bigPictureMeasured struct {
	// Facts of the rubric the excerpts hold, of how many.
	Held, Facts int
	// Excerpts, the files they come from, and the most excerpts from one file.
	Excerpts, Files, MostFromOneFile int
	// The facts the excerpts do not hold.
	Missing string
	// Terms of how the repositories themselves are built and kept that the excerpts hold: a
	// summary of what the service is has no use for them.
	Upkeep string
	// Whether the excerpts hold the line of the overview that says what the service is, which
	// says in the same line how its documents are made (ADR 0035).
	Service bool
}

// serviceClause says what the service is, in the line of the overview that also says how the
// documents are made.
const serviceClause = "ミライ資産ノートは個人投資家向けの資産管理サービスで"

// upkeepTerms say how a repository is built and kept, not what the service is: the README of
// the documents says how to render them.
var upkeepTerms = []string{"make all", "make render", "make lint", "make pdf", "pandoc", "SharePoint"}

// excerptText is the text of the lines of every excerpt of a prompt.
func excerptText(t *testing.T, prompt string) string {
	t.Helper()
	start := strings.Index(prompt, query.DataOpen+"\n")
	end := strings.LastIndex(prompt, "\n"+query.DataClose)
	if start < 0 || end < start {
		t.Fatalf("a prompt without a data block")
	}
	parsed, err := jsonx.Parse(prompt[start+len(query.DataOpen)+1 : end])
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, excerpt := range member(parsed.(jsonx.Object), "excerpts").([]any) {
		for _, line := range member(excerpt.(jsonx.Object), "lines").([]any) {
			out = append(out, member(line.(jsonx.Object), "text").(string))
		}
	}
	return strings.Join(out, "\n")
}

// bigPictureOf runs `atlas summarize` with the fake on the fixture and measures, for each kind
// the rubric holds, what the fake was given.
func bigPictureOf(t *testing.T) map[string]bigPictureMeasured {
	t.Helper()
	rubric, err := evaluation.ParseRubric(readText(t, filepath.Join(examples, bigPictureFixture, "ground-truth", "big-picture.json")))
	if err != nil {
		t.Fatal(err)
	}
	directory := copyFixture(t, bigPictureFixture, bigPictureConfig)
	atlasIn(t, directory, "index")
	data := atlasIn(t, directory, "summarize", "--provider", "fake", "--lang", "ja")
	logs, _ := filepath.Glob(filepath.Join(directory, ".atlas", "summarize-log", "*.jsonl"))
	if len(logs) != 1 {
		t.Fatalf("logs %v: %v", logs, data)
	}
	log, err := os.ReadFile(logs[0])
	if err != nil {
		t.Fatal(err)
	}
	prompts := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(log)), "\n") {
		parsed, err := jsonx.Parse(line)
		if err != nil {
			t.Fatal(err)
		}
		entry := parsed.(jsonx.Object)
		prompts[member(entry, "kind").(string)] = member(entry, "prompt").(string)
	}
	out := map[string]bigPictureMeasured{}
	for _, entry := range member(data, "plan").([]any) {
		item := entry.(jsonx.Object)
		kind := member(item, "kind").(string)
		if len(rubric.Facts(kind)) == 0 {
			continue
		}
		coverage := rubric.Cover(kind, excerptText(t, prompts[kind]))
		measured := bigPictureMeasured{Held: len(coverage.Held), Facts: coverage.Facts, Missing: strings.Join(coverage.Missing, " ")}
		if kind == "project" {
			var held []string
			for _, term := range upkeepTerms {
				if strings.Contains(excerptText(t, prompts[kind]), term) {
					held = append(held, term)
				}
			}
			measured.Upkeep = strings.Join(held, " ")
			measured.Service = strings.Contains(excerptText(t, prompts[kind]), serviceClause)
		}
		perFile := map[string]int{}
		for _, excerpt := range member(item, "excerpts").([]any) {
			measured.Excerpts++
			perFile[member(excerpt.(jsonx.Object), "path").(string)]++
		}
		measured.Files = len(perFile)
		for _, count := range perFile {
			measured.MostFromOneFile = max(measured.MostFromOneFile, count)
		}
		out[kind] = measured
	}
	return out
}

func TestTheBigPictureOfTheFixtureIsInWhatAModelIsGiven(t *testing.T) {
	measured := bigPictureOf(t)
	t.Logf("measured: %+v", measured)
	// Before ADR 0029, the planner took the sections whose headings matched, in the order of
	// their IDs. On the first shape of the fixture (one requirements document, one long API
	// requirements document, one batch design; commit bd75f3c) the summary of the project was
	// given 22 sections of the API document and the two READMEs' titles, and held 5 of 14 facts
	// (24 excerpts, 3 files, 22 from one); the architecture was given 9 sections of the batch
	// design and the declarations at the ends of the largest flows, and held 6 of 14 (24
	// excerpts, 5 files, 9 from one). The fixture now has the shape of the owner's documents, a
	// requirements document and a design document for each feature; the planner of ADR 0028 on
	// it is measured in docs/measurements/big-picture.md.
	same(t, "the big picture given to a model", measured, map[string]bigPictureMeasured{
		"project":      {Held: 14, Facts: 14, Excerpts: 48, Files: 31, MostFromOneFile: 5, Service: true},
		"architecture": {Held: 14, Facts: 14, Excerpts: 24, Files: 14, MostFromOneFile: 11},
	})
}
