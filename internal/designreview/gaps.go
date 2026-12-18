package designreview

// Gaps lists what an author should see before asking a person to review.
// A historically reported test is not a gap by itself: it is labeled where
// it is shown. A missing, unverifiable, or conflicting record is a gap.
// A proposed or open decision is unresolved. An open constraint is a residual
// the ADR left for a person.
func (m Model) Gaps() []Gap {
	var gaps []Gap
	for _, record := range m.Records {
		switch {
		case record.Kind == KindEvidence && (record.EvidenceState == StateMissing || record.EvidenceState == StateUnverifiable || record.EvidenceState == StateConflicting):
			gaps = append(gaps, Gap{
				ID: "gap-" + record.ID, RecordID: record.ID, Kind: record.EvidenceState,
				Title: record.Title, Detail: record.Statement,
			})
		case record.Kind == KindDecision && (record.Standing == StandingProposed || record.Standing == StandingOpen):
			gaps = append(gaps, Gap{
				ID: "gap-" + record.ID, RecordID: record.ID, Kind: "unresolved",
				Title: record.Title, Detail: "Standing is " + record.Standing + ". This view does not accept the decision.",
			})
		case record.Kind == KindConstraint && record.Material && record.Standing == StandingOpen:
			gaps = append(gaps, Gap{
				ID: "gap-" + record.ID, RecordID: record.ID, Kind: "unresolved",
				Title: record.Title, Detail: record.Statement,
			})
		}
	}
	return gaps
}
