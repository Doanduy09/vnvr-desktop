//go:build !windows

package speech

import "os/exec"

func hide(*exec.Cmd) {}
