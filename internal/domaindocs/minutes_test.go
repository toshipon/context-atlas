package domaindocs

import (
	"sort"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/workitem"
)

// The minutes of an invented meeting, as a library source of minutes hands them over: what was
// decided, proposed and left to do, in Japanese and English, and the names of who was there,
// which are never recorded.
var minutes = workitem.Render(workitem.Document{
	Kind: workitem.KindDocument, Key: "doc-minutes-1120", In: "fld-minutes-01", Container: "議事録", Title: "定例会議 2026年11月20日",
	Type: "application/vnd.google-apps.document", Modified: "2026-11-21T08:00:00.000Z",
	Body: `# 定例会議

日時: 2026/11/20 10:00
参加者: 架空 花子、架空 太郎

## 議題

- バックアップの扱い

## 決定事項

- Set the backup retention to 30 days, because the audit asks for a month.
- 次回は 12 月 4 日に開く

## 提案

- [ ] Move the reports to the archive bucket

## 宿題

- 復元手順を更新する（担当: 架空 太郎）

## Decisions (English)

Keep the staging database as it is.
`,
})

func minutesItem(path string) core.SourceItem {
	made := item(path)
	made.Locator.SourceID = "src:minutes"
	made.MediaType = workitem.DocumentMediaType
	return made
}

func TestTheMinutesOfAMeetingAreRecords(t *testing.T) {
	extractor := MinutesExtractor{Sources: map[string]bool{"src:minutes": true}}
	if !extractor.AppliesTo(minutesItem("files/doc-minutes-1120.md")) || extractor.AppliesTo(item("docs/notes.md")) {
		t.Fatal("the minutes extractor reads the documents of a source of minutes and nothing else")
	}
	result, err := extractor.Extract(minutesItem("files/doc-minutes-1120.md"), core.UntrustedText(minutes))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(minutes, "\n")
	cited := func(assertion core.Assertion) string {
		var out []string
		for _, id := range assertion.EvidenceIDs {
			for _, evidence := range result.Evidence {
				if evidence.ID == id && evidence.Locator.Lines != nil {
					out = append(out, strings.TrimSpace(lines[evidence.Locator.Lines.Start-1]))
				}
			}
		}
		return strings.Join(out, " | ")
	}
	var entities []string
	for _, entity := range result.Entities {
		if !core.Valid(core.EntitySchema, entity.JSON()) {
			t.Errorf("%s breaks the schema", entity.ID)
		}
		entities = append(entities, entity.ID+" "+entity.Type+" "+entity.Status+" "+entity.Name+" <"+cited(entity.Assertion)+">")
	}
	sort.Strings(entities)
	same(t, "the records", entities, []string{
		"decision:minutes/doc-minutes-1120/1 decision confirmed_decision 2026-11-20 定例会議 2026年11月20日: Set the backup retention to 30 days, because the audit asks for a month. <- Set the backup retention to 30 days, because the audit asks for a month.>",
		"decision:minutes/doc-minutes-1120/2 decision confirmed_decision 2026-11-20 定例会議 2026年11月20日: 次回は 12 月 4 日に開く <- 次回は 12 月 4 日に開く>",
		"decision:minutes/doc-minutes-1120/3 decision proposal 2026-11-20 定例会議 2026年11月20日: Move the reports to the archive bucket <- [ ] Move the reports to the archive bucket>",
		"decision:minutes/doc-minutes-1120/5 decision confirmed_decision 2026-11-20 定例会議 2026年11月20日: Keep the staging database as it is. <Keep the staging database as it is.>",
		"issue:minutes/doc-minutes-1120/4 issue confirmed_fact 2026-11-20 定例会議 2026年11月20日: 復元手順を更新する <- 復元手順を更新する（担当: 架空 太郎）>",
	})
	claims := map[string]string{}
	for _, claim := range result.Claims {
		if !core.Valid(core.ClaimSchema, claim.JSON()) {
			t.Errorf("%s breaks the schema", claim.ID)
		}
		claims[claim.ID] = claim.Status + " " + claim.Statement + " <" + cited(claim.Assertion) + ">"
	}
	for id, want := range map[string]string{
		"claim:decision:minutes/doc-minutes-1120/1/decision": "confirmed_decision Set the backup retention to 30 days, because the audit asks for a month. <- Set the backup retention to 30 days, because the audit asks for a month.>",
		"claim:decision:minutes/doc-minutes-1120/1/date":     "confirmed_fact Decided at the meeting of 2026-11-20 (定例会議 2026年11月20日), as its minutes say. <Title: 定例会議 2026年11月20日>",
		// A reason is recorded only where the item states one.
		"claim:decision:minutes/doc-minutes-1120/1/context":  "confirmed_fact Context, as the minutes state it: Set the backup retention to 30 days, because the audit asks for a month. <- Set the backup retention to 30 days, because the audit asks for a month.>",
		"claim:decision:minutes/doc-minutes-1120/2/context":  "unknown The minutes do not say why this was decided. <>",
		"claim:decision:minutes/doc-minutes-1120/3/decision": "proposal Move the reports to the archive bucket <- [ ] Move the reports to the archive bucket>",
		"claim:issue:minutes/doc-minutes-1120/4/date":        "confirmed_fact Left to do at the meeting of 2026-11-20 (定例会議 2026年11月20日), as its minutes say. <Title: 定例会議 2026年11月20日>",
	} {
		if claims[id] != want {
			t.Errorf("%s:\n got %q\nwant %q", id, claims[id], want)
		}
	}
	// What a record says holds no one who was there, and no one an item is for. (A line it cites
	// may: what an index keeps of a line is its hash.)
	var said []string
	for _, entity := range result.Entities {
		said = append(said, entity.Name, entity.Description)
	}
	for _, claim := range result.Claims {
		said = append(said, claim.Statement)
	}
	for _, text := range said {
		if strings.Contains(text, "花子") || strings.Contains(text, "太郎") || strings.Contains(text, "担当") {
			t.Errorf("a person is recorded: %s", text)
		}
	}
}

func TestTheDateOfMinutesThatStateNone(t *testing.T) {
	undated := workitem.Render(workitem.Document{
		Kind: workitem.KindDocument, Key: "doc-minutes-0001", In: "fld-minutes-01", Title: "Weekly sync",
		Modified: "2026-10-02T09:00:00.000Z", Body: "## Decided\n\n- Ship on Fridays.\n",
	})
	extractor := MinutesExtractor{Sources: map[string]bool{"src:minutes": true}}
	result, err := extractor.Extract(minutesItem("files/doc-minutes-0001.md"), core.UntrustedText(undated))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Entities) != 1 || result.Entities[0].Name != "2026-10-02 Weekly sync: Ship on Fridays." {
		t.Fatalf("%+v", result.Entities)
	}
	for _, claim := range result.Claims {
		if strings.HasSuffix(claim.ID, "/date") && (claim.Status != core.Inference || !strings.Contains(claim.Statement, "state no date; they were last changed on 2026-10-02")) {
			t.Errorf("%+v", claim)
		}
	}

	// A file of minutes, in Markdown, dated by its title.
	file := item("minutes/2026-09-15-retro.md")
	result, err = MinutesExtractor{Sources: map[string]bool{"src:repo": true}}.Extract(file, core.UntrustedText("# Retro 2026-09-15\n\n## TODO\n\n* Write the runbook\n"))
	if err != nil || len(result.Entities) != 1 || result.Entities[0].Name != "2026-09-15 Retro 2026-09-15: Write the runbook" {
		t.Fatalf("%v %+v", err, result.Entities)
	}
}
