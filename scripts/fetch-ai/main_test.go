package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func tgz(t *testing.T, name string, body []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func setup(t *testing.T, modelSum string) (root string, srv *httptest.Server) {
	t.Helper()
	model := []byte("fake onnx")
	arch := tgz(t, "ort/lib/libonnxruntime.1.0.dylib", []byte("fake dylib"))
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, ".onnx"):
			_, _ = w.Write(model)
		case strings.HasSuffix(r.URL.Path, ".tgz"):
			_, _ = w.Write(arch)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	if modelSum == "" {
		modelSum = sum(model)
	}
	m := map[string]any{
		"models": []map[string]any{{"file": "m.onnx", "url": srv.URL + "/m.onnx", "sha256": modelSum, "license": "MIT"}},
		"onnxruntime": map[string]any{"version": "1.0", "license": "MIT", "targets": map[string]any{
			"darwin_arm64": map[string]any{"url": srv.URL + "/ort.tgz", "sha256": sum(arch), "lib": "ort/lib/libonnxruntime.1.0.dylib", "as": "libonnxruntime.dylib"},
		}},
	}
	root = t.TempDir()
	b, _ := json.Marshal(m)
	_ = os.MkdirAll(filepath.Join(root, "models"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "models", "manifest.json"), b, 0o644)
	return root, srv
}

func TestFetch(t *testing.T) {
	root, srv := setup(t, "")
	if err := run(root, "darwin_arm64", false, srv.Client()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "core", "third_party", "models", "m.onnx")); string(b) != "fake onnx" {
		t.Fatalf("model %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "core", "third_party", "bin", "darwin_arm64", "libonnxruntime.dylib")); string(b) != "fake dylib" {
		t.Fatalf("lib %q", b)
	}
	// Second run: nothing to download.
	srv.Close()
	if err := run(root, "darwin_arm64", false, srv.Client()); err != nil {
		t.Fatalf("second run downloaded again: %v", err)
	}
}

func TestDigestMismatchWritesNothing(t *testing.T) {
	root, srv := setup(t, strings.Repeat("0", 64))
	if err := run(root, "darwin_arm64", false, srv.Client()); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("want mismatch, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "core", "third_party", "models", "m.onnx")); !os.IsNotExist(err) {
		t.Fatal("file written despite a bad digest")
	}
}

func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// A target's bundle (DirectML on Windows) lands next to the library, from
// NuGet packages, and is not fetched twice.
func TestFetchBundle(t *testing.T) {
	ort := zipped(t, map[string]string{"runtimes/win-x64/native/onnxruntime.dll": "fake ort"})
	dml := zipped(t, map[string]string{"bin/x64-win/DirectML.dll": "fake dml", "LICENSE.txt": "terms"})
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path == "/ort.nupkg" {
			_, _ = w.Write(ort)
		} else {
			_, _ = w.Write(dml)
		}
	}))
	defer srv.Close()
	write := func(root, dmlSum string) {
		b, _ := json.Marshal(map[string]any{"onnxruntime": map[string]any{"version": "1.0", "license": "MIT", "targets": map[string]any{
			"windows_amd64": map[string]any{"url": srv.URL + "/ort.nupkg", "sha256": sum(ort), "lib": "runtimes/win-x64/native/onnxruntime.dll", "as": "onnxruntime.dll",
				"bundle": map[string]any{"url": srv.URL + "/dml.nupkg", "sha256": dmlSum, "license": "MS", "files": []map[string]string{
					{"lib": "bin/x64-win/DirectML.dll", "as": "DirectML.dll"}, {"lib": "LICENSE.txt", "as": "DirectML-LICENSE.txt"}}}}}}})
		_ = os.MkdirAll(filepath.Join(root, "models"), 0o755)
		_ = os.WriteFile(filepath.Join(root, "models", "manifest.json"), b, 0o644)
	}
	root := t.TempDir()
	write(root, sum(dml))
	for range 2 {
		if err := run(root, "windows_amd64", false, srv.Client()); err != nil {
			t.Fatal(err)
		}
	}
	if requests != 2 {
		t.Fatalf("%d downloads, want 2", requests)
	}
	bin := filepath.Join(root, "core", "third_party", "bin", "windows_amd64")
	for name, want := range map[string]string{"onnxruntime.dll": "fake ort", "DirectML.dll": "fake dml", "DirectML-LICENSE.txt": "terms"} {
		if b, _ := os.ReadFile(filepath.Join(bin, name)); string(b) != want {
			t.Errorf("%s: %q", name, b)
		}
	}
	bad := t.TempDir()
	write(bad, strings.Repeat("0", 64))
	if err := run(bad, "windows_amd64", false, srv.Client()); err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("want mismatch, got %v", err)
	}
}

func TestUnknownTarget(t *testing.T) {
	root, srv := setup(t, "")
	if err := run(root, "plan9_mips", false, srv.Client()); err == nil {
		t.Fatal("want error")
	}
}

func TestRepoManifestIsValid(t *testing.T) {
	m, err := readManifest(filepath.Join("..", "..", "models", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Models) == 0 || len(m.OnnxRuntime.Targets) == 0 {
		t.Fatal("empty manifest")
	}
}
