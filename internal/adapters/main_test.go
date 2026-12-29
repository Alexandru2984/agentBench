package adapters

import (
	"os"
	"testing"
)

// No test may reach a real OpenCode installation: it would start a server, read the developer's
// sessions and stay running. A test that needs OpenCode installs a fake one.
func TestMain(m *testing.M) {
	os.Setenv("AGENTBENCH_OPENCODE_BINARY", "/nonexistent/opencode-is-disabled-in-tests")
	os.Exit(m.Run())
}
