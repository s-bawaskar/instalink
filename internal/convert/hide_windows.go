package convert

import (
	"os/exec"
	"syscall"
)

// hide stops a console window flashing up when a child process starts.
func hide(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}
