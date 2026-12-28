//go:build darwin || linux

package ort

import (
	"errors"

	"github.com/ebitengine/purego"
)

func openLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
}

func symbol(lib uintptr, name string) (uintptr, error) {
	return purego.Dlsym(lib, name)
}

func prepareDirectML(uintptr, string) (unusable, err error) {
	return errors.New("DirectML is only on Windows"), nil
}
