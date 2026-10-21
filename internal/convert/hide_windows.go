package convert

import (
	"os/exec"
	"syscall"
)

// hide stops a console window flashing up when a child process starts, and runs it at
// below-normal priority so a long ffmpeg job doesn't starve the rest of the PC.
func hide(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00004000}
	return c
}
