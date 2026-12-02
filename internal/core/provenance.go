package core

// Provenance answers "who says so, on what basis, and can that basis still be checked?" for one
// record.
type Provenance struct {
	Status     string
	AssertedBy Asserter
	// The cited evidence, each with its source and current availability.
	Evidence []*ResolvedEvidence
	// "sufficient" when enough of the cited evidence is available right now to meet the status's
	// minimum. A confirmed record whose evidence has gone stale or out of reach is
	// "insufficient": still recorded as confirmed, but not currently checkable.
	EvidenceState string
}

// ProvenanceOf resolves a record to its evidence and says whether that evidence is sufficient.
func ProvenanceOf(graph *Graph, record *Assertion) Provenance {
	evidence := []*ResolvedEvidence{}
	available := 0
	for _, id := range record.EvidenceIDs {
		resolved := graph.Evidence(id)
		if resolved == nil {
			continue
		}
		evidence = append(evidence, resolved)
		if resolved.Availability == "available" {
			available++
		}
	}
	state := "insufficient"
	if available >= EvidenceRules[record.Status].Min {
		state = "sufficient"
	}
	return Provenance{Status: record.Status, AssertedBy: record.AssertedBy, Evidence: evidence, EvidenceState: state}
}
