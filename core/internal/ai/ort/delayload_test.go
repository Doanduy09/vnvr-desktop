package ort

import (
	"debug/pe"
	"os"
	"runtime"
	"slices"
	"testing"
	"unsafe"
)

// TestDelayImports reads the pinned Windows library as Windows maps it, on
// any system. VNVR_ORT_WINDOWS_DLL is its path (scripts/fetch-ai).
func TestDelayImports(t *testing.T) {
	p := os.Getenv("VNVR_ORT_WINDOWS_DLL")
	if p == "" {
		t.Skip("VNVR_ORT_WINDOWS_DLL not set")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := pe.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	opt := f.OptionalHeader.(*pe.OptionalHeader64)
	img := make([]byte, opt.SizeOfImage)
	copy(img, raw[:opt.SizeOfHeaders])
	for _, s := range f.Sections {
		copy(img[s.VirtualAddress:], raw[s.Offset:s.Offset+min(s.Size, s.VirtualSize)])
	}
	base := uintptr(unsafe.Pointer(&img[0]))
	got, err := delayImports(base)
	runtime.KeepAlive(img)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range got {
		names = append(names, d.dll+":"+d.name)
		if d.slot <= base || d.slot >= base+uintptr(len(img)) {
			t.Errorf("%+v: slot outside the DLL", d)
		}
	}
	for _, want := range []string{"dxcore.dll:DXCoreCreateAdapterFactory", "dxgi.dll:CreateDXGIFactory2", "DirectML.dll:", "d3d12.dll:"} {
		if !slices.Contains(names, want) {
			t.Errorf("%s not found in %q", want, names)
		}
	}
}

func TestDelayImportsNotADLL(t *testing.T) {
	b := make([]byte, 64)
	if _, err := delayImports(uintptr(unsafe.Pointer(&b[0]))); err == nil {
		t.Fatal("want error")
	}
	runtime.KeepAlive(b)
}
