//go:build unix

package adapters

import (
	"os/exec"
	"syscall"
)

// ownProcessGroup puts the command in its own process group. The returned function kills whatever
// is left of the group. A server that OpenCode detaches on purpose has its own session and stays.
func ownProcessGroup(command *exec.Cmd) (killGroup func()) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	killGroup = func() {
		if command.Process != nil {
			_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		}
	}
	command.Cancel = func() error {
		killGroup()
		return nil
	}
	return killGroup
}
