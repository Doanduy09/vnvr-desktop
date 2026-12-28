//go:build windows

package recorder

import (
	"path/filepath"
	"strings"
)

func sameDisk(a, b string) bool {
	return strings.EqualFold(filepath.VolumeName(a), filepath.VolumeName(b))
}
