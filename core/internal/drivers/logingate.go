package drivers

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// refusedFor is how long a refused login is not tried again: devices lock an
// account for about this long after a few wrong ones.
const refusedFor = 30 * time.Minute

// LoginGate keeps a login that may be wrong for a service from locking the
// account: while it is not known to work only one caller tries it, and once
// refused it is not tried again for a while. K names the service and the login.
type LoginGate[K comparable] struct {
	mu sync.Mutex
	m  map[K]*gateState
}

type gateState struct {
	ok      bool
	first   chan struct{} // closed when the first try is over
	refusal error
	until   time.Time
}

// Refused is the refusal still in force for k, or nil.
func (g *LoginGate[K]) Refused(k K) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s := g.m[k]; s != nil && s.refusal != nil && time.Now().Before(s.until) {
		return s.refusal
	}
	return nil
}

// Do runs f, which logs in; refused tells its login failures from others.
func (g *LoginGate[K]) Do(ctx context.Context, k K, refused func(error) bool, f func() error) error {
	g.mu.Lock()
	s := g.m[k]
	if s == nil {
		s = &gateState{}
		if g.m == nil {
			g.m = map[K]*gateState{}
		}
		g.m[k] = s
	}
	var mine chan struct{}
	wait := s.first
	if !s.ok && wait == nil {
		mine = make(chan struct{})
		s.first = mine
	}
	g.mu.Unlock()
	if mine != nil {
		defer func() {
			g.mu.Lock()
			s.first = nil
			g.mu.Unlock()
			close(mine)
		}()
	} else if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
			return fmt.Errorf("%w: %w", ErrUnreachable, ctx.Err())
		}
	}
	if err := g.Refused(k); err != nil {
		return err
	}
	err := f()
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case err == nil:
		s.ok, s.refusal = true, nil
	case refused(err):
		s.ok, s.refusal, s.until = false, err, time.Now().Add(refusedFor)
	}
	return err
}
