package rules

import (
	"testing"
	"time"
)

func lyingAt(id uint64, wide float64) Obs {
	return Obs{ID: id, Class: "person", Wide: wide, Box: [4]float64{0.2, 0.5, 0.4, 0.6}}
}

func TestLying(t *testing.T) {
	for name, c := range map[string]struct {
		n    int
		at   func(i int) []Obs // 5 frames a second
		want int
	}{
		"lies for ten seconds":   {50, func(int) []Obs { return []Obs{lyingAt(1, 1.8)} }, 1},
		"stands":                 {50, func(int) []Obs { return []Obs{lyingAt(1, 0.4)} }, 0},
		"bends down for a while": {50, func(i int) []Obs { return []Obs{lyingAt(1, map[bool]float64{true: 1.2, false: 0.5}[i < 15])} }, 0},
		"seen on and off, under new tracks": {60, func(i int) []Obs {
			if i%20 > 10 {
				return nil
			}
			return []Obs{lyingAt(uint64(1+i/20), 1.5)}
		}, 1},
		"gets up, lies down again": {130, func(i int) []Obs {
			if i > 40 && i < 80 {
				return []Obs{lyingAt(1, 0.4)}
			}
			return []Obs{lyingAt(1, 1.5)}
		}, 2},
		"outside the area": {50, func(int) []Obs {
			o := lyingAt(1, 1.8)
			o.Box = [4]float64{0.7, 0.5, 0.9, 0.6}
			return []Obs{o}
		}, 0},
		"a vehicle": {50, func(int) []Obs {
			return []Obs{{ID: 1, Class: "car", Vehicle: true, Wide: 2, Box: [4]float64{0.2, 0.5, 0.4, 0.6}}}
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := engine(t, Spec{ID: "r1", Type: "lying", Zones: []string{"a1"}, Enabled: true})
			got := 0
			for i := range c.n {
				for _, v := range e.Push(Input{T: t0.Add(time.Duration(i) * 200 * time.Millisecond), Tracks: c.at(i)}) {
					if got++; v.RuleType != "lying" || v.Detail["seconds"].(float64) < 5 {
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
