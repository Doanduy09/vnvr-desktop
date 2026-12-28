package ort

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestMissingDLLs starts the real library as on a Windows without the DLLs
// named in VNVR_TEST_MISSING_DLLS (comma-separated). ONNX Runtime looks for
// devices once per process, so it must be the only test of its run.
func TestMissingDLLs(t *testing.T) {
	list := os.Getenv("VNVR_TEST_MISSING_DLLS")
	if list == "" {
		t.Skip("VNVR_TEST_MISSING_DLLS not set")
	}
	missing := strings.Split(strings.ToLower(list), ",")
	dllMissing = func(n string) bool { return slices.Contains(missing, n) }
	r := testRuntime(t)
	if notAvailableCalls.Load() == 0 {
		t.Fatal("ONNX Runtime did not ask for the missing functions: this test proves nothing")
	}
	if want := list == "dxcore.dll"; r.HasDirectML() != want {
		t.Fatalf("HasDirectML %v (%v), want %v", r.HasDirectML(), r.DirectMLError(), want)
	}
	model, err := os.ReadFile(filepath.Join(os.Getenv("VNVR_AI_MODELS"), "yolox_nano.onnx"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.Open(model, ModelOptions{Options: Options{Threads: 1, Accelerate: true}, Warm: []int64{1, 3, 416, 416},
		OnFallback: func(err error) { t.Log("fallback:", err) }})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	out, err := m.Run(Tensor{Shape: []int64{1, 3, 416, 416}, Data: make([]float32, 3*416*416)})
	if err != nil || len(out) != 1 {
		t.Fatalf("%d outputs, %v", len(out), err)
	}
	t.Logf("without %s: provider %s, stand-ins called %d times", list, m.Provider(), notAvailableCalls.Load())
}
