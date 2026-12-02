package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A module fetched with `git::` is said by the repository, the path and the version it is fixed
// at, in one line; and an impact of the local copy of that module names the environments that
// call the fixed version instead, and why they are left out (the seventh interviews).
func TestAModuleFetchedFromARepositoryIsSaidByItsVersion(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	// prod calls the copy of this repository; dev and stg call the version fixed at v1.4.0.
	prod := p.read("infra/envs/prod/main.tf")
	p.write("infra/envs/prod/main.tf", strings.Replace(prod,
		`source = "git::https://git.example.invalid/kumo/infra.git//infra/modules/keyvault?ref=v1.4.0"`,
		`source = "../../modules/keyvault"`, 1))
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}

	_, text, _ := p.atlas("inspect", "module:infra/envs/dev/module.keyvault")
	if want := "Fetched from: the repository https://git.example.invalid/kumo/infra.git, path infra/modules/keyvault, fixed at v1.4.0"; !strings.Contains(text, want) {
		t.Errorf("inspect does not say where the module is fetched from:\n%s", text)
	}
	_, text, _ = p.atlas("--lang", "ja", "inspect", "module:infra/envs/dev/module.keyvault")
	if want := "取得元：リポジトリ https://git.example.invalid/kumo/infra.git、パス infra/modules/keyvault、固定版 v1.4.0"; !strings.Contains(text, want) {
		t.Errorf("inspect in Japanese:\n%s", text)
	}
	// What is read from this source says nothing of it.
	if _, text, _ = p.atlas("inspect", "module:infra/envs/prod/module.keyvault"); strings.Contains(text, "Fetched from") {
		t.Errorf("a local module:\n%s", text)
	}

	_, text, _ = p.atlas("--lang", "ja", "impact", "infra/modules/keyvault")
	lines := strings.Split(text, "\n")
	if lines[0] != "影響する環境：prod（呼び出し元 1 件）" || lines[1] != "dev・stg はリモートの固定版（v1.4.0）を参照しているため対象外" {
		t.Errorf("the environments of the impact:\n%s", text)
	}
	_, text, _ = p.atlas("impact", "infra/modules/keyvault")
	if lines = strings.Split(text, "\n"); lines[1] != "Not reached: dev, stg (they call the version of the remote repository fixed at v1.4.0)" {
		t.Errorf("in English:\n%s", text)
	}
	_, data := p.json("impact", "infra/modules/keyvault")
	if got := jsonx.Stringify(at(data, "environments"), 0); got != `{"names":["prod"],"callers":1,"notReached":[{"names":["dev","stg"],"repository":"https://git.example.invalid/kumo/infra.git","path":"infra/modules/keyvault","ref":"v1.4.0"}]}` {
		t.Errorf("the environments in JSON: %s", got)
	}
	// A module every environment calls locally leaves none out.
	if _, text, _ = p.atlas("impact", "infra/modules/network"); strings.Contains(text, "Not reached") {
		t.Errorf("network:\n%s", text)
	}
}
