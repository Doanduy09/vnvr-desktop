package pipeline

import (
	"slices"
	"sort"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/plate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/track"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

// On a channel that reads plates, the plate holds the vehicle. At night the
// lit plate is often all that is clear: the object detector scores the
// vehicle too low to start a track, sees only the rider of a motorbike, or
// sees nothing. So:
//
//   - a weak vehicle detection with a plate in it may start a track;
//   - a person with a plate low in their box is a rider: their motorbike;
//   - in the dark the whole frame is searched for plates, and a moving,
//     readable plate that no detection covers is a vehicle of its own,
//     followed by its plate.
//
// A detector's plate box alone is not trusted: lamps and glare look like
// plates to it. A plate counts only once it reads as a civil plate. Text
// printed on the picture and parked vehicles keep a plate at one place;
// such places are left out.
const (
	// darkMean is the mean grey level under which a frame is night: only
	// then is the whole frame searched (it costs a detector run a tile).
	darkMean = 90
	// anchorLooks bounds the detections looked into for a plate per frame.
	anchorLooks = 4
	// tilesPerFrame of the scanCols x scanRows grid are searched each frame,
	// so every tile is seen at 2.5 per second on a 5 fps channel.
	scanCols, scanRows, tilesPerFrame = 3, 2, 3
	// stillFor is how long a plate at one spot makes the spot static.
	stillFor = 1500 * time.Millisecond
	// orphanGap is the longest time between the two sightings that show an
	// uncovered plate moving.
	orphanGap = 700 * time.Millisecond
	// lookAgain is how long a detection with no plate waits before it is
	// looked into again.
	lookAgain = 600 * time.Millisecond
	// holdFor is how long an anchored track is looked for by its plate
	// after the last time the plate was seen.
	holdFor = time.Second
)

// anchored is a track known to carry a plate, and where the plate lay in
// its box (fractions of the box).
type anchored struct {
	cx, cy, w, h float32
	seen         time.Time
}

type spot struct {
	box         vision.Box
	first, last time.Time
}

type anchor struct {
	c      *plate.Collector
	high   float32 // the score that starts a track
	tracks map[uint64]anchored
	spots  []spot // where plates have been, to tell static ones
	// pending are uncovered plates waiting to be seen to move.
	pending []spot
	// empty are detections looked into in vain lately.
	empty []spot
	tile  int
	off   bool
}

func newAnchor(p *plateRun, newScore float32) *anchor {
	if p == nil || !p.c.CanLocate() {
		return nil
	}
	return &anchor{c: p.c, high: newScore, tracks: map[uint64]anchored{}}
}

// found is a plate seen this frame.
type found struct {
	box  vision.Box
	used bool
}

// applySeen is apply on a frame some models may not have looked at. When the
// vehicles' model has not, a plate with no vehicle around it says nothing:
// the vehicle's track is kept as it is, and must not get a second one.
func (a *anchor) applySeen(now time.Time, img *vision.RGB, dets []vision.Detection, prev []*track.Track, unseen func(track.Group) bool) ([]vision.Detection, []anchorMark) {
	if unseen != nil && unseen(track.GroupVehicle) {
		return dets, nil
	}
	return a.apply(now, img, dets, prev)
}

// apply returns dets with the plates' say: boosted, riders turned into
// motorbikes, and vehicles added for uncovered plates. prev are the tracks
// alive after the last frame.
func (a *anchor) apply(now time.Time, img *vision.RGB, dets []vision.Detection, prev []*track.Track) ([]vision.Detection, []anchorMark) {
	if a == nil || a.off {
		return dets, nil
	}
	a.forget(now, prev)
	var marks []anchorMark
	var plates []found
	if meanGrey(img) < darkMean {
		regions := Grid(scanCols, scanRows, 0.15)
		for range tilesPerFrame {
			r := regions[a.tile%len(regions)]
			a.tile++
			plates = a.locate(now, img, vision.Box{X1: float32(r.X1) * float32(img.W), Y1: float32(r.Y1) * float32(img.H),
				X2: float32(r.X2) * float32(img.W), Y2: float32(r.Y2) * float32(img.H)}, plates)
		}
	}

	out := slices.Clone(dets)
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return out[order[i]].Score > out[order[j]].Score })
	looks := 0
	// plateIn finds the plate of a detection: one already seen this frame,
	// else a look inside it.
	plateIn := func(d vision.Box, fits func(vision.Box) bool) (vision.Box, bool) {
		for i := range plates {
			if !plates[i].used && fits(plates[i].box) && a.readable(img, plates[i].box) {
				plates[i].used = true
				return plates[i].box, true
			}
		}
		if looks >= anchorLooks || d.H() < 48 ||
			slices.ContainsFunc(a.empty, func(e spot) bool { return vision.IoU(e.box, d) >= 0.5 }) {
			return vision.Box{}, false
		}
		looks++
		for _, p := range a.locate(now, img, d, nil) {
			if fits(p.box) && a.readable(img, p.box) {
				plates = append(plates, found{p.box, true})
				return p.box, true
			}
		}
		a.empty = append(a.empty, spot{box: d, first: now})
		return vision.Box{}, false
	}

	// Vehicles first, so a car's plate is never given to a person by it.
	for _, i := range order {
		d := out[i]
		if !plate.PlateClass(d.Class) {
			continue
		}
		inside := func(p vision.Box) bool { return contains(d.Box, p) }
		if d.Score >= a.high {
			for j := range plates {
				if !plates[j].used && inside(plates[j].box) {
					plates[j].used = true
					marks = append(marks, anchorMark{d.Box, plates[j].box})
					break
				}
			}
			continue
		}
		if id, ok := a.held(prev, d.Box); ok {
			out[i].Score = a.high
			marks = append(marks, anchorMark{d.Box, a.plateBox(id, d.Box)})
			continue
		}
		if p, ok := plateIn(d.Box, inside); ok {
			out[i].Score = a.high
			marks = append(marks, anchorMark{d.Box, p})
		}
	}

	// Riders: a person with a plate low in their box and no two-wheeler
	// detected under them.
	for _, i := range order {
		d := out[i]
		if d.Class != vision.Person || hasBike(out, d.Box) {
			continue
		}
		reach := d.Box
		reach.Y2 = min(float32(img.H), reach.Y2+0.15*d.Box.H())
		under := func(p vision.Box) bool {
			x, y := (p.X1+p.X2)/2, (p.Y1+p.Y2)/2
			w := d.Box.W()
			return x > d.Box.X1+0.1*w && x < d.Box.X2-0.1*w && y > d.Box.Y1+0.45*d.Box.H() && y < reach.Y2 &&
				p.W() > 0.12*w && p.W() < 0.85*w
		}
		p, ok := plateIn(reach, under)
		if !ok {
			// A rider seen before stays one while the plate is hidden.
			if _, held := a.held(prev, d.Box); !held {
				continue
			}
		}
		box := d.Box
		if ok {
			box = union(d.Box, p)
		}
		// The person's track, if there is one, becomes the motorbike's.
		for _, t := range prev {
			if t.Group == track.GroupPerson && vision.IoU(t.Box, d.Box) >= 0.3 {
				t.Become(vision.Motorcycle)
				break
			}
		}
		out[i] = vision.Detection{Box: box, Score: max(d.Score, a.high), Class: vision.Motorcycle}
		if ok {
			marks = append(marks, anchorMark{box, p})
		}
	}

	// Anchored tracks no detection covers: look for their plate where
	// they should be now.
	for _, t := range prev {
		st, ok := a.tracks[t.ID]
		if !ok || covered(out, t.Box) || looks >= anchorLooks+2 {
			continue
		}
		looks++
		var best *found
		near := a.locate(now, img, t.Box.Expand(0.35), nil)
		was := a.plateBox(t.ID, t.Box)
		for i := range near {
			if dist(near[i].box, was) < 3*was.W() && (best == nil || dist(near[i].box, was) < dist(best.box, was)) {
				best = &near[i]
			}
		}
		if best == nil {
			continue
		}
		box := boxAround(st, best.box, img)
		out = append(out, vision.Detection{Box: box, Score: a.high, Class: t.Class()})
		marks = append(marks, anchorMark{box, best.box})
	}

	// Uncovered plates: a vehicle once seen to move and read.
	var waiting []spot
	for _, p := range plates {
		if p.used || insideAny(out, p.box) {
			continue
		}
		moved := false
		for _, q := range a.pending {
			d := dist(p.box, q.box)
			if now.Sub(q.first) <= orphanGap && d > 0.25*p.box.W() && d < 4*p.box.W() &&
				p.box.W() < 1.6*q.box.W() && q.box.W() < 1.6*p.box.W() {
				moved = true
				break
			}
		}
		if !moved {
			waiting = append(waiting, spot{box: p.box, first: now})
			continue
		}
		class, st, ok := a.verify(img, p.box)
		if !ok {
			continue
		}
		box := boxAround(st, p.box, img)
		out = append(out, vision.Detection{Box: box, Score: a.high, Class: class})
		marks = append(marks, anchorMark{box, p.box})
	}
	a.pending = append(waiting, slices.DeleteFunc(a.pending, func(q spot) bool { return now.Sub(q.first) > orphanGap })...)
	return out, marks
}

// readable reports whether the plate at p reads as a civil plate.
func (a *anchor) readable(img *vision.RGB, p vision.Box) bool {
	_, ok := a.c.Glance(img, p.Expand(0.6))
	return ok
}

// verify reads an uncovered plate: only a civil plate's text makes a
// vehicle. Its shape tells a motorbike from a car.
func (a *anchor) verify(img *vision.RGB, p vision.Box) (vision.Class, anchored, bool) {
	text, ok := a.c.Glance(img, p.Expand(0.6))
	if !ok {
		return 0, anchored{}, false
	}
	// Motorbikes print two characters over the series line: 9 in all.
	if len(text) == 9 && text[2:4] != "LD" && text[2:4] != "RM" {
		return vision.Motorcycle, anchored{cx: 0.5, cy: 0.7, w: 0.32, h: 0.14}, true
	}
	return vision.Car, anchored{cx: 0.5, cy: 0.68, w: 0.2, h: 0.12}, true
}

// boxAround is the box of a vehicle whose plate is at p and lies as st says.
func boxAround(st anchored, p vision.Box, img *vision.RGB) vision.Box {
	w, h := p.W()/max(st.w, 0.05), p.H()/max(st.h, 0.05)
	x, y := (p.X1+p.X2)/2-st.cx*w, (p.Y1+p.Y2)/2-st.cy*h
	return vision.Box{X1: max(x, 0), Y1: max(y, 0), X2: min(x+w, float32(img.W)), Y2: min(y+h, float32(img.H))}
}

// anchorMark is a detection that has a plate this frame.
type anchorMark struct{ det, plate vision.Box }

// learn records which tracks the marked detections went to.
func (a *anchor) learn(now time.Time, marks []anchorMark, alive []*track.Track) {
	if a == nil {
		return
	}
	for _, m := range marks {
		for _, t := range alive {
			if t.Lost || t.Det != m.det || m.det.W() <= 0 || m.det.H() <= 0 {
				continue
			}
			a.tracks[t.ID] = anchored{
				cx:   ((m.plate.X1+m.plate.X2)/2 - m.det.X1) / m.det.W(),
				cy:   ((m.plate.Y1+m.plate.Y2)/2 - m.det.Y1) / m.det.H(),
				w:    m.plate.W() / m.det.W(),
				h:    m.plate.H() / m.det.H(),
				seen: now,
			}
		}
	}
}

// held reports the anchored track that the box continues.
func (a *anchor) held(prev []*track.Track, box vision.Box) (uint64, bool) {
	for _, t := range prev {
		if _, ok := a.tracks[t.ID]; ok && vision.IoU(t.Box, box) >= 0.3 {
			return t.ID, true
		}
	}
	return 0, false
}

func (a *anchor) plateBox(id uint64, box vision.Box) vision.Box {
	st := a.tracks[id]
	w, h := st.w*box.W(), st.h*box.H()
	x, y := box.X1+st.cx*box.W()-w/2, box.Y1+st.cy*box.H()-h/2
	return vision.Box{X1: x, Y1: y, X2: x + w, Y2: y + h}
}

// forget drops tracks that are gone or whose plate has not been seen lately,
// and old spots.
func (a *anchor) forget(now time.Time, prev []*track.Track) {
	for id, st := range a.tracks {
		if now.Sub(st.seen) > holdFor || !slices.ContainsFunc(prev, func(t *track.Track) bool { return t.ID == id }) {
			delete(a.tracks, id)
		}
	}
	a.empty = slices.DeleteFunc(a.empty, func(s spot) bool { return now.Sub(s.first) >= lookAgain })
	a.spots = slices.DeleteFunc(a.spots, func(s spot) bool { return now.Sub(s.last) > 30*time.Second })
}

// locate appends the moving plates inside region to into. A model error
// turns the anchor off rather than ending the channel.
func (a *anchor) locate(now time.Time, img *vision.RGB, region vision.Box, into []found) []found {
	dets, err := a.c.Locate(img, region)
	if err != nil {
		a.off = true
		return into
	}
next:
	for _, p := range dets {
		for _, f := range into {
			if vision.IoU(f.box, p) > 0.3 {
				continue next
			}
		}
		if !a.static(now, p) {
			into = append(into, found{box: p})
		}
	}
	return into
}

// static notes the plate at box and reports whether that spot has held one
// for stillFor.
func (a *anchor) static(now time.Time, box vision.Box) bool {
	for i := range a.spots {
		if s := &a.spots[i]; vision.IoU(s.box, box) >= 0.6 {
			s.last = now
			return now.Sub(s.first) >= stillFor
		}
	}
	a.spots = append(a.spots, spot{box, now, now})
	return false
}

// hasBike reports whether a two-wheeler detection stands under the person.
func hasBike(dets []vision.Detection, p vision.Box) bool {
	x := (p.X1 + p.X2) / 2
	for _, d := range dets {
		if (d.Class == vision.Motorcycle || d.Class == vision.Bicycle) && d.Score >= 0.4 &&
			x >= d.Box.X1 && x <= d.Box.X2 && p.Y2 >= d.Box.Y1 && p.Y2 <= d.Box.Y2+0.1*d.Box.H() {
			return true
		}
	}
	return false
}

// covered reports whether a vehicle detection continues the box.
func covered(dets []vision.Detection, box vision.Box) bool {
	return slices.ContainsFunc(dets, func(d vision.Detection) bool {
		return plate.PlateClass(d.Class) && vision.IoU(d.Box, box) >= 0.3
	})
}

func insideAny(dets []vision.Detection, p vision.Box) bool {
	return slices.ContainsFunc(dets, func(d vision.Detection) bool {
		return plate.PlateClass(d.Class) && d.Score >= 0.1 && contains(d.Box, p)
	})
}

// contains reports whether the centre of p lies in box.
func contains(box, p vision.Box) bool {
	x, y := (p.X1+p.X2)/2, (p.Y1+p.Y2)/2
	return x >= box.X1 && x <= box.X2 && y >= box.Y1 && y <= box.Y2
}

func union(a, b vision.Box) vision.Box {
	return vision.Box{X1: min(a.X1, b.X1), Y1: min(a.Y1, b.Y1), X2: max(a.X2, b.X2), Y2: max(a.Y2, b.Y2)}
}

func dist(a, b vision.Box) float32 {
	dx := (a.X1 + a.X2 - b.X1 - b.X2) / 2
	dy := (a.Y1 + a.Y2 - b.Y1 - b.Y2) / 2
	return max(dx, -dx) + max(dy, -dy)
}

// meanGrey is the mean brightness of img, sampled on a grid.
func meanGrey(img *vision.RGB) int {
	sum, n := 0, 0
	for y := 0; y < img.H; y += 16 {
		for x := 0; x < img.W; x += 16 {
			p := img.Pix[(y*img.W+x)*3:]
			sum += (299*int(p[0]) + 587*int(p[1]) + 114*int(p[2])) / 1000
			n++
		}
	}
	if n == 0 {
		return 255
	}
	return sum / n
}
