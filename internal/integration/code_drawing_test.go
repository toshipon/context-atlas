package integration

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A project of code with no drawing in a document and no infrastructure (ADR 0055): the wiki
// draws its packages and what they import. What the Go fixture holds, read by hand from its
// files: cmd/kura imports internal/api, internal/config and internal/store; internal/api imports
// internal/store and pkg/money; internal/store imports pkg/money. internal/store/memstore is
// imported by a test only, internal/legacy by nothing, and tools/gen is a tool.

// drawingOf is a drawing of the wiki as "layer label" boxes and "from → to" arrows by label.
func drawingOf(t *testing.T, drawing jsonx.Object) (string, []string, []string) {
	t.Helper()
	source, _ := drawing.Get("source")
	layers, _ := drawing.Get("layers")
	roles := map[string]string{}
	for _, layer := range layers.([]any) {
		id, _ := layer.(jsonx.Object).Get("id")
		role, _ := layer.(jsonx.Object).Get("role")
		named, found := layer.(jsonx.Object).Get("named")
		roles[id.(string)] = role.(string)
		if found {
			roles[id.(string)] += "/" + named.(string)
		}
	}
	boxesOf, _ := drawing.Get("boxes")
	label := map[string]string{}
	var boxes []string
	for _, box := range boxesOf.([]any) {
		id, _ := box.(jsonx.Object).Get("id")
		name, _ := box.(jsonx.Object).Get("label")
		layer, _ := box.(jsonx.Object).Get("layer")
		label[id.(string)] = name.(string)
		boxes = append(boxes, roles[layer.(string)]+" "+name.(string))
	}
	arrowsOf, _ := drawing.Get("arrows")
	var arrows []string
	for _, arrow := range arrowsOf.([]any) {
		from, _ := arrow.(jsonx.Object).Get("from")
		to, _ := arrow.(jsonx.Object).Get("to")
		name := func(id string) string {
			if found, known := label[id]; known {
				return found
			}
			return id
		}
		arrows = append(arrows, name(from.(string))+" → "+name(to.(string)))
	}
	slices.Sort(boxes)
	slices.Sort(arrows)
	return source.(string), boxes, arrows
}

func TestAProjectOfCodeIsDrawnFromItsPackages(t *testing.T) {
	document := explorerDocumentOf(t, goFixture, goConfig)
	wiki, _ := document.Get("wiki")
	architecture, _ := wiki.(jsonx.Object).Get("architecture")
	source, boxes, arrows := drawingOf(t, architecture.(jsonx.Object))
	if source != "code" {
		t.Fatalf("source: %s, want code", source)
	}
	wantBoxes := []string{"apps/processing config", "apps/processing money", "data/storage store", "edge/commands api", "edge/commands kura", "users developer"}
	if strings.Join(boxes, "\n") != strings.Join(wantBoxes, "\n") {
		t.Errorf("boxes:\n got %q\nwant %q", boxes, wantBoxes)
	}
	// kura → store and api → money go through other boxes: no line of their own.
	wantArrows := []string{"api → store", "developer → kura", "kura → api", "kura → config", "store → money"}
	if strings.Join(arrows, "\n") != strings.Join(wantArrows, "\n") {
		t.Errorf("arrows:\n got %q\nwant %q", arrows, wantArrows)
	}
	context, found := wiki.(jsonx.Object).Get("context")
	if !found {
		t.Fatal("no context")
	}
	_, people, lines := drawingOf(t, context.(jsonx.Object))
	if strings.Join(people, ",") != "users developer" || strings.Join(lines, ",") != "developer → system" {
		t.Errorf("context: %q %q", people, lines)
	}
}

// Without a document of features, the commands a README shows are the features of the wiki, each
// once, in the order the README shows them (ADR 0055).
func TestTheCommandsOfTheReadmeAreTheFeaturesWithoutDocumentsOfFeatures(t *testing.T) {
	directory := copyFixture(t, goFixture, goConfig)
	readme := readText(t, filepath.Join(directory, "README.md")) + "\n## Usage\n\n```sh\nkura serve --port 8080   # serve the API\nkura count\nkura serve --port 9090\n```\n"
	if err := os.WriteFile(filepath.Join(directory, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"index"}, {"export", "--out", "explorer.html"}} {
		cli.Main(argv, cli.IO{Cwd: directory, Stdout: func(string) {}, Stderr: func(string) {}, Now: func() string { return generatedAt },
			Catalog: cli.BuiltInDomains, Build: func() string { return "the-build-under-test" }, Getenv: configHome(t)})
	}
	page := readText(t, filepath.Join(directory, "explorer.html"))
	const open = `<script type="application/json" id="atlas-data">`
	start := strings.Index(page, open)
	end := strings.Index(page[start:], "</script>")
	document, err := jsonx.Parse(page[start+len(open) : start+end])
	if err != nil {
		t.Fatal(err)
	}
	wiki, _ := document.(jsonx.Object).Get("wiki")
	pages, _ := wiki.(jsonx.Object).Get("pages")
	var features []string
	for _, page := range pages.([]any) {
		if kind, _ := page.(jsonx.Object).Get("kind"); kind == "feature" {
			title, _ := page.(jsonx.Object).Get("title")
			features = append(features, title.(string))
		}
	}
	if strings.Join(features, ", ") != "kura serve, kura count" {
		t.Errorf("features: %q", features)
	}
}

// Each main part of a drawing of the code that is one directory names the claim of what it is
// for, which the card of the Overview says (ADR 0081). cmd/kura says "Command kura …", which is
// no package comment: its box names none.
func TestAPartOfTheCodeNamesWhatItIsFor(t *testing.T) {
	document := explorerDocumentOf(t, goFixture, goConfig)
	wiki, _ := document.Get("wiki")
	architecture, _ := wiki.(jsonx.Object).Get("architecture")
	boxes, _ := architecture.(jsonx.Object).Get("boxes")
	var roles []string
	for _, box := range boxes.([]any) {
		label, _ := box.(jsonx.Object).Get("label")
		role, found := box.(jsonx.Object).Get("role")
		if !found {
			role = "-"
		}
		roles = append(roles, label.(string)+" "+role.(string))
	}
	slices.Sort(roles)
	want := []string{"api claim:dir:internal/api/role", "config claim:dir:internal/config/role", "developer -", "kura -", "money claim:dir:pkg/money/role", "store claim:dir:internal/store/role"}
	if strings.Join(roles, "\n") != strings.Join(want, "\n") {
		t.Errorf("roles:\n got %q\nwant %q", roles, want)
	}
}
