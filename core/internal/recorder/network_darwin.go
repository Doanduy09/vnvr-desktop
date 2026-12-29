package recorder

import "golang.org/x/sys/unix"

// isNetwork reports whether dir is on another machine.
func isNetwork(dir string) bool {
	var s unix.Statfs_t
	return unix.Statfs(dir, &s) == nil && s.Flags&unix.MNT_LOCAL == 0
}
