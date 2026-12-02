package integration

import "testing"

// configHome is an environment with XDG_CONFIG_HOME in a directory of the test and nothing else:
// a learner's file is kept there, never in the home of whoever runs the tests (ADR 0097, amended).
func configHome(t *testing.T) func(string) string {
	home := t.TempDir()
	return func(name string) string {
		if name == "XDG_CONFIG_HOME" {
			return home
		}
		return ""
	}
}
