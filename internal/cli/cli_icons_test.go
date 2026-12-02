package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// An icon pack as a person would put one together from icons they downloaded: these icons are
// made up for the tests.
func packOfIcons(t *testing.T, manifest string, files ...string) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, "icons.json", manifest)
	for i := 0; i+1 < len(files); i += 2 {
		if err := os.WriteFile(filepath.Join(directory, files[i]), []byte(files[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

const madeUpIcon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><script>alert(1)</script><rect width="24" height="24" fill="#3b48cc" onload="alert(1)"/></svg>`

func TestAtlasExploreDrawsTheIconsOfALocalPack(t *testing.T) {
	p := drawioProject(t)
	pack := packOfIcons(t, `{"aws_db_instance": "database.svg", "aws:sns_topic": "topic.svg", "azurerm_key_vault": "vault.svg"}`,
		"database.svg", madeUpIcon, "topic.svg", madeUpIcon, "vault.svg", madeUpIcon)
	code, output := p.json("explore", "--icons", pack)
	expect(t, "exit code", code, 0)
	expect(t, "icons", at(output, "icons.shapes"), 2.0)
	expect(t, "entities with an icon", at(output, "icons.entities"), 2.0)
	html, data := p.embedded(".atlas/explorer.html")
	withIcons, _ := at(data, "icons.entities").(jsonx.Object)
	database, _ := withIcons.Get("resource:network/aws_db_instance.orders")
	topic, _ := withIcons.Get("resource:stack.yaml/Topic")
	expect(t, "the database", database, "aws_db_instance")
	expect(t, "the topic, by its entity type", topic, "aws:sns_topic")
	expect(t, "what is kept of an icon", jsonx.Stringify(at(data, "icons.shapes.aws_db_instance"), 0),
		`{"viewBox":"0 0 24 24","elements":[{"tag":"rect","attrs":{"width":"24","height":"24","fill":"#3b48cc"},"children":[]}]}`)
	if strings.Contains(html, "alert(1)") || strings.Contains(html, pack) {
		t.Error("the page holds what an icon may not, or the place of the pack")
	}

	// Without a pack, the document has no icons.
	p.atlas("explore")
	if _, data = p.embedded(".atlas/explorer.html"); at(data, "icons") != nil {
		t.Errorf("icons without a pack: %v", at(data, "icons"))
	}
}

// A file to share holds no icon: whether one may be passed on is for its licence to say.
func TestAtlasExportTakesNoIconPack(t *testing.T) {
	p := drawioProject(t)
	pack := packOfIcons(t, `{"aws_db_instance": "database.svg"}`, "database.svg", madeUpIcon)
	for _, argv := range [][]string{{"export", "--out", "x.html", "--icons", pack}, {"export", "--format", "drawio", "--out", "x.drawio", "--icons", pack}} {
		if code, _, stderr := p.atlas(argv...); code != 2 || !strings.Contains(stderr, "icons") {
			t.Errorf("%v: %d %q", argv, code, stderr)
		}
	}
}

func TestAnIconPackThatCannotBeReadIsRefused(t *testing.T) {
	p := drawioProject(t)
	outside := filepath.Join(t.TempDir(), "elsewhere.svg")
	if err := os.WriteFile(outside, []byte(madeUpIcon), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, pack := range map[string]string{
		"no manifest":          t.TempDir(),
		"not an object":        packOfIcons(t, `["database.svg"]`),
		"a path out of it":     packOfIcons(t, `{"aws_db_instance": "../database.svg"}`),
		"an absolute path":     packOfIcons(t, `{"aws_db_instance": "`+outside+`"}`),
		"a file that is not":   packOfIcons(t, `{"aws_db_instance": "missing.svg"}`),
		"a file that draws no": packOfIcons(t, `{"aws_db_instance": "empty.svg"}`, "empty.svg", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"/>`),
	} {
		code, output := p.json("explore", "--icons", pack)
		if code != 1 || at(output, "error.code") != "invalid_icons" {
			t.Errorf("%s: %d %v", name, code, output)
		}
		if strings.Contains(jsonx.Stringify(output, 0), pack) {
			t.Errorf("%s: the error names the place of the pack", name)
		}
	}
}
