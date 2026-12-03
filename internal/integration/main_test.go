package integration

import (
	"os"
	"testing"

	"github.com/toshipon/context-atlas/internal/testhome"
)

// TestMain runs the tests with XDG_CONFIG_HOME and HOME in directories of their own, so that a
// command, a program or a script a test runs keeps what it keeps for a person (the file of
// projects, a learner's file; ADR 0083, ADR 0097) there and never in the home of whoever runs the
// tests. The run fails when something kept such a file under that HOME although XDG_CONFIG_HOME
// was set; what another program of the machine writes into the real home fails nothing.
func TestMain(m *testing.M) {
	os.Exit(testhome.Run(m))
}
