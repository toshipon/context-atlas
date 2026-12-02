package cloudformation

import (
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/memsource"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

func testVocabulary() Vocabulary {
	return Vocabulary{
		EntityTypes: map[string]string{
			"AWS::RDS::DBInstance":    "aws:db_instance",
			"AWS::ECS::Service":       "aws:ecs_service",
			"AWS::EC2::SecurityGroup": "aws:security_group",
		},
		EdgeRules: []EdgeRule{
			{OwnerType: "AWS::RDS::DBInstance", Property: "VPCSecurityGroups", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:attached_to"},
			{OwnerType: "AWS::ECS::Service", Property: "NetworkConfiguration.AwsvpcConfiguration.SecurityGroups", TargetType: "AWS::EC2::SecurityGroup", Relationship: "aws:attached_to"},
		},
	}
}

// run indexes files with the extractor and the linker, as the command line wires them, with
// what an earlier run remembered when there is one. parameters names the sources whose
// parameter files are read.
func run(t *testing.T, files map[string]string, memory *pipeline.Memory, parameters ...string) (*core.Index, *pipeline.Report) {
	t.Helper()
	adapter := &memsource.Adapter{SourceID: "src:repo", Files: files}
	definition := &core.DomainDefinition{
		ID: "aws", Version: "1", Description: "The vocabulary of the tests",
		EntityTypes: []core.EntityTypeDefinition{
			{Name: "aws:db_instance", Extends: "resource", Description: "A database"},
			{Name: "aws:ecs_service", Extends: "resource", Description: "A service"},
			{Name: "aws:security_group", Extends: "resource", Description: "A group"},
		},
		RelationshipTypes: []core.RelationshipTypeDefinition{{Name: "aws:attached_to", Description: "Attached"}},
	}
	options := Options{ParameterSources: map[string]bool{}}
	for _, source := range parameters {
		options.ParameterSources[source] = true
	}
	index, report, failure, err := pipeline.Run(pipeline.Input{
		Sources: []pipeline.IndexSource{{Record: adapter.Record(), Adapter: adapter}},
		Domains: []core.DomainAdapter{{Definition: definition, Extractors: []core.Extractor{NewExtractor(testVocabulary())}}},
		Linkers: []pipeline.Linker{NewLinker(testVocabulary(), options)},
		Now:     "2026-11-27T00:00:00Z",
		Memory:  memory,
	})
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	return index, report
}

func entitiesOf(index *core.Index) []string {
	var out []string
	for _, entity := range index.Entities {
		out = append(out, entity.Type+" "+entity.ID)
	}
	sort.Strings(out)
	return out
}

// edgesOf writes the edges of an index, without those that say what something is part of
// unless they are asked for. An edge that is not a confirmed fact says what it is.
func edgesOf(index *core.Index, kinds ...string) []string {
	var out []string
	for _, edge := range index.Relationships {
		wanted := len(kinds) == 0 && edge.Type != "part_of"
		for _, kind := range kinds {
			wanted = wanted || edge.Type == kind
		}
		if !wanted {
			continue
		}
		text := edge.From + " -" + edge.Type + "-> " + edge.To
		if edge.Status != core.ConfirmedFact {
			text += " [" + edge.Status + " " + strconv.FormatFloat(edge.Confidence, 'f', -1, 64) + "]"
		}
		out = append(out, text)
	}
	sort.Strings(out)
	return out
}

// claimsOf writes the claims of an index: what each is about, how it stands when it is not a
// confirmed fact, what it says, and the lines it cites.
func claimsOf(index *core.Index) []string {
	lines := map[string]string{}
	for _, evidence := range index.Evidence {
		if evidence.Locator.Lines != nil {
			lines[evidence.ID] = evidence.Locator.Path + ":" + strconv.Itoa(evidence.Locator.Lines.Start) + "-" + strconv.Itoa(evidence.Locator.Lines.End)
		}
	}
	var out []string
	for _, claim := range index.Claims {
		text := strings.Join(claim.SubjectIDs, " + ")
		if claim.Status != core.ConfirmedFact {
			text += " [" + claim.Status + "]"
		}
		var cited []string
		for _, id := range claim.EvidenceIDs {
			cited = append(cited, lines[id])
		}
		out = append(out, text+": "+claim.Statement+" @"+strings.Join(cited, ","))
	}
	sort.Strings(out)
	return out
}

func same(t *testing.T, name string, got, want []string) {
	t.Helper()
	got, want = append([]string{}, got...), append([]string{}, want...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") == strings.Join(want, "\n") {
		return
	}
	in := func(list []string) map[string]bool {
		out := map[string]bool{}
		for _, entry := range list {
			out[entry] = true
		}
		return out
	}
	var missing, unexpected []string
	for _, entry := range want {
		if !in(got)[entry] {
			missing = append(missing, entry)
		}
	}
	for _, entry := range got {
		if !in(want)[entry] {
			unexpected = append(unexpected, entry)
		}
	}
	t.Errorf("%s:\n missing:\n  %s\n unexpected:\n  %s", name, strings.Join(missing, "\n  "), strings.Join(unexpected, "\n  "))
}

func holding(lines []string, words string) []string {
	var out []string
	for _, line := range lines {
		if strings.Contains(line, words) {
			out = append(out, line)
		}
	}
	return out
}

func serialized(t *testing.T, index *core.Index) string {
	t.Helper()
	text, err := core.SerializeIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func clean(t *testing.T, report *pipeline.Report) {
	t.Helper()
	for _, diagnostic := range report.Diagnostics {
		id := ""
		if diagnostic.RecordID != nil {
			id = *diagnostic.RecordID
		}
		t.Errorf("the run reported %s %s", diagnostic.Code, id)
	}
}

const database = `AWSTemplateFormatVersion: "2010-09-09"
# The database of the shop. See WI-4203.
Description: Orders database
Parameters:
  Env:
    Type: String
    Default: dev
    AllowedValues: [dev, prod]
  DbPassword:
    Type: String
    NoEcho: true
    Default: hunter2hunter2
Mappings:
  Sizes:
    dev:
      Class: db.t4g.micro
    prod:
      Class: db.r6g.large
Conditions:
  IsProd: !Equals [!Ref Env, prod]
Resources:
  DbSecurityGroup:
    Type: AWS::EC2::SecurityGroup
    Properties:
      GroupDescription: Access to the database
  # Kept when the stack is deleted (#77).
  Db:
    Type: AWS::RDS::DBInstance
    DeletionPolicy: Retain
    UpdateReplacePolicy: Snapshot
    DependsOn: DbSecurityGroup
    Properties:
      Engine: postgres # the only engine the shop runs
      DBInstanceClass: !FindInMap [Sizes, !Ref Env, Class]
      MultiAZ: !If [IsProd, true, false]
      MasterUserPassword: !Ref DbPassword
      VPCSecurityGroups:
        - !GetAtt DbSecurityGroup.GroupId
      Tags:
        - Key: Name
          Value: !Sub "${Env}-orders-${AWS::Region}"
  Replica:
    Type: AWS::RDS::DBInstance
    Condition: IsProd
    Properties:
      SourceDBInstanceIdentifier: !Ref Db
Outputs:
  DbEndpoint:
    Description: Where the database listens
    Value: !GetAtt Db.Endpoint.Address
    Export:
      Name: !Sub "${Env}-db-endpoint"
`

func TestATemplateBecomesItsDeclarations(t *testing.T) {
	index, report := run(t, map[string]string{"infra/db.yaml": database}, nil)
	clean(t, report)
	const at = "infra/db.yaml/"
	same(t, "entities", entitiesOf(index), []string{
		"aws:db_instance resource:" + at + "Db",
		"aws:db_instance resource:" + at + "Replica",
		"aws:security_group resource:" + at + "DbSecurityGroup",
		"component stack:infra/db.yaml",
		"configuration config:" + at + "Conditions.IsProd",
		"configuration config:" + at + "Db/DeletionPolicy",
		"configuration config:" + at + "Db/DependsOn",
		"configuration config:" + at + "Db/Properties.DBInstanceClass",
		"configuration config:" + at + "Db/Properties.Engine",
		"configuration config:" + at + "Db/Properties.MasterUserPassword",
		"configuration config:" + at + "Db/Properties.MultiAZ",
		"configuration config:" + at + "Db/Properties.Tags.1.Key",
		"configuration config:" + at + "Db/Properties.Tags.1.Value",
		"configuration config:" + at + "Db/Properties.VPCSecurityGroups",
		"configuration config:" + at + "Db/UpdateReplacePolicy",
		"configuration config:" + at + "DbSecurityGroup/Properties.GroupDescription",
		"configuration config:" + at + "Mappings.Sizes",
		"configuration config:" + at + "Mappings.Sizes/dev.Class",
		"configuration config:" + at + "Mappings.Sizes/prod.Class",
		"configuration config:" + at + "Outputs.DbEndpoint",
		"configuration config:" + at + "Outputs.DbEndpoint/Export.Name",
		"configuration config:" + at + "Parameters.DbPassword",
		"configuration config:" + at + "Parameters.Env",
		"configuration config:" + at + "Replica/Condition",
		"configuration config:" + at + "Replica/Properties.SourceDBInstanceIdentifier",
	})
	same(t, "what names what", edgesOf(index), []string{
		"config:" + at + "Conditions.IsProd -references-> config:" + at + "Parameters.Env",
		"config:" + at + "Db/Properties.DBInstanceClass -references-> config:" + at + "Mappings.Sizes",
		"config:" + at + "Db/Properties.DBInstanceClass -references-> config:" + at + "Parameters.Env",
		"config:" + at + "Db/Properties.MasterUserPassword -references-> config:" + at + "Parameters.DbPassword",
		"config:" + at + "Db/Properties.MultiAZ -references-> config:" + at + "Conditions.IsProd",
		"config:" + at + "Db/Properties.Tags.1.Value -references-> config:" + at + "Parameters.Env",
		"config:" + at + "Outputs.DbEndpoint -depends_on-> resource:" + at + "Db",
		"config:" + at + "Outputs.DbEndpoint/Export.Name -references-> config:" + at + "Parameters.Env",
		"config:" + at + "Replica/Condition -references-> config:" + at + "Conditions.IsProd",
		"resource:" + at + "Db -depends_on-> resource:" + at + "DbSecurityGroup",
		"resource:" + at + "DbSecurityGroup -aws:attached_to-> resource:" + at + "Db",
		"resource:" + at + "Replica -depends_on-> resource:" + at + "Db",
	})
	same(t, "what is part of what", holding(edgesOf(index, "part_of"), "-> stack:"), []string{
		"config:" + at + "Conditions.IsProd -part_of-> stack:infra/db.yaml",
		"config:" + at + "Mappings.Sizes -part_of-> stack:infra/db.yaml",
		"config:" + at + "Outputs.DbEndpoint -part_of-> stack:infra/db.yaml",
		"config:" + at + "Parameters.DbPassword -part_of-> stack:infra/db.yaml",
		"config:" + at + "Parameters.Env -part_of-> stack:infra/db.yaml",
		"resource:" + at + "Db -part_of-> stack:infra/db.yaml",
		"resource:" + at + "DbSecurityGroup -part_of-> stack:infra/db.yaml",
		"resource:" + at + "Replica -part_of-> stack:infra/db.yaml",
	})
	same(t, "the parts of the database", holding(edgesOf(index, "part_of"), "-> resource:"+at+"Db"), []string{
		"config:" + at + "Db/DeletionPolicy -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/DependsOn -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.DBInstanceClass -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.Engine -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.MasterUserPassword -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.MultiAZ -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.Tags.1.Key -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.Tags.1.Value -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/Properties.VPCSecurityGroups -part_of-> resource:" + at + "Db",
		"config:" + at + "Db/UpdateReplacePolicy -part_of-> resource:" + at + "Db",
		"config:" + at + "DbSecurityGroup/Properties.GroupDescription -part_of-> resource:" + at + "DbSecurityGroup",
	})
	same(t, "claims", claimsOf(index), []string{
		"config:" + at + "Conditions.IsProd: Conditions.IsProd is !Equals [!Ref Env, prod]. @infra/db.yaml:20-20",
		"config:" + at + "Db/DeletionPolicy: DeletionPolicy of Db is Retain. @infra/db.yaml:29-29",
		"config:" + at + "Db/DependsOn: DependsOn of Db is DbSecurityGroup. @infra/db.yaml:31-31",
		"config:" + at + "Db/Properties.DBInstanceClass: DBInstanceClass of Db is !FindInMap [Sizes, !Ref Env, Class]. @infra/db.yaml:34-34",
		"config:" + at + "Db/Properties.Engine [inference]: A comment on Engine of Db says: the only engine the shop runs @infra/db.yaml:33-33",
		"config:" + at + "Db/Properties.Engine: Engine of Db is postgres. @infra/db.yaml:33-33",
		"config:" + at + "Db/Properties.MasterUserPassword: MasterUserPassword of Db is !Ref DbPassword. @infra/db.yaml:36-36",
		"config:" + at + "Db/Properties.MultiAZ + config:" + at + "Conditions.IsProd: MultiAZ of Db depends on the condition IsProd. @infra/db.yaml:35-35",
		"config:" + at + "Db/Properties.MultiAZ: MultiAZ of Db is !If [IsProd, true, false]. @infra/db.yaml:35-35",
		"config:" + at + "Db/Properties.Tags.1.Key: Tags.1.Key of Db is Name. @infra/db.yaml:40-40",
		"config:" + at + "Db/Properties.Tags.1.Value: Tags.1.Value of Db is !Sub \"${Env}-orders-${AWS::Region}\". @infra/db.yaml:41-41",
		"config:" + at + "Db/Properties.VPCSecurityGroups: VPCSecurityGroups of Db is [!GetAtt DbSecurityGroup.GroupId]. @infra/db.yaml:37-38",
		"config:" + at + "Db/UpdateReplacePolicy: UpdateReplacePolicy of Db is Snapshot. @infra/db.yaml:30-30",
		"config:" + at + "DbSecurityGroup/Properties.GroupDescription: GroupDescription of DbSecurityGroup is Access to the database. @infra/db.yaml:25-25",
		"config:" + at + "Mappings.Sizes/dev.Class: Mappings.Sizes.dev.Class is db.t4g.micro. @infra/db.yaml:16-16",
		"config:" + at + "Mappings.Sizes/prod.Class: Mappings.Sizes.prod.Class is db.r6g.large. @infra/db.yaml:18-18",
		"config:" + at + "Outputs.DbEndpoint/Export.Name: Export.Name of Outputs.DbEndpoint is !Sub \"${Env}-db-endpoint\". @infra/db.yaml:52-52",
		"config:" + at + "Outputs.DbEndpoint: Outputs.DbEndpoint is !GetAtt Db.Endpoint.Address. @infra/db.yaml:50-50",
		"config:" + at + "Parameters.DbPassword: Parameters.DbPassword has a default, withheld because the parameter is declared NoEcho. @infra/db.yaml:9-12",
		"config:" + at + "Parameters.DbPassword: The text is not shown: it reads as if it gave a secret. @infra/db.yaml:9-12", // ADR 0099, decision 6
		"config:" + at + "Parameters.Env: Parameters.Env defaults to dev. @infra/db.yaml:5-8",
		"config:" + at + "Parameters.Env: Parameters.Env is declared with Type String, AllowedValues [dev, prod]. @infra/db.yaml:5-8",
		"config:" + at + "Replica/Condition: Condition of Replica is IsProd. @infra/db.yaml:44-44",
		"config:" + at + "Replica/Properties.SourceDBInstanceIdentifier: SourceDBInstanceIdentifier of Replica is !Ref Db. @infra/db.yaml:46-46",
		"resource:" + at + "Db [inference]: A comment on Db says: Kept when the stack is deleted (#77). @infra/db.yaml:26-26",
		"resource:" + at + "Replica + config:" + at + "Conditions.IsProd: Replica exists only if the condition IsProd holds. @infra/db.yaml:44-44",
		"stack:infra/db.yaml [inference]: A comment on Description of infra/db.yaml says: The database of the shop. See WI-4203. @infra/db.yaml:2-2",
	})
	for _, entity := range index.Entities {
		switch entity.ID {
		case "stack:infra/db.yaml":
			if entity.Name != "infra/db.yaml" || entity.Description != "Orders database" {
				t.Errorf("the template is %q: %q", entity.Name, entity.Description)
			}
		case "resource:" + at + "Db":
			if entity.Name != "Db" || entity.Description != "AWS::RDS::DBInstance resource declared in infra/db.yaml." {
				t.Errorf("the database is %q: %q", entity.Name, entity.Description)
			}
		case "config:" + at + "Db/Properties.Engine":
			if entity.Name != "Engine" || entity.ConfigPath != "Engine" || entity.Description != "Engine of Db." {
				t.Errorf("the engine is %q at %q: %q", entity.Name, entity.ConfigPath, entity.Description)
			}
		case "config:" + at + "Outputs.DbEndpoint":
			if entity.Description != "Where the database listens" {
				t.Errorf("the output is described as %q", entity.Description)
			}
		}
	}
	if text := serialized(t, index); strings.Contains(text, "hunter2") {
		t.Error("the default of a NoEcho parameter is in the index")
	}
}

// The same template in JSON gives the same entities and edges: only the comments are gone,
// because JSON has none.
func TestATemplateInJSONIsReadTheSame(t *testing.T) {
	written := `{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Parameters": {"Env": {"Type": "String", "Default": "dev"}},
  "Conditions": {"IsProd": {"Fn::Equals": [{"Ref": "Env"}, "prod"]}},
  "Resources": {
    "Group": {"Type": "AWS::EC2::SecurityGroup", "Properties": {"GroupDescription": "Access"}},
    "Db": {
      "Type": "AWS::RDS::DBInstance",
      "DeletionPolicy": "Retain",
      "DependsOn": ["Group"],
      "Properties": {
        "MultiAZ": {"Fn::If": ["IsProd", true, false]},
        "VPCSecurityGroups": [{"Fn::GetAtt": ["Group", "GroupId"]}],
        "DBName": {"Fn::Sub": ["${Env}-${Suffix}", {"Suffix": {"Ref": "AWS::StackName"}}]},
        "DBSubnetGroupName": {"Fn::ImportValue": {"Fn::Sub": "${Env}-subnets"}}
      }
    }
  },
  "Outputs": {"Endpoint": {"Value": {"Fn::GetAtt": ["Db", "Endpoint.Address"]}, "Export": {"Name": {"Fn::Join": ["-", [{"Ref": "Env"}, "db"]]}}}}
}
`
	index, _ := run(t, map[string]string{"db.template": written, "db.json": written}, nil)
	for _, file := range []string{"db.template", "db.json"} {
		at := file + "/"
		same(t, "edges of "+file, holding(edgesOf(index), ":"+at), []string{
			"config:" + at + "Conditions.IsProd -references-> config:" + at + "Parameters.Env",
			"config:" + at + "Db/Properties.DBName -references-> config:" + at + "Parameters.Env",
			"config:" + at + "Db/Properties.DBSubnetGroupName -references-> config:" + at + "Parameters.Env",
			"config:" + at + "Db/Properties.MultiAZ -references-> config:" + at + "Conditions.IsProd",
			"config:" + at + "Outputs.Endpoint -depends_on-> resource:" + at + "Db",
			"config:" + at + "Outputs.Endpoint/Export.Name -references-> config:" + at + "Parameters.Env",
			"resource:" + at + "Db -depends_on-> resource:" + at + "Group",
			"resource:" + at + "Group -aws:attached_to-> resource:" + at + "Db",
		})
		same(t, "values of "+file, holding(holding(claimsOf(index), ":"+at), " of Db is "), []string{
			"config:" + at + "Db/DeletionPolicy: DeletionPolicy of Db is Retain. @" + file + ":9-9",
			"config:" + at + "Db/DependsOn: DependsOn of Db is [Group]. @" + file + ":10-10",
			"config:" + at + "Db/Properties.DBName: DBName of Db is !Sub [\"${Env}-${Suffix}\", {Suffix: !Ref AWS::StackName}]. @" + file + ":14-14",
			"config:" + at + "Db/Properties.DBSubnetGroupName: DBSubnetGroupName of Db is !ImportValue !Sub \"${Env}-subnets\". @" + file + ":15-15",
			"config:" + at + "Db/Properties.MultiAZ: MultiAZ of Db is !If [IsProd, true, false]. @" + file + ":12-12",
			"config:" + at + "Db/Properties.VPCSecurityGroups: VPCSecurityGroups of Db is [!GetAtt Group.GroupId]. @" + file + ":13-13",
		})
	}
}

func TestWhatIsNoTemplateGivesNothing(t *testing.T) {
	index, report := run(t, map[string]string{
		"package.json":       `{"name": "shop", "Resources": ["a"]}`,
		"deploy/app.yaml":    "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: shop\n",
		"ci.yml":             "resources:\n  repositories:\n    - repository: x\n",
		"data/resources.yml": "Resources:\n  Shop:\n    Name: no type here\n",
		"list.json":          `[1, 2, 3]`,
		"empty.yaml":         "",
		"text.yaml":          "just a sentence",
		"notes/template.txt": "AWSTemplateFormatVersion: 2010-09-09\nResources:\n  A:\n    Type: AWS::S3::Bucket\n",
	}, nil)
	clean(t, report)
	if len(index.Entities)+len(index.Claims)+len(index.Relationships)+len(index.Evidence) != 0 {
		t.Errorf("records were made of what is no template: %v", entitiesOf(index))
	}
}

func TestATemplateIsToldByWhatItHolds(t *testing.T) {
	for name, text := range map[string]string{
		"a format version":     "AWSTemplateFormatVersion: 2010-09-09\nResources: {}\n",
		"a transform":          "Transform: AWS::Serverless-2016-10-31\nResources:\n  F:\n    Type: AWS::Serverless::Function\n",
		"a resource of a type": "Resources:\n  B:\n    Type: AWS::S3::Bucket\n",
		"a custom resource":    "Resources:\n  B:\n    Type: Custom::Thing\n",
	} {
		index, _ := run(t, map[string]string{"t.yml": text}, nil)
		if got := holding(entitiesOf(index), "stack:"); len(got) != 1 {
			t.Errorf("%s: %v", name, entitiesOf(index))
		}
	}
}

func TestWhatATemplateDoesNotDeclare(t *testing.T) {
	// Without a transform, a name nothing declares is an edge to nothing, dropped and reported.
	index, report := run(t, map[string]string{"t.yaml": "Resources:\n  A:\n    Type: AWS::S3::Bucket\n    DependsOn: Gone\n    Properties:\n      BucketName: !Ref Missing\n"}, nil)
	if got := report.DiagnosticCounts.Of("dangling_reference"); got != 2 {
		t.Errorf("%d references to nothing were reported, want 2", got)
	}
	same(t, "edges", edgesOf(index), nil)

	// With a transform the name may be of something the transform makes: that is not known,
	// and it is said.
	index, report = run(t, map[string]string{"t.yaml": "Transform: AWS::Serverless-2016-10-31\nResources:\n  Fn:\n    Type: AWS::Serverless::Function\n  Alarm:\n    Type: AWS::CloudWatch::Alarm\n    Properties:\n      Role: !GetAtt FnRole.Arn\n"}, nil)
	clean(t, report)
	same(t, "what is said of a name a transform may make", holding(claimsOf(index), "[unknown]"), []string{
		"resource:t.yaml/Alarm [unknown]: Role of Alarm names FnRole, which t.yaml does not declare. The template has a transform, which may make it; what it is is not recorded. @",
	})
}

func TestSAM(t *testing.T) {
	index, report := run(t, map[string]string{"app/template.yaml": `AWSTemplateFormatVersion: '2010-09-09'
Transform: AWS::Serverless-2016-10-31
Globals:
  Function:
    Runtime: python3.12
    # Raised after the timeouts of March (#311).
    Timeout: 30
Resources:
  Orders:
    Type: AWS::Serverless::Function
    Properties:
      Handler: orders.handler
      CodeUri: src/orders/
      Policies:
        - DynamoDBCrudPolicy:
            TableName: !Ref Table
      Events:
        Queue:
          Type: SQS
          Properties:
            Queue: !GetAtt Inbox.Arn
  Table:
    Type: AWS::Serverless::SimpleTable
  Inbox:
    Type: AWS::SQS::Queue
`}, nil)
	clean(t, report)
	const at = "app/template.yaml/"
	same(t, "entities", entitiesOf(index), []string{
		"component stack:app/template.yaml",
		"configuration config:" + at + "Globals.Function.Runtime",
		"configuration config:" + at + "Globals.Function.Timeout",
		"configuration config:" + at + "Orders/Properties.CodeUri",
		"configuration config:" + at + "Orders/Properties.Events.Queue.Properties.Queue",
		"configuration config:" + at + "Orders/Properties.Events.Queue.Type",
		"configuration config:" + at + "Orders/Properties.Handler",
		"configuration config:" + at + "Orders/Properties.Policies.1.DynamoDBCrudPolicy.TableName",
		"resource resource:" + at + "Inbox",
		"resource resource:" + at + "Orders",
		"resource resource:" + at + "Table",
	})
	same(t, "edges", edgesOf(index), []string{
		"resource:" + at + "Orders -depends_on-> resource:" + at + "Inbox",
		"resource:" + at + "Orders -depends_on-> resource:" + at + "Table",
	})
	same(t, "what is said of the template and of what holds for every function", holding(claimsOf(index), "Globals"), []string{
		"config:" + at + "Globals.Function.Runtime: Globals.Function.Runtime is python3.12. @app/template.yaml:5-5",
		"config:" + at + "Globals.Function.Timeout [inference]: A comment on Globals.Function.Timeout says: Raised after the timeouts of March (#311). @app/template.yaml:6-6",
		"config:" + at + "Globals.Function.Timeout: Globals.Function.Timeout is 30. @app/template.yaml:7-7",
	})
	same(t, "the transform", holding(claimsOf(index), "transformed by"), []string{
		"stack:app/template.yaml: app/template.yaml is transformed by AWS::Serverless-2016-10-31: what is deployed holds more than the template declares. @app/template.yaml:2-2",
	})
}

func TestValuesThatAreNotRepeated(t *testing.T) {
	index, report := run(t, map[string]string{"t.yaml": `Resources:
  Fn:
    Type: AWS::Lambda::Function
    Properties:
      Code:
        ZipFile: |
          import os
          print("one")
      Environment:
        Variables:
          API_TOKEN: abcdefghijklmnop
          STAGE: dev
          # was: token = abcdefghijklmnop
          MODE: fast
          DB_URL: !Sub "postgres://${User}:{{resolve:secretsmanager:db:SecretString:password}}@host"
      Description: >-
        One line
        folded
  Secret:
    Type: AWS::SecretsManager::Secret
    Properties:
      # The secret is rotated by hand.
      SecretString: plain-text-value
      Name: !Ref AWS::StackName
    Metadata:
      Note: anything at all
`}, nil)
	_ = report
	const at = "t.yaml/"
	same(t, "claims", holding(claimsOf(index), " of "), []string{
		"config:" + at + "Fn/Properties.Code.ZipFile: Code.ZipFile of Fn is set to a value that spans lines 6-8. It is not copied here; read the source. @t.yaml:6-8",
		"config:" + at + "Fn/Properties.Description: Description of Fn is set to a value that spans lines 16-18. It is not copied here; read the source. @t.yaml:16-18",
		"config:" + at + "Fn/Properties.Environment.Variables.API_TOKEN: Environment.Variables.API_TOKEN of Fn is set to a value that is withheld because its name suggests a secret. @t.yaml:11-11",
		"config:" + at + "Fn/Properties.Environment.Variables.DB_URL: Environment.Variables.DB_URL of Fn is set to a value that is withheld because it mentions a secret-like name. @t.yaml:15-15",
		"config:" + at + "Fn/Properties.Environment.Variables.MODE [inference]: A comment on Environment.Variables.MODE of Fn is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source. @t.yaml:13-13",
		"config:" + at + "Fn/Properties.Environment.Variables.MODE: Environment.Variables.MODE of Fn is fast. @t.yaml:14-14",
		"config:" + at + "Fn/Properties.Environment.Variables.STAGE: Environment.Variables.STAGE of Fn is dev. @t.yaml:12-12",
		"config:" + at + "Secret/Metadata: Metadata of Secret is set to a value that spans lines 25-26. It is not copied here; read the source. @t.yaml:25-26",
		"config:" + at + "Secret/Properties.Name: Name of Secret is !Ref AWS::StackName. @t.yaml:24-24",
		"config:" + at + "Secret/Properties.SecretString [inference]: A comment on SecretString of Secret is not repeated here: it stands on a value that is withheld, or reads as if it gave one. Read the source. @t.yaml:22-22",
		"config:" + at + "Secret/Properties.SecretString: SecretString of Secret is set to a value that is withheld because its name suggests a secret. @t.yaml:23-23",
	})
	text := serialized(t, index)
	for _, never := range []string{"abcdefghijklmnop", "plain-text-value", "import os", "anything at all", "rotated by hand"} {
		if strings.Contains(text, never) {
			t.Errorf("the index holds %q", never)
		}
	}
}

func TestADocumentThatNestsTooDeeplyIsReportedAndNotRead(t *testing.T) {
	_, report := run(t, map[string]string{"t.json": strings.Repeat("[", 5000)}, nil)
	if report.DiagnosticCounts.Of("extractor_error") != 1 {
		t.Errorf("diagnostics: %v", report.DiagnosticCounts.Keys())
	}
}

// The name of an export is a name and is stated as one, on either side. That holds for a name
// that is written out or put together from text and pointers. A substitution with values of
// its own can hold anything, so such a value is judged like any other.
func TestANameThatCarriesValuesOfItsOwnIsJudgedLikeAnyValue(t *testing.T) {
	index, _ := run(t, map[string]string{"t.yaml": `Resources:
  Thing:
    Type: Custom::Thing
    Properties:
      ApiKey: !ImportValue
        Fn::Sub: ["${V}", {V: first-literal-thing}]
      DbSecretArn: !ImportValue
        Fn::Sub: "${AWS::StackName}-db-secret-arn"
      Plain: !ImportValue
        Fn::Join: ["-", [!Ref AWS::StackName, db, token]]
Outputs:
  Token:
    Value: third-literal-thing
    Export:
      Name: !Sub ["${V}-name", {V: second-literal-thing}]
  SecretArn:
    Value: !Ref Thing
    Export:
      # Read by the stack of the workers.
      Name: !Sub "${AWS::StackName}-secret-arn"
`}, nil)
	var said []string
	for _, line := range holding(claimsOf(index), " is ") {
		if !strings.Contains(line, "[unknown]") {
			said = append(said, line)
		}
	}
	same(t, "claims", said, []string{
		"config:t.yaml/Thing/Properties.ApiKey: ApiKey of Thing is set to " + withheldForName + " @t.yaml:5-6",
		"config:t.yaml/Thing/Properties.DbSecretArn: DbSecretArn of Thing is !ImportValue !Sub \"${AWS::StackName}-db-secret-arn\". @t.yaml:7-8",
		"config:t.yaml/Thing/Properties.Plain: Plain of Thing is !ImportValue !Join [-, [!Ref AWS::StackName, db, token]]. @t.yaml:9-10",
		"config:t.yaml/Outputs.Token: Outputs.Token is set to " + withheldForName + " @t.yaml:13-13",
		"config:t.yaml/Outputs.Token/Export.Name: Export.Name of Outputs.Token is set to " + withheldForName + " @t.yaml:15-15",
		"config:t.yaml/Outputs.SecretArn: Outputs.SecretArn is !Ref Thing. @t.yaml:17-17",
		"config:t.yaml/Outputs.SecretArn/Export.Name: Export.Name of Outputs.SecretArn is !Sub \"${AWS::StackName}-secret-arn\". @t.yaml:20-20",
		"config:t.yaml/Outputs.SecretArn/Export.Name [inference]: A comment on Export.Name of Outputs.SecretArn" + commentNotRepeated + " @t.yaml:19-19",
	})
	text := serialized(t, index)
	for _, never := range []string{"first-literal-thing", "second-literal-thing", "third-literal-thing", "stack of the workers"} {
		if strings.Contains(text, never) {
			t.Errorf("the index holds %q", never)
		}
	}
}

// A resource that exists to join two others relates those two, as the vocabulary says. It
// names one on each side; one that names more is not read as joining every pair.
func TestAResourceThatJoinsTwoOthers(t *testing.T) {
	vocabulary := Vocabulary{JoinRules: []JoinRule{
		{OwnerType: "AWS::EC2::SubnetRouteTableAssociation", FromProperty: "RouteTableId", ToProperty: "SubnetId", Relationship: "aws:attached_to"},
	}}
	result, err := NewExtractor(vocabulary).Extract(core.SourceItem{Locator: core.Locator{SourceID: "src:repo", Path: "net.yaml"}, Revision: "r1"}, core.UntrustedText(`Resources:
  Table:
    Type: AWS::EC2::RouteTable
  Subnet:
    Type: AWS::EC2::Subnet
  Joined:
    Type: AWS::EC2::SubnetRouteTableAssociation
    Properties:
      RouteTableId: !Ref Table
      SubnetId: !Ref Subnet
  Half:
    Type: AWS::EC2::SubnetRouteTableAssociation
    Properties:
      RouteTableId: !Ref Table
  Many:
    Type: AWS::EC2::SubnetRouteTableAssociation
    Properties:
      RouteTableId: !Ref Table
      SubnetId: !Join ["", [!Ref Subnet, !Ref Table]]
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, edge := range result.Relationships {
		if edge.Type == "aws:attached_to" {
			got = append(got, edge.From+" -> "+edge.To+" @"+strings.Join(edge.EvidenceIDs, ","))
		}
	}
	same(t, "joined", got, []string{"resource:net.yaml/Table -> resource:net.yaml/Subnet @ev:net.yaml#L9,ev:net.yaml#L10"})
}

// What a template calls the type of a resource is told from the entity this reading wrote.
func TestTheResourceTypeOfAnEntity(t *testing.T) {
	index, _ := run(t, map[string]string{"stack.yaml": `AWSTemplateFormatVersion: "2010-09-09"
Resources:
  Orders:
    Type: AWS::RDS::DBInstance
    Properties:
      DBName: orders
  Untyped:
    Properties: {}
  Strange:
    Type: "not a type"
`}, nil)
	got := map[string]string{}
	for i := range index.Entities {
		got[index.Entities[i].ID] = ResourceTypeOf(&index.Entities[i])
	}
	for id, want := range map[string]string{
		"resource:stack.yaml/Orders":  "AWS::RDS::DBInstance",
		"resource:stack.yaml/Untyped": "",
		"resource:stack.yaml/Strange": "",
		"stack:stack.yaml":            "",
	} {
		if value, known := got[id]; !known || value != want {
			t.Errorf("%s: got %q (known: %v), want %q; the entities are %v", id, value, known, want, got)
		}
	}
}
