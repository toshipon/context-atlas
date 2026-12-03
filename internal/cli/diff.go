package cli

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/query"
)

// ---------------------------------------------------------------------------------------------
// diff (ADR 0109)
// ---------------------------------------------------------------------------------------------

// What a snapshot lists of one record or one evidence.
type snapshotRecord struct{ id, kind, status string }

type snapshotEvidence struct{ id, at, state string }

type listedSnapshot struct {
	records map[string]snapshotRecord
	// The values of settings the claims say (version 3, ADR 0172).
	values   map[string]query.SettingValue
	evidence map[string]snapshotEvidence
	// The evidence IDs of each record.
	cites map[string][]string
}

// readSnapshot reads the list of a snapshot of version 2, at the boundary: a file the caller named.
func readSnapshot(cwd, file string) (*listedSnapshot, *core.Failure) {
	shown := shownFile(cwd, file)
	text, err := os.ReadFile(resolve(cwd, file))
	if err != nil {
		return nil, fail("invalid_snapshot", shown+" could not be read")
	}
	parsed, err := jsonx.Parse(string(text))
	if err != nil || jsonAt(parsed, "format") != "atlas-snapshot" {
		return nil, fail("invalid_snapshot", shown+" is not a snapshot of atlas")
	}
	if version, _ := jsonAt(parsed, "version").(float64); version < snapshotListed {
		return nil, fail("invalid_snapshot", shown+" lists no records: it was written before version 2. Run \"atlas export --format snapshot\" to export it again.")
	}
	out := &listedSnapshot{records: map[string]snapshotRecord{}, values: map[string]query.SettingValue{}, evidence: map[string]snapshotEvidence{}, cites: map[string][]string{}}
	text16 := func(value any) string { s, _ := value.(string); return s }
	evidence, _ := jsonAt(parsed, "list.evidence").([]any)
	for _, entry := range evidence {
		place := text16(jsonAt(entry, "path"))
		if start, ok := jsonAt(entry, "lines.start").(float64); ok {
			place += ":" + number(int(start))
		}
		id := text16(jsonAt(entry, "id"))
		out.evidence[id] = snapshotEvidence{id: id, at: place, state: text16(jsonAt(entry, "state"))}
	}
	records, _ := jsonAt(parsed, "list.records").([]any)
	for _, entry := range records {
		id := text16(jsonAt(entry, "id"))
		out.records[id] = snapshotRecord{id: id, kind: text16(jsonAt(entry, "kind")), status: text16(jsonAt(entry, "status"))}
		// A record whose text is withheld (ADR 0099, decision 9): its hash, under its own ID.
		if hash, says := jsonAt(entry, "withheldHash").(string); says {
			out.values[id] = query.SettingValue{ClaimID: id, Setting: id, Withheld: true, Hash: hash}
		}
		if setting, says := jsonAt(entry, "setting").(string); says {
			hash := text16(jsonAt(entry, "valueHash"))
			out.values[id] = query.SettingValue{ClaimID: id, Setting: setting, Value: text16(jsonAt(entry, "value")), Withheld: hash != "", Hash: hash,
				Comment: text16(jsonAt(entry, "comment")), CommentHash: text16(jsonAt(entry, "commentHash"))}
		}
		ids, _ := jsonAt(entry, "evidenceIds").([]any)
		for _, cited := range ids {
			out.cites[id] = append(out.cites[id], text16(cited))
		}
	}
	return out, nil
}

// jsonAt reads a value of parsed JSON by a dotted path.
func jsonAt(value any, path string) any {
	start := 0
	for i := 0; i <= len(path); i++ {
		if i < len(path) && path[i] != '.' {
			continue
		}
		object, ok := value.(jsonx.Object)
		if !ok {
			return nil
		}
		value, _ = object.Get(path[start:i])
		start = i + 1
	}
	return value
}

// whereIs is where a record is: its first evidence that either snapshot places, or "".
func whereIs(id string, snapshots ...*listedSnapshot) string {
	for _, s := range snapshots {
		for _, cited := range s.cites[id] {
			for _, t := range snapshots {
				if e, ok := t.evidence[cited]; ok && e.at != "" {
					return e.at
				}
			}
		}
	}
	return ""
}

func sortedIDs[T any](m map[string]T) []string {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return jstext.Less(ids[i], ids[j]) })
	return ids
}

var diffCommand = command{
	name:       "diff",
	standalone: true,
	summary:    "Compare two snapshots: records added, removed and changed, and evidence that changed state",
	usage:      "atlas diff <snapshotA> <snapshotB>",
	options:    map[string]option{},
	run: func(in input) (*output, *core.Failure) {
		if len(in.positionals) != 2 {
			return nil, fail(usage, "diff needs two snapshots: atlas diff <snapshotA> <snapshotB>")
		}
		before, failure := readSnapshot(in.io.Cwd, in.positionals[0])
		if failure != nil {
			return nil, failure
		}
		after, failure := readSnapshot(in.io.Cwd, in.positionals[1])
		if failure != nil {
			return nil, failure
		}
		added, removed, changed := []any{}, []any{}, []any{}
		var addedText, removedText, changedText []string
		record := func(r snapshotRecord, where string) jsonx.Object {
			return jsonx.Object{{Key: "id", Value: r.id}, {Key: "kind", Value: r.kind}, {Key: "status", Value: r.status}, {Key: "at", Value: nilIfEmpty(where)}}
		}
		placed := func(where string) string {
			if where == "" {
				return ""
			}
			return "  " + where
		}
		for _, id := range sortedIDs(after.records) {
			r := after.records[id]
			old, known := before.records[id]
			where := whereIs(id, after, before)
			switch {
			case !known:
				added = append(added, record(r, where))
				addedText = append(addedText, "  + "+id+" ["+r.status+"]"+placed(where))
			case old.status != r.status:
				changed = append(changed, jsonx.Object{{Key: "id", Value: id}, {Key: "kind", Value: r.kind}, {Key: "from", Value: old.status}, {Key: "to", Value: r.status}, {Key: "at", Value: nilIfEmpty(where)}})
				changedText = append(changedText, "  ~ "+id+" "+old.status+" -> "+r.status+placed(where))
			}
		}
		// A value said differently, which keeps the ID and the status of its claim (ADR 0172).
		valueChanges := query.ValueChanges(before.values, after.values)
		var valueText []string
		for _, change := range valueChanges {
			r := after.records[change.ClaimID]
			if where := whereIs(change.ClaimID, after, before); where != "" {
				change.At = where
			}
			value := change.JSON().(jsonx.Object)
			row := jsonx.Object{{Key: "id", Value: change.ClaimID}, {Key: "kind", Value: r.kind}, {Key: "from", Value: before.records[change.ClaimID].status}, {Key: "to", Value: r.status},
				{Key: "at", Value: nilIfEmpty(change.At)}, {Key: "setting", Value: change.Setting}, {Key: "value", Value: value[3:]}}
			line := "  ~ " + change.Line()
			// The comment next to the value is what it was: its reason may be out of date (ADR 0176).
			if old, now := before.values[change.ClaimID], after.values[change.ClaimID]; old.CommentHash != "" && old.Comment == now.Comment && old.CommentHash == now.CommentHash {
				row = append(row, jsonx.Member{Key: "staleReason", Value: now.Comment})
				line += "  (the comment next to it did not change: its reason may be out of date)"
			}
			changed = append(changed, row)
			valueText = append(valueText, line)
		}
		for _, id := range sortedIDs(before.records) {
			if _, kept := after.records[id]; !kept {
				where := whereIs(id, before)
				removed = append(removed, record(before.records[id], where))
				removedText = append(removedText, "  - "+id+" ["+before.records[id].status+"]"+placed(where))
			}
		}
		evidenceChanged, evidenceAdded, evidenceRemoved := []any{}, []any{}, []any{}
		var evidenceText []string
		for _, id := range sortedIDs(after.evidence) {
			e := after.evidence[id]
			old, known := before.evidence[id]
			switch {
			case !known:
				evidenceAdded = append(evidenceAdded, jsonx.Object{{Key: "id", Value: id}, {Key: "at", Value: e.at}, {Key: "state", Value: e.state}})
			case old.state != e.state:
				evidenceChanged = append(evidenceChanged, jsonx.Object{{Key: "id", Value: id}, {Key: "at", Value: e.at}, {Key: "from", Value: old.state}, {Key: "to", Value: e.state}})
				evidenceText = append(evidenceText, "  ~ "+id+" "+old.state+" -> "+e.state+"  "+e.at)
			}
		}
		for _, id := range sortedIDs(before.evidence) {
			if _, kept := after.evidence[id]; !kept {
				evidenceRemoved = append(evidenceRemoved, jsonx.Object{{Key: "id", Value: id}, {Key: "at", Value: before.evidence[id].at}, {Key: "state", Value: before.evidence[id].state}})
			}
		}
		records := "Records: " + number(len(added)) + " added, " + number(len(removed)) + " removed, " + number(len(changedText)) + " changed status"
		if len(valueText) > 0 {
			records += ", " + number(len(valueText)) + " changed value"
		}
		text := []string{records}
		text = append(text, addedText...)
		text = append(text, removedText...)
		text = append(text, changedText...)
		text = append(text, valueText...)
		text = append(text, "Evidence: "+number(len(evidenceAdded))+" added, "+number(len(evidenceRemoved))+" removed, "+number(len(evidenceChanged))+" changed state")
		if len(evidenceText) > 0 {
			text = append(text, "Evidence that changed state:")
			text = append(text, evidenceText...)
		}
		data := jsonx.Object{
			{Key: "before", Value: shownFile(in.io.Cwd, in.positionals[0])}, {Key: "after", Value: shownFile(in.io.Cwd, in.positionals[1])},
			{Key: "records", Value: jsonx.Object{{Key: "added", Value: added}, {Key: "removed", Value: removed}, {Key: "changed", Value: changed}}},
			{Key: "evidence", Value: jsonx.Object{{Key: "added", Value: evidenceAdded}, {Key: "removed", Value: evidenceRemoved}, {Key: "changed", Value: evidenceChanged}}},
		}
		return &output{data: data, text: text}, nil
	},
}

// shownFile is a file as output names it: as the caller gave it when it is under where they are,
// by its last part otherwise.
func shownFile(cwd, given string) string {
	file := resolve(cwd, given)
	if inside, err := filepath.Rel(cwd, file); filepath.IsAbs(given) || err != nil || strings.HasPrefix(inside, "..") {
		return filepath.Base(file)
	}
	return given
}
