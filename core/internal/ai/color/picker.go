package color

import (
	"math"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/track"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

// Picker keeps, for every track, the crops of its Keep best frames: high
// score, large, clear of other boxes and of the frame's edges. When the
// track ends the colours are named from each crop and the crops vote, so
// one frame with a reflection or a passing shadow does not decide. One
// Picker serves one channel; it is not safe for concurrent use.
type Picker struct {
	// Scenes also keeps the whole frame of each track's best pick.
	Scenes bool
	best   map[uint64][]*pick // best first
}

// Keep is how many crops a track keeps for the vote.
const Keep = 3

type pick struct {
	q    float64
	crop *vision.RGB
	box  vision.Box  // the object inside crop
	ir   bool        // the frame was greyscale
	pic  *vision.RGB // the object for people to look at; the best pick only
	// The frame pic was cut from (shared by the tracks of that frame) and
	// the object's place in it, 0..1; the best pick only.
	scene *vision.RGB
	at    [4]float64
}

// Crops the colours are read from are scaled down to cropSide, and the picture
// of the object to ThumbSide.
const (
	cropSide  = 192
	ThumbSide = 320
	SceneSide = 960
)

// NewPicker returns an empty picker.
func NewPicker() *Picker { return &Picker{best: map[uint64][]*pick{}} }

// Update looks at one frame's tracks (those that passed the channel's
// filter) and keeps the crops that beat each track's best so far.
func (p *Picker) Update(img *vision.RGB, alive []*track.Track) {
	ir, irDone := false, false
	var scene *vision.RGB
	for _, t := range alive {
		if t.Lost || t.Class().Custom() {
			continue
		}
		q := quality(t, alive, img.W, img.H)
		if q <= 0 {
			continue
		}
		old := p.best[t.ID]
		if len(old) == Keep && old[Keep-1].q >= q {
			continue
		}
		if !irDone {
			ir, irDone = Greyscale(img), true
		}
		crop, box := cut(img, t.Det, cropSide, (*vision.RGB).Resize)
		if crop == nil {
			continue
		}
		i := 0
		for i < len(old) && old[i].q >= q {
			i++
		}
		pk := &pick{q: q, crop: crop, box: box, ir: ir}
		if i == 0 {
			pk.pic, _ = cut(img, t.Det, ThumbSide, (*vision.RGB).Shrink)
			if len(old) > 0 {
				old[0].pic, old[0].scene = nil, nil
			}
			if p.Scenes {
				if scene == nil {
					scene = whole(img)
				}
				w, h := float64(img.W), float64(img.H)
				pk.scene, pk.at = scene, [4]float64{float64(t.Det.X1) / w, float64(t.Det.Y1) / h, float64(t.Det.X2) / w, float64(t.Det.Y2) / h}
			}
		}
		old = append(old[:i], append([]*pick{pk}, old[i:]...)...)
		p.best[t.ID] = old[:min(len(old), Keep)]
	}
}

// whole copies the frame, scaled to at most SceneSide.
func whole(img *vision.RGB) *vision.RGB {
	s := max(img.W, img.H)
	if s <= SceneSide {
		return img.Clone()
	}
	return img.Shrink(max(1, img.W*SceneSide/s), max(1, img.H*SceneSide/s))
}

// quality scores a track's box in this frame: detection score × square
// root of the area, less for boxes another box covers or the frame cuts.
func quality(t *track.Track, all []*track.Track, w, h int) float64 {
	b := t.Det
	area := float64(b.W()) * float64(b.H())
	if area < 64 {
		return 0
	}
	q := float64(t.Score) * math.Sqrt(area)
	// Covered: the share of this box under any other live box.
	cover := 0.0
	for _, o := range all {
		if o == t || o.Lost {
			continue
		}
		ix := math.Min(float64(b.X2), float64(o.Det.X2)) - math.Max(float64(b.X1), float64(o.Det.X1))
		iy := math.Min(float64(b.Y2), float64(o.Det.Y2)) - math.Max(float64(b.Y1), float64(o.Det.Y1))
		if ix > 0 && iy > 0 {
			// A rider on a motorbike is meant to overlap it.
			if pairOK(t, o) {
				continue
			}
			cover = math.Max(cover, ix*iy/area)
		}
	}
	q *= (1 - cover) * (1 - cover)
	// Cut by the frame edge: the box is only part of the object.
	m := 0.01 * float64(max(w, h))
	if float64(b.X1) < m || float64(b.Y1) < m || float64(b.X2) > float64(w)-m || float64(b.Y2) > float64(h)-m {
		q *= 0.5
	}
	return q
}

// pairOK: a person and a two-wheeler overlap by nature (the rider).
func pairOK(a, b *track.Track) bool {
	ga, gb := a.Group, b.Group
	return (ga == track.GroupPerson && gb == track.GroupTwoWheeler) || (gb == track.GroupPerson && ga == track.GroupTwoWheeler)
}

// cut copies the box with a 10% margin, scaled to at most side, and
// returns the box's place in the copy.
func cut(img *vision.RGB, b vision.Box, side int, shrink func(m *vision.RGB, w, h int) *vision.RGB) (*vision.RGB, vision.Box) {
	mx, my := 0.1*b.W(), 0.1*b.H()
	x0 := max(0, int(b.X1-mx))
	y0 := max(0, int(b.Y1-my))
	x1 := min(img.W, int(b.X2+mx+0.5))
	y1 := min(img.H, int(b.Y2+my+0.5))
	w, h := x1-x0, y1-y0
	if w < 4 || h < 4 {
		return nil, vision.Box{}
	}
	c := vision.NewRGB(w, h)
	for y := 0; y < h; y++ {
		copy(c.Pix[y*w*3:(y+1)*w*3], img.Pix[((y0+y)*img.W+x0)*3:((y0+y)*img.W+x1)*3])
	}
	box := vision.Box{X1: b.X1 - float32(x0), Y1: b.Y1 - float32(y0), X2: b.X2 - float32(x0), Y2: b.Y2 - float32(y0)}
	if s := max(w, h); s > side {
		r := float32(side) / float32(s)
		c = shrink(c, max(1, int(float32(w)*r+0.5)), max(1, int(float32(h)*r+0.5)))
		box = vision.Box{X1: box.X1 * r, Y1: box.Y1 * r, X2: box.X2 * r, Y2: box.Y2 * r}
	}
	return c, box
}

// Result is what an object carries: Color is a vehicle's body or a
// person's upper clothes, Color2 a person's lower clothes. Thumb is the
// crop as JPEG (the object as the camera saw it, unaltered).
type Result struct {
	Color, Color2 Name
	Confidence    string
	Thumb         []byte
	// Scene is the whole frame Thumb was cut from, At the object in it
	// (0..1). Picker.Scenes only.
	Scene []byte
	At    [4]float64
}

// Finish names the colours of a track that ended and forgets it. ok is
// false when no crop was kept (custom classes, boxes too small).
func (p *Picker) Finish(id uint64, class vision.Class) (Result, bool) {
	pks := p.best[id]
	delete(p.best, id)
	if len(pks) == 0 {
		return Result{}, false
	}
	var rs []Result
	for _, pk := range pks {
		rs = append(rs, Describe(pk.crop, pk.box, class, pk.ir))
	}
	r := vote(rs)
	if b, err := pks[0].pic.JPEG(88, 0); err == nil {
		r.Thumb = b
	}
	if s := pks[0].scene; s != nil {
		if b, err := s.JPEG(80, 0); err == nil {
			r.Scene, r.At = b, pks[0].at
		}
	}
	return r, true
}

// vote takes the colours most crops agree on (the best crop breaks ties)
// and the best crop's confidence, one step lower when the crops disagree.
func vote(rs []Result) Result {
	pick := func(get func(Result) Name) (Name, bool) {
		n := map[Name]int{}
		for _, r := range rs {
			n[get(r)]++
		}
		best := get(rs[0])
		for _, r := range rs {
			if c := get(r); n[c] > n[best] {
				best = c
			}
		}
		return best, n[best] == len(rs)
	}
	out := Result{Confidence: rs[0].Confidence}
	c1, all1 := pick(func(r Result) Name { return r.Color })
	c2, all2 := pick(func(r Result) Name { return r.Color2 })
	out.Color, out.Color2 = c1, c2
	if !all1 || !all2 {
		out.Confidence = Lower(out.Confidence, Medium)
		if out.Confidence == Medium && Rank(rs[0].Confidence) < Rank(Medium) {
			out.Confidence = Low
		}
	}
	return out
}

// Drop forgets tracks that ended without becoming an object.
func (p *Picker) Drop(gone []*track.Track) {
	for _, t := range gone {
		delete(p.best, t.ID)
	}
}

// Len is how many tracks have a crop (tests).
func (p *Picker) Len() int { return len(p.best) }

// Describe names the colours of box b in img for an object of class c. ir
// says the frame was greyscale: every colour is then Unknown.
func Describe(img *vision.RGB, b vision.Box, c vision.Class, ir bool) Result {
	if ir {
		r := Result{Color: Unknown, Confidence: Low}
		if c == vision.Person {
			r.Color2 = Unknown
		}
		return r
	}
	switch {
	case c == vision.Person:
		u := Analyse(img, b, UpperBody, false)
		l := Analyse(img, b, LowerBody, false)
		return Result{Color: u.Name, Color2: l.Name, Confidence: Lower(u.Confidence(), l.Confidence())}
	case c == vision.Motorcycle || c == vision.Bicycle:
		r := Analyse(img, b, TwoWheeler, true)
		// A motorbike's paint is mostly hidden by its rider: never high.
		return Result{Color: r.Name, Confidence: Lower(r.Confidence(), Medium)}
	case c.Vehicle():
		r := AnalyseBody(img, b)
		return Result{Color: r.Name, Confidence: r.Confidence()}
	}
	return Result{}
}
