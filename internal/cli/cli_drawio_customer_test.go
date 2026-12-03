package cli

import (
	"regexp"
	"strings"
	"testing"
)

// A drawing for a customer (the ninth interviews): the security group was not a box, folded on
// the line it lets in, and a box the sources contradict said only 「⚠ 矛盾する記述あり」. With
// --rules-as-boxes a rule is drawn as a box, and a contradicted box says what the sources say in
// one line. No key of a style is given twice.
func TestADrawingForACustomerDrawsTheRulesAndSaysTheContradiction(t *testing.T) {
	p := exampleProject(t, "synthetic-aws-project")
	sg := `atlasId="resource:infra/aws_security_group.db"`
	if code, _, stderr := p.atlas("--lang", "ja", "export", "--format", "drawio", "--out", "plain.drawio"); code != 0 {
		t.Fatal(stderr)
	}
	plain := p.read("plain.drawio")
	if strings.Contains(plain, sg) {
		t.Error("the rule is a box without --rules-as-boxes")
	}
	if !strings.Contains(plain, "⚠ 矛盾する記述あり&#10;docs/runbook.md の 5 行目は 7 days としていますが、設定は 14 です") {
		t.Errorf("the contradicted box does not say what the sources say:\n%s", plain)
	}
	if code, _, stderr := p.atlas("export", "--format", "drawio", "--rules-as-boxes", "--out", "boxes.drawio"); code != 0 {
		t.Fatal(stderr)
	}
	boxes := p.read("boxes.drawio")
	if !strings.Contains(boxes, sg) {
		t.Errorf("the rule is not a box with --rules-as-boxes:\n%s", boxes)
	}
	if !strings.Contains(boxes, "⚠ sources contradict&#10;docs/runbook.md says 7 days at line 5; the configuration sets 14") {
		t.Errorf("in English:\n%s", boxes)
	}
	if code, _, stderr := p.atlas("export", "--format", "drawio", "--level", "components", "--out", "components.drawio"); code != 0 {
		t.Fatal(stderr)
	}
	components := p.read("components.drawio")
	for name, text := range map[string]string{"plain": plain, "boxes": boxes, "components": components} {
		for _, style := range regexp.MustCompile(`style="([^"]*)"`).FindAllStringSubmatch(text, -1) {
			seen := map[string]bool{}
			for _, part := range strings.Split(style[1], ";") {
				key, _, _ := strings.Cut(part, "=")
				if key != "" && seen[key] {
					t.Errorf("%s: %s is given twice in %s", name, key, style[1])
				}
				seen[key] = true
			}
		}
	}
	if _, _, stderr := p.atlas("export", "--format", "html", "--rules-as-boxes", "--out", "x.html"); !strings.Contains(stderr, "--rules-as-boxes is for --format drawio") {
		t.Errorf("--rules-as-boxes with html: %s", stderr)
	}
}
