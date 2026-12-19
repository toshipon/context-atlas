package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic AWS project in Terraform: one environment that calls three modules, with the
// resources the AWS vocabulary gives a meaning: rules of security groups, resources that join
// two others, the settings of a bucket, a function and who may invoke it, alarms. It is
// measured like the Azure fixture, against tables written by hand
// (ground-truth/terraform.json), and docs/measurements/terraform-aws.md says what the numbers
// were before the vocabulary.

const awsTerraformFixture = "synthetic-aws-terraform-project"

const awsTerraformConfig = `{"version":1,"sources":[{"id":"src:kumo","adapter":"filesystem","root":".","description":"Kumo infrastructure","tfvars":true}]}`

func TestAWSTerraformFixture(t *testing.T) {
	measured, notes := measureTerraform(t, awsTerraformFixture, awsTerraformConfig)
	for _, text := range notes {
		t.Log(text)
	}
	t.Logf("measured: %+v", measured)
	same(t, "what the run over the AWS Terraform fixture comes to", measured, terraformMeasured{
		EntitiesExpected: 305, EntitiesExtracted: 305, EntitiesCorrect: 305, EntitiesCorrectByID: 305,
		EdgesExpected: 430, EdgesExtracted: 430, EdgesCorrect: 430,
		CrossDirectoryEdges: 74, ThroughModules: 7, VocabularyExpected: 29, VocabularyFound: 29,
		Dangling: 0,
		Comments: 13, Values: 14, Switches: 3,
		Repeated: 0,
		// 30, 8, 30 and 8 before ADR 0075 halved the default budget of a context; 28, 6, 28 and 6
		// before ADR 0191, whose rules tie the settings of ADR 0001 to it (q03, q12).
		Files: 35, FilesRecalled: 30, QuestionsComplete: 8, QuestionsCut: 13,
		FilesByLines: 30, QuestionsCompleteByLines: 8,
		// 19 and 13 before what the parts of an entity say was searched (ADR 0023).
		SearchTop5: 20, SearchTop1: 13,
	})
}

// The fixture declares the whole AWS vocabulary and uses every type of it.
func TestAWSTerraformFixtureDeclaresTheVocabulary(t *testing.T) {
	truth := loadTerraformTruth(t, awsTerraformFixture)
	declaresAndUsesTheVocabulary(t, awsTerraformFixture, truth.entities, append(append([]string{}, truth.relationships...), truth.throughModules...))
}

func TestAWSTerraformGroundTruthIsConsistent(t *testing.T) {
	terraformTruthIsConsistent(t, awsTerraformFixture)
}

// An update writes what a full rebuild writes when what changed decides an edge of the
// vocabulary through a module call: the output that hands the group of the database to the
// data module, the variable file, and one side of a join.
func TestAWSTerraformFixtureAfterAnUpdate(t *testing.T) {
	change := func(directory string) {
		for file, edit := range map[string][2]string{
			"modules/network/outputs.tf": {"value = aws_security_group.db.id", "value = aws_security_group.worker.id"},
			"env/prod/terraform.tfvars":  {"backup_retention_days = 35", "backup_retention_days = 30"},
			"modules/app/main.tf":        {"target_id        = aws_instance.admin.id", "target_id        = var.admin_ami"},
		} {
			path := filepath.Join(directory, filepath.FromSlash(file))
			data, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(data), edit[0]) {
				t.Fatalf("%s does not hold %q: %v", file, edit[0], err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(data), edit[0], edit[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	updated := copyFixture(t, awsTerraformFixture, awsTerraformConfig)
	if report := atlasIn(t, updated, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	change(updated)
	report := atlasIn(t, updated, "index")
	if update, _ := member(report, "update").(jsonx.Object); member(report, "ok") != true || member(update, "mode") != "incremental" {
		t.Fatalf("the second run was not an update: %s", jsonx.Stringify(member(report, "update"), 0))
	}
	rebuilt := copyFixture(t, awsTerraformFixture, awsTerraformConfig)
	change(rebuilt)
	if report := atlasIn(t, rebuilt, "index", "--full"); member(report, "ok") != true {
		t.Fatalf("atlas index --full: %s", jsonx.Stringify(report, 0))
	}
	got := readText(t, filepath.Join(updated, ".atlas", storage.IndexFileName))
	if got != readText(t, filepath.Join(rebuilt, ".atlas", storage.IndexFileName)) {
		t.Error("an update of the fixture differs from a full rebuild")
	}
	for _, said := range []string{
		"/resource:modules/network/aws_security_group.worker/aws:attached_to/resource:modules/data/aws_db_instance.orders\"",
		"backup_retention_days is 30 in env/prod/terraform.tfvars.",
	} {
		if !strings.Contains(got, said) {
			t.Errorf("after the change the index does not hold: %s", said)
		}
	}
	for _, gone := range []string{
		"/resource:modules/network/aws_security_group.db/aws:attached_to/resource:modules/data/aws_db_instance.orders\"",
		"/resource:modules/app/aws_instance.admin/aws:attached_to/resource:modules/app/aws_lb_target_group.admin\"",
	} {
		if strings.Contains(got, gone) {
			t.Errorf("after the change the index still holds: %s", gone)
		}
	}
}
