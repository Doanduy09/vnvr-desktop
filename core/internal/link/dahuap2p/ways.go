package dahuap2p

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/blackjid/dahua-p2p/dh"

	"github.com/vnvr-app/vnvr-desktop/core/internal/diag"
)

// way is how a device wants to be asked for a tunnel (see handshake).
type way string

const (
	wayUnknown way = ""
	wayLogin   way = "login"
	wayNoLogin way = "no-login"
	wayBefore  way = "before" // not known, but the device worked with an earlier version; never saved
)

// refusalRest is how long a device is left alone after it refused for another
// reason than the password: it refuses the right login too for a while (5 s
// later still, 40 s later no longer), and asking again could keep that up.
const refusalRest = 45 * time.Second

// ways remembers, by a hash of the serial number, how each device is asked.
type ways struct {
	mu   sync.Mutex
	path string // "": in memory only
	by   map[string]way
	rest map[string]rest
	now  func() time.Time
}

type rest struct {
	until time.Time
	err   error
}

func newWays() *ways {
	return &ways{by: map[string]way{}, rest: map[string]rest{}, now: time.Now}
}

// load reads the file. A missing or damaged one only means that devices are
// asked anew.
func (w *ways) load(path string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.path = path
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var by map[string]way
	if json.Unmarshal(b, &by) != nil {
		return
	}
	for k, v := range by {
		if v == wayLogin || v == wayNoLogin {
			w.by[k] = v
		}
	}
}

// get returns how to ask the device, and the refusal while it is left alone.
func (w *ways) get(serial string, adding bool) (way, error) {
	k := diag.SerialHash(serial)
	w.mu.Lock()
	defer w.mu.Unlock()
	known, met := w.by[k]
	if !met && !adding {
		known = wayBefore
	}
	if r, ok := w.rest[k]; ok {
		if w.now().Before(r.until) {
			return known, r.err
		}
		delete(w.rest, k)
	}
	return known, nil
}

// failed draws what it can from a failure. A device that refuses a login does
// answer it, so it gets the login first from now on. One that no longer
// answers the login is asked both ways again.
func (w *ways) failed(serial string, err error) {
	k := diag.SerialHash(serial)
	w.mu.Lock()
	defer w.mu.Unlock()
	var r *dh.RefusedError
	switch {
	case errors.As(err, &r):
		if r.LoginSent {
			w.by[k] = wayLogin
		}
		if notPassword(err) && !locked(err) {
			w.rest[k] = rest{w.now().Add(refusalRest), err}
		}
	case errors.Is(err, dh.ErrNoAnswerToLogin) && w.by[k] == wayLogin:
		w.by[k] = wayUnknown
	}
}

// learn keeps the way that worked.
func (w *ways) learn(serial string, worked way) error {
	k := diag.SerialHash(serial)
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.rest, k)
	if w.by[k] == worked {
		return nil
	}
	w.by[k] = worked
	if w.path == "" {
		return nil
	}
	b, err := json.Marshal(w.by)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(w.path), "p2p-ways-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), w.path)
}
