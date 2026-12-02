package cloudformation

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/pipeline"
)

var deployed = map[string]string{
	"infra/root.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
  DbSize:
    Type: String
  AdminPin:
    Type: String
    NoEcho: true
  DbPassword:
    Type: String
  Kept:
    Type: String
Resources:
  Db:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: db.yaml
      Parameters:
        Env: !Ref Env
`,
	"infra/db.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
Resources:
  Topic:
    Type: AWS::SNS::Topic
`,
	"infra/params/prod.json": `[
  {"ParameterKey": "Env", "ParameterValue": "prod"},
  {"ParameterKey": "DbSize", "ParameterValue": "db.r6g.large"},
  {"ParameterKey": "AdminPin", "ParameterValue": "4411-pin"},
  {"ParameterKey": "DbPassword", "ParameterValue": "plain-text-word"},
  {"ParameterKey": "Kept", "UsePreviousValue": true}
]
`,
	"infra/params/dev.json": `{
  "Parameters": {
    "Env": "dev",
    "DbSize": "db.t4g.micro"
  }
}
`,
	"infra/params/env-only.json": `[{"ParameterKey": "Env", "ParameterValue": "stg"}]`,
	"other/unrelated.json":       `[{"ParameterKey": "Nowhere", "ParameterValue": "value-of-nowhere"}]`,
	"other/not-parameters.json":  `[{"Key": "Env", "Value": "x"}]`,
	"other/also-not.json":        `{"Parameters": {"Env": "x"}, "Resources": {}}`,
	"other/package.json":         `{"name": "shop"}`,
	"other/samconfig-like.toml":  "[prod.deploy.parameters]\nparameter_overrides = \"Env=never-read\"\n",
	"app/template.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Transform: AWS::Serverless-2016-10-31
Parameters:
  Stage:
    Type: String
  TableName:
    Type: String
  ApiToken:
    Type: String
Resources:
  Orders:
    Type: AWS::Serverless::Function
`,
	"app/samconfig.toml": `version = 0.1

[default.global.parameters]
stack_name = "shop" # the name of the stack

[prod.deploy.parameters]
template_file = "template.yaml"
region = "eu-west-1"
parameter_overrides = "Stage=prod TableName=\"orders prod\" ApiToken=abcdefgh12345678 Extra=1"

[dev.deploy.parameters]
parameter_overrides = [
  "Stage=dev",
  'TableName=orders-dev',
]
`,
}

func TestParameterFilesAreReadOnlyByASourceThatWasTold(t *testing.T) {
	index, report := run(t, deployed, nil)
	clean(t, report)
	for _, entity := range index.Entities {
		if strings.Contains(entity.ID, "params/") || strings.Contains(entity.ID, "samconfig") || strings.Contains(entity.ID, "unrelated") {
			t.Errorf("%s was made of a parameter file nobody said to read", entity.ID)
		}
	}
	text := serialized(t, index)
	for _, never := range []string{"db.r6g.large", "4411", "plain-text-word", "value-of-nowhere", "orders prod", "abcdefgh12345678"} {
		if strings.Contains(text, never) {
			t.Errorf("the index holds %q", never)
		}
	}
}

func TestWhatAParameterFileSets(t *testing.T) {
	index, report := run(t, deployed, nil, "src:repo")
	clean(t, report)
	const prod, dev, only, sam = "infra/params/prod.json", "infra/params/dev.json", "infra/params/env-only.json", "app/samconfig.toml"
	var files []string
	for _, line := range entitiesOf(index) {
		if strings.Contains(line, ".json/") || strings.Contains(line, ".toml/") {
			files = append(files, line)
		}
	}
	same(t, "entities", files, []string{
		"configuration config:" + prod + "/Env",
		"configuration config:" + prod + "/DbSize",
		"configuration config:" + prod + "/AdminPin",
		"configuration config:" + prod + "/DbPassword",
		"configuration config:" + prod + "/Kept",
		"configuration config:" + dev + "/Env",
		"configuration config:" + dev + "/DbSize",
		"configuration config:" + only + "/Env",
		"configuration config:other/unrelated.json/Nowhere",
		"configuration config:" + sam + "/prod.deploy/Stage",
		"configuration config:" + sam + "/prod.deploy/TableName",
		"configuration config:" + sam + "/prod.deploy/ApiToken",
		"configuration config:" + sam + "/prod.deploy/Extra",
		"configuration config:" + sam + "/dev.deploy/Stage",
		"configuration config:" + sam + "/dev.deploy/TableName",
	})
	var said []string
	for _, line := range claimsOf(index) {
		if strings.HasPrefix(line, "config:infra/params/") || strings.HasPrefix(line, "config:other/") || strings.HasPrefix(line, "config:"+sam) {
			said = append(said, line)
		}
	}
	same(t, "claims", said, []string{
		"config:" + prod + "/Env: Env is prod in " + prod + ". @" + prod + ":2-2",
		"config:" + prod + "/DbSize: DbSize is db.r6g.large in " + prod + ". @" + prod + ":3-3",
		"config:" + prod + "/AdminPin: AdminPin is set in " + prod + " to a value that is withheld because a parameter of that name is declared NoEcho. @" + prod + ":4-4",
		"config:" + prod + "/DbPassword: DbPassword is set in " + prod + " to a value that is withheld because its name suggests a secret. @" + prod + ":5-5",
		"config:" + prod + "/Kept: Kept keeps the value the stack already has, as " + prod + " says. @" + prod + ":6-6",
		"config:" + dev + "/Env: Env is dev in " + dev + ". @" + dev + ":3-3",
		"config:" + dev + "/DbSize: DbSize is db.t4g.micro in " + dev + ". @" + dev + ":4-4",
		"config:" + only + "/Env: Env is stg in " + only + ". @" + only + ":1-1",
		"config:other/unrelated.json/Nowhere: Nowhere is set in other/unrelated.json to " + fileNoTemplate + " @other/unrelated.json:1-1",
		"config:other/unrelated.json/Nowhere [unknown]: Which template other/unrelated.json gives its values to is not recorded: 0 templates of this source that are deployed on their own declare every parameter it sets. @",
		"config:" + sam + "/prod.deploy/Stage: Stage is prod in " + sam + " (prod.deploy). @" + sam + ":9-9",
		"config:" + sam + "/prod.deploy/TableName: TableName is orders prod in " + sam + " (prod.deploy). @" + sam + ":9-9",
		"config:" + sam + "/prod.deploy/ApiToken: ApiToken is set in " + sam + " (prod.deploy) to a value that is withheld because its name suggests a secret. @" + sam + ":9-9",
		"config:" + sam + "/prod.deploy/Extra: Extra is set in " + sam + " (prod.deploy) to " + fileUndeclared + " @" + sam + ":9-9",
		"config:" + sam + "/dev.deploy/Stage: Stage is dev in " + sam + " (dev.deploy). @" + sam + ":13-13",
		"config:" + sam + "/dev.deploy/TableName: TableName is orders-dev in " + sam + " (dev.deploy). @" + sam + ":14-14",
	})
	var sets []string
	for _, line := range edgesOf(index) {
		if strings.Contains(line, ".json/") || strings.Contains(line, ".toml/") {
			sets = append(sets, line)
		}
	}
	const root, app = "config:infra/root.yaml/Parameters.", "config:app/template.yaml/Parameters."
	same(t, "a parameter depends on what a file sets it to", sets, []string{
		// The one template that declares every parameter the file sets and is deployed on its
		// own: that it is the one is worked out.
		root + "Env -depends_on-> config:" + prod + "/Env [inference 0.8]",
		root + "DbSize -depends_on-> config:" + prod + "/DbSize [inference 0.8]",
		root + "AdminPin -depends_on-> config:" + prod + "/AdminPin [inference 0.8]",
		root + "DbPassword -depends_on-> config:" + prod + "/DbPassword [inference 0.8]",
		root + "Kept -depends_on-> config:" + prod + "/Kept [inference 0.8]",
		root + "Env -depends_on-> config:" + dev + "/Env [inference 0.8]",
		root + "DbSize -depends_on-> config:" + dev + "/DbSize [inference 0.8]",
		// The template of a stack in a stack also declares Env, and gets it from that stack.
		root + "Env -depends_on-> config:" + only + "/Env [inference 0.8]",
		// The file names its template.
		app + "Stage -depends_on-> config:" + sam + "/prod.deploy/Stage",
		app + "TableName -depends_on-> config:" + sam + "/prod.deploy/TableName",
		app + "ApiToken -depends_on-> config:" + sam + "/prod.deploy/ApiToken",
		// The file names none: the one beside it, by the convention of the tool.
		app + "Stage -depends_on-> config:" + sam + "/dev.deploy/Stage [inference 0.8]",
		app + "TableName -depends_on-> config:" + sam + "/dev.deploy/TableName [inference 0.8]",
	})
	text := serialized(t, index)
	for _, never := range []string{"4411", "plain-text-word", "value-of-nowhere", "abcdefgh12345678", "never-read", "the name of the stack"} {
		if strings.Contains(text, never) {
			t.Errorf("the index holds %q", never)
		}
	}
}

func TestParameterFilesWhenADocumentCouldNotBeRead(t *testing.T) {
	files := mergeFiles(deployed, map[string]string{"infra/broken.yaml": strings.Repeat("[", 5000)})
	index, _ := run(t, files, nil, "src:repo")
	if text := serialized(t, index); strings.Contains(text, "db.r6g.large") || strings.Contains(text, "Env is prod") {
		t.Error("a value is repeated although a document that may be a template could not be read")
	}
	if got := holding(claimsOf(index), "config:infra/params/prod.json/Env:"); len(got) != 1 || !strings.Contains(got[0], "could not be read, so whether it is never shown cannot be told.") {
		t.Errorf("what is said of the value: %v", got)
	}
}

func TestAnUpdateOfParameterFilesEqualsAFullRebuild(t *testing.T) {
	memory := pipeline.NewMemory()
	run(t, deployed, memory, "src:repo")
	changed := mergeFiles(deployed, map[string]string{
		"infra/params/prod.json": strings.Replace(deployed["infra/params/prod.json"], "db.r6g.large", "db.r6g.xlarge", 1),
		"infra/root.yaml":        strings.Replace(deployed["infra/root.yaml"], "  Env:\n    Type: String\n  DbSize", "  Env:\n    Type: String\n    NoEcho: true\n  DbSize", 1),
		"app/samconfig.toml":     strings.Replace(deployed["app/samconfig.toml"], "Stage=dev", "Stage=test", 1),
	})
	updated, report := run(t, changed, memory, "src:repo")
	if !report.Remembered || report.Documents.Reused == 0 {
		t.Fatalf("the second run was no update: %+v", report.Documents)
	}
	rebuilt, _ := run(t, changed, nil, "src:repo")
	got := serialized(t, updated)
	if got != serialized(t, rebuilt) {
		t.Error("an update differs from a full rebuild")
	}
	for _, said := range []string{"DbSize is db.r6g.xlarge in", "Stage is test in app/samconfig.toml (dev.deploy).", "Env is set in infra/params/prod.json to a value that is withheld because a parameter of that name is declared NoEcho."} {
		if !strings.Contains(got, said) {
			t.Errorf("after the change the index does not say: %s", said)
		}
	}
	for _, gone := range []string{"db.r6g.large", "Env is prod", "Env is dev in", "Env is stg", "Stage is dev"} {
		if strings.Contains(got, gone) {
			t.Errorf("after the change the index still holds %q", gone)
		}
	}
}

func TestReadsTheTablesOfATOMLFile(t *testing.T) {
	tables := parseTOML("# top\nversion = 0.1\n\n[a.b] # c\nplain = \"x # y\" # z\nliteral = 'p\\q'\nescaped = \"a\\tb\\\"c\\u0041\"\nnumber = 42\nflag = true\nlist = [\"one\", 'two', # three\n  \"four\",\n]\nmany = \"\"\"\nfirst\nsecond\"\"\"\n[[skipped]]\nk = 1\n[\"quoted.name\".x]\n\"a key\" = \"v\"\nbroken\n= nothing\nlast = \"unterminated\n")
	var got []string
	for _, table := range tables {
		for _, entry := range table.entries {
			line := table.name + " | " + entry.key + " | " + strings.Join(entry.texts, ",") + " | "
			for _, at := range entry.lines {
				line += " " + string(rune('0'+at))
			}
			got = append(got, line)
		}
	}
	same(t, "tables", got, []string{
		" | version |  | ",
		"a.b | plain | x # y |  5",
		"a.b | literal | p\\q |  6",
		"a.b | escaped | a\tb\"cA |  7",
		"a.b | number |  | ",
		"a.b | flag |  | ",
		"a.b | list | one,two,four |  : : ;",
		"a.b | many | first\nsecond |  =",
		"skipped | k |  | ",
		"quoted.name.x | a key | v |  C",
		"quoted.name.x | last | unterminated |  F",
	})
	for _, hostile := range []string{"", "[", "[a", "a = [", "a = \"", "a = '''", "= 1", "[a]\n[a]\nb = [[1, 2], [3]]\n", "a = [\"x\", [\"y\"]]"} {
		parseTOML(hostile)
	}
}

// A value is stated only when the template the file is for is known and declares the
// parameter. A template of the source that declares a parameter of the same name says nothing
// about a file that is for another template.
func TestAParameterFileWithoutAKnownTemplateStatesNoValue(t *testing.T) {
	index, _ := run(t, map[string]string{
		"a.yaml":    "AWSTemplateFormatVersion: '2010-09-09'\nParameters:\n  Pin:\n    Type: String\nResources:\n  T:\n    Type: AWS::SNS::Topic\n",
		"b.yaml":    "AWSTemplateFormatVersion: '2010-09-09'\nParameters:\n  Pin:\n    Type: String\nResources:\n  T:\n    Type: AWS::SNS::Topic\n",
		"away.json": `[{"ParameterKey": "Pin", "ParameterValue": "1234-value"}, {"ParameterKey": "Elsewhere", "ParameterValue": "v-elsewhere"}]`,
		"both.json": `[{"ParameterKey": "Pin", "ParameterValue": "5678-value"}]`,
	}, nil, "src:repo")
	same(t, "what is said of the values", holding(claimsOf(index), " is set in "), []string{
		"config:away.json/Pin: Pin is set in away.json to " + fileNoTemplate + " @away.json:1-1",
		"config:away.json/Elsewhere: Elsewhere is set in away.json to " + fileNoTemplate + " @away.json:1-1",
		"config:both.json/Pin: Pin is set in both.json to " + fileNoTemplate + " @both.json:1-1",
	})
	if text := serialized(t, index); strings.Contains(text, "1234-value") || strings.Contains(text, "5678-value") || strings.Contains(text, "v-elsewhere") {
		t.Error("a value is repeated although the template the file is for is not known")
	}
}

// What `parameter_overrides` holds is split into names and values only when that can be done
// in one way. Otherwise a part of one value could be taken for another name and its value, so
// nothing of it is read.
func TestOverridesThatCannotBeSplitWithCertaintyAreNotRead(t *testing.T) {
	template := "AWSTemplateFormatVersion: '2010-09-09'\nParameters:\n  Stage:\n    Type: String\n  Other:\n    Type: String\n  DbPassword:\n    Type: String\nResources:\n  T:\n    Type: AWS::SNS::Topic\n"
	for name, written := range map[string]string{
		"an escaped quote":       `"DbPassword=\"hun\\\"ter2 Stage=prod-part\" Other=x-part"`,
		"a backslash":            `"DbPassword=hun\\ ter2 Stage=prod-part"`,
		"a quote that is open":   `"Other=\"x-part Stage=prod-part"`,
		"text behind a quote":    `"Other=\"a\"b Stage=prod-part"`,
		"a quote inside a value": `"Other=x-part\"y Stage=prod-part\""`,
		"a quote in a list":      `["Stage=prod-part", "Other='x-part"]`,
		"a tab between two":      `"Other=x-part\tStage=prod-part"`,
		"a line break in three":  "\"\"\"Other=x-part\nStage=prod-part\"\"\"",
	} {
		index, _ := run(t, map[string]string{
			"template.yaml":  template,
			"samconfig.toml": "[prod.deploy.parameters]\nparameter_overrides = " + written + "\n",
		}, nil, "src:repo")
		text := serialized(t, index)
		for _, never := range []string{"prod-part", "ter2", "x-part"} {
			if strings.Contains(text, never) {
				t.Errorf("%s: the index holds %q", name, never)
			}
		}
		same(t, name, holding(claimsOf(index), "samconfig.toml"), []string{
			"config:samconfig.toml/prod.deploy/parameter_overrides: parameter_overrides of prod.deploy in samconfig.toml is not read: it cannot be split into names and values in one way only. @samconfig.toml:2-2",
		})
	}
	for written, want := range map[string]string{
		`A=1 B=two`:                         "A=1|B=two",
		`A="one two" B='three four'`:        "A=one two|B=three four",
		`ParameterKey=A,ParameterValue=one`: "A=one",
		`  A=1   `:                          "A=1",
		`A= B=2`:                            "A=|B=2",
		`A="" B=2`:                          "A=|B=2",
		`word A=1`:                          "A=1",
		`A=x=y`:                             "A=x=y",
	} {
		pairs, certain := overridesOf(written)
		var got []string
		for _, pair := range pairs {
			got = append(got, pair[0]+"="+pair[1])
		}
		if !certain || strings.Join(got, "|") != want {
			t.Errorf("%s: %v, %v; want %s", written, got, certain, want)
		}
	}
}
