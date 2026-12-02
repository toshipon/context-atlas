package cli

import (
	"strings"
	"testing"
)

// bearingLines is the lines under "What bears on the change:" of the text of an impact.
func bearingLines(text string) []string {
	var lines []string
	inside := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case line == "What bears on the change:" || line == "この変更に関わる決定・チケット・矛盾：":
			inside = true
		case inside && strings.HasPrefix(line, "  "):
			lines = append(lines, line)
		case inside:
			return lines
		}
	}
	return lines
}

// On the AWS fixture the decision that the backup retention was raised to 14 days was counted
// among "1 more decision record", under an open ticket (the interviews of 2026-12-03, A): a
// confirmed decision the walk reaches is named first, in a line of its own, without --full.
func TestTheImpactNamesAConfirmedDecisionFirstWithoutFull(t *testing.T) {
	p := fixture(t, "synthetic-aws-project", "")
	_, text, _ := p.builtIn("impact", "infra/main.tf")
	lines := bearingLines(text)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "  Decided in “ADR 0003: Database backup retention”: Set the backup retention period to 14 days.") {
		t.Errorf("the confirmed decision first:\n%s", strings.Join(lines, "\n"))
	}
	if strings.Contains(text, "more decision record") {
		t.Errorf("no decision left to --full:\n%s", text)
	}
}

// On this repository the first three lines were a proposal, a decision and a proposal (B): the
// confirmed decisions come first, then the proposals, then the open tickets.
func TestTheImpactSaysTheDecisionsBeforeTheProposalsAndTheTickets(t *testing.T) {
	p := impactDecisionsProject(t)
	p.write("docs/adr/0004-stock-by-shelf.md", "# ADR 0004: Stock counted by shelf\n\n## Status\n\nProposed\n\n## Context\n\nCounts were slow.\n\n## Decision\n\n`internal/stock/stock.go` counts by shelf.\n")
	if code, _, stderr := p.atlas("index"); code != 0 {
		t.Fatal(stderr)
	}
	_, text, _ := p.atlas("impact", "internal/stock")
	rank := map[string]int{"  Decided in ": 0, "  Proposed in ": 1, "  Open ticket ": 2}
	last := 0
	kinds := []string{}
	for _, line := range bearingLines(text) {
		for lead, r := range rank {
			if strings.HasPrefix(line, lead) {
				kinds = append(kinds, lead)
				if r < last {
					t.Errorf("a %q after a later kind:\n%s", lead, text)
				}
				last = r
			}
		}
	}
	if len(kinds) < 2 || kinds[len(kinds)-1] != "  Proposed in " {
		t.Errorf("the proposal said after the decisions:\n%s", text)
	}
}
