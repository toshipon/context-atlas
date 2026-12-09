package domaindocs

import (
	"reflect"
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

const fronted = `---
id: ADR-0042
status: proposed
date: 2026-03-04
tags: [storage, "backups", Security]
supersedes: [adr-0003]
superseded_by:
  - 0050
relates: [ADR 0007, adr-0003]
reviewer: someone
---
# Keep backups for 14 days

## Context

The default is 7.

## Decision

Keep them for 14 days.
`

func TestFrontMatterIsReadAsItIsWritten(t *testing.T) {
	front, ok := parseFrontMatter(strings.Split(fronted, "\n"))
	if !ok {
		t.Fatal("no front matter")
	}
	if front.end != 11 {
		t.Errorf("ends at %d", front.end)
	}
	if front.id.value != "ADR-0042" || front.id.line != 2 || front.status.value != "proposed" || front.date.value != "2026-03-04" {
		t.Errorf("fields: %+v", front)
	}
	if got := values(front.tags); !reflect.DeepEqual(got, []string{"storage", "backups", "Security"}) {
		t.Errorf("tags %v", got)
	}
	if got := values(front.supersededBy); !reflect.DeepEqual(got, []string{"0050"}) || front.supersededBy[0].line != 8 {
		t.Errorf("superseded_by %+v", front.supersededBy)
	}
	if got := values(front.relates); !reflect.DeepEqual(got, []string{"ADR 0007", "adr-0003"}) {
		t.Errorf("relates %v", got)
	}
}

func values(list []frontValue) []string {
	var out []string
	for _, one := range list {
		out = append(out, one.value)
	}
	return out
}

func TestWhatIsNotFrontMatter(t *testing.T) {
	for name, text := range map[string]string{
		"not on the first line": "\n---\nstatus: accepted\n---\n# T\n",
		"never closed":          "---\nstatus: accepted\n# T\n\nText.\n",
		"a thematic break":      "---\n\n# T\n",
	} {
		if _, ok := parseFrontMatter(strings.Split(text, "\n")); ok {
			t.Errorf("%s is taken for front matter", name)
		}
	}
}

func TestTheFrontMatterOfADecisionRecord(t *testing.T) {
	result := extract(t, DecisionRecordExtractor{}, "services/api/docs/adr/keep-backups.md", fronted)
	entity := result.Entities[0]
	// The ID it states, in the set of records it lies in; the status it states.
	if entity.ID != "decision:services/api/adr-0042" || entity.Status != core.Proposal || entity.Name != "Keep backups for 14 days" {
		t.Errorf("entity: %s %s %q", entity.ID, entity.Status, entity.Name)
	}
	if got := linesOf(result, entity.EvidenceIDs); got != "whole" {
		t.Errorf("the record is backed by %s", got)
	}
	id := entity.ID
	for claimID, want := range map[string]string{
		"/status":   "Recorded status: proposed.",
		"/date":     "Recorded date: 2026-03-04.",
		"/tags":     "Tags: storage, backups, security.",
		"/decision": "Keep them for 14 days.",
		"/context":  "Context: The default is 7.",
		// What it says of other records: one claim each, named by the record it names.
		"/supersedes/decision:services/api/adr-0003":    "The record says it supersedes services/api/adr-0003.",
		"/superseded_by/decision:services/api/adr-0050": "The record says it is superseded by services/api/adr-0050.",
		"/relates/decision:services/api/adr-0007":       "The record says it relates to services/api/adr-0007.",
		"/relates/decision:services/api/adr-0003":       "The record says it relates to services/api/adr-0003.",
	} {
		claim := claimOf(t, result, "claim:"+id+claimID)
		if claim.Statement != want {
			t.Errorf("%s: %q, want %q", claimID, claim.Statement, want)
		}
	}
	if got := linesOf(result, claimOf(t, result, "claim:"+id+"/tags").EvidenceIDs); got != "5-5" {
		t.Errorf("the tags cite %s", got)
	}
	if got := linesOf(result, claimOf(t, result, "claim:"+id+"/superseded_by/decision:services/api/adr-0050").EvidenceIDs); got != "8-8" {
		t.Errorf("superseded_by cites %s", got)
	}
}

func TestFrontMatterThatCannotBeUsed(t *testing.T) {
	text := "---\nid: what is this\nstatus: accepted\ndate: 4 March\ntags: [ok, \"two words\", a,b]\nsupersedes: [the old one]\n---\n# T\n"
	result := extract(t, DecisionRecordExtractor{}, "docs/adr/0009-t.md", text)
	entity := result.Entities[0]
	// An ID it cannot read leaves the one of the file; the status it can.
	if entity.ID != "decision:adr-0009" || entity.Status != core.ConfirmedDecision {
		t.Errorf("entity: %s %s", entity.ID, entity.Status)
	}
	if got := claimOf(t, result, "claim:decision:adr-0009/tags").Statement; got != "Tags: ok, a, b." {
		t.Errorf("tags: %q", got)
	}
	for _, claim := range result.Claims {
		if strings.HasSuffix(claim.ID, "/date") || strings.Contains(claim.ID, "/supersedes/") {
			t.Errorf("made %s of what cannot be read", claim.ID)
		}
	}
}

func TestARecordWithoutFrontMatterIsReadAsBefore(t *testing.T) {
	result := extract(t, DecisionRecordExtractor{}, adrPath, adr)
	for _, claim := range result.Claims {
		if strings.HasSuffix(claim.ID, "/date") || strings.HasSuffix(claim.ID, "/tags") {
			t.Errorf("made %s without front matter", claim.ID)
		}
	}
}
