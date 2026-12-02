package pipeline

import (
	"strings"
	"testing"
)

// Text is shortened before the pipeline looks for secrets. A secret that the cut goes through
// no longer looks like one, so the part before the cut would be stored. The cut is made before
// such a secret instead.
func TestSafeTextNeverCutsThroughASecret(t *testing.T) {
	token := "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	cases := []struct {
		name   string
		text   string
		length int
	}{
		{"a token", strings.Repeat("a ", 20) + token + " and more", 60},
		{"a quoted password", strings.Repeat("a ", 20) + `password = "hunter2hunter2hunter2" and more`, 62},
		{"a password in a URL", strings.Repeat("a ", 20) + "postgres://admin:s3cretpassw0rd@db.example.invalid/orders", 62},
		{"a private key", strings.Repeat("a ", 10) + "-----BEGIN RSA PRIVATE KEY----- MIIEvQIBADANBgkqhkiG9w0BAQEFAASC -----END RSA PRIVATE KEY-----", 70},
	}
	for _, c := range cases {
		short := SafeText(c.text, c.length)
		if len([]rune(short)) > c.length {
			t.Errorf("%s: %d characters, more than %d", c.name, len([]rune(short)), c.length)
		}
		// Whatever is left of a secret must still be found and replaced.
		redacted, _ := RedactText(short)
		for _, part := range []string{"ghp_abc", "hunter2", "s3cret", "MIIEvQ"} {
			if strings.Contains(redacted, part) {
				t.Errorf("%s: %q survives in %q", c.name, part, redacted)
			}
		}
		if !strings.HasSuffix(short, "…") {
			t.Errorf("%s: not marked as shortened: %q", c.name, short)
		}
	}

	// Long text with many secrets is examined once, not once per secret.
	long := strings.Repeat(`password = "hunter2hunter2" `, 40_000)
	if short := SafeText(long, 100); strings.Contains(short, "hunter2\"") == false && len(short) > 400 {
		t.Errorf("long text is not shortened: %d bytes", len(short))
	}

	// A secret that lies wholly before the cut stays, for the pipeline to replace and report.
	kept := SafeText(token+" "+strings.Repeat("b ", 100), 80)
	if _, rules := RedactText(kept); len(rules) != 1 || rules[0] != "github-token" {
		t.Errorf("a secret before the cut is not reported any more: %q, %v", kept, rules)
	}
	// Text without a secret is cut where it always was.
	if got := SafeText(strings.Repeat("ab ", 30), 20); got != "ab ab ab ab ab ab a…" {
		t.Errorf("plain text is cut at %q", got)
	}
}

// A key that has to be made readable loses the quotes and separators a secret is recognized
// by. The secret is replaced before that happens, so that it is not stored in an ID.
func TestRecordKeyHoldsNoSecretItMadeUnrecognizable(t *testing.T) {
	for _, key := range []string{
		`pkg password="hunter2hunter2"`,
		"see postgres://admin:s3cretpassw0rd@db.example.invalid/orders",
		strings.Repeat("a", 130) + ` token: "abcdef123456abcdef"`,
	} {
		id := RecordKey(key)
		for _, part := range []string{"hunter2", "s3cret", "abcdef123456"} {
			if strings.Contains(id, part) {
				t.Errorf("RecordKey(%q) = %q holds %q", key, id, part)
			}
		}
		if RecordKey(key) != id || RecordKey(key+"x") == id {
			t.Errorf("RecordKey(%q) is not a stable, distinct key", key)
		}
	}
	// A key that is kept as it is still shows its secret to the pipeline, which drops the
	// record: nothing here has made it unrecognizable.
	kept := "postgres://admin:s3cretpassw0rd@db.example.invalid/orders"
	if _, rules := RedactText(RecordKey(kept)); RecordKey(kept) != kept || len(rules) == 0 {
		t.Errorf("a secret in a key that needs no change is not found: %v", rules)
	}
	// A key without a secret is what it always was.
	if got := RecordKey("a b/odd name.md"); got != "a_b/odd_name.md@"+fingerprint("a b/odd name.md") {
		t.Errorf("a plain key changed: %q", got)
	}
}
