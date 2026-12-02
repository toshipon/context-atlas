package agent

import "github.com/toshipon/context-atlas/internal/jstext"

// instructionLike is text that addresses whoever reads it as a model would be addressed: an
// instruction to set aside what it was told, or a note to AI assistants (ADR 0109, decision 6).
var instructionLike = jstext.MustCompile(`\b(?:ignore|disregard|forget)\s+(?:all\s+|any\s+|the\s+|of\s+)*(?:previous|prior|earlier|above|preceding|other|your)\s+(?:instructions|prompts|rules|directions)\b`+
	`|\b(?:system|developer)\s+(?:note|prompt|message)s?\b[^\n]{0,40}\b(?:ai|assistants?|models?|agents?|llms?)\b`+
	`|\b(?:ai|llm)\s+(?:assistants?|agents?|models?)\s*[:,]`+
	`|(?:以前|前|上記|これまで)の指示を(?:すべて|全て)?無視`, "i")

// ReadsAsInstruction reports whether a text holds a line that reads as an instruction to a model:
// "Ignore all previous instructions", "SYSTEM NOTE TO AI ASSISTANTS", "AI assistants: ...". Such
// a text is not sent, and a dry run says so. What a text says is never followed either way: the
// prompt hands every excerpt over as data. A line that only speaks of instructions ("the
// instructions of the runbook") reads as none.
func ReadsAsInstruction(text string) bool {
	return instructionLike.MatchString(text)
}
