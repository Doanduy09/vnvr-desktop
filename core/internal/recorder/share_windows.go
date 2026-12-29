package recorder

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	mpr                  = windows.NewLazySystemDLL("mpr.dll")
	wnetAddConnection2   = mpr.NewProc("WNetAddConnection2W")
	wnetCancelConnection = mpr.NewProc("WNetCancelConnection2W")
)

// isNetwork reports whether dir is on another machine.
func isNetwork(dir string) bool {
	if isShare(dir) {
		return true
	}
	p, err := windows.UTF16PtrFromString(filepath.VolumeName(dir) + `\`)
	return err == nil && windows.GetDriveType(p) == windows.DRIVE_REMOTE
}

// isShare reports whether dir is \\server\share or in one.
func isShare(dir string) bool {
	return strings.HasPrefix(dir, `\\`) && !strings.HasPrefix(dir, `\\?\`) && !strings.HasPrefix(dir, `\\.\`)
}

// netResource is NETRESOURCEW.
type netResource struct {
	scope, typ, displayType, usage           uint32
	localName, remoteName, comment, provider *uint16
}

// connectShare signs this process's account in to the share of dir.
func connectShare(dir string, l Login) error {
	share, err := windows.UTF16PtrFromString(filepath.VolumeName(dir))
	if err != nil {
		return ErrBadDir
	}
	user, err := windows.UTF16PtrFromString(l.Username)
	if err != nil {
		return ErrLogin
	}
	pass, err := windows.UTF16PtrFromString(l.Password)
	if err != nil {
		return ErrLogin
	}
	const disk = 1 // RESOURCETYPE_DISK
	res := netResource{typ: disk, remoteName: share}
	add := func() windows.Errno {
		r, _, _ := wnetAddConnection2.Call(uintptr(unsafe.Pointer(&res)), uintptr(unsafe.Pointer(pass)), uintptr(unsafe.Pointer(user)), 0)
		return windows.Errno(r)
	}
	e := add()
	if e == windows.ERROR_SESSION_CREDENTIAL_CONFLICT || e == windows.ERROR_ALREADY_ASSIGNED {
		_, _, _ = wnetCancelConnection.Call(uintptr(unsafe.Pointer(share)), 0, 1)
		e = add()
	}
	switch {
	case e == 0:
		return nil
	case errors.Is(e, windows.ERROR_LOGON_FAILURE), errors.Is(e, windows.ERROR_ACCESS_DENIED), errors.Is(e, windows.ERROR_INVALID_PASSWORD),
		errors.Is(e, windows.ERROR_ACCOUNT_RESTRICTION), errors.Is(e, windows.ERROR_LOGON_TYPE_NOT_GRANTED):
		return ErrLogin
	}
	return fmt.Errorf("%w (%v)", ErrOffline, e)
}
