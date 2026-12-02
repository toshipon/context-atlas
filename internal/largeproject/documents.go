package largeproject

import (
	"fmt"
	"strings"
)

// Areas the specifications are written about. Each names a module or a service of the
// project, so that a section can be found by the name of what it is about.
var areas = []string{"network", "monitoring", "overseer", "keyvault", "app", "database", "storage", "frontdoor", "defender", "backup", "orders", "billing", "catalog", "search", "notify", "auth", "report", "ingest", "ledger", "payment", "profile", "media"}

// The parts of one specification, by heading: what it is for, how it is built and how the
// environments differ, as a specification in Japanese is often laid out.
var specificationParts = []struct {
	heading string
	parts   []string
}{
	{"概要", []string{"目的", "利用者", "前提"}},
	{"構成", []string{"リソース", "接続", "データの流れ"}},
	{"環境ごとの違い", []string{"dev", "stg", "prod"}},
	{"運用", []string{"監視", "障害対応", "バックアップ"}},
	{"変更履歴", []string{"初版", "改訂"}},
}

// SectionsPerSpecification is the number of headings one specification holds.
var SectionsPerSpecification = func() int {
	count := 1
	for _, part := range specificationParts {
		count += 1 + len(part.parts)
	}
	return count
}()

// Specifications returns specifications in Japanese, Markdown files of headings and short
// paragraphs, with at least the number of sections asked for (ADR 0027): a project whose
// documents are read for their sections, as a real one of several thousand is. The text is
// the same for the same number.
func Specifications(sections int) map[string]string {
	files := map[string]string{}
	for n := 0; n*SectionsPerSpecification < sections; n++ {
		area := areas[n%len(areas)]
		round := n/len(areas) + 1
		var b strings.Builder
		fmt.Fprintf(&b, "# %s 仕様 %d\n\n%s\n\n", area, round, Banner)
		for i, part := range specificationParts {
			fmt.Fprintf(&b, "## %d. %s\n\n%s の%sについて書く。\n\n", i+1, part.heading, area, part.heading)
			for j, sub := range part.parts {
				fmt.Fprintf(&b, "### %d.%d %s\n\n%s の %s は、第 %d 版の時点で決まっていることだけを書く。\n\n", i+1, j+1, sub, area, sub, round)
			}
		}
		files[fmt.Sprintf("specs/%s/%03d.md", area, round)] = b.String()
	}
	return files
}

// SpecificationsConfig is the configuration atlas reads the project with its specifications
// by: the sections of the documents are recorded, and their text may be sent to a model.
const SpecificationsConfig = `{"version":1,"sources":[{"id":"src:hoshizora","adapter":"filesystem","root":".","description":"Hoshizora platform (synthetic)","tfvars":true,"sections":true,"agentExtraction":true}]}`
