package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/query"
)

// askableAWSFixture is the AWS fixture with its text allowed to go to a model.
func askableAWSFixture(t *testing.T) *testProject {
	t.Helper()
	p := awsFixtureProject(t)
	p.write(".atlas/config.json", `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Orders (synthetic)","agentExtraction":true}]}`)
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	return p
}

// citing is a model that answers with the first line of the first excerpt it is shown whose
// lines hold none of the words given, quoting it: a sentence the check finds in what it cites.
func citing(avoid ...string) *agent.Fake {
	return &agent.Fake{ID: "fake:citing", Answer: func(request agent.Request) (string, error) {
		start := strings.Index(request.Prompt, query.DataOpen+"\n")
		end := strings.LastIndex(request.Prompt, "\n"+query.DataClose)
		data, err := jsonx.Parse(request.Prompt[start+len(query.DataOpen)+1 : end])
		if err != nil {
			return "", err
		}
		for _, excerpt := range at(data, "excerpts").([]any) {
			lines := at(excerpt, "lines").([]any)
			text := strings.ToLower(jsonx.Stringify(lines, 0))
			if containsAny(text, avoid) {
				continue
			}
			for _, line := range lines {
				said := strings.TrimSpace(strings.Trim(at(line, "text").(string), "#-* "))
				if len(said) < 8 || strings.ContainsAny(said, "`\"{}") {
					continue
				}
				sentence := jsonx.Object{{Key: "text", Value: said}, {Key: "citations", Value: []any{jsonx.Object{
					{Key: "excerpt", Value: at(excerpt, "id")}, {Key: "start", Value: at(line, "n")}, {Key: "end", Value: at(line, "n")}, {Key: "quote", Value: said},
				}}}}
				return jsonx.Stringify(jsonx.Object{{Key: "sentences", Value: []any{sentence}}}, 0), nil
			}
		}
		return `{"sentences":[]}`, nil
	}}
}

func containsAny(text string, words []string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

// An answer whose citations do not name what the question names is not shown, and what it
// offers is about what was asked (ADR 0098, decisions 3 and 4).
func TestAnAnswerThatDoesNotCiteWhatWasAskedIsNotShown(t *testing.T) {
	p := askableAWSFixture(t)
	_, data, _ := p.with(citing("deletion_protection"), "ask", "What does deletion_protection protect?")
	if at(data, "found") != false || jsonx.Stringify(at(data, "offSubject"), 0) != `["deletion_protection"]` {
		t.Fatalf("an answer that does not cite deletion_protection: %s", jsonx.Stringify(data, 0))
	}
	documents, _ := at(data, "suggestions.documents").([]any)
	if len(documents) == 0 || at(documents[0], "path") != "infra/main.tf" {
		t.Errorf("the documents offered: %v", documents)
	}
	for _, rephrasing := range at(data, "suggestions.rephrasings").([]any) {
		if !strings.Contains(rephrasing.(string), "deletion_protection") {
			t.Errorf("offered a question about something else: %q", rephrasing)
		}
	}
	_, text := p.withText(citing("deletion_protection"), "--lang", "ja", "ask", "What does deletion_protection protect?")
	if !strings.Contains(text, "この質問に答える記録は見つかりませんでした。回答が引用した行に deletion_protection が出てきません。") {
		t.Errorf("does not say why:\n%s", text)
	}

	// An answer that cites it is shown.
	_, cited, _ := p.with(citing(), "ask", "What does deletion_protection protect?")
	if sentences, _ := at(cited, "sentences").([]any); len(sentences) > 0 && at(cited, "found") != true {
		t.Errorf("an answer that cites what it names: %s", jsonx.Stringify(cited, 0))
	}
}

// A question of why that nothing answers says where the reason would be written, as the Deep
// Dive does (ADR 0098, decision 4).
func TestAWhyNothingAnswersSaysWhereToWriteIt(t *testing.T) {
	p := askableAWSFixture(t)
	empty := &agent.Fake{ID: "fake:empty", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	_, data, _ := p.with(empty, "ask", "Why is deletion_protection false?")
	if at(data, "suggestions.writeIn.decisions") != "docs/adr" {
		t.Errorf("where to write: %v", at(data, "suggestions"))
	}
	lines, _ := at(data, "suggestions.writeIn.lines").([]any)
	if len(lines) == 0 || !strings.HasPrefix(lines[0].(string), "infra/main.tf:") {
		t.Errorf("the lines that set it: %v", lines)
	}
	_, text := p.withText(empty, "--lang", "ja", "ask", "Why is deletion_protection false?")
	if !strings.Contains(text, "書き足すなら、決定の記録（docs/adr）、または値を設定している行（infra/main.tf:") {
		t.Errorf("does not say where to write:\n%s", text)
	}
	// A question that does not ask why is not told where to write a reason.
	_, plain, _ := p.with(empty, "ask", "What is deletion_protection?")
	if at(plain, "suggestions.writeIn") != nil {
		t.Errorf("told where to write: %v", at(plain, "suggestions"))
	}
}

// Ask says which words of the question it searched for through the vocabulary (ADR 0098,
// decision 5).
func TestAskSaysWhichWordsItFoundThroughTheVocabulary(t *testing.T) {
	p := askableAWSFixture(t)
	empty := &agent.Fake{ID: "fake:empty", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	_, data, _ := p.with(empty, "ask", "冗長 にした理由は？")
	if !strings.Contains(jsonx.Stringify(at(data, "throughVocabulary"), 0), "冗長 → multi-az") {
		t.Errorf("through the vocabulary: %v", at(data, "throughVocabulary"))
	}
	_, text := p.withText(empty, "--lang", "ja", "ask", "冗長 にした理由は？")
	if !strings.Contains(text, "語彙の対応で探した語：冗長 → multi-az") {
		t.Errorf("does not say it:\n%s", text)
	}
}
