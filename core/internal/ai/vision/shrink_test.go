package vision

import "testing"

// TestShrink: fine stripes become their average, not a random few of them.
func TestShrink(t *testing.T) {
	img := NewRGB(700, 300)
	for y := range 300 {
		for x := range 700 {
			if x%2 == 0 {
				i := (y*700 + x) * 3
				img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 200, 100, 40
			}
		}
	}
	for _, size := range [][2]int{{100, 43}, {333, 299}, {1, 1}} {
		out := img.Shrink(size[0], size[1])
		if out.W != size[0] || out.H != size[1] {
			t.Fatalf("%dx%d", out.W, out.H)
		}
		if size[0] > 300 {
			continue
		}
		for i := 0; i < len(out.Pix); i += 3 {
			if r, g := int(out.Pix[i]), int(out.Pix[i+1]); r < 84 || r > 116 || g < 42 || g > 58 {
				t.Fatalf("%v: pixel %d is %d,%d", size, i/3, r, g)
			}
		}
	}
	if out := img.Shrink(1400, 600); out.W != 1400 || out.H != 600 {
		t.Error("enlarging")
	}
}
