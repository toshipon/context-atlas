package query

import (
	"reflect"
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

// A comment that says to keep Overseer on, next to a value that is false, was not listed anywhere
// (the eighth interviews). A comment that says a flag is on or off where the value says the other
// is listed to be checked; one that says both, or neither, is not.
func TestACommentAtOddsWithItsValueIsToBeChecked(t *testing.T) {
	setting := func(id string) core.Entity {
		item := entity(id, "configuration", id[len("config:"):], "A setting")
		item.Assertion = assertion(core.ConfirmedFact, "ev:main")
		return item
	}
	said := func(id, status, statement, subject string) core.Claim {
		item := claim(id, status, statement, subject)
		item.Assertion = assertion(status, "ev:main")
		return item
	}
	index := &core.Index{
		Sources:  []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Test source", Availability: "available"}},
		Evidence: []core.Evidence{evidence("ev:main", "src:repo", "available")},
		Entities: []core.Entity{setting("config:overseer"), setting("config:audit"), setting("config:both"), setting("config:replicas"), setting("config:ja")},
		Claims: []core.Claim{
			said("claim:overseer/value", core.ConfirmedFact, "enable_overseer is false in prod.tfvars.", "config:overseer"),
			said("claim:overseer/comment", core.Inference, "A comment on enable_overseer says: Keep Overseer on for the audit.", "config:overseer"),
			said("claim:audit/value", core.ConfirmedFact, "enable_audit is true in prod.tfvars.", "config:audit"),
			said("claim:audit/comment", core.Inference, "A comment on enable_audit says: Audit logging stays enabled.", "config:audit"),
			said("claim:both/value", core.ConfirmedFact, "enable_cache is false in prod.tfvars.", "config:both"),
			said("claim:both/comment", core.Inference, "A comment on enable_cache says: Turned off until the cache can be switched on safely.", "config:both"),
			said("claim:replicas/value", core.ConfirmedFact, "replicas is 4 in prod.tfvars.", "config:replicas"),
			said("claim:replicas/comment", core.Inference, "A comment on replicas says: Keep it on four nodes.", "config:replicas"),
			said("claim:ja/value", core.ConfirmedFact, "var.enable_waf defaults to true.", "config:ja"),
			said("claim:ja/comment", core.Inference, "A comment on var.enable_waf says: 本番以外では WAF を無効にする。", "config:ja"),
		},
	}
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	got := CommentsAtOdds(index, graph)
	want := []ValueChange{
		{ClaimID: "claim:overseer/comment", At: "", Setting: "overseer", From: "true", To: "false"},
		{ClaimID: "claim:ja/comment", At: "", Setting: "ja", From: "false", To: "true"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// A comment that says a flag is required, next to a value that is false, is at odds with it too
// (the ninth interviews), and one that says it is not required is not; the comments next to a flag
// that read as neither on nor off, or as both, are counted, for a reader to know they were not read.
func TestACommentThatSaysAFlagIsRequiredIsAtOddsWithFalse(t *testing.T) {
	setting := func(id string) core.Entity {
		item := entity(id, "configuration", id[len("config:"):], "A setting")
		item.Assertion = assertion(core.ConfirmedFact, "ev:main")
		return item
	}
	said := func(id, status, statement, subject string) core.Claim {
		item := claim(id, status, statement, subject)
		item.Assertion = assertion(status, "ev:main")
		return item
	}
	index := &core.Index{
		Sources:  []core.Source{{ID: "src:repo", Adapter: "memory", Description: "Test source", Availability: "available"}},
		Evidence: []core.Evidence{evidence("ev:main", "src:repo", "available")},
		Entities: []core.Entity{setting("config:overseer"), setting("config:debug"), setting("config:quiet"), setting("config:size")},
		Claims: []core.Claim{
			said("claim:overseer/value", core.ConfirmedFact, "enable_overseer is false in prod.tfvars.", "config:overseer"),
			said("claim:overseer/comment", core.Inference, "A comment on enable_overseer in envs/prod/terraform.tfvars says: Audit requirement (WI #12): the overseer is required in production.", "config:overseer"),
			said("claim:debug/value", core.ConfirmedFact, "enable_debug is false in prod.tfvars.", "config:debug"),
			said("claim:debug/comment", core.Inference, "A comment on enable_debug says: Not required in production.", "config:debug"),
			said("claim:quiet/value", core.ConfirmedFact, "quiet is true in prod.tfvars.", "config:quiet"),
			said("claim:quiet/comment", core.Inference, "A comment on quiet says: Ask the platform team first.", "config:quiet"),
			said("claim:size/value", core.ConfirmedFact, "size is 4 in prod.tfvars.", "config:size"),
			said("claim:size/comment", core.Inference, "A comment on size says: Ask the platform team first.", "config:size"),
		},
	}
	_, graph := explorerDocumentOf(t, index, ExplorerDocumentOptions{})
	odds, unread := CommentsOnFlags(index, graph)
	want := []ValueChange{{ClaimID: "claim:overseer/comment", Setting: "overseer", From: "true", To: "false"}}
	if !reflect.DeepEqual(odds, want) {
		t.Errorf("at odds: %+v", odds)
	}
	// The comment on quiet reads as neither; that on size is not next to a flag.
	if unread != 1 {
		t.Errorf("not read: %d", unread)
	}
}
