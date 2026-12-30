package pybox

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const maxUnpacked = 600 << 20

// fetch downloads Python, checks it and puts it in place whole.
func (b *Box) fetch(ctx context.Context) error {
	t, _ := b.pinned()
	ctx, end := context.WithTimeout(ctx, 20*time.Minute)
	defer end()
	dir := filepath.Dir(b.Home())
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dir), "download-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL, nil)
	if err != nil {
		return err
	}
	cl := b.Client
	if cl == nil {
		cl = http.DefaultClient
	}
	resp, err := cl.Do(req)
	if err != nil {
		return ErrDownload
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ErrDownload
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, &counter{b: b, total: t.Size}), io.LimitReader(resp.Body, t.Size+1))
	if err != nil || n != t.Size || hex.EncodeToString(h.Sum(nil)) != t.SHA256 {
		return ErrDownload
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	tmp := dir + ".new"
	defer os.RemoveAll(tmp)
	_ = os.RemoveAll(tmp)
	if err := unpack(f, tmp); err != nil {
		return err
	}
	_ = os.RemoveAll(dir)
	return os.Rename(tmp, dir)
}

type counter struct {
	b        *Box
	n, total int64
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	c.b.at(Progress{State: "python", Received: c.n, Total: c.total})
	return len(p), nil
}

var errArchive = errors.New("the Python archive holds something unexpected")

// unpack writes files, folders and links that stay inside dir.
func unpack(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	left := int64(maxUnpacked)
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := path.Clean(h.Name)
		if !filepath.IsLocal(name) {
			return errArchive
		}
		to := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(to, 0o755)
		case tar.TypeSymlink:
			if path.IsAbs(h.Linkname) || !filepath.IsLocal(path.Join(path.Dir(name), h.Linkname)) {
				return errArchive
			}
			err = os.Symlink(h.Linkname, to)
		case tar.TypeReg:
			if left -= h.Size; left < 0 {
				return errArchive
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o100 != 0 {
				mode = 0o755
			}
			var f *os.File
			if f, err = os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode); err == nil {
				_, err = io.Copy(f, tr)
				err = errors.Join(err, f.Close())
			}
		default:
			if !strings.HasPrefix(name, "pax") {
				return errArchive
			}
		}
		if err != nil {
			return err
		}
	}
}
