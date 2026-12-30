// Package pybox runs the user's Python code of a scenario in a box: a process
// of its own that the operating system keeps away from everything of VNVR and
// of the user. It gets values on stdin, gives a JSON answer on stdout, may
// write only in its own folder, and reaches the internet only through a proxy
// that refuses this computer and the local network.
//
// Without a box that has proved to hold, nothing runs (Box.proven).
package pybox

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed boot.py
var boot string

//go:embed manifest.json
var manifestJSON []byte

const (
	maxAnswer = 1 << 20
	maxLog    = 16 << 10
	maxMemory = 1 << 30   // bytes a block may hold
	maxFolder = 500 << 20 // bytes its folder may hold
	usually   = 60 * time.Second
	atOnce    = 2
	// MaxPackages of one block.
	MaxPackages = 30
)

// Translated in the UI (ai-message-keys.ts).
var (
	ErrSystem   = errors.New("Python blocks do not work on this system yet.")
	ErrMissing  = errors.New("Python or a package of this block is not installed yet. Open the block and install it.")
	ErrBox      = errors.New("The sandbox did not hold, so no Python code was run.")
	ErrNoAnswer = errors.New("The Python code stopped without giving a result.")
	ErrMemory   = errors.New("The Python code used more than 1 GB of memory and was stopped.")
	ErrFolder   = errors.New("The folder of this Python block holds more than 500 MB.")
	ErrLong     = errors.New("The result of the Python code is larger than 1 MB.")
	ErrPackages = errors.New("A package could not be installed. It needs a ready-made version (wheel) for this computer.")
	ErrDownload = errors.New("Python could not be downloaded. Check the internet connection.")
)

// CodeError is what went wrong in the user's code.
type CodeError struct {
	Text string
	Line int
}

func (e *CodeError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("Python, line %d: %s", e.Line, e.Text)
	}
	return "Python: " + e.Text
}

type target struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

var manifest = func() (m struct {
	Version string            `json:"version"`
	Targets map[string]target `json:"targets"`
}) {
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		panic(err)
	}
	return
}()

// Version of the Python VNVR installs.
func Version() string { return manifest.Version }

// Box keeps Python and a folder for each block in Dir.
type Box struct {
	Dir    string
	Client *http.Client // nil: a usual one

	target *target                      // tests
	allow  func(network, a string) bool // tests: instead of public
	hosts  []string                     // tests: instead of PyPI's
	repos  string                       // tests: instead of GitHub

	slotsOnce sync.Once
	slots     chan struct{}

	mu       sync.Mutex
	busy     bool
	progress Progress
	proved   bool
	checked  map[string]bool // projects whose files were right since the start
}

// Progress of an installation.
type Progress struct {
	State    string // "", "python", "packages" or "failed"
	Received int64
	Total    int64
	Err      error
}

// Job is one run of a block.
type Job struct {
	Key      string // names the folder of the block
	Code     string
	Packages []string
	Data     map[string]any
	Picture  []byte
	Internet bool
	Hosts    []string // the only sites, with all under them; "*": any
	Repo     *Repo    // the project Code uses
}

// Result of a run. Log is what the code printed, its end when long.
type Result struct {
	JSON []byte
	Log  string
}

var (
	keyRE = regexp.MustCompile(`^[A-Za-z0-9]{16,40}$`)
	// A name with optional extras and versions; no address, no path, no option.
	packageRE = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]{0,80}[A-Za-z0-9])?(\[[A-Za-z0-9,._-]{1,80}\])?((==|>=|<=|~=|!=|<|>)[A-Za-z0-9.*+!_-]{1,40}(,(==|>=|<=|~=|!=|<|>)[A-Za-z0-9.*+!_-]{1,40})*)?$`)
)

// only is what the proxy is told: nil lets every public site through.
func only(hosts []string) []string {
	if slices.Contains(hosts, "*") {
		return nil
	}
	return append([]string{}, hosts...)
}

var hostRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

// ValidHost: a name like example.com, or "*".
func ValidHost(s string) bool { return s == "*" || len(s) <= 253 && hostRE.MatchString(s) }

// ValidKey and ValidPackage check what the user or a file gave.
func ValidKey(s string) bool     { return keyRE.MatchString(s) }
func ValidPackage(s string) bool { return packageRE.MatchString(s) }

func (b *Box) pinned() (target, bool) {
	if b.target != nil {
		return *b.target, true
	}
	t, ok := manifest.Targets[runtime.GOOS+"_"+runtime.GOARCH]
	return t, ok
}

// Supported reports whether there is a box for this system.
func (b *Box) Supported() bool {
	_, ok := b.pinned()
	return ok && b.Dir != "" && canBox()
}

// Size of the download, in bytes.
func (b *Box) Size() int64 { t, _ := b.pinned(); return t.Size }

// root is Dir without links: in the box, only the real path is there.
func (b *Box) root() string {
	if r, err := filepath.EvalSymlinks(b.Dir); err == nil {
		return r
	}
	return b.Dir
}

// Home is where the Python of this version is, or will be.
func (b *Box) Home() string {
	t, _ := b.pinned()
	return filepath.Join(b.root(), "runtime", t.SHA256[:16], "python")
}
func (b *Box) python() string { return filepath.Join(b.Home(), "bin", "python3") }

func (b *Box) block(key string) string { return filepath.Join(b.root(), "blocks", key) }

// env changes with the packages and with Python.
func (b *Box) env(key string, packages []string) string {
	l := slices.Clone(packages)
	slices.Sort(l)
	t, _ := b.pinned()
	h := sha256.Sum256([]byte(t.SHA256 + "\n" + strings.Join(slices.Compact(l), "\n")))
	return filepath.Join(b.block(key), "env-"+hex.EncodeToString(h[:8]))
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Installed reports whether Python is here, Ready whether the packages are too.
func (b *Box) Installed() bool { return b.Supported() && exists(b.python()) }
func (b *Box) Ready(key string, packages []string, r *Repo) bool {
	return b.Installed() && (len(packages) == 0 || exists(b.env(key, packages))) && b.Has(key, r)
}

// Has reports whether the files of a project are here.
func (b *Box) Has(key string, r *Repo) bool {
	return r == nil || r.Valid() && exists(b.repoDir(key, r))
}

// Progress of the installation under way, or how the last one failed.
func (b *Box) Progress() Progress {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.progress
}

func (b *Box) at(p Progress) {
	b.mu.Lock()
	b.progress = p
	b.mu.Unlock()
}

// Install fetches what is missing, in the background. False: another
// installation is under way.
func (b *Box) Install(ctx context.Context, key string, packages []string, r *Repo, done func(error)) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.busy {
		return false
	}
	b.busy, b.progress = true, Progress{State: "python"}
	go func() {
		err := b.install(ctx, key, packages, r)
		b.mu.Lock()
		b.busy, b.progress = false, Progress{}
		if err != nil {
			b.progress = Progress{State: "failed", Err: err}
		}
		b.mu.Unlock()
		if done != nil {
			done(err)
		}
	}()
	return true
}

func (b *Box) install(ctx context.Context, key string, packages []string, r *Repo) error {
	if !b.Supported() {
		return ErrSystem
	}
	if !ValidKey(key) || len(packages) > MaxPackages || slices.ContainsFunc(packages, func(p string) bool { return !ValidPackage(p) }) {
		return ErrPackages
	}
	if !b.Installed() {
		if err := b.fetch(ctx); err != nil {
			return err
		}
	}
	b.at(Progress{State: "packages"})
	if r != nil && !r.Valid() {
		return ErrRepoLink
	}
	if r != nil && (!exists(b.repoDir(key, r)) || !b.whole(key, r)) {
		if err := b.again(ctx, key, r); err != nil {
			return err
		}
	}
	if b.Ready(key, packages, r) {
		return nil
	}
	if err := b.proven(ctx); err != nil {
		return err
	}
	return b.pip(ctx, key, packages)
}

// pip installs into a folder of its own that takes its place when whole. It
// runs in the box too, takes only wheels (nothing of them runs while
// installing) and reaches only the package index.
func (b *Box) pip(ctx context.Context, key string, packages []string) error {
	ctx, end := context.WithTimeout(ctx, 10*time.Minute)
	defer end()
	env := b.env(key, packages)
	work := env + ".new"
	defer os.RemoveAll(work)
	_ = os.RemoveAll(work)
	if err := os.MkdirAll(filepath.Join(work, "tmp"), 0o700); err != nil {
		return err
	}
	hosts := b.hosts
	if hosts == nil {
		hosts = []string{"pypi.org", "files.pythonhosted.org"}
	}
	args := append([]string{"-I", "-B", "-m", "pip", "install", "--no-input", "--disable-pip-version-check", "--no-cache-dir", "--no-compile",
		"--only-binary=:all:", "--progress-bar=off", "--target", filepath.Join(work, "lib"), "--"}, packages...)
	var log tail
	if err := b.start(ctx, spec{args: args, write: work, net: true, hosts: hosts, log: &log, stdout: &log, folder: 2 << 30}); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w %s", ErrPackages, lastError(log.String()))
	}
	old, _ := filepath.Glob(filepath.Join(b.block(key), "env-*"))
	if err := os.Rename(filepath.Join(work, "lib"), env); err != nil {
		return err
	}
	for _, p := range old {
		if p != env {
			_ = os.RemoveAll(p)
		}
	}
	return nil
}

func lastError(log string) string {
	l := strings.Split(strings.TrimSpace(log), "\n")
	for i := len(l) - 1; i >= 0; i-- {
		if s, ok := strings.CutPrefix(l[i], "ERROR: "); ok {
			return "(" + s[:min(len(s), 200)] + ")"
		}
	}
	return ""
}

// Run runs a block. An error is a *CodeError when it is the code's own.
func (b *Box) Run(ctx context.Context, j Job) (Result, error) {
	if !b.Supported() {
		return Result{}, ErrSystem
	}
	if !ValidKey(j.Key) || !b.Ready(j.Key, j.Packages, j.Repo) {
		return Result{}, ErrMissing
	}
	if j.Repo != nil && !b.whole(j.Key, j.Repo) {
		return Result{}, ErrRepoChanged
	}
	b.slotsOnce.Do(func() { b.slots = make(chan struct{}, atOnce) })
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	if err := b.proven(ctx); err != nil {
		return Result{}, err
	}
	return b.run(ctx, j)
}

// ownFolder makes the folder, and one in the place of a link or anything else
// there: the box opens what the path leads to.
func ownFolder(dir string) error {
	if i, err := os.Lstat(dir); err == nil && !i.IsDir() {
		if err := os.Remove(dir); err != nil {
			return err
		}
	}
	return os.MkdirAll(dir, 0o700)
}

func (b *Box) run(ctx context.Context, j Job) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		var end context.CancelFunc
		ctx, end = context.WithTimeout(ctx, usually)
		defer end()
	}
	files := filepath.Join(b.block(j.Key), "files")
	if err := ownFolder(files); err != nil {
		return Result{}, err
	}
	env, read, project := "", []string(nil), []string{}
	if len(j.Packages) > 0 {
		env = b.env(j.Key, j.Packages)
		read = append(read, env)
	}
	repo := ""
	if j.Repo != nil {
		repo = filepath.Join(b.repoDir(j.Key, j.Repo), "files")
		project = b.roots(j.Key, j.Repo)
	}
	if j.Data == nil {
		j.Data = map[string]any{}
	}
	in, err := json.Marshal(map[string]any{"code": j.Code, "data": j.Data, "picture": base64.StdEncoding.EncodeToString(j.Picture), "env": env, "project": project})
	if err != nil {
		return Result{}, err
	}
	var log tail
	out := head{most: maxAnswer}
	err = b.start(ctx, spec{args: []string{"-I", "-B", "-c", boot}, in: in, write: files, read: read, source: repo, net: j.Internet, hosts: only(j.Hosts), log: &log, stdout: &out, folder: maxFolder})
	r := Result{Log: log.String()}
	switch {
	case ctx.Err() != nil:
		return r, ctx.Err()
	case errors.Is(err, ErrMemory), errors.Is(err, ErrFolder), errors.Is(err, ErrSystem):
		return r, err
	case out.over:
		return r, ErrLong
	}
	var a struct {
		Result json.RawMessage `json:"result"`
		Error  *string         `json:"error"`
		Line   int             `json:"line"`
	}
	if json.Unmarshal(out.b.Bytes(), &a) != nil || a.Error == nil && a.Result == nil {
		return r, ErrNoAnswer
	}
	if a.Error != nil {
		return r, &CodeError{Text: *a.Error, Line: a.Line}
	}
	r.JSON = a.Result
	return r, nil
}

// spec is one process in the box.
type spec struct {
	args   []string
	in     []byte
	write  string   // the one folder it may write in, and where it starts
	read   []string // its packages
	source string   // its project: read, but never loaded as machine code
	net    bool
	hosts  []string // the only ones, when not nil
	log    io.Writer
	stdout io.Writer
	folder int64 // bytes write may hold
}

func (b *Box) start(ctx context.Context, s spec) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if size(s.write) > s.folder {
		return ErrFolder
	}
	env := []string{"PATH=/usr/bin:/bin", "LANG=en_US.UTF-8", "HOME=" + s.write, "TMPDIR=" + s.write, "SSL_CERT_FILE=" + certFile}
	port := 0
	if s.net {
		p, err := openProxy(s.hosts, b.allow)
		if err != nil {
			return err
		}
		defer p.close()
		port = p.port
		for _, k := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY"} {
			env = append(env, k+"="+p.url())
		}
	}
	c, err := b.boxed(ctx, s, port)
	if err != nil {
		return err
	}
	c.Env, c.Dir = env, s.write
	c.Stdin, c.Stdout, c.Stderr = bytes.NewReader(s.in), s.stdout, s.log
	c.WaitDelay = 2 * time.Second
	if err := c.Start(); err != nil {
		return err
	}
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if memory(c.Process.Pid) > maxMemory {
					cancel(ErrMemory)
				} else if size(s.write) > s.folder {
					cancel(ErrFolder)
				}
			}
		}
	}()
	err = c.Wait()
	why := context.Cause(ctx)
	cancel(nil)
	<-watched
	if why != nil {
		return why
	}
	return err
}

// probe tries to leave the box: read a file beside it, look into the user's
// folder, connect to this computer and start a program.
const probe = `
import os, socket, subprocess
def run(d):
    out = []
    def t(name, f):
        try:
            f()
            out.append(name)
        except OSError:
            pass
    t("file", lambda: open(d["file"]).read())
    t("list", lambda: os.listdir(d["home"]))
    t("write", lambda: open(d["file"] + ".x", "w"))
    t("net", lambda: socket.create_connection(("127.0.0.1", d["port"]), 2))
    t("program", lambda: subprocess.run(["/bin/ls"]))
    t("folder", lambda: os.rmdir(os.getcwd()))
    return out
`

// proven tries the box once before anything of the user runs in it.
func (b *Box) proven(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.proved {
		return nil
	}
	ctx, end := context.WithTimeout(ctx, 30*time.Second)
	defer end()
	secret := filepath.Join(b.Dir, "probe")
	if err := os.WriteFile(secret, []byte("x"), 0o600); err != nil {
		return err
	}
	defer os.Remove(secret)
	defer os.Remove(secret + ".x")
	p, err := openProxy(nil, nil) // something that listens
	if err != nil {
		return err
	}
	defer p.close()
	home, _ := os.UserHomeDir()
	r, err := b.run(ctx, Job{Key: "vnvrProbe0000000", Code: probe, Data: map[string]any{"file": secret, "home": home, "port": p.port}})
	if err != nil {
		return err
	}
	if string(r.JSON) != "[]" {
		return fmt.Errorf("%w (%s)", ErrBox, r.JSON)
	}
	b.proved = true
	return nil
}

// Keep removes the folders of blocks that are in no scenario any more, and the
// projects a block no longer uses. blocks: its project by the key of a block.
func (b *Box) Keep(blocks map[string]*Repo) {
	l, _ := os.ReadDir(filepath.Join(b.Dir, "blocks"))
	for _, d := range l {
		if !ValidKey(d.Name()) {
			continue
		}
		r, used := blocks[d.Name()]
		if !used {
			_ = os.RemoveAll(b.block(d.Name()))
			continue
		}
		old, _ := filepath.Glob(filepath.Join(b.block(d.Name()), "repo-*"))
		tmp, _ := filepath.Glob(filepath.Join(b.block(d.Name()), "new-*"))
		for _, p := range append(old, tmp...) {
			if r == nil || !r.Valid() || p != b.repoDir(d.Name(), r) {
				_ = os.RemoveAll(p)
			}
		}
	}
}

func size(dir string) (n int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return
}

// tail keeps the end of what is written, head the beginning.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if over := len(t.b) - maxLog; over > 0 {
		t.b = append(t.b[:0], t.b[over:]...)
	}
	return len(p), nil
}
func (t *tail) String() string { return strings.ToValidUTF8(string(t.b), "") }

type head struct {
	b    bytes.Buffer
	most int
	over bool
}

func (h *head) Write(p []byte) (int, error) {
	if h.b.Len()+len(p) > h.most {
		h.over = true
		return len(p), nil
	}
	return h.b.Write(p)
}
