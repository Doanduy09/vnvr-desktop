//go:build windows

package ort

import (
	"fmt"
	"path/filepath"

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

// loadDirectML loads what ONNX Runtime's DirectML provider needs: the
// DirectML.dll shipped next to the library (Windows' own is too old), and
// Direct3D 12 from the system (dxcore.dll: Windows 10 2004 or later).
func loadDirectML(ortPath string) error {
	for _, n := range []string{"d3d12.dll", "dxgi.dll", "dxcore.dll"} {
		if err := windows.NewLazySystemDLL(n).Load(); err != nil {
			return fmt.Errorf("directml: %w", err)
		}
	}
	p, err := filepath.Abs(filepath.Join(filepath.Dir(ortPath), "DirectML.dll"))
	if err != nil {
		return err
	}
	if _, err := windows.LoadLibraryEx(p, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH); err != nil {
		return fmt.Errorf("directml: %s: %w", p, err)
	}
	return nil
}
