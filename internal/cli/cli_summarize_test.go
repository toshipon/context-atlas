package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

const summarizeSpec = "# 注文システム\n\n## 1. 概要\n\n`api` は注文をキュー `orders` に送る。\n\n## 2. 構成\n\n`worker` が `orders` から受け取る。\n"

const summarizeTerraform = `resource "azurerm_servicebus_queue" "orders" {
  name = "orders"
}
`

func summarizeProject(t *testing.T, optIn bool) *testProject {
	t.Helper()
	extraction := ""
	if optIn {
		extraction = `,"agentExtraction":true`
	}
	return newProject(t, `{"version":1,"sources":[
  {"id":"src:docs","adapter":"filesystem","root":"docs","description":"Docs","sections":true`+extraction+`},
  {"id":"src:infra","adapter":"filesystem","root":"infra","description":"Infra"}]}`,
		"docs/spec.md", summarizeSpec,
		"infra/env/dev/main.tf", summarizeTerraform,
	)
}

func (p *testProject) explanationsFile() []*agent.Explanation {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.directory, ".atlas", "atlas-explanations.json"))
	if err != nil {
		return nil
	}
	return agent.ParseExplanations(string(data))
}

func TestSummarizeNeedsASourceThatOptedIn(t *testing.T) {
	p := summarizeProject(t, false)
	p.with(nil, "index")
	code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake")
	if code == 0 || at(data, "error.code") != "no_source_opted_in" {
		t.Errorf("exit %d %v", code, data)
	}
}

func TestADryRunListsWhatWouldBeSentAndSendsNothing(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	remote := &agent.Fake{ID: "fake:remote", Network: true, Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	code, data, _ := p.with(remote, "summarize", "--provider", "fake", "--dry-run")
	if code != 0 || len(remote.Requests) != 0 || at(data, "dryRun") != true {
		t.Fatalf("exit %d, %d requests: %v", code, len(remote.Requests), data)
	}
	files := at(data, "files").([]any)
	if len(files) == 0 {
		t.Fatal("the plan lists no file")
	}
	for _, file := range files {
		if at(file, "sourceId") != "src:docs" {
			t.Errorf("a file of a source that did not opt in would be sent: %v", file)
		}
	}
	if p.explanationsFile() != nil {
		t.Error("a dry run wrote explanations")
	}
	// Without the network allowed, a provider that reaches it is not asked at all.
	code, data, _ = p.with(remote, "summarize", "--provider", "fake")
	if code == 0 || at(data, "error.code") != "network_not_allowed" || len(remote.Requests) != 0 {
		t.Errorf("exit %d %v", code, data)
	}
}

func TestSummarizeKeepsOnlyCitedSentencesApartFromTheIndex(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	before := p.read(".atlas/atlas-index.json")
	fake := agent.NewFakeExplainer()
	code, data, _ := p.with(fake, "summarize", "--provider", "fake", "--lang", "ja")
	if code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	if p.read(".atlas/atlas-index.json") != before {
		t.Error("summarize changed the index")
	}
	explanations := p.explanationsFile()
	if len(explanations) == 0 || int(at(data, "asked").(float64)) != len(fake.Requests) {
		t.Fatalf("%d explanations, %d requests: %v", len(explanations), len(fake.Requests), data)
	}
	for _, explanation := range explanations {
		if explanation.Language != "ja" || explanation.Provider != agent.FakeExplainerID {
			t.Errorf("%+v", explanation)
		}
		for _, sentence := range explanation.Sentences {
			if strings.Contains(sentence.Text, "made-up-term") || len(sentence.Citations) == 0 {
				t.Errorf("a sentence the check must drop was kept: %+v", sentence)
			}
			for _, citation := range sentence.Citations {
				if citation.SourceID != "src:docs" {
					t.Errorf("a citation of a source that did not opt in: %+v", citation)
				}
			}
		}
	}
	if at(data, "dropped.term_not_in_cited_lines") == nil || at(data, "dropped.unknown_excerpt") == nil {
		t.Errorf("what was dropped is not reported: %v", at(data, "dropped"))
	}
	// The log holds every prompt sent, and the answer to it.
	logs, _ := filepath.Glob(filepath.Join(p.directory, ".atlas", "summarize-log", "*.jsonl"))
	if len(logs) != 1 {
		t.Fatalf("logs %v", logs)
	}
	data2, _ := os.ReadFile(logs[0])
	if strings.Count(string(data2), "\n") != len(fake.Requests) || !strings.Contains(string(data2), `"answer"`) {
		t.Errorf("the log: %s", data2)
	}

	// Nothing changed: nothing is asked again.
	again := agent.NewFakeExplainer()
	code, data, _ = p.with(again, "summarize", "--provider", "fake", "--lang", "ja")
	if code != 0 || len(again.Requests) != 0 || at(data, "asked") != float64(0) {
		t.Errorf("asked again %d times: %v", len(again.Requests), data)
	}
	// Another language is asked for and kept beside the first.
	english := agent.NewFakeExplainer()
	p.with(english, "summarize", "--provider", "fake", "--lang", "en")
	languages := map[string]int{}
	for _, explanation := range p.explanationsFile() {
		languages[explanation.Language]++
	}
	if len(english.Requests) == 0 || languages["ja"] != languages["en"] {
		t.Errorf("%v", languages)
	}

	// A change to a document asks again for what rests on it, and nothing else.
	p.write("docs/spec.md", strings.Replace(summarizeSpec, "受け取る", "受信する", 1))
	p.with(nil, "index")
	changed := agent.NewFakeExplainer()
	p.with(changed, "summarize", "--provider", "fake", "--lang", "ja")
	if len(changed.Requests) == 0 || len(changed.Requests) >= len(fake.Requests)+1 {
		t.Errorf("after a change: %d requests of %d", len(changed.Requests), len(fake.Requests))
	}
}

func TestLimitsLeaveExplanationsOut(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	code, data, _ := p.with(fake, "summarize", "--provider", "fake", "--max-requests", "1")
	if code != 0 || len(fake.Requests) != 1 {
		t.Fatalf("exit %d, %d requests", code, len(fake.Requests))
	}
	reasons := map[any]int{}
	for _, item := range at(data, "plan").([]any) {
		reasons[at(item, "reason")]++
	}
	if reasons["max_requests"] == 0 {
		t.Errorf("%v", reasons)
	}
	// What a limit left out is left for the next run, and said so (ADR 0036).
	if at(data, "nextRun") != float64(reasons["max_requests"]+reasons["max_tokens"]+reasons["max_files"]) {
		t.Errorf("next run: %v, reasons %v", at(data, "nextRun"), reasons)
	}
	forget := func() {
		if err := os.Remove(filepath.Join(p.directory, ".atlas", "atlas-explanations.json")); err != nil {
			t.Fatal(err)
		}
	}
	forget()
	_, text := p.withText(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--max-requests", "1", "--lang", "en")
	if !strings.Contains(text, "Left for the next run: ") || !strings.Contains(text, "run atlas summarize again") {
		t.Errorf("the text does not say what is left for the next run:\n%s", text)
	}
	forget()
	_, japanese := p.withText(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--max-requests", "1", "--lang", "ja")
	if !strings.Contains(japanese, "次回に回しました") {
		t.Errorf("the Japanese text does not say what is left for the next run:\n%s", japanese)
	}
	p.catalog = BuiltInDomains
	if code, _, stderr := p.atlas("summarize", "--provider", "fake", "--concurrency", "99"); code != exitUsage || !strings.Contains(stderr, "--concurrency") {
		t.Errorf("a concurrency beyond the limit: %d %s", code, stderr)
	}
}

func TestTheProviderIsNamed(t *testing.T) {
	p := summarizeProject(t, true)
	p.catalog = BuiltInDomains
	p.atlas("index")
	if code, _, stderr := p.atlas("summarize"); code != exitUsage || !strings.Contains(stderr, "--provider") {
		t.Errorf("exit %d %s", code, stderr)
	}
	var stdout strings.Builder
	code := Main([]string{"summarize", "--provider", "anthropic", "--json"}, IO{Cwd: p.directory, Stdout: func(s string) { stdout.WriteString(s) }, Stderr: func(string) {}, Now: func() string { return p.now }, Catalog: BuiltInDomains, Getenv: func(string) string { return "" }})
	parsed, _ := jsonx.Parse(stdout.String())
	if code == 0 || at(parsed, "error.code") != "provider_not_ready" {
		t.Errorf("exit %d %s", code, stdout.String())
	}
}

// A module of many long declarations called in two environments (ADR 0028): the prompt of its
// component is held to its share and the environments are asked for first.
func TestAComponentPromptIsHeldToItsShare(t *testing.T) {
	var module strings.Builder
	for i := range 20 {
		fmt.Fprintf(&module, "resource \"azurerm_storage_account\" \"s%02d\" {\n", i)
		for line := range 38 {
			fmt.Fprintf(&module, "  setting_%02d = \"a value long enough to be a line of a real declaration, number %02d of %02d\"\n", line, line, i)
		}
		module.WriteString("}\n\n")
	}
	call := "module \"big\" {\n  source = \"../../modules/big\"\n}\n"
	p := newProject(t, `{"version":1,"sources":[{"id":"src:infra","adapter":"filesystem","root":".","description":"Infra","agentExtraction":true,"tfvars":true,"sections":true}]}`,
		"docs/spec.md", summarizeSpec,
		"infra/env/dev/main.tf", call+"variable \"tier\" {}\n",
		"infra/env/dev/terraform.tfvars", "tier = \"small\"\n",
		"infra/env/prod/main.tf", call+"variable \"tier\" {}\n",
		"infra/env/prod/terraform.tfvars", "tier = \"large\"\n",
		"infra/modules/big/main.tf", module.String(),
	)
	p.with(nil, "index")
	code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--dry-run")
	if code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	var kinds []string
	for _, item := range at(data, "plan").([]any) {
		kinds = append(kinds, at(item, "kind").(string))
		if at(item, "state") != "ask" {
			t.Errorf("%v is not asked: %v", at(item, "kind"), at(item, "reason"))
		}
		if tokens := at(item, "estimatedTokens").(float64); at(item, "kind") == "component" && (tokens > maxComponentTokens || tokens < maxComponentTokens/2) {
			t.Errorf("the prompt of a component holds about %v tokens", tokens)
		}
	}
	// The pages of the wiki of their own come before the components (ADR 0039), with what each
	// layer of the drawing is (ADR 0042).
	if strings.Join(kinds, " ") != "project architecture environments pointers wiki-page wiki-page wiki-section wiki-page wiki-page component" {
		t.Errorf("planned %v", kinds)
	}
}

// planOfKind is what a dry run of summarize would send for one kind: the file and the lines of
// each excerpt.
func planOfKind(t *testing.T, p *testProject, kind string) []string {
	t.Helper()
	code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--dry-run", "--kind", kind)
	if code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	var out []string
	for _, item := range at(data, "plan").([]any) {
		for _, excerpt := range at(item, "excerpts").([]any) {
			out = append(out, fmt.Sprintf("%v:%v-%v", at(excerpt, "path"), at(excerpt, "lines.start"), at(excerpt, "lines.end")))
		}
	}
	return out
}

// The explanation of the project rests on what says what the system is (ADR 0029): the README
// at the top first, the overview, the users and the features of the requirements, and no more
// than a share of the prompt from one document however many of its headings match.
func TestTheProjectIsPlannedByWhatAPartOfADocumentIsFor(t *testing.T) {
	var api strings.Builder
	api.WriteString("# API要件定義書\n\n## 1. 共通仕様\n\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&api, "### 1.%d 仕様の要件 %d\n\n要件 %d の内容。\n\n", i, i, i)
	}
	api.WriteString("### 1.31 User-Agent\n\n`User-Agent` を付ける。\n")
	p := newProject(t, `{"version":1,"sources":[{"id":"src:docs","adapter":"filesystem","root":".","description":"Docs","sections":true,"agentExtraction":true}]}`,
		"README.md", "# 注文サービス\n\n注文を受け付けるサービスのドキュメント。\n",
		"docs/API要件定義書.md", api.String(),
		"docs/要件定義書.md", "# 要件定義書\n\n## 1. 概要\n\n注文を受け付ける。\n\n## 2. 利用者\n\n店舗の担当者。\n\n## 3. 機能一覧\n\n注文、取消。\n",
	)
	p.with(nil, "index")
	plan := planOfKind(t, p, "project")
	if len(plan) == 0 || !strings.HasPrefix(plan[0], "README.md:1-") {
		t.Fatalf("the README at the top is not first: %v", plan)
	}
	fromAPI := 0
	for _, excerpt := range plan {
		if strings.HasPrefix(excerpt, "docs/API要件定義書.md:") {
			fromAPI++
		}
	}
	for _, want := range []string{"docs/要件定義書.md:3-5", "docs/要件定義書.md:7-9", "docs/要件定義書.md:11-13"} {
		if !slices.Contains(plan, want) {
			t.Errorf("%s is not planned: %v", want, plan)
		}
	}
	// A share of 24 excerpts: six.
	if fromAPI > 6 {
		t.Errorf("%d excerpts of one document: %v", fromAPI, plan)
	}
	// `User-Agent` names no user.
	if slices.Contains(plan, "docs/API要件定義書.md:65-67") {
		t.Errorf("a heading of User-Agent was taken for the users: %v", plan)
	}
	// No excerpt shows lines another one shows.
	for i, a := range plan {
		for j, b := range plan {
			if i != j && within(b, a) {
				t.Errorf("%s lies within %s", b, a)
			}
		}
	}
}

// within says whether the lines of one excerpt, as file:start-end, lie within another's.
func within(inner, outer string) bool {
	var innerFile, outerFile string
	var is, ie, os, oe int
	innerFile, innerLines, _ := strings.Cut(inner, ":")
	outerFile, outerLines, _ := strings.Cut(outer, ":")
	fmt.Sscanf(innerLines, "%d-%d", &is, &ie)
	fmt.Sscanf(outerLines, "%d-%d", &os, &oe)
	return innerFile == outerFile && os <= is && ie <= oe
}

// The explanation of the architecture rests on the design documents of the whole system and on
// a declaration of every component, before a design document of one feature (ADR 0029).
func TestTheArchitectureIsPlannedForTheWholeSystem(t *testing.T) {
	var batch strings.Builder
	batch.WriteString("# Batch設計書_取込\n\n## 1. 処理フロー\n\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&batch, "### 1.%d データ構成 %d\n\n手順 %d。\n\n", i, i, i)
	}
	p := newProject(t, `{"version":1,"sources":[{"id":"src:all","adapter":"filesystem","root":".","description":"All","sections":true,"agentExtraction":true}]}`,
		"docs/設計/Batch設計書_取込.md", batch.String(),
		"docs/設計/システム構成.md", "# システム構成\n\n## 1. 全体構成\n\n`front` が `api` に渡す。\n\n## 2. ネットワーク\n\n入口は一つ。\n",
		"infra/env/dev/main.tf", "module \"front\" {\n  source = \"../../modules/front\"\n  api = module.api.host\n}\n\nmodule \"api\" {\n  source = \"../../modules/api\"\n}\n",
		"infra/modules/front/main.tf", "resource \"azurerm_cdn_frontdoor_profile\" \"main\" {\n  name = \"front\"\n}\n\nvariable \"api\" {}\n",
		"infra/modules/api/main.tf", "resource \"azurerm_container_app\" \"api\" {\n  name = \"api\"\n}\n\noutput \"host\" {\n  value = azurerm_container_app.api.name\n}\n",
	)
	p.with(nil, "index")
	plan := planOfKind(t, p, "architecture")
	// The document is short: its title holds both its parts.
	if len(plan) < 3 || plan[0] != "docs/設計/システム構成.md:1-9" {
		t.Fatalf("the structure of the whole is not first: %v", plan)
	}
	for _, want := range []string{"infra/env/dev/main.tf:1-4", "infra/env/dev/main.tf:6-8"} {
		if !slices.Contains(plan, want) {
			t.Errorf("the call of a component is not planned: %s in %v", want, plan)
		}
	}
	fromBatch := 0
	for _, excerpt := range plan {
		if strings.HasPrefix(excerpt, "docs/設計/Batch") {
			fromBatch++
		}
	}
	// A share of 24 excerpts: four.
	if fromBatch > 4 {
		t.Errorf("%d excerpts of the design of one feature: %v", fromBatch, plan)
	}
}

// An answer that cannot be used is asked for once more, both prompts are in the log, and why
// each could not be used is counted (ADR 0029). What still cannot be used is never kept.
func TestAnUnusableAnswerIsAskedAgainAndSaidWhy(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	fake := &agent.Fake{ID: "fake:chatty", Answer: func(request agent.Request) (string, error) {
		if strings.Contains(request.Prompt, "could not be used") {
			// In the form a page of the wiki is asked for, or the form of the others.
			if strings.Contains(request.Prompt, `{"sections":[{"heading"`) {
				return "```json\n{\"sections\":[]}\n```", nil
			}
			return "```json\n{\"sentences\":[]}\n```", nil
		}
		return "Sure, here is what the excerpts say about the system.", nil
	}}
	code, data, _ := p.with(fake, "summarize", "--provider", "fake", "--lang", "ja")
	asked := int(at(data, "asked").(float64))
	if code != 0 || asked == 0 || len(fake.Requests) != 2*asked || at(data, "retried") != float64(asked) || len(at(data, "failed").(jsonx.Object)) != 0 {
		t.Fatalf("exit %d, %d requests: %v", code, len(fake.Requests), data)
	}
	logs, _ := filepath.Glob(filepath.Join(p.directory, ".atlas", "summarize-log", "*.jsonl"))
	text, _ := os.ReadFile(logs[0])
	if strings.Count(string(text), "\n") != len(fake.Requests) || strings.Count(string(text), `"unusable":"not_json"`) != asked {
		t.Errorf("the log:\n%s", text)
	}

	never := &agent.Fake{ID: "fake:never", Answer: func(agent.Request) (string, error) { return `{"sentences":"none"}`, nil }}
	code, data, _ = p.with(never, "summarize", "--provider", "fake", "--lang", "en")
	asked = int(at(data, "asked").(float64))
	if code != 0 || at(data, "failed.invalid_response") != float64(asked) || at(data, "unusable.schema") != float64(asked) || len(never.Requests) != 2*asked {
		t.Errorf("exit %d, %d requests: %v", code, len(never.Requests), data)
	}
	for _, explanation := range p.explanationsFile() {
		if explanation.Language == "en" {
			t.Errorf("an answer that could not be used was kept: %+v", explanation)
		}
	}
}

// A feature is named to a model only when its documents are of a source whose text may be sent
// (ADR 0029): the feature list given to the summary of the project and the explanations of
// features leave out the features of a source that did not opt in.
func TestAFeatureOfASourceThatDidNotOptInIsNotSent(t *testing.T) {
	requirement := "# アプリ要件 %s 要件定義書\n\n## 1. 概要\n\n%s を使う。\n"
	p := newProject(t, `{"version":1,"sources":[
  {"id":"src:open","adapter":"filesystem","root":"open","description":"Open","features":true,"agentExtraction":true},
  {"id":"src:closed","adapter":"filesystem","root":"closed","description":"Closed","features":true}]}`,
		"open/02_要件定義/アプリ要件_公開機能要件定義書.md", fmt.Sprintf(requirement, "公開機能", "公開機能"),
		"closed/02_要件定義/アプリ要件_秘密機能要件定義書.md", fmt.Sprintf(requirement, "秘密機能", "秘密機能"),
	)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	if code, data, _ := p.with(fake, "summarize", "--provider", "fake", "--lang", "ja"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	sent := ""
	for _, request := range fake.Requests {
		sent += request.Prompt
	}
	if !strings.Contains(sent, "公開機能") || strings.Contains(sent, "秘密機能") {
		t.Errorf("what was sent names the features as %t, %t", strings.Contains(sent, "公開機能"), strings.Contains(sent, "秘密機能"))
	}
}

// What a run could not explain is in the file of explanations (ADR 0029): what a limit left out,
// and what failed with why; and the explorer is told.
func TestWhatCouldNotBeExplainedIsWritten(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	never := &agent.Fake{ID: "fake:never", Answer: func(agent.Request) (string, error) { return "no JSON here", nil }}
	if code, data, _ := p.with(never, "summarize", "--provider", "fake", "--lang", "ja", "--max-requests", "1"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	text := p.read(".atlas/atlas-explanations.json")
	gaps := agent.ParseGaps(text)
	reasons := map[string]int{}
	for _, gap := range gaps {
		reasons[gap.Reason+" "+gap.Detail]++
		if gap.Language != "ja" {
			t.Errorf("%+v", gap)
		}
	}
	if reasons["invalid_response not_json"] != 1 || reasons["max_requests "] == 0 {
		t.Errorf("the gaps: %v", reasons)
	}
	p.with(nil, "explore")
	if page := p.read(".atlas/explorer.html"); !strings.Contains(page, `"reason":"invalid_response"`) && !strings.Contains(page, `"reason": "invalid_response"`) {
		t.Error("the explorer is not told what could not be explained")
	}
}

// A provider that fails (ADR 0040): asked once more in the run; what still fails is a gap that says
// why (a timeout or another failure) and a line of the log that says what the provider said of
// it; the next run asks for that and for nothing that did not change, and fills it.
func TestAPageAProviderFailedIsWrittenByTheNextRun(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	down := &agent.Fake{ID: "fake:down", Answer: func(request agent.Request) (string, error) {
		if strings.Contains(request.Prompt, `"kind":"wiki-page","subject":"overview"`) {
			return "", errors.New("the program failed or was stopped")
		}
		return fake.Answer(request)
	}}
	code, data, _ := p.with(down, "summarize", "--provider", "fake", "--lang", "ja")
	if code != 0 || at(data, "failed.provider_error") != float64(1) || at(data, "unusable.failed") != float64(1) {
		t.Fatalf("exit %d %v", code, data)
	}
	failed := func() []agent.Gap {
		var out []agent.Gap
		for _, gap := range agent.ParseGaps(p.read(".atlas/atlas-explanations.json")) {
			if gap.Reason == "provider_error" {
				out = append(out, gap)
			}
		}
		return out
	}
	if gaps := failed(); len(gaps) != 1 || gaps[0].Kind != "wiki-page" || gaps[0].Subject != "overview" || gaps[0].Detail != agent.ProviderFailed {
		t.Errorf("the gaps: %+v", gaps)
	}
	logs, _ := filepath.Glob(filepath.Join(p.directory, ".atlas", "summarize-log", "*.jsonl"))
	if len(logs) != 1 || strings.Count(p.read(".atlas/summarize-log/"+filepath.Base(logs[0])), `"error":"the program failed or was stopped"`) != 2 {
		t.Errorf("the log does not say what failed, twice")
	}
	code, data, _ = p.with(fake, "summarize", "--provider", "fake", "--lang", "ja")
	if code != 0 || at(data, "asked") != float64(1) || len(at(data, "failed").(jsonx.Object)) != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	if gaps := failed(); len(gaps) != 0 {
		t.Errorf("still a gap: %+v", gaps)
	}
}

// A line of what a package is for and the title of a decision record may be said again in the
// reader's language by a model, cited and checked, only when the run names those kinds
// (ADR 0120).
func TestARoleAndADecisionTitleAreSummarizedOnlyWhenAsked(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files","agentExtraction":true}]}`,
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/doc.go", "// Package stock counts what is on the shelves.\npackage stock\n",
		"docs/adr/0001-one-port.md", "# ADR 0001: The server listens on one port\n\n## Status\n\nAccepted.\n\n## Decision\n\nOne port.\n",
	)
	p.with(nil, "index")
	kinds := func() map[string][]*agent.Explanation {
		out := map[string][]*agent.Explanation{}
		for _, explanation := range p.explanationsFile() {
			out[explanation.Kind] = append(out[explanation.Kind], explanation)
		}
		return out
	}
	if code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--lang", "ja"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	if found := kinds(); len(found[agent.ExplainRole])+len(found[agent.ExplainDecisionTitle]) != 0 {
		t.Errorf("a run that does not name them asks for none: %v", found)
	}
	fake := agent.NewFakeExplainer()
	if code, data, _ := p.with(fake, "summarize", "--provider", "fake", "--lang", "ja", "--kind", "role", "--kind", "decision-title"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	found := kinds()
	if len(found[agent.ExplainRole]) != 1 || found[agent.ExplainRole][0].Subject != "dir:internal/stock" {
		t.Fatalf("one role, of the directory: %+v", found[agent.ExplainRole])
	}
	if len(found[agent.ExplainDecisionTitle]) != 1 || found[agent.ExplainDecisionTitle][0].Subject != "decision:adr-0001" {
		t.Fatalf("one title, of the decision record: %+v", found[agent.ExplainDecisionTitle])
	}
	for _, explanation := range append(found[agent.ExplainRole], found[agent.ExplainDecisionTitle]...) {
		if len(explanation.Sentences) != 1 || len(explanation.Sentences[0].Citations) == 0 {
			t.Errorf("one sentence, cited: %+v", explanation)
		}
	}
	role := found[agent.ExplainRole][0].Sentences[0].Citations[0]
	if role.Path != "internal/stock/doc.go" || role.Start != 1 {
		t.Errorf("the role cites the comment it says again: %+v", role)
	}
	title := found[agent.ExplainDecisionTitle][0].Sentences[0].Citations[0]
	if title.Path != "docs/adr/0001-one-port.md" || title.Start != 1 || title.End != 1 {
		t.Errorf("the title cites the line of the title: %+v", title)
	}
	// A run that does not ask for a kind keeps what an earlier run wrote of it.
	if code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--lang", "ja", "--kind", "decision-title"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	if code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--lang", "ja"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	if again := kinds(); len(again[agent.ExplainRole]) != 1 || len(again[agent.ExplainDecisionTitle]) != 1 {
		t.Errorf("runs of other kinds keep the roles and the titles: %d, %d", len(again[agent.ExplainRole]), len(again[agent.ExplainDecisionTitle]))
	}
	// The sentence is shown next to the name of the directory: a name the lines do not write
	// would fail the check (seen on this repository: `internal/core` for "Package core").
	roles := 0
	for _, request := range fake.Requests {
		if !strings.Contains(request.Prompt, "what this directory of code is for") {
			continue
		}
		roles++
		if !strings.Contains(request.Prompt, "Write exactly one sentence.") || !strings.Contains(request.Prompt, "Do not write the name of the directory") {
			t.Errorf("the prompt of a role asks for one sentence without the name of the directory:\n%s", request.Prompt)
		}
	}
	if roles != 1 {
		t.Errorf("one prompt of a role, not %d", roles)
	}
}

// What was written from lines that changed since says which sources changed, and only what was
// written from them says so (the seventh interviews: the wiki said its sources changed on 19
// pages, and never which).
func TestAnExplanationSaysWhichOfItsSourcesChanged(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	if code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake"); code != 0 {
		t.Fatalf("summarize: %v", data)
	}
	changed := func() map[string]string {
		p.with(nil, "export", "--out", "explorer.html")
		_, document := p.embedded("explorer.html")
		out := map[string]string{}
		items, _ := at(document, "explanations.items").([]any)
		for _, item := range items {
			key := at(item, "kind").(string) + ":" + at(item, "subject").(string)
			sources, _ := at(item, "changedSources").([]any)
			if (at(item, "stale") == nil) != (sources == nil) {
				t.Errorf("%s: stale %v, changed sources %v", key, at(item, "stale"), sources)
			}
			if sources != nil {
				out[key] = jsonx.Stringify(sources, 0)
			}
		}
		return out
	}
	for key, sources := range changed() {
		if sources != "" {
			t.Errorf("%s says %s changed before anything did", key, sources)
		}
	}
	// A full rebuild of what did not change changes no source.
	p.with(nil, "index", "--full")
	for key, sources := range changed() {
		if sources != "" {
			t.Errorf("%s says %s changed after a full rebuild", key, sources)
		}
	}
	// A line given and not cited changes nothing a reader reads (the eighth interviews).
	p.write("docs/spec.md", strings.Replace(summarizeSpec, "`worker` が `orders` から受け取る。", "`worker` が `orders` から 2 件ずつ受け取る。", 1))
	p.with(nil, "index")
	// The overview was given the line and cites another.
	if sources := changed()["wiki-page:overview"]; sources != "[]" {
		t.Errorf("the overview says %s changed, though no line it cites did", sources)
	}
	p.write("docs/spec.md", strings.Replace(summarizeSpec, "`api` は注文をキュー `orders` に送る。", "`api` は注文をキュー `orders` に 1 件ずつ送る。", 1))
	p.with(nil, "index")
	stale := 0
	for key, sources := range changed() {
		if sources == "[]" {
			continue
		}
		if sources != "" {
			stale++
			if sources != `[{"sourceId":"src:docs","path":"spec.md"}]` {
				t.Errorf("%s says %s changed", key, sources)
			}
		}
	}
	if stale == 0 {
		t.Error("nothing says that spec.md changed")
	}
}

// What a decision record decides was shown as the English of its source, twice marked as the
// original (the interviews of 2026-12-03). A run that names `decision-line` asks for one sentence
// of what each decision record decides or proposes, from the lines of its decision, cited and
// checked as every explanation is; a run that does not name it sends nothing of it.
func TestWhatADecisionDecidesIsSummarizedOnlyWhenAsked(t *testing.T) {
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files","agentExtraction":true}]}`,
		"docs/adr/0001-one-port.md", "# ADR 0001: The server listens on one port\n\n## Status\n\nAccepted.\n\n## Decision\n\nThe server listens on one port, 8080, for every request.\n",
		"docs/adr/0002-two-ports.md", "# ADR 0002: A second port for health checks\n\n## Status\n\nProposed.\n\n## Decision\n\nHealth checks get a port of their own.\n",
	)
	p.with(nil, "index")
	fake := agent.NewFakeExplainer()
	if code, data, _ := p.with(fake, "summarize", "--provider", "fake", "--lang", "ja"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	for _, explanation := range p.explanationsFile() {
		if explanation.Kind == agent.ExplainDecisionLine {
			t.Errorf("a run that does not name it asks for it: %+v", explanation)
		}
	}
	if code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake", "--lang", "ja", "--kind", "decision-line"); code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	subjects := map[string]string{}
	for _, explanation := range p.explanationsFile() {
		if explanation.Kind != agent.ExplainDecisionLine {
			continue
		}
		if len(explanation.Sentences) != 1 || len(explanation.Sentences[0].Citations) == 0 {
			t.Errorf("one sentence, cited: %+v", explanation)
			continue
		}
		citation := explanation.Sentences[0].Citations[0]
		subjects[explanation.Subject] = citation.Path + ":" + strconv.Itoa(citation.Start)
	}
	if subjects["decision:adr-0001"] == "" || subjects["decision:adr-0002"] == "" {
		t.Errorf("a line of each decision record, the proposed one too: %v", subjects)
	}
	if strings.HasSuffix(subjects["decision:adr-0001"], ":1") {
		t.Errorf("the line rests on the decision, not on the title: %v", subjects)
	}
}

// The Markdown of the wiki said its sources changed on 19 pages, naming none, also on a page that
// cites no line that changed, and did not say how that differs from what `status --changes` calls
// changed (the eighth interviews). A page says it only when lines it cites changed, names their
// files, and the README says how it differs from status --changes.
func TestTheWikiNamesTheSourcesThatChangedOnlyOnThePagesThatCiteThem(t *testing.T) {
	p := summarizeProject(t, true)
	p.with(nil, "index")
	if code, data, _ := p.with(agent.NewFakeExplainer(), "summarize", "--provider", "fake"); code != 0 {
		t.Fatalf("summarize: %v", data)
	}
	p.write("docs/spec.md", strings.Replace(summarizeSpec, "`api` は注文をキュー `orders` に送る。", "`api` は注文をキュー `orders` に 1 件ずつ送る。", 1))
	p.with(nil, "index")
	for _, lang := range []string{"ja", "en"} {
		out := "wiki-" + lang
		if code, data, _ := p.with(nil, "export", "--format", "wiki", "--out", out, "--lang", lang); code != 0 {
			t.Fatalf("export: %v", data)
		}
		note := map[string]string{"ja": "出典がその後変わっています", "en": "Stale:"}[lang]
		entries, err := os.ReadDir(filepath.Join(p.directory, out))
		if err != nil {
			t.Fatal(err)
		}
		stale := 0
		for _, entry := range entries {
			if entry.Name() == "README.md" {
				continue
			}
			text := p.read(out + "/" + entry.Name())
			for _, line := range strings.Split(text, "\n") {
				if !strings.Contains(line, note) {
					continue
				}
				stale++
				if !strings.Contains(line, "spec.md") || !strings.Contains(text, "`spec.md:") {
					t.Errorf("%s %s: %q", lang, entry.Name(), line)
				}
			}
		}
		if stale == 0 {
			t.Errorf("%s: no page says that spec.md changed", lang)
		}
		if readme := p.read(out + "/README.md"); !strings.Contains(readme, "status --changes") {
			t.Errorf("%s: the README does not say how it differs from status --changes:\n%s", lang, readme)
		}
	}
}
