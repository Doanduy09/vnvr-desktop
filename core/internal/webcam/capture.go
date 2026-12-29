package webcam

import (
	"context"
	"errors"
	"sync"
	"time"
)

// capture is one open camera with its readers.
type capture struct {
	s      *Service
	id     string
	cancel context.CancelFunc
	done   chan struct{}

	mu      sync.Mutex
	readers map[*reader]struct{}
	ended   bool
	err     error
	last    time.Time
	timer   *time.Timer
	ts      splitter
}

// reader gets the stream from the next picture that stands on its own.
type reader struct {
	c       *capture
	data    chan []byte
	started bool
}

func (c *capture) join() *reader {
	r := &reader{c: c, data: make(chan []byte, 256)}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if c.ended {
		close(r.data)
		return r
	}
	c.readers[r] = struct{}{}
	return r
}

func (r *reader) close() {
	c := r.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.readers[r]; !ok {
		return
	}
	delete(c.readers, r)
	c.idleLocked()
}

// idleLocked closes the camera a moment after its last reader left.
func (c *capture) idleLocked() {
	if len(c.readers) > 0 || c.ended {
		return
	}
	if c.timer != nil {
		c.timer.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(c.s.idle, func() {
		// A reader joins with the service locked, so none can slip in.
		c.s.mu.Lock()
		defer c.s.mu.Unlock()
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.timer != t || len(c.readers) > 0 {
			return
		}
		if c.s.captures[c.id] == c {
			delete(c.s.captures, c.id)
			c.s.closing[c.id] = c.done
		}
		c.cancel()
	})
	c.timer = t
}

func (c *capture) failure() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		return ErrFailed
	}
	return c.err
}

func (c *capture) run(ctx context.Context, before chan struct{}) {
	defer close(c.done)
	defer c.cancel()
	if before != nil {
		<-before // one program at a time has the camera
	}
	err := c.open(ctx)
	if ctx.Err() == nil {
		c.s.log.Info("webcam: closed", "err", err)
	}
	c.s.mu.Lock()
	if c.s.captures[c.id] == c {
		delete(c.s.captures, c.id)
	}
	if c.s.closing[c.id] == c.done {
		delete(c.s.closing, c.id)
	}
	if ctx.Err() == nil {
		c.s.failed[c.id] = failure{err, time.Now()}
	}
	c.s.mu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended, c.err = true, err
	for r := range c.readers {
		close(r.data)
	}
	clear(c.readers)
}

func (c *capture) open(ctx context.Context) error {
	// The id must be one the system lists, never just what a caller sent.
	if _, err := c.s.Find(ctx, c.id); err != nil {
		return err
	}
	m := c.s.mode(ctx, c.id)
	rctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	c.mu.Lock()
	c.last = time.Now()
	c.mu.Unlock()
	// The first picture may wait for the user to allow the camera.
	limit := max(c.s.stall, 45*time.Second)
	if c.s.stall < time.Second {
		limit = c.s.stall // tests
	}
	go func() {
		t := time.NewTicker(max(c.s.stall/4, 10*time.Millisecond))
		defer t.Stop()
		for {
			select {
			case <-rctx.Done():
				return
			case <-t.C:
			}
			c.mu.Lock()
			quiet, wait := time.Since(c.last), limit
			if c.ts.keys > 0 {
				wait = c.s.stall
			}
			c.mu.Unlock()
			if quiet > wait {
				cancel(errStalled)
				return
			}
		}
	}()
	err := c.s.src.Run(rctx, c.id, m, func(b []byte) { c.write(b, m) })
	if errors.Is(context.Cause(rctx), errStalled) {
		return ErrFailed
	}
	if err == nil {
		err = ErrFailed
	}
	return err
}

var errStalled = errors.New("webcam: no data")

// write hands one piece of the stream to the readers.
func (c *capture) write(b []byte, m *Mode) {
	c.mu.Lock()
	first := c.ts.keys == 0
	c.last = time.Now()
	c.ts.push(b, func(chunk []byte, key bool) {
		for r := range c.readers {
			if !r.started && !key {
				continue
			}
			r.started = true
			select {
			case r.data <- chunk:
			default:
				// Too slow to keep up: it starts over rather than showing
				// a broken picture.
				delete(c.readers, r)
				close(r.data)
				c.idleLocked()
			}
		}
	})
	opened := first && c.ts.keys > 0
	c.mu.Unlock()
	if opened {
		c.s.mu.Lock()
		if m != nil {
			c.s.modes[c.id] = m
		}
		delete(c.s.failed, c.id)
		c.s.mu.Unlock()
		if m != nil {
			c.s.log.Info("webcam: open", "width", m.Width, "height", m.Height, "fps", m.FPS)
		}
	}
}
