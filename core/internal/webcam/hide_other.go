//go:build !windows

package webcam

import "os/exec"

func hide(*exec.Cmd) {}
