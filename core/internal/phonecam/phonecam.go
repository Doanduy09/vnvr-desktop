// Package phonecam makes the camera of a paired phone work like any other
// camera. The phone encodes H.264 and sends it over its session with this Hub
// (phonecam.data); here it becomes MPEG-TS and goes through the same loopback
// server as this computer's webcams (package webcam).
//
// The phone sends pictures only while something reads them; between times it
// just says it is still there.
package phonecam

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/webcam"
)

// Errors of the phone's calls.
var (
	ErrClosed = errors.New("phonecam: the camera was closed")
	ErrBad    = errors.New("phonecam: not H.264 video")
)

// Idle ends a feed whose phone went quiet: locked, or out of reach.
const Idle = 12 * time.Second

// MaxFrame bounds one picture.
const MaxFrame = 2 << 20

// Frame is one picture: H.264 with start codes (Annex B), at a time of the
// phone's own steady clock.
type Frame struct {
	MS   int64
	Data []byte
}

// Phones are the phones sending now, by client id.
type Phones struct {
	*webcam.Service

	mu    sync.Mutex
	feeds map[string]*Feed
	idle  time.Duration
}

// Feed is one phone's camera while it is open.
type Feed struct {
	p     *Phones
	id    string
	name  string
	timer *time.Timer

	mu     sync.Mutex
	closed chan struct{}
	ended  bool
	out    func([]byte) // nil: nobody is watching
	key    bool         // the reader still waits for a picture that stands on its own
	mux    muxer
}

// New starts the server the video engine reads phones from.
func New(o webcam.Options) (*Phones, error) {
	p := &Phones{feeds: map[string]*Feed{}, idle: Idle}
	o.Source = source{p}
	s, err := webcam.New("", o)
	if err != nil {
		return nil, err
	}
	p.Service = s
	return p, nil
}

// Open starts the feed of the phone with client id, in place of an earlier
// one of the same phone (it reconnected).
func (p *Phones) Open(id, name string) *Feed {
	f := &Feed{p: p, id: id, name: name, closed: make(chan struct{})}
	p.mu.Lock()
	old := p.feeds[id]
	p.feeds[id] = f
	f.timer = time.AfterFunc(p.idle, f.Close)
	p.mu.Unlock()
	if old != nil {
		old.Close()
	}
	return f
}

// Sending reports whether the phone's camera is open.
func (p *Phones) Sending(id string) bool { return p.feed(id) != nil }

// End closes the phone's camera, if it is open.
func (p *Phones) End(id string) {
	if f := p.feed(id); f != nil {
		f.Close()
	}
}

func (p *Phones) feed(id string) *Feed {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.feeds[id]
}

// Close ends the feed.
func (f *Feed) Close() {
	f.p.mu.Lock()
	if f.p.feeds[f.id] == f {
		delete(f.p.feeds, f.id)
	}
	f.timer.Stop()
	f.p.mu.Unlock()
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ended {
		f.ended = true
		close(f.closed)
	}
}

// Push takes the phone's next pictures (none: it is only still there). wanted
// tells the phone to send pictures, key that the next must stand on its own.
func (f *Feed) Push(frames []Frame) (wanted, key bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ended {
		return false, false, ErrClosed
	}
	f.timer.Reset(f.p.idle)
	for _, fr := range frames {
		if len(fr.Data) > MaxFrame {
			return false, false, ErrBad
		}
		k, ok := inspect(fr.Data)
		if !ok {
			return false, false, ErrBad
		}
		if f.out == nil || (f.key && !k) {
			continue
		}
		f.key = false
		f.out(f.mux.picture(fr.Data, fr.MS, k))
	}
	return f.out != nil, f.out != nil && f.key, nil
}

// source gives the phones to the server.
type source struct{ p *Phones }

func (s source) List(context.Context) ([]webcam.Device, error) {
	s.p.mu.Lock()
	defer s.p.mu.Unlock()
	l := make([]webcam.Device, 0, len(s.p.feeds))
	for id, f := range s.p.feeds {
		l = append(l, webcam.Device{ID: id, Name: f.name})
	}
	return l, nil
}

func (source) Modes(context.Context, string) ([]webcam.Mode, error) { return nil, nil }

func (s source) Run(ctx context.Context, id string, _ *webcam.Mode, out func([]byte)) error {
	f := s.p.feed(id)
	if f == nil {
		return webcam.ErrMissing
	}
	f.mu.Lock()
	f.out, f.key, f.mux = out, true, muxer{}
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.out = nil
		f.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-f.closed:
		return webcam.ErrMissing
	}
}
