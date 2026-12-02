package query

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"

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
}

// ValueChange is a value of a setting that changed between two indexes or two snapshots.
type ValueChange struct {
	ClaimID, At, Setting string
	From, To             string
	Withheld             bool
}

// The value a statement of a setting states: `4` of "app_replicas is 4 in
// infra/envs/prod/terraform.tfvars." and `false` of "var.enable_overseer defaults to false.".
var valueStated = regexp.MustCompile(`^\S+ (?:is|defaults to) (.+?)(?: in \S+)?\.$`)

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
		withheld := withholds != nil && withholds(claim)
		stated := valueStated.FindStringSubmatch(claim.Statement)
		if stated == nil && !withheld {
			continue
		}
		digest := hmac.New(sha256.New, key)
		at := ""
		for _, id := range claim.EvidenceIDs {
			digest.Write([]byte(hashes[id] + "\n"))
			if at == "" {
				at = places[id]
			}
		}
		value := SettingValue{ClaimID: claim.ID, At: at, Setting: subject.Name, Withheld: withheld, Hash: "hmac-sha256:" + hex.EncodeToString(digest.Sum(nil))}
		if !withheld {
			value.Value = stated[1]
		}
		out[claim.ID] = value
	}
	return out
}

// ValueChanges are the values of settings that changed from before to after, by claim, in the
// order of their IDs: a value said differently, or, when either withholds it, lines that hash
// differently. A value whose claim is new or gone is a record added or removed, not a change.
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
			if old.Hash != now.Hash {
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
