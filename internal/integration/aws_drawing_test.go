package integration

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/cli"
)

// The drawing of the AWS fixture draws the relationships its index records (ADR 0079), one way
// (ADR 0091). The group of the database lets in the group a variable names,
// `api_security_group_id`, whose words leave the ECS service `api`, and is attached to the
// instance: a drawing of the whole says it as one line from the service to the instance, the way
// the traffic goes (ADR 0119), with what the rule lets through and the rule, as an inference
// (ADR 0125). At the level of resources the group is a box and each type of relationship a line.
func TestTheDrawingOfTheAWSFixtureDrawsTheRelationshipsRecorded(t *testing.T) {
	directory := copyFixture(t, awsFixture, initConfig)
	run := func(argv ...string) {
		t.Helper()
		var errors []string
		code := cli.Main(argv, cli.IO{Cwd: directory, Stdout: func(string) {}, Stderr: func(text string) { errors = append(errors, text) }, Now: func() string { return now },
			Catalog: cli.BuiltInDomains, Build: func() string { return "the-build-under-test" }, Getenv: configHome(t)})
		if code != 0 {
			t.Fatalf("%v: %d %v", argv, code, errors)
		}
	}
	run("index")
	run("export", "--format", "wiki", "--out", "wiki")
	run("export", "--format", "wiki", "--lang", "ja", "--out", "wiki-ja")
	run("export", "--format", "drawio", "--level", "components", "--out", "components.drawio")
	run("export", "--format", "drawio", "--out", "resources.drawio")
	run("export", "--format", "drawio", "--lang", "ja", "--out", "resources-ja.drawio")
	run("export", "--format", "drawio", "--level", "resources", "--out", "level.drawio")
	run("export", "--format", "drawio", "--level", "resources", "--lang", "ja", "--out", "level-ja.drawio")

	arrowsOf := func(text string) []string {
		var arrows []string
		for _, line := range strings.Split(text, "\n") {
			if strings.Contains(line, "-->") || strings.Contains(line, "-.->") {
				arrows = append(arrows, strings.TrimSpace(line))
			}
		}
		return arrows
	}
	for out, want := range map[string][]string{
		"wiki":    {`b1 -.->|"TCP 5432, allowed by aws_security_group.db (inference)"| b2`},
		"wiki-ja": {`b1 -.->|"TCP 5432・aws_security_group.db が許可（推測）"| b2`},
	} {
		pages := map[string][]string{"wiki": {"1-Overview.md", "2-System-architecture.md"}, "wiki-ja": {"1-概要.md", "2-システム構成.md"}}[out]
		for _, page := range pages {
			text := readText(t, filepath.Join(directory, out, page))
			if arrows := arrowsOf(text); strings.Join(arrows, "\n") != strings.Join(want, "\n") {
				t.Errorf("%s/%s: arrows %q, want %q", out, page, arrows, want)
			}
			if !strings.Contains(text, `b1["aws_ecs_service.api`) || !strings.Contains(text, `b2["aws_db_instance.orders`) || strings.Contains(text, `["aws_security_group.db`) {
				t.Errorf("%s/%s: the boxes are not the service and the instance:\n%s", out, page, text)
			}
		}
	}

	read := func(name string) string {
		t.Helper()
		text, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	components := read("components.drawio")
	// In English a line says words, not the types as code writes them (ADR 0125).
	for _, label := range regexp.MustCompile(`<object id="[^"]*f\d+" label="([^"]*)"`).FindAllStringSubmatch(components, -1) {
		if strings.ContainsAny(label[1], "_:") {
			t.Errorf("the drawing of the components says a type as code writes it: %q", label[1])
		}
	}
	// A drawing of the whole folds the rule into the line it lets through; at the level of
	// resources each type of relationship is a line, the way its records go; an inference is drawn
	// dashed.
	edge := regexp.MustCompile(`<object id="e\d+" label="([^"]*)" atlasType="([^"]*)" status="([^"]*)" atlasIds="([^"]*)">\s*<mxCell value="[^"]*" style="([^"]*)" edge="1" parent="1" source="(v\d+)" target="(v\d+)"`)
	names := regexp.MustCompile(`<object id="(v\d+)" label="([^"&]*)`)
	for file, want := range map[string][]string{
		"resources.drawio":    {"aws_ecs_service.api -> aws_db_instance.orders: TCP 5432, allowed by aws_security_group.db (inference), dashed"},
		"resources-ja.drawio": {"aws_ecs_service.api -> aws_db_instance.orders: TCP 5432・aws_security_group.db が許可（推測）, dashed"},
		"level.drawio": {"aws_db_instance.orders -> aws_security_group.db: depends on, solid", "aws_ecs_service.api -> aws_security_group.db: allows TCP 5432 (inference), dashed",
			"aws_security_group.db -> aws_db_instance.orders: attached to, solid"},
		"level-ja.drawio": {"aws_db_instance.orders -> aws_security_group.db: 依存, solid", "aws_ecs_service.api -> aws_security_group.db: 許可 TCP 5432（推測）, dashed",
			"aws_security_group.db -> aws_db_instance.orders: 割り当て, solid"},
	} {
		text := read(file)
		cells := map[string]string{}
		for _, found := range names.FindAllStringSubmatch(text, -1) {
			cells[found[1]] = found[2]
		}
		var got []string
		for _, found := range edge.FindAllStringSubmatch(text, -1) {
			from, to := cells[found[6]], cells[found[7]]
			if !strings.HasPrefix(from, "aws_") || !strings.HasPrefix(to, "aws_") {
				continue
			}
			line := "solid"
			if strings.Contains(found[5], "dashed=1") {
				line = "dashed"
			}
			got = append(got, from+" -> "+to+": "+found[1]+", "+line)
		}
		sort.Strings(got)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: edges between resources\n%s\nwant\n%s", file, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
