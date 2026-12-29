package clipboxes

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"time"
)

// The plates that float up at the bottom left: the same rules and looks as on
// the live picture (ui/src/lib/plate-feed.ts, PlateFloat.svelte).
const (
	lineStays  = 20 * time.Second       // how long a line stays,
	lineSteady = 400 * time.Millisecond // how long a plate has to read the same before it is shown,
	lineAgain  = 30 * time.Second       // and how long one seen again is not new
	lineIn     = 320 * time.Millisecond
	lineOut    = 500 * time.Millisecond
	maxLines   = 5
)

type floatLine struct {
	id           uint64
	class, plate string
	at           time.Duration
	up           float64 // rows above the bottom, on its way to its place
}

type floatPending struct {
	plate       string
	since, last time.Duration
}

// floats are the lines on the picture; it is shown one moment after another.
type floats struct {
	lines   []*floatLine // the newest last
	pending map[uint64]*floatPending
	said    map[string]time.Duration
	last    time.Duration

	row    int // height of a line
	glyphs map[string]*mask
	icons  map[string]*sprite
}

func (p *painter) newFloats() *floats {
	f := &floats{pending: map[uint64]*floatPending{}, said: map[string]time.Duration{}, icons: map[string]*sprite{}}
	f.row = max(18, min(p.w, p.h)/22) &^ 1
	f.glyphs = p.masks(p.look.Glyphs, f.row*7/10)
	for k, b := range p.look.Icons {
		if s := p.sprite(b, f.row*3/4); s != nil {
			f.icons[k] = s
		}
	}
	return f
}

// see takes what is on the picture at one moment.
func (f *floats) see(boxes []Box, now time.Duration) {
	for _, b := range boxes {
		if b.Plate == "" {
			continue
		}
		w := f.pending[b.ID]
		if w == nil || w.plate != b.Plate {
			f.pending[b.ID] = &floatPending{b.Plate, now, now}
			continue
		}
		w.last = now
		if now-w.since < lineSteady {
			continue
		}
		said, again := f.said[b.Plate]
		if i := slices.IndexFunc(f.lines, func(l *floatLine) bool { return l.id == b.ID }); i >= 0 {
			f.lines[i].plate = b.Plate // read better since
		} else if !again || now-said > lineAgain {
			f.lines = append(f.lines, &floatLine{id: b.ID, class: b.Class, plate: b.Plate, at: now, up: -0.6})
		}
		f.said[b.Plate] = now
	}
	if n := len(f.lines) - maxLines; n > 0 {
		f.lines = f.lines[n:]
	}
	f.lines = slices.DeleteFunc(f.lines, func(l *floatLine) bool { return now-l.at > lineStays })
	for id, w := range f.pending {
		if now-w.last > lineAgain {
			delete(f.pending, id)
		}
	}
	for s, at := range f.said {
		if now-at > lineAgain {
			delete(f.said, s)
		}
	}
}

func (f *floats) paint(p *painter, boxes []Box, now time.Duration) {
	f.see(boxes, now)
	step := 1 - math.Exp(-float64(max(0, now-f.last))/float64(90*time.Millisecond))
	f.last = now
	gap := f.row / 5
	for i, l := range f.lines {
		l.up += (float64(len(f.lines)-1-i) - l.up) * step
		age := now - l.at
		a := min(1, float64(age)/float64(lineIn), float64(lineStays-age)/float64(lineOut))
		// They fade towards the top.
		a *= min(1, 1-(l.up-1.5)*0.25)
		if a <= 0 {
			continue
		}
		p.line(f, l, gap, p.h-gap-f.row-int(math.Round(l.up*float64(f.row+gap))), a)
	}
}

func (p *painter) line(f *floats, l *floatLine, x, y int, a float64) {
	var text []*mask
	for _, r := range displayPlate(l.plate, l.class == "motorcycle" || l.class == "motorbike") {
		if m := f.glyphs[string(r)]; m != nil {
			text = append(text, m)
		}
	}
	if len(text) == 0 {
		return
	}
	icon := f.icons[l.class]
	if icon == nil {
		icon = f.icons["car"]
	}
	pad := f.row / 8
	at := x + pad
	if icon != nil {
		at += icon.w + f.row/4
	} else {
		at += f.row / 4
	}
	p.pill(x, y, at+width(text)+f.row*2/5-x, f.row, 0.5*a)
	if icon != nil {
		p.blend(icon, x+pad, y+(f.row-icon.h)/2, a)
	}
	for _, m := range text {
		p.white(m, at, y+(f.row-m.h)/2, a)
		at += m.w
	}
}

// mix moves the pixel (x, y) towards a colour; its colour part is shared by
// four, so each gives a quarter.
func (p *painter) mix(x, y int, c yuv, a float64) {
	if x < 0 || y < 0 || x >= p.w || y >= p.h || a <= 0 {
		return
	}
	to := func(b *byte, v byte, a float64) { *b = byte(float64(*b) + (float64(v)-float64(*b))*a + 0.5) }
	to(&p.pix[y*p.w+x], c.y, a)
	i := p.w*p.h + y/2*p.w + x&^1
	quarter := 1 - math.Sqrt(math.Sqrt(1-min(a, 1)))
	to(&p.pix[i], c.u, quarter)
	to(&p.pix[i+1], c.v, quarter)
}

// pill darkens a bar with round ends.
func (p *painter) pill(x, y, w, h int, a float64) {
	r := float64(h) / 2
	black := yuv{16, 128, 128}
	for dy := range h {
		for dx := range w {
			cx := math.Max(r-float64(dx)-0.5, float64(dx)+0.5-(float64(w)-r))
			cover := 1.0
			if cx > 0 {
				cover = min(1, max(0, r+0.5-math.Hypot(cx, float64(dy)+0.5-r)))
			}
			p.mix(x+dx, y+dy, black, a*cover)
		}
	}
}

func (p *painter) white(m *mask, x, y int, a float64) {
	for dy := range m.h {
		for dx := range m.w {
			p.mix(x+dx, y+dy, yuv{235, 128, 128}, a*float64(m.a[dy*m.w+dx])/255)
		}
	}
}

// sprite is a picture with its colours, at the size it is drawn.
type sprite struct {
	w, h int
	c    []yuv
	a    []byte
}

func (p *painter) sprite(b []byte, h int) *sprite {
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	in := img.Bounds()
	w := max(1, int(math.Round(float64(in.Dx())*float64(h)/float64(in.Dy()))))
	s := &sprite{w: w, h: h, c: make([]yuv, w*h), a: make([]byte, w*h)}
	for y := range h {
		y0 := in.Min.Y + y*in.Dy()/h
		y1 := max(y0+1, in.Min.Y+(y+1)*in.Dy()/h)
		for x := range w {
			x0 := in.Min.X + x*in.Dx()/w
			x1 := max(x0+1, in.Min.X+(x+1)*in.Dx()/w)
			var r, g, bl, a, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					// With the opacity in the colours, so clear pixels do not count.
					q := color.RGBAModel.Convert(img.At(xx, yy)).(color.RGBA)
					r, g, bl, a, n = r+uint32(q.R), g+uint32(q.G), bl+uint32(q.B), a+uint32(q.A), n+1
				}
			}
			if a == 0 {
				continue
			}
			s.a[y*w+x] = byte(a / n)
			s.c[y*w+x] = p.colour(min(255, r*255/a)<<16 | min(255, g*255/a)<<8 | min(255, bl*255/a))
		}
	}
	return s
}

func (p *painter) blend(s *sprite, x, y int, a float64) {
	for dy := range s.h {
		for dx := range s.w {
			if o := s.a[dy*s.w+dx]; o > 0 {
				p.mix(x+dx, y+dy, s.c[dy*s.w+dx], a*float64(o)/255)
			}
		}
	}
}
