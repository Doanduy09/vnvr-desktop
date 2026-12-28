package ort

import (
	"errors"
	"unsafe"
)

// delayImport is one function a Windows DLL looks up only when it first
// calls it ("delay loaded").
type delayImport struct {
	dll     string
	name    string  // "" when it is imported by number
	ordinal uint16  // when name is ""
	slot    uintptr // address of the pointer the DLL calls it through
}

// delayImports lists those of the 64-bit DLL loaded at base (PE format,
// "Delay Import Directory Table").
func delayImports(base uintptr) ([]delayImport, error) {
	u16 := func(rva uint32) uint16 { return *(*uint16)(ptr(base + uintptr(rva))) }
	u32 := func(rva uint32) uint32 { return *(*uint32)(ptr(base + uintptr(rva))) }
	const (
		optional  = 24        // offset of the optional header from "PE\0\0"
		dirs      = 112       // of the data directories in it
		delayDir  = 13        // IMAGE_DIRECTORY_ENTRY_DELAY_IMPORT
		descSize  = 32        // sizeof(ImgDelayDescr)
		byOrdinal = 1 << 63   // IMAGE_ORDINAL_FLAG64
		sigPE     = 0x4550    // "PE\0\0"
		sigMZ     = 0x5a4d    // "MZ"
		pe32plus  = 0x20b     // 64-bit
		rvaBased  = uint32(1) // the descriptor holds offsets, not addresses
	)
	if u16(0) != sigMZ {
		return nil, errors.New("not a DLL")
	}
	pe := u32(0x3c)
	if u32(pe) != sigPE || u16(pe+optional) != pe32plus {
		return nil, errors.New("not a 64-bit DLL")
	}
	if u32(pe+optional+dirs-4) <= delayDir { // NumberOfRvaAndSizes
		return nil, nil
	}
	desc := u32(pe + optional + dirs + delayDir*8)
	if desc == 0 {
		return nil, nil
	}
	var out []delayImport
	for ; u32(desc+4) != 0; desc += descSize {
		if u32(desc)&rvaBased == 0 {
			return nil, errors.New("old delay import format")
		}
		dll := goString(base + uintptr(u32(desc+4)))
		slots, names := u32(desc+12), u32(desc+16)
		for ; ; slots, names = slots+8, names+8 {
			v := *(*uint64)(ptr(base + uintptr(names)))
			if v == 0 {
				break
			}
			d := delayImport{dll: dll, slot: base + uintptr(slots)}
			if v&byOrdinal != 0 {
				d.ordinal = uint16(v)
			} else {
				d.name = goString(base + uintptr(uint32(v)) + unsafe.Sizeof(uint16(0))) // after the hint
			}
			out = append(out, d)
		}
	}
	return out, nil
}
