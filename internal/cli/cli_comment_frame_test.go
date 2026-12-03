package cli

import (
	"strings"
	"testing"
)

// A comment on a setting whose name has a space in it (of a module call, in a file of values,
// a block that removes) was said in Japanese as 「A comment on … says:」 (the ninth interviews):
// the pattern took a name without a space only.
func TestACommentOnANameWithASpaceIsSaidInJapanese(t *testing.T) {
	p := exampleProject(t, "synthetic-multi-environment-project")
	_, text, _ := p.atlas("--lang", "ja", "inspect", "config:infra/envs/stg/terraform.tfvars/log_retention_days")
	if strings.Contains(text, "A comment on") || !strings.Contains(text, "infra/envs/stg/terraform.tfvars の log_retention_days のコメント：") {
		t.Errorf("the comment:\n%s", text)
	}
}

// A comment that says a flag is required, next to false, is to be checked, and status says how
// many comments next to a flag it could not read as on or off (the ninth interviews).
func TestStatusCountsTheCommentsNextToAFlagItCouldNotRead(t *testing.T) {
	p := builtProject(t,
		"infra/variables.tf", "variable \"enable_overseer\" {\n  type    = bool\n  default = true\n}\n\nvariable \"quiet\" {\n  type    = bool\n  default = true\n}\n",
		"infra/main.tf", "module \"app\" {\n  source = \"./modules/app\"\n  # The overseer is required in production.\n  enable_overseer = false\n  # Ask the platform team first.\n  quiet = true\n}\n",
		"infra/modules/app/variables.tf", "variable \"enable_overseer\" {\n  type = bool\n}\n\nvariable \"quiet\" {\n  type = bool\n}\n",
	)
	_, data := p.json("status")
	if at(data, "reasons.atOdds") != 1.0 || at(data, "reasons.notRead") != 1.0 {
		t.Errorf("reasons = %v", at(data, "reasons"))
	}
	_, text, _ := p.atlas("--lang", "ja", "status")
	if !strings.Contains(text, "オンともオフとも読めなかったフラグのコメント 1 件") {
		t.Errorf("status:\n%s", text)
	}
}
