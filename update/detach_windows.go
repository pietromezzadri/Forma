package update

import (
	"os/exec"
	"syscall"
)

// detach starts the new Forma on its own, not as a child of this one.
func detach(cmd *exec.Cmd) {
	const detachedProcess = 0x00000008
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | syscall.CREATE_NEW_PROCESS_GROUP}
}
