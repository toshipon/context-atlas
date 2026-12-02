package cli

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

var drawioFiles = []string{
	"network/main.tf", `resource "aws_vpc" "main" {
  cidr_block = "10.0.0.0/16"
}

resource "aws_subnet" "private" {
  vpc_id     = aws_vpc.main.id
  cidr_block = "10.0.1.0/24"
}

resource "aws_db_instance" "orders" {
  db_subnet_group_name = aws_db_subnet_group.orders.name
}

resource "aws_db_subnet_group" "orders" {
  subnet_ids = [aws_subnet.private.id]
}

resource "aws_kinesis_firehose_delivery_stream" "logs" {}
`,
	"stack.yaml", `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  Topic:
    Type: AWS::SNS::Topic
`,
}

func drawioProject(t *testing.T) *testProject {
	t.Helper()
	p := newProject(t, defaultConfig, drawioFiles...)
	p.catalog = BuiltInDomains
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	return p
}

// drawioCells reads the file back as draw.io's format defines it and returns, for each entity
// drawn, the style of its cell.
func drawioCells(t *testing.T, text string) map[string]string {
	t.Helper()
	var file struct {
		XMLName xml.Name `xml:"mxfile"`
		Objects []struct {
			ID    string `xml:"atlasId,attr"`
			Style struct {
				Style string `xml:"style,attr"`
			} `xml:"mxCell"`
		} `xml:"diagram>mxGraphModel>root>object"`
	}
	if err := xml.Unmarshal([]byte(text), &file); err != nil {
		t.Fatalf("not a draw.io file: %v", err)
	}
	cells := map[string]string{}
	for _, object := range file.Objects {
		if object.ID != "" {
			cells[object.ID] = object.Style.Style
		}
	}
	return cells
}

func TestAtlasExportWritesADrawioFile(t *testing.T) {
	p := drawioProject(t)
	code, output := p.json("export", "--format", "drawio", "--level", "resources", "--out", "share/structure.drawio")
	expect(t, "exit code", code, 0)
	expect(t, "file", at(output, "file"), "share/structure.drawio")
	expect(t, "format", at(output, "format"), "drawio")
	expect(t, "vertices", at(output, "vertices"), 7.0)
	expect(t, "aws resources", at(output, "coverage.0.resources"), 6.0)
	expect(t, "with an icon of their own", at(output, "coverage.0.mapped"), 5.0)
	expect(t, "drawn with the general icon", jsonx.Stringify(at(output, "coverage.0.unmapped"), 0), `["aws_kinesis_firehose_delivery_stream"]`)
	expect(t, "limits hit", jsonx.Stringify(at(output, "limitsHit"), 0), `[]`)

	text := p.read("share/structure.drawio")
	cells := drawioCells(t, text)
	for id, want := range map[string]string{
		"resource:network/aws_db_instance.orders":                    "shape=mxgraph.aws4.rds_instance;",
		"resource:network/aws_vpc.main":                              "grIcon=mxgraph.aws4.group_vpc2;",
		"resource:stack.yaml/Topic":                                  "shape=mxgraph.aws4.topic;",
		"resource:network/aws_kinesis_firehose_delivery_stream.logs": "resIcon=mxgraph.aws4.general;",
	} {
		if !strings.Contains(cells[id], want) {
			t.Errorf("%s is drawn as %q, without %q", id, cells[id], want)
		}
	}
	if strings.Contains(text, p.directory) {
		t.Error("the file names this machine")
	}
	if found := asksTheNetwork.FindString(text); found != "" {
		t.Errorf("the file holds %q", found)
	}
	expect(t, "mode", modeOf(t, filepath.Join(p.directory, "share/structure.drawio")), os.FileMode(0o600))

	_, stdout, _ := p.atlas("export", "--format", "drawio", "--out", "structure.drawio")
	for _, want := range []string{"Wrote structure.drawio", "Open it in draw.io", "Look at it before you share it"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the text for people lacks %q:\n%s", want, stdout)
		}
	}
}

func TestAtlasExportDrawsADrawioDiagramFromASeed(t *testing.T) {
	p := drawioProject(t)
	code, output := p.json("export", "--format", "drawio", "--out", "db.drawio", "--seed", "resource:network/aws_db_instance.orders", "--depth", "1")
	expect(t, "exit code", code, 0)
	expect(t, "vertices", at(output, "vertices"), 2.0)
	expect(t, "limits hit", jsonx.Stringify(at(output, "limitsHit"), 0), `["maxDepth"]`)
	expect(t, "frontier", jsonx.Stringify(at(output, "frontier"), 0), `["resource:network/aws_subnet.private"]`)
	if cells := drawioCells(t, p.read("db.drawio")); len(cells) != 2 {
		t.Errorf("drawn: %v", cells)
	}
}

func TestAtlasExportRefusesWhatADrawioFileCannotBe(t *testing.T) {
	p := drawioProject(t)
	for _, argv := range [][]string{
		{"export", "--format", "pdf", "--out", "x.pdf"},
		{"export", "--format", "drawio", "--out", "x.drawio", "--depth", "two"},
		{"export", "--format", "drawio", "--out", "x.drawio", "--evidence-text"},
		{"export", "--out", "x.html", "--seed", "resource:network/aws_vpc.main"},
	} {
		if code, _, stderr := p.atlas(argv...); code != 2 || !strings.HasPrefix(stderr, "error: ") {
			t.Errorf("%v: %d %q", argv, code, stderr)
		}
	}
	for argv, want := range map[string]string{
		"--depth 9":               "invalid_request",
		"--max-entities 0":        "invalid_request",
		"--seed resource:nowhere": "unknown_seed",
		"--seed config:network/aws_vpc.main/cidr_block": "invalid_request",
	} {
		code, output := p.json(append([]string{"export", "--format", "drawio", "--out", "x.drawio"}, strings.Fields(argv)...)...)
		if code != 1 || at(output, "error.code") != want {
			t.Errorf("%s: %d %v", argv, code, output)
		}
	}
	if _, err := os.Lstat(filepath.Join(p.directory, "x.drawio")); err == nil {
		t.Error("a file was written")
	}
}

func TestAtlasExportWritesNoDrawioFileWhenTheIndexHoldsADetectedSecret(t *testing.T) {
	p := drawioProject(t)
	index := p.read(".atlas/atlas-index.json")
	p.write(".atlas/atlas-index.json", strings.Replace(index, `"name":"aws_vpc.main"`, `"name":"ghp_0123456789abcdefghijklmnopqrstuvwxyzAB"`, 1))
	code, output := p.json("export", "--format", "drawio", "--out", "x.drawio")
	if code != 1 || at(output, "error.code") != "secret_detected" {
		t.Errorf("export: %d %v", code, output)
	}
	if _, err := os.Lstat(filepath.Join(p.directory, "x.drawio")); err == nil {
		t.Error("a file was written")
	}
}

// No fixture is of Google Cloud: a made-up network, with an instance in its subnetwork.
func TestAtlasExportDrawsGoogleCloudResources(t *testing.T) {
	p := newProject(t, defaultConfig, "gcp/main.tf", `resource "google_compute_network" "main" {
  name = "main"
}

resource "google_compute_subnetwork" "private" {
  network       = google_compute_network.main.id
  ip_cidr_range = "10.10.0.0/24"
}

resource "google_compute_instance" "worker" {
  network_interface {
    subnetwork = google_compute_subnetwork.private.id
  }
}

resource "google_storage_bucket" "exports" {}

resource "google_pubsub_topic" "orders" {}

resource "google_dataflow_job" "nightly" {}
`)
	p.catalog = BuiltInDomains
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatalf("index: %s", stderr)
	}
	code, output := p.json("export", "--format", "drawio", "--level", "resources", "--out", "gcp.drawio")
	expect(t, "exit code", code, 0)
	expect(t, "provider", at(output, "coverage.0.provider"), "gcp")
	expect(t, "resources", at(output, "coverage.0.resources"), 6.0)
	expect(t, "with an icon of their own", at(output, "coverage.0.mapped"), 5.0)
	expect(t, "drawn as a cell inside another", at(output, "relationships.contained"), 2.0)
	cells := drawioCells(t, p.read("gcp.drawio"))
	if !strings.Contains(cells["resource:gcp/google_compute_instance.worker"], "shape=mxgraph.gcp2.compute_engine_2;") ||
		!strings.Contains(cells["resource:gcp/google_dataflow_job.nightly"], "shape=mxgraph.gcp2.cloud;") {
		t.Errorf("drawn: %v", cells)
	}
}

// Components when asked for; by default too when the parts are many (ADR 0027, 0061). This
// project is of few parts, so it asks.
func TestAtlasExportDrawsComponentsWhenAskedFor(t *testing.T) {
	p := drawioProject(t)
	code, output := p.json("export", "--format", "drawio", "--level", "components", "--out", "components.drawio")
	if code != 0 || at(output, "level") != "components" || at(output, "environments") == float64(0) {
		t.Fatalf("export: %d %v", code, output)
	}
	text := p.read("components.drawio")
	if !strings.Contains(text, `atlasComponent="`) || !strings.Contains(text, `name="Components"`) {
		t.Errorf("no component is drawn:\n%s", text)
	}
	if vertices := strings.Count(text, `atlasComponent="`); float64(vertices) != at(output, "vertices") {
		t.Errorf("%d components drawn, %v reported", vertices, at(output, "vertices"))
	}
	for _, argv := range [][]string{
		{"--level", "components", "--seed", "resource:network/aws_vpc.main"},
		{"--level", "boxes"},
	} {
		code, _, stderr := p.atlas(append([]string{"export", "--format", "drawio", "--out", "x.drawio"}, argv...)...)
		if code != exitUsage || !strings.Contains(stderr, "--") {
			t.Errorf("%v: %d %s", argv, code, stderr)
		}
	}
	if code, _, stderr := p.atlas("export", "--out", "x.html", "--level", "components"); code != exitUsage || !strings.Contains(stderr, "--level") {
		t.Errorf("--level for html: %d %s", code, stderr)
	}
}

// A system of few parts is drawn by its resources when no level is asked for (ADR 0077): the AWS
// fixture is two parts and three resources, and the RDS instance and the ECS service are each
// drawn; its security group is said on the line from the service to the instance (ADR 0125).
func TestAtlasExportDrawsResourcesWhenThePartsAreFew(t *testing.T) {
	p := awsFixtureProject(t)
	code, output := p.json("export", "--format", "drawio", "--out", "few.drawio")
	if code != 0 || at(output, "level") != "resources" {
		t.Fatalf("export: %d %v", code, output)
	}
	cells := drawioCells(t, p.read("few.drawio"))
	for _, id := range []string{"resource:infra/aws_db_instance.orders", "resource:infra/aws_ecs_service.api"} {
		if _, drawn := cells[id]; !drawn {
			t.Errorf("%s is not drawn", id)
		}
	}
	if _, drawn := cells["resource:infra/aws_security_group.db"]; drawn {
		t.Errorf("the security group is drawn as a box, not said on the line it lets through")
	}
	_, stdout, _ := p.atlas("export", "--format", "drawio", "--out", "few.drawio")
	if !strings.Contains(stdout, "--level components") {
		t.Errorf("the text does not say how to draw the parts instead:\n%s", stdout)
	}
	// In Japanese too (ADR 0070).
	if _, stdout, _ := p.atlas("export", "--format", "drawio", "--out", "few.drawio", "--lang", "ja"); !strings.Contains(stdout, "部品が少ないため") {
		t.Errorf("the text is not in Japanese:\n%s", stdout)
	}
	if code, output := p.json("export", "--format", "drawio", "--level", "components", "--out", "parts.drawio"); code != 0 || at(output, "level") != "components" {
		t.Fatalf("--level components: %d %v", code, output)
	}
}

// What a drawing by resource says of a drawing cut by a limit is said in Japanese too (the
// seventh interviews: "Cut by …" was left in English).
func TestADrawingCutByALimitSaysSoInJapanese(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	_, text, _ := p.atlas("--lang", "ja", "export", "--format", "drawio", "--level", "resources", "--max-entities", "3", "--out", "cut.drawio")
	if !strings.Contains(text, "上限（maxEntities）で途中までを描きました。ほかの部分を描くには --seed・--depth・--max-entities を付けてください。") || strings.Contains(text, "Cut by") {
		t.Errorf("the drawing cut by a limit:\n%s", text)
	}
}
