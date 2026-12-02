package terraform

import (
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// run indexes files with the Terraform extractor and its linker, as the command line wires
// them, with what an earlier run remembered when there is one.
func run(t *testing.T, files map[string]string, memory *pipeline.Memory) (*core.Index, *pipeline.Report) {
	t.Helper()
	return runWith(t, files, memory, testVocabulary())
}

func runWith(t *testing.T, files map[string]string, memory *pipeline.Memory, vocabulary Vocabulary) (*core.Index, *pipeline.Report) {
	t.Helper()
	adapter := &memsource.Adapter{SourceID: "src:repo", Files: files}
	definition := &core.DomainDefinition{
		ID: "aws", Version: "1", Description: "The vocabulary of the tests",
		EntityTypes: []core.EntityTypeDefinition{
			{Name: "aws:db_instance", Extends: "resource", Description: "A database"},
			{Name: "aws:ecs_service", Extends: "resource", Description: "A service"},
			{Name: "aws:security_group", Extends: "resource", Description: "A group"},
		},
		RelationshipTypes: []core.RelationshipTypeDefinition{{Name: "aws:attached_to", Description: "Attached"}, {Name: "aws:connects_to", Description: "Connects"}, {Name: "aws:allows", Description: "Allows"}},
	}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{Record: adapter.Record(), Adapter: adapter}},
		Domains: []core.DomainAdapter{{Definition: definition, Extractors: []core.Extractor{NewExtractor(vocabulary)}}},
		Linkers: []pipeline.Linker{NewLinker(vocabulary)},
		Now:     "2026-11-27T00:00:00Z",
		Memory:  memory,
	})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	return index, report
}

// indexEdges writes the edges of an index of some types, with the lines each cites.
func indexEdges(index *core.Index, kinds ...string) []string {
	lines := map[string]string{}
	for _, evidence := range index.Evidence {
		if evidence.Locator.Lines != nil {
			lines[evidence.ID] = evidence.Locator.Path + ":" + strconv.Itoa(evidence.Locator.Lines.Start) + "-" + strconv.Itoa(evidence.Locator.Lines.End)
		}
	}
	var out []string
	for _, edge := range index.Relationships {
		for _, kind := range kinds {
			if edge.Type != kind {
				continue
			}
			var cited []string
			for _, id := range edge.EvidenceIDs {
				cited = append(cited, lines[id])
			}
			out = append(out, edge.From+" -"+edge.Type+"-> "+edge.To+" @"+strings.Join(cited, ","))
		}
	}
	sort.Strings(out)
	return out
}

func between(lines []string, keep func(line string) bool) []string {
	var out []string
	for _, line := range lines {
		if keep(line) {
			out = append(out, line)
		}
	}
	return out
}

var modules = map[string]string{
	"env/prod/main.tf": `module "network" {
  source = "../../modules/network"
  cidr   = var.cidr
}

module "app" {
  source     = "../../modules/app"
  count      = 2
  subnet     = module.network.subnet_id
  depends_on = [module.network]
}

module "remote" {
  source  = "registry.example.invalid/vpc/aws"
  version = "1.0"
  name    = "x"
}

module "elsewhere" {
  source = "../../../outside"
}

output "vpc" {
  value = module.network.vpc_id
}
`,
	"env/prod/variables.tf":        "variable \"cidr\" {}\n",
	"modules/network/variables.tf": "variable \"cidr\" {}\n",
	"modules/network/main.tf": `resource "aws_vpc" "main" {
  cidr_block = var.cidr
}

resource "aws_subnet" "a" {
  vpc_id = aws_vpc.main.id
}

data "aws_region" "current" {}
`,
	"modules/network/outputs.tf": `output "subnet_id" {
  value = aws_subnet.a.id
}

output "vpc_id" {
  value = aws_vpc.main.id
}
`,
	"modules/app/main.tf": `variable "subnet" {}

resource "aws_instance" "web" {
  subnet_id = var.subnet
}

module "inner" {
  source = "./inner"
}
`,
	"modules/app/inner/main.tf": "resource \"aws_eip\" \"one\" {}\n",
}

func TestModuleCallsAreFollowed(t *testing.T) {
	index, report := run(t, modules, nil)
	crossing := func(line string) bool {
		from, rest, _ := strings.Cut(line, " -")
		_, to, _ := strings.Cut(rest, "-> ")
		to, _, _ = strings.Cut(to, " @")
		directory := func(id string) string {
			key := id[strings.IndexByte(id, ':')+1:]
			for _, known := range []string{"modules/app/inner/", "modules/network/", "modules/app/", "env/prod/"} {
				if strings.HasPrefix(key, known) {
					return known
				}
			}
			return ""
		}
		return directory(from) != directory(to)
	}
	sameLines(t, "between a call and its module", between(indexEdges(index, "depends_on", "references"), crossing), []string{
		// What an argument sets: the variable of the module depends on it. `count`, `source` and
		// `depends_on` are not arguments.
		"config:env/prod/module.app/subnet -references-> config:modules/network/output.subnet_id @env/prod/main.tf:9-9",
		"config:env/prod/output.vpc -references-> config:modules/network/output.vpc_id @env/prod/main.tf:24-24",
		"config:modules/app/var.subnet -depends_on-> config:env/prod/module.app/subnet @env/prod/main.tf:9-9",
		"config:modules/network/var.cidr -depends_on-> config:env/prod/module.network/cidr @env/prod/main.tf:3-3",
		// What a call brings with it: everything its module declares, and so on down.
		"module:env/prod/module.app -depends_on-> module:modules/app/module.inner @env/prod/main.tf:6-11",
		"module:env/prod/module.app -depends_on-> resource:modules/app/aws_instance.web @env/prod/main.tf:6-11",
		"module:env/prod/module.network -depends_on-> resource:modules/network/aws_subnet.a @env/prod/main.tf:1-4",
		"module:env/prod/module.network -depends_on-> resource:modules/network/aws_vpc.main @env/prod/main.tf:1-4",
		"module:env/prod/module.network -depends_on-> resource:modules/network/data.aws_region.current @env/prod/main.tf:1-4",
		"module:modules/app/module.inner -depends_on-> resource:modules/app/inner/aws_eip.one @modules/app/main.tf:7-9",
	})
	if len(report.Diagnostics) != 0 {
		t.Errorf("something was dropped: %+v", report.Diagnostics)
	}

	// A module that is not a directory of the source is not read, and that is said.
	unknown := map[string]string{}
	for _, claim := range index.Claims {
		if claim.Status == core.Unknown {
			unknown[claim.ID] = claim.Statement
			if len(claim.EvidenceIDs) != 0 {
				t.Errorf("%s cites evidence", claim.ID)
			}
		}
	}
	for id, want := range map[string]string{
		"claim:module:env/prod/module.remote/not-read":    "module.remote is not read from a directory of this source. What it declares, and what its outputs are, is not recorded.",
		"claim:module:env/prod/module.elsewhere/not-read": "module.elsewhere is not read from a directory of this source. What it declares, and what its outputs are, is not recorded.",
	} {
		if unknown[id] != want {
			t.Errorf("%s: %q", id, unknown[id])
		}
	}
	if len(unknown) != 2 {
		t.Errorf("unknown: %v", unknown)
	}

	// A call whose directory holds no Terraform, and an output the module does not declare.
	index, report = run(t, map[string]string{
		"main.tf":            "module \"empty\" {\n  source = \"./empty\"\n  x      = 1\n}\n\nmodule \"net\" {\n  source = \"./net\"\n}\n\nlocals {\n  a = module.net.missing\n  b = module.undeclared.id\n}\n",
		"empty/README.md":    "Nothing here.\n",
		"net/outputs.tf":     "output \"id\" {\n  value = 1\n}\n",
		"net/sub/unused.tf":  "resource \"aws_eip\" \"one\" {}\n",
		"unrelated/other.tf": "output \"missing\" {\n  value = 2\n}\n",
	}, nil)
	sameLines(t, "nothing is joined that is not there", indexEdges(index, "depends_on", "references"),
		[]string{"config:local.a -depends_on-> module:module.net @main.tf:11-11"})
	var dropped []string
	for _, diagnostic := range report.Diagnostics {
		dropped = append(dropped, diagnostic.Code+" "+*diagnostic.RecordID)
	}
	sort.Strings(dropped)
	sameLines(t, "what names something that is not declared is dropped and reported", dropped, []string{
		"dangling_reference rel:14/config:local.a/references/config:net/output.missing",
		"dangling_reference rel:14/config:local.b/depends_on/module:module.undeclared",
		"dangling_reference rel:18/config:empty/var.x/depends_on/config:module.empty/x",
	})
	found := false
	for _, claim := range index.Claims {
		if claim.ID == "claim:module:module.empty/not-found" {
			found = claim.Status == core.Unknown && claim.Statement == "module.empty is read from a directory that holds no Terraform file in this source. What it declares is not recorded."
		}
	}
	if !found {
		t.Error("a call into a directory without Terraform is not recorded as unknown")
	}
}

// An update writes what a full rebuild writes: a change in a module reaches the edges of its
// callers, whose documents did not change and are not read again.
func TestModuleEdgesAfterAnUpdate(t *testing.T) {
	files := map[string]string{}
	for path, text := range modules {
		files[path] = text
	}
	memory := pipeline.NewMemory()
	run(t, files, memory)

	files["modules/network/outputs.tf"] = "output \"subnet_id\" {\n  value = aws_subnet.b.id\n}\n"
	files["modules/network/main.tf"] += "\nresource \"aws_subnet\" \"b\" {}\n"
	delete(files, "modules/app/inner/main.tf")
	updated, report := run(t, files, memory)
	rebuilt, _ := run(t, files, nil)
	if !report.Remembered || report.Documents.Reused == 0 {
		t.Errorf("nothing was reused: %+v", report.Documents)
	}
	got, _ := core.SerializeIndex(updated)
	want, _ := core.SerializeIndex(rebuilt)
	if got != want {
		t.Errorf("an update differs from a full rebuild:\n%s", strings.Join(indexEdges(updated, "depends_on", "references"), "\n"))
	}
	edges := strings.Join(indexEdges(updated, "depends_on", "references"), "\n")
	for _, want := range []string{"module:env/prod/module.network -depends_on-> resource:modules/network/aws_subnet.b @env/prod/main.tf:1-4"} {
		if !strings.Contains(edges, want) {
			t.Errorf("no %s", want)
		}
	}
	for _, gone := range []string{"output.vpc_id", "aws_eip.one"} {
		if strings.Contains(edges, gone) {
			t.Errorf("an edge to %s is still there", gone)
		}
	}
}

var variableFiles = map[string]string{
	"env/prod/variables.tf": `variable "location" {}

variable "apps" {}

variable "ops_contact" {
  sensitive = true
}

variable "deploy_client_secret" {}

variable "tags" {}
`,
	"env/prod/terraform.tfvars": `location = "japaneast"

# WI #4310: a year, for the audit.
retention_days = 365

apps = {
  core_api = {
    cpu    = 1.0
    memory = "2Gi" # WI #4203
  }
  api_token = "abcdef123456"
}

# was oncall-old@example.invalid
ops_contact = "oncall@example.invalid"

deploy_client_secret = "hunter2hunter2"

tags = {
  for k in [] : k => k
}
`,
	// A variable file that lies apart from what declares its variables.
	"vars/shared.tfvars": "location = \"japanwest\"\nops_contact = \"other@example.invalid\"\n",
	"env/dev/main.tf":    "variable \"retention_days\" {}\n",
}

func TestVariableFiles(t *testing.T) {
	index, report := run(t, variableFiles, nil)
	if len(report.Diagnostics) != 0 || len(report.SecretFindings) != 0 {
		t.Errorf("something was dropped or redacted: %+v %+v", report.Diagnostics, report.SecretFindings)
	}
	var entities []string
	for _, entity := range index.Entities {
		if strings.Contains(entity.ID, ".tfvars/") {
			entities = append(entities, entity.ID+" | "+entity.Type+" | "+entity.Name+" | "+entity.Description+" | "+entity.ConfigPath)
		}
	}
	sameLines(t, "each assignment, and each entry of an object, is configuration of its own", entities, []string{
		"config:env/prod/terraform.tfvars/apps | configuration | apps | apps as set in env/prod/terraform.tfvars. | apps",
		"config:env/prod/terraform.tfvars/apps.api_token | configuration | apps.api_token | apps.api_token as set in env/prod/terraform.tfvars. | apps.api_token",
		"config:env/prod/terraform.tfvars/apps.core_api | configuration | apps.core_api | apps.core_api as set in env/prod/terraform.tfvars. | apps.core_api",
		"config:env/prod/terraform.tfvars/apps.core_api.cpu | configuration | apps.core_api.cpu | apps.core_api.cpu as set in env/prod/terraform.tfvars. | apps.core_api.cpu",
		"config:env/prod/terraform.tfvars/apps.core_api.memory | configuration | apps.core_api.memory | apps.core_api.memory as set in env/prod/terraform.tfvars. | apps.core_api.memory",
		"config:env/prod/terraform.tfvars/deploy_client_secret | configuration | deploy_client_secret | deploy_client_secret as set in env/prod/terraform.tfvars. | deploy_client_secret",
		"config:env/prod/terraform.tfvars/location | configuration | location | location as set in env/prod/terraform.tfvars. | location",
		"config:env/prod/terraform.tfvars/ops_contact | configuration | ops_contact | ops_contact as set in env/prod/terraform.tfvars. | ops_contact",
		"config:env/prod/terraform.tfvars/retention_days | configuration | retention_days | retention_days as set in env/prod/terraform.tfvars. | retention_days",
		"config:env/prod/terraform.tfvars/tags | configuration | tags | tags as set in env/prod/terraform.tfvars. | tags",
		"config:vars/shared.tfvars/location | configuration | location | location as set in vars/shared.tfvars. | location",
		"config:vars/shared.tfvars/ops_contact | configuration | ops_contact | ops_contact as set in vars/shared.tfvars. | ops_contact",
	})

	said := map[string]string{}
	for _, claim := range index.Claims {
		if strings.Contains(claim.ID, ".tfvars/") {
			said[claim.ID] = claim.Status + ": " + claim.Statement
		}
	}
	const located = " is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source."
	want := map[string]string{
		// A value is repeated when a variable of its name is declared in the source and no
		// declaration of that name is sensitive.
		"claim:config:env/prod/terraform.tfvars/location/value":             `confirmed_fact: location is "japaneast" in env/prod/terraform.tfvars.`,
		"claim:config:env/prod/terraform.tfvars/retention_days/value":       "confirmed_fact: retention_days is 365 in env/prod/terraform.tfvars.",
		"claim:config:env/prod/terraform.tfvars/apps.core_api.cpu/value":    "confirmed_fact: apps.core_api.cpu is 1.0 in env/prod/terraform.tfvars.",
		"claim:config:env/prod/terraform.tfvars/apps.core_api.memory/value": `confirmed_fact: apps.core_api.memory is "2Gi" in env/prod/terraform.tfvars.`,
		"claim:config:vars/shared.tfvars/location/value":                    `confirmed_fact: location is "japanwest" in vars/shared.tfvars.`,
		// What spans lines is located.
		"claim:config:env/prod/terraform.tfvars/apps/value":          "confirmed_fact: apps is set in env/prod/terraform.tfvars to a value that spans lines 6-12. It is not copied here; read the source.",
		"claim:config:env/prod/terraform.tfvars/apps.core_api/value": "confirmed_fact: apps.core_api is set in env/prod/terraform.tfvars to a value that spans lines 7-10. It is not copied here; read the source.",
		"claim:config:env/prod/terraform.tfvars/tags/value":          "confirmed_fact: tags is set in env/prod/terraform.tfvars to a value that spans lines 19-21. It is not copied here; read the source.",
		// What may be a secret is withheld: by its name, in whole, ...
		"claim:config:env/prod/terraform.tfvars/apps.api_token/value":       "confirmed_fact: apps.api_token is set in env/prod/terraform.tfvars to a value that is withheld because its name suggests a secret.",
		"claim:config:env/prod/terraform.tfvars/deploy_client_secret/value": "confirmed_fact: deploy_client_secret is set in env/prod/terraform.tfvars to a value that is withheld because its name suggests a secret.",
		// ... because a variable of that name is declared sensitive, wherever the file lies, ...
		"claim:config:env/prod/terraform.tfvars/ops_contact/value": "confirmed_fact: ops_contact is set in env/prod/terraform.tfvars to a value that is withheld because a variable of that name is declared sensitive.",
		"claim:config:vars/shared.tfvars/ops_contact/value":        "confirmed_fact: ops_contact is set in vars/shared.tfvars to a value that is withheld because a variable of that name is declared sensitive.",
		// The comments stand with what they are written on, under the same rule.
		"claim:config:env/prod/terraform.tfvars/retention_days/comment":       "inference: A comment on retention_days in env/prod/terraform.tfvars says: WI #4310: a year, for the audit.",
		"claim:config:env/prod/terraform.tfvars/apps.core_api.memory/comment": "inference: A comment on apps.core_api.memory in env/prod/terraform.tfvars says: WI #4203",
		"claim:config:env/prod/terraform.tfvars/ops_contact/comment":          "inference: A comment on ops_contact in env/prod/terraform.tfvars" + located,
	}
	for id, statement := range want {
		if said[id] != statement {
			t.Errorf("%s: %q, want %q", id, said[id], statement)
		}
	}
	if len(said) != len(want) {
		t.Errorf("%d claims about what variable files set, want %d: %v", len(said), len(want), said)
	}
	text, _ := core.SerializeIndex(index)
	for _, secret := range []string{"oncall@example.invalid", "oncall-old@example.invalid", "other@example.invalid", "hunter2", "abcdef123456"} {
		if strings.Contains(text, secret) {
			t.Errorf("the index holds %q", secret)
		}
	}

	inFile := func(line string) bool { return strings.Contains(line, ".tfvars/") }
	sameLines(t, "a variable depends on what the file of its directory sets; an entry is part of its assignment",
		between(indexEdges(index, "depends_on", "part_of"), inFile), []string{
			"config:env/prod/terraform.tfvars/apps.api_token -part_of-> config:env/prod/terraform.tfvars/apps @env/prod/terraform.tfvars:6-12",
			"config:env/prod/terraform.tfvars/apps.core_api -part_of-> config:env/prod/terraform.tfvars/apps @env/prod/terraform.tfvars:6-12",
			"config:env/prod/terraform.tfvars/apps.core_api.cpu -part_of-> config:env/prod/terraform.tfvars/apps @env/prod/terraform.tfvars:6-12",
			"config:env/prod/terraform.tfvars/apps.core_api.memory -part_of-> config:env/prod/terraform.tfvars/apps @env/prod/terraform.tfvars:6-12",
			"config:env/prod/var.apps -depends_on-> config:env/prod/terraform.tfvars/apps @env/prod/terraform.tfvars:6-12",
			"config:env/prod/var.deploy_client_secret -depends_on-> config:env/prod/terraform.tfvars/deploy_client_secret @env/prod/terraform.tfvars:17-17",
			"config:env/prod/var.location -depends_on-> config:env/prod/terraform.tfvars/location @env/prod/terraform.tfvars:1-1",
			"config:env/prod/var.ops_contact -depends_on-> config:env/prod/terraform.tfvars/ops_contact @env/prod/terraform.tfvars:15-15",
			"config:env/prod/var.tags -depends_on-> config:env/prod/terraform.tfvars/tags @env/prod/terraform.tfvars:19-21",
		})

	// Without a declaration of its name in the source, whether a value is sensitive cannot be
	// told, so it is not repeated.
	alone, _ := run(t, map[string]string{"prod.tfvars": "name = \"x\"\n# a note\nsize = 3\n"}, nil)
	for _, claim := range alone.Claims {
		switch claim.ID {
		case "claim:config:prod.tfvars/name/value":
			if claim.Statement != "name is set in prod.tfvars to a value that is not repeated here: no variable of that name is declared in this source, so whether it is sensitive cannot be told." {
				t.Errorf("%q", claim.Statement)
			}
		case "claim:config:prod.tfvars/size/comment":
			if claim.Statement != "A comment on size in prod.tfvars"+located {
				t.Errorf("%q", claim.Statement)
			}
		}
	}
	if len(alone.Claims) != 3 || len(alone.Entities) != 2 {
		t.Errorf("%d claims, %d entities", len(alone.Claims), len(alone.Entities))
	}
}

// A variable file written as JSON (`*.tfvars.json`) is read like one written in HCL: each member
// of its object is an assignment, an object in it has entries, and what it sets is stated by the
// same rule (ADR 0095). It holds no comment.
func TestVariableFilesWrittenAsJSON(t *testing.T) {
	index, report := run(t, map[string]string{
		"env/prod/variables.tf": "variable \"location\" {}\nvariable \"retention_days\" {}\nvariable \"apps\" {}\nvariable \"ops_contact\" {\n  sensitive = true\n}\n",
		"env/prod/terraform.tfvars.json": `{
  "location": "japaneast",
  "retention_days": 365,
  "apps": {
    "core_api": { "cpu": 1.0, "memory": "2Gi" },
    "api_token": "abcdef123456"
  },
  "ops_contact": "oncall@example.invalid",
  "zones": ["1", "2"]
}
`,
	}, nil)
	if len(report.Diagnostics) != 0 || len(report.SecretFindings) != 0 {
		t.Errorf("something was dropped or redacted: %+v %+v", report.Diagnostics, report.SecretFindings)
	}
	said := map[string]string{}
	for _, claim := range index.Claims {
		if strings.Contains(claim.ID, ".tfvars.json/") {
			said[claim.ID] = claim.Statement
		}
	}
	const file = "env/prod/terraform.tfvars.json"
	want := map[string]string{
		"claim:config:" + file + "/location/value":             `location is "japaneast" in ` + file + `.`,
		"claim:config:" + file + "/retention_days/value":       "retention_days is 365 in " + file + ".",
		"claim:config:" + file + "/apps/value":                 "apps is set in " + file + " to a value that spans lines 4-7. It is not copied here; read the source.",
		"claim:config:" + file + "/apps.core_api/value":        `apps.core_api is { "cpu": 1.0, "memory": "2Gi" } in ` + file + `.`,
		"claim:config:" + file + "/apps.core_api.cpu/value":    "apps.core_api.cpu is 1.0 in " + file + ".",
		"claim:config:" + file + "/apps.core_api.memory/value": `apps.core_api.memory is "2Gi" in ` + file + `.`,
		"claim:config:" + file + "/apps.api_token/value":       "apps.api_token is set in " + file + " to a value that is withheld because its name suggests a secret.",
		"claim:config:" + file + "/ops_contact/value":          "ops_contact is set in " + file + " to a value that is withheld because a variable of that name is declared sensitive.",
		"claim:config:" + file + "/zones/value":                "zones is set in " + file + " to a value that is not repeated here: no variable of that name is declared in this source, so whether it is sensitive cannot be told.",
	}
	for id, statement := range want {
		if said[id] != statement {
			t.Errorf("%s: %q, want %q", id, said[id], statement)
		}
	}
	if len(said) != len(want) {
		t.Errorf("%d claims, want %d: %v", len(said), len(want), said)
	}
	edges := strings.Join(indexEdges(index, "depends_on"), "\n")
	if !strings.Contains(edges, "config:env/prod/var.location -depends_on-> config:"+file+"/location @"+file+":2-2") {
		t.Errorf("the variable does not depend on what the file sets:\n%s", edges)
	}
	text, _ := core.SerializeIndex(index)
	for _, secret := range []string{"oncall@example.invalid", "abcdef123456"} {
		if strings.Contains(text, secret) {
			t.Errorf("the index holds %q", secret)
		}
	}
	// A name or a value written with escapes is said as it reads, so that a name that suggests a
	// secret withholds what it is in, however it is written.
	escaped, _ := run(t, map[string]string{
		"variables.tf":     "variable \"apps\" {}\n",
		"prod.tfvars.json": `{"apps": {"api_\u0074oken": "s3cr3t-v4lue", "name": "\u0061pi"}}` + "\n",
	}, nil)
	for _, claim := range escaped.Claims {
		if strings.Contains(claim.Statement, "s3cr3t") || strings.Contains(claim.Statement, `\u`) {
			t.Errorf("%s: %s", claim.ID, claim.Statement)
		}
	}
	// What is not an object of members is not read, and says so as any document that is not.
	for _, broken := range []string{`["location"]`, `{"location": }`, `{"location": "a"} {}`, `{"a": {"b": ` + strings.Repeat("[", 200) + strings.Repeat("]", 200) + `}}`} {
		if nodes, ok := parseVariablesJSON(broken); ok {
			t.Errorf("%s was read: %+v", broken, nodes)
		}
	}
}

// A root applied with a variable file per environment keeps the files in a directory of their
// own under it (ADR 0060): such a file sets the variables of the directory above, one step only,
// and only when its own directory holds no Terraform file.
func TestVariableFilesInADirectoryUnderTheRoot(t *testing.T) {
	index, _ := run(t, map[string]string{
		"infra/variables.tf":      "variable \"size\" {}\nvariable \"zone\" {}\n",
		"infra/env/dev.tfvars":    "size = 1\n",
		"infra/env/prod.tfvars":   "size = 4\nzone = \"b\"\n",
		"infra/env/deep/x.tfvars": "size = 9\n",
		// A directory with a Terraform file of its own is a root, and its file sets its variables.
		"infra/stack/main.tf":    "variable \"size\" {}\n",
		"infra/stack/stg.tfvars": "size = 2\n",
	}, nil)
	inFile := func(line string) bool { return strings.Contains(line, ".tfvars/") }
	sameLines(t, "the files under the root set its variables", between(indexEdges(index, "depends_on"), inFile), []string{
		"config:infra/stack/var.size -depends_on-> config:infra/stack/stg.tfvars/size @infra/stack/stg.tfvars:1-1",
		"config:infra/var.size -depends_on-> config:infra/env/dev.tfvars/size @infra/env/dev.tfvars:1-1",
		"config:infra/var.size -depends_on-> config:infra/env/prod.tfvars/size @infra/env/prod.tfvars:1-1",
		"config:infra/var.zone -depends_on-> config:infra/env/prod.tfvars/zone @infra/env/prod.tfvars:2-2",
	})
}

// What is kept of a run holds nothing of a variable file but what the index holds, and an
// update that changes what a declaration says writes what a full rebuild writes.
func TestVariableFilesAfterAnUpdate(t *testing.T) {
	files := map[string]string{}
	for path, text := range variableFiles {
		files[path] = text
	}
	memory := pipeline.NewMemory()
	run(t, files, memory)
	kept := memory.Serialize()
	for _, secret := range []string{"oncall@example.invalid", "hunter2", "abcdef123456", "japaneast"} {
		if strings.Contains(kept, secret) && secret != "japaneast" {
			t.Errorf("what the run kept holds %q", secret)
		}
	}

	// The variable becomes sensitive in a document the variable file does not name.
	files["env/prod/variables.tf"] = strings.Replace(files["env/prod/variables.tf"], "variable \"location\" {}", "variable \"location\" {\n  sensitive = true\n}", 1)
	updated, _ := run(t, files, memory)
	rebuilt, _ := run(t, files, nil)
	got, _ := core.SerializeIndex(updated)
	want, _ := core.SerializeIndex(rebuilt)
	if got != want {
		t.Error("an update differs from a full rebuild")
	}
	if strings.Contains(got, "japaneast") || strings.Contains(got, "japanwest") {
		t.Error("a value is still repeated after its variable was declared sensitive")
	}
}

// Whether a value may be stated is decided for the worst case that cannot be ruled out.
func TestAVariableFileIsReadForTheWorstCase(t *testing.T) {
	valuesOf := func(files map[string]string) map[string]string {
		index, _ := run(t, files, nil)
		out := map[string]string{}
		for _, claim := range index.Claims {
			if strings.Contains(claim.ID, ".tfvars/") {
				out[strings.TrimPrefix(claim.ID, "claim:config:")] = claim.Statement
			}
		}
		return out
	}

	// `sensitive` is anything but a plain false: a variable is taken for sensitive.
	for _, written := range []string{"true", "(true)", `"true"`, "var.is_secret", "!false", "true # for now"} {
		said := valuesOf(map[string]string{
			"main.tf":     "variable \"contact\" {\n  sensitive = " + written + "\n  default   = \"default@example.invalid\"\n}\n\noutput \"o\" {\n  sensitive = " + written + "\n  value     = \"out@example.invalid\"\n}\n",
			"prod.tfvars": "contact = \"oncall@example.invalid\"\n",
		})
		if said["prod.tfvars/contact/value"] != "contact is set in prod.tfvars to a value that is withheld because a variable of that name is declared sensitive." {
			t.Errorf("sensitive = %s: %q", written, said["prod.tfvars/contact/value"])
		}
		index, _ := run(t, map[string]string{"main.tf": "variable \"contact\" {\n  sensitive = " + written + "\n  default   = \"default@example.invalid\"\n}\n\noutput \"o\" {\n  sensitive = " + written + "\n  value     = \"out@example.invalid\"\n}\n"}, nil)
		if text, _ := core.SerializeIndex(index); strings.Contains(text, "default@example.invalid") || strings.Contains(text, "out@example.invalid") {
			t.Errorf("sensitive = %s: the default or the value of the output is stated", written)
		}
	}
	if said := valuesOf(map[string]string{"main.tf": "variable \"contact\" {\n  sensitive = false\n}\n", "prod.tfvars": "contact = \"x@example.invalid\"\n"}); said["prod.tfvars/contact/value"] != `contact is "x@example.invalid" in prod.tfvars.` {
		t.Errorf("sensitive = false: %q", said["prod.tfvars/contact/value"])
	}

	// A Terraform document of the source that cannot be read may be the one that declares a
	// variable sensitive. Then nothing a variable file sets is repeated.
	unreadable := "variable \"contact\" {\n  x = " + strings.Repeat(`"${`, maxStringDepth+10) + strings.Repeat(`}"`, maxStringDepth+10) + "\n}\n"
	const untold = " to a value that is not repeated here: a Terraform file of this source could not be read, so whether it is sensitive cannot be told."
	for name, files := range map[string]map[string]string{
		"a document the reader refuses": {"modules/a/variables.tf": "variable \"contact\" {}\n", "root/broken.tf": unreadable, "root/prod.tfvars": "contact = \"oncall@example.invalid\"\n"},
		"a document written as JSON":    {"modules/a/variables.tf": "variable \"contact\" {}\n", "root/variables.tf.json": "{}\n", "root/prod.tfvars": "contact = \"oncall@example.invalid\"\n"},
	} {
		if said := valuesOf(files); said["root/prod.tfvars/contact/value"] != "contact is set in root/prod.tfvars"+untold {
			t.Errorf("%s: %q", name, said["root/prod.tfvars/contact/value"])
		}
	}

	// A comment in a variable file that reads like an assignment is one that was left there:
	// it is repeated only if that assignment could be.
	const located = " is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source."
	said := valuesOf(map[string]string{
		"main.tf": "variable \"location\" {}\n\nvariable \"zone\" {}\n\nvariable \"size\" {}\n\nvariable \"contact\" {\n  sensitive = true\n}\n",
		"prod.tfvars": `# contact = "old@example.invalid"
location = "japaneast"

# unknown_name = "x@example.invalid"
size = 3

# size = 2 until WI #7
zone = "japanwest"
`,
	})
	for id, want := range map[string]string{
		"prod.tfvars/location/comment": "A comment on location in prod.tfvars" + located,
		"prod.tfvars/size/comment":     "A comment on size in prod.tfvars" + located,
		"prod.tfvars/zone/comment":     "A comment on zone in prod.tfvars says: size = 2 until WI #7",
	} {
		if said[id] != want {
			t.Errorf("%s: %q, want %q", id, said[id], want)
		}
	}
	for id, statement := range said {
		if strings.Contains(statement, "example.invalid") {
			t.Errorf("%s repeats what a comment assigns: %q", id, statement)
		}
	}
}

// What was kept of a document is input like any other. Kept in another shape than this reader
// writes, it says nothing: not that a document declares no variable, and not that one is not
// sensitive.
func TestFactsOfAnotherShapeSayNothing(t *testing.T) {
	whole := facts{variables: []declaredVariable{{name: "a", sensitive: true}}}.json()
	if found, ok := factsFrom(whole); !ok || len(found.variables) != 1 || !found.variables[0].sensitive || found.refused {
		t.Errorf("what this reader wrote is not read back: %+v, %v", found, ok)
	}
	object := whole.(jsonx.Object)
	for _, missing := range []string{"calls", "declares", "reads", "variables", "refused"} {
		var without jsonx.Object
		for _, member := range object {
			if member.Key != missing {
				without = append(without, member)
			}
		}
		if _, ok := factsFrom(without); ok {
			t.Errorf("facts without %q are taken for whole", missing)
		}
	}
	for _, other := range []any{nil, "text", []any{}, jsonx.Object{{Key: "variables", Value: "none"}}} {
		if _, ok := factsFrom(other); ok {
			t.Errorf("%v is taken for facts", other)
		}
	}
}

// What a reference means is often only said through a module: the module names a variable,
// and each call hands it something else. The edge of the vocabulary is then worked out by
// following the value, and recorded as what it is: an inference.
func TestWhatAVocabularyMeansThroughAModuleCall(t *testing.T) {
	vocabulary := Vocabulary{EdgeRules: []EdgeRule{
		{OwnerType: "aws_endpoint", Attribute: "connection.target_id", Relationship: "aws:connects_to", FromOwner: true},
		{OwnerType: "aws_db_instance", Attribute: "vpc_security_group_ids", TargetType: "aws_security_group", Relationship: "aws:attached_to"},
	}}
	files := map[string]string{
		"modules/app/main.tf": `variable "vault_id" {}

variable "groups" {}

resource "aws_endpoint" "vault" {
  connection {
    target_id = var.vault_id
  }
}

resource "aws_db_instance" "orders" {
  vpc_security_group_ids = var.groups
}
`,
		// Handed a data source of the directory that calls.
		"env/prod/main.tf": `data "aws_vault" "shared" {}

module "app" {
  source   = "../../modules/app"
  vault_id = data.aws_vault.shared.id
  groups   = [aws_security_group.db.id, aws_vault.not_a_group.id]
}

resource "aws_security_group" "db" {}
resource "aws_vault" "not_a_group" {}
`,
		// Handed an output of another module, through a local value.
		"env/dev/main.tf": `locals {
  vault = module.vault.id
}

module "vault" {
  source = "../../modules/vault"
}

module "app" {
  source   = "../../modules/app"
  vault_id = local.vault
  groups   = []
}
`,
		"modules/vault/main.tf": "resource \"aws_vault\" \"main\" {}\n\noutput \"id\" {\n  value = aws_vault.main.id\n}\n",
	}
	index, report := runWith(t, files, nil, vocabulary)
	if len(report.Diagnostics) != 0 {
		t.Errorf("something was dropped: %+v", report.Diagnostics)
	}
	var got []string
	evidence := map[string]string{}
	for _, record := range index.Evidence {
		if record.Locator.Lines != nil {
			evidence[record.ID] = record.Locator.Path + ":" + strconv.Itoa(record.Locator.Lines.Start)
		}
	}
	for _, edge := range index.Relationships {
		if !strings.HasPrefix(edge.Type, "aws:") {
			continue
		}
		var cited []string
		for _, id := range edge.EvidenceIDs {
			cited = append(cited, evidence[id])
		}
		got = append(got, edge.From+" -"+edge.Type+"-> "+edge.To+" ["+edge.Status+" "+strconv.FormatFloat(edge.Confidence, 'f', -1, 64)+" by "+edge.AssertedBy.ID+"] @"+strings.Join(cited, ","))
	}
	sort.Strings(got)
	sameLines(t, "the edges of the vocabulary, through the calls", got, []string{
		// The line in the module that names the variable, and the line that names what it is.
		"resource:env/prod/aws_security_group.db -aws:attached_to-> resource:modules/app/aws_db_instance.orders [inference 0.8 by terraform-project] @modules/app/main.tf:12,env/prod/main.tf:6",
		"resource:modules/app/aws_endpoint.vault -aws:connects_to-> resource:env/prod/data.aws_vault.shared [inference 0.8 by terraform-project] @modules/app/main.tf:7,env/prod/main.tf:5",
		"resource:modules/app/aws_endpoint.vault -aws:connects_to-> resource:modules/vault/aws_vault.main [inference 0.8 by terraform-project] @modules/app/main.tf:7,modules/vault/main.tf:4",
	})

	// An update writes what a full rebuild writes when the call hands the module something else.
	memory := pipeline.NewMemory()
	runWith(t, files, memory, vocabulary)
	files["env/prod/main.tf"] = strings.Replace(files["env/prod/main.tf"], "data.aws_vault.shared.id", "aws_vault.not_a_group.id", 1)
	updated, _ := runWith(t, files, memory, vocabulary)
	rebuilt, _ := runWith(t, files, nil, vocabulary)
	a, _ := core.SerializeIndex(updated)
	b, _ := core.SerializeIndex(rebuilt)
	if a != b || !strings.Contains(a, "aws:connects_to/resource:env/prod/aws_vault.not_a_group") || strings.Contains(a, "connects_to/resource:env/prod/data.aws_vault.shared") {
		t.Error("an update differs from a full rebuild, or the edge did not follow the change")
	}
}

// What a call gives a variable of a module of the source is stated by the linker, as far as the
// module allows: a variable declared sensitive gets nothing of its value said, nor of what it
// holds, nor a comment next to it; one the module does not declare is not repeated; a value that
// only points elsewhere is said wherever it is given (ADR 0099). What the call is read for on
// its own states none of it.
func TestWhatACallGivesAModuleIsStatedAsTheModuleAllows(t *testing.T) {
	files := map[string]string{
		"main.tf":    "module \"db\" {\n  source = \"./db\"\n  tier   = \"standard\"\n  # was: Invented-Old-1Qa\n  phrase = \"Invented-Phrase-2Ws\"\n  admin  = {\n    pin = \"Invented-Pin-3Ed\"\n  }\n  from   = var.phrase_source\n  extra  = \"Invented-Extra-4Rf\"\n}\n\nvariable \"phrase_source\" {}\n",
		"db/main.tf": "variable \"tier\" {}\n\nvariable \"phrase\" {\n  sensitive = true\n}\n\nvariable \"admin\" {\n  sensitive = true\n}\n\nvariable \"from\" {\n  sensitive = true\n}\n",
	}
	index, _ := run(t, files, nil)
	said := map[string]string{}
	for _, claim := range index.Claims {
		if strings.HasPrefix(claim.ID, "claim:config:module.db/") {
			said[claim.ID] = claim.Statement
		}
	}
	for id, want := range map[string]string{
		"claim:config:module.db/tier/value":      `tier is "standard".`,
		"claim:config:module.db/phrase/value":    "phrase is set to " + argumentSensitive,
		"claim:config:module.db/admin/value":     "admin is set to " + argumentSensitive,
		"claim:config:module.db/admin.pin/value": "admin.pin is set to " + argumentSensitive,
		"claim:config:module.db/from/value":      "from is var.phrase_source.",
		"claim:config:module.db/extra/value":     "extra is set to " + argumentUndeclared,
		"claim:config:module.db/phrase/comment":  "A comment on phrase of module.db" + commentNotRepeated,
	} {
		if said[id] != want {
			t.Errorf("%s: %q, want %q", id, said[id], want)
		}
	}
	text := jsonx.Stringify(index.JSON(), 0)
	for _, secret := range []string{"Invented-Old-1Qa", "Invented-Phrase-2Ws", "Invented-Pin-3Ed", "Invented-Extra-4Rf"} {
		if strings.Contains(text, secret) {
			t.Errorf("the index holds %q", secret)
		}
	}

	// The extractor alone says nothing of what the call gives.
	alone := extracted(t, "main.tf", files["main.tf"])
	for _, claim := range alone.Claims {
		if strings.HasPrefix(claim.ID, "claim:config:module.db/") && claim.ID != "claim:config:module.db/source/value" {
			t.Errorf("the extractor states %s: %s", claim.ID, claim.Statement)
		}
	}
}

// A rule of the vocabulary whose attribute names a variable that nothing hands a resource is read
// from the name of the variable (ADR 0091): the words of `api_security_group_id` without those of
// the type the rule names and of an identifier leave `api`, and the one resource of the directory
// of that name is what the rule means, as an inference that cites the line. Two resources of that
// name, or none, give nothing; a variable a call hands a resource is followed as before.
func TestWhatARuleMeansByTheNameOfAVariableNothingSets(t *testing.T) {
	vocabulary := Vocabulary{EdgeRules: []EdgeRule{
		{OwnerType: "aws_security_group", Attribute: "ingress.security_groups", TargetType: "aws_security_group", Relationship: "aws:allows", FromOwner: true},
	}}
	files := map[string]string{
		"infra/main.tf": `variable "api_security_group_id" {}
variable "batch_sg_id" {}
variable "worker_security_group_id" {}

resource "aws_security_group" "db" {
  ingress {
    security_groups = [var.api_security_group_id]
  }
  ingress {
    security_groups = [var.batch_sg_id, var.worker_security_group_id]
  }
}

resource "aws_ecs_service" "api" {}
resource "aws_ecs_service" "worker" {}
resource "aws_lambda_function" "worker" {}
`,
	}
	index, _ := runWith(t, files, nil, vocabulary)
	got := indexEdges(index, "aws:allows")
	for i, line := range got {
		for _, edge := range index.Relationships {
			if strings.HasPrefix(line, edge.From+" -"+edge.Type+"-> "+edge.To+" ") {
				got[i] += " [" + edge.Status + "]"
			}
		}
	}
	sameLines(t, "what the rule means by the names of the variables", got, []string{
		"resource:infra/aws_security_group.db -aws:allows-> resource:infra/aws_ecs_service.api @infra/main.tf:7-7 [inference]",
	})
}
