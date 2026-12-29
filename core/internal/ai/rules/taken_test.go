package rules

import (
	"testing"
	"time"
)

// bikeBox is a motorbike whose wheels are at (x, 0.6); the area is the left half.
func bike(id uint64, x float64) Obs {
	return Obs{ID: id, Class: "motorcycle", Vehicle: true, Box: [4]float64{x - 0.05, 0.5, x + 0.05, 0.6}, Out: x > 0.5}
}
func walker(id uint64, x float64) Obs {
	return Obs{ID: id, Class: "person", Box: [4]float64{x - 0.03, 0.4, x + 0.03, 0.62}, Out: x > 0.5}
}

func leftSpec() Spec {
	return Spec{ID: "r1", Type: "left_zone", Zones: []string{"a1"}, Enabled: true}
}

func TestLeftZone(t *testing.T) {
	for name, c := range map[string]struct {
		n    int
		at   func(i int) []Obs
		want string // how; "" none
	}{
		"ridden out": {80, func(i int) []Obs {
			x := 0.3
			if i > 50 {
				x = 0.3 + 0.05*float64(i-50)
			}
			if x > 0.9 {
				return nil
			}
			return []Obs{bike(1, x)}
		}, "left"},
		"only drives through": {30, func(i int) []Obs { return []Obs{bike(1, 0.03*float64(i))} }, ""},
		"moved within the zone": {90, func(i int) []Obs {
			if i > 50 {
				return []Obs{bike(1, 0.2)}
			}
			return []Obs{bike(1, 0.3)}
		}, ""},
		"hidden, then not there": {90, func(i int) []Obs {
			switch {
			case i < 50:
				return []Obs{bike(1, 0.3)}
			case i < 60:
				return []Obs{walker(2, 0.3)}
			}
			return nil
		}, "gone"},
		"somebody passes in front": {90, func(i int) []Obs {
			if i >= 50 && i < 60 {
				return []Obs{walker(2, 0.3)}
			}
			id := uint64(1)
			if i >= 60 {
				id = 7 // found again under a new track
			}
			return []Obs{bike(id, 0.3)}
		}, ""},
		"not seen for a while, nobody near": {120, func(i int) []Obs {
			if i > 50 && i < 80 {
				return nil
			}
			return []Obs{bike(uint64(1+i/80), 0.3)}
		}, ""},
		"leaves at the edge of the picture": {90, func(i int) []Obs {
			if i > 50 {
				if x := 0.3 - 0.06*float64(i-50); x > 0 {
					return []Obs{bike(1, x)}
				}
				return nil
			}
			return []Obs{bike(1, 0.3)}
		}, "gone"},
	} {
		t.Run(name, func(t *testing.T) {
			vs := run(engine(t, leftSpec()), t0, c.n, func(i int) Input { return Input{Tracks: c.at(i)} })
			if c.want == "" {
				if len(vs) != 0 {
					t.Fatalf("%+v", vs)
				}
				return
			}
			if len(vs) != 1 || vs[0].Detail["how"] != c.want || vs[0].Zone != "a1" || len(vs[0].Box) != 4 || !vs[0].Start.Equal(t0) {
				t.Fatalf("%+v", vs)
			}
		})
	}
}

// Off hours: what left meanwhile is not reported when the rule is on again.
func TestLeftZoneAfterPause(t *testing.T) {
	e := engine(t, leftSpec())
	run(e, t0, 50, func(int) Input { return Input{Tracks: []Obs{bike(1, 0.3), walker(2, 0.32)}} })
	if vs := run(e, t0.Add(time.Hour), 30, func(int) Input { return Input{} }); len(vs) != 0 {
		t.Fatalf("%+v", vs)
	}
}

func TestLeftZoneCameraMoved(t *testing.T) {
	e := engine(t, leftSpec())
	if vs := run(e, t0, 90, func(i int) Input {
		if i < 50 {
			return Input{Tracks: []Obs{bike(1, 0.3), walker(2, 0.32)}}
		}
		return Input{CameraMoved: i == 50}
	}); len(vs) != 0 {
		t.Fatalf("%+v", vs)
	}
}

func TestNearVehicle(t *testing.T) {
	spec := Spec{ID: "r1", Type: "near_vehicle", Zones: []string{"a1"}, Params: map[string]any{"seconds": 10.0}, Enabled: true}
	// Person 2 parks the bike and stays; person 3 comes later, stands there,
	// goes and comes back; person 4 only walks past.
	vs := run(engine(t, spec), t0, 140, func(i int) Input {
		in := Input{Tracks: []Obs{bike(1, 0.3)}}
		if i < 60 {
			in.Tracks = append(in.Tracks, walker(2, 0.35))
		}
		if i >= 70 && i < 90 || i >= 110 && i < 130 {
			in.Tracks = append(in.Tracks, walker(3, 0.25))
		}
		if i >= 95 && i < 100 {
			in.Tracks = append(in.Tracks, walker(4, 0.3))
		}
		return in
	})
	if len(vs) != 2 || vs[0].Key != 3 || vs[1].Key != 3 || !vs[0].At.Equal(t0.Add(80*time.Second)) || vs[0].Detail["vehicle"] != "motorcycle" {
		t.Fatalf("%+v", vs)
	}
}

// Tracks the filter left out are not seen by the other rules, and time
// outside the areas is not time in them.
func TestOutside(t *testing.T) {
	e := engine(t, Spec{ID: "r1", Type: "loiter", Zones: []string{"a1"}, Params: map[string]any{"seconds": 30.0}, Enabled: true})
	vs := run(e, t0, 60, func(i int) Input {
		o := person(1, 0.2, 0.5)
		if i >= 20 && i < 40 {
			o = person(1, 0.8, 0.5)
			o.Out = true
		}
		return Input{Tracks: []Obs{o}}
	})
	if len(vs) != 0 {
		t.Fatalf("%+v", vs)
	}
}
