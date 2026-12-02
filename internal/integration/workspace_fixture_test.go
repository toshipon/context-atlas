package integration

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/domainazure"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/storage"
)

// The synthetic workspace: two repositories side by side and no README at the top, an
// infrastructure repository whose Japanese README says what it is for in 概要 and lists design
// principles, and a documentation repository whose README says nothing about what it is for
// (ADR 0026). Its ground truth is tables written by hand (ground-truth/documents.json).
// docs/measurements/workspace.md says what the numbers were before.

const workspaceFixture = "synthetic-workspace-project"

const workspaceConfig = `{"version":1,"sources":[{"id":"src:workspace","adapter":"filesystem","root":".","description":"Nagare workspace"}]}`

// workspaceMeasured is what one run over the fixture comes to.
type workspaceMeasured struct {
	// Projects: in the tables, extracted, and with the name, the purpose and its lines, and the
	// standing of an inference.
	ProjectsExpected, ProjectsExtracted, ProjectsCorrect int
	// Projects whose purpose is not recorded, and those of them with an unknown claim that says so.
	PurposeMissing, PurposeUnknown int
	// Principles: in the tables, extracted as decisions, and with the text, the line and the
	// standing of an inference.
	PrinciplesExpected, PrinciplesExtracted, PrinciplesCorrect int
	// Decision records with the standing of the tables.
	DecisionRecordsExpected, DecisionRecordsCorrect int
	// Resources of the modules: in the tables, extracted under the module, and of the group the
	// tables give.
	ResourcesExpected, ResourcesExtracted, ResourcesGrouped int
	// Module calls of the environments: in the tables, and extracted.
	CallsExpected, CallsExtracted int
	// Records confirmed although the tables do not confirm them: projects and principles.
	Upgraded int
}

func TestWorkspaceFixture(t *testing.T) {
	measured := measureWorkspace(t)
	t.Logf("measured: %+v", measured)
	same(t, "what the run over the workspace fixture comes to", measured, workspaceMeasured{
		ProjectsExpected: 2, ProjectsExtracted: 2, ProjectsCorrect: 2,
		PurposeMissing: 1, PurposeUnknown: 1,
		PrinciplesExpected: 6, PrinciplesExtracted: 6, PrinciplesCorrect: 6,
		DecisionRecordsExpected: 1, DecisionRecordsCorrect: 1,
		ResourcesExpected: 13, ResourcesExtracted: 13, ResourcesGrouped: 13,
		CallsExpected: 8, CallsExtracted: 8,
		Upgraded: 0,
	})
}

func measureWorkspace(t *testing.T) workspaceMeasured {
	t.Helper()
	directory := copyFixture(t, workspaceFixture, workspaceConfig)
	if report := atlasIn(t, directory, "index"); member(report, "ok") != true {
		t.Fatalf("atlas index: %s", jsonx.Stringify(report, 0))
	}
	index, failure, err := storage.LoadIndex(filepath.Join(directory, ".atlas"))
	if err != nil || failure != nil {
		t.Fatal(err, failure)
	}
	evidence := map[string]core.Evidence{}
	for _, record := range index.Evidence {
		evidence[record.ID] = record
	}
	// Where a record's evidence points: path:start-end, in order.
	cites := func(ids []string) string {
		var out []string
		for _, id := range ids {
			record := evidence[id]
			at := record.Locator.Path
			if lines := record.Locator.Lines; lines != nil {
				at += fmt.Sprintf(":%d-%d", lines.Start, lines.End)
			}
			out = append(out, at)
		}
		return strings.Join(out, ",")
	}
	claimsAbout := map[string][]core.Claim{}
	for _, claim := range index.Claims {
		for _, subject := range claim.SubjectIDs {
			claimsAbout[subject] = append(claimsAbout[subject], claim)
		}
	}
	types := map[string]string{}
	for _, definition := range index.Entities {
		types[definition.ID] = definition.Type
	}
	// The group the Azure vocabulary gives a type; none for a type it does not declare.
	groupOf := map[string]string{}
	for _, definition := range domainazure.Definition().EntityTypes {
		if definition.Visualization != nil {
			groupOf[definition.Name] = definition.Visualization.Group
		}
	}

	truthValue, err := jsonx.Parse(readText(t, filepath.Join(examples, workspaceFixture, "ground-truth", "documents.json")))
	if err != nil {
		t.Fatal(err)
	}
	truth := truthValue.(jsonx.Object)
	var measured workspaceMeasured

	byReadme := map[string]core.Entity{}
	principlesByLine := map[string]core.Entity{}
	for _, entity := range index.Entities {
		paths := cites(entity.EvidenceIDs)
		readme, _, _ := strings.Cut(paths, ":")
		switch {
		case entity.Type == "project":
			measured.ProjectsExtracted++
			byReadme[readme] = entity
		case entity.Type == "decision" && strings.HasSuffix(readme, "README.md"):
			measured.PrinciplesExtracted++
			principlesByLine[paths] = entity
		}
	}
	for _, value := range member(truth, "projects").([]any) {
		project := value.(jsonx.Object)
		measured.ProjectsExpected++
		readme := member(project, "readme").(string)
		entity, found := byReadme[readme]
		if !found {
			continue
		}
		if entity.Status == core.ConfirmedFact {
			measured.Upgraded++
		}
		lines := readme + ":1-1"
		purpose, stated := member(project, "purpose").(string)
		if stated {
			lines += "," + readme + ":" + member(project, "purposeLines").(string)
		} else {
			measured.PurposeMissing++
			for _, claim := range claimsAbout[entity.ID] {
				if claim.Status == core.Unknown && strings.HasPrefix(claim.Statement, "What the project is for is not recorded") {
					measured.PurposeUnknown++
				}
			}
		}
		if entity.Name == member(project, "name") && entity.Status == core.Inference &&
			cites(entity.EvidenceIDs) == lines && (!stated || entity.Description == purpose) {
			measured.ProjectsCorrect++
		} else {
			t.Logf("project of %s: %+v cites %s", readme, entity, cites(entity.EvidenceIDs))
		}
	}
	for _, value := range member(truth, "principles").([]any) {
		principle := value.(jsonx.Object)
		measured.PrinciplesExpected++
		line := int(member(principle, "line").(float64))
		at := fmt.Sprintf("%s:%d-%d", member(principle, "readme"), line, line)
		entity, found := principlesByLine[at]
		if !found {
			t.Logf("no principle at %s", at)
			continue
		}
		if entity.Status != core.Inference {
			measured.Upgraded++
		}
		if entity.Description == member(principle, "text") && entity.Status == core.Inference {
			measured.PrinciplesCorrect++
		}
	}
	for _, value := range member(truth, "decisionRecords").([]any) {
		record := value.(jsonx.Object)
		measured.DecisionRecordsExpected++
		for _, entity := range index.Entities {
			if entity.Type == "decision" && cites(entity.EvidenceIDs) != "" &&
				strings.HasPrefix(cites(entity.EvidenceIDs), member(record, "path").(string)) && entity.Status == member(record, "status") {
				measured.DecisionRecordsCorrect++
				break
			}
		}
	}
	for _, value := range member(truth, "modules").([]any) {
		module := value.(jsonx.Object)
		path := member(module, "path").(string)
		for _, resource := range member(module, "resources").(jsonx.Object) {
			measured.ResourcesExpected++
			id := "resource:" + path + "/" + resource.Key
			entityType, found := types[id]
			if !found {
				t.Logf("missing %s", id)
				continue
			}
			measured.ResourcesExtracted++
			group, _ := resource.Value.(string)
			if groupOf[entityType] == group {
				measured.ResourcesGrouped++
			} else {
				t.Logf("%s is %s, of group %q; the tables say %q", id, entityType, groupOf[entityType], group)
			}
		}
	}
	for _, value := range member(truth, "environments").([]any) {
		environment := value.(jsonx.Object)
		for _, call := range stringsOf(member(environment, "calls")) {
			measured.CallsExpected++
			if _, found := types["module:"+member(environment, "path").(string)+"/module."+call]; found {
				measured.CallsExtracted++
			}
		}
	}
	return measured
}
