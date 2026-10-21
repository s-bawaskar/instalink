//go:build !windows

package convert

import "os/exec"

func hide(c *exec.Cmd) *exec.Cmd { return c }
