package clipboxes

import (
	"testing"
	"time"
)

func plateBox(id uint64, plate string) []Box {
	return []Box{{ID: id, Class: "car", Rect: [4]float32{.4, .4, .6, .6}, Plate: plate}}
}

func (f *floats) texts() (out []string) {
	for _, l := range f.lines {
		out = append(out, l.plate)
	}
	return out
}

// The same cases as the live picture's plate-feed.ts.
func TestFloats(t *testing.T) {
	f := newPainter(640, 360, Look{Plates: true}).float
	f.see(plateBox(1, "30E23510"), 0)
	if len(f.lines) != 0 {
		t.Error("shown before it reads steadily")
	}
	f.see(plateBox(1, "30E23510"), 500*time.Millisecond)
	f.see(plateBox(1, "30E23511"), time.Second)
	f.see(plateBox(1, "30E23511"), 1500*time.Millisecond)
	if got := f.texts(); len(got) != 1 || got[0] != "30E23511" {
		t.Errorf("not corrected where it stands: %v", got)
	}
	f.see(plateBox(2, "30E23511"), 3*time.Second)
	f.see(plateBox(2, "30E23511"), 4*time.Second)
	if len(f.lines) != 1 {
		t.Errorf("the same vehicle twice: %v", f.texts())
	}
	for i := range uint64(7) {
		at := 5*time.Second + time.Duration(i)*time.Second
		p := "51F0000" + string(rune('0'+i))
		f.see(plateBox(10+i, p), at)
		f.see(plateBox(10+i, p), at+500*time.Millisecond)
	}
	if got := f.texts(); len(got) != maxLines || got[maxLines-1] != "51F00006" {
		t.Errorf("lines: %v", got)
	}
	f.see(nil, 40*time.Second)
	if len(f.lines) != 0 {
		t.Errorf("still there: %v", f.texts())
	}
}

// A plate read darkens the bottom left, the badge marks the top right, and
// neither writes past a small picture.
func TestPaintFloats(t *testing.T) {
	look := Look{Plates: true, Glyphs: map[string][]byte{"3": word(t, 30)}, Icons: map[string][]byte{"car": word(t, 48)}, Badge: word(t, 90), Brand: word(t, 90)}
	if err := look.Check(); err != nil {
		t.Fatal(err)
	}
	if !Anything(look, []Sample{{0, plateBox(1, "333")}}) {
		t.Error("plates alone are something to draw")
	}
	for _, size := range [][2]int{{640, 360}, {16, 16}} {
		w, h := size[0], size[1]
		p := newPainter(w, h, look)
		var pix []byte
		for i := range 30 {
			at := time.Duration(i) * 100 * time.Millisecond
			pix = make([]byte, w*h*3/2)
			for j := range pix {
				pix[j] = 128
			}
			p.paint(pix, []Sample{{at, plateBox(1, "333")}}, at)
		}
		if w < 100 {
			continue
		}
		changed := func(x0, y0, x1, y1 int) (n int) {
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					if pix[y*w+x] != 128 {
						n++
					}
				}
			}
			return n
		}
		if changed(0, h-30, 80, h) < 200 || changed(w-60, 0, w, 60) < 50 || changed(0, 0, w-100, 60) != 0 || changed(w/2-20, h-40, w/2+20, h) < 50 || changed(w-150, h-40, w, h) != 0 {
			t.Error("plates, badge or brand not where they belong")
		}
	}
	if (Look{Badge: []byte("no")}).Check() == nil {
		t.Error("a bad badge was taken")
	}
}
