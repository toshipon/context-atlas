package terraform

import (
	"regexp"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/pipeline"
)

// A variable file (`*.tfvars`) sets the variables of a root module: one assignment a line, or
// an object with entries. It is where the values of one environment are, and also where a
// credential is most likely to be written down. So it is read in two steps.
//
// On its own, a variable file gives configuration entities and no value: each assignment, and
// each entry of an object, with its lines. Whether a value may be stated depends on how the
// variable is declared, which another document says, so a pass over the whole project states
// the values (linker.go).

// assignmentID is the ID of what a variable file sets at a path in it.
func assignmentID(file, path string) string {
	return "config:" + pipeline.RecordKey(file+"/"+path)
}

// assignments records what a variable file sets, without any value.
func (r *reading) assignments(nodes []Node) {
	for _, assignment := range nodes {
		if assignment.IsBlock {
			continue
		}
		top := r.assignment(assignment, assignment.Name)
		whole := r.records.Evidence(linesOf(assignment), pipeline.SafeText(assignment.Name+" in "+r.path, 300))
		var nested func(parent Node, path string)
		nested = func(parent Node, path string) {
			for _, entry := range parent.Entries {
				inner := path + "." + entry.Name
				r.records.Relationship("part_of", r.assignment(entry, inner), top, stated(whole))
				nested(entry, inner)
			}
		}
		nested(assignment, assignment.Name)
	}
}

// assignment records one assignment or entry as a configuration entity and returns its ID.
func (r *reading) assignment(node Node, path string) string {
	id := assignmentID(r.path, path)
	evidence := r.records.Evidence(linesOf(node), pipeline.SafeText(path+" in "+r.path, 300))
	r.records.Entity(id, "configuration", pipeline.SafeText(path, 200),
		pipeline.SafeText(path+" as set in "+r.path+".", 500), pipeline.SafeText(path, 500), stated(evidence))
	return id
}

// What reads like an assignment in a comment: a name, and `=` that is not a comparison.
var assignedInComment = regexp.MustCompile(`(?:^|[^\w.-])([A-Za-z_][\w-]*)\s*=(?:[^=>]|$)`)

// assigned states what a variable file sets at a path, and under it, and what the comments
// next to it say. why, when it is not empty, is why nothing of this assignment is repeated: it
// then stands in place of every value. Otherwise a value is stated or withheld by the rule for
// any value, under the whole of its path.
//
// A comment in a variable file is often an assignment that was left there. mayState says
// whether what a variable of a name is set to may be stated; a comment that assigns a name of
// which that is not so is located and not repeated.
func (r *reading) assigned(node Node, path, why string, mayState func(name string) bool) {
	id := assignmentID(r.path, path)
	evidence := r.records.Evidence(linesOf(node), pipeline.SafeText(path+" in "+r.path, 300))
	value, withheld := statedValue(node, path)
	statement := path + " is " + value + " in " + pipeline.SafeText(r.path, 300) + "."
	switch {
	case why != "":
		statement = path + " is set in " + pipeline.SafeText(r.path, 300) + " to " + why
	case withheld:
		statement = path + " is set in " + pipeline.SafeText(r.path, 300) + " to " + value
	}
	r.records.Claim("claim:"+id+"/value", []string{id}, pipeline.SafeText(statement, 1000), stated(evidence))
	guarded := why != "" || maySayASecret(path, node)
	for _, comment := range node.Comments {
		for _, assignment := range assignedInComment.FindAllStringSubmatch(comment.Text, -1) {
			guarded = guarded || !mayState(assignment[1])
		}
	}
	r.remark(id, "", path+" in "+r.path, node, guarded)
	for _, entry := range node.Entries {
		r.assigned(entry, path+"."+entry.Name, why, mayState)
	}
}

// IsVariableFile says whether a path is a variable file of Terraform.
func IsVariableFile(path string) bool { return isVariableFile(path) }

// Withholds says whether a claim stands in place of what the lines it cites hold: a value that
// is not stated because it may be a secret (a variable or an output declared sensitive, a name
// that suggests a secret, a value of a variable file or an argument of a module call whose
// variable is sensitive or not known), or a comment that is not repeated. The text behind its
// evidence is then not to be quoted either, or quoting would say what the claim withholds (ADR
// 0095, ADR 0099). path is the document the claim cites. Of a variable file, a value that is
// stated says "<path> is <value> in <file>."; every other way says "is set in".
func Withholds(claim core.Claim, path string) bool {
	for _, text := range withholding {
		if strings.HasSuffix(claim.Statement, text) {
			return true
		}
	}
	return isVariableFile(path) && strings.HasSuffix(claim.ID, "/value") && strings.Contains(claim.Statement, " is set in ")
}

// What ends the statement of a claim that withholds.
var withholding = []string{
	commentNotRepeated, sensitiveDefaultText, sensitiveOutputText, withheldForName,
	setSensitive, setUntold, setUndeclared, argumentSensitive, argumentUndeclared,
}
