package rules

import (
	"math"
	"slices"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

// using_phone: somebody in an area stands or sits still with a phone on them
// longer than N seconds. Two things are needed at once: a phone inside the
// person's box, and a person who does not walk. Carrying a phone past the
// camera starts the time again with every step.
//
// It does not see what the phone is used for. A phone that already lay there
// before the person came is left out; one put down in front of somebody who
// stays is not told apart from one in the hand.

// PhoneClass is the class of a phone, whichever model found it. This rule
// needs a model that reports it on the camera, next to one for people.
const PhoneClass = "phone"

const (
	phoneRoom  = 0.1              // how far outside the person's box the phone may be, in box sides
	phoneHide  = 4 * time.Second  // a hand or the body hides the phone this long: still in use
	phoneAway  = 30 * time.Second // reported, then no phone this long: the next time is a new one
	phoneShare = 0.4              // the phone was in view at least this part of the time
	phoneSame  = 0.3              // overlap (IoU) of the same person under a new track
	phoneSpot  = 0.4              // overlap (IoU) of a phone that lies where it lay
	phoneAlone = 5 * time.Second  // in view with nobody this long: it lies there
	phoneLies  = 10 * time.Minute // and is remembered this long after it was last seen
)

func init() {
	Register(Type{Type: "using_phone", Group: GroupBehaviour, Zone: NeedArea,
		Classes: []string{"person"}, Choices: []string{"person"},
		Params: []Param{{Name: "seconds", Kind: ParamNumber, Unit: "s", Min: 3, Max: 3600, Step: 1, Default: 15}}},
		func(s Spec, z zone.Zone) (Rule, error) {
			return &phoneUse{s: s, area: z.ID, min: secs(s.Num("seconds"))}, nil
		})
}

type phoneUse struct {
	s     Spec
	area  string
	min   time.Duration
	last  time.Time // the frame before
	users []*phoneUser
	lying []lyingPhone
}

type phoneUser struct {
	id   uint64
	box  [4]float64
	seen time.Time // the person
	// since is when they were first still with the phone, phone when it was
	// last in view, with for how long in all.
	since, phone time.Time
	with         time.Duration
	told         bool
}

// lyingPhone is a place where a phone was seen with nobody.
type lyingPhone struct {
	box         [4]float64
	first, last time.Time
}

func (l lyingPhone) sure() bool { return l.last.Sub(l.first) >= phoneAlone }

func (r *phoneUse) Frame(f *Frame) []Violation {
	if f.CameraMoved {
		r.users, r.lying, r.last = nil, nil, f.T
		return nil
	}
	step := min(max(f.T.Sub(r.last), 0), time.Second) // a gap in the video is not time with a phone
	r.last = f.T
	r.lying = slices.DeleteFunc(r.lying, func(l lyingPhone) bool {
		return f.T.Sub(l.last) > phoneLies || !l.sure() && f.T.Sub(l.last) > phoneHide
	})
	r.users = slices.DeleteFunc(r.users, func(u *phoneUser) bool {
		if u.told {
			return f.T.Sub(u.phone) > phoneAway
		}
		return f.T.Sub(u.phone) > phoneHide
	})

	// The camera's filter may leave phones out of its events: they count here.
	var people, hidden, phones []*Object
	for _, l := range [][]*Object{f.Objects, f.Outside} {
		for _, o := range l {
			switch {
			case o.Lost && o.Class != PhoneClass:
				hidden = append(hidden, o)
			case o.Lost:
			case o.Class == PhoneClass:
				phones = append(phones, o)
			case o.Class == "person" || o.Class == "rider":
				people = append(people, o)
			}
		}
	}
	has := map[uint64]bool{}
	for _, p := range phones {
		i := slices.IndexFunc(r.lying, func(l lyingPhone) bool { return iou(l.box, p.Box) >= phoneSpot })
		if i >= 0 && r.lying[i].sure() {
			r.lying[i].last = f.T
			continue
		}
		switch o := holder(people, p); {
		case o != nil:
			has[o.ID] = true
		case holder(hidden, p) != nil: // they are only out of view for a moment
		case i >= 0:
			r.lying[i].last = f.T
		default:
			r.lying = append(r.lying, lyingPhone{p.Box, f.T, f.T})
		}
	}

	var out []Violation
	for _, o := range people {
		if _, in := o.In[r.area]; !in || !classOK(r.s.Classes, o.Class) {
			continue
		}
		u := r.user(o, people, f.T)
		if u == nil {
			if !has[o.ID] {
				continue
			}
			u = &phoneUser{since: f.T}
			r.users = append(r.users, u)
		}
		// They took a step. A new track of the same person is not one.
		if u.id == o.ID && o.StillSince.After(u.seen) {
			u.since, u.with = f.T, 0
		}
		u.id, u.box, u.seen = o.ID, o.Box, f.T
		if !has[o.ID] {
			continue
		}
		if f.T.Sub(u.phone) > phoneHide {
			u.since, u.with = f.T, 0
		} else {
			u.with += step
		}
		u.phone = f.T
		if stay := f.T.Sub(u.since); !u.told && stay >= r.min && float64(u.with) >= phoneShare*float64(stay) {
			u.told = true
			out = append(out, Violation{Key: o.ID, Class: o.Class, Start: u.since, At: f.T,
				Detail: map[string]any{"seconds": round1(stay.Seconds())}, Box: o.BoxSlice()})
		}
	}
	return out
}

// user finds who o is: the same track, or a new track where somebody was who
// is no longer in the picture.
func (r *phoneUse) user(o *Object, people []*Object, now time.Time) *phoneUser {
	var u *phoneUser
	best := phoneSame
	for _, x := range r.users {
		if x.id == o.ID {
			return x
		}
		if now.Sub(x.seen) > phoneHide || slices.ContainsFunc(people, func(p *Object) bool { return p.ID == x.id }) {
			continue
		}
		if v := iou(x.box, o.Box); v >= best {
			u, best = x, v
		}
	}
	return u
}

// holder is the person a phone is on: of those whose box it is in, the one
// whose middle is nearest for their size, so that somebody in front of a
// crowd does not lend their phone to the people behind.
func holder(people []*Object, phone *Object) *Object {
	var who *Object
	best := math.Inf(1)
	x, y := (phone.Box[0]+phone.Box[2])/2, (phone.Box[1]+phone.Box[3])/2
	for _, o := range people {
		w, h := o.Box[2]-o.Box[0], o.Box[3]-o.Box[1]
		if w <= 0 || h <= 0 || x < o.Box[0]-phoneRoom*w || x > o.Box[2]+phoneRoom*w || y < o.Box[1]-phoneRoom*h || y > o.Box[3] {
			continue
		}
		if d := math.Hypot((x-(o.Box[0]+o.Box[2])/2)/w, (y-(o.Box[1]+o.Box[3])/2)/h); d < best {
			who, best = o, d
		}
	}
	return who
}

func (r *phoneUse) End(*TrackEnd) []Violation { return nil }
