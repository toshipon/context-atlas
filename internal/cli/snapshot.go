package cli

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/core"
	"github.com/toshipon/context-atlas/internal/jsonx"
	"github.com/toshipon/context-atlas/internal/jstext"
	"github.com/toshipon/context-atlas/internal/pipeline"
	"github.com/toshipon/context-atlas/internal/query"
)

// writeSnapshot writes a record of an export for an audit (ADR 0077): when it was written, the
// build and the revision of the tool, the hash of the index file, how its records stand, and
// what checking every evidence hash against the sources found. With confirmedOnly, the counts
// are of the confirmed records and the IDs of what is kept are listed.
func writeSnapshot(in input, file, shown string, confirmedOnly bool) (*output, *core.Failure) {
	opened, failure := openIndex(in.project)
	if failure != nil {
		return nil, failure
	}
	if len(pipeline.ScanForSecrets(opened.index)) > 0 {
		return nil, fail("secret_detected", `The index holds a detected secret. Run "atlas index" again.`)
	}
	hash, present := hashOfIndexFile(in.project)
	if !present {
		return nil, fail("invalid_index", indexFile+" could not be read")
	}
	index, graph := opened.index, opened.graph
	if confirmedOnly {
		if opened, failure = confirmedOf(in.project, opened); failure != nil {
			return nil, failure
		}
		index, graph = opened.index, opened.graph
	}
	// What the hash of a value that is withheld is keyed with (ADR 0172).
	key, failure := snapshotKey(in)
	if failure != nil {
		return nil, failure
	}
	// The sources that need the network are not asked: an export is not authorized to.
	checked, failure := verify(index, graph, in.project.adapters, false)
	if failure != nil {
		return nil, failure
	}
	statuses := map[string]int{}
	var ids []string
	for _, record := range assertionsOf(index) {
		statuses[record.Status]++
	}
	for i := range index.Entities {
		ids = append(ids, index.Entities[i].ID)
	}
	for i := range index.Relationships {
		ids = append(ids, index.Relationships[i].ID)
	}
	for i := range index.Claims {
		ids = append(ids, index.Claims[i].ID)
	}
	names := make([]string, 0, len(statuses))
	for status := range statuses {
		names = append(names, status)
	}
	sort.Slice(names, func(i, j int) bool { return jstext.Less(names[i], names[j]) })
	byStatus := jsonx.Object{}
	for _, status := range names {
		byStatus = append(byStatus, jsonx.Member{Key: status, Value: statuses[status]})
	}
	snapshot := jsonx.Object{
		{Key: "format", Value: "atlas-snapshot"},
		{Key: "version", Value: snapshotVersion},
		{Key: "writtenAt", Value: in.io.Now()},
		{Key: "tool", Value: jsonx.Object{{Key: "name", Value: "atlas"}, {Key: "build", Value: in.io.build()}, {Key: "revision", Value: revisionOfThisProgram()}}},
		{Key: "index", Value: jsonx.Object{{Key: "file", Value: indexFile}, {Key: "sha256", Value: hash}}},
		{Key: "confirmedOnly", Value: confirmedOnly},
		{Key: "records", Value: jsonx.Object{
			{Key: "entities", Value: len(index.Entities)}, {Key: "relationships", Value: len(index.Relationships)},
			{Key: "claims", Value: len(index.Claims)}, {Key: "evidence", Value: len(index.Evidence)},
			{Key: "byStatus", Value: byStatus},
		}},
		{Key: "verification", Value: checked.JSON()},
		{Key: "list", Value: snapshotList(index, checked.states, query.SettingValues(index, graph, withholdsIn(graph), key))},
	}
	if confirmedOnly {
		sort.Slice(ids, func(i, j int) bool { return jstext.Less(ids[i], ids[j]) })
		snapshot = append(snapshot, jsonx.Member{Key: "recordIds", Value: anyStrings(ids)})
	}
	text := jsonx.Stringify(snapshot, 2) + "\n"
	if err := writeWhole(file, text); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+": the target must be a file")
	}
	return &output{
		data: jsonx.Object{
			{Key: "file", Value: shown},
			{Key: "format", Value: "snapshot"},
			{Key: "confirmedOnly", Value: confirmedOnly},
			{Key: "index", Value: hash},
			{Key: "verification", Value: checked.JSON()},
		},
		text: []string{
			"Wrote " + shown,
			"Index " + indexFile + " " + hash,
			"Evidence verified: " + number(checked.fetched) + " of " + number(len(index.Evidence)) + " (" + number(checked.stale) + " stale, " + number(checked.inaccessible) + " inaccessible)",
			"It holds counts, hashes and record IDs, and no text of your documents.",
		},
	}, nil
}

// The file next to the index that holds the key the hash of a value that is withheld is keyed
// with in a snapshot (ADR 0172). It stays in the directory of atlas, which ignores itself, and is
// never exported: two snapshots of the project compare, and nobody else can guess the value.
const snapshotKeyFile = "snapshot-key"

// snapshotKey is the key of the project, made the first time a snapshot is written.
func snapshotKey(in input) ([]byte, *core.Failure) {
	file := filepath.Join(in.project.atlasDirectory, snapshotKeyFile)
	if text, err := os.ReadFile(file); err == nil {
		if key, err := hex.DecodeString(strings.TrimSpace(string(text))); err == nil && len(key) >= 32 {
			return key, nil
		}
		return nil, fail("invalid_key", atlasDirectory+"/"+snapshotKeyFile+" is not a key. Move it away to make a new one; snapshots written with it then no longer compare by the values that are withheld.")
	}
	newKey := in.io.NewKey
	if newKey == nil {
		newKey = randomKey
	}
	made, err := newKey()
	key, decoded := hex.DecodeString(made)
	if err != nil || decoded != nil || len(key) < 32 || writeNew(file, made+"\n", 0o600) != nil {
		return nil, fail("save_failed", "Could not make "+atlasDirectory+"/"+snapshotKeyFile)
	}
	return key, nil
}

// A snapshot of version 2 lists its records and its evidence (ADR 0109); of version 3, also the
// value each claim says of a setting, or the hash of a value that is withheld (ADR 0172).
const snapshotVersion = 3

// The oldest version that lists records, which diff reads.
const snapshotListed = 2

// snapshotList is every record of an index with its kind, status and evidence, and every evidence
// with where it is and what checking it found; no name, statement or quote (ADR 0109). A claim
// that says the value of a setting has the setting and the value, or the hash of the lines of a
// value that is withheld, never the value (ADR 0172).
func snapshotList(index *core.Index, states map[string]string, values map[string]query.SettingValue) jsonx.Object {
	type listed struct {
		id, kind, status string
		evidence         []string
	}
	var records []listed
	for i := range index.Entities {
		records = append(records, listed{index.Entities[i].ID, "entity", index.Entities[i].Status, index.Entities[i].EvidenceIDs})
	}
	for i := range index.Relationships {
		records = append(records, listed{index.Relationships[i].ID, "relationship", index.Relationships[i].Status, index.Relationships[i].EvidenceIDs})
	}
	for i := range index.Claims {
		records = append(records, listed{index.Claims[i].ID, "claim", index.Claims[i].Status, index.Claims[i].EvidenceIDs})
	}
	sort.Slice(records, func(i, j int) bool { return jstext.Less(records[i].id, records[j].id) })
	recordList := make([]any, len(records))
	for i, record := range records {
		ids := append([]string{}, record.evidence...)
		listed := jsonx.Object{{Key: "id", Value: record.id}, {Key: "kind", Value: record.kind}, {Key: "status", Value: record.status}, {Key: "evidenceIds", Value: anyStrings(ids)}}
		if value, says := values[record.id]; says {
			listed = append(listed, jsonx.Member{Key: "setting", Value: value.Setting})
			if value.Withheld {
				listed = append(listed, jsonx.Member{Key: "valueHash", Value: value.Hash})
			} else {
				listed = append(listed, jsonx.Member{Key: "value", Value: value.Value})
			}
			if value.Comment != "" {
				listed = append(listed, jsonx.Member{Key: "comment", Value: value.Comment}, jsonx.Member{Key: "commentHash", Value: value.CommentHash})
			}
		}
		recordList[i] = listed
	}
	evidence := make([]*core.Evidence, len(index.Evidence))
	for i := range index.Evidence {
		evidence[i] = &index.Evidence[i]
	}
	sort.Slice(evidence, func(i, j int) bool { return jstext.Less(evidence[i].ID, evidence[j].ID) })
	evidenceList := make([]any, len(evidence))
	for i, record := range evidence {
		var lines any
		if record.Locator.Lines != nil {
			lines = jsonx.Object{{Key: "start", Value: record.Locator.Lines.Start}, {Key: "end", Value: record.Locator.Lines.End}}
		}
		state := states[record.ID]
		if state == "" {
			state = "inaccessible"
		}
		evidenceList[i] = jsonx.Object{{Key: "id", Value: record.ID}, {Key: "sourceId", Value: record.Locator.SourceID}, {Key: "path", Value: record.Locator.Path}, {Key: "lines", Value: lines}, {Key: "state", Value: state}}
	}
	return jsonx.Object{{Key: "records", Value: recordList}, {Key: "evidence", Value: evidenceList}}
}

// revisionOfThisProgram is the commit the binary was built from, as Go recorded it, with
// "-modified" when the tree had changes; "unknown" when it recorded none.
func revisionOfThisProgram() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	revision, modified := "", false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return "unknown"
	}
	if modified {
		revision += "-modified"
	}
	return revision
}
