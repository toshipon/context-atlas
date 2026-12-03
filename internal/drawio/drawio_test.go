package drawio

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/components"
	"github.com/toshipon/context-atlas/internal/core"
)

const timestamp = "2026-01-01T00:00:00Z"

func asserted(status string, evidenceIDs ...string) core.Assertion {
	if evidenceIDs == nil {
		evidenceIDs = []string{}
	}
	return core.Assertion{Status: status, EvidenceIDs: evidenceIDs, Confidence: 1, AssertedBy: core.Asserter{Kind: "extractor", ID: "test"}, CreatedAt: timestamp, UpdatedAt: timestamp}
}

func evidenceAt(path string) core.Evidence {
	return core.Evidence{ID: "ev:" + path, Locator: core.Locator{SourceID: "src:repo", Path: path}, Revision: "r1",
		ContentHash: "sha256:" + strings.Repeat("0", 64), CapturedAt: timestamp, Availability: "available"}
}

// A network module with a VPC, a subnet in it, an instance in the subnet and a group in the VPC,
// and an environment that calls the module.
func networkIndex() *core.Index {
	resource := func(id, name, path string) core.Entity {
		return core.Entity{ID: id, Type: "resource", Name: name, Description: "x", Assertion: asserted(core.ConfirmedFact, "ev:"+path)}
	}
	related := func(kind, from, to, status string) core.Relationship {
		evidence := []string{"ev:modules/network/main.tf"}
		if !confirmed(status) {
			evidence = nil
		}
		return core.Relationship{ID: "rel:" + kind + ":" + from + "->" + to, Type: kind, From: from, To: to, Assertion: asserted(status, evidence...)}
	}
	return &core.Index{
		Sources: []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Repository", Availability: "available"}},
		Evidence: []core.Evidence{
			evidenceAt("modules/network/main.tf"), evidenceAt("env/prod/main.tf"),
		},
		Entities: []core.Entity{
			resource("resource:modules/network/aws_vpc.main", "aws_vpc.main", "modules/network/main.tf"),
			resource("resource:modules/network/aws_subnet.private", "aws_subnet.private", "modules/network/main.tf"),
			resource("resource:modules/network/aws_instance.admin", "aws_instance.admin", "modules/network/main.tf"),
			resource("resource:modules/network/aws_security_group.app", "aws_security_group.app", "modules/network/main.tf"),
			{ID: "module:env/prod/module.network", Type: "component", Name: "module.network", Description: "x", Assertion: asserted(core.ConfirmedFact, "ev:env/prod/main.tf")},
			{ID: "config:modules/network/aws_vpc.main/cidr_block", Type: "configuration", Name: "cidr_block", Description: "x", Assertion: asserted(core.ConfirmedFact, "ev:modules/network/main.tf")},
		},
		Relationships: []core.Relationship{
			related("depends_on", "resource:modules/network/aws_subnet.private", "resource:modules/network/aws_vpc.main", core.ConfirmedFact),
			related("depends_on", "resource:modules/network/aws_instance.admin", "resource:modules/network/aws_subnet.private", core.ConfirmedFact),
			related("depends_on", "resource:modules/network/aws_security_group.app", "resource:modules/network/aws_vpc.main", core.ConfirmedFact),
			related("aws:attached_to", "resource:modules/network/aws_security_group.app", "resource:modules/network/aws_instance.admin", core.Inference),
			related("depends_on", "module:env/prod/module.network", "resource:modules/network/aws_vpc.main", core.ConfirmedFact),
			related("depends_on", "module:env/prod/module.network", "resource:modules/network/aws_subnet.private", core.ConfirmedFact),
			related("depends_on", "module:env/prod/module.network", "resource:modules/network/aws_instance.admin", core.ConfirmedFact),
			related("depends_on", "module:env/prod/module.network", "resource:modules/network/aws_security_group.app", core.ConfirmedFact),
			related("part_of", "config:modules/network/aws_vpc.main/cidr_block", "resource:modules/network/aws_vpc.main", core.ConfirmedFact),
		},
	}
}

func graphOf(t *testing.T, index *core.Index) *core.Graph {
	t.Helper()
	registry, failure := core.NewTypeRegistry([]*core.DomainDefinition{{
		ID: "aws", Version: "1", Description: "The vocabulary of the tests",
		RelationshipTypes: []core.RelationshipTypeDefinition{{Name: "aws:attached_to", Description: "Attached"}},
	}})
	if failure != nil {
		t.Fatal(failure)
	}
	graph, issues := core.BuildGraph(index, registry)
	if issues != nil {
		t.Fatal(issues)
	}
	return graph
}

// The type of a resource, as Terraform names it, for the tests.
func addressType(entity *core.Entity) string {
	if !strings.HasPrefix(entity.ID, "resource:") {
		return ""
	}
	resourceType, _, _ := strings.Cut(entity.Name, ".")
	return resourceType
}

// cell is one cell of a parsed file, with the attributes of the object around it.
type cell struct {
	id, parent, style, source, target string
	vertex, edge                      bool
	object                            map[string]string
	x, y, width, height               string
}

// parse reads a draw.io file back the way draw.io's own format is defined: mxfile, diagram,
// mxGraphModel, root, and cells that are either mxCell or an object around one.
func parse(t *testing.T, text string) map[string]cell {
	t.Helper()
	type geometry struct {
		X      string `xml:"x,attr"`
		Y      string `xml:"y,attr"`
		Width  string `xml:"width,attr"`
		Height string `xml:"height,attr"`
	}
	type mxCell struct {
		ID       string    `xml:"id,attr"`
		Parent   string    `xml:"parent,attr"`
		Style    string    `xml:"style,attr"`
		Vertex   string    `xml:"vertex,attr"`
		Edge     string    `xml:"edge,attr"`
		Source   string    `xml:"source,attr"`
		Target   string    `xml:"target,attr"`
		Value    string    `xml:"value,attr"`
		Geometry *geometry `xml:"mxGeometry"`
	}
	type object struct {
		Attrs []xml.Attr `xml:",any,attr"`
		Cell  mxCell     `xml:"mxCell"`
	}
	var file struct {
		XMLName xml.Name `xml:"mxfile"`
		Diagram []struct {
			Model struct {
				Root struct {
					Cells   []mxCell `xml:"mxCell"`
					Objects []object `xml:"object"`
				} `xml:"root"`
			} `xml:"mxGraphModel"`
		} `xml:"diagram"`
	}
	if err := xml.Unmarshal([]byte(text), &file); err != nil {
		t.Fatalf("the file is not XML: %v\n%s", err, text)
	}
	if len(file.Diagram) != 1 {
		t.Fatalf("%d pages", len(file.Diagram))
	}
	cells := map[string]cell{}
	add := func(c mxCell, attributes map[string]string, id string) {
		if _, twice := cells[id]; twice || id == "" {
			t.Fatalf("the ID %q is not one cell's", id)
		}
		found := cell{id: id, parent: c.Parent, style: c.Style, source: c.Source, target: c.Target, vertex: c.Vertex == "1", edge: c.Edge == "1", object: attributes}
		if c.Geometry != nil {
			found.x, found.y, found.width, found.height = c.Geometry.X, c.Geometry.Y, c.Geometry.Width, c.Geometry.Height
		}
		cells[id] = found
	}
	root := file.Diagram[0].Model.Root
	for _, c := range root.Cells {
		add(c, nil, c.ID)
	}
	for _, o := range root.Objects {
		attributes := map[string]string{}
		for _, a := range o.Attrs {
			attributes[a.Name.Local] = a.Value
		}
		add(o.Cell, attributes, attributes["id"])
	}
	// Every parent, source and target is a cell.
	for id, c := range cells {
		for _, other := range []string{c.parent, c.source, c.target} {
			if _, known := cells[other]; other != "" && !known {
				t.Errorf("%s names %q, which is no cell", id, other)
			}
		}
	}
	return cells
}

func byAtlasID(cells map[string]cell) map[string]cell {
	out := map[string]cell{}
	for _, c := range cells {
		if id := c.object["atlasId"]; id != "" {
			out[id] = c
		}
	}
	return out
}

func build(t *testing.T, index *core.Index, options Options) (*Diagram, map[string]cell) {
	t.Helper()
	if options.ResourceTypeOf == nil {
		options.ResourceTypeOf = addressType
	}
	if options.MaxEntities == 0 {
		options.MaxEntities = 100
	}
	diagram, failure := Build(graphOf(t, index), options)
	if failure != nil {
		t.Fatal(failure)
	}
	return diagram, parse(t, diagram.XML())
}

func TestADiagramDrawsResourcesInsideTheirBoundaries(t *testing.T) {
	diagram, cells := build(t, networkIndex(), Options{})
	entities := byAtlasID(cells)
	if len(entities) != 5 {
		t.Fatalf("%d entities are drawn, want the 4 resources and the module call: %v", len(entities), entities)
	}
	if _, drawn := entities["config:modules/network/aws_vpc.main/cidr_block"]; drawn {
		t.Error("a configuration is drawn")
	}
	vpc, subnet := entities["resource:modules/network/aws_vpc.main"], entities["resource:modules/network/aws_subnet.private"]
	instance, group := entities["resource:modules/network/aws_instance.admin"], entities["resource:modules/network/aws_security_group.app"]
	if subnet.parent != vpc.id || instance.parent != subnet.id || group.parent != vpc.id {
		t.Errorf("the parents are wrong: subnet in %s, instance in %s, group in %s; the VPC is %s, the subnet %s", subnet.parent, instance.parent, group.parent, vpc.id, subnet.id)
	}
	// The VPC is in the box of its directory, the module call in its own.
	directory := cells[vpc.parent]
	if directory.object["directory"] != "modules/network" || cells[entities["module:env/prod/module.network"].parent].object["directory"] != "env/prod" {
		t.Errorf("the directories are wrong: %v and %v", directory.object, cells[entities["module:env/prod/module.network"].parent].object)
	}
	for _, want := range []string{"shape=mxgraph.aws4.group;grIcon=mxgraph.aws4.group_vpc2", "container=1"} {
		if !strings.Contains(vpc.style, want) {
			t.Errorf("the VPC is drawn as %q, without %q", vpc.style, want)
		}
	}
	if !strings.Contains(subnet.style, "grIcon=mxgraph.aws4.group_security_group") || !strings.Contains(instance.style, "shape=mxgraph.aws4.instance2") {
		t.Errorf("the subnet is %q and the instance %q", subnet.style, instance.style)
	}

	var edges []cell
	for _, c := range cells {
		if c.edge && c.object != nil {
			edges = append(edges, c)
		}
	}
	// The module call depends on every resource of its module: one edge to the box. The
	// inference stays a line of its own, dashed; the dependencies on the boundaries are where
	// the cells are.
	if len(edges) != 2 {
		t.Fatalf("%d edges: %v", len(edges), edges)
	}
	for _, e := range edges {
		switch e.object["atlasType"] {
		case "depends_on":
			if e.target != vpc.parent || e.object["label"] != "depends on ×4" || !strings.Contains(e.style, "strokeColor=#038871") || strings.Contains(e.style, "dashed=1") {
				t.Errorf("the bundle is %v", e)
			}
		case "aws:attached_to":
			if e.source != group.id || e.target != instance.id || e.object["status"] != core.Inference || !strings.Contains(e.style, "dashed=1;dashPattern=8 4") {
				t.Errorf("the inference is %v", e)
			}
		default:
			t.Errorf("an edge of %q", e.object["atlasType"])
		}
	}
	report := diagram.Report()
	want := Report{Vertices: 5, Boxes: 2, Edges: 2, Relationships: 8, Contained: 3, Bundled: 4,
		Coverage: []Coverage{{Provider: "aws", Resources: 4, Mapped: 4, Unmapped: []string{}}}}
	if !reflect.DeepEqual(report, want) {
		t.Errorf("the report is\n%+v, want\n%+v", report, want)
	}
	if len(diagram.LimitsHit) != 0 {
		t.Errorf("limits hit: %v", diagram.LimitsHit)
	}
}

// A cell is inside its parent: the geometry of what is inside fits the box around it.
func TestWhatIsInsideABoxFitsInIt(t *testing.T) {
	_, cells := build(t, networkIndex(), Options{})
	number := func(text string) int {
		n := 0
		for _, c := range text {
			n = n*10 + int(c-'0')
		}
		return n
	}
	for id, c := range cells {
		parent, nested := cells[c.parent]
		if !c.vertex || !nested || parent.width == "" {
			continue
		}
		if number(c.x)+number(c.width) > number(parent.width) || number(c.y)+number(c.height) > number(parent.height) {
			t.Errorf("%s (%s,%s %sx%s) does not fit in %s (%sx%s)", id, c.x, c.y, c.width, c.height, c.parent, parent.width, parent.height)
		}
	}
}

func TestAWalkFromASeedIsBounded(t *testing.T) {
	diagram, cells := build(t, networkIndex(), Options{SeedIDs: []string{"resource:modules/network/aws_instance.admin"}, MaxDepth: 1})
	entities := byAtlasID(cells)
	var drawn []string
	for id := range entities {
		drawn = append(drawn, id)
	}
	if len(entities) != 4 || entities["resource:modules/network/aws_vpc.main"].id != "" {
		t.Errorf("drawn: %v", drawn)
	}
	if !strings.Contains(entities["resource:modules/network/aws_instance.admin"].style, "fontStyle=1") {
		t.Error("the seed is not set apart")
	}
	if !reflect.DeepEqual(diagram.LimitsHit, []string{"maxDepth"}) || !reflect.DeepEqual(diagram.Frontier, []string{"resource:modules/network/aws_vpc.main"}) {
		t.Errorf("cut: %v, frontier %v", diagram.LimitsHit, diagram.Frontier)
	}
	if !strings.Contains(cells["cut"].object["label"]+diagram.XML(), "Cut by maxDepth. Next: resource:modules/network/aws_vpc.main.") {
		t.Error("the diagram does not say where it was cut")
	}

	diagram, _ = build(t, networkIndex(), Options{SeedIDs: []string{"resource:modules/network/aws_instance.admin"}, MaxDepth: 2, MaxEntities: 2})
	if !reflect.DeepEqual(diagram.LimitsHit, []string{"maxEntities"}) || diagram.Report().Vertices != 2 {
		t.Errorf("cut: %v, %d drawn", diagram.LimitsHit, diagram.Report().Vertices)
	}

	diagram, _ = build(t, networkIndex(), Options{MaxEntities: 3})
	if !reflect.DeepEqual(diagram.LimitsHit, []string{"maxEntities"}) || diagram.Omitted != 2 || diagram.Report().Vertices != 3 {
		t.Errorf("without seeds: %v, %d left out", diagram.LimitsHit, diagram.Omitted)
	}
}

func TestASeedMustBeDrawn(t *testing.T) {
	graph := graphOf(t, networkIndex())
	for seed, code := range map[string]string{"resource:nowhere": "unknown_seed", "config:modules/network/aws_vpc.main/cidr_block": "invalid_request"} {
		if _, failure := Build(graph, Options{SeedIDs: []string{seed}, MaxDepth: 2, MaxEntities: 10}); failure == nil || failure.Code != code {
			t.Errorf("%s: %v", seed, failure)
		}
	}
}

// What a source names is text in an attribute: it cannot close one, open an element, or make
// the file something XML cannot read.
func TestNamesAreTextInTheFile(t *testing.T) {
	index := networkIndex()
	hostile := `aws_instance.x"/><mxCell id="1"/><b>&amp;` + "\x00\x1b￾\nnext"
	index.Entities[2].Name = hostile
	_, cells := build(t, index, Options{})
	instance := byAtlasID(cells)["resource:modules/network/aws_instance.admin"]
	if want := `aws_instance.x"/><mxCell id="1"/><b>&amp;` + "\nnext"; instance.object["label"] != want {
		t.Errorf("the label is %q, want %q", instance.object["label"], want)
	}
	// A label is plain text: draw.io does not read it as HTML.
	for id, c := range cells {
		if strings.Contains(c.style, "html=1") {
			t.Errorf("%s is drawn with an HTML label: %s", id, c.style)
		}
	}
}

func TestStatusOfAnEntityIsSaidInItsLabel(t *testing.T) {
	index := networkIndex()
	index.Entities[4].Assertion = asserted(core.Proposal)
	_, cells := build(t, index, Options{})
	module := byAtlasID(cells)["module:env/prod/module.network"]
	if module.object["label"] != "module.network\n(proposal)" || !strings.Contains(module.style, "dashed=1;dashPattern=1 4") {
		t.Errorf("a proposed module call is %v", module)
	}
}

func TestTheShapesNameIconsOfTheLibraries(t *testing.T) {
	for resourceType, name := range awsResources {
		if _, known := awsIcons[name]; !known {
			t.Errorf("%s is drawn as %q, which the table of AWS icons does not hold", resourceType, name)
		}
		if ProviderOf(resourceType) != providerAWS {
			t.Errorf("%s is not of AWS", resourceType)
		}
	}
	for resourceType := range azureResources {
		if ProviderOf(resourceType) != providerAzure {
			t.Errorf("%s is not of Azure", resourceType)
		}
	}
	for resourceType := range gcpResources {
		if ProviderOf(resourceType) != providerGCP {
			t.Errorf("%s is not of Google Cloud", resourceType)
		}
	}
	for resourceType := range boundaries {
		if found, ok := shapeOf(resourceType); !ok || found.container == "" || !found.mapped {
			t.Errorf("the boundary %s has no box: %+v", resourceType, found)
		}
	}
	for resourceType, want := range map[string]string{
		"aws_db_instance":           "shape=mxgraph.aws4.rds_instance;",
		"AWS::RDS::DBInstance":      "shape=mxgraph.aws4.rds_instance;",
		"aws_s3_bucket_versioning":  "resIcon=mxgraph.aws4.s3;",
		"aws_nonexistent_thing":     "resIcon=mxgraph.aws4.general;",
		"azurerm_key_vault":         "image=img/lib/azure2/security/Key_Vaults.svg;",
		"azurerm_nonexistent_thing": "image=img/lib/azure2/general/All_Resources.svg;",
		"google_compute_instance":   "shape=mxgraph.gcp2.compute_engine_2;",
		"google_nonexistent_thing":  "shape=mxgraph.gcp2.cloud;",
	} {
		if found, _ := shapeOf(resourceType); !strings.Contains(found.style, want) {
			t.Errorf("%s is drawn as %q, want %q in it", resourceType, found.style, want)
		}
	}
	if _, ok := shapeOf("kubernetes_deployment"); ok {
		t.Error("a type of no provider has a shape")
	}
}

// A resource of a template that is drawn inside a subnet of the template is part of the
// template still: that is where it is drawn, not a line to the box around the subnet.
func TestWhatIsPartOfABoxAroundItsBoxIsNoLine(t *testing.T) {
	evidence := []string{"ev:stacks/network.yaml"}
	entity := func(id, entityType, name string) core.Entity {
		return core.Entity{ID: id, Type: entityType, Name: name, Description: "x", Assertion: asserted(core.ConfirmedFact, evidence...)}
	}
	related := func(kind, from, to string) core.Relationship {
		return core.Relationship{ID: "rel:" + kind + ":" + from + "->" + to, Type: kind, From: from, To: to, Assertion: asserted(core.ConfirmedFact, evidence...)}
	}
	index := &core.Index{
		Sources:  []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Repository", Availability: "available"}},
		Evidence: []core.Evidence{evidenceAt("stacks/network.yaml")},
		Entities: []core.Entity{
			entity("stack:stacks/network.yaml", "component", "stacks/network.yaml"),
			entity("resource:stacks/network.yaml/Subnet", "resource", "Subnet"),
			entity("resource:stacks/network.yaml/Routes", "resource", "Routes"),
		},
		Relationships: []core.Relationship{
			related("part_of", "resource:stacks/network.yaml/Subnet", "stack:stacks/network.yaml"),
			related("part_of", "resource:stacks/network.yaml/Routes", "stack:stacks/network.yaml"),
			related("depends_on", "resource:stacks/network.yaml/Routes", "resource:stacks/network.yaml/Subnet"),
		},
	}
	typeOf := func(entity *core.Entity) string {
		return map[string]string{"Subnet": "AWS::EC2::Subnet", "Routes": "AWS::EC2::RouteTable"}[entity.Name]
	}
	diagram, cells := build(t, index, Options{ResourceTypeOf: typeOf})
	entities := byAtlasID(cells)
	if entities["resource:stacks/network.yaml/Routes"].parent != entities["resource:stacks/network.yaml/Subnet"].id {
		t.Errorf("the route table is not in the subnet: %v", entities)
	}
	if report := diagram.Report(); report.Edges != 0 || report.Contained != 3 {
		t.Errorf("%d lines, %d drawn as a cell inside another", report.Edges, report.Contained)
	}
}

// A diagram in Japanese says its key, its note, the words of a line and the families in the
// words of internal/terms (ADR 0096); the IDs, the types and the statuses it holds as data stay.
// A dependency between components says what it reaches, a revision is said only when there is
// one, and a diagram in English says words, not types (ADR 0125).
func TestADiagramInJapanese(t *testing.T) {
	diagram, _ := build(t, networkIndex(), Options{SeedIDs: []string{"resource:modules/network/aws_instance.admin"}, MaxDepth: 1, Language: "ja"})
	text := diagram.XML()
	for _, want := range []string{"確定（事実・決定）：実線", "推測：破線", "矛盾：破線", "提案：点線", "不明：点線", "で打ち切りました。", `atlasType="`, `name="構成"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the diagram in Japanese does not say %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"confirmed (fact or decision)", "inference: dashed", "Cut by", "Next:", "(top directory)", "Structure"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the diagram in Japanese says %q", unwanted)
		}
	}
	flow := components.Flow{From: "c:app", To: "c:db", Count: 1, Types: []components.Count{{Name: "depends_on", Count: 1}}, RelationshipIDs: []string{"rel:1"},
		ByType: []components.TypeFlow{{Type: "depends_on", Count: 1, Statuses: []components.Count{{Name: core.ConfirmedFact, Count: 1}}, RelationshipIDs: []string{"rel:1"}}}}
	parts := []components.Component{{ID: "c:app", Key: "app", Family: "containers", Resources: []string{"resource:a"}}, {ID: "c:db", Key: "db", Family: "database", Resources: []string{"resource:b"}}}
	architecture := components.Architecture{Environments: []components.Environment{
		{ID: "env:a", Path: "infra/envs/dev", Revision: "unversioned", Components: parts, Flows: []components.Flow{flow}},
		{ID: "env:b", Path: "infra/envs/prod", Revision: "abc1234", Components: parts, Flows: []components.Flow{flow}}}}
	text, _ = Components(architecture, "ja", nil)
	for _, want := range []string{"app&#10;コンテナ · 1", `label="データの読み書き"`, `value="データの読み書き"`, `label="infra/envs/dev"`, "infra/envs/prod（リビジョン abc1234）", "構成要素は", `name="構成要素"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the components in Japanese do not say %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"Components are grouped", "revision", "containers ·", "depends_on ×", "×1", "unversioned"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the components in Japanese say %q", unwanted)
		}
	}
	if english, _ := Components(architecture, "en", nil); !strings.Contains(english, "Components are grouped") || !strings.Contains(english, `value="reads and writes data"`) || strings.Contains(english, `value="depends_on"`) {
		t.Errorf("the components in English changed:\n%s", english)
	}
}

// A resource whose settings the sources contradict was marked in the explorer and not in draw.io
// (the eighth interviews): its box says so and is drawn in the colour of a disagreement.
func TestAContradictedResourceIsMarked(t *testing.T) {
	index := networkIndex()
	index.Evidence = append(index.Evidence, evidenceAt("docs/runbook.md"))
	index.Claims = append(index.Claims, core.Claim{ID: "claim:cidr/conflict", SubjectIDs: []string{"config:modules/network/aws_vpc.main/cidr_block"},
		Statement: "docs/runbook.md says another range.", Assertion: asserted(core.Conflict, "ev:modules/network/main.tf", "ev:docs/runbook.md")})
	for language, word := range map[string]string{"en": "sources contradict", "ja": "矛盾する記述あり"} {
		_, cells := build(t, index, Options{Language: language})
		cells = byAtlasID(cells)
		vpc := cells["resource:modules/network/aws_vpc.main"]
		if label := vpc.object["label"]; !strings.Contains(label, word) || vpc.object["conflict"] != "true" || !strings.Contains(vpc.style, "strokeColor=#b42318") {
			t.Errorf("%s: the contradicted resource is %v", language, vpc)
		}
		if label := cells["resource:modules/network/aws_subnet.private"].object["label"]; strings.Contains(label, word) {
			t.Errorf("%s: a resource nothing contradicts is marked: %q", language, label)
		}
	}
}

// A component holding a resource whose settings the sources contradict is marked as the resource is
// at the level of resources (the eighth interviews).
func TestAComponentOfAContradictedResourceIsMarked(t *testing.T) {
	parts := []components.Component{{ID: "c:app", Key: "app", Family: "containers", Resources: []string{"resource:a"}}, {ID: "c:db", Key: "db", Family: "database", Resources: []string{"resource:b"}}}
	architecture := components.Architecture{Environments: []components.Environment{{ID: "env:a", Path: "infra/envs/dev", Components: parts}}}
	text, _ := Components(architecture, "ja", func(id string) string {
		if id == "resource:b" {
			return "runbook は 7 days、設定は 14"
		}
		return ""
	})
	if strings.Count(text, "矛盾する記述あり&#10;runbook は 7 days、設定は 14") != 1 || !strings.Contains(text, `atlasComponent="c:db"`) || strings.Count(text, `conflict="true"`) != 1 {
		t.Errorf("the component of the contradicted resource is not marked once:\n%s", text)
	}
}
