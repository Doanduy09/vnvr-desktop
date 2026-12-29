package color

import (
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/track"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

// The whole view goes with the object's own best frame, and only when asked for.
func TestPickerScene(t *testing.T) {
	frame := func(v byte) *vision.RGB {
		m := vision.NewRGB(1920, 1080)
		for i := range m.Pix {
			m.Pix[i] = v
		}
		return m
	}
	tr := func(id uint64, x, size float32) *track.Track {
		return &track.Track{ID: id, Group: track.GroupVehicle, Score: 0.9, Det: vision.Box{X1: x, Y1: 300, X2: x + size, Y2: 300 + size}}
	}
	p := NewPicker()
	p.Scenes = true
	p.Update(frame(10), []*track.Track{tr(1, 192, 384)})
	p.Update(frame(200), []*track.Track{tr(1, 192, 96), tr(2, 960, 192)}) // 1 is farther away now
	if s := p.best[1][0].scene; s == nil || s.W != SceneSide || s.H != 540 || s.Pix[0] != 10 {
		t.Fatalf("1 must keep its own best frame: %+v", s)
	}
	r, ok := p.Finish(2, vision.Car)
	if !ok || len(r.Scene) == 0 || r.At[0] != 0.5 || r.At[2] < 0.599 || r.At[2] > 0.601 {
		t.Errorf("2: %v %v", len(r.Scene), r.At)
	}
	p = NewPicker()
	p.Update(frame(10), []*track.Track{tr(1, 192, 384)})
	if r, _ := p.Finish(1, vision.Car); len(r.Scene) != 0 {
		t.Error("a scene nobody asked for")
	}
}
