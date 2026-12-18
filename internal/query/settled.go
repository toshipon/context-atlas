package query

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/toshipon/context-atlas/internal/jstext"
)

// What is settled and which settled records no live record reaches (ADR 0190). These functions
// read no index and no graph: they are handed what they judge, and fold.go hands it to them.

// Standing is what a record is to the fold.
type Standing int

const (
	// Neither live nor settled: a file, a resource, a requirement. Never folded, and nothing
	// spreads through it.
	Neither Standing = iota
	// Holds now: a decision nothing supersedes, an issue or a change that is still open.
	Live
	// Done with: a decision another supersedes, an issue or a change that is closed.
	Settled
	// Drawn only from the document of a settled record (the headings of a replaced ADR): it is
	// settled with that record and in use with it.
	PartOfSettled
)

// settledStates are the states a tracker records of an item that is done with, lower-cased.
var settledStates = map[string]bool{
	"closed": true, "done": true, "merged": true, "resolved": true, "fixed": true,
	"completed": true, "complete": true, "rejected": true, "declined": true, "abandoned": true,
	"won't do": true, "wontfix": true, "cancelled": true, "canceled": true, "duplicate": true,
	"完了": true, "解決済み": true, "クローズ": true, "却下": true, "取り下げ": true,
}

// foldableKinds says which core types can be live or settled; any other is Neither.
var foldableKinds = map[string]bool{"decision": true, "issue": true, "tracker:change": true}

// StandingOf says what a record of a kind is: a decision by whether another supersedes it, an
// issue or a change by the state its tracker records. A decision is never settled by its state:
// only a replacement ends it.
func StandingOf(kind string, superseded bool, state string) Standing {
	if !foldableKinds[kind] {
		return Neither
	}
	if kind == "decision" {
		if superseded {
			return Settled
		}
		return Live
	}
	if settledStates[jstext.ToLower(strings.TrimSpace(state))] {
		return Settled
	}
	return Live
}

// FoldRecord is a record as the fold sees it.
type FoldRecord struct {
	ID       string
	Standing Standing
	// Of a Part: the settled record whose document it is drawn from.
	Of string
}

// FoldEdge is an edge of the index as the fold sees it.
type FoldEdge struct{ From, To, Type string }

// unitOf is the settled record a record stands for: itself, or the record it is a part of.
func unitOf(records map[string]FoldRecord, id string) (string, bool) {
	record, ok := records[id]
	if !ok {
		return "", false
	}
	switch record.Standing {
	case Settled:
		return id, true
	case PartOfSettled:
		if owner, ok := records[record.Of]; ok && owner.Standing == Settled {
			return record.Of, true
		}
	}
	return "", false
}

// UnusedSettled returns the settled records, and their parts, that no live record reaches. A
// live record reaches a settled one it has an edge to, or to a part of; a settled record in use
// reaches the same way, and so on. An edge from a settled record to a live one puts nothing in
// use, and `supersedes` never does, nor another edge beside it from the same record to the
// same one: that is how a record came to be settled.
func UnusedSettled(records []FoldRecord, edges []FoldEdge) map[string]bool {
	byID := make(map[string]FoldRecord, len(records))
	for _, record := range records {
		byID[record.ID] = record
	}
	// A record that supersedes another names it where it says so: that mention is the
	// replacement, not a use.
	replaces := map[[2]string]bool{}
	for _, edge := range edges {
		if edge.Type == "supersedes" {
			replaces[[2]string{edge.From, edge.To}] = true
		}
	}
	// What each live record or settled unit has an edge to, by unit.
	next := map[string][]string{}
	for _, edge := range edges {
		if edge.Type == "supersedes" || replaces[[2]string{edge.From, edge.To}] {
			continue
		}
		to, ok := unitOf(byID, edge.To)
		if !ok {
			continue
		}
		from := ""
		if record, ok := byID[edge.From]; ok && record.Standing == Live {
			from = edge.From
		} else if unit, ok := unitOf(byID, edge.From); ok {
			from = unit
		}
		if from != "" && from != to {
			next[from] = append(next[from], to)
		}
	}
	inUse := map[string]bool{}
	var queue []string
	for _, record := range records {
		if record.Standing == Live {
			queue = append(queue, record.ID)
		}
	}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, to := range next[at] {
			if !inUse[to] {
				inUse[to] = true
				queue = append(queue, to)
			}
		}
	}
	out := map[string]bool{}
	for _, record := range records {
		if unit, ok := unitOf(byID, record.ID); ok && !inUse[unit] {
			out[record.ID] = true
		}
	}
	return out
}

// FoldGroups returns the unused records joined by an edge of the index into groups, a part
// always with its record. Each group is sorted, and the groups are in the order of their first
// IDs.
func FoldGroups(records []FoldRecord, unused map[string]bool, edges []FoldEdge) [][]string {
	parent := map[string]string{}
	var find func(string) string
	find = func(id string) string {
		if parent[id] == id {
			return id
		}
		root := find(parent[id])
		parent[id] = root
		return root
	}
	join := func(a, b string) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		// The smaller ID is the root, so the result does not depend on the order of the input.
		if rb < ra {
			ra, rb = rb, ra
		}
		parent[rb] = ra
	}
	for id := range unused {
		parent[id] = id
	}
	for _, record := range records {
		if record.Standing == PartOfSettled && unused[record.ID] && unused[record.Of] {
			join(record.ID, record.Of)
		}
	}
	for _, edge := range edges {
		if unused[edge.From] && unused[edge.To] {
			join(edge.From, edge.To)
		}
	}
	byRoot := map[string][]string{}
	for id := range unused {
		root := find(id)
		byRoot[root] = append(byRoot[root], id)
	}
	out := make([][]string, 0, len(byRoot))
	for _, group := range byRoot {
		sort.Strings(group)
		out = append(out, group)
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// SignedMember is what the signature of a group is taken over, of one member: what it is, and
// the content hashes of its evidence. Evidence whose lines held a secret has no hash (ADR 0189),
// so none is taken over a secret.
type SignedMember struct {
	ID, Type, Name, Status string
	Hashes                 []string
}

// FoldSignature is the signature of what a group holds: the same while no member changes, and
// different when one does. The order of the members does not matter.
func FoldSignature(members []SignedMember) string {
	lines := make([]string, len(members))
	for i, member := range members {
		hashes := append([]string{}, member.Hashes...)
		sort.Strings(hashes)
		lines[i] = strings.Join([]string{member.ID, member.Type, member.Name, member.Status, strings.Join(hashes, ",")}, "\x1f")
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\x1e")))
	return "sha256:" + hex.EncodeToString(sum[:])
}
