//go:build !windows

package recorder

// isShare: elsewhere than on Windows a network folder is a mounted folder.
func isShare(string) bool { return false }

func connectShare(string, Login) error { return nil }
