//go:build windows

package ort

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openLibrary(path string) (uintptr, error) {
	// Search the DLL's own folder for its dependencies (DirectML.dll).
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
	return uintptr(h), err
}

func symbol(lib uintptr, name string) (uintptr, error) {
	return windows.GetProcAddress(windows.Handle(lib), name)
}

// dllMissing lets tests pretend that Windows lacks a DLL.
var dllMissing = func(string) bool { return false }

// prepareDirectML makes a DirectML build of ONNX Runtime safe to start. Such
// a build looks up DirectML.dll, Direct3D and dxcore.dll when it first calls
// them, the last one already when it starts, on the CPU too; a missing one
// then ends the process. dxcore.dll came with Windows 10 2004. What is
// missing gets a function that reports failure, which ONNX Runtime handles.
// The error says why DirectML cannot be used; without dxcore.dll it can.
func prepareDirectML(lib uintptr, ortPath string) (unusable, err error) {
	imports, err := delayImports(lib)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(filepath.Dir(ortPath))
	if err != nil {
		return nil, err
	}
	type loaded struct {
		h   windows.Handle
		err error
	}
	dlls := map[string]loaded{}
	for _, d := range imports {
		name := strings.ToLower(d.dll)
		l, ok := dlls[name]
		if !ok {
			switch {
			case dllMissing(name):
				l.err = windows.ERROR_MOD_NOT_FOUND
			case name == "directml.dll": // ours: Windows' own is too old
				l.h, l.err = windows.LoadLibraryEx(filepath.Join(dir, d.dll), 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH)
			default:
				l.h, l.err = windows.LoadLibraryEx(d.dll, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
			}
			dlls[name] = l
		}
		ferr := l.err
		if ferr == nil {
			if d.name != "" {
				_, ferr = windows.GetProcAddress(l.h, d.name)
			} else {
				_, ferr = windows.GetProcAddressByOrdinal(l.h, uintptr(d.ordinal))
			}
		}
		if ferr == nil {
			continue
		}
		if err := replaceSlot(d.slot, notAvailable()); err != nil {
			return nil, fmt.Errorf("%s is missing: %w", d.dll, err)
		}
		if name != "dxcore.dll" && unusable == nil {
			unusable = fmt.Errorf("directml: %s: %w", d.dll, ferr)
		}
	}
	return unusable, nil
}

// notAvailable stands in for a missing function. All of them return an
// HRESULT and are called on the thread that called ONNX Runtime.
var notAvailable = sync.OnceValue(func() uintptr {
	return windows.NewCallback(func() uintptr {
		notAvailableCalls.Add(1)
		return 0x8007007e // HRESULT_FROM_WIN32(ERROR_MOD_NOT_FOUND)
	})
})

var notAvailableCalls atomic.Int32 // for tests

// replaceSlot writes fn to a function pointer in a loaded DLL.
func replaceSlot(slot, fn uintptr) error {
	var old uint32
	if err := windows.VirtualProtect(slot, unsafe.Sizeof(fn), windows.PAGE_READWRITE, &old); err != nil {
		return err
	}
	*(*uintptr)(ptr(slot)) = fn
	return windows.VirtualProtect(slot, unsafe.Sizeof(fn), old, &old)
}
