package query

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
)

// SettingValue is what a claim says of the value of a setting (ADR 0172): the setting, where the
// line is, and the value as the claim says it. A value that is withheld (ADR 0099) is not kept;
// a keyed hash of the lines that hold it stands for it, so that a change is seen and not said,
// and the value cannot be guessed from it by whoever lacks the key.
type SettingValue struct {
	ClaimID, At, Setting string
	Value                string
	Withheld             bool
	Hash                 string
	// The claim of the comment next to the value, if any, and a keyed hash of its lines: two
	// snapshots tell by it that the comment did not change while the value did (the eighth
	// interviews), and nothing of what it says.
	Comment, CommentHash string
}

// RedactedMarker is what the scan of the pipeline writes in place of a secret it knows.
const RedactedMarker = "[redacted]"

// ValueChange is a value of a setting that changed between two indexes or two snapshots.
type ValueChange struct {
	ClaimID, At, Setting string
	From, To             string
	Withheld             bool
}

// The value a statement of a setting states: `4` of "app_replicas is 4 in
// infra/envs/prod/terraform.tfvars." and `false` of "var.enable_overseer defaults to false.".
var valueStated = regexp.MustCompile(`^\S+ (?:is|defaults to) (.+?)(?: in \S+)?\.$`)

// KeyedHash is the hash of the lines of some evidence, keyed (HMAC-SHA-256), so that two of them
// tell that the lines changed and neither tells what they are. Empty when one of them has no hash,
// because a secret was detected in its lines (ADR 0189): whether they changed cannot be told.
func KeyedHash(key []byte, hashes map[string]string, evidenceIDs []string) string {
	digest := hmac.New(sha256.New, key)
	for _, id := range evidenceIDs {
		if hashes[id] == "" {
			return ""
		}
		digest.Write([]byte(hashes[id] + "\n"))
	}
	return "hmac-sha256:" + hex.EncodeToString(digest.Sum(nil))
}

// SettingValues are the values the claims of an index say of its settings, by claim: a claim
// about a configuration whose statement states a value, or that stands for a value that is
// withheld. withholds says whether a claim stands in place of a value its lines hold; key is what
// the hash of the lines of a value is keyed with (HMAC-SHA-256).
func SettingValues(index *core.Index, graph *core.Graph, withholds func(*core.Claim) bool, key []byte) map[string]SettingValue {
	hashes := map[string]string{}
	places := map[string]string{}
	for i := range index.Evidence {
		evidence := &index.Evidence[i]
		hashes[evidence.ID] = evidence.ContentHash
		place := evidence.Locator.Path
		if evidence.Locator.Lines != nil {
			place += ":" + strconv.Itoa(evidence.Locator.Lines.Start)
		}
		places[evidence.ID] = place
	}
	out := map[string]SettingValue{}
	for i := range index.Claims {
		claim := &index.Claims[i]
		if len(claim.SubjectIDs) == 0 || claim.Status != core.ConfirmedFact {
			continue
		}
		subject := graph.Entity(claim.SubjectIDs[0])
		if subject == nil || graph.CoreTypeOf(subject.Type) != "configuration" {
			continue
		}
		stated := valueStated.FindStringSubmatch(claim.Statement)
		// A value the scan redacted in place is withheld as well: it says the same marker whatever
		// it held, so only the hash of its lines tells a change (ADR 0099, decision 8).
		withheld := withholds != nil && withholds(claim) || stated != nil && strings.Contains(stated[1], RedactedMarker)
		if stated == nil && !withheld {
			continue
		}
		at := ""
		for _, id := range claim.EvidenceIDs {
			if at == "" {
				at = places[id]
			}
		}
		value := SettingValue{ClaimID: claim.ID, At: at, Setting: subject.Name, Withheld: withheld, Hash: KeyedHash(key, hashes, claim.EvidenceIDs)}
		for _, comment := range graph.ClaimsAbout(subject.ID) {
			if !strings.HasPrefix(comment.Statement, core.CommentOpening) {
				continue
			}
			value.Comment, value.CommentHash = comment.ID, KeyedHash(key, hashes, comment.EvidenceIDs)
			break
		}
		if !withheld {
			value.Value = stated[1]
		}
		out[claim.ID] = value
	}
	return out
}

// ValueChanges are the values of settings that changed from before to after, by claim, in the
// order of their IDs: a value said differently, or, when either withholds it, lines that hash
// differently. Of lines one side has no hash of nothing is said (KeyedHash). A value whose claim is new or gone is a record added or removed, not a change.
func ValueChanges(before, after map[string]SettingValue) []ValueChange {
	var ids []string
	for id := range after {
		if _, known := before[id]; known {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, jstext.Compare)
	var out []ValueChange
	for _, id := range ids {
		old, now := before[id], after[id]
		switch {
		case old.Withheld || now.Withheld:
			if old.Hash != now.Hash && old.Hash != "" && now.Hash != "" {
				out = append(out, ValueChange{ClaimID: id, At: now.At, Setting: now.Setting, Withheld: true})
			}
		case old.Value != now.Value:
			out = append(out, ValueChange{ClaimID: id, At: now.At, Setting: now.Setting, From: old.Value, To: now.Value})
		}
	}
	return out
}

// JSON returns the change as a JSON object; a value that is withheld is said to have changed
// and is not said.
func (c ValueChange) JSON() any {
	out := jsonx.Object{{Key: "claimId", Value: c.ClaimID}, {Key: "at", Value: c.At}, {Key: "setting", Value: c.Setting}}
	if c.Withheld {
		return append(out, jsonx.Member{Key: "withheld", Value: true})
	}
	return append(out, jsonx.Member{Key: "from", Value: c.From}, jsonx.Member{Key: "to", Value: c.To})
}

// Line is the change as a line says it: `infra/envs/prod/terraform.tfvars:4 app_replicas 4 → 6`,
// or that it changed and is withheld.
func (c ValueChange) Line() string {
	if c.Withheld {
		return c.At + " " + c.Setting + " changed (the value is withheld)"
	}
	return c.At + " " + c.Setting + " " + c.From + " → " + c.To
}

// ValueChangesOf reads changes from their JSON, at a boundary: the state of the last run.
func ValueChangesOf(value any) []ValueChange {
	listed, _ := value.([]any)
	var out []ValueChange
	text := func(object jsonx.Object, key string) string {
		found, _ := object.Get(key)
		s, _ := found.(string)
		return s
	}
	for _, item := range listed {
		object, ok := item.(jsonx.Object)
		if !ok {
			continue
		}
		withheld, _ := object.Get("withheld")
		out = append(out, ValueChange{ClaimID: text(object, "claimId"), At: text(object, "at"), Setting: text(object, "setting"),
			From: text(object, "from"), To: text(object, "to"), Withheld: withheld == true})
	}
	return out
}

// StaleReasons are the reasons that may be out of date after a run (ADR 0176): a comment next to
// a value that changed while the comment did not, each with the value it was written next to
// (From) and the value now (To), keyed by the claim of the comment (ClaimID). One found by an
// earlier run is kept while its comment is unchanged and the value is not what it was again; a
// value that is withheld is never said. previous are those of the run before, changes the values
// this run changed, before and after the indexes on either side of it.
func StaleReasons(previous, changes []ValueChange, before, after *core.Index) []ValueChange {
	if before == nil || after == nil {
		return nil
	}
	said := func(index *core.Index) (map[string]*core.Claim, map[string][]*core.Claim) {
		claims, about := map[string]*core.Claim{}, map[string][]*core.Claim{}
		for i := range index.Claims {
			claim := &index.Claims[i]
			claims[claim.ID] = claim
			for _, subject := range claim.SubjectIDs {
				about[subject] = append(about[subject], claim)
			}
		}
		return claims, about
	}
	old, _ := said(before)
	now, about := said(after)
	unchanged := func(id string) bool {
		return now[id] != nil && old[id] != nil && now[id].Statement == old[id].Statement
	}
	valueOf := func(subject string) (string, bool) {
		for _, claim := range about[subject] {
			if found := valueStated.FindStringSubmatch(claim.Statement); claim.Status == core.ConfirmedFact && found != nil {
				return found[1], true
			}
		}
		return "", false
	}
	out := []ValueChange{}
	// The value each comment found stale was written next to: a change back to it is the value
	// going back, not a new reason out of date (the eighth interviews).
	writtenNext := map[string]string{}
	for _, stale := range previous {
		writtenNext[stale.ClaimID] = stale.From
	}
	for _, stale := range previous {
		comment := now[stale.ClaimID]
		if !unchanged(stale.ClaimID) || len(comment.SubjectIDs) == 0 {
			continue
		}
		if value, ok := valueOf(comment.SubjectIDs[0]); ok && value != stale.From {
			out = append(out, ValueChange{ClaimID: stale.ClaimID, At: stale.At, Setting: stale.Setting, From: stale.From, To: value})
		}
	}
	for _, change := range changes {
		value := now[change.ClaimID]
		if change.Withheld || value == nil || len(value.SubjectIDs) == 0 {
			continue
		}
		for _, comment := range about[value.SubjectIDs[0]] {
			if from, wasStale := writtenNext[comment.ID]; wasStale && from == change.To {
				continue
			}
			if strings.HasPrefix(comment.Statement, core.CommentOpening) && unchanged(comment.ID) &&
				!slices.ContainsFunc(out, func(stale ValueChange) bool { return stale.ClaimID == comment.ID }) {
				out = append(out, ValueChange{ClaimID: comment.ID, At: change.At, Setting: change.Setting, From: change.From, To: change.To})
			}
		}
	}
	return out
}

// StaleJSON returns a reason that may be out of date as a JSON object: the claim of the reason,
// the setting, the value it was written next to and the value now.
func (c ValueChange) StaleJSON() any {
	return jsonx.Object{{Key: "claimId", Value: c.ClaimID}, {Key: "setting", Value: c.Setting}, {Key: "from", Value: c.From}, {Key: "to", Value: c.To}}
}

// The words a comment says a flag is on or off with, in English and in Japanese.
var (
	saysOn  = jstext.MustCompile(`(?:^|[^a-z])(?:on|enabled?|enables|true)(?:$|[^a-z])|オン|有効`, "i")
	saysOff = jstext.MustCompile(`(?:^|[^a-z])(?:off|disabled?|disables|false)(?:$|[^a-z])|オフ|無効`, "i")
	// What says a flag must be on, and what says it need not be (the ninth interviews).
	saysNeeded    = jstext.MustCompile(`(?:^|[^a-z])(?:required|requires|must|mandatory|needed)(?:$|[^a-z])|必須|必要`, "i")
	saysNotNeeded = jstext.MustCompile(`(?:^|[^a-z])(?:not|no longer|never) (?:required|needed|mandatory)(?:$|[^a-z])|unnecessary|不要|必要(?:ない|なし|ありません|では)`, "i")
)

// CommentsAtOdds are the comments next to a flag that say it is on where its value is false, or
// off where it is true (the eighth interviews): each with what the comment says (From) and the
// value (To), keyed by the claim of the comment. A comment that says both, or neither, is not one.
// It is read from the words of the comment, so a reader is told to check it, never that it is
// wrong.
func CommentsAtOdds(index *core.Index, graph *core.Graph) []ValueChange {
	odds, _ := CommentsOnFlags(index, graph)
	return odds
}

// CommentsOnFlags are the comments at odds with the flag they are next to (CommentsAtOdds), and
// how many comments next to a flag read as neither on nor off, or as both, and were not read (the
// ninth interviews). A comment that says a flag is required, or must be kept, says it is on; one
// that says it is not required says it is off.
func CommentsOnFlags(index *core.Index, graph *core.Graph) ([]ValueChange, int) {
	out, unread := []ValueChange{}, 0
	for i := range index.Claims {
		comment := &index.Claims[i]
		text, isComment := strings.CutPrefix(comment.Statement, core.CommentOpening)
		at := strings.Index(text, " says: ")
		if !isComment || at < 0 || len(comment.SubjectIDs) == 0 {
			continue
		}
		text = text[at+len(" says: "):]
		subject := graph.Entity(comment.SubjectIDs[0])
		if subject == nil {
			continue
		}
		value := ""
		for _, claim := range graph.ClaimsAbout(subject.ID) {
			found := valueStated.FindStringSubmatch(claim.Statement)
			if claim.Status == core.ConfirmedFact && found != nil && (found[1] == "true" || found[1] == "false") {
				value = found[1]
				break
			}
		}
		if value == "" {
			continue
		}
		notNeeded := saysNotNeeded.MatchString(text)
		on := saysOn.MatchString(text) || (saysNeeded.MatchString(text) && !notNeeded)
		off := saysOff.MatchString(text) || notNeeded
		if on == off {
			unread++
			continue
		}
		if said := map[bool]string{true: "true", false: "false"}[on]; said != value {
			out = append(out, ValueChange{ClaimID: comment.ID, Setting: subject.Name, From: said, To: value})
		}
	}
	return out, unread
}
