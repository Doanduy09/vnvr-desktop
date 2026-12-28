// Command fetch-ai downloads what vnvr-ai needs and is not committed: the
// models and the ONNX Runtime shared library listed in models/manifest.json.
// Every file is checked against its pinned SHA-256 before it is written.
//
// Usage (from the repository root):
//
//	go -C scripts/fetch-ai run . [-target darwin_arm64] [-models-only] [-root ../..]
//
// Models land in core/third_party/models/, the runtime in
// core/third_party/bin/<goos>_<goarch>/ (both gitignored), where vnvr-ai
// finds them in development. It only uses the Go standard library.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// maxAsset bounds one download (the DirectML package is 202 MB).
const maxAsset = 256 << 20

type modelEntry struct {
	File    string `json:"file"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	License string `json:"license"`
}

type runtimeTarget struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Lib    string `json:"lib"` // path inside the archive
	As     string `json:"as"`  // file name to write
	// Bundle is a second archive whose files go next to the library
	// (DirectML on Windows).
	Bundle *bundle `json:"bundle"`
}

type bundle struct {
	URL     string       `json:"url"`
	SHA256  string       `json:"sha256"`
	License string       `json:"license"`
	Files   []bundleFile `json:"files"`
}

type bundleFile struct {
	Lib string `json:"lib"` // path inside the archive
	As  string `json:"as"`  // file name to write
}

type manifest struct {
	Models      []modelEntry `json:"models"`
	OnnxRuntime struct {
		Version string                   `json:"version"`
		License string                   `json:"license"`
		Targets map[string]runtimeTarget `json:"targets"`
	} `json:"onnxruntime"`
}

func main() {
	var (
		root       = flag.String("root", "", "repository root (default: found by walking up from the working directory)")
		tgt        = flag.String("target", runtime.GOOS+"_"+runtime.GOARCH, "runtime target as <goos>_<goarch>")
		modelsOnly = flag.Bool("models-only", false, "fetch the models only")
	)
	flag.Parse()
	if err := run(*root, *tgt, *modelsOnly, http.DefaultClient); err != nil {
		fmt.Fprintln(os.Stderr, "fetch-ai:", err)
		os.Exit(1)
	}
}

func run(root, tgt string, modelsOnly bool, client *http.Client) error {
	if root == "" {
		r, err := findRoot()
		if err != nil {
			return err
		}
		root = r
	}
	m, err := readManifest(filepath.Join(root, "models", "manifest.json"))
	if err != nil {
		return err
	}
	modelDir := filepath.Join(root, "core", "third_party", "models")
	for _, e := range m.Models {
		dst := filepath.Join(modelDir, e.File)
		if ok, _ := matches(dst, e.SHA256); ok {
			fmt.Printf("%s: up to date\n", e.File)
			continue
		}
		b, err := download(client, e.URL, e.SHA256)
		if err != nil {
			return fmt.Errorf("%s: %w", e.File, err)
		}
		if err := writeFile(dst, b, 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d bytes, %s\n", e.File, len(b), e.License)
	}
	if modelsOnly {
		return nil
	}
	t, ok := m.OnnxRuntime.Targets[tgt]
	if !ok {
		return fmt.Errorf("no ONNX Runtime pinned for %s", tgt)
	}
	dir := filepath.Join(root, "core", "third_party", "bin", tgt)
	name := fmt.Sprintf("onnxruntime %s (%s)", m.OnnxRuntime.Version, tgt)
	if err := fetchArchive(client, name, dir, t.URL, t.SHA256, m.OnnxRuntime.License, []bundleFile{{Lib: t.Lib, As: t.As}}); err != nil {
		return err
	}
	if b := t.Bundle; b != nil {
		return fetchArchive(client, b.Files[0].As+" ("+tgt+")", dir, b.URL, b.SHA256, b.License, b.Files)
	}
	return nil
}

// fetchArchive writes files of one pinned archive to dir, unless they are
// there from that same archive. The archive's digest is pinned, not the
// files': <first file>.sha256 remembers which archive they came from.
func fetchArchive(client *http.Client, name, dir, url, sum, license string, files []bundleFile) error {
	stamp := filepath.Join(dir, files[0].As+".sha256")
	if b, err := os.ReadFile(stamp); err == nil && strings.TrimSpace(string(b)) == sum {
		have := true
		for _, f := range files {
			if _, err := os.Stat(filepath.Join(dir, f.As)); err != nil {
				have = false
			}
		}
		if have {
			fmt.Printf("%s: up to date\n", name)
			return nil
		}
	}
	archive, err := download(client, url, sum)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	for _, f := range files {
		b, err := extract(archive, url, f.Lib)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := writeFile(filepath.Join(dir, f.As), b, 0o755); err != nil {
			return err
		}
	}
	if err := writeFile(stamp, []byte(sum+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %s, %s\n", name, filepath.Join(dir, files[0].As), license)
	return nil
}

func readManifest(p string) (*manifest, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	for _, e := range m.Models {
		if e.File == "" || filepath.Base(e.File) != e.File || len(e.SHA256) != 64 || e.License == "" || !strings.HasPrefix(e.URL, "https://") {
			return nil, fmt.Errorf("manifest: model %q needs a plain file name, an https URL, a SHA-256 and a licence", e.File)
		}
	}
	for k, t := range m.OnnxRuntime.Targets {
		if len(t.SHA256) != 64 || t.As == "" || filepath.Base(t.As) != t.As || !strings.HasPrefix(t.URL, "https://") {
			return nil, fmt.Errorf("manifest: runtime target %s is incomplete", k)
		}
		if b := t.Bundle; b != nil {
			if len(b.SHA256) != 64 || b.License == "" || len(b.Files) == 0 || !strings.HasPrefix(b.URL, "https://") {
				return nil, fmt.Errorf("manifest: bundle of runtime target %s is incomplete", k)
			}
			for _, f := range b.Files {
				if f.Lib == "" || f.As == "" || filepath.Base(f.As) != f.As {
					return nil, fmt.Errorf("manifest: bundle of runtime target %s has a bad file", k)
				}
			}
		}
	}
	return &m, nil
}

func findRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "models", "manifest.json")); err == nil {
			return dir, nil
		}
		if filepath.Dir(dir) == dir {
			return "", errors.New("models/manifest.json not found above the working directory (use -root)")
		}
	}
}

func matches(p, sum string) (bool, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return false, err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]) == sum, nil
}

// download fetches url and fails unless its SHA-256 is want.
func download(client *http.Client, url, want string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c := *client
	if c.Timeout == 0 {
		c.Timeout = 10 * time.Minute
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAsset+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxAsset {
		return nil, errors.New("download: larger than expected")
	}
	h := sha256.Sum256(b)
	if got := hex.EncodeToString(h[:]); got != want {
		return nil, fmt.Errorf("SHA-256 mismatch: got %s, want %s", got, want)
	}
	return b, nil
}

// extract returns one file from a .tgz, .zip or .nupkg archive.
func extract(archive []byte, url, name string) ([]byte, error) {
	switch {
	case strings.HasSuffix(url, ".zip"), strings.HasSuffix(url, ".nupkg"): // a NuGet package is a zip
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if path.Clean(f.Name) != name {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, maxAsset))
		}
	case strings.HasSuffix(url, ".tgz"), strings.HasSuffix(url, ".tar.gz"):
		gz, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			return nil, err
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if path.Clean(h.Name) == name && h.Typeflag == tar.TypeReg {
				return io.ReadAll(io.LimitReader(tr, maxAsset))
			}
		}
	default:
		return nil, fmt.Errorf("unknown archive type: %s", url)
	}
	return nil, fmt.Errorf("%s not in archive", name)
}

// writeFile writes atomically (temp file, then rename).
func writeFile(p string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
