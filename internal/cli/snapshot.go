package cli

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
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
	checked, failure := verify(index, graph, in.project.adapters, false, true)
	if failure != nil {
		return nil, failure
	}
	// Of lines with a secret the index holds no hash. The keyed hash that tells by a later snapshot
	// that they changed is made of them as they were read now (ADR 0172, ADR 0189).
	hashed := *index
	hashed.Evidence = slices.Clone(index.Evidence)
	for i := range hashed.Evidence {
		if now, read := checked.hashes[hashed.Evidence[i].ID]; read {
			hashed.Evidence[i].ContentHash = now
		}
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
		{Key: "list", Value: snapshotList(index, checked.states, withheldValues(&hashed, query.SettingValues(&hashed, graph, withholdsIn(graph), key), checked.held, key))},
	}
	if confirmedOnly {
		sort.Slice(ids, func(i, j int) bool { return jstext.Less(ids[i], ids[j]) })
		snapshot = append(snapshot, jsonx.Member{Key: "recordIds", Value: anyStrings(ids)})
	}
	text := jsonx.Stringify(snapshot, 2) + "\n"
	if err := writeWhole(file, text); err != nil {
		return nil, fail("write_failed", "Could not write "+shown+": the target must be a file")
	}
	said := []string{
		"Wrote " + shown,
		"Index " + indexFile + " " + hash,
		"Evidence verified: " + number(checked.fetched) + " of " + number(len(index.Evidence)) + " (" + number(checked.stale) + " stale, " + number(checked.inaccessible) + " inaccessible)",
	}
	if checked.unverifiable > 0 {
		said = append(said, unverifiableLine(checked.unverifiable))
	}
	return &output{
		data: jsonx.Object{
			{Key: "file", Value: shown},
			{Key: "format", Value: "snapshot"},
			{Key: "confirmedOnly", Value: confirmedOnly},
			{Key: "index", Value: hash},
			{Key: "verification", Value: checked.JSON()},
		},
		text: append(said, "It holds counts, hashes and record IDs, and no text of your documents."),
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
		if value, says := values[record.id]; says && value.Withheld && value.Hash == "" {
			// Its lines could not be read, and the index holds no hash of them: nothing to compare.
		} else if says && value.Setting == "" {
			// A record whose text was withheld: its hash alone (ADR 0099, decision 9).
			listed = append(listed, jsonx.Member{Key: "withheldHash", Value: value.Hash})
		} else if says {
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

// withheldValues are values, the values of settings and the records whose text is withheld where
// the index was written or where it would be quoted (ADR 0099, decision 9), each with a keyed hash of
// the lines it rests on and no setting: a statement or a description the scan wrote whole or
// redacted in place, and the first record, by ID, of each evidence whose text holds a line that is
// never quoted that no other record of them stands for. Two snapshots tell by them that such a value
// changed, and never what it was.
func withheldValues(index *core.Index, values map[string]query.SettingValue, held map[string]bool, key []byte) map[string]query.SettingValue {
	hashes := map[string]string{}
	locators := map[string]core.Locator{}
	for i := range index.Evidence {
		hashes[index.Evidence[i].ID] = index.Evidence[i].ContentHash
		locators[index.Evidence[i].ID] = index.Evidence[i].Locator
	}
	covered := map[string]bool{}
	// Evidence is stood for when its lines meet the lines of evidence a record listed stands on: a
	// block and the line of it a claim cites change together.
	coveredLines := func(id string) bool {
		at := locators[id]
		for other := range covered {
			there := locators[other]
			if there.SourceID == at.SourceID && there.Path == at.Path && there.Lines != nil && at.Lines != nil &&
				there.Lines.Start <= at.Lines.End && at.Lines.Start <= there.Lines.End {
				return true
			}
		}
		return false
	}
	for _, value := range values {
		claim := value.ClaimID
		for i := range index.Claims {
			if index.Claims[i].ID == claim {
				for _, id := range index.Claims[i].EvidenceIDs {
					covered[id] = true
				}
			}
		}
	}
	type record struct {
		id       string
		texts    []string
		evidence []string
	}
	var records []record
	for i := range index.Entities {
		e := &index.Entities[i]
		records = append(records, record{e.ID, []string{e.Name, e.Description}, e.EvidenceIDs})
	}
	for i := range index.Claims {
		c := &index.Claims[i]
		records = append(records, record{c.ID, []string{c.Statement}, c.EvidenceIDs})
	}
	for i := range index.Relationships {
		r := &index.Relationships[i]
		records = append(records, record{r.ID, nil, r.EvidenceIDs})
	}
	sort.Slice(records, func(i, j int) bool { return jstext.Less(records[i].id, records[j].id) })
	add := func(r record) {
		for _, id := range r.evidence {
			covered[id] = true
		}
		values[r.id] = query.SettingValue{ClaimID: r.id, Withheld: true, Hash: query.KeyedHash(key, hashes, r.evidence)}
	}
	for _, r := range records {
		if _, says := values[r.id]; !says && slices.ContainsFunc(r.texts, pipeline.WithheldInIndex) {
			add(r)
		}
	}
	for _, r := range records {
		if _, says := values[r.id]; says {
			continue
		}
		if slices.ContainsFunc(r.evidence, func(id string) bool { return held[id] && !covered[id] && !coveredLines(id) }) {
			add(r)
		}
	}
	return values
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
