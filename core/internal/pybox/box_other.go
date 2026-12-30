//go:build !darwin

package pybox

import (
	"context"
	"os/exec"
)

// No box here yet, so nothing runs.
const certFile = ""

func canBox() bool { return false }

func (b *Box) boxed(context.Context, spec, int) (*exec.Cmd, error) { return nil, ErrSystem }

func memory(int) int64 { return 0 }
