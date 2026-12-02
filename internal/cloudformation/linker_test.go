package cloudformation

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

var stacks = map[string]string{
	"stacks/root.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
Resources:
  Network:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: ./network.yaml
      Parameters:
        Env: !Ref Env
  App:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: app.yaml
      Parameters:
        DbGroupId: !GetAtt Network.Outputs.DbGroupId
        Missing: 1
  Remote:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: https://s3.amazonaws.com/a-bucket/remote.yaml
  Lost:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: gone.yaml
`,
	"stacks/network.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
Resources:
  DbGroup:
    Type: AWS::EC2::SecurityGroup
    Properties:
      GroupDescription: db
Outputs:
  DbGroupId:
    Value: !GetAtt DbGroup.GroupId
`,
	"stacks/app.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  DbGroupId:
    Type: String
Resources:
  Db:
    Type: AWS::RDS::DBInstance
    Properties:
      VPCSecurityGroups:
        - !Ref DbGroupId
`,
}

func TestAStackInAStackIsFollowedIntoItsTemplate(t *testing.T) {
	index, report := run(t, stacks, nil)
	if got := report.DiagnosticCounts.Of("dangling_reference"); got != 1 || len(report.Diagnostics) != 1 {
		t.Errorf("%d references to nothing among %d diagnostics; want the one parameter the template of App does not declare", got, len(report.Diagnostics))
	}
	const root, network, app = "stacks/root.yaml", "stacks/network.yaml", "stacks/app.yaml"
	same(t, "edges", edgesOf(index), []string{
		// What each template says on its own.
		"config:" + root + "/Network/Properties.Parameters.Env -references-> config:" + root + "/Parameters.Env",
		"resource:" + root + "/App -depends_on-> resource:" + root + "/Network",
		"config:" + network + "/Outputs.DbGroupId -depends_on-> resource:" + network + "/DbGroup",
		"config:" + app + "/Db/Properties.VPCSecurityGroups -references-> config:" + app + "/Parameters.DbGroupId",
		// A parameter of a template depends on what the stack made from it is given.
		"config:" + network + "/Parameters.Env -depends_on-> config:" + root + "/Network/Properties.Parameters.Env",
		"config:" + app + "/Parameters.DbGroupId -depends_on-> config:" + root + "/App/Properties.Parameters.DbGroupId",
		// A stack in a stack depends on its template and on what that declares.
		"resource:" + root + "/Network -depends_on-> stack:" + network,
		"resource:" + root + "/Network -depends_on-> resource:" + network + "/DbGroup",
		"resource:" + root + "/App -depends_on-> stack:" + app,
		"resource:" + root + "/App -depends_on-> resource:" + app + "/Db",
		// What reads an output of a stack references that output of its template.
		"config:" + root + "/App/Properties.Parameters.DbGroupId -references-> config:" + network + "/Outputs.DbGroupId",
		// And what the rule of the vocabulary means, followed from the property through the
		// parameter, what the stack is given and the output, to the group.
		"resource:" + network + "/DbGroup -aws:attached_to-> resource:" + app + "/Db [inference 0.8]",
	})
	same(t, "what is not known", holding(claimsOf(index), "[unknown]"), []string{
		"resource:" + root + "/Remote [unknown]: Remote is a stack whose template is not read from a file of this source. What it declares, and what its outputs are, is not recorded. @",
		"resource:" + root + "/Lost [unknown]: Lost is made from stacks/gone.yaml, which is no template that was read in this source. What it declares is not recorded. @",
	})
	for _, edge := range index.Relationships {
		if edge.Type != "aws:attached_to" {
			continue
		}
		if cited := strings.Join(edge.EvidenceIDs, " "); cited != "ev:stacks/app.yaml#L9-10 ev:stacks/network.yaml#L12" {
			t.Errorf("the edge that was followed cites %v", cited)
		}
	}
}

var exchange = map[string]string{
	"net.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
Resources:
  Vpc:
    Type: AWS::EC2::VPC
  DbGroup:
    Type: AWS::EC2::SecurityGroup
Outputs:
  VpcId:
    Value: !Ref Vpc
    Export:
      Name: !Sub "${Env}-vpc-id"
  Zone:
    Value: Z123
    Export:
      Name: shared-zone
  DbGroupId:
    Value: !GetAtt DbGroup.GroupId
    Export:
      Name: !Join ["-", [!Ref Env, db, group]]
  BucketA:
    Value: a
    Export:
      Name: !Sub "${Env}-bucket"
  BucketB:
    Value: b
    Export:
      Name: !Sub "${AWS::StackName}-bucket"
  Token:
    Value: t
    Export:
      Name: shared-api-token
`,
	"app.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Stage:
    Type: String
  Dynamic:
    Type: String
Resources:
  Db:
    Type: AWS::RDS::DBInstance
    Properties:
      VPCSecurityGroups:
        - Fn::ImportValue: !Sub "${Stage}-db-group"
  Thing:
    Type: Custom::Thing
    Properties:
      Zone: !ImportValue shared-zone
      Vpc:
        Fn::ImportValue: !Sub "${Stage}-vpc-id"
      SameVpc: !ImportValue prod-vpc-id
      Elsewhere: !ImportValue made-elsewhere
      Worked: !ImportValue
        Ref: Dynamic
      Bucket:
        Fn::ImportValue: !Sub "${Stage}-bucket"
      ApiToken: !ImportValue shared-api-token
`,
}

func TestAnImportIsJoinedToTheExportItNames(t *testing.T) {
	index, report := run(t, exchange, nil)
	clean(t, report)
	across := func(lines []string) []string {
		var out []string
		for _, line := range lines {
			if from, to, _ := strings.Cut(line, " -"); strings.Contains(from, "app.yaml") && strings.Contains(to, "net.yaml") {
				out = append(out, line)
			}
		}
		return out
	}
	same(t, "edges from one template to the other", across(edgesOf(index)), []string{
		// The same name, written out on both sides.
		"config:app.yaml/Thing/Properties.Zone -references-> config:net.yaml/Outputs.Zone",
		// A name that is put together when the stack is made: the same but for those parts, or
		// one that fits. That the two are one is worked out.
		"config:app.yaml/Thing/Properties.Vpc -references-> config:net.yaml/Outputs.VpcId [inference 0.6]",
		"config:app.yaml/Thing/Properties.SameVpc -references-> config:net.yaml/Outputs.VpcId [inference 0.6]",
		"config:app.yaml/Db/Properties.VPCSecurityGroups -references-> config:net.yaml/Outputs.DbGroupId [inference 0.6]",
		// The name of an export is a name, whatever it holds: it is matched like any other.
		"config:app.yaml/Thing/Properties.ApiToken -references-> config:net.yaml/Outputs.Token",
		// The template that imports cannot be deployed before the one that exports.
		"stack:app.yaml -depends_on-> stack:net.yaml",
	})
	same(t, "what the rule of the vocabulary means through an export", holding(edgesOf(index), "aws:attached_to"), []string{
		// No surer than the least sure step on the way.
		"resource:net.yaml/DbGroup -aws:attached_to-> resource:app.yaml/Db [inference 0.6]",
	})
	same(t, "what is not known", holding(claimsOf(index), "[unknown]"), []string{
		"config:app.yaml/Thing/Properties.Elsewhere + resource:app.yaml/Thing [unknown]: An export named made-elsewhere is imported here, and no template that was read exports under that name. It may be exported by a stack whose template is not in a source. @",
		"config:app.yaml/Thing/Properties.Worked + resource:app.yaml/Thing [unknown]: What is imported here is not worked out: the name of the export is put together when the stack is made. @",
		"config:app.yaml/Thing/Properties.Bucket + resource:app.yaml/Thing [unknown]: An export named *-bucket is imported here, and 2 outputs that were read may be exported under that name; which one is meant is not recorded. @",
	})
	// What the output holds under a name that suggests a secret is withheld all the same.
	same(t, "the output with a name like a secret", holding(claimsOf(index), "Outputs.Token"), []string{
		"config:net.yaml/Outputs.Token/Export.Name: The text is not shown: it reads as if it gave a secret. @net.yaml:34-34", // ADR 0099, decision 6
		"config:net.yaml/Outputs.Token: Outputs.Token is set to a value that is withheld because its name suggests a secret. @net.yaml:32-32",
	})
}

func TestTheNameOfAnExportAsAPattern(t *testing.T) {
	for written, want := range map[string]string{
		"x: plain-name":                            "plain-name",
		"x: !Sub \"${Env}-vpc\"":                   "*-vpc",
		"x: !Sub \"${A}${B}-vpc-${!Literal}\"":     "*-vpc-${!Literal}",
		"x: !Sub [\"${Env}-vpc\", {Env: prod}]":    "*-vpc",
		"x: !Join [\"-\", [!Ref Env, vpc, id]]":    "*-vpc-id",
		"x: !Join [\":\", [a, !Sub \"${B}\", c]]":  "a:*:c",
		"x: {\"Fn::Sub\": \"net-${AWS::Region}\"}": "net-*",
		"x: !Ref Name":                             "",
		"x: !Sub \"${Name}\"":                      "",
		"x: !Join [!Ref D, [a, b]]":                "",
		"x: [a, b]":                                "",
		"x: has*star":                              "",
	} {
		root, _ := ParseYAML(written)
		node, _ := root.Get("x")
		got, known := exportName(node)
		if got != want || known != (want != "") {
			t.Errorf("%s: %q, %v; want %q", written, got, known, want)
		}
	}
	for _, check := range []struct {
		imported, exported string
		exact, matches     bool
	}{
		{"a-b", "a-b", true, true},
		{"a-b", "a-c", true, false},
		{"*-vpc-id", "*-vpc-id", false, true},
		{"prod-vpc-id", "*-vpc-id", false, true},
		{"*-vpc-id", "prod-vpc-id", false, true},
		{"prod-vpc", "*-vpc-id", false, false},
		{"*-vpc", "net-*", false, false},
		{"ab", "*b", false, false},
		{"a-*-c", "a-b-c", false, true},
		{"a-*-c", "a-c", false, false},
	} {
		if exact, matches := sameExport(check.imported, check.exported); exact != check.exact || matches != check.matches {
			t.Errorf("%s against %s: exact %v, matches %v", check.imported, check.exported, exact, matches)
		}
	}
}

// What the linker keeps of a document is input like any other when it comes back: anything of
// another shape is not used.
func TestWhatIsKeptOfATemplateComesBackAsItWas(t *testing.T) {
	for path, text := range mergeFiles(stacks, exchange) {
		r, ok := readTemplate(testVocabulary(), linkerID, core.SourceItem{Locator: core.Locator{SourceID: "src:repo", Path: path}}, text)
		if !ok {
			t.Fatal(path)
		}
		back, valid := factsFrom(r.facts.json())
		if !valid {
			t.Errorf("%s: what was kept is not read back", path)
		}
		if got, want := serializedFacts(back), serializedFacts(r.facts); got != want {
			t.Errorf("%s: kept\n%s\nread back\n%s", path, want, got)
		}
	}
	for _, other := range []any{nil, "text", []any{}, map[string]any{}} {
		if _, valid := factsFrom(other); valid {
			t.Errorf("%v was taken for what the linker keeps", other)
		}
	}
}

// An update writes what a full rebuild writes: after a change in the template of a stack, in
// what a template exports, and in a template that becomes none.
func TestAnUpdateEqualsAFullRebuild(t *testing.T) {
	files := mergeFiles(stacks, exchange)
	memory := pipeline.NewMemory()
	run(t, files, memory)
	changed := mergeFiles(files, map[string]string{
		"stacks/network.yaml": strings.Replace(stacks["stacks/network.yaml"], "DbGroupId:\n    Value", "GroupId:\n    Value", 1),
		"net.yaml":            strings.Replace(exchange["net.yaml"], "Name: shared-zone", "Name: other-zone", 1),
		"stacks/app.yaml":     "nothing: here\n",
	})
	updated, report := run(t, changed, memory)
	if !report.Remembered || report.Documents.Reused == 0 {
		t.Fatalf("the second run was no update: %+v", report.Documents)
	}
	rebuilt, _ := run(t, changed, nil)
	if got, want := serialized(t, updated), serialized(t, rebuilt); got != want {
		t.Error("an update differs from a full rebuild")
	}
	if got := holding(edgesOf(updated), "Outputs.Zone"); len(got) != 0 {
		t.Errorf("an import is still joined to an export that is gone: %v", got)
	}
	if got := holding(edgesOf(updated), "aws:attached_to"); len(got) != 1 {
		t.Errorf("edges of the vocabulary after the change: %v", got)
	}
}

func serializedFacts(kept facts) string { return jsonx.Stringify(kept.json(), 0) }

func mergeFiles(sets ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, set := range sets {
		for path, text := range set {
			out[path] = text
		}
	}
	return out
}

// A value a stack is given may be one its template never shows, and which it is, the template
// says: another document. So such a value is stated by the pass over the project, when the
// template declares the parameter and does not say NoEcho, and never by the reading of the
// template that gives it.
func TestAValueGivenToAStackIsStatedOnlyWhenItsTemplateAllows(t *testing.T) {
	files := map[string]string{
		"root.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
Resources:
  Db:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: db.yaml
      Parameters:
        Env: !Ref Env
        Size: large
        # was 4411 before the audit
        AdminPin: 7731-pin
        Label: !Sub "${Env}-orders"
        AdminPassword: plain-text-word
        Unknown: some-value-here
  Away:
    Type: AWS::CloudFormation::Stack
    Properties:
      TemplateURL: https://example.com/away.yaml
      Parameters:
        Pin: 9942-away
`,
		"db.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Env:
    Type: String
  Size:
    Type: String
  AdminPin:
    Type: String
    NoEcho: true
  Label:
    Type: String
  AdminPassword:
    Type: String
Resources:
  Topic:
    Type: AWS::SNS::Topic
`,
	}
	index, _ := run(t, files, nil)
	const at = "config:root.yaml/Db/Properties.Parameters."
	same(t, "what is said of what the stacks are given", holding(claimsOf(index), "Properties.Parameters."), []string{
		// A pointer elsewhere is stated where it is read.
		at + "Env: Parameters.Env of Db is !Ref Env. @root.yaml:11-11",
		// Anything else is stated by the pass over the project, when the template allows it.
		at + "Size: Parameters.Size of Db is set to " + givenElsewhere + " @root.yaml:12-12",
		at + "Size: Parameters.Size of Db is large. @root.yaml:12-12",
		at + "Label: Parameters.Label of Db is set to " + givenElsewhere + " @root.yaml:15-15",
		at + "Label: Parameters.Label of Db is !Sub \"${Env}-orders\". @root.yaml:15-15",
		// Not when the template says the parameter is never shown, and then the comment next
		// to it is not repeated either.
		at + "AdminPin: Parameters.AdminPin of Db is set to " + givenElsewhere + " @root.yaml:14-14",
		at + "AdminPin: Parameters.AdminPin of Db is set to " + givenNoEcho + " @root.yaml:14-14",
		at + "AdminPin [inference]: A comment on Parameters.AdminPin of Db" + commentNotRepeated + " @root.yaml:13-13",
		// Not under a name that suggests a secret, whatever the template says.
		at + "AdminPassword: Parameters.AdminPassword of Db is set to " + givenElsewhere + " @root.yaml:16-16",
		at + "AdminPassword: Parameters.AdminPassword of Db is set to " + withheldForName + " @root.yaml:16-16",
		// Not when the template declares no such parameter.
		at + "Unknown: Parameters.Unknown of Db is set to " + givenElsewhere + " @root.yaml:17-17",
		at + "Unknown: Parameters.Unknown of Db is set to " + givenUndeclared + " @root.yaml:17-17",
		// And not when the template is not a file of the source.
		"config:root.yaml/Away/Properties.Parameters.Pin: Parameters.Pin of Away is set to " + givenElsewhere + " @root.yaml:23-23",
	})
	text := serialized(t, index)
	for _, never := range []string{"7731", "4411", "plain-text-word", "some-value-here", "9942"} {
		if strings.Contains(text, never) {
			t.Errorf("the index holds %q", never)
		}
	}

	// With a document that may be a template and cannot be read, nothing a stack is given is
	// repeated: that document may be the one that says NoEcho.
	files["broken.json"] = strings.Repeat("[", 5000)
	index, _ = run(t, files, nil)
	same(t, "with a document that could not be read", holding(holding(claimsOf(index), "Properties.Parameters.Size"), "could not be read"), []string{
		at + "Size: Parameters.Size of Db is set to " + givenUntold + " @root.yaml:12-12",
	})
	if strings.Contains(serialized(t, index), "is large") {
		t.Error("a value is repeated although a document could not be read")
	}
}
