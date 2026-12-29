package ask

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

// maxSide bounds what is sent: larger costs more and is scaled down there.
const maxSide = 1280

// Prepare cuts the picture to the zone, when there is one, with a little room
// around it, and makes it small. What is outside does not leave the computer.
func Prepare(jpg []byte, z *zone.Zone) ([]byte, error) {
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		return nil, err
	}
	r := img.Bounds()
	if z != nil && len(z.Points) > 0 {
		x1, y1, x2, y2 := 1.0, 1.0, 0.0, 0.0
		for _, p := range z.Points {
			x1, y1, x2, y2 = math.Min(x1, p.X), math.Min(y1, p.Y), math.Max(x2, p.X), math.Max(y2, p.Y)
		}
		const room = 0.03
		w, h := float64(r.Dx()), float64(r.Dy())
		cut := image.Rect(int((x1-room)*w), int((y1-room)*h), int((x2+room)*w), int((y2+room)*h)).Add(r.Min).Intersect(r)
		if !cut.Empty() {
			r = cut
		}
	}
	if sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		img = sub.SubImage(r)
	} else if r != img.Bounds() {
		return nil, errors.New("this picture cannot be cut")
	}
	return vision.FromImage(img).JPEG(85, maxSide)
}

// TestPicture is a drawn picture for trying a service: no camera is involved.
func TestPicture() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for y := range 240 {
		for x := range 320 {
			c := color.RGBA{40, 90, 160, 255}
			if (x-160)*(x-160)+(y-120)*(y-120) < 70*70 {
				c = color.RGBA{240, 200, 40, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	return b.Bytes()
}
