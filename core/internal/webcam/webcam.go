// Package webcam makes the cameras of this computer (built in, USB, or a phone
// the operating system offers as one) work like any other camera. ffmpeg
// reads the camera and encodes H.264; the result is served as MPEG-TS over a
// loopback address only this process knows, and the video engine (go2rtc)
// reads it there. Live view, recording, AI and remote access then need to know
// nothing about webcams.
//
// The camera is open, and its light on, only while something reads it.
package webcam

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Why a camera cannot be used.
var (
	ErrMissing = errors.New("webcam: not connected to this computer")
	ErrDenied  = errors.New("webcam: the operating system does not allow it")
	ErrBusy    = errors.New("webcam: in use by another app")
	ErrFailed  = errors.New("webcam: no picture")
)

// Device is one camera of this computer. ID is the operating system's own and
// stays the same when the camera is plugged in again.
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Mode is a picture size and rate the camera offers.
type Mode struct {
	Width, Height int
	FPS           float64
	fps           string   // as the camera printed it
	input         []string // what selects the format (dshow)
}

// Source is how cameras are listed and opened: ffmpeg for those of this
// computer, a paired phone's own camera in package phonecam.
type Source interface {
	List(ctx context.Context) ([]Device, error)
	Modes(ctx context.Context, id string) ([]Mode, error)
	// Run writes MPEG-TS to out until ctx ends or the camera stops.
	Run(ctx context.Context, id string, m *Mode, out func([]byte)) error
}

// Options tune a Service; zero values are the defaults.
type Options struct {
	Logger *slog.Logger
	Idle   time.Duration // how long the camera stays open without a reader (5 s)
	Stall  time.Duration // a camera silent for so long is opened again (15 s)
	Source Source        // nil: the cameras of this computer
}

// Service opens the cameras.
type Service struct {
	log   *slog.Logger
	src   Source
	idle  time.Duration
	stall time.Duration

	ln    net.Listener
	srv   *http.Server
	token string

	listMu sync.Mutex
	listed []Device
	at     time.Time

	mu       sync.Mutex
	closed   bool
	captures map[string]*capture
	modes    map[string]*Mode
	failed   map[string]failure
	closing  map[string]chan struct{} // cameras still being let go of
}

type failure struct {
	err error
	at  time.Time
}

// retryAfter spaces attempts to open a camera that just failed.
const retryAfter = 2 * time.Second

// New starts the loopback server. ffmpeg is the program to use. It returns
// nil without an error where webcams are not supported (no ffmpeg, or an
// operating system without an H.264 encoder: Linux).
func New(ffmpeg string, o Options) (*Service, error) {
	if o.Source == nil {
		p := platform(ffmpeg)
		if p == nil {
			return nil, nil
		}
		o.Source = p
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	if o.Idle == 0 {
		o.Idle = 5 * time.Second
	}
	if o.Stall == 0 {
		o.Stall = 15 * time.Second
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		ln.Close()
		return nil, err
	}
	s := &Service{log: o.Logger, src: o.Source, idle: o.Idle, stall: o.Stall, ln: ln, token: hex.EncodeToString(b),
		captures: map[string]*capture{}, modes: map[string]*Mode{}, failed: map[string]failure{}, closing: map[string]chan struct{}{}}
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// Close closes every camera and waits until they are off.
func (s *Service) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	var cs []*capture
	for _, c := range s.captures {
		c.cancel()
		cs = append(cs, c)
	}
	s.mu.Unlock()
	_ = s.srv.Close()
	for _, c := range cs {
		<-c.done
	}
}

// List lists the cameras connected now.
func (s *Service) List(ctx context.Context) ([]Device, error) {
	s.listMu.Lock()
	defer s.listMu.Unlock()
	if !s.at.IsZero() && time.Since(s.at) < 2*time.Second {
		return slices.Clone(s.listed), nil
	}
	l, err := s.src.List(ctx)
	if err != nil {
		return nil, err
	}
	s.listed, s.at = l, time.Now()
	return slices.Clone(l), nil
}

// Find returns the connected camera with id, or ErrMissing.
func (s *Service) Find(ctx context.Context, id string) (Device, error) {
	l, err := s.List(ctx)
	if err != nil {
		return Device{}, err
	}
	for _, d := range l {
		if d.ID == id {
			return d, nil
		}
	}
	return Device{}, ErrMissing
}

// Test opens the camera and waits for its first picture. The operating system
// may ask the user for permission meanwhile.
func (s *Service) Test(ctx context.Context, id string) error {
	r, err := s.subscribe(id, true)
	if err != nil {
		return err
	}
	defer r.close()
	select {
	case _, ok := <-r.data:
		if !ok {
			return r.c.failure()
		}
		return nil
	case <-ctx.Done():
		return ErrFailed
	}
}

// Picture is the mode the camera was last opened with, if it was.
func (s *Service) Picture(id string) (Mode, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.modes[id]
	if m == nil {
		return Mode{}, false
	}
	return *m, true
}

// Address is where the video engine reads the camera. Secret: whoever has it
// can watch.
func (s *Service) Address(id string) string {
	return "http://" + s.ln.Addr().String() + "/" + s.token + "/" + hex.EncodeToString([]byte(id)) + ".ts"
}

// ServeHTTP serves one camera to the video engine.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, name, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	id, err := hex.DecodeString(strings.TrimSuffix(name, ".ts"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	rd, err := s.subscribe(string(id), false)
	if err != nil {
		http.Error(w, "camera not available", http.StatusServiceUnavailable)
		return
	}
	defer rd.close()
	rc := http.NewResponseController(w)
	started := false
	for {
		select {
		case b, ok := <-rd.data:
			if !ok {
				if !started {
					http.Error(w, "camera not available", http.StatusServiceUnavailable)
				}
				return
			}
			if !started {
				w.Header().Set("Content-Type", "video/mp2t")
				w.Header().Set("Cache-Control", "no-store")
				started = true
			}
			_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := w.Write(b); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

// subscribe adds a reader to the camera, opening it if it is closed. now
// skips the pause after a failure: the user is waiting for the answer.
func (s *Service) subscribe(id string, now bool) (*reader, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrFailed
	}
	c := s.captures[id]
	if c == nil {
		if f, ok := s.failed[id]; ok && !now && time.Since(f.at) < retryAfter {
			return nil, f.err
		}
		ctx, cancel := context.WithCancel(context.Background())
		c = &capture{s: s, id: id, cancel: cancel, done: make(chan struct{}), readers: map[*reader]struct{}{}}
		s.captures[id] = c
		go c.run(ctx, s.closing[id])
	}
	return c.join(), nil
}

func (s *Service) mode(ctx context.Context, id string) *Mode {
	s.mu.Lock()
	m := s.modes[id]
	s.mu.Unlock()
	if m != nil {
		return m
	}
	l, err := s.src.Modes(ctx, id)
	if err != nil {
		s.log.Info("webcam: modes", "err", err)
	}
	return choose(l)
}

// choose picks 1280x720 at 30 pictures a second, or the closest below it, or
// the smallest above. Nil: let the camera decide.
func choose(l []Mode) *Mode {
	var best *Mode
	score := func(m Mode) float64 {
		area := float64(m.Width * m.Height)
		const want = 1280 * 720
		v := area / want
		if v > 1 {
			v = 0.05 / v // too big: better than nothing, the smallest first
		}
		if m.FPS < 10 {
			v *= 0.2
		} else if m.FPS < 24 {
			v *= 0.7
		} else if m.FPS > 31 {
			v *= 0.95
		}
		return v
	}
	for i := range l {
		if l[i].Width > 0 && l[i].Height > 0 && (best == nil || score(l[i]) > score(*best)) {
			best = &l[i]
		}
	}
	return best
}
