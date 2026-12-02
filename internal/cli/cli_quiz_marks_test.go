package cli

import (
	"strings"
	"testing"

	"github.com/toshipon/context-atlas/internal/learning"
)

// Every English option of a question is marked alike once one of them is a sentence of a
// source, so that no mark gives the answer away (the interviews of 2026-11-30: of the options of
// a question on this repository, c alone was not marked).
func TestEveryEnglishOptionOfAQuestionIsMarkedAlike(t *testing.T) {
	q := &quiz{japanese: true}
	question := &learning.Question{Kind: learning.KindMultipleChoice, Options: []learning.Option{
		{ID: "a", Text: "questions to answer now; no answers shown"},
		{ID: "b", Text: "writes .atlas/config.json there"},
		{ID: "c", Text: "builds .atlas/atlas-index.json; later runs update it"},
		{ID: "d", Text: "atlas quiz", EntityID: "capability:x/atlas-quiz"},
	}}
	for _, line := range q.shown(question) {
		if !strings.HasPrefix(line, "      ") {
			continue
		}
		if marked := strings.Contains(line, "原文（英語）"); marked != !strings.Contains(line, "d) ") {
			t.Errorf("%q", line)
		}
	}
}
