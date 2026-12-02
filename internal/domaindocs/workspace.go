package domaindocs

import (
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

const workspaceLinkerID = "project-workspace"

// That a directory at the top of a source whose README has a title is a project of its own: it
// is read from where the README is, not from what it says.
const confidenceWorkspaceProject = 0.8

// WorkspaceLinker reads the projects of a workspace: a source whose root holds no README that
// names a project, and whose directories at the top are repositories side by side (ADR 0026).
// The README at the top of each such directory names a project, read as the README at the root
// of a source is, but as an inference: nothing in it says that the directory is a project of
// the workspace. A README deeper down is a document of its project, not a project.
//
// It is a linker because whether the root names a project is known only of the whole source.
// What it reads of a README it asks the run for (LinkInput.Facts), so a README that did not
// change is not read again.
type WorkspaceLinker struct{}

// NewWorkspaceLinker returns the linker.
func NewWorkspaceLinker() pipeline.Linker { return WorkspaceLinker{} }

// LinkerID returns "project-workspace".
func (WorkspaceLinker) LinkerID() string { return workspaceLinkerID }

// Link makes a project of the README at the top of each directory of a source that has no
// project at its root.
func (WorkspaceLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	evidenceByID := make(map[string]core.Evidence, len(input.Records.Evidence))
	for _, evidence := range input.Records.Evidence {
		evidenceByID[evidence.ID] = evidence
	}
	named := map[string]bool{}
	taken := map[string]bool{}
	for _, entity := range input.Records.Entities {
		if entity.Type != "project" {
			continue
		}
		taken[entity.ID] = true
		if len(entity.EvidenceIDs) == 0 {
			continue
		}
		if evidence, found := evidenceByID[entity.EvidenceIDs[0]]; found && !strings.Contains(evidence.Locator.Path, "/") {
			named[evidence.Locator.SourceID] = true
		}
	}
	var out core.ExtractionResult
	for _, item := range input.Items {
		directory, file, nested := strings.Cut(item.Locator.Path, "/")
		if item.MediaType != "" || !nested || strings.Contains(file, "/") || directory == "" ||
			!rootReadme.MatchString(file) || named[item.Locator.SourceID] {
			continue
		}
		facts, ok := input.Facts(item.Locator, func(text core.UntrustedText) any {
			read, ok := readReadme(item, string(text))
			if !ok {
				return nil
			}
			return read.facts()
		})
		if !ok || facts == nil {
			continue
		}
		read, ok := readmeFrom(facts)
		if !ok {
			continue
		}
		if taken["project:"+projectKey(read.title)] {
			// Two repositories with one title: the second is told apart by its directory.
			read.key = projectKey(directory + " " + read.title)
		}
		records := pipeline.NewRecordBuilder(workspaceLinkerID, item, "")
		id := read.projectRecords(records, item.Locator.Path,
			pipeline.Asserted{Status: core.Inference, Confidence: confidenceWorkspaceProject},
			func(at cited, summary string) core.Evidence { return records.EvidenceAt(&at.lines, at.hash, summary) })
		taken[id] = true
		result := records.Result()
		out.Evidence = append(out.Evidence, result.Evidence...)
		out.Entities = append(out.Entities, result.Entities...)
		out.Relationships = append(out.Relationships, result.Relationships...)
		out.Claims = append(out.Claims, result.Claims...)
	}
	return out, nil
}

// facts writes what a README says as JSON, to be kept by the run.
func (r readme) facts() any {
	lines := func(at cited) any { return []any{float64(at.lines.Start), float64(at.lines.End), at.hash} }
	list := func(all []stated) any {
		out := []any{}
		for _, one := range all {
			cites := []any{}
			for _, at := range one.lines {
				cites = append(cites, lines(at))
			}
			out = append(out, jsonx.Object{{Key: "name", Value: one.name}, {Key: "description", Value: one.description}, {Key: "lines", Value: cites}})
		}
		return out
	}
	facts := jsonx.Object{
		{Key: "title", Value: r.title}, {Key: "titleLines", Value: lines(r.titleLines)}, {Key: "description", Value: r.description},
		{Key: "capabilities", Value: list(r.capabilities)}, {Key: "principles", Value: list(r.principles)},
	}
	if r.descriptionLines != nil {
		facts = append(facts, jsonx.Member{Key: "descriptionLines", Value: lines(*r.descriptionLines)})
	}
	return facts
}

// readmeFrom reads back what facts wrote, as a run hands it back. The second result is false
// for anything else.
func readmeFrom(value any) (out readme, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = readme{}, false
		}
	}()
	get := func(object jsonx.Object, key string) any { found, _ := object.Get(key); return found }
	lines := func(value any) cited {
		parts := value.([]any)
		return cited{core.Lines{Start: int(parts[0].(float64)), End: int(parts[1].(float64))}, parts[2].(string)}
	}
	list := func(value any) []stated {
		var all []stated
		for _, one := range value.([]any) {
			fields := one.(jsonx.Object)
			entry := stated{name: get(fields, "name").(string), description: get(fields, "description").(string)}
			for _, at := range get(fields, "lines").([]any) {
				entry.lines = append(entry.lines, lines(at))
			}
			all = append(all, entry)
		}
		return all
	}
	object := value.(jsonx.Object)
	out = readme{
		title: get(object, "title").(string), titleLines: lines(get(object, "titleLines")), description: get(object, "description").(string),
		capabilities: list(get(object, "capabilities")), principles: list(get(object, "principles")),
	}
	if described, present := object.Get("descriptionLines"); present {
		at := lines(described)
		out.descriptionLines = &at
	}
	return out, true
}
