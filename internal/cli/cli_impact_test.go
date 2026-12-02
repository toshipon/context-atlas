package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/paritytest"
)

// A module of Go with a package, its test, a package that imports it and a document about a
// file of it (ADR 0063).
func impactProject(t *testing.T) *testProject {
	t.Helper()
	return newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`,
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/stock.go", "package stock\n\n// Count counts.\nfunc Count() int { return 1 }\n",
		"internal/stock/shelf.go", "package stock\n\n// Shelf holds.\nfunc Shelf() int { return 2 }\n",
		"internal/stock/stock_test.go", "package stock\n\nimport \"testing\"\n\nfunc TestCount(t *testing.T) {}\n",
		"internal/api/api.go", "package api\n\nimport \"example.com/kura/internal/stock\"\n\n// Serve serves.\nfunc Serve() int { return stock.Count() }\n",
		"docs/stock.md", "# Stock\n\nSee `internal/stock/stock.go`.\n",
	)
}

func TestTheImpactOfAFileOfCodeListsWhatImportsItsPackageAndItsTests(t *testing.T) {
	p := impactProject(t)
	p.with(nil, "index")
	code, data, _ := p.with(nil, "impact", "file:internal/stock/stock.go")
	if code != 0 {
		t.Fatalf("exit %d %v", code, data)
	}
	if at(data, "groups.code.0") != "dir:internal/stock" || at(data, "groups.code.1") != "file:internal/api/api.go" {
		t.Errorf("the package and what imports it: %v", at(data, "groups"))
	}
	if tests, _ := at(data, "groups.test").([]any); len(tests) != 1 || tests[0] != "file:internal/stock/stock_test.go" {
		t.Errorf("the test of the package, and not its other file: %v", at(data, "groups"))
	}
	if at(data, "counts.test") != float64(1) || at(data, "groups.document.0") != "file:docs/stock.md" {
		t.Errorf("counts %v, groups %v", at(data, "counts"), at(data, "groups"))
	}
	p.catalog = BuiltInDomains
	_, text, _ := p.atlas("impact", "file:internal/stock/stock.go", "--lang", "ja")
	for _, want := range []string{"を変えると、コード 2 件・テスト 1 件・文書 1 件に影響します。", "コードの依存（2）：", "テスト（1）：", "文書（1）："} {
		if !strings.Contains(text, want) {
			t.Errorf("the text to paste says %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "internal/stock/shelf.go") {
		t.Errorf("another file of the package is not affected:\n%s", text)
	}
}

// The impact of the RDS instance of the AWS fixture, as a reader pastes it (ADR 0084): its
// settings folded into the resource they are part of, what bears on the change in sentences with
// their lines, the names of relationships and statuses in the words of the page, and the
// disagreement once.
func TestTheImpactToPasteFoldsSettingsAndSaysWhatBearsOnTheChange(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	_, text, _ := p.builtIn("impact", "resource:infra/aws_db_instance.orders", "--lang", "ja", "--full")
	for _, want := range []string{
		"aws_db_instance.orders (infra/main.tf) を変えると、コード 18 件・テスト 0 件・文書 7 件に影響します。",
		"その中に矛盾が 1 件記録されています。",
		"この変更に関わる決定・チケット・矛盾：",
		"  決定「ADR 0003: Database backup retention」：原文（英語）「Set the backup retention period to 14 days.」",
		"  未クローズのチケット「ORD-57」：Raise database backup retention to 35 days",
		"  矛盾：docs/runbook.md の 5 行目は 7 days としていますが、設定は 14 です。 [docs/runbook.md:5",
		"  1  aws_db_instance.orders (infra/main.tf) の設定 9 件（allocated_storage, backup_retention_period, deletion_protection, engine, identifier, instance_class, …）",
		"  1  aws_security_group.db (infra/main.tf)  経由：割り当ての関係（確定した事実）",
		"  2  aws_security_group.db (infra/main.tf) の設定 7 件（",
		"  1  orders-db (README.md)  経由：実装の関係（推測）",
		"  2  docs/runbook.md  経由：矛盾の関係（矛盾）",
		"  上の矛盾 1 件は解消していません",
		"  import を読む抽出器がなく、3 件のファイルの import を解析していません",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the text to paste says %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"part_of", "confirmed_fact", "contradicts", "config:infra/aws_db_instance.orders/engine", "rel:20/"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the text to paste says %q:\n%s", unwanted, text)
		}
	}
	p.catalog = BuiltInDomains
	_, data := p.json("impact", "resource:infra/aws_db_instance.orders")
	if conflicts, _ := at(data, "conflicts").([]any); len(conflicts) != 1 || !strings.HasPrefix(conflicts[0].(string), "claim:") {
		t.Errorf("one disagreement, the claim's: %v", at(data, "conflicts"))
	}
}

// impact and inspect take a path, the name of a file or the name of a package for an ID, when it
// names one entity, and list the candidates when it names several (Y4).
func TestImpactAndInspectTakeAPathOrANameThatNamesOneEntity(t *testing.T) {
	p := impactProject(t)
	p.with(nil, "index")
	for given, want := range map[string]string{
		"internal/stock/stock.go":   "file:internal/stock/stock.go",
		"./internal/stock/stock.go": "file:internal/stock/stock.go",
		"shelf.go":                  "file:internal/stock/shelf.go",
		"internal/stock/":           "dir:internal/stock",
		"api":                       "dir:internal/api",
	} {
		code, data, _ := p.with(nil, "impact", given)
		if code != 0 || at(data, "target.id") != want {
			t.Errorf("impact %s: exit %d, %v", given, code, at(data, "entity"))
		}
		code, data, _ = p.with(nil, "inspect", given)
		if code != 0 || at(data, "entity.id") != want {
			t.Errorf("inspect %s: exit %d, %v", given, code, at(data, "entity"))
		}
	}
	// Two files are called stock.go nowhere, but two entities end in "stock".
	p.write("internal/stock/stock/stock.go", "package stock\n")
	p.with(nil, "index")
	code, data, _ := p.with(nil, "impact", "stock")
	if code == 0 || at(data, "error.code") != "ambiguous_entity" {
		t.Fatalf("an ambiguous name: exit %d %v", code, data)
	}
	message, _ := at(data, "error.message").(string)
	for _, candidate := range []string{"dir:internal/stock", "dir:internal/stock/stock"} {
		if !strings.Contains(message, candidate) {
			t.Errorf("the candidates lack %s: %s", candidate, message)
		}
	}
	if code, data, _ := p.with(nil, "impact", "nothing.go"); code == 0 || at(data, "error.code") != "unknown_entity" {
		t.Errorf("nothing: exit %d %v", code, data)
	}
	p.catalog = BuiltInDomains
	_, _, text := p.atlas("impact", "stock", "--lang", "ja")
	if !strings.Contains(text, `"stock" に当たるエンティティが 2 件あります`) {
		t.Errorf("the candidates in Japanese:\n%s", text)
	}
}

// idsOf are the identifiers of a list of JSON.
func idsOf(value any) map[string]bool {
	out := map[string]bool{}
	list, _ := value.([]any)
	for _, id := range list {
		if text, ok := id.(string); ok {
			out[text] = true
		}
	}
	return out
}

// A directory of a module is reached by the calls whose source is that directory (ADR 0107): what is
// declared in its files is where the walk starts, and a call depends on what its module declares.
func TestTheImpactOfTheDirectoryOfAModuleListsTheCallsOfItInEachEnvironment(t *testing.T) {
	p := fixture(t, "synthetic-multi-environment-project", "")
	_, data := p.printed("impact", "infra/modules/network")
	code := idsOf(at(data, "groups.code"))
	for _, want := range []string{
		"resource:infra/modules/network/azurerm_virtual_network.main",
		"module:infra/envs/dev/module.network", "module:infra/envs/stg/module.network", "module:infra/envs/prod/module.network",
	} {
		if !code[want] {
			t.Errorf("the impact of the module lacks %s: %v", want, at(data, "groups.code"))
		}
	}
	_, text, _ := p.builtIn("impact", "infra/modules/network", "--lang", "ja")
	for _, want := range []string{"module.network (infra/envs/prod/main.tf)", "module.network (infra/envs/dev/main.tf)", "azurerm_virtual_network.main (infra/modules/network/main.tf)  ここで宣言"} {
		if !strings.Contains(text, want) {
			t.Errorf("the text says %q:\n%s", want, text)
		}
	}
}

// A file is reached through what it declares (ADR 0107): the variables of a file of variables, and the
// settings and the outputs that refer to them.
func TestTheImpactOfAFileListsWhatItDeclaresAndWhatRefersToThat(t *testing.T) {
	p := fixture(t, "synthetic-multi-environment-project", "")
	_, data := p.printed("impact", "infra/envs/prod/variables.tf")
	code := idsOf(at(data, "groups.code"))
	for _, want := range []string{
		"config:infra/envs/prod/var.address_space", "config:infra/envs/prod/var.location",
		"config:infra/envs/prod/module.network/address_space",
		"config:infra/envs/prod/azurerm_resource_group.main/location",
	} {
		if !code[want] {
			t.Errorf("the impact of the file lacks %s: %v", want, at(data, "groups.code"))
		}
	}
	if via := at(data, "dependents.1.via.0.type"); via != "declared_in" {
		t.Errorf("what the file declares is reached as declared in it: %v", at(data, "dependents.1"))
	}
	_, text, _ := p.builtIn("impact", "infra/envs/prod/variables.tf", "--lang", "ja")
	for _, want := range []string{"  1  var.address_space (infra/envs/prod/variables.tf)  ここで宣言", "  2  module.network (infra/envs/prod/main.tf) の設定 2 件（address_space, location）"} {
		if !strings.Contains(text, want) {
			t.Errorf("the text says %q:\n%s", want, text)
		}
	}
}

// Code and tests come first and whole; documents are counted and the first three named, and
// what only a document leads to is not walked (ADR 0107): a long list of decisions that cite one
// another must not cut the code short.
func TestTheImpactSaysCodeAndTestsWholeAndDocumentsByCount(t *testing.T) {
	files := []string{
		"go.mod", "module example.com/kura\n\ngo 1.26\n",
		"internal/stock/stock.go", "package stock\n\n// Count counts.\nfunc Count() int { return 1 }\n",
		"internal/stock/stock_test.go", "package stock\n\nimport \"testing\"\n\nfunc TestCount(t *testing.T) {}\n",
		"internal/api/api.go", "package api\n\nimport \"example.com/kura/internal/stock\"\n\n// Serve serves.\nfunc Serve() int { return stock.Count() }\n",
		"docs/far.md", "# Far\n\nSee `docs/note-1.md`.\n",
	}
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		files = append(files, "docs/note-"+n+".md", "# Note "+n+"\n\nSee `internal/stock/stock.go`. "+strings.Repeat("A long sentence about the stock. ", 40)+"\n")
	}
	p := newProject(t, `{"version":1,"sources":[{"id":"src:project","adapter":"filesystem","root":".","description":"Project files"}]}`, files...)
	p.with(nil, "index")
	_, data, _ := p.with(nil, "impact", "internal/stock/stock.go")
	documents := idsOf(at(data, "groups.document"))
	if len(documents) != 5 || documents["file:docs/far.md"] {
		t.Errorf("the five notes, and not what only a note leads to: %v", at(data, "groups.document"))
	}
	p.catalog = BuiltInDomains
	_, text, _ := p.atlas("impact", "internal/stock/stock.go")
	code, tests, docs := strings.Index(text, "Code and configuration (2):"), strings.Index(text, "Tests (1):"), strings.Index(text, "Documents (5):")
	if code < 0 || tests < code || docs < tests {
		t.Fatalf("code, tests, then documents:\n%s", text)
	}
	if !strings.Contains(text, "  and 2 more documents; --full lists them") || strings.Contains(text, "docs/note-4.md") {
		t.Errorf("three documents are named and the rest counted:\n%s", text)
	}
	_, full, _ := p.atlas("impact", "internal/stock/stock.go", "--full")
	if !strings.Contains(full, "docs/note-5.md") || strings.Contains(full, "more documents") {
		t.Errorf("--full names every document:\n%s", full)
	}
}

// The text of an impact names what it lists by its path, its ticket number and title or its name,
// and says what is unknown in sentences; identifiers are in --json only (ADR 0107).
func TestTheImpactToPasteSaysNoIdentifier(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	_, text, _ := p.builtIn("impact", "infra/main.tf", "--lang", "ja")
	_, resource, _ := p.builtIn("impact", "resource:infra/aws_db_instance.orders", "--lang", "ja", "--full")
	text += resource
	for _, unwanted := range []string{"file:", "dir:", "issue:", "claim:", "decision:", "resource:", "risk:", "component:", "The imports of"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the text says %q:\n%s", unwanted, text)
		}
	}
	for _, want := range []string{
		"infra/main.tf を変えると",
		"  1  docs/runbook.md  経由：参照の関係（確定した事実）",
		"ORD-42: ",
		"import を読む抽出器がなく、",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the text says %q:\n%s", want, text)
		}
	}
	_, data := p.printed("impact", "infra/main.tf")
	if at(data, "target.id") != "file:infra/main.tf" || at(data, "gaps.0.recordId") == nil {
		t.Errorf("the identifiers stay in --json: %v", data)
	}
}

// Each sentence of a record the text of an impact says in Japanese is one the Go code writes
// (ADR 0107): a table of sentences no extractor writes would translate nothing.
func TestTheRecordSentencesInJapaneseAreWrittenByAnExtractor(t *testing.T) {
	var code strings.Builder
	for _, file := range []string{"domaincode/structure.go", "domaindocs/decisions.go", "terraform/terraform.go"} {
		text, err := os.ReadFile(filepath.Join(paritytest.Root(), "internal", file))
		if err != nil {
			t.Fatal(err)
		}
		code.Write(text)
	}
	for _, sentence := range []string{"The imports of README.md were not analysed: no import extractor covers it.", "module.dns is not read from a directory of this source. What it declares, and what its outputs are, is not recorded.", "This decision record has no context section. Why it was decided is not recorded."} {
		if recordInJapanese(sentence) == sentence {
			t.Errorf("not in Japanese: %s", sentence)
		}
	}
	for _, words := range []string{`"The imports of "+path+" were not analysed: "+reason+"."`, `"no import extractor covers it"`, `"This decision record has no context section. Why it was decided is not recorded."`, `" is not read from a directory of this source. What it declares, and what its outputs are, is not recorded."`} {
		if !strings.Contains(code.String(), words) {
			t.Errorf("no extractor writes %s", words)
		}
	}
}
