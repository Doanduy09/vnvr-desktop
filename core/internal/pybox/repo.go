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
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A project from GitHub is source to read and run, never more: one commit,
// checked by the sum of its files, without machine code or compiled Python,
// which nobody could read. Code in the box can read it but not change it.

const (
	maxRepoDownload = 30 << 20
	maxRepoUnpacked = 100 << 20
	maxRepoFiles    = 6000
	maxRepoCode     = 2 << 20 // of all .py files: a person is to read them
	maxShown        = 100 << 10
	maxAllShown     = 3 << 20
)

// Translated in the UI (ai-message-keys.ts).
var (
	ErrRepoLink    = errors.New("This is not the address of a project on github.com.")
	ErrRepoGone    = errors.New("GitHub does not have this project, branch or folder, or it is private.")
	ErrRepoNet     = errors.New("GitHub could not be reached. Try again later.")
	ErrRepoBusy    = errors.New("GitHub allows no more downloads from this network for now. Try again in an hour.")
	ErrRepoLarge   = errors.New("This project is too large for a Python block. Run it on its own and connect it with an API or a webhook.")
	ErrRepoFiles   = errors.New("This project has files VNVR cannot store safely.")
	ErrRepoChanged = errors.New("The files of this project are not the ones that were chosen. Bring the project in again.")
)

// Repo is one state of a project on GitHub.
type Repo struct {
	Name   string `json:"name"` // owner/name
	Commit string `json:"commit"`
	Sum    string `json:"sum"`           // of the files kept
	Ref    string `json:"ref,omitempty"` // branch or tag followed; empty: the usual branch
	Dir    string `json:"dir,omitempty"` // the folder used, when not all of it
}

// File of a project. Text is there when a person can read it.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Text string `json:"text,omitempty"`
	// Out: not kept, because it is machine code, compiled or a link.
	Out bool `json:"out,omitempty"`
}

// Project is what the user looks at before anything of it runs.
type Project struct {
	Repo  Repo   `json:"repo"`
	File  string `json:"file,omitempty"` // the address named this file
	Files []File `json:"files"`
	// Packages it asks for, and what it asks for that cannot be installed.
	Packages []string `json:"packages,omitempty"`
	Skipped  []string `json:"skipped,omitempty"`
}

var (
	repoRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	refRE  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._@+-]{0,99}(/[A-Za-z0-9_][A-Za-z0-9._@+-]{0,99}){0,3}$`)
	hexRE  = regexp.MustCompile(`^[0-9a-f]+$`)
)

func validRepoName(s string) bool {
	_, n, _ := strings.Cut(s, "/")
	return repoRE.MatchString(s) && n != "." && n != ".."
}

// goodPath: relative, inside, and shown as it is.
func goodPath(p string) bool {
	return len(p) <= 400 && utf8.ValidString(p) && filepath.IsLocal(p) && path.Clean(p) == p && !strings.Contains(p, `\`) &&
		!strings.ContainsFunc(p, func(r rune) bool { return !unicode.IsPrint(r) })
}

// Valid checks what a file or a caller gave.
func (r *Repo) Valid() bool {
	return validRepoName(r.Name) && len(r.Commit) == 40 && hexRE.MatchString(r.Commit) && len(r.Sum) == 64 && hexRE.MatchString(r.Sum) &&
		(r.Ref == "" || refRE.MatchString(r.Ref) && !strings.Contains(r.Ref, "..")) && (r.Dir == "" || r.Dir != "." && goodPath(r.Dir))
}

// link takes an address apart: the project and what follows /tree/ or /blob/.
func link(s string) (name string, rest []string, err error) {
	s = strings.TrimSpace(s)
	if repoRE.MatchString(s) {
		s = "https://github.com/" + s
	} else if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.User != nil || !slices.Contains([]string{"github.com", "www.github.com"}, strings.ToLower(u.Host)) {
		return "", nil, ErrRepoLink
	}
	l := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(l) < 2 {
		return "", nil, ErrRepoLink
	}
	name = l[0] + "/" + strings.TrimSuffix(l[1], ".git")
	if !validRepoName(name) {
		return "", nil, ErrRepoLink
	}
	if len(l) > 3 && slices.Contains([]string{"tree", "blob", "commit"}, l[2]) {
		rest = l[3:]
	} else if len(l) > 2 {
		return "", nil, ErrRepoLink
	}
	return name, rest, nil
}

func (b *Box) github(ctx context.Context, u, accept string, most int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, ErrRepoLink
	}
	req.Header.Set("User-Agent", "VNVR")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	cl := b.Client
	if cl == nil {
		cl = http.DefaultClient
	}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, 0, ErrRepoNet
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
	switch {
	case err != nil:
		return nil, 0, ErrRepoNet
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, 0, ErrRepoBusy
	case resp.StatusCode >= 500:
		return nil, 0, ErrRepoNet
	case int64(len(data)) > most:
		return nil, 0, ErrRepoLarge
	}
	return data, resp.StatusCode, nil
}

// commit a branch, tag or commit stands for; empty when there is none.
func (b *Box) commit(ctx context.Context, name, ref string) (string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	data, code, err := b.github(ctx, b.api()+"/repos/"+name+"/commits/"+ref, "application/vnd.github.sha", 1<<10)
	if err != nil {
		return "", err
	}
	if s := strings.TrimSpace(string(data)); code == http.StatusOK && len(s) == 40 && hexRE.MatchString(s) {
		return s, nil
	}
	return "", nil
}

func (b *Box) api() string {
	if b.repos != "" {
		return b.repos
	}
	return "https://api.github.com"
}
func (b *Box) archive(name, commit string) string {
	if b.repos != "" {
		return b.repos + "/" + name + "/tar.gz/" + commit
	}
	return "https://codeload.github.com/" + name + "/tar.gz/" + commit
}

// Fetch downloads the project at an address, as it is now, into the folder of
// a block. Nothing of it runs.
func (b *Box) Fetch(ctx context.Context, key, address string) (*Project, error) {
	if !b.Supported() {
		return nil, ErrSystem
	}
	if !ValidKey(key) {
		return nil, ErrRepoLink
	}
	name, rest, err := link(address)
	if err != nil {
		return nil, err
	}
	ctx, end := context.WithTimeout(ctx, 3*time.Minute)
	defer end()
	r := Repo{Name: name}
	// A branch may have slashes in it, so where it ends takes trying.
	at := 0
	for n := min(1, len(rest)); r.Commit == "" && n <= min(4, len(rest)); n++ {
		r.Ref, at = strings.Join(rest[:n], "/"), n
		if r.Ref != "" && (!refRE.MatchString(r.Ref) || strings.Contains(r.Ref, "..")) {
			return nil, ErrRepoGone
		}
		if r.Commit, err = b.commit(ctx, name, r.Ref); err != nil {
			return nil, err
		}
	}
	if r.Commit == "" {
		return nil, ErrRepoGone
	}
	sub := strings.Join(rest[at:], "/")
	if sub != "" && !goodPath(sub) {
		return nil, ErrRepoGone
	}
	tmp, err := b.download(ctx, key, &r)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	file := ""
	if sub != "" {
		i, err := os.Stat(filepath.Join(tmp, "files", filepath.FromSlash(sub)))
		if err != nil {
			return nil, ErrRepoGone
		}
		if r.Dir = sub; !i.IsDir() {
			file, r.Dir = sub, strings.TrimPrefix(path.Dir(sub), ".")
		}
	}
	if err := b.place(key, &r, tmp); err != nil {
		return nil, err
	}
	p, err := b.Project(key, &r)
	if err != nil {
		return nil, err
	}
	p.File = file
	return p, nil
}

func (b *Box) repoDir(key string, r *Repo) string {
	return filepath.Join(b.block(key), "repo-"+r.Sum[:16])
}

func (b *Box) place(key string, r *Repo, tmp string) error {
	to := b.repoDir(key, r)
	if exists(to) && sumOf(filepath.Join(to, "files")) == r.Sum {
		return nil
	}
	_ = os.RemoveAll(to)
	return os.Rename(tmp, to)
}

// again gets the very same files, for a scenario that came from elsewhere.
func (b *Box) again(ctx context.Context, key string, r *Repo) error {
	got := *r
	tmp, err := b.download(ctx, key, &got)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if got.Sum != r.Sum {
		return ErrRepoChanged
	}
	return b.place(key, r, tmp)
}

// download unpacks r.Commit into a new folder and fills in r.Sum. The folder
// has "files" and "out.json", the names of what was not kept.
func (b *Box) download(ctx context.Context, key string, r *Repo) (dir string, err error) {
	data, code, err := b.github(ctx, b.archive(r.Name, r.Commit), "", maxRepoDownload)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", ErrRepoGone
	}
	if err := os.MkdirAll(b.block(key), 0o700); err != nil {
		return "", err
	}
	if dir, err = os.MkdirTemp(b.block(key), "new-"); err != nil {
		return "", err
	}
	out, err := unpackRepo(bytes.NewReader(data), filepath.Join(dir, "files"))
	if err == nil {
		l, _ := json.Marshal(out)
		err = os.WriteFile(filepath.Join(dir, "out.json"), l, 0o600)
	}
	if err == nil {
		if r.Sum = sumOf(filepath.Join(dir, "files")); r.Sum == "" {
			err = ErrRepoFiles
		}
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

var (
	// What Python would load without anybody being able to read it.
	unreadable = regexp.MustCompile(`(?i)(^|/)__pycache__/|\.(pyc|pyo|pyd|so|dylib|dll|exe|bundle|pth|egg|whl)$|\.so\.[0-9.]+$`)
	codingRE   = regexp.MustCompile(`^[ \t\f]*#.*?coding[:=][ \t]*([-\w.]+)`)
)

func isPy(p string) bool { return strings.EqualFold(path.Ext(p), ".py") }

// plain: code Python reads as the same text a person sees. A coding line can
// make it something else.
func plain(b []byte) bool {
	for _, l := range bytes.SplitN(b, []byte("\n"), 3)[:min(2, bytes.Count(b, []byte("\n"))+1)] {
		if m := codingRE.FindSubmatch(l); m != nil && !slices.Contains([]string{"utf-8", "utf8", "ascii", "us-ascii", "utf-8-sig"}, strings.ReplaceAll(strings.ToLower(string(m[1])), "_", "-")) {
			return false
		}
	}
	return utf8.Valid(b) && !bytes.ContainsRune(b, 0)
}

func unpackRepo(r io.Reader, dir string) (out []File, err error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return nil, ErrRepoFiles
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	all, code, n := int64(0), int64(0), 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, ErrRepoFiles
		}
		if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == tar.TypeDir {
			continue
		}
		_, name, ok := strings.Cut(h.Name, "/") // the archive has one folder around everything
		if !ok || !goodPath(name) {
			return nil, ErrRepoFiles
		}
		if n++; n > maxRepoFiles {
			return nil, ErrRepoLarge
		}
		if h.Typeflag != tar.TypeReg || unreadable.MatchString(name) {
			out = append(out, File{Path: name, Size: h.Size, Out: true})
			continue
		}
		if all += h.Size; all > maxRepoUnpacked {
			return nil, ErrRepoLarge
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, ErrRepoFiles
		}
		if isPy(name) {
			if !plain(data) {
				out = append(out, File{Path: name, Size: h.Size, Out: true})
				continue
			}
			if code += h.Size; code > maxRepoCode {
				return nil, ErrRepoLarge
			}
		}
		to := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return nil, ErrRepoFiles
		}
		// Two names that are one on this disk are refused.
		f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, ErrRepoFiles
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
	}
}

// sumOf the names and contents under dir; empty when it cannot be told.
func sumOf(dir string) string {
	h, n := sha256.New(), 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !d.Type().IsRegular() {
			return ErrRepoFiles
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		s := sha256.Sum256(data)
		fmt.Fprintf(h, "%q %x\n", filepath.ToSlash(rel), s)
		n++
		return nil
	})
	if err != nil || n == 0 {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// whole reports whether the files are still the ones agreed to. Nothing in
// the box can write there, so once after each start is enough.
func (b *Box) whole(key string, r *Repo) bool {
	dir := b.repoDir(key, r)
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.checked[dir+r.Sum] {
		if sumOf(filepath.Join(dir, "files")) != r.Sum {
			return false
		}
		if b.checked == nil {
			b.checked = map[string]bool{}
		}
		b.checked[dir+r.Sum] = true
	}
	return true
}

// Project reads the files of r for the user to look at.
func (b *Box) Project(key string, r *Repo) (*Project, error) {
	if !ValidKey(key) || !r.Valid() || !exists(b.repoDir(key, r)) {
		return nil, ErrMissing
	}
	dir := filepath.Join(b.repoDir(key, r), "files")
	p := &Project{Repo: *r}
	// Names first, then code, so that other text never crowds it out.
	shown := int64(0)
	err := filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, at)
		f := File{Path: filepath.ToSlash(rel), Size: i.Size()}
		if isPy(rel) || f.Size <= maxShown && shown+f.Size <= maxAllShown-maxRepoCode {
			data, err := os.ReadFile(at)
			if err != nil {
				return err
			}
			if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
				f.Text = string(data)
				if !isPy(rel) {
					shown += f.Size
				}
			}
		}
		p.Files = append(p.Files, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	var out []File
	if data, err := os.ReadFile(filepath.Join(b.repoDir(key, r), "out.json")); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	p.Files = append(p.Files, out...)
	p.Packages, p.Skipped = wants(p.Files, r.Dir)
	return p, nil
}

// roots are the folders of a project Python imports from.
func (b *Box) roots(key string, r *Repo) []string {
	at := filepath.Join(b.repoDir(key, r), "files", filepath.FromSlash(r.Dir))
	l := []string{at}
	if src := filepath.Join(at, "src"); exists(src) {
		l = append(l, src)
	}
	return l
}

var (
	quotedRE  = regexp.MustCompile(`"([^"\n]*)"|'([^'\n]*)'`)
	poetryRE  = regexp.MustCompile(`^([A-Za-z0-9._-]+)\s*=\s*(?:\{.*?version\s*=\s*)?["']([^"']*)["']`)
	pyBelowRE = regexp.MustCompile(`python_(?:full_)?version\s*(<=?|==)\s*["']3\.(\d+)`)
)

// olderOnly: a marker like python_version < "3.8" leaves our 3.13 out.
func olderOnly(op, minor string) bool {
	n, _ := strconv.Atoi(minor)
	switch op {
	case "<":
		return n <= 13
	case "<=":
		return n < 13
	}
	return n != 13
}

// wants reads which packages a project asks for: requirements.txt, else
// pyproject.toml, of its folder or of the whole.
func wants(files []File, dir string) (packages, skipped []string) {
	text := map[string]string{}
	for _, f := range files {
		text[f.Path] = f.Text
	}
	add := func(s string) {
		s, marker, _ := strings.Cut(s, ";")
		if m := pyBelowRE.FindStringSubmatch(marker); m != nil && olderOnly(m[1], m[2]) {
			return // for an older Python
		}
		if m := strings.ReplaceAll(strings.ReplaceAll(marker, " ", ""), `"`, "'"); strings.Contains(m, "=='win32'") || strings.Contains(m, "=='Windows'") || strings.Contains(m, "=='linux'") || strings.Contains(m, "=='Linux'") || strings.Contains(m, "extra==") {
			return
		}
		s = strings.NewReplacer(" ", "", "\t", "", "(", "", ")", "").Replace(s)
		switch {
		case s == "" || slices.Contains(packages, s) || slices.Contains(skipped, s):
		case ValidPackage(s) && len(packages) < MaxPackages:
			packages = append(packages, s)
		case len(skipped) < 30:
			skipped = append(skipped, s[:min(len(s), 120)])
		}
	}
	for _, d := range slices.Compact([]string{dir, ""}) {
		if t := text[path.Join(d, "requirements.txt")]; t != "" {
			t = strings.ReplaceAll(strings.ReplaceAll(t, "\r", ""), "\\\n", " ")
			for l := range strings.Lines(strings.TrimPrefix(t, "\ufeff")) {
				l = strings.TrimSpace(l)
				if i := strings.Index(l, " #"); i >= 0 {
					l = l[:i]
				}
				if l == "" || l[0] == '#' {
					continue
				}
				l, _, _ = strings.Cut(l, " --hash")
				add(l)
			}
			return
		}
		if t := text[path.Join(d, "pyproject.toml")]; t != "" {
			section, in := "", false
			for l := range strings.Lines(t) {
				l = strings.TrimSpace(l)
				if strings.HasPrefix(l, "#") {
					continue
				}
				if !in && strings.HasPrefix(l, "[") {
					section = strings.Trim(l, "[] ")
					continue
				}
				if section == "tool.poetry.dependencies" {
					if m := poetryRE.FindStringSubmatch(l); m != nil && m[1] != "python" {
						v := strings.ReplaceAll(m[2], " ", "")
						if v == "*" {
							v = ""
						} else if v != "" && strings.ContainsRune("^~", rune(v[0])) && !strings.HasPrefix(v, "~=") {
							v = ">=" + v[1:]
						} else if v != "" && v[0] >= '0' && v[0] <= '9' {
							v = "==" + v
						}
						add(m[1] + v)
					}
					continue
				}
				if k, v, ok := strings.Cut(l, "="); section == "project" && !in && ok && strings.TrimSpace(k) == "dependencies" {
					in, l = true, strings.TrimPrefix(strings.TrimSpace(v), "[")
				}
				if in {
					rest := quotedRE.ReplaceAllStringFunc(l, func(q string) string { add(q[1 : len(q)-1]); return "" })
					rest, _, _ = strings.Cut(rest, "#")
					in = !strings.Contains(rest, "]")
				}
			}
			return
		}
	}
	return
}
