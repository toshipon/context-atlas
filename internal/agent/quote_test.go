package agent

import "testing"

// A quote is shown to the end of its sentence in the lines it cites, not where the model stopped
// copying (ADR 0074).
func TestWholeQuote(t *testing.T) {
	excerpts := []Excerpt{{EvidenceID: "ev:a", Start: 3, End: 5, Lines: []string{
		"# Sources",
		"A repository can be indexed from its working tree. It needs git 2.31.",
		"設定は config.json に書きます。ほかには書きません。",
	}}}
	for quote, want := range map[string]string{
		"A repository can":  "A repository can be indexed from its working tree.",
		"needs git":         "It needs git 2.31.",
		"config.json に書きます": "設定は config.json に書きます。",
		"ほかには":              "ほかには書きません。",
		"not in the lines":  "not in the lines",
		"":                  "",
	} {
		citation := Citation{EvidenceID: "ev:a", Start: 4, End: 5, Quote: quote}
		if got := wholeQuote(citation, excerpts); got != want {
			t.Errorf("%q: got %q, want %q", quote, got, want)
		}
	}
	// A heading is not the start of the sentence under it.
	headed := []Excerpt{{EvidenceID: "ev:b", Start: 1, End: 3, Lines: []string{"## REQ-001 Backup retention", "", "Backups are kept for 14 days, so that data can be restored"}}}
	if got := wholeQuote(Citation{EvidenceID: "ev:b", Start: 1, End: 3, Quote: "Backups are kept"}, headed); got != "Backups are kept for 14 days, so that data can be restored" {
		t.Errorf("under a heading: %q", got)
	}
	// Lines that are not cited are not quoted.
	if got := wholeQuote(Citation{EvidenceID: "ev:a", Start: 5, End: 5, Quote: "A repository can"}, excerpts); got != "A repository can" {
		t.Errorf("an uncited line: %q", got)
	}
	// A sentence that runs on past the lines cited, or began before them, says so (ADR 0085).
	running := []Excerpt{{EvidenceID: "ev:c", Start: 1, End: 4, Lines: []string{
		"A context is bounded by",
		"its limits and states what it leaves out, with the limits and the gaps at the",
		"end of it. Nothing else is said.",
		"",
	}}}
	for _, test := range []struct {
		start, end  int
		quote, want string
	}{
		{2, 2, "with the limits and the gaps", "…its limits and states what it leaves out, with the limits and the gaps at the…"},
		{1, 2, "with the limits and the gaps", "A context is bounded by its limits and states what it leaves out, with the limits and the gaps at the…"},
		{3, 3, "Nothing else", "Nothing else is said."},
		{3, 3, "end of it", "…end of it."},
	} {
		if got := wholeQuote(Citation{EvidenceID: "ev:c", Start: test.start, End: test.end, Quote: test.quote}, running); got != test.want {
			t.Errorf("lines %d-%d, %q: got %q, want %q", test.start, test.end, test.quote, got, test.want)
		}
	}
}
