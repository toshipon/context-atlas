package agent

import (
	"regexp"
	"strings"
)

// What a document is, as far as its folders, its name and its headings say (ADR 0050): a study
// made before a decision, a requirement, a design or a document of operations. An answer tells
// a reader which one a citation is, and retrieval puts a study after what was decided.
const (
	KindResearch    = "research"
	KindRequirement = "requirement"
	KindDesign      = "design"
	KindOperation   = "operation"
)

// documentKinds is the table, the first that matches winning: a study inside a folder of designs
// is a study. A word is matched in a segment of the path or of the headings, as a whole word of
// letters or anywhere in Japanese.
var documentKinds = []struct {
	kind  string
	words *regexp.Regexp
}{
	{KindResearch, regexp.MustCompile(`(?i)事前調査|調査|検討|比較検討|技術検証|\b(research|investigations?|survey|spikes?|poc|feasibility)\b`)},
	{KindRequirement, regexp.MustCompile(`(?i)要件|要求|仕様|\b(requirements?|specs?|specifications?|prd)\b`)},
	{KindOperation, regexp.MustCompile(`(?i)運用|手順|保守|障害対応|\b(runbooks?|operations?|ops|playbooks?)\b`)},
	{KindDesign, regexp.MustCompile(`(?i)設計|アーキテクチャ|\b(design|architecture|adrs?|decisions?)\b`)},
}

// DocumentKind is what the document at a path is, with the headings above the lines (a label
// such as "仕様 › 2. 構成"), or empty when nothing says.
func DocumentKind(path, headings string) string {
	where := strings.ReplaceAll(path, "/", " / ") + " / " + headings
	for _, entry := range documentKinds {
		if entry.words.MatchString(where) {
			return entry.kind
		}
	}
	return ""
}
