// Package clipboxes makes a copy of a saved clip with what the AI saw drawn
// on its pictures: boxes, names, plates, counting lines and zones. The clip
// itself is never touched.
package clipboxes

import (
	"regexp"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/mediaclock"
)

// Box is one tracked object, its box normalised x1, y1, x2, y2.
type Box struct {
	ID    uint64
	Class string
	Rect  [4]float32
	Plate string
}

// Sample is what was in view at one moment of the clip.
type Sample struct {
	At    time.Duration
	Boxes []Box
}

// maxSamples bounds the memory of a long clip: two hours at ten pictures a second.
const maxSamples = 72000

// Timeline collects, while a clip is written, what the AI finds, in the
// clip's own time. Write the clip's bytes to it; safe for concurrent use.
type Timeline struct {
	clock mediaclock.Clock

	mu      sync.Mutex
	wait    []waiting // came before the clip's first picture
	samples []Sample
}

type waiting struct {
	at    time.Time
	boxes []Box
}

// Write learns the clip's clock from its bytes. It never fails.
func (t *Timeline) Write(p []byte) (int, error) {
	t.clock.See(p, time.Now())
	return len(p), nil
}

// Add notes what was found on the picture that reached this computer at at.
func (t *Timeline) Add(at time.Time, boxes []Box) {
	t.mu.Lock()
	defer t.mu.Unlock()
	zero, ok := t.clock.Zero()
	if !ok {
		if len(t.wait) == 64 {
			t.wait = t.wait[1:]
		}
		t.wait = append(t.wait, waiting{at, boxes})
		return
	}
	for _, w := range t.wait {
		t.put(w.at.Sub(zero), w.boxes)
	}
	t.wait = nil
	t.put(at.Sub(zero), boxes)
}

func (t *Timeline) put(at time.Duration, boxes []Box) {
	// Just before the clip still matters: a box moves from there.
	if at < -bridge || len(t.samples) >= maxSamples {
		return
	}
	t.samples = append(t.samples, Sample{at, boxes})
}

// Samples are the finds so far, oldest first.
func (t *Timeline) Samples() []Sample {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := slices.Clone(t.samples)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// The same rules as on the live picture (ui/src/lib/box-delay.ts).
const (
	bridge   = 700 * time.Millisecond // missed this long between two sightings: still followed
	ahead    = 300 * time.Millisecond // goes on by itself this long after the last sighting
	stale    = 500 * time.Millisecond // and stands still until this long after it
	speedMin = 150 * time.Millisecond // speed is taken over at least this long
)

func find(s Sample, id uint64) *Box {
	for i := range s.Boxes {
		if s.Boxes[i].ID == id {
			return &s.Boxes[i]
		}
	}
	return nil
}

func moved(a, b *Box, f float64) Box {
	out := *a
	for k := range out.Rect {
		out.Rect[k] += (b.Rect[k] - a.Rect[k]) * float32(f)
	}
	return out
}

// boxesAt is where the objects were at one moment, between the samples.
func boxesAt(samples []Sample, at time.Duration) []Box {
	i := sort.Search(len(samples), func(k int) bool { return samples[k].At > at }) - 1
	var out []Box
	seen := map[uint64]bool{}
	for k := i; k >= 0 && at-samples[k].At <= bridge; k-- {
		from := samples[k]
	boxes:
		for bi := range from.Boxes {
			b := &from.Boxes[bi]
			if seen[b.ID] {
				continue
			}
			seen[b.ID] = true
			for n := i + 1; n < len(samples) && samples[n].At-from.At <= bridge; n++ {
				if to := find(samples[n], b.ID); to != nil {
					m := moved(b, to, float64(at-from.At)/float64(samples[n].At-from.At))
					if to.Plate != "" {
						m.Plate = to.Plate
					}
					out = append(out, m)
					continue boxes
				}
			}
			age := at - from.At
			if k < i || i+1 < len(samples) || age > stale {
				continue // looked at again since, and not there
			}
			m := *b
			for n := k - 1; n >= 0 && from.At-samples[n].At <= bridge; n-- {
				d := from.At - samples[n].At
				if d < speedMin {
					continue
				}
				if was := find(samples[n], b.ID); was != nil {
					plate := m.Plate
					m = moved(was, b, 1+float64(min(age, ahead))/float64(d))
					m.Plate = plate
					break
				}
			}
			out = append(out, m)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

var validPlate = regexp.MustCompile(`^[0-9]{2}[A-Z][A-Z0-9]?[0-9]{4,5}$`)

// displayPlate writes a plate as it is printed (ui/src/lib/plates.ts).
func displayPlate(s string, motorbike bool) string {
	if len(s) < 7 || len(s) > 9 || !validPlate.MatchString(s) {
		return s
	}
	switch {
	case len(s) == 9:
		return s[:4] + "-" + s[4:7] + "." + s[7:]
	case len(s) == 8 && motorbike:
		return s[:4] + "-" + s[4:]
	case len(s) == 8:
		return s[:3] + "-" + s[3:6] + "." + s[6:]
	}
	return s[:3] + "-" + s[3:]
}
