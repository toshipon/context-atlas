package query

import (
	"github.com/toshipon/context-atlas/internal/jsonx"
)

// The kinds of a change that may touch a condition to look at a decision again (ADR 0192).
const (
	RevisitValue    = "value"    // what is recorded of it has another value
	RevisitLines    = "lines"    // its lines are others
	RevisitReplaced = "replaced" // it is a decision another record supersedes now
	RevisitGone     = "gone"     // nothing in the index has the name any more
	RevisitSource   = "source"   // its document changed since the index was built
)

// Revisit is a change to what a condition of a decision record hangs on (ADR 0192). It says what
// changed and never that the condition is met: the condition is prose, and a person reads it.
type Revisit struct {
	// The claim of the condition and the name it gives.
	ClaimID, About, Kind string
	// Of a value: the setting, where it is and what it was and is. An empty From is a value that
	// was not there, an empty To one that is not there now. Of a replaced decision, To is the
	// record that took its place.
	At, Setting, From, To string
	Withheld              bool
	// What a later run finds the change by again: the entity, the claim of the value, and a hash
	// of the lines it had before. They are of the state of the run and are not shown.
	Target, Part, Mark string
}

// JSON returns the change as a reader is given it.
func (r Revisit) JSON() jsonx.Object {
	out := jsonx.Object{{Key: "claimId", Value: r.ClaimID}, {Key: "about", Value: r.About}, {Key: "kind", Value: r.Kind}}
	for _, one := range [][2]string{{"at", r.At}, {"setting", r.Setting}, {"from", r.From}, {"to", r.To}} {
		if one[1] != "" {
			out = append(out, jsonx.Member{Key: one[0], Value: one[1]})
		}
	}
	if r.Withheld {
		out = append(out, jsonx.Member{Key: "withheld", Value: true})
	}
	return out
}

// StateJSON returns the change as the state of the run keeps it.
func (r Revisit) StateJSON() jsonx.Object {
	return append(r.JSON(), jsonx.Member{Key: "target", Value: r.Target}, jsonx.Member{Key: "part", Value: r.Part}, jsonx.Member{Key: "mark", Value: r.Mark})
}

// RevisitsOf reads changes from their JSON, at a boundary: the state of the last run.
func RevisitsOf(value any) []Revisit {
	listed, _ := value.([]any)
	var out []Revisit
	for _, item := range listed {
		object, ok := item.(jsonx.Object)
		if !ok {
			continue
		}
		text := func(key string) string {
			found, _ := object.Get(key)
			said, _ := found.(string)
			return said
		}
		withheld, _ := object.Get("withheld")
		out = append(out, Revisit{ClaimID: text("claimId"), About: text("about"), Kind: text("kind"), At: text("at"), Setting: text("setting"),
			From: text("from"), To: text("to"), Withheld: withheld == true, Target: text("target"), Part: text("part"), Mark: text("mark")})
	}
	return out
}

// Line is the change as a line says it.
func (r Revisit) Line() string {
	about := "`" + r.About + "`"
	switch {
	case r.Kind == RevisitGone:
		return about + ": nothing in the index has this name any more"
	case r.Kind == RevisitReplaced:
		return about + ": replaced by " + r.To
	case r.Kind == RevisitLines:
		return about + ": its lines changed (" + r.At + ")"
	case r.Kind == RevisitSource:
		return about + ": its document changed since the index was built (" + r.At + ")"
	case r.Withheld:
		return about + ": " + r.Setting + " changed; its value is not shown (" + r.At + ")"
	case r.From == "":
		return about + ": " + r.Setting + " was not set, is " + r.To + " now (" + r.At + ")"
	case r.To == "":
		return about + ": " + r.Setting + " was " + r.From + ", is not set now"
	}
	return about + ": " + r.Setting + " " + r.From + " → " + r.To + " (" + r.At + ")"
}

// StatedValue is the value a confirmed statement of a setting or of a constant states.
func StatedValue(statement string) (string, bool) {
	if found := valueStated.FindStringSubmatch(statement); found != nil {
		return found[1], true
	}
	return "", false
}
