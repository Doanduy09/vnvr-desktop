package registry

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, c := range files {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(c)
	}
	z.Close()
	return b.Bytes()
}

func manifestJSON(t *testing.T, m Manifest) []byte {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAddFromZip(t *testing.T) {
	ctx := context.Background()
	desc := manifestJSON(t, helmet())
	model := []byte("onnx-bytes")
	for name, c := range map[string]struct {
		files map[string][]byte
		raw   []byte
		want  string
	}{
		"top":          {files: map[string][]byte{"vnvr-model.json": desc, "model.onnx": model}},
		"one folder":   {files: map[string][]byte{"helmet/vnvr-model.json": desc, "helmet/model.onnx": model, "__MACOSX/helmet/._vnvr-model.json": {1}}},
		"windows zip":  {files: map[string][]byte{`helmet\vnvr-model.json`: desc, `helmet\model.onnx`: model}},
		"extra files":  {files: map[string][]byte{"vnvr-model.json": desc, "model.onnx": model, "../../evil.txt": {1}, "/abs.txt": {1}}},
		"no manifest":  {files: map[string][]byte{"model.onnx": model}, want: "No vnvr-model.json in this .zip file."},
		"two packs":    {files: map[string][]byte{"a/vnvr-model.json": desc, "b/vnvr-model.json": desc}, want: "The .zip file holds more than one model pack."},
		"no model":     {files: map[string][]byte{"vnvr-model.json": desc}, want: "The model file {file} is not in the .zip file."},
		"model beside": {files: map[string][]byte{"a/vnvr-model.json": desc, "model.onnx": model}, want: "The model file {file} is not in the .zip file."},
		"bad json":     {files: map[string][]byte{"vnvr-model.json": []byte("{"), "model.onnx": model}, want: "vnvr-model.json is not valid: {error}"},
		"not a zip":    {raw: []byte("hello"), want: "This is not a .zip file VNVR can read."},
		"empty":        {raw: []byte{}, want: "This is not a .zip file VNVR can read."},
	} {
		t.Run(name, func(t *testing.T) {
			var calls []string
			r := newReg(t, okCheck(&calls))
			b := c.raw
			if b == nil {
				b = zipOf(t, c.files)
			}
			p := filepath.Join(t.TempDir(), "Pack.ZIP")
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
			d, err := r.AddFrom(ctx, p, "", false)
			if msg(err) != c.want {
				t.Fatalf("got %q, want %q", msg(err), c.want)
			}
			if c.want == "" {
				if d.ID != "helmet" || len(calls) != 1 {
					t.Fatalf("%+v %v", d, calls)
				}
				in, _ := os.ReadDir(filepath.Join(r.packsDir(), "helmet"))
				if len(in) != 2 {
					t.Fatalf("stored: %v", in)
				}
			}
			left, _ := filepath.Glob(filepath.Join(r.Dir, ".pack-*"))
			if len(left) != 0 {
				t.Fatalf("left behind: %v", left)
			}
		})
	}
}

func TestAddFromDamagedZip(t *testing.T) {
	r := newReg(t, okCheck(new([]string)))
	model := bytes.Repeat([]byte("vnvr"), 5000)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, _ := z.Create("vnvr-model.json")
	w.Write(manifestJSON(t, helmet()))
	w, _ = z.CreateHeader(&zip.FileHeader{Name: "model.onnx", Method: zip.Store})
	w.Write(model)
	z.Close()
	b := buf.Bytes()
	b[bytes.Index(b, model[:64])+100] ^= 0xff
	p := filepath.Join(t.TempDir(), "p.zip")
	os.WriteFile(p, b, 0o600)
	if _, err := r.AddFrom(context.Background(), p, "", false); msg(err) != "The .zip file is damaged." {
		t.Fatal(err)
	}
}

func TestReplacePack(t *testing.T) {
	ctx := context.Background()
	r := newReg(t, okCheck(new([]string)))
	m := helmet()
	src := writePack(t, m, []byte("one"))
	if _, err := r.AddFrom(ctx, src, "", false); err != nil {
		t.Fatal(err)
	}
	if err := r.Select(ctx, "helmet"); err != nil {
		t.Fatal(err)
	}
	u1, _ := r.Use(ctx, "helmet")
	next := writePack(t, m, []byte("two")) // same version, another file
	if _, err := r.AddFrom(ctx, next, "", false); !errors.Is(err, ErrExists) {
		t.Fatal(err)
	}
	if _, err := r.AddFrom(ctx, next, "", true); err != nil {
		t.Fatal(err)
	}
	u2, _ := r.Use(ctx, "helmet")
	if string(u1.Spec) == string(u2.Spec) {
		t.Fatal("cameras would keep the old file")
	}
	// One that does not load leaves the pack there is.
	r.Check = func(context.Context, string, string) (CheckResult, error) { return CheckResult{Error: "bad"}, nil }
	if _, err := r.AddFrom(ctx, writePack(t, m, []byte("three")), "", true); msg(err) != "The model did not load: {error}" {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(r.packsDir(), "helmet", "model.onnx")); string(b) != "two" {
		t.Fatalf("pack: %q", b)
	}
}

func TestAddFromAddress(t *testing.T) {
	ctx := context.Background()
	pack := zipOf(t, map[string][]byte{"vnvr-model.json": manifestJSON(t, helmet()), "model.onnx": []byte("x")})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path != "/p.zip" {
			http.NotFound(w, q)
			return
		}
		w.Write(pack)
	}))
	defer srv.Close()
	r := newReg(t, okCheck(new([]string)))
	for link, want := range map[string]string{
		"http://example.com/p.zip":          "Enter an address that starts with https://.",
		"file:///etc/passwd":                "Enter an address that starts with https://.",
		"https://user:pw@example.com/p.zip": "Enter an address that starts with https://.",
		"nonsense":                          "Enter an address that starts with https://.",
		// The real client: this computer and the LAN are refused.
		srv.URL + "/p.zip": "This address is on your local network. Download the file yourself and choose it from this computer.",
	} {
		if _, err := r.AddFrom(ctx, "", link, false); msg(err) != want {
			t.Errorf("%s: %v", link, err)
		}
	}
	if _, err := r.AddFrom(ctx, "/a.zip", "https://example.com/p.zip", false); msg(err) != "Choose a file or an address, not both." {
		t.Error(err)
	}
	r.HTTP = srv.Client()
	var done int64
	r.Progress = func(d, _ int64) { done = d }
	if _, err := r.AddFrom(ctx, "", srv.URL+"/none.zip", false); msg(err) != "The file could not be downloaded: {error}" {
		t.Error(err)
	}
	if _, err := r.AddFrom(ctx, "", srv.URL+"/p.zip", false); err != nil {
		t.Fatal(err)
	}
	if done != int64(len(pack)) {
		t.Errorf("progress %d of %d", done, len(pack))
	}
}

func TestStopDownload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Write([]byte("PK"))
		w.(http.Flusher).Flush()
		cancel()
		<-q.Context().Done()
	}))
	defer srv.Close()
	r := newReg(t, okCheck(new([]string)))
	r.HTTP = srv.Client()
	if _, err := r.AddFrom(ctx, "", srv.URL+"/p.zip", false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type market struct {
	*httptest.Server
	index string
	model []byte
	down  bool
}

func newMarket(t *testing.T, r *Registry) *market {
	t.Helper()
	m := &market{model: []byte("pet-model")}
	m.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch {
		case m.down:
			http.Error(w, "down", 500)
		case q.URL.Path == "/index.json":
			w.Write([]byte(m.index))
		default:
			w.Write(m.model)
		}
	}))
	t.Cleanup(m.Close)
	r.HTTP, r.MarketIndex, r.MarketFiles = m.Client(), m.URL+"/index.json", m.URL+"/files/"
	return m
}

func (m *market) entry(t *testing.T, id, version, minApp string) string {
	man := helmet()
	man.ID, man.Version = id, version
	sum := sha256.Sum256(m.model)
	man.SHA256 = hex.EncodeToString(sum[:])
	return fmt.Sprintf(`{"manifest":%s,"file":"%s/files/%s.onnx","bytes":9,"author":"a","homepage":"https://example.com","description":{"en":"x"},"minApp":%q}`, manifestJSON(t, man), m.URL, id, minApp)
}

func TestMarket(t *testing.T) {
	ctx := context.Background()
	r := newReg(t, okCheck(new([]string)))
	r.AppVersion = "0.8.0"
	m := newMarket(t, r)
	good := m.entry(t, "pets", "1.0.0", "0.8.0")
	m.index = `{"schema":1,"models":[` + strings.Join([]string{good, good, m.entry(t, "future", "1.0.0", "9.0.0"),
		strings.Replace(m.entry(t, "evil", "1.0.0", ""), m.URL+"/files/", "https://evil.example/", 1),
		strings.Replace(m.entry(t, "badfmt", "1.0.0", ""), "yolov8", "magic", 1), `{"manifest":5}`, m.entry(t, "../up", "1", "")}, ",") + `]}`
	got, err := r.Market(ctx, false)
	if err != nil || len(got.Models) != 2 || got.Models[0].Manifest.ID != "pets" || got.Models[1].Manifest.ID != "future" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := r.Install(ctx, "future", "1.0.0"); msg(err) != "This model needs VNVR {version} or newer." {
		t.Error(err)
	}
	if _, err := r.Install(ctx, "pets", "0.9.0"); msg(err) != "The library has another version now. Look at it again before installing." {
		t.Error(err)
	}
	if _, err := r.Install(ctx, "gone", "1.0.0"); msg(err) != "This model is no longer in the library." {
		t.Error(err)
	}
	d, err := r.Install(ctx, "pets", "1.0.0")
	if err != nil || !d.Market {
		t.Fatalf("%+v %v", d, err)
	}
	if err := r.Select(ctx, "pets"); err != nil {
		t.Fatal(err)
	}

	// A newer version takes its place while it is in use.
	m.model = []byte("pet-model-2")
	m.index = `{"schema":1,"models":[` + m.entry(t, "pets", "1.1.0", "") + `]}`
	if _, err := r.Market(ctx, true); err != nil {
		t.Fatal(err)
	}
	// A file that is not the reviewed one is refused, the old one stays.
	m.model = []byte("swapped")
	if _, err := r.Install(ctx, "pets", "1.1.0"); msg(err) != "The model file does not match the sha256 in vnvr-model.json." {
		t.Error(err)
	}
	if v, _ := r.FromMarket("pets"); v != "1.0.0" {
		t.Errorf("version %s", v)
	}
	m.model = []byte("pet-model-2")
	if d, err := r.Install(ctx, "pets", "1.1.0"); err != nil || d.Version != "1.1.0" {
		t.Fatalf("%+v %v", d, err)
	}

	// Offline: the last list, and it says so.
	m.down = true
	got, err = r.Market(ctx, true)
	if err != nil || !got.Offline || len(got.Models) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	os.Remove(filepath.Join(r.Dir, marketCache))
	if _, err := r.Market(ctx, false); msg(err) != "The library could not be reached. Check the internet connection." {
		t.Error(err)
	}
}

func TestMarketSpecialCases(t *testing.T) {
	ctx := context.Background()
	r := newReg(t, okCheck(new([]string)))
	m := newMarket(t, r)
	m.index = `{"schema":2,"models":[]}`
	if _, err := r.Market(ctx, false); msg(err) != "The library needs a newer VNVR. Update VNVR first." {
		t.Error(err)
	}
	m.index = `<html>`
	if _, err := r.Market(ctx, false); msg(err) != "The library's list could not be read." {
		t.Error(err)
	}
	// A pack of the user's own is never replaced by the library's.
	m.index = `{"schema":1,"models":[` + m.entry(t, "helmet", "2.0.0", "") + `]}`
	if _, err := r.AddPack(ctx, writePack(t, helmet(), []byte("mine"))); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Install(ctx, "helmet", "2.0.0"); msg(err) != "A model you added yourself has the same id. Remove it first." {
		t.Error(err)
	}
	// A clock set back does not keep an old list for ever.
	b, _ := json.Marshal(marketFile{Schema: 1, At: time.Now().Add(100 * time.Hour)})
	os.WriteFile(filepath.Join(r.Dir, marketCache), b, 0o600)
	if got, _ := r.Market(ctx, false); len(got.Models) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestNewerThan(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.8.0", "0.7.1", true}, {"0.8.0", "0.8.0", false}, {"0.8.0", "0.10.0", false}, {"1.0.0", "0.1.0-dev", false}, {"", "0.1.0", false}, {"v0.8.1", "0.8.0", true}} {
		if newerThan(c.a, c.b) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

// endsClean is a download whose server still ends it in order when the user
// stops it, before the connection is gone.
type endsClean struct{ stop context.CancelFunc }

func (e endsClean) RoundTrip(q *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, ContentLength: -1, Request: q, Body: io.NopCloser(readerFunc(func([]byte) (int, error) {
		e.stop()
		return 0, io.EOF
	}))}, nil
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func TestDownloadStoppedAtItsEnd(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	r := &Registry{Dir: t.TempDir(), HTTP: &http.Client{Transport: endsClean{stop}}}
	if _, err := r.AddFrom(ctx, "", "https://models.example/a.zip", false); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
