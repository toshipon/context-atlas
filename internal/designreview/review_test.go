package designreview

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func caseBytes(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("cases", "pr20-adr0189.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func caseModel(t *testing.T) Model {
	t.Helper()
	model, err := Parse(caseBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func TestTheCaseIsAValidExploratoryModel(t *testing.T) {
	model := caseModel(t)
	if model.SchemaVersion != SchemaVersion || !model.Exploratory {
		t.Fatalf("schema %s exploratory %v", model.SchemaVersion, model.Exploratory)
	}
	if model.TiedTo.SHA != "b44842c60add32676489d710e7662ead3ec66f06" {
		t.Fatalf("tied to %s", model.TiedTo.SHA)
	}
	if model.Approval.State != ApprovalHumanRequired {
		t.Fatal(model.Approval.State)
	}
}

func TestAnUnknownFieldIsRefused(t *testing.T) {
	data := append([]byte(nil), caseBytes(t)...)
	// The model is one object. A second key at the top is enough.
	body := strings.TrimSuffix(strings.TrimSpace(string(data)), "}")
	body += `, "accepted": true }`
	if _, err := Parse([]byte(body)); err == nil {
		t.Fatal("an unknown field was accepted")
	}
}

func TestTheViewCannotRecordApproval(t *testing.T) {
	model := caseModel(t)
	model.Approval.State = "granted"
	if _, err := model.Render(); err == nil {
		t.Fatal("a granted approval was rendered")
	}
	model = caseModel(t)
	model.Records[0].Standing = "accepted"
	if _, err := model.Render(); err == nil {
		t.Fatal("an accepted standing was rendered")
	}
	model = caseModel(t)
	model.Exploratory = false
	if _, err := model.Render(); err == nil {
		t.Fatal("a non-exploratory model was rendered")
	}
}

func TestASecretOrAContentHashIsRefused(t *testing.T) {
	for _, title := range []string{
		"password: correcthorse",
		"sha256:0123456789abcdef",
		strings.Repeat("ab", 32),
		"-----BEGIN RSA PRIVATE KEY-----",
		"token: " + strings.Repeat("a", 12),
	} {
		model := caseModel(t)
		model.Title = title
		if _, err := model.Render(); err == nil {
			t.Errorf("rendered a title %q", title)
		}
	}
}

func TestTheSameModelRendersTheSamePage(t *testing.T) {
	model := caseModel(t)
	first, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	second, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("two renders of one model differed")
	}
	model.Title = "A different title for the same records"
	third, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	if third == first {
		t.Fatal("a different title rendered the same page")
	}
}

func TestEveryMaterialConstraintIsOnThePage(t *testing.T) {
	want := []string{
		"c-index-no-hash",
		"c-unverifiable",
		"c-state-no-hash",
		"c-sync-tag",
		"c-hash-not-value",
		"c-full-reindex",
		"c-old-index-reads",
		"c-old-build-rejects",
		"c-declaration-open",
		"c-undetected-open",
		"c-other-document-open",
		"c-commit-id-kept",
		"c-snapshot-kept",
		"c-withheld-text",
		"c-human-approval",
		"c-sources-of-truth",
		"c-no-secret-artifact",
		"c-quiz-not-proof",
		"c-amendment-scope",
	}
	model := caseModel(t)
	got := map[string]Record{}
	for _, record := range model.Records {
		if record.Material {
			got[record.ID] = record
		}
	}
	if len(got) != len(want) {
		t.Fatalf("material set has %d records, want %d", len(got), len(want))
	}
	page, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range want {
		record, ok := got[id]
		if !ok || record.Kind != KindConstraint {
			t.Errorf("%s is not a material constraint", id)
			continue
		}
		if !strings.Contains(page, `data-record="`+id+`"`) || !strings.Contains(page, html.EscapeString(record.Statement)) {
			t.Errorf("%s is missing from the page", id)
		}
	}
	if !strings.Contains(page, sentenceForgot) {
		t.Error("the page does not say a constraint missing from the model is missing from the view")
	}
}

func TestEvidenceStatesStayDistinct(t *testing.T) {
	model := caseModel(t)
	page, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		id, state, text, absent string
	}{
		{"e-reported-707", StateHistoricallyReported, "707", "Independently verified"},
		{"e-reported-713", StateHistoricallyReported, "713", "Independently verified"},
		{"e-verified-architecture", StateIndependentlyVerified, "docs/architecture.md", "Historically reported"},
		{"e-missing-rerun", StateMissing, "did not run the test suite", ""},
		{"e-missing-pnpm-merge", StateMissing, "929e369", ""},
		{"e-unverifiable-lines", StateUnverifiable, "does not invent a substitute check", ""},
		{"e-conflicting-edges", StateConflicting, "15,953", ""},
	}
	for _, check := range checks {
		body := article(t, page, check.id)
		if !strings.Contains(body, `data-evidence-state="`+check.state+`"`) {
			t.Errorf("%s is not marked %s", check.id, check.state)
		}
		if !strings.Contains(body, check.text) {
			t.Errorf("%s does not contain %q", check.id, check.text)
		}
		if check.absent != "" && strings.Contains(body, check.absent) {
			t.Errorf("%s contains %q", check.id, check.absent)
		}
	}
	if strings.Contains(page, "sha256:") || strings.Contains(page, "correcthorse") {
		t.Error("the page contains a content-hash prefix or an example secret")
	}
	for _, phrase := range []string{
		sentenceExploratory, sentenceTruth, sentenceApproval, sentenceQuiz,
		sentenceVerified, sentenceHistorical, sentenceMissing, sentenceConflict, sentenceUnverifiable,
		"929e3690bd071b70920a2e071d4fdb1c7bc001fc",
		"b44842c60add32676489d710e7662ead3ec66f06",
		"https://github.com/toshipon/context-atlas/pull/20",
		"docs/adr/0189-no-hash-of-a-detected-secret.md",
	} {
		if !strings.Contains(page, phrase) {
			t.Errorf("page lacks %q", phrase)
		}
	}
}

func TestThePageAsksForNothing(t *testing.T) {
	page, err := caseModel(t).Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{
		"fetch(", "XMLHttpRequest", "WebSocket", "sendBeacon", "eval(",
		"<script src=", "<link ", "http://", "formaction=",
	} {
		if strings.Contains(page, banned) {
			t.Errorf("page contains %q", banned)
		}
	}
	if !strings.Contains(page, `connect-src &#39;none&#39;`) {
		t.Error("page has no content security policy refusing connections")
	}
	if !strings.Contains(page, `id="mode-reviewer"`) || !strings.Contains(page, `id="mode-author"`) {
		t.Error("both modes are not in the page")
	}
	if !strings.Contains(page, `type="checkbox" disabled`) {
		t.Error("approval can be toggled")
	}
	if !strings.Contains(page, `id="flow-index"`) || !strings.Contains(page, ">Before<") || !strings.Contains(page, ">After<") {
		t.Error("before and after are not both drawn")
	}
}

func TestTheGapReportNamesWhatWasNotSettled(t *testing.T) {
	model := caseModel(t)
	gaps := map[string]Gap{}
	for _, gap := range model.Gaps() {
		gaps[gap.RecordID] = gap
	}
	for _, id := range []string{
		"e-missing-rerun", "e-missing-pnpm-merge", "e-unverifiable-lines", "e-conflicting-edges",
		"dec-index", "dec-repeat", "dec-architecture", "c-declaration-open", "c-undetected-open",
	} {
		if _, ok := gaps[id]; !ok {
			t.Errorf("no gap for %s", id)
		}
	}
	for _, id := range []string{"e-reported-707", "e-reported-713", "e-reported-go", "e-verified-architecture"} {
		if _, ok := gaps[id]; ok {
			t.Errorf("%s was turned into a gap", id)
		}
	}
	page, err := model.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page, `id="author-gaps"`) || !strings.Contains(page, `id="review-gaps"`) {
		t.Error("the gap report is not in both modes")
	}
	if !strings.Contains(page, sentenceNoRequest) {
		t.Error("author mode can be read as sending a review")
	}
}

func TestTheAtlasCommandDoesNotImportThisPackage(t *testing.T) {
	root := filepath.Join("..", "..")
	banned := "github.com/toshipon/context-atlas/internal/designreview"
	for _, dir := range []string{"cmd", filepath.Join("internal", "cli"), filepath.Join("internal", "core"), filepath.Join("internal", "pipeline")} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), banned) {
				t.Errorf("%s imports the exploratory package", path)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func article(t *testing.T, page, id string) string {
	t.Helper()
	start := strings.Index(page, `<article id="rec-`+id+`"`)
	if start < 0 {
		t.Fatalf("no article %s", id)
	}
	end := strings.Index(page[start:], "</article>")
	if end < 0 {
		t.Fatalf("article %s is not closed", id)
	}
	return page[start : start+end]
}
