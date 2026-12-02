package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/agent"
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// What a file of values holds that may be a secret (ADR 0015, ADR 0095): a value of a variable
// declared sensitive, a value under a name that suggests a secret, a value of a variable no
// file declares, and an assignment left in a comment next to a withheld value. All invented.
var variableFileSecrets = []string{"oncall-7Hq2", "pager-old-9Zx", "Hunter2PlainValue", "undeclared-Value-5Rt", "WrittenAsJson-3Kp"}

func variableSecretsProject(t *testing.T, config string) *testProject {
	t.Helper()
	p := newProject(t, config,
		"main.tf", "variable \"location\" {}\n\nvariable \"ops_contact\" {\n  sensitive = true\n}\n\nvariable \"db_password\" {}\n\nvariable \"region_pair\" {}\n",
		"prod.tfvars", "location    = \"japaneast\"\n# was: ops_contact = \"pager-old-9Zx@example.invalid\"\nops_contact = \"oncall-7Hq2@example.invalid\"\ndb_password = \"Hunter2PlainValue\"\nundeclared  = \"undeclared-Value-5Rt\"\n",
		"stg.tfvars.json", "{\n  \"region_pair\": \"japanwest\",\n  \"ops_contact\": \"WrittenAsJson-3Kp@example.invalid\"\n}\n",
	)
	p.catalog = BuiltInDomains
	return p
}

// A secret in a file of values reaches no index, no explorer and no output: not when what the
// file sets is stated, not when the text behind the evidence is quoted to a reader who was given
// agentAccess, and not when it is sent to a model the source opted into. What may be stated is.
func TestASecretInAFileOfValuesReachesNoOutput(t *testing.T) {
	p := variableSecretsProject(t, `{"version":1,"sources":[{"id":"src:repo","adapter":"filesystem","root":".","description":"Test project","tfvars":true,"agentAccess":true,"agentExtraction":true}]}`)
	if code, output := p.json("index"); code != 0 {
		t.Fatalf("index: %v", output)
	}
	var shown []string
	shown = append(shown, p.read(".atlas/atlas-index.json"), p.read(".atlas/atlas-state.jsonl"))
	for _, stated := range []string{`location is \"japaneast\" in prod.tfvars.`, `region_pair is \"japanwest\" in stg.tfvars.json.`} {
		if !strings.Contains(shown[0], stated) {
			t.Errorf("a value that may be stated is not: %s", stated)
		}
	}

	p.atlas("explore")
	page := p.read(".atlas/explorer.html")
	shown = append(shown, page)
	_, located := p.json("context", "location", "--evidence-text")
	if !strings.Contains(jsonx.Stringify(located, 0), `location    = \"japaneast\"`) {
		t.Errorf("the line of a value that may be stated is not quoted: %v", at(located, "evidenceText"))
	}
	for _, question := range []string{"ops contact", "db password", "location", "undeclared"} {
		_, context := p.json("context", question, "--evidence-text")
		shown = append(shown, jsonx.Stringify(context, 0))
	}
	_, inspected := p.json("inspect", "config:prod.tfvars/ops_contact")
	shown = append(shown, jsonx.Stringify(inspected, 0))
	_, found := p.json("search", "ops_contact")
	shown = append(shown, jsonx.Stringify(found, 0))

	model := &agent.Fake{ID: "fake:recording", Answer: func(agent.Request) (string, error) { return `{"sentences":[]}`, nil }}
	for _, argv := range [][]string{{"ask", "What is ops_contact set to in prod?"}, {"ask", "What is db_password in prod?"}, {"summarize"}} {
		_, data, stderr := p.with(model, argv...)
		shown = append(shown, jsonx.Stringify(data, 0), stderr)
	}
	shown = append(shown, fmt.Sprintf("%+v", model.Requests))
	if len(model.Requests) == 0 {
		t.Error("no model was asked: the test sees nothing of what is sent")
	}

	for _, secret := range variableFileSecrets {
		for i, text := range shown {
			if strings.Contains(text, secret) {
				t.Errorf("output %d holds %q", i, secret)
			}
		}
	}
}
