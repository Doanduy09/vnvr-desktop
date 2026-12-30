package flows

import (
	"crypto/subtle"
	"errors"
	"regexp"
)

// A Call block starts its scenario when another system calls VNVR with its
// key. Who listens is internal/app/flowcalls.go.

var keyRE = regexp.MustCompile(`^[A-Za-z0-9_-]{24,64}$`)

// ErrPaused: nothing starts by itself now.
var ErrPaused = errors.New("scenarios are paused")

func (c *Cfg) checkCall() error {
	if c.Key != "" && !keyRE.MatchString(c.Key) || len(c.Pick) > MaxText {
		return bad("incoming call")
	}
	return nil
}

// Listens reports whether a scenario that is on waits to be called.
func Listens(l []Flow) bool {
	for i := range l {
		if f := &l[i]; f.On && f.Ready() {
			for _, n := range f.next(f.start().ID, Out) {
				if n.Type == Call && !n.Off {
					return true
				}
			}
		}
	}
	return false
}

// Called starts what waits for a call with this key, on each camera of the
// scenario. started counts the runs begun or waiting: none outside the hours
// or during the rest of the scenario.
func (e *Engine) Called(key string, body []byte) (known bool, started int, err error) {
	if !keyRE.MatchString(key) {
		return false, 0, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range e.flows {
		f := &e.flows[i]
		s := f.start()
		for _, n := range f.next(s.ID, Out) {
			if n.Type != Call || n.Off || subtle.ConstantTimeCompare([]byte(n.Cfg.Key), []byte(key)) != 1 {
				continue
			}
			known = true
			if e.o.Paused() {
				return true, 0, ErrPaused
			}
			data := picked(body, n.Cfg.Pick)
			for _, c := range s.Cfg.Cams {
				started += e.observe(Event{Type: Call, Cam: c, At: e.o.Now(), Data: data, Body: body, flow: f.ID, node: n.ID})
			}
		}
	}
	return known, started, nil
}
