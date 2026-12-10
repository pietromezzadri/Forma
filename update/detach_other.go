//go:build !windows

package update

import (
	"os/exec"
	"syscall"
)

// detach starts the new Forma in a session of its own, not as a child of
// this one.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
