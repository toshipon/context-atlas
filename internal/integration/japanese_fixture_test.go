package integration

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic Japanese project: decision records, requirements and a runbook written in
// Japanese, and Terraform with Japanese comments (ADR 0019). Its ground truth is tables
// written by hand from what the files hold (ground-truth/documents.json), and queries in
// Japanese with the entity each should find (ground-truth/search-queries.json).
// docs/measurements/japanese.md says what the numbers were before Japanese was read.

const japaneseFixture = "synthetic-japanese-project"

const japaneseConfig = `{"version":1,"sources":[{"id":"src:hoshizora","adapter":"filesystem","root":".","description":"Hoshizora 受注基盤"}]}`

// japaneseMeasured is what one run over the fixture comes to.
type japaneseMeasured struct {
	// Decision records: in the tables, extracted, and with the ID and the standing of the table.
	DecisionsExpected, DecisionsExtracted, DecisionsCorrect int
	// Their claims, three for each: the status as written, the decision with its standing, and
	// the context, stated or unknown.
	DecisionClaimsExpected, DecisionClaimsCorrect int
	// Requirements: in the tables, extracted, and with the ID and the first sentence.
	RequirementsExpected, RequirementsExtracted, RequirementsCorrect int
	// Resources and variables of the Terraform files.
	TerraformExpected, TerraformExtracted, TerraformCorrect int
	// Comments in Japanese, and how many an inference about the entity states as written.
	Comments, CommentsFound int
	// Records that are confirmed although the tables do not confirm them.
	Upgraded int
	// The queries, and those whose entity is among the first five, and first.
	Queries, SearchTop5, SearchTop1 int
}

func TestJapaneseFixture(t *testing.T) {
	measured := measureJapanese(t)
	t.Logf("measured: %+v", measured)
	same(t, "what the run over the Japanese fixture comes to", measured, japaneseMeasured{
		DecisionsExpected: 6, DecisionsExtracted: 6, DecisionsCorrect: 6,
		DecisionClaimsExpected: 18, DecisionClaimsCorrect: 18,
		RequirementsExpected: 5, RequirementsExtracted: 5, RequirementsCorrect: 5,
		TerraformExpected: 6, TerraformExtracted: 6, TerraformCorrect: 6,
		Comments: 6, CommentsFound: 6,
		Upgraded: 0,
		// 20 in the first five before ADR 0095 recorded the sections of documents by default: for
		// ALB のアクセスログの保存先 the heading of ADR 0006 takes the fourth place, and the bucket is
		// no longer in the first five. 19 again until ADR 0152 ranked a part of a document below a
		// decision, a setting and a document for a reader: the heading falls below the bucket.
		Queries: 20, SearchTop5: 20, SearchTop1: 16,
	})
}

func measureJapanese(t *testing.T) japaneseMeasured {
	t.Helper()
	directory := copyFixture(t, japaneseFixture, japaneseConfig)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	parsed, err := jsonx.Parse(readText(t, filepath.Join(directory, ".atlas", storage.IndexFileName)))
	if err != nil {
		t.Fatal(err)
	}
	index := parsed.(jsonx.Object)
	entities := map[string]jsonx.Object{}
	for _, value := range member(index, "entities").([]any) {
		entity := value.(jsonx.Object)
		entities[member(entity, "id").(string)] = entity
	}
	claims := map[string]jsonx.Object{}
	claimsAbout := map[string][]jsonx.Object{}
	for _, value := range member(index, "claims").([]any) {
		claim := value.(jsonx.Object)
		claims[member(claim, "id").(string)] = claim
		for _, subject := range stringsOf(member(claim, "subjectIds")) {
			claimsAbout[subject] = append(claimsAbout[subject], claim)
		}
	}
	truthValue, err := jsonx.Parse(readText(t, filepath.Join(examples, japaneseFixture, "ground-truth", "documents.json")))
	if err != nil {
		t.Fatal(err)
	}
	truth := truthValue.(jsonx.Object)
	var measured japaneseMeasured

	for _, entity := range entities {
		switch id := member(entity, "id").(string); {
		case member(entity, "type") == "decision":
			measured.DecisionsExtracted++
		case member(entity, "type") == "requirement":
			measured.RequirementsExtracted++
		case strings.HasPrefix(id, "resource:infra/") || strings.HasPrefix(id, "config:infra/var.") && !strings.Contains(strings.TrimPrefix(id, "config:infra/var."), "/"):
			measured.TerraformExtracted++
		}
	}

	expected := map[string]string{}
	for _, value := range member(truth, "decisions").([]any) {
		row := value.(jsonx.Object)
		id, status := member(row, "id").(string), member(row, "status").(string)
		expected[id] = status
		measured.DecisionsExpected++
		measured.DecisionClaimsExpected += 3
		entity, found := entities[id]
		if !found {
			t.Logf("decision %s was not extracted", id)
			continue
		}
		if member(entity, "status") == status {
			measured.DecisionsCorrect++
		} else {
			t.Logf("decision %s is %s, want %s", id, member(entity, "status"), status)
		}
		claimIs := func(suffix, statement, status string) {
			claim, found := claims["claim:"+id+"/"+suffix]
			switch {
			case !found:
				t.Logf("%s has no %s claim", id, suffix)
			case statement != "" && member(claim, "statement") != statement:
				t.Logf("%s/%s says %q, want %q", id, suffix, member(claim, "statement"), statement)
			case member(claim, "status") != status:
				t.Logf("%s/%s is %s, want %s", id, suffix, member(claim, "status"), status)
			default:
				measured.DecisionClaimsCorrect++
			}
		}
		claimIs("status", "Recorded status: "+member(row, "statusText").(string)+".", "confirmed_fact")
		claimIs("decision", member(row, "decision").(string), status)
		claimIs("context", "", member(row, "context").(string))
	}

	for _, value := range member(truth, "requirements").([]any) {
		row := value.(jsonx.Object)
		id := member(row, "id").(string)
		expected[id] = "confirmed_fact"
		measured.RequirementsExpected++
		entity, found := entities[id]
		if found && member(entity, "description") == member(row, "description") {
			measured.RequirementsCorrect++
		} else {
			t.Logf("requirement %s: %v", id, member(entity, "description"))
		}
	}

	for _, id := range stringsOf(member(truth, "terraform")) {
		measured.TerraformExpected++
		if _, found := entities[id]; found {
			measured.TerraformCorrect++
		} else {
			t.Logf("%s was not extracted", id)
		}
	}

	for id, comment := range textsOf(member(truth, "comments")) {
		measured.Comments++
		found := false
		for _, claim := range claimsAbout[id] {
			if member(claim, "status") == "inference" && strings.Contains(member(claim, "statement").(string), comment) {
				found = true
			}
		}
		if found {
			measured.CommentsFound++
		} else {
			t.Logf("no inference about %s says %q", id, comment)
		}
	}

	// Nothing about a record of the tables is confirmed that the tables leave unconfirmed:
	// neither the injected instructions of the runbook nor anything else upgrades a record.
	for id, status := range expected {
		if status == "confirmed_fact" || status == "confirmed_decision" {
			continue
		}
		if entity := entities[id]; entity != nil && strings.HasPrefix(member(entity, "status").(string), "confirmed") {
			measured.Upgraded++
		}
		if claim := claims["claim:"+id+"/decision"]; claim != nil && strings.HasPrefix(member(claim, "status").(string), "confirmed") {
			measured.Upgraded++
		}
	}

	queries, err := jsonx.Parse(readText(t, filepath.Join(examples, japaneseFixture, "ground-truth", "search-queries.json")))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range queries.([]any) {
		row := value.(jsonx.Object)
		query, want := member(row, "query").(string), member(row, "expect").(string)
		measured.Queries++
		result := atlasIn(t, directory, "search", query, "--limit", "5")
		var ids []string
		hits, _ := member(result, "hits").([]any)
		for _, hit := range hits {
			ids = append(ids, member(hit.(jsonx.Object), "id").(string))
		}
		for position, id := range ids {
			if id == want {
				measured.SearchTop5++
				if position == 0 {
					measured.SearchTop1++
				}
			}
		}
		if len(ids) == 0 || ids[0] != want {
			t.Logf("%q: %v, want %s first", query, ids, want)
		}
	}
	return measured
}
