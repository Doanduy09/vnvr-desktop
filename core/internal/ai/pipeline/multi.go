package pipeline

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/track"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

const (
	// lightEvery is how often a model that reports neither people nor
	// vehicles looks at a camera: a phone, a cat or smoke does not need
	// every frame, and this is what makes several models on a camera cheap.
	lightEvery = 300 * time.Millisecond
	// retryFirst and retryMost bound the wait before a model that failed is
	// tried again.
	retryFirst = 30 * time.Second
	retryMost  = 5 * time.Minute
)

// Opened is a loaded model, ready to look at one channel's frames.
type Opened struct {
	Det     Detector
	Classes []vision.Class // what it reports
	// Slow models (a service in the LAN) are not waited for: they get a new
	// frame when they answered the last one.
	Slow bool
	// Current gives where it runs and its name now.
	Current func() (provider, model string)
	Close   func()
}

// Source is one model of a channel.
type Source struct {
	ID string
	// Zones are the areas it looks at; empty: the whole picture.
	Zones []string
	Open  func() (*Opened, error)
}

// Multi runs a channel's models side by side and gives the tracker one list
// of what they found. A model that cannot be loaded, fails or is slow does
// not hold up the others.
type Multi struct {
	// Sync waits for every model on every frame (recordings, tests).
	Sync bool
	// Scoped: Zones say where each model counts. Otherwise the channel's
	// areas count for all of them.
	Scoped bool

	src     []*source
	changed bool // a model came up or failed since the last States
}

type source struct {
	Source
	lines   []zone.Zone
	areas   []zone.Zone
	o       *Opened
	det     Detector
	opening chan opened
	running chan result
	lastRun time.Time
	err     error
	wait    time.Duration
	retryAt time.Time

	frames int
	total  time.Duration
}

type opened struct {
	o   *Opened
	err error
}

type result struct {
	dets []vision.Detection
	err  error
	took time.Duration
}

// NewMulti returns a channel's models. f gives the areas Source.Zones name;
// focus also looks closer around its counting lines (Engine.Focus).
func NewMulti(sources []Source, f *zone.Filter, focus bool) *Multi {
	m := &Multi{}
	for _, s := range sources {
		x := &source{Source: s}
		if f != nil {
			for _, z := range zone.Areas(f.Zones) {
				if slices.Contains(s.Zones, z.ID) {
					x.areas = append(x.areas, z)
				}
			}
			if focus {
				x.lines = zone.Lines(f.Zones)
			}
		}
		m.src = append(m.src, x)
	}
	return m
}

// open loads what is not loaded yet and is due.
func (m *Multi) open(now time.Time) {
	for _, s := range m.src {
		if s.o != nil {
			continue
		}
		if s.opening == nil {
			if now.Before(s.retryAt) {
				continue
			}
			ch := make(chan opened, 1)
			s.opening = ch
			go func() {
				o, err := s.Open()
				ch <- opened{o, err}
			}()
		}
		var r opened
		if m.Sync {
			r = <-s.opening
		} else {
			select {
			case r = <-s.opening:
			default:
				continue
			}
		}
		s.opening = nil
		if r.err != nil {
			m.fail(s, r.err, now)
			continue
		}
		s.o, s.err = r.o, nil
		s.det = s.wrap(r.o)
		m.changed = true
	}
}

// wrap gives the model the part of the frame it is there for.
func (s *source) wrap(o *Opened) Detector {
	ground := slices.ContainsFunc(o.Classes, func(c vision.Class) bool { return !c.Custom() })
	switch {
	case len(s.areas) > 0:
		return &Tiled{Inner: o.Det, Areas: s.areas, Ground: ground}
	case len(s.lines) > 0 && ground:
		return &Tiled{Inner: o.Det, Lines: s.lines, Whole: true}
	}
	return o.Det
}

func (m *Multi) fail(s *source, err error, now time.Time) {
	s.wait = min(max(s.wait*2, retryFirst), retryMost)
	s.err, s.retryAt = err, now.Add(s.wait)
	m.changed = true
}

// due reports whether s should see the frame of now.
func (s *source) due(now time.Time) bool {
	if s.o == nil || s.running != nil || now.Before(s.retryAt) {
		return false
	}
	if len(s.lines) == 0 && !slices.ContainsFunc(s.o.Classes, func(c vision.Class) bool { return !c.Custom() }) {
		// A little early rather than a whole frame late.
		return now.Sub(s.lastRun) >= lightEvery-50*time.Millisecond
	}
	return true
}

// Detect implements Detector.
func (m *Multi) Detect(img *vision.RGB) ([]vision.Detection, error) {
	d, _, err := m.DetectAt(time.Now(), img)
	return d, err
}

// DetectAt runs the models that are due on the frame of now. unseen tells
// the groups no model looked for this time: their tracks are not lost. The
// error wraps ErrSkipFrame when no model looked at the frame, and is final
// when none works.
func (m *Multi) DetectAt(now time.Time, img *vision.RGB) (dets []vision.Detection, unseen func(track.Group) bool, err error) {
	m.open(now)
	var started, answered []*source
	for _, s := range m.src {
		if !s.due(now) {
			continue
		}
		s.lastRun = now
		ch := make(chan result, 1)
		s.running = ch
		det := s.det
		go func() {
			t0 := time.Now()
			d, err := det.Detect(img)
			ch <- result{d, err, time.Since(t0)}
		}()
		if m.Sync || !s.o.Slow {
			started = append(started, s)
		}
	}
	take := func(s *source, r result) {
		s.running = nil
		switch {
		case errors.Is(r.err, ErrSkipFrame):
		case r.err != nil:
			m.fail(s, r.err, now)
		default:
			if s.err != nil {
				s.err, s.wait, m.changed = nil, 0, true
			}
			s.frames++
			s.total += r.took
			answered = append(answered, s)
			dets = append(dets, r.dets...)
		}
	}
	for _, s := range started {
		take(s, <-s.running)
	}
	for _, s := range m.src {
		if s.running == nil {
			continue
		}
		select {
		case r := <-s.running:
			take(s, r)
		default:
		}
	}
	if len(answered) == 0 {
		if err := m.dead(); err != nil {
			return nil, nil, err
		}
		return nil, nil, ErrSkipFrame
	}
	if len(answered) > 1 {
		dets = vision.NMS(dets, 0.45)
	}
	seen, known := map[track.Group]bool{}, map[track.Group]bool{}
	for _, s := range m.src {
		if s.o == nil || s.err != nil {
			continue
		}
		for _, c := range s.o.Classes {
			g := track.GroupOf(c)
			known[g] = true
			seen[g] = seen[g] || slices.Contains(answered, s)
		}
	}
	return dets, func(g track.Group) bool { return known[g] && !seen[g] }, nil
}

// dead is the error of a channel none of whose models works.
func (m *Multi) dead() error {
	var first error
	for _, s := range m.src {
		if s.err == nil {
			return nil
		}
		if first == nil {
			first = s.err
		}
	}
	return first
}

// Scope says where class c counts: anywhere, or in the areas ids. ok is
// false when the channel's areas count for every class.
func (m *Multi) Scope(c vision.Class) (ids []string, anywhere, ok bool) {
	if !m.Scoped {
		return nil, false, false
	}
	for _, s := range m.src {
		if s.o == nil || !slices.Contains(s.o.Classes, c) {
			continue
		}
		if len(s.Zones) == 0 {
			return nil, true, true
		}
		ids = append(ids, s.Zones...)
	}
	return ids, false, true
}

// Changed reports, once, that a model came up or failed.
func (m *Multi) Changed() bool {
	c := m.changed
	m.changed = false
	return c
}

// States sums up each model since the last call.
func (m *Multi) States() []proto.ModelState {
	out := make([]proto.ModelState, 0, len(m.src))
	for _, s := range m.src {
		st := proto.ModelState{ID: s.ID, Frames: s.frames}
		if s.frames > 0 {
			st.Ms = float64(s.total.Microseconds()) / 1000 / float64(s.frames)
		}
		if s.o != nil && s.o.Current != nil {
			st.Provider, st.Model = s.o.Current()
		}
		if s.err != nil {
			st.Error = s.err.Error()
		}
		st.Loading = s.o == nil && s.err == nil
		s.frames, s.total = 0, 0
		out = append(out, st)
	}
	return out
}

// Close lets go of the models, after what they are doing now.
func (m *Multi) Close() {
	for _, s := range m.src {
		go func(s *source) {
			if s.opening != nil {
				if r := <-s.opening; r.err == nil {
					s.o = r.o
				}
			}
			if s.running != nil {
				<-s.running
			}
			if s.o != nil && s.o.Close != nil {
				s.o.Close()
			}
		}(s)
	}
}

// AreaRegion is the part of a frame a model working in areas gets: their
// bounding box with some room around it, more above when what it looks for
// stands on the ground (the areas are where the feet and wheels are). ok is
// false when that is most of the frame anyway.
func AreaRegion(areas []zone.Zone, ground bool, w, h int) (r Region, ok bool) {
	r = Region{1, 1, 0, 0}
	for _, a := range areas {
		for _, p := range a.Points {
			r.X1, r.Y1 = math.Min(r.X1, p.X), math.Min(r.Y1, p.Y)
			r.X2, r.Y2 = math.Max(r.X2, p.X), math.Max(r.Y2, p.Y)
		}
	}
	if r.X2 < r.X1 || w <= 0 || h <= 0 {
		return Region{}, false
	}
	top := 0.06
	if ground {
		top = 0.25
	}
	r = Region{max(0, r.X1-0.06), max(0, r.Y1-top), min(1, r.X2+0.06), min(1, r.Y2+0.06)}.square(w, h).clamp()
	return r, (r.X2-r.X1)*(r.Y2-r.Y1) < 0.7
}
