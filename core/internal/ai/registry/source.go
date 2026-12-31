package registry

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	maxZipBytes  = MaxModelBytes + 16<<20
	maxZipFiles  = 1000
	downloadTime = 30 * time.Minute
)

// AddFrom adds a pack from a folder, a .zip on this computer, or the https
// address of a .zip. Either path or link is set.
// replace takes the place of a pack with the same id.
func (r *Registry) AddFrom(ctx context.Context, file, link string, replace bool) (Detector, error) {
	file, link = strings.TrimSpace(file), strings.TrimSpace(link)
	if link == "" && !strings.EqualFold(filepath.Ext(file), ".zip") {
		return r.addPack(ctx, file, replace, nil)
	}
	if link != "" && file != "" {
		return Detector{}, problem("Choose a file or an address, not both.")
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return Detector{}, err
	}
	tmp, err := os.MkdirTemp(r.Dir, ".pack-")
	if err != nil {
		return Detector{}, err
	}
	defer os.RemoveAll(tmp)
	if link != "" {
		file = filepath.Join(tmp, "pack.zip")
		if err := r.download(ctx, link, file); err != nil {
			return Detector{}, err
		}
	} else if fi, err := os.Stat(file); !filepath.IsAbs(file) || err != nil || !fi.Mode().IsRegular() {
		return Detector{}, problem("This file does not exist.")
	}
	dir := filepath.Join(tmp, "pack")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return Detector{}, err
	}
	if err := unzipPack(file, dir); err != nil {
		return Detector{}, err
	}
	return r.addPack(ctx, dir, replace, nil)
}

// unzipPack takes the description and the model it names out of a .zip into
// dir, and nothing else. They are at the top or in one folder.
func unzipPack(file, dir string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return problem("This is not a .zip file VNVR can read.")
	}
	defer z.Close()
	if len(z.File) > maxZipFiles {
		return problem("The .zip file holds too many files.")
	}
	byName := map[string]*zip.File{}
	var desc *zip.File
	for _, f := range z.File {
		n := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasPrefix(n, "__MACOSX/") || !f.Mode().IsRegular() {
			continue
		}
		byName[n] = f
		if path.Base(n) == manifestName && strings.Count(n, "/") <= 1 {
			if desc != nil {
				return problem("The .zip file holds more than one model pack.")
			}
			desc = f
		}
	}
	if desc == nil {
		return problem("No vnvr-model.json in this .zip file.")
	}
	if err := extract(desc, filepath.Join(dir, manifestName), maxManifest+1); err != nil {
		return err
	}
	m, err := readManifest(dir)
	if err != nil {
		return err
	}
	at := path.Dir(strings.ReplaceAll(desc.Name, `\`, "/"))
	mf := byName[path.Join(at, m.File)]
	if mf == nil {
		return problem("The model file {file} is not in the .zip file.", "file", m.File)
	}
	return extract(mf, filepath.Join(dir, m.File), MaxModelBytes)
}

// extract writes at most limit bytes: the size a .zip states is not trusted.
func extract(f *zip.File, dst string, limit int64) error {
	in, err := f.Open()
	if err != nil {
		return problem("This is not a .zip file VNVR can read.")
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if cerr := out.Close(); err == nil && cerr != nil {
		return cerr
	}
	switch {
	case errors.Is(err, zip.ErrChecksum), errors.Is(err, zip.ErrFormat), errors.Is(err, io.ErrUnexpectedEOF):
		return problem("The .zip file is damaged.")
	case err != nil:
		return err
	case n > limit:
		return problem("The model file is larger than 500 MB.")
	}
	return nil
}

var errNotPublic = errors.New("not a public address")

// publicOnly refuses connections to this computer and the local network, also
// after a redirect or a name that points there.
func publicOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := ap.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
		return errNotPublic
	}
	return nil
}

func (r *Registry) client() *http.Client {
	if r.HTTP != nil {
		return r.HTTP
	}
	return &http.Client{
		Timeout: downloadTime,
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 15 * time.Second, Control: publicOnly}).DialContext,
			DisableKeepAlives:     true,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
		CheckRedirect: func(q *http.Request, via []*http.Request) error {
			if q.URL.Scheme != "https" || len(via) > 5 {
				return errors.New("redirect refused")
			}
			return nil
		},
	}
}

func (r *Registry) download(ctx context.Context, link, dst string) error {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return problem("Enter an address that starts with https://.")
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return problem("Enter an address that starts with https://.")
	}
	res, err := r.client().Do(q)
	if errors.Is(err, errNotPublic) {
		return problem("This address is on your local network. Download the file yourself and choose it from this computer.")
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return problem("The file could not be downloaded: {error}", "error", trimErr(withoutURL(err)))
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return problem("The file could not be downloaded: {error}", "error", res.Status)
	}
	if res.ContentLength > maxZipBytes {
		return problem("The model file is larger than 500 MB.")
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(&counted{Reader: res.Body, total: max(res.ContentLength, 0), tell: r.Progress}, maxZipBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	// Stopped: the server may still have ended the download in order.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return problem("The file could not be downloaded: {error}", "error", trimErr(err))
	}
	if n > maxZipBytes {
		return problem("The model file is larger than 500 MB.")
	}
	return nil
}

// withoutURL leaves the address out of an error: it can hold a token.
func withoutURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// counted tells how much was read, a few times a second.
type counted struct {
	io.Reader
	done, total int64
	last        time.Time
	tell        func(done, total int64)
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.Reader.Read(b)
	c.done += int64(n)
	if c.tell != nil && (err != nil || time.Since(c.last) > 200*time.Millisecond) {
		c.last = time.Now()
		c.tell(c.done, c.total)
	}
	return n, err
}
