package pipeline

import (
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/plate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/track"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

// plates is a finder with plates at fixed places; text is what each reads.
type plates struct {
	at   []vision.Box
	text string
}

func (f *plates) Locate(_ *vision.RGB, region vision.Box) (out []vision.Box, _ error) {
	for _, p := range f.at {
		if contains(region, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *plates) Find(_ *vision.RGB, region vision.Box, _ []vision.Box) (*plate.Plate, error) {
	boxes, _ := f.Locate(nil, region)
	if len(boxes) == 0 || f.text == "" {
		return nil, nil
	}
	probs := make([]float32, len(f.text))
	for i := range probs {
		probs[i] = 0.99
	}
	return &plate.Plate{Box: boxes[0], Read: plate.Read{Text: f.text, Probs: probs}}, nil
}

// picture is a grey frame of the given brightness.
func picture(level byte) *vision.RGB {
	img := vision.NewRGB(640, 480)
	for i := range img.Pix {
		img.Pix[i] = level
	}
	return img
}

func anchorFor(f *plates) *anchor {
	return newAnchor(&plateRun{c: plate.NewCollector(f, plate.Rules{})}, 0.6)
}

var (
	carBox   = vision.Box{X1: 100, Y1: 100, X2: 300, Y2: 300}
	carPlate = vision.Box{X1: 180, Y1: 240, X2: 220, Y2: 262}
)

func TestAnchorWeakVehicle(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       float32
	}{{"readable plate", "61A22122", 0.6}, {"a lamp", "", 0.3}} {
		a := anchorFor(&plates{at: []vision.Box{carPlate}, text: tc.text})
		got, _ := a.apply(time.Unix(0, 0), picture(200), []vision.Detection{{Box: carBox, Score: 0.3, Class: vision.Car}}, nil)
		if len(got) != 1 || got[0].Score != tc.want {
			t.Errorf("%s: %+v, want score %v", tc.name, got, tc.want)
		}
	}
}

func TestAnchorRider(t *testing.T) {
	a := anchorFor(&plates{at: []vision.Box{{X1: 185, Y1: 250, X2: 225, Y2: 275}}, text: "61F132211"})
	rider := vision.Box{X1: 150, Y1: 80, X2: 260, Y2: 300}
	got, _ := a.apply(time.Unix(0, 0), picture(200), []vision.Detection{{Box: rider, Score: 0.8, Class: vision.Person}}, nil)
	if len(got) != 1 || got[0].Class != vision.Motorcycle {
		t.Fatalf("got %+v, want a motorcycle", got)
	}
}

// In the dark a plate no detection covers is a vehicle once it moves; a
// plate that stays put (text on the picture, a parked car) never is.
func TestAnchorUncovered(t *testing.T) {
	for _, tc := range []struct {
		name string
		step float32
		want bool
	}{{"moving", 15, true}, {"still", 0, false}} {
		f := &plates{text: "61A22122"}
		a := anchorFor(f)
		seen := false
		for i := range 12 {
			x := 100 + tc.step*float32(i)
			f.at = []vision.Box{{X1: x, Y1: 200, X2: x + 40, Y2: 222}}
			got, _ := a.apply(time.Unix(0, int64(i)*200*int64(time.Millisecond)), picture(30), nil, nil)
			seen = seen || len(got) > 0
		}
		if seen != tc.want {
			t.Errorf("%s: vehicle = %v, want %v", tc.name, seen, tc.want)
		}
	}
}

// By day the whole frame is not searched.
func TestAnchorDay(t *testing.T) {
	f := &plates{text: "61A22122"}
	a := anchorFor(f)
	for i := range 6 {
		x := 100 + 15*float32(i)
		f.at = []vision.Box{{X1: x, Y1: 200, X2: x + 40, Y2: 222}}
		if got, _ := a.apply(time.Unix(0, int64(i)*200*int64(time.Millisecond)), picture(200), nil, nil); len(got) > 0 {
			t.Fatalf("frame %d: %+v", i, got)
		}
	}
}

// A frame the vehicles' model did not look at makes no vehicle of a plate.
func TestAnchorUnseen(t *testing.T) {
	for _, skipped := range []bool{false, true} {
		f := &plates{text: "61A22122"}
		a := anchorFor(f)
		made := false
		for i := range 12 {
			x := 100 + 15*float32(i)
			f.at = []vision.Box{{X1: x, Y1: 200, X2: x + 40, Y2: 222}}
			got, _ := a.applySeen(time.Unix(0, int64(i)*200*int64(time.Millisecond)), picture(30), nil, nil,
				func(g track.Group) bool { return skipped && g == track.GroupVehicle })
			made = made || len(got) > 0
		}
		if made == skipped {
			t.Errorf("skipped = %v: vehicle = %v", skipped, made)
		}
	}
}
