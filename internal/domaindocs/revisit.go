package domaindocs

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// When a decision is to be looked at again (ADR 0192): a list of maps under `revisit:` in the
// front matter of its record, each a condition in prose (`when`) and the names of what in the
// index it hangs on (`about`). No program judges the prose. What it is about is looked up, and a
// name that nothing in the index has is said, as an unknown.

var revisitKeys = map[string]bool{"when": true, "about": true}

const (
	revisitLinkerID = "decision-revisit"
	// A name more entities have than this is no name of what a condition hangs on.
	maxRevisitTargets = 8
)

var (
	revisitStatement = regexp.MustCompile("^The record says to look at it again, about (`[^`]+`(?:, `[^`]+`)*), when: (.+)$")
	revisitName      = regexp.MustCompile("`([^`]+)`")
)

// revisitRecords writes one claim for each condition a record names and one `unknown` claim for
// each that could not be read. Its evidence is the lines of the entry: writing one of them again,
// a comment among them too, is how a person says that it was looked at.
func revisitRecords(records *pipeline.RecordBuilder, id string, front frontMatter) {
	number := 0
	for _, written := range readMaps(front.revisit, revisitKeys, "an entry of `revisit`") {
		when, about, line, problem := revisitOf(written)
		if problem != "" {
			records.Claim("claim:"+id+"/revisit-unread/"+strconv.Itoa(line), []string{id},
				"An entry of `revisit` in the front matter, on line "+strconv.Itoa(line)+", was not read: "+problem+".", pipeline.Asserted{Status: core.Unknown})
			continue
		}
		number++
		lines := core.Lines{Start: written.line, End: written.end}
		records.Claim("claim:"+id+"/revisit/"+strconv.Itoa(number), []string{id},
			"The record says to look at it again, about `"+strings.Join(about, "`, `")+"`, when: "+when,
			pipeline.Asserted{Evidence: []core.Evidence{records.Evidence(&lines, "When to look at it again")}})
	}
}

// revisitOf checks an entry as written. The last result says what is wrong with it, when
// something is, and the one before it on which line.
func revisitOf(written *writtenRule) (string, []string, int, string) {
	if written.problem != "" {
		return "", nil, written.problemLine, written.problem
	}
	for _, name := range []string{"when", "about"} {
		if value := written.fields[name]; value == nil || value.kind == "" || (value.kind == "scalar" && value.scalar == "") || (value.kind == "list" && len(value.list) == 0) {
			return "", nil, written.line, "it has no `" + name + "`"
		}
	}
	when, about := written.fields["when"], written.fields["about"]
	prose := pipeline.SafeText(when.scalar, 500)
	if when.kind != "scalar" || prose == "" {
		return "", nil, when.line, "its `when` is not a sentence on one line"
	}
	names := about.list
	if about.kind == "scalar" {
		names = []string{about.scalar}
	}
	var out []string
	for _, name := range names {
		if strings.Contains(name, "`") {
			return "", nil, about.line, "its `about` holds a backtick"
		}
		if name = pipeline.SafeText(name, 300); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	if about.kind == "map" || len(out) == 0 {
		return "", nil, about.line, "its `about` is not a name or a list of names"
	}
	return prose, out, 0, ""
}

// RevisitWhen is the condition the claim of an entry states, as its record writes it.
func RevisitWhen(statement string) string {
	if found := revisitStatement.FindStringSubmatch(statement); found != nil {
		return found[2]
	}
	return ""
}

// RevisitAbout is one thing a condition of a decision record hangs on.
type RevisitAbout struct {
	// The claim of the condition, the record, the condition as written and the name.
	ClaimID, Record, When, Name string
	EvidenceIDs                 []string
	// The entities of the index that have the name. Empty when Reason says why none is followed.
	Targets []string
	Reason  string
}

// RevisitAbouts are what the conditions of the decision records of an index hang on, in the
// order of their claims; those of a record another supersedes are left out: what took its place
// says when it is to be looked at again.
func RevisitAbouts(records core.ExtractionResult) []RevisitAbout {
	var conditions []*core.Claim
	for i := range records.Claims {
		claim := &records.Claims[i]
		if len(claim.SubjectIDs) == 1 && strings.HasPrefix(claim.SubjectIDs[0], "decision:") &&
			strings.HasPrefix(claim.ID, "claim:"+claim.SubjectIDs[0]+"/revisit/") && revisitStatement.MatchString(claim.Statement) {
			conditions = append(conditions, claim)
		}
	}
	if len(conditions) == 0 {
		return nil
	}
	sort.Slice(conditions, func(i, j int) bool { return conditions[i].ID < conditions[j].ID })
	replaced := map[string]bool{}
	parts := map[string][]string{}
	for i := range records.Relationships {
		switch edge := &records.Relationships[i]; edge.Type {
		case "supersedes":
			replaced[edge.To] = true
		case "part_of":
			parts[edge.To] = append(parts[edge.To], edge.From)
		}
	}
	for i := range records.Claims {
		claim := &records.Claims[i]
		if len(claim.SubjectIDs) == 1 && claim.ID == "claim:"+claim.SubjectIDs[0]+"/status" && replacedStatus.MatchString(strings.TrimPrefix(claim.Statement, "Recorded status: ")) {
			replaced[claim.SubjectIDs[0]] = true
		}
	}
	locators := map[string]string{}
	for i := range records.Evidence {
		locators[records.Evidence[i].ID] = records.Evidence[i].Locator.Path
	}
	named, nameOf, paths := map[string][]string{}, map[string]string{}, map[string]string{}
	for i := range records.Entities {
		entity := &records.Entities[i]
		nameOf[entity.ID] = entity.Name
		// By its name, by its ID and, of a file or a directory, by its path.
		ways := []string{entity.Name, entity.ID}
		if _, path, found := strings.Cut(entity.ID, ":"); found && path != entity.Name {
			ways = append(ways, path)
		}
		for _, way := range ways {
			named[way] = append(named[way], entity.ID)
		}
		if len(entity.EvidenceIDs) > 0 {
			paths[entity.ID] = locators[entity.EvidenceIDs[0]]
		}
	}
	find := func(record, name string) []string {
		key := recordKey(record)
		scope := key[:strings.LastIndexByte(key, '/')+1]
		if other, ok := recordName(name, prefixOf(key)); ok {
			if id := "decision:" + pipeline.RecordKey(scope+other); nameOf[id] != "" {
				return []string{id}
			}
		}
		found := named[name]
		if at := strings.LastIndexByte(name, '.'); len(found) == 0 && at > 0 {
			// `aws_db_instance.ledger.backup_retention_period`: a setting of a resource.
			for _, owner := range named[name[:at]] {
				for _, part := range parts[owner] {
					if nameOf[part] == name[at+1:] {
						found = append(found, part)
					}
				}
			}
		}
		// A name several have is the one beside the record, as for a rule (ADR 0191).
		if len(found) > 1 && scope != "" {
			var near []string
			for _, id := range found {
				if strings.HasPrefix(paths[id], scope) {
					near = append(near, id)
				}
			}
			if len(near) > 0 {
				found = near
			}
		}
		found = slices.Clone(found)
		sort.Strings(found)
		return slices.Compact(found)
	}
	var out []RevisitAbout
	for _, claim := range conditions {
		record := claim.SubjectIDs[0]
		if replaced[record] {
			continue
		}
		said := revisitStatement.FindStringSubmatch(claim.Statement)
		for _, name := range revisitName.FindAllStringSubmatch(said[1], -1) {
			one := RevisitAbout{ClaimID: claim.ID, Record: record, When: said[2], Name: name[1], EvidenceIDs: claim.EvidenceIDs, Targets: find(record, name[1])}
			switch count := len(one.Targets); {
			case count == 0:
				one.Reason = "nothing in the index is `" + one.Name + "`"
			case count > maxRevisitTargets:
				one.Reason, one.Targets = "`"+one.Name+"` names "+strconv.Itoa(count)+" entities of the index", nil
			}
			out = append(out, one)
		}
	}
	return out
}

// RevisitLinker says which names of the conditions of decision records are not followed, and why.
// It reads the claims the extractors wrote and no document, so an update writes what a full
// rebuild writes. What changed is no record of the index: it is worked out between two runs.
type RevisitLinker struct{}

// NewRevisitLinker returns the linker. It runs once every entity and every `supersedes` is made.
func NewRevisitLinker() pipeline.Linker { return RevisitLinker{} }

// LinkerID returns "decision-revisit".
func (RevisitLinker) LinkerID() string { return revisitLinkerID }

// Link writes one unknown for each name that is not followed.
func (RevisitLinker) Link(input pipeline.LinkInput) (core.ExtractionResult, error) {
	out := pipeline.NewRecordBuilder(revisitLinkerID, core.SourceItem{}, "")
	at := map[string]int{}
	for _, one := range RevisitAbouts(input.Records) {
		at[one.ClaimID]++
		if one.Reason != "" {
			out.Claim(one.ClaimID+"/not-followed/"+strconv.Itoa(at[one.ClaimID]), []string{one.Record},
				"The record says to look at it again about `"+one.Name+"`, which is not followed: "+one.Reason+".", pipeline.Asserted{Status: core.Unknown})
		}
	}
	return out.Result(), nil
}
