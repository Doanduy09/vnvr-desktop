package pipeline

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/aitest"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/track"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

// as reports what aitest finds as one class; n counts the frames it saw and
// size is the width of the last one.
type as struct {
	class vision.Class
	n, w  atomic.Int32
	err   error
	gate  chan struct{} // answers only when told
}

func (d *as) Detect(img *vision.RGB) ([]vision.Detection, error) {
	if d.gate != nil {
		<-d.gate
	}
	d.n.Add(1)
	d.w.Store(int32(img.W))
	if d.err != nil {
		return nil, d.err
	}
	dets, err := aitest.Detector{}.Detect(img)
	for i := range dets {
		dets[i].Class = d.class
	}
	return dets, err
}

func from(id string, d *as, zones ...string) Source {
	return Source{ID: id, Zones: zones, Open: func() (*Opened, error) {
		return &Opened{Det: d, Classes: []vision.Class{d.class}, Slow: d.gate != nil}, nil
	}}
}

func class(t *testing.T, name string) vision.Class {
	t.Helper()
	c, err := vision.ClassNamed(name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

var (
	left  = zone.Zone{ID: "left", Points: []zone.Point{{X: 0.05, Y: 0.1}, {X: 0.35, Y: 0.1}, {X: 0.35, Y: 0.6}, {X: 0.05, Y: 0.6}}}
	right = zone.Zone{ID: "right", Points: []zone.Point{{X: 0.65, Y: 0.1}, {X: 0.95, Y: 0.1}, {X: 0.95, Y: 0.6}, {X: 0.65, Y: 0.6}}}
)

// playMulti shows a figure in the left area for 25 frames.
func playMulti(m *Multi, f *zone.Filter) ([]proto.Message, error) {
	m.Sync, m.Scoped = true, true
	frames := make(chan *vision.RGB)
	go func() {
		defer close(frames)
		for range 25 {
			frames <- aitest.Frame(320, 240, aitest.Object{Box: vision.Box{X1: 40, Y1: 40, X2: 70, Y2: 120}, Level: 240})
		}
	}()
	e := &Engine{NewDetector: func() Detector { return m }, StatsEvery: time.Hour}
	var out []proto.Message
	err := e.RunFiltered(context.Background(), f, frames, MediaClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 5), nil, func(m proto.Message) { out = append(out, m) })
	return out, err
}

func started(out []proto.Message) string {
	var s []string
	for _, m := range out {
		if m.Type == proto.TypeStart {
			s = append(s, m.Class)
		}
	}
	slices.Sort(s)
	return strings.Join(s, ",")
}

// Two models watch one camera, each its own area: only the one whose area the
// figure is in reports it, and it gets a cut-out, not the whole frame.
func TestMultiZones(t *testing.T) {
	phone, cat := &as{class: class(t, "phone")}, &as{class: class(t, "cat")}
	f := &zone.Filter{Zones: []zone.Zone{left, right}}
	m := NewMulti([]Source{from("a", phone, "left"), from("b", cat, "right")}, f, true)
	out, err := playMulti(m, f)
	if err != nil || started(out) != "phone" {
		t.Fatalf("started %q %v", started(out), err)
	}
	if w := phone.w.Load(); w >= 320 || w < 100 {
		t.Fatalf("the model got %d pixels of width", w)
	}
}

// A model for the whole picture is not held to the areas of the others.
func TestMultiWholeBesideZone(t *testing.T) {
	person, cat := &as{class: vision.Person}, &as{class: class(t, "cat")}
	f := &zone.Filter{Zones: []zone.Zone{right}}
	out, err := playMulti(NewMulti([]Source{from("a", person), from("b", cat, "right")}, f, true), f)
	if err != nil || started(out) != "person" {
		t.Fatalf("started %q %v", started(out), err)
	}
	// People every frame, the cat model about three times a second.
	if person.n.Load() != 25 || cat.n.Load() >= 25 || cat.n.Load() < 8 {
		t.Fatalf("frames: person %d, cat %d", person.n.Load(), cat.n.Load())
	}
}

// A model that breaks, or cannot be loaded, leaves the others working and is
// named in the stats; when none works the channel ends.
func TestMultiBroken(t *testing.T) {
	person, bad := &as{class: vision.Person}, &as{class: class(t, "cat"), err: errors.New("broken")}
	gone := Source{ID: "gone", Open: func() (*Opened, error) { return nil, errors.New("no file") }}
	out, err := playMulti(NewMulti([]Source{from("ok", person), from("bad", bad), gone}, nil, true), nil)
	if err != nil || started(out) != "person" {
		t.Fatalf("started %q %v", started(out), err)
	}
	var st []proto.ModelState
	for _, m := range out {
		if m.Type == proto.TypeStats {
			st = m.Models
		}
	}
	if len(st) != 3 || st[0].Error != "" || st[1].Error != "broken" || st[2].Error != "no file" {
		t.Fatalf("states %+v", st)
	}
	if bad.n.Load() != 1 {
		t.Fatalf("a broken model was asked %d times", bad.n.Load())
	}
	if _, err := playMulti(NewMulti([]Source{gone}, nil, true), nil); err == nil || err.Error() != "no file" {
		t.Fatalf("nothing works: %v", err)
	}
}

// A slow service does not hold up the others, and what it found stays known
// while it thinks.
func TestMultiSlow(t *testing.T) {
	person, slow := &as{class: vision.Person}, &as{class: class(t, "cat"), gate: make(chan struct{})}
	m := NewMulti([]Source{from("a", person), from("b", slow)}, nil, true)
	img := aitest.Frame(320, 240, aitest.Object{Box: vision.Box{X1: 40, Y1: 40, X2: 70, Y2: 120}, Level: 240})
	now := time.Now()
	deadline := now.Add(5 * time.Second)
	for m.src[0].o == nil || m.src[1].o == nil { // loading is not waited for either
		m.open(now)
		if time.Now().After(deadline) {
			t.Fatal("not loaded")
		}
		time.Sleep(time.Millisecond)
	}
	for i := range 5 {
		dets, unseen, err := m.DetectAt(now.Add(time.Duration(i)*200*time.Millisecond), img)
		if err != nil || len(dets) != 1 || dets[0].Class != vision.Person {
			t.Fatalf("frame %d: %+v %v", i, dets, err)
		}
		if g := track.GroupOf(slow.class); !unseen(g) || unseen(track.GroupOf(vision.Person)) {
			t.Fatal("only the slow model's class is unseen")
		}
	}
	slow.gate <- struct{}{}
	for i := 5; ; i++ {
		dets, _, err := m.DetectAt(now.Add(time.Duration(i)*200*time.Millisecond), img)
		if err != nil {
			t.Fatal(err)
		}
		if len(dets) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the slow answer never came")
		}
		time.Sleep(time.Millisecond)
	}
	close(slow.gate)
}

// The same person found by two models is one person.
func TestMultiMerges(t *testing.T) {
	a, b := &as{class: vision.Person}, &as{class: vision.Person}
	m := NewMulti([]Source{from("a", a), from("b", b)}, nil, true)
	m.Sync = true
	dets, _, err := m.DetectAt(time.Now(), aitest.Frame(320, 240, aitest.Object{Box: vision.Box{X1: 40, Y1: 40, X2: 70, Y2: 120}, Level: 240}))
	if err != nil || len(dets) != 1 {
		t.Fatalf("%+v %v", dets, err)
	}
}
