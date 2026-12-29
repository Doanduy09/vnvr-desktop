package clipboxes

import (
	"bytes"
	"errors"
	"image"
	_ "image/png" // the words come as PNGs
	"math"
	"slices"
	"time"
)

// Zone is a counting line or an area, points normalised.
type Zone struct {
	Line   bool
	Points [][2]float32
}

// Look is what to draw and how. The words come as pictures from the app,
// which has the fonts and the language; only their opacity is used.
type Look struct {
	People, Vehicles, Others bool
	Zones                    []Zone
	// Trim moves the boxes later (+) or earlier (-): the camera's own
	// correction, "Box timing" in the app.
	Trim time.Duration
	// Labels are the names of the kinds, by class; Glyphs single
	// characters, for plates and for a class without a name.
	Labels, Glyphs map[string][]byte
	// Plates float up at the bottom left as they are read, as on the live
	// picture, each after its class's Icon; Badge, at the top right, says that
	// the AI is on; Brand, at the bottom in the middle, where the clip was made. These pictures keep their colours.
	Plates bool
	Icons  map[string][]byte
	Badge  []byte
	Brand  []byte
}

const (
	maxWords    = 256
	maxWordPNG  = 64 << 10
	maxWordSide = 2048
	maxZones    = 64
	maxPoints   = 64
)

// Check says whether a Look from outside can be used.
func (l Look) Check() error {
	if len(l.Labels) > maxWords || len(l.Glyphs) > maxWords || len(l.Icons) > maxWords || len(l.Zones) > maxZones {
		return errors.New("too much to draw")
	}
	signs := map[string][]byte{}
	for k, b := range map[string][]byte{"badge": l.Badge, "brand": l.Brand} {
		if len(b) > 0 {
			signs[k] = b
		}
	}
	for _, m := range []map[string][]byte{l.Labels, l.Glyphs, l.Icons, signs} {
		for _, b := range m {
			c, _, err := image.DecodeConfig(bytes.NewReader(b))
			if err != nil || len(b) > maxWordPNG || c.Width < 1 || c.Height < 1 || c.Width > maxWordSide || c.Height > maxWordSide {
				return errors.New("bad picture of a word")
			}
		}
	}
	for _, z := range l.Zones {
		if len(z.Points) > maxPoints {
			return errors.New("too many points")
		}
		for _, p := range z.Points {
			if !(p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1) {
				return errors.New("point outside the picture")
			}
		}
	}
	if l.Trim < -10*time.Second || l.Trim > 10*time.Second {
		return errors.New("bad box timing")
	}
	return nil
}

func (l Look) shows(class string) bool {
	switch class {
	case "person":
		return l.People
	case "car", "motorbike", "motorcycle", "bus", "truck", "bicycle":
		return l.Vehicles
	}
	return l.Others
}

// The colours of the live picture (LiveGuard.svelte).
func colourOf(class string) uint32 {
	switch class {
	case "person":
		return 0x7db8ff
	case "motorcycle", "motorbike":
		return 0xfacc15
	case "bicycle":
		return 0x22d3ee
	case "truck":
		return 0xfb923c
	case "bus":
		return 0xd8a4ff
	}
	return 0x34d399
}

const (
	lineColour = 0xf59e0b
	zoneColour = 0xa78bfa
	inkColour  = 0x0b1220
)

type yuv struct{ y, u, v byte }

// mask is a word at the size it is drawn: one opacity a pixel.
type mask struct {
	w, h int
	a    []byte
}

// painter draws on NV12 pictures of one size.
type painter struct {
	w, h   int
	look   Look
	stroke int // of the boxes
	text   int // height of a label
	labels map[string]*mask
	glyphs map[string]*mask
	pix    []byte
	float  *floats // nil: no plates floating
	badge  *sprite
	brand  *sprite
}

func newPainter(w, h int, l Look) *painter {
	short := min(w, h)
	p := &painter{w: w, h: h, look: l, stroke: max(2, short/360), text: max(14, short/38)}
	p.labels, p.glyphs = p.masks(l.Labels, p.text), p.masks(l.Glyphs, p.text)
	if l.Plates {
		p.float = p.newFloats()
	}
	p.badge, p.brand = p.sprite(l.Badge, max(24, short/14)), p.sprite(l.Brand, max(24, short/14))
	return p
}

func (p *painter) masks(in map[string][]byte, h int) map[string]*mask {
	out := map[string]*mask{}
	for k, b := range in {
		if img, _, err := image.Decode(bytes.NewReader(b)); err == nil {
			out[k] = scaled(img, h)
		}
	}
	return out
}

// scaled is the picture's opacity at height h, each pixel the mean of what it covers.
func scaled(img image.Image, h int) *mask {
	b := img.Bounds()
	w := max(1, int(math.Round(float64(b.Dx())*float64(h)/float64(b.Dy()))))
	m := &mask{w: w, h: h, a: make([]byte, w*h)}
	for y := range h {
		y0 := b.Min.Y + y*b.Dy()/h
		y1 := max(y0+1, b.Min.Y+(y+1)*b.Dy()/h)
		for x := range w {
			x0 := b.Min.X + x*b.Dx()/w
			x1 := max(x0+1, b.Min.X+(x+1)*b.Dx()/w)
			var sum, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					_, _, _, a := img.At(xx, yy).RGBA()
					sum += a >> 8
					n++
				}
			}
			m.a[y*w+x] = byte(sum / n)
		}
	}
	return m
}

// colour in the matrix players take for a picture of this size.
func (p *painter) colour(rgb uint32) yuv {
	r, g, b := float64(rgb>>16&255), float64(rgb>>8&255), float64(rgb&255)
	kr, kb := 0.2126, 0.0722
	if p.h < 720 {
		kr, kb = 0.299, 0.114
	}
	y := kr*r + (1-kr-kb)*g + kb*b
	return yuv{
		byte(math.Round(16 + y*219/255)),
		byte(math.Round(128 + (b-y)/(2*(1-kb))*224/255)),
		byte(math.Round(128 + (r-y)/(2*(1-kr))*224/255)),
	}
}

func (p *painter) fill(x0, y0, x1, y1 int, c yuv) {
	x0, y0, x1, y1 = max(0, x0), max(0, y0), min(p.w, x1), min(p.h, y1)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for y := y0; y < y1; y++ {
		row := p.pix[y*p.w+x0 : y*p.w+x1]
		for i := range row {
			row[i] = c.y
		}
	}
	uv := p.pix[p.w*p.h:]
	for y := y0 / 2; y < (y1+1)/2; y++ {
		for x := x0 / 2; x < (x1+1)/2; x++ {
			uv[y*p.w+2*x], uv[y*p.w+2*x+1] = c.u, c.v
		}
	}
}

// ink writes a word; the colour under it stays, only darker.
func (p *painter) ink(m *mask, x0, y0 int) {
	dark := int(p.colour(inkColour).y)
	for y := range m.h {
		if y0+y < 0 || y0+y >= p.h {
			continue
		}
		for x := range m.w {
			if x0+x < 0 || x0+x >= p.w {
				continue
			}
			if a := int(m.a[y*m.w+x]); a > 0 {
				px := &p.pix[(y0+y)*p.w+x0+x]
				*px = byte((int(*px)*(255-a) + dark*a) / 255)
			}
		}
	}
}

// word is the picture of s; one glyph after another when it has none of its own.
func (p *painter) word(s string) []*mask {
	if m := p.labels[s]; m != nil {
		return []*mask{m}
	}
	return p.spell(s)
}

func (p *painter) spell(s string) []*mask {
	var out []*mask
	for _, r := range s {
		if m := p.glyphs[string(r)]; m != nil {
			out = append(out, m)
		}
	}
	return out
}

func width(ms []*mask) (w int) {
	for _, m := range ms {
		w += m.w
	}
	return w
}

func (p *painter) tag(ms []*mask, x, y int, c yuv) {
	w := width(ms)
	if w == 0 {
		return
	}
	pad := p.text / 4
	x = max(0, min(x, p.w-w-2*pad))
	p.fill(x, y, x+w+2*pad, y+p.text, c)
	x += pad
	for _, m := range ms {
		p.ink(m, x, y)
		x += m.w
	}
}

func (p *painter) box(b Box) {
	c, s := p.colour(colourOf(b.Class)), p.stroke
	x0, y0 := int(b.Rect[0]*float32(p.w)), int(b.Rect[1]*float32(p.h))
	x1, y1 := int(b.Rect[2]*float32(p.w)), int(b.Rect[3]*float32(p.h))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	p.fill(x0, y0, x1, y0+s, c)
	p.fill(x0, y1-s, x1, y1, c)
	p.fill(x0, y0, x0+s, y1, c)
	p.fill(x1-s, y0, x1, y1, c)
	// At the edge of the picture the labels go inside.
	top := y0 - p.text
	if top < 0 {
		top = max(0, y0)
	}
	p.tag(p.word(b.Class), x0, top, c)
	if b.Plate != "" {
		below := y1
		if below+p.text > p.h {
			below = min(y1, p.h) - p.text
		}
		p.tag(p.spell(displayPlate(b.Plate, b.Class == "motorcycle" || b.Class == "motorbike")), x0, below, c)
	}
}

func (p *painter) segment(a, b [2]float32, c yuv, dashed bool) {
	x0, y0 := float64(a[0])*float64(p.w), float64(a[1])*float64(p.h)
	x1, y1 := float64(b[0])*float64(p.w), float64(b[1])*float64(p.h)
	n := math.Hypot(x1-x0, y1-y0)
	dash := float64(6 * p.stroke)
	for d := 0.0; d <= n; d++ {
		if dashed && int(d/dash)%2 == 1 {
			continue
		}
		f := 0.0
		if n > 0 {
			f = d / n
		}
		x, y := int(x0+(x1-x0)*f)-p.stroke/2, int(y0+(y1-y0)*f)-p.stroke/2
		p.fill(x, y, x+p.stroke, y+p.stroke, c)
	}
}

// paint draws the moment at on one NV12 picture.
func (p *painter) paint(pix []byte, samples []Sample, at time.Duration) {
	p.pix = pix
	for _, z := range p.look.Zones {
		pts, c := z.Points, p.colour(lineColour)
		if !z.Line {
			c = p.colour(zoneColour)
			if len(pts) > 2 {
				pts = append(slices.Clone(pts), pts[0])
			}
		}
		for i := 1; i < len(pts); i++ {
			p.segment(pts[i-1], pts[i], c, !z.Line)
		}
	}
	boxes := boxesAt(samples, at-p.look.Trim)
	for _, b := range boxes {
		if p.look.shows(b.Class) {
			p.box(b)
		}
	}
	if p.float != nil {
		p.float.paint(p, boxes, at)
	}
	if p.brand != nil {
		p.blend(p.brand, (p.w-p.brand.w)/2, p.h-p.brand.h-max(0, p.h/300), 1)
	}
	if p.badge != nil {
		// Below the time that most cameras write at the top.
		p.blend(p.badge, p.w-p.badge.w-max(4, p.h/90), p.h/13, 1)
	}
}

// Anything says whether there is something to draw at all.
func Anything(l Look, samples []Sample) bool {
	if len(l.Zones) > 0 {
		return true
	}
	for _, s := range samples {
		for _, b := range s.Boxes {
			if l.shows(b.Class) || l.Plates && b.Plate != "" {
				return true
			}
		}
	}
	return false
}
