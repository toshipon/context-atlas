package integration

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The draw.io file of each fixture of infrastructure, against the tables of what its files
// hold: every resource, data source, module call and template is one vertex, and every
// relationship between two of them is a line or is where a vertex is drawn (inside what it is
// part of, or inside the boundary it depends on). docs/measurements/drawio.md says what the
// numbers are.

type drawioMeasured struct {
	// Vertices: in the tables, in the file, and both.
	VerticesExpected, VerticesDrawn, VerticesCorrect int
	// Relationships between two vertices in the tables, those drawn as a line, those drawn as
	// a vertex inside another, and those drawn in neither way.
	RelationshipsExpected, AsLines, AsContainment, Missing int
	// Lines in the file, and those of them that stand for several relationships.
	Edges, Bundles int
	// Resources of a provider, and those with an icon of their own type.
	Resources, Mapped int
}

type drawioCell struct {
	ID       string `xml:"id,attr"`
	AtlasID  string `xml:"atlasId,attr"`
	AtlasIDs string `xml:"atlasIds,attr"`
	Cell     struct {
		Parent string `xml:"parent,attr"`
		Edge   string `xml:"edge,attr"`
		Vertex string `xml:"vertex,attr"`
	} `xml:"mxCell"`
}

func measureDrawio(t *testing.T, fixture, config string, entities, relationships []string) drawioMeasured {
	t.Helper()
	directory := copyFixture(t, fixture, config)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	report := atlasIn(t, directory, "export", "--format", "drawio", "--out", "structure.drawio", "--max-entities", "500")
	if member(report, "ok") != true {
		t.Fatalf("atlas export: %s", jsonx.Stringify(report, 0))
	}
	text, err := os.ReadFile(filepath.Join(directory, "structure.drawio"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Objects []drawioCell `xml:"diagram>mxGraphModel>root>object"`
	}
	if err := xml.Unmarshal(text, &file); err != nil {
		t.Fatalf("not XML: %v", err)
	}

	var measured drawioMeasured
	expected := map[string]bool{}
	for _, key := range entities {
		entityType, id, _ := strings.Cut(key, " ")
		if entityType != "configuration" {
			expected[id] = true
		}
	}
	measured.VerticesExpected = len(expected)
	cellOf := map[string]drawioCell{}
	byCell := map[string]drawioCell{}
	lines := map[string]bool{}
	for _, object := range file.Objects {
		byCell[object.ID] = object
		if object.Cell.Vertex == "1" && object.AtlasID != "" {
			cellOf[object.AtlasID] = object
			measured.VerticesDrawn++
			if expected[object.AtlasID] {
				measured.VerticesCorrect++
			}
		}
		if object.Cell.Edge == "1" {
			measured.Edges++
			ids := strings.Fields(object.AtlasIDs)
			if len(ids) > 1 {
				measured.Bundles++
			}
			for _, id := range ids {
				lines[id] = true
			}
		}
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	idOf := map[string]string{}
	for _, relationship := range index.Relationships {
		idOf[relationship.From+" -"+relationship.Type+"-> "+relationship.To] = relationship.ID
	}
	for _, key := range relationships {
		from, rest, _ := strings.Cut(key, " -")
		_, to, _ := strings.Cut(rest, "-> ")
		if !expected[from] || !expected[to] {
			continue
		}
		measured.RelationshipsExpected++
		switch {
		case lines[idOf[key]]:
			measured.AsLines++
		case inside(byCell, cellOf[from], cellOf[to].ID):
			measured.AsContainment++
		default:
			measured.Missing++
			t.Logf("not drawn: %s", key)
		}
	}
	for _, provider := range member(report, "coverage").([]any) {
		measured.Resources += int(member(provider.(jsonx.Object), "resources").(float64))
		measured.Mapped += int(member(provider.(jsonx.Object), "mapped").(float64))
	}
	return measured
}

func TestDrawioFilesOfTheFixtures(t *testing.T) {
	aws := loadTerraformTruth(t, awsTerraformFixture)
	azure := loadTerraformTruth(t, "synthetic-azure-project")
	templates := loadCloudFormationTruth(t)
	for _, fixture := range []struct {
		name, config            string
		entities, relationships []string
		want                    drawioMeasured
	}{
		{awsTerraformFixture, awsTerraformConfig, aws.entities, append(append([]string{}, aws.relationships...), aws.throughModules...), drawioMeasured{
			VerticesExpected: 43, VerticesDrawn: 43, VerticesCorrect: 43,
			RelationshipsExpected: 112, AsLines: 105, AsContainment: 7, Missing: 0,
			Edges: 71, Bundles: 3, Resources: 40, Mapped: 40,
		}},
		{"synthetic-azure-project", azureConfig, azure.entities, append(append([]string{}, azure.relationships...), azure.throughModules...), drawioMeasured{
			VerticesExpected: 29, VerticesDrawn: 29, VerticesCorrect: 29,
			RelationshipsExpected: 74, AsLines: 67, AsContainment: 7, Missing: 0,
			Edges: 43, Bundles: 6, Resources: 23, Mapped: 22,
		}},
		{"synthetic-cloudformation-project", cloudFormationConfig, templates.entities, append(append([]string{}, templates.relationships...), templates.workedOut...), drawioMeasured{
			VerticesExpected: 32, VerticesDrawn: 32, VerticesCorrect: 32,
			RelationshipsExpected: 90, AsLines: 58, AsContainment: 32, Missing: 0,
			Edges: 44, Bundles: 3, Resources: 27, Mapped: 27,
		}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			measured := measureDrawio(t, fixture.name, fixture.config, fixture.entities, fixture.relationships)
			t.Logf("measured: %+v", measured)
			same(t, "what the draw.io file of "+fixture.name+" holds", measured, fixture.want)
		})
	}
}

// inside says whether a cell is drawn inside another, at any depth.
func inside(byCell map[string]drawioCell, cell drawioCell, box string) bool {
	for at, seen := cell.Cell.Parent, 0; at != "" && seen < len(byCell); at, seen = byCell[at].Cell.Parent, seen+1 {
		if at == box {
			return true
		}
	}
	return false
}
