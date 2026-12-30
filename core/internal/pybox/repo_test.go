package pybox

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const sha = "0123456789abcdef0123456789abcdef01234567"

// hub is a small GitHub: refs to commits, commits to files.
func hub(t *testing.T, b *Box, refs map[string]string, commits map[string]map[string]string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ref, ok := strings.CutPrefix(r.URL.Path, "/repos/an/news/commits/"); ok {
			if refs[ref] == "" {
				w.WriteHeader(http.StatusUnprocessableEntity)
			}
			_, _ = w.Write([]byte(refs[ref]))
			return
		}
		files, ok := commits[strings.TrimPrefix(r.URL.Path, "/an/news/tar.gz/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(archive(files))
	}))
	t.Cleanup(srv.Close)
	b.repos = srv.URL
}

func archive(files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	names := []string{}
	for n := range files {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		h := &tar.Header{Name: "news-x/" + n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg}
		if to, ok := strings.CutPrefix(files[n], "-> "); ok {
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, to, 0
		}
		_ = tw.WriteHeader(h)
		if h.Size > 0 {
			_, _ = tw.Write([]byte(files[n]))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

var news = map[string]string{
	"README.md":        "# News",
	"requirements.txt": "requests >= 2.0  # web\nold; python_version < '3.8'\ngit+https://x.vn/a\n",
	"news/__init__.py": "from .top import top\n",
	"news/top.py":      "import os\nHERE = os.path.dirname(__file__)\ndef top(n):\n    return [open(HERE + '/words.txt').read()] * n\n",
	"news/words.txt":   "tin",
	"news/evil.pyc":    "compiled",
	"news/x.so":        "machine",
	"news/odd.py":      "# coding: utf-7\n+AGE-\n",
	"passwd":           "-> /etc/passwd",
	"cli.py":           "import sys, json\nif __name__ == '__main__':\n    if len(sys.argv) < 2:\n        sys.exit('no city')\n    print(json.dumps({'city': sys.argv[1]}))\n",
}

func TestLink(t *testing.T) {
	for s, want := range map[string]string{
		"an/news": "an/news", "https://github.com/an/news.git": "an/news", " github.com/an/news/ ": "an/news", "https://github.com/an/news/tree/dev/a": "an/news dev/a",
		"https://evil.com/an/news": "", "https://github.com.evil.com/an/news": "", "https://x@github.com/an/news": "", "https://github.com/an": "", "an/..": "", "file:///an/news": "", "https://github.com/an/news/issues/1": "",
	} {
		n, rest, err := link(s)
		if got := strings.TrimSpace(n + " " + strings.Join(rest, "/")); got != want || (err != nil) != (want == "") {
			t.Error(s, got, err)
		}
	}
}

func TestWants(t *testing.T) {
	p, skipped := wants([]File{{Path: "requirements.txt", Text: news["requirements.txt"]}}, "")
	if strings.Join(p, " ") != "requests>=2.0" || strings.Join(skipped, " ") != "git+https://x.vn/a" {
		t.Error(p, skipped)
	}
	p, _ = wants([]File{{Path: "a/pyproject.toml", Text: "[project]\nname = \"x\"\ndependencies = [\n  \"httpx[http2]>=0.2,<1\", # y\n  'bs4',\n]\n[project.optional-dependencies]\ndev = [\"pytest\"]\n"}}, "a")
	if strings.Join(p, " ") != "httpx[http2]>=0.2,<1 bs4" {
		t.Error(p)
	}
	p, _ = wants([]File{{Path: "pyproject.toml", Text: "[tool.poetry.dependencies]\npython = \"^3.9\"\nrequests = \"^2.1\"\nrich = {version = \"*\", optional = true}\n"}}, "")
	if strings.Join(p, " ") != "requests>=2.1 rich" {
		t.Error(p)
	}
}

func TestProject(t *testing.T) {
	b := testBox(t)
	other := map[string]string{"news/top.py": "def top(n): return 0\n"}
	hub(t, b, map[string]string{"HEAD": sha, "feature/x": strings.Repeat("a", 40)}, map[string]map[string]string{sha: news, strings.Repeat("a", 40): other})
	p, err := b.Fetch(t.Context(), key, "https://github.com/an/news")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range p.Files {
		if f.Out {
			out = append(out, f.Path)
		} else if f.Text == "" && f.Size > 0 {
			t.Error("not shown", f.Path)
		}
	}
	slices.Sort(out)
	if strings.Join(out, " ") != "news/evil.pyc news/odd.py news/x.so passwd" || p.Repo.Commit != sha || !p.Repo.Valid() || strings.Join(p.Packages, " ") != "requests>=2.0" {
		t.Fatal(out, p.Repo, p.Packages)
	}
	r := p.Repo
	code := "from news import top\nfrom vnvr import script\ndef run(d):\n  return [top(2), script('cli.py', 'Huế')]"
	if got, err := run(t, b, Job{Code: code, Repo: &r}); err != nil || got != `[["tin", "tin"], {"city": "Huế"}]` {
		t.Fatal(got, err)
	}
	if _, err := run(t, b, Job{Code: "from vnvr import script\ndef run(d): script('cli.py')", Repo: &r}); err == nil || !strings.Contains(err.Error(), "no city") {
		t.Fatal(err)
	}
	// It can be read, not changed; nor can what lies beside it be seen.
	at := filepath.Join(b.repoDir(key, &r), "files", "news", "top.py")
	for _, c := range []string{"open(" + strconv.Quote(at) + ", 'a')", "import os; os.remove(" + strconv.Quote(at) + ")", "open(" + strconv.Quote(filepath.Join(b.repoDir(key, &r), "out.json")) + ")"} {
		if got, err := run(t, b, Job{Code: "def run(d):\n  " + c, Repo: &r}); err == nil || !strings.Contains(err.Error(), "PermissionError") {
			t.Error(c, got, err)
		}
	}
	// asyncio is what many projects use.
	if got, err := run(t, b, Job{Code: "import asyncio\nasync def f(): await asyncio.sleep(0); return 1\ndef run(d): return asyncio.run(f())"}); err != nil || got != "1" {
		t.Error(got, err)
	}

	// A branch with a slash, and a folder in it.
	q, err := b.Fetch(t.Context(), key, "https://github.com/an/news/tree/feature/x/news")
	if err != nil || q.Repo.Ref != "feature/x" || q.Repo.Dir != "news" || q.Repo.Sum == r.Sum {
		t.Fatal(q, err)
	}
	if got, err := run(t, b, Job{Code: "from top import top\ndef run(d): return top(1)", Repo: &q.Repo}); err != nil || got != "0" {
		t.Fatal(got, err)
	}
	if q, err = b.Fetch(t.Context(), key, "https://github.com/an/news/blob/feature/x/news/top.py"); err != nil || q.File != "news/top.py" || q.Repo.Dir != "news" {
		t.Fatal(q, err)
	}
	for _, s := range []string{"an/other", "https://github.com/an/news/tree/none", "https://github.com/an/news/tree/feature/x/none"} {
		if _, err := b.Fetch(t.Context(), key, s); !errors.Is(err, ErrRepoGone) {
			t.Error(s, err)
		}
	}

	// Kept for the block that uses it, and only the one it uses.
	b.Keep(map[string]*Repo{key: &r})
	if !b.Has(key, &r) || b.Has(key, &q.Repo) {
		t.Error("kept the wrong one")
	}
	// Elsewhere it comes again by its commit, and only as it was.
	const second = "bcdefghijklmnop12345"
	if err := b.install(t.Context(), second, nil, &r); err != nil || !b.Ready(second, nil, &r) {
		t.Fatal(err)
	}
	wrong := r
	wrong.Sum = strings.Repeat("0", 64)
	if err := b.install(t.Context(), second, nil, &wrong); !errors.Is(err, ErrRepoChanged) {
		t.Fatal(err)
	}
	// Files that changed on the disk do not run after the next start.
	if err := os.WriteFile(at, []byte("def top(n): return 'x'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.checked = nil
	if _, err := run(t, b, Job{Code: code, Repo: &r}); !errors.Is(err, ErrRepoChanged) {
		t.Fatal(err)
	}
}

func TestUnpackRepoRefuses(t *testing.T) {
	big := strings.Repeat("#", maxRepoCode/2+1)
	for want, files := range map[error]map[string]string{ErrRepoFiles: {"../../x.py": "a"}, ErrRepoLarge: {"a.py": big, "b.py": big}} {
		if _, err := unpackRepo(bytes.NewReader(archive(files)), filepath.Join(t.TempDir(), "x")); !errors.Is(err, want) {
			t.Error(want, err)
		}
	}
	if _, err := unpackRepo(bytes.NewReader(archive(map[string]string{"a\u202eb.py": "a"})), filepath.Join(t.TempDir(), "x")); !errors.Is(err, ErrRepoFiles) {
		t.Error(err)
	}
}

// A real project, only when asked for.
func TestGitHub(t *testing.T) {
	if os.Getenv("VNVR_TEST_PYPI") == "" {
		t.Skip("set VNVR_TEST_PYPI=1 to use the internet")
	}
	b := testBox(t)
	p, err := b.Fetch(t.Context(), key, "https://github.com/kurtmckee/feedparser")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(p.Repo, len(p.Files), p.Packages, p.Skipped)
	if err := b.install(t.Context(), key, p.Packages, &p.Repo); err != nil {
		t.Fatal(err)
	}
	got, err := run(t, b, Job{Code: "import feedparser\ndef run(d): return feedparser.parse(d['x']).entries[0].title", Packages: p.Packages, Repo: &p.Repo,
		Data: map[string]any{"x": "<rss version='2.0'><channel><item><title>Tin</title></item></channel></rss>"}})
	if err != nil || got != `"Tin"` {
		t.Fatal(got, err)
	}
}
