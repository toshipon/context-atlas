package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/jsonx"
)

// A sentence Atlas writes into a record in its own voice is said in Japanese by the same
// pattern wherever the command line prints it (ADR 0141): inspect said it, and context, impact
// and search printed it in English (the interviews of 2026-11-30).
func TestEveryCommandSaysTheSentencesOfARecordInJapanese(t *testing.T) {
	m := multiEnvironmentCopy(t)
	a := awsFixtureProject(t)
	for _, c := range []struct {
		name      string
		p         *testProject
		argv      []string
		want, not []string
	}{
		{"context", m, []string{"context", "log_retention_days in prod", "--seed", "config:infra/envs/prod/terraform.tfvars/log_retention_days", "--full"},
			[]string{"infra/envs/prod/terraform.tfvars では log_retention_days は 365。", "[確定した事実]"},
			[]string{"is 365 in infra/envs/prod/terraform.tfvars.", "[confirmed_fact]"}},
		{"context --evidence-text", m, []string{"context", "db_admin_password in prod", "--seed", "config:infra/envs/prod/terraform.tfvars/db_admin_password", "--evidence-text"},
			[]string{"db_admin_password は infra/envs/prod/terraform.tfvars で設定されていますが、値は示しません。"},
			[]string{"to a value that is withheld because"}},
		{"impact", a, []string{"impact", "config:infra/aws_db_instance.orders/backup_retention_period"},
			[]string{"矛盾：docs/runbook.md の 5 行目は 7 days としていますが、設定は 14 です。 [docs/runbook.md:5"},
			[]string{"says 7 days at line 5"}},
		{"search", a, []string{"search", "retention", "--limit", "3"},
			[]string{"backup_retention_period  [確定した事実]", "[確定した決定]"},
			[]string{"[confirmed_fact]", "[confirmed_decision]"}},
	} {
		code, text, stderr := c.p.atlas(append([]string{"--lang", "ja"}, c.argv...)...)
		if code != 0 {
			t.Fatalf("%s: %s", c.name, stderr)
		}
		for _, want := range c.want {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q:\n%s", c.name, want, text)
			}
		}
		for _, not := range c.not {
			if strings.Contains(text, not) {
				t.Errorf("%s says %q:\n%s", c.name, not, text)
			}
		}
		// English is unchanged.
		_, english, _ := c.p.atlas(append([]string{"--lang", "en"}, c.argv...)...)
		if strings.Contains(english, "確定した") {
			t.Errorf("%s in English:\n%s", c.name, english)
		}
	}
}

// What doctor --json says to a person is in the language of the run, as its text says it; its
// IDs and grades stay as they are (ADR 0141). So is what the audit pack says of the log of what
// was sent.
func TestDoctorJSONAndTheAuditPackSpeakTheLanguageOfTheRun(t *testing.T) {
	p := indexed(t, "")
	_, output, _ := doctorIn(t, p, nil, "ja")
	offline := checkNamed(output, "offline")
	if message, _ := at(offline, "message").(string); !strings.HasPrefix(message, "オフラインではありません") {
		t.Errorf("the message in Japanese: %v", offline)
	}
	if assures, _ := at(checkNamed(output, "index-secrets"), "assures").(string); assures != checkScopesJa[scopeOf("index-secrets")[0]] || assures == scopeOf("index-secrets")[0] {
		t.Errorf("what it assures in Japanese: %q", assures)
	}
	expect(t, "the grade", at(offline, "status"), "warning")
	_, output, _ = doctorIn(t, p, nil, "en")
	if message, _ := at(checkNamed(output, "offline"), "message").(string); !strings.HasPrefix(message, "Not offline") {
		t.Errorf("English is unchanged: %v", message)
	}

	a := awsFixtureProject(t)
	if code, output := a.json("--lang", "ja", "export", "--format", "audit-pack", "--out", "pack"); code != 0 {
		t.Fatalf("export: %v", output)
	}
	log, _ := jsonx.Parse(a.read("pack/send-log.json"))
	if about, _ := at(log, "about").(string); !strings.HasPrefix(about, "atlas summarize がモデルに送ったもの") {
		t.Errorf("send-log.json in Japanese: %q", about)
	}
	doctor, _ := jsonx.Parse(a.read("pack/doctor.json"))
	if message, _ := at(checkNamed(doctor.(jsonx.Object), "offline"), "message").(string); !strings.HasPrefix(message, "オフラインではありません") {
		t.Errorf("doctor.json in Japanese: %q", message)
	}
}
