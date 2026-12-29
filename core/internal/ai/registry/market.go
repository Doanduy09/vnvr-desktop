package registry

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The model market (github.com/vnvr-app/vnvr-market): people send a model as
// a pull request, its checks run the model, a maintainer reads and merges it.
// Merging copies the model file to the library's own release and writes the
// index, so a file does not change after it was reviewed.
const (
	MarketIndex   = "https://raw.githubusercontent.com/vnvr-app/vnvr-market/index/index.json"
	marketFiles   = "https://github.com/vnvr-app/vnvr-market/releases/download/"
	marketCache   = "market.json"
	marketMark    = "market.json" // in a pack's folder: it came from the library
	marketFresh   = 30 * time.Minute
	maxIndexBytes = 8 << 20
)

// MarketModel is an entry of the index.
type MarketModel struct {
	Manifest Manifest `json:"manifest"`
	// File is the model's address in the library's release, Bytes its size.
	File        string            `json:"file"`
	Bytes       int64             `json:"bytes"`
	Author      string            `json:"author"`
	Homepage    string            `json:"homepage,omitempty"`
	Description map[string]string `json:"description"`
	// MinApp is the oldest VNVR that runs it.
	MinApp string `json:"minApp,omitempty"`
}

// Classes are the VNVR classes it reports.
func (m MarketModel) Classes() []string { return classList(m.Manifest.Classes, m.Manifest.Labels) }

// Market is the index as last read.
type Market struct {
	Models  []MarketModel
	At      time.Time
	Offline bool
}

type marketFile struct {
	At     time.Time         `json:"at"`
	Schema int               `json:"schema"`
	Models []json.RawMessage `json:"models"`
}

func (r *Registry) indexURL() string { return cmp.Or(r.MarketIndex, MarketIndex) }
func (r *Registry) filesURL() string { return cmp.Or(r.MarketFiles, marketFiles) }

// Market reads the index: the copy on this computer while it is fresh, or
// when the library cannot be reached.
func (r *Registry) Market(ctx context.Context, refresh bool) (Market, error) {
	r.marketMu.Lock()
	defer r.marketMu.Unlock()
	path := filepath.Join(r.Dir, marketCache)
	var old marketFile
	have := false
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &old) == nil && old.Schema == 1 {
		have = true
		if age := time.Since(old.At); !refresh && age >= 0 && age < marketFresh {
			return r.parseMarket(old), nil
		}
	}
	f, err := r.fetchIndex(ctx)
	if err != nil {
		if !have {
			return Market{}, err
		}
		m := r.parseMarket(old)
		m.Offline = true
		return m, nil
	}
	if b, err := json.Marshal(f); err == nil && os.MkdirAll(r.Dir, 0o700) == nil {
		if os.WriteFile(path+".tmp", b, 0o600) == nil {
			_ = os.Rename(path+".tmp", path)
		}
	}
	return r.parseMarket(f), nil
}

func (r *Registry) fetchIndex(ctx context.Context) (marketFile, error) {
	var f marketFile
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, r.indexURL(), nil)
	if err != nil {
		return f, err
	}
	res, err := r.client().Do(q)
	if err != nil {
		return f, problem("The library could not be reached. Check the internet connection.")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxIndexBytes+1))
	if err != nil || res.StatusCode != http.StatusOK || len(b) > maxIndexBytes {
		return f, problem("The library could not be reached. Check the internet connection.")
	}
	if json.Unmarshal(b, &f) != nil {
		return f, problem("The library's list could not be read.")
	}
	if f.Schema != 1 {
		return f, problem("The library needs a newer VNVR. Update VNVR first.")
	}
	f.At = time.Now()
	return f, nil
}

// parseMarket leaves out entries this version cannot read.
func (r *Registry) parseMarket(f marketFile) Market {
	out := Market{At: f.At}
	seen := map[string]bool{}
	for _, raw := range f.Models {
		var m MarketModel
		if json.Unmarshal(raw, &m) != nil || !idRe.MatchString(m.Manifest.ID) || seen[m.Manifest.ID] || m.Manifest.Name == "" {
			continue
		}
		// A format this version does not know is listed when it says so.
		if m.Manifest.Validate() != nil && !newerThan(m.MinApp, r.AppVersion) {
			continue
		}
		if !isHex64(m.Manifest.SHA256) || !strings.HasPrefix(m.File, r.filesURL()) || strings.Contains(m.File, "..") {
			continue
		}
		if u, err := url.Parse(m.Homepage); err != nil || u.Scheme != "https" {
			m.Homepage = ""
		}
		seen[m.Manifest.ID] = true
		out.Models = append(out.Models, m)
	}
	return out
}

// TooNew: the model needs a newer VNVR than this one.
func (r *Registry) TooNew(m MarketModel) bool { return newerThan(m.MinApp, r.AppVersion) }

// newerThan compares x.y.z versions. A development build (0.1.0-dev) counts
// as the newest.
func newerThan(a, b string) bool {
	if a == "" || b == "" || strings.HasSuffix(b, "-dev") {
		return false
	}
	pa, pb := versionParts(a), versionParts(b)
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func versionParts(s string) (out [3]int) {
	s, _, _ = strings.Cut(strings.TrimPrefix(s, "v"), "-")
	for i, p := range strings.SplitN(s, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

// FromMarket says which version of a model came from the library, "" when the
// pack with that id came from elsewhere or there is none.
func (r *Registry) FromMarket(id string) (version, sha string) {
	var m struct{ Version, SHA256 string }
	if !idRe.MatchString(id) {
		return "", ""
	}
	b, err := os.ReadFile(filepath.Join(r.packsDir(), id, marketMark))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return "", ""
	}
	return m.Version, m.SHA256
}

// Install downloads a model of the library, or its newer version. version is
// the one the user saw.
func (r *Registry) Install(ctx context.Context, id, version string) (Detector, error) {
	mk, err := r.Market(ctx, false)
	if err != nil {
		return Detector{}, err
	}
	var m *MarketModel
	for i := range mk.Models {
		if mk.Models[i].Manifest.ID == id {
			m = &mk.Models[i]
		}
	}
	switch {
	case m == nil:
		return Detector{}, problem("This model is no longer in the library.")
	case m.Manifest.Version != version:
		return Detector{}, problem("The library has another version now. Look at it again before installing.")
	case r.TooNew(*m):
		return Detector{}, problem("This model needs VNVR {version} or newer.", "version", m.MinApp)
	}
	replace := false
	if d, err := r.find(ctx, id); err == nil {
		if v, _ := r.FromMarket(id); d.Kind != KindPack || v == "" {
			return Detector{}, problem("A model you added yourself has the same id. Remove it first.")
		}
		replace = true
	} else if !errors.Is(err, ErrNotFound) {
		return Detector{}, err
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return Detector{}, err
	}
	tmp, err := os.MkdirTemp(r.Dir, ".pack-")
	if err != nil {
		return Detector{}, err
	}
	defer os.RemoveAll(tmp)
	if err := r.download(ctx, m.File, filepath.Join(tmp, m.Manifest.File)); err != nil {
		return Detector{}, err
	}
	b, err := json.Marshal(m.Manifest)
	if err != nil {
		return Detector{}, err
	}
	if err := os.WriteFile(filepath.Join(tmp, manifestName), b, 0o600); err != nil {
		return Detector{}, err
	}
	mark, _ := json.Marshal(map[string]string{"Version": m.Manifest.Version, "SHA256": strings.ToLower(m.Manifest.SHA256)})
	return r.addPack(ctx, tmp, replace, mark)
}
