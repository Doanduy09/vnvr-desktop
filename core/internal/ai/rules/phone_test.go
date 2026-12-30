package rules

import (
	"testing"
	"time"
)

// A person at x with their feet at y, and a phone in front of their chest.
func withPhone(id uint64, x, y float64) []Obs {
	return []Obs{person(id, x, y), phoneAt(100+id, x+0.01, y-0.13)}
}

func phoneAt(id uint64, x, y float64) Obs {
	return Obs{ID: id, Class: PhoneClass, Box: [4]float64{x - 0.01, y - 0.015, x + 0.01, y + 0.015}}
}

func TestUsingPhone(t *testing.T) {
	const fps = 5
	for name, c := range map[string]struct {
		secs int
		at   func(s float64) []Obs
		want int
	}{
		"stands still with a phone": {60, func(float64) []Obs { return withPhone(1, 0.2, 0.6) }, 1},
		"puts it away in time":      {60, func(s float64) []Obs { return withPhone(1, 0.2, 0.6)[:1+b2i(s < 12)] }, 0},
		"no phone":                  {60, func(float64) []Obs { return []Obs{person(1, 0.2, 0.6)} }, 0},
		// 3 % of the picture a second: a slow walk through the whole area.
		"walks past with a phone":           {16, func(s float64) []Obs { return withPhone(1, 0.02+0.03*s, 0.6) }, 0},
		"walks in, then stands":             {40, func(s float64) []Obs { return withPhone(1, 0.02+0.03*min(s, 8), 0.6) }, 1},
		"a hand hides it now and then":      {60, func(s float64) []Obs { return withPhone(1, 0.2, 0.6)[:1+b2i(int(s)%6 < 3)] }, 1},
		"seen for a blink now and then":     {60, func(s float64) []Obs { return withPhone(1, 0.2, 0.6)[:1+b2i(s-float64(int(s)/4*4) < 0.5)] }, 0},
		"the person gets a new track":       {60, func(s float64) []Obs { return withPhone(uint64(1+int(s)/8), 0.2, 0.6) }, 1},
		"stops for a while, then once more": {120, func(s float64) []Obs { return withPhone(1, 0.2, 0.6)[:1+b2i(s < 30 || s > 70)] }, 2},
		"looks up for 20 s is the same use": {120, func(s float64) []Obs { return withPhone(1, 0.2, 0.6)[:1+b2i(s < 30 || s > 50)] }, 1},
		"outside the area":                  {60, func(float64) []Obs { return withPhone(1, 0.8, 0.6) }, 0},
		"the phone lay there before":        {90, func(s float64) []Obs { return append([]Obs{phoneAt(9, 0.2, 0.5)}, person(1, 0.2, 0.6))[:1+b2i(s > 10)] }, 0},
		"person lost for a moment, sits on": {60, func(s float64) []Obs { return withPhone(1, 0.2, 0.6)[b2i(s > 5 && s < 7):] }, 1},
		"the camera's filter leaves phones out": {60, func(float64) []Obs {
			l := withPhone(1, 0.2, 0.6)
			l[1].Out = true
			return l
		}, 1},
		"two people, two reports":   {60, func(float64) []Obs { return append(withPhone(1, 0.15, 0.6), withPhone(2, 0.4, 0.6)...) }, 2},
		"only the one who holds it": {60, func(float64) []Obs { return append(withPhone(1, 0.2, 0.6), person(2, 0.24, 0.6)) }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			e := engine(t, Spec{ID: "r1", Type: "using_phone", Zones: []string{"a1"}, Enabled: true})
			got := 0
			for i := range c.secs * fps {
				s := float64(i) / fps
				for _, v := range e.Push(Input{T: t0.Add(time.Duration(i) * time.Second / fps), Tracks: c.at(s)}) {
					if got++; v.RuleType != "using_phone" || v.Class != "person" || v.Detail["seconds"].(float64) < 15 {
						t.Fatalf("violation %+v", v)
					}
				}
			}
			if got != c.want {
				t.Fatalf("%d reports, want %d", got, c.want)
			}
		})
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
