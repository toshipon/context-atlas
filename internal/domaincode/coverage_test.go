package domaincode

import (
	"testing"

	"github.com/toshipon/context-atlas/internal/core"
)

func TestAnUnknownAboutImportsNotReadIsAboutCoverage(t *testing.T) {
	cases := map[string]bool{
		"claim:file:README.md/imports-not-analysed": true,
		"claim:deletion-protection-rationale":       false,
		"claim:decision:adr-0002/context":           false,
	}
	for id, want := range cases {
		if got := AboutCoverage(&core.Claim{ID: id}); got != want {
			t.Errorf("AboutCoverage(%s) = %v, want %v", id, got, want)
		}
	}
}
