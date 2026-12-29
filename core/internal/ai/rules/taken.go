package rules

import (
	"math"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

// left_zone: a vehicle that stood still in an area is taken out of it. Two
// ways to see it: it is followed out ("left"), or it is not there any more
// ("gone": it was hidden while it was moved) after somebody was beside it. A
// vehicle that only drives through never stood still, so it is not reported.
//
// near_vehicle: somebody on foot stays beside a vehicle parked in an area for
// N seconds. One violation per visit. Whoever was there when it was parked is
// left alone: most likely they came with it.
//
// Both remember the places where vehicles are parked, not only their tracks:
// at night a parked motorbike is lost and found again under a new track, and
// people walk in front of it.

func init() {
	vehicles := []string{"motorbike", "bicycle", "car", "truck", "bus"}
	still := Param{Name: "still", Kind: ParamNumber, Unit: "s", Min: 5, Max: 3600, Step: 1, Default: 30}
	Register(Type{Type: "left_zone", Group: GroupBehaviour, Zone: NeedArea,
		Classes: []string{"motorbike"}, Choices: vehicles, Params: []Param{still}}, newLeftZone)
	Register(Type{Type: "near_vehicle", Group: GroupBehaviour, Zone: NeedArea,
		Classes: []string{"motorbike"}, Choices: vehicles,
		Params: []Param{{Name: "seconds", Kind: ParamNumber, Unit: "s", Min: 1, Max: 600, Step: 1, Default: 10}, still}}, newNearVehicle)
}

const (
	// goneAfter is how long a place must be empty, with nothing in front of
	// it, before the vehicle counts as gone.
	goneAfter = 5 * time.Second
	// nearBefore: somebody beside it this long before it disappeared.
	nearBefore = time.Minute
	// forgetAfter: a vehicle nobody was near is not found again.
	forgetAfter = 10 * time.Minute
	// restart: after so long without a frame (the hours of the rule, a
	// camera that was away) nothing is known about the places.
	restart = 30 * time.Second
	// movedSides is how far (in box sides) from where it was parked a
	// vehicle was last seen for "it was moving away".
	movedSides = 0.5
)

// spot is a parked vehicle and its place.
type spot struct {
	id     uint64 // its track; it may end while the vehicle is still there
	class  string
	since  time.Time
	place  [4]float64 // where it was parked
	box    [4]float64 // where it was last seen
	seen   time.Time
	hidden time.Time       // last time something stood in front, or it was seen
	near   time.Time       // last time somebody was beside it
	with   map[uint64]bool // people who were there when it was parked
}

type spots struct {
	classes []string
	area    string
	still   time.Duration
	list    []*spot
	last    time.Time
}

func newSpots(s Spec, z zone.Zone) spots {
	return spots{classes: s.Classes, area: z.ID, still: secs(s.Num("still"))}
}

// taken is a vehicle that is not at its place any more; o is nil when it was
// not seen leaving.
type taken struct {
	*spot
	o *Object
}

// update follows the parked vehicles and returns those taken in this frame.
func (p *spots) update(f *Frame) []taken {
	if f.CameraMoved || (!p.last.IsZero() && f.T.Sub(p.last) > restart) {
		p.list = nil
	}
	p.last = f.T
	if f.CameraMoved {
		return nil
	}
	all := append(append([]*Object(nil), f.Objects...), f.Outside...)
	byID := make(map[uint64]*Object, len(all))
	for _, o := range all {
		byID[o.ID] = o
	}
	bound := map[uint64]bool{}
	for _, s := range p.list {
		if o := byID[s.id]; o != nil {
			bound[s.id] = true
		}
	}
	var out []taken
	keep := p.list[:0:0]
	for _, s := range p.list {
		o := byID[s.id]
		if o == nil || o.Lost {
			// Found again under another track, where it was last seen or parked.
			for _, x := range f.Objects {
				if !bound[x.ID] && !x.Lost && x.Vehicle && classOK(p.classes, x.Class) && max(iou(x.Box, s.box), iou(x.Box, s.place)) >= 0.4 {
					delete(bound, s.id)
					s.id, o = x.ID, x
					bound[x.ID] = true
					break
				}
			}
		}
		if o != nil && !o.Lost {
			s.box, s.seen, s.hidden = o.Box, f.T, f.T
			if _, in := o.In[p.area]; !in {
				out = append(out, taken{s, o})
				continue
			}
		} else {
			for _, x := range all {
				if x.ID != s.id && !x.Lost && covers(x.Box, s.box) {
					s.hidden = f.T
					break
				}
			}
		}
		for _, x := range all {
			if !x.Lost && (x.Class == "person" || x.Class == "rider") && beside(x.Box, s.box) {
				s.near = f.T
				break
			}
		}
		if f.T.Sub(s.hidden) >= goneAfter {
			if side := longSide(s.place); s.seen.Sub(s.near) <= nearBefore && !s.near.IsZero() || dist(s.box, s.place) > movedSides*side {
				out = append(out, taken{s, nil})
				continue
			}
			if f.T.Sub(s.seen) > forgetAfter {
				continue
			}
		}
		keep = append(keep, s)
	}
	p.list = keep
	for _, o := range f.Objects {
		since, in := o.In[p.area]
		if !in || o.Lost || bound[o.ID] || !o.Vehicle || !classOK(p.classes, o.Class) {
			continue
		}
		if o.StillSince.After(since) {
			since = o.StillSince
		}
		if f.T.Sub(since) < p.still || p.holds(o) {
			continue
		}
		s := &spot{id: o.ID, class: o.Class, since: since, place: o.Box, box: o.Box, seen: f.T, hidden: f.T, with: map[uint64]bool{}}
		for _, x := range all {
			if x.Class == "person" && beside(x.Box, o.Box) {
				s.with[x.ID] = true
			}
		}
		p.list = append(p.list, s)
	}
	return out
}

// holds reports whether o is a second track of a vehicle already known.
func (p *spots) holds(o *Object) bool {
	for _, s := range p.list {
		if iou(s.box, o.Box) > 0.6 {
			return true
		}
	}
	return false
}

type leftZone struct{ p spots }

func newLeftZone(s Spec, z zone.Zone) (Rule, error) { return &leftZone{newSpots(s, z)}, nil }

func (r *leftZone) Frame(f *Frame) []Violation {
	var out []Violation
	for _, t := range r.p.update(f) {
		how, box := "gone", t.box
		if t.o != nil {
			how, box = "left", t.o.Box
		}
		out = append(out, Violation{Key: t.id, Class: t.class, Start: t.since, At: f.T, Box: boxSlice(box),
			Detail: map[string]any{"how": how, "minutes": round1(t.seen.Sub(t.since).Minutes())}})
	}
	return out
}

func (r *leftZone) End(*TrackEnd) []Violation { return nil }

type nearVehicle struct {
	p      spots
	min    time.Duration
	visits map[uint64]*visit
}

type visit struct {
	since, last time.Time
	sent        bool
}

// visitGap is how long somebody may step away within one visit.
const visitGap = 3 * time.Second

func newNearVehicle(s Spec, z zone.Zone) (Rule, error) {
	return &nearVehicle{p: newSpots(s, z), min: secs(s.Num("seconds")), visits: map[uint64]*visit{}}, nil
}

func (r *nearVehicle) Frame(f *Frame) []Violation {
	r.p.update(f)
	if f.CameraMoved {
		clear(r.visits)
		return nil
	}
	for id, v := range r.visits {
		if f.T.Sub(v.last) > visitGap {
			delete(r.visits, id)
		}
	}
	var out []Violation
	for _, o := range append(append([]*Object(nil), f.Objects...), f.Outside...) {
		if o.Lost || o.Class != "person" {
			continue
		}
		var at *spot
		for _, s := range r.p.list {
			if !s.with[o.ID] && beside(o.Box, s.box) {
				at = s
				break
			}
		}
		if at == nil {
			continue
		}
		v := r.visits[o.ID]
		if v == nil {
			v = &visit{since: f.T}
			r.visits[o.ID] = v
		}
		v.last = f.T
		if stay := f.T.Sub(v.since); !v.sent && stay >= r.min {
			v.sent = true
			out = append(out, Violation{Key: o.ID, Class: o.Class, Start: v.since, At: f.T, Box: o.BoxSlice(),
				Detail: map[string]any{"seconds": round1(stay.Seconds()), "vehicle": at.class}})
		}
	}
	return out
}

func (r *nearVehicle) End(*TrackEnd) []Violation { return nil }

func longSide(b [4]float64) float64 { return math.Max(b[2]-b[0], b[3]-b[1]) }

// dist is between the bottom centres of two boxes.
func dist(a, b [4]float64) float64 {
	return math.Hypot((a[0]+a[2]-b[0]-b[2])/2, a[3]-b[3])
}

func overlap(a, b [4]float64) float64 {
	return math.Max(0, math.Min(a[2], b[2])-math.Max(a[0], b[0])) * math.Max(0, math.Min(a[3], b[3])-math.Max(a[1], b[1]))
}

func area(b [4]float64) float64 { return math.Max(1e-9, (b[2]-b[0])*(b[3]-b[1])) }

func iou(a, b [4]float64) float64 {
	i := overlap(a, b)
	return i / math.Max(1e-9, area(a)+area(b)-i)
}

// covers reports whether a hides a good part of b.
func covers(a, b [4]float64) bool { return overlap(a, b) >= 0.25*area(b) }

// beside reports whether somebody at box a stands within reach of the
// vehicle at b: touching or nearly so in the picture, with the feet at about
// the same depth as its wheels.
func beside(a, b [4]float64) bool {
	reach := 0.35 * (a[3] - a[1])
	return a[0] <= b[2]+reach && a[2] >= b[0]-reach && math.Abs(a[3]-b[3]) <= 0.5*(a[3]-a[1])
}
