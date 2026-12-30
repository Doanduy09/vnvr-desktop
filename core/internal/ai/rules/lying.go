package rules

import (
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

// lying: somebody lies in an area longer than N seconds, told by a person box
// at least as wide as it is tall. It says how a person looks, not that they
// fell: sleeping on a bed in the area counts too, and one lying towards the
// camera is missed. The place is followed, not the track, because detection of
// a lying person breaks up often and the track ends when they fall.

const (
	lyingWide  = 1.0             // width over height, in pixels
	lyingGrace = 3 * time.Second // not seen lying this long: got up or left
	lyingSame  = 0.3             // overlap (IoU) of the same place
)

func init() {
	Register(Type{Type: "lying", Group: GroupBehaviour, Zone: NeedArea,
		Classes: []string{"person"}, Choices: []string{"person"},
		Params: []Param{{Name: "seconds", Kind: ParamNumber, Unit: "s", Min: 1, Max: 3600, Step: 1, Default: 5}}},
		func(s Spec, z zone.Zone) (Rule, error) {
			return &lying{s: s, area: z.ID, min: secs(s.Num("seconds"))}, nil
		})
}

type lying struct {
	s      Spec
	area   string
	min    time.Duration
	places []*lyingPlace
}

type lyingPlace struct {
	id          uint64
	box         [4]float64
	since, last time.Time
	told        bool
}

func (r *lying) Frame(f *Frame) []Violation {
	if f.CameraMoved {
		r.places = nil
		return nil
	}
	keep := r.places[:0]
	for _, p := range r.places {
		if f.T.Sub(p.last) <= lyingGrace {
			keep = append(keep, p)
		}
	}
	r.places = keep
	var out []Violation
	for _, o := range f.Objects {
		if _, in := o.In[r.area]; !in || o.Lost || o.Wide < lyingWide || !classOK(r.s.Classes, o.Class) {
			continue
		}
		p := r.place(o, f.T)
		if stay := f.T.Sub(p.since); !p.told && stay >= r.min {
			p.told = true
			out = append(out, Violation{Key: o.ID, Class: o.Class, Start: p.since, At: f.T,
				Detail: map[string]any{"seconds": round1(stay.Seconds())}, Box: o.BoxSlice()})
		}
	}
	return out
}

// place finds where o lies, or starts a new place.
func (r *lying) place(o *Object, now time.Time) *lyingPlace {
	var p *lyingPlace
	best := lyingSame
	for _, x := range r.places {
		if x.id == o.ID {
			p = x
			break
		}
		if v := iou(x.box, o.Box); v >= best {
			p, best = x, v
		}
	}
	if p == nil {
		p = &lyingPlace{since: now}
		r.places = append(r.places, p)
	}
	p.id, p.box, p.last = o.ID, o.Box, now
	return p
}

func (r *lying) End(*TrackEnd) []Violation { return nil }
