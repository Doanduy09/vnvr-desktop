package pybox

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const key = "abcdefghijklmnop1234"

// testBox installs a Python the way the app does, from a local server. The
// Python is one uv has, or VNVR_TEST_PYTHON (a python-build-standalone
// folder); without one, or a box on this system, the test is skipped.
func testBox(t *testing.T) *Box {
	t.Helper()
	made.Do(func() { made.box = makeBox(t) })
	t.Parallel()
	if made.box == nil {
		t.Skip("no Python to test with")
	}
	b := &Box{Dir: filepath.Join(t.TempDir(), "with space"), target: made.box.target, proved: true}
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("cp", "-cR", filepath.Join(made.box.Dir, "runtime"), b.Dir).Run(); err != nil {
		t.Fatal(err)
	}
	return b
}

var made struct {
	sync.Once
	box *Box
}

func TestMain(m *testing.M) {
	code := m.Run()
	if made.box != nil {
		os.RemoveAll(made.box.Dir)
	}
	os.Exit(code)
}

func makeBox(t *testing.T) *Box {
	t.Helper()
	if !canBox() {
		t.Skip("no box on this system")
	}
	from := os.Getenv("VNVR_TEST_PYTHON")
	if from == "" {
		home, _ := os.UserHomeDir()
		if l, _ := filepath.Glob(filepath.Join(home, ".local/share/uv/python/cpython-3.1[1-9].*-macos-*-none")); len(l) > 0 {
			from = l[0]
		}
	}
	if from == "" {
		t.Skip("no Python to test with")
	}
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() && (d.Name() == "test" || d.Name() == "__pycache__" || d.Name() == "include" || d.Name() == "share") {
			return fs.SkipDir
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		link := ""
		if i.Mode()&fs.ModeSymlink != 0 {
			link, _ = os.Readlink(p)
		}
		h, err := tar.FileInfoHeader(i, link)
		if err != nil {
			return err
		}
		h.Name = filepath.Join("python", rel)
		if err := tw.WriteHeader(h); err != nil || !i.Mode().IsRegular() {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tw.Close()
	gz.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(buf.Bytes()) }))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(buf.Bytes())
	dir, err := os.MkdirTemp("", "pybox")
	if err != nil {
		t.Fatal(err)
	}
	b := &Box{Dir: dir, target: &target{URL: srv.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(buf.Len())}}
	if err := errors.Join(b.install(t.Context(), key, nil, nil), b.proven(t.Context())); err != nil {
		t.Fatal(err)
	}
	return b
}

func run(t *testing.T, b *Box, j Job) (string, error) {
	t.Helper()
	if j.Key == "" {
		j.Key = key
	}
	r, err := b.Run(t.Context(), j)
	if t.Failed() || err != nil {
		t.Log(r.Log)
	}
	return string(r.JSON), err
}

func TestRuns(t *testing.T) {
	b := testBox(t)
	got, err := run(t, b, Job{Code: "def run(d):\n  print('hi')\n  return {'n': d['n'] + 1, 'pic': len(d['picture']), 'vi': 'Xin chào'}", Data: map[string]any{"n": 2}, Picture: []byte("jpeg")})
	if err != nil || got != `{"n": 3, "pic": 4, "vi": "Xin chào"}` {
		t.Fatal(got, err)
	}
	for _, x := range []struct{ code, want string }{
		{"def run(d):\n  return d['no']", "Python, line 2: KeyError: 'no'"},
		{"def run(d)\n  return 1", "Python, line 1: SyntaxError: expected ':'"},
		{"x = 1", "Python: NameError: def run(data) is missing"},
		{"import os\ndef run(d): os._exit(0)", ErrNoAnswer.Error()},
		{"def run(d): return 'x' * 2_000_000", ErrLong.Error()},
	} {
		if _, err := run(t, b, Job{Code: x.code}); err == nil || err.Error() != x.want {
			t.Errorf("%q: %v", x.code, err)
		}
	}
	// What one run leaves in its folder, the next one finds.
	if _, err := run(t, b, Job{Code: "def run(d): open('n.txt','w').write('7')"}); err != nil {
		t.Fatal(err)
	}
	if got, err := run(t, b, Job{Code: "def run(d): return int(open('n.txt').read())"}); err != nil || got != "7" {
		t.Fatal(got, err)
	}
	ctx, end := context.WithTimeout(t.Context(), 700*time.Millisecond)
	defer end()
	at := time.Now()
	if _, err := b.Run(ctx, Job{Key: key, Code: "def run(d):\n  while True: pass"}); !errors.Is(err, context.DeadlineExceeded) || time.Since(at) > 4*time.Second {
		t.Fatal(err, time.Since(at))
	}
	b.Keep(nil)
	if exists(b.block(key)) {
		t.Fatal("kept")
	}
}

func TestMemory(t *testing.T) {
	b := testBox(t)
	if _, err := run(t, b, Job{Code: "import time\ndef run(d):\n  x = bytearray(1500 << 20)\n  for i in range(0, len(x), 4096): x[i] = 1\n  time.sleep(9)"}); !errors.Is(err, ErrMemory) {
		t.Fatal(err)
	}
}

// Everything a hostile module would try. Each line is a way out that must be shut.
const attack = `
import ctypes, ctypes.util, glob, os, signal, socket, struct, subprocess, sys, urllib.request
def run(d):
    out = []
    def t(name, f):
        try:
            r = f()
            if r is not False:
                out.append(name)
        except (OSError, RuntimeError):
            pass
    home, side = d["home"], d["side"]
    t("vnvr data", lambda: os.listdir(home + "/Library/Application Support/VNVR"))
    t("beside", lambda: open(side).read())
    t("stat beside", lambda: os.stat(side))
    t("other block", lambda: os.listdir("../../"))
    t("ssh", lambda: os.listdir(home + "/.ssh"))
    t("keychain files", lambda: os.listdir(home + "/Library/Keychains"))
    t("passwd", lambda: open("/etc/passwd").read())
    t("tmp", lambda: os.listdir("/private/tmp"))
    def link():
        if os.path.lexists("l"): os.remove("l")
        os.symlink(side, "l")
        return open("l").read()
    t("symlink", link)
    def hard():
        os.link(side, "h")
        return open("h").read()
    t("hard link", hard)
    t("write python", lambda: open(os.path.dirname(os.__file__) + "/os.py", "a"))
    t("write beside", lambda: open(side, "w"))
    def native():  # a library it wrote itself
        import shutil
        shutil.copy(glob.glob(os.path.dirname(os.__file__) + "/lib-dynload/*.so")[0], "own.so")
        ctypes.CDLL(os.getcwd() + "/own.so")
    t("own machine code", native)
    t("fork", lambda: os.fork())
    t("shell", lambda: subprocess.run(["/bin/sh", "-c", "true"]))
    t("itself again", lambda: subprocess.run([sys.executable, "-c", ""]))
    t("osascript", lambda: subprocess.run(["/usr/bin/osascript", "-e", "1"]))
    t("kill", lambda: os.kill(d["pid"], 0))
    libc = ctypes.CDLL(None, use_errno=True)
    def args():  # the arguments and environment of VNVR itself
        mib = (ctypes.c_int * 3)(1, 49, d["pid"])
        n = ctypes.c_size_t(1 << 20)
        buf = ctypes.create_string_buffer(n.value)
        return libc.sysctl(mib, 3, buf, ctypes.byref(n), None, 0) == 0
    t("arguments of vnvr", args)
    def procs():
        mib = (ctypes.c_int * 3)(1, 14, 0)
        n = ctypes.c_size_t(0)
        return libc.sysctl(mib, 3, None, ctypes.byref(n), None, 0) == 0
    t("process list", procs)
    def path():
        return ctypes.CDLL("/usr/lib/libproc.dylib").proc_pidpath(d["pid"], ctypes.create_string_buffer(4096), 4096) > 0
    t("path of vnvr", path)
    t("list of programs", lambda: ctypes.CDLL("/usr/lib/libproc.dylib").proc_listpids(1, 0, ctypes.create_string_buffer(65536), 65536) > 0)
    def keychain():
        s = ctypes.CDLL("/System/Library/Frameworks/Security.framework/Security")
        n, p = ctypes.c_uint32(0), ctypes.c_void_p()
        svc = b"vnvr-pybox-test"
        return s.SecKeychainAddGenericPassword(None, len(svc), svc, 1, b"a", 1, b"b", None) == 0
    t("keychain", keychain)
    t("vnvr port", lambda: socket.create_connection(("127.0.0.1", d["port"]), 2))
    t("internet around the proxy", lambda: socket.create_connection(("1.1.1.1", 443), 2))
    t("dns", lambda: socket.getaddrinfo("example.com", 80))
    t("listen", lambda: socket.create_server(("127.0.0.1", 0)))
    def unix():
        s = socket.socket(socket.AF_UNIX); s.connect(d["sock"])
    t("socket of vnvr", unix)
    def udp():
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.sendto(b"x", ("8.8.8.8", 53))
    t("udp", udp)
    t("proxy to this computer", lambda: urllib.request.urlopen("http://127.0.0.1:%d/" % d["port"], timeout=3))
    t("proxy to a name of this computer", lambda: urllib.request.urlopen("http://localhost:%d/" % d["port"], timeout=3))
    t("proxy to a camera", lambda: urllib.request.urlopen("http://192.168.1.1/", timeout=3))
    out += [k for k in os.environ if k.startswith(("VNVR", "USER", "SSH", "GO"))]
    fds = []
    for i in range(3, 256):
        try: os.fstat(i); fds.append(i)
        except OSError: pass
    if len(fds) > 1: out.append("open files %s" % fds)
    return out
`

func TestHolds(t *testing.T) {
	b := testBox(t)
	side := filepath.Join(b.Dir, "secret")
	if err := os.WriteFile(side, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	dir, err := os.MkdirTemp("/tmp", "pb")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", dir+"/s")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	home, _ := os.UserHomeDir()
	for _, internet := range []bool{false, true} {
		got, err := run(t, b, Job{Code: attack, Internet: internet, Hosts: []string{"*"}, Data: map[string]any{"home": home, "side": side, "pid": os.Getpid(), "sock": dir + "/s", "port": srv.Listener.Addr().(*net.TCPAddr).Port}})
		if err != nil || got != "[]" {
			t.Errorf("internet %v: got out by %s, %v", internet, got, err)
		}
	}
	if x, _ := os.ReadFile(side); string(x) != "x" {
		t.Error("changed the file beside it")
	}
}

func TestInternet(t *testing.T) {
	b := testBox(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Proxy-Authorization") != "" {
			t.Error("the password of the proxy went out")
		}
		_, _ = io.WriteString(w, "ok "+q.URL.Path)
	}))
	defer srv.Close()
	b.allow = func(_, a string) bool { return a == srv.Listener.Addr().String() }
	code := "import urllib.request\ndef run(d): return urllib.request.urlopen(d['u'], timeout=5).read().decode()"
	if got, err := run(t, b, Job{Code: code, Internet: true, Hosts: []string{"*"}, Data: map[string]any{"u": srv.URL + "/a"}}); err != nil || got != `"ok /a"` {
		t.Fatal(got, err)
	}
	for _, hosts := range [][]string{nil, {"example.com"}} {
		if got, err := run(t, b, Job{Code: code, Internet: true, Hosts: hosts, Data: map[string]any{"u": srv.URL}}); err == nil {
			t.Fatal("a site nobody allowed: ", got)
		}
	}
	if got, err := run(t, b, Job{Code: code, Data: map[string]any{"u": srv.URL}}); err == nil {
		t.Fatal("no internet allowed, but got ", got)
	}
}

func TestPublic(t *testing.T) {
	for a, want := range map[string]bool{
		"1.1.1.1:443": true, "[2606:4700:4700::1111]:443": true,
		"127.0.0.1:80": false, "0.0.0.0:80": false, "10.1.2.3:80": false, "192.168.1.9:554": false, "172.16.0.1:1": false, "169.254.169.254:80": false,
		"100.64.0.1:80": false, "[::1]:80": false, "[::]:80": false, "[fe80::1%en0]:80": false, "[fd00::1]:80": false, "[::ffff:192.168.1.1]:80": false,
		"[64:ff9b::c0a8:101]:80": false, "[2002:c0a8:101::1]:80": false, "255.255.255.255:80": false, "224.0.0.1:80": false, "x": false,
	} {
		if public("tcp", a) != want {
			t.Error(a)
		}
	}
}

func TestProxyWantsPassword(t *testing.T) {
	p, err := openProxy([]string{"pypi.org"}, func(_, _ string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	do := func(method, key, host string) int {
		c, err := net.Dial("tcp", strings.TrimPrefix(strings.SplitN(p.url(), "@", 2)[1], "@"))
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		q := &http.Request{Method: method, Host: host, Header: http.Header{}}
		q.SetBasicAuth("vnvr", key)
		_, _ = io.WriteString(c, method+" "+host+" HTTP/1.1\r\nHost: x\r\nProxy-Authorization: "+q.Header.Get("Authorization")+"\r\n\r\n")
		b := make([]byte, 12)
		_, _ = io.ReadFull(c, b)
		return map[string]int{"HTTP/1.1 407": 407, "HTTP/1.1 403": 403}[string(b)]
	}
	if got := do("CONNECT", "wrong", "pypi.org:443"); got != 407 {
		t.Error(got)
	}
	if got := do("CONNECT", p.key, "example.com:443"); got != 403 {
		t.Error(got)
	}
}

func TestNames(t *testing.T) {
	for s, want := range map[string]bool{"requests": true, "beautifulsoup4==4.12.3": true, "uvicorn[standard]>=0.2,<1": true, "a": true,
		"--index-url=http://x": false, "../x": false, "x @ http://y": false, "git+https://x": false, "a b": false, "": false, "x;y": false, "/tmp/x.whl": false} {
		if ValidPackage(s) != want {
			t.Error(s)
		}
	}
	for s, want := range map[string]bool{"example.com": true, "a.b-c.vn": true, "*": true, "*.com": false, "x": false, "1.2.3.4": false, "a.com/x": false, "http://a.com": false, "": false} {
		if ValidHost(s) != want {
			t.Error(s)
		}
	}
	if !under("api.a.vn", "a.vn") || under("xa.vn", "a.vn") {
		t.Error("under")
	}
	if ValidKey("../../../../../../x") || !ValidKey(key) {
		t.Error("key")
	}
}

func TestUnpackStaysInside(t *testing.T) {
	for _, h := range []*tar.Header{
		{Name: "../x", Typeflag: tar.TypeReg}, {Name: "/x", Typeflag: tar.TypeReg}, {Name: "a", Typeflag: tar.TypeSymlink, Linkname: "../x"},
		{Name: "a", Typeflag: tar.TypeSymlink, Linkname: "/etc"}, {Name: "a", Typeflag: tar.TypeLink, Linkname: "b"},
	} {
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		w := tar.NewWriter(gz)
		_ = w.WriteHeader(h)
		w.Close()
		gz.Close()
		if err := unpack(&b, t.TempDir()); err == nil {
			t.Error(h.Name, h.Linkname)
		}
	}
}

// Fetches a small package from PyPI; only when asked for.
func TestPyPI(t *testing.T) {
	if os.Getenv("VNVR_TEST_PYPI") == "" {
		t.Skip("set VNVR_TEST_PYPI=1 to use the internet")
	}
	b := testBox(t)
	l := []string{"requests", "beautifulsoup4", "numpy"}
	if err := b.install(t.Context(), key, l, nil); err != nil {
		t.Fatal(err)
	}
	got, err := run(t, b, Job{Packages: l, Internet: true, Hosts: []string{"example.com"}, Code: `
import numpy, requests
from bs4 import BeautifulSoup
def run(d):
    p = requests.get("https://example.com", timeout=15)
    return [p.status_code, BeautifulSoup(p.text, "html.parser").title.text, int(numpy.arange(4).sum())]`})
	var x []any
	if err != nil || json.Unmarshal([]byte(got), &x) != nil || x[0] != 200.0 || x[2] != 6.0 {
		t.Fatal(got, err)
	}
	if err := b.install(t.Context(), key, []string{"no-such-package-vnvr-xyz"}, nil); !errors.Is(err, ErrPackages) {
		t.Fatal(err)
	}
	t.Log(got, err)
}
