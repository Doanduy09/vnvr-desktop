package clipboxes

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const ms = time.Millisecond

func one(id uint64, x float32) []Box {
	return []Box{{ID: id, Class: "car", Rect: [4]float32{x, 0.4, x + 0.2, 0.6}}}
}

func TestBoxesBetweenSamples(t *testing.T) {
	s := []Sample{{0, one(1, 0)}, {200 * ms, one(1, 0.2)}, {400 * ms, nil}}
	x := func(at time.Duration) float32 {
		b := boxesAt(s, at)
		if len(b) != 1 {
			t.Fatalf("at %v: %d boxes", at, len(b))
		}
		return b[0].Rect[0]
	}
	if got := x(100 * ms); got < 0.099 || got > 0.101 {
		t.Fatalf("half way: %v", got)
	}
	if n := len(boxesAt(s, -ms)); n != 0 {
		t.Fatalf("before the first sample: %d", n)
	}
	// Looked at again at 400 ms, and gone.
	if n := len(boxesAt(s, 410*ms)); n != 0 {
		t.Fatalf("after it left: %d", n)
	}
	// The last sighting: goes on, then stands still, then ends.
	s = s[:2]
	if got := x(300 * ms); got < 0.299 || got > 0.301 {
		t.Fatalf("goes on: %v", got)
	}
	if n := len(boxesAt(s, 900*ms)); n != 0 {
		t.Fatalf("stale: %d", n)
	}
}

func TestTimelineBeforeTheFirstPicture(t *testing.T) {
	var l Timeline
	l.Add(time.Now(), one(1, 0))
	if n := len(l.Samples()); n != 0 {
		t.Fatalf("%d samples without a clock", n)
	}
}

func TestDisplayPlate(t *testing.T) {
	for in, want := range map[string]string{"30E23510": "30E-235.10", "27H2222": "27H-2222", "59X123456": "59X1-234.56", "ABC": "ABC"} {
		if got := displayPlate(in, false); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestParseVideo(t *testing.T) {
	v, ok := parseVideo("  Stream #0:0[0x1](und): Video: hevc (Main) (hvc1 / 0x31637668), yuvj420p(pc), 3840x2160 [SAR 1:1 DAR 16:9], 4000 kb/s, 20 fps, 20 tbr\n")
	if !ok || v != (video{1920, 1080, 20}) {
		t.Fatalf("%+v %v", v, ok)
	}
	v, ok = parseVideo("  Stream #0:0: Video: h264 (High), yuv420p, 960x1080 [SAR 2:1 DAR 16:9], 12.5 fps\n")
	if !ok || v != (video{1920, 1080, 12.5}) {
		t.Fatalf("squeezed: %+v %v", v, ok)
	}
}

func word(t *testing.T, w int) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, 48))
	for y := 10; y < 38; y++ {
		for x := 4; x < w-4; x++ {
			m.Set(x, y, color.NRGBA{A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLookCheck(t *testing.T) {
	if err := (Look{Labels: map[string][]byte{"car": word(t, 80)}}).Check(); err != nil {
		t.Fatal(err)
	}
	for _, l := range []Look{
		{Labels: map[string][]byte{"car": []byte("no")}},
		{Zones: []Zone{{Points: [][2]float32{{2, 0}}}}},
		{Trim: time.Hour},
	} {
		if l.Check() == nil {
			t.Errorf("taken: %+v", l)
		}
	}
}

// Boxes over, on and outside every edge must not write past the picture.
func TestPaintAtTheEdges(t *testing.T) {
	p := newPainter(64, 48, Look{Vehicles: true, Labels: map[string][]byte{"car": word(t, 200)}, Glyphs: map[string][]byte{"3": word(t, 30)},
		Zones: []Zone{{Points: [][2]float32{{0, 0}, {1, 0}, {1, 1}}}, {Line: true, Points: [][2]float32{{0, 1}, {1, 0}}}}})
	for _, r := range [][4]float32{{-1, -1, 2, 2}, {0, 0, 1, 1}, {.9, .9, 1.4, 1.4}, {-.5, -.5, -.1, -.1}, {.5, .5, .5, .5}} {
		p.paint(make([]byte, 64*48*3/2), []Sample{{0, []Box{{ID: 1, Class: "car", Rect: r, Plate: "333"}}}}, 0)
	}
}

// testFFmpeg is the ffmpeg VNVR ships (VNVR_TEST_FFMPEG), and any ffmpeg that makes test videos.
func testFFmpeg(t *testing.T) (ship, maker string) {
	ship = os.Getenv("VNVR_TEST_FFMPEG")
	maker, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg")
	}
	if ship == "" {
		ship = maker
	}
	if !NewRenderer(ship).Available() {
		t.Skip("no encoder on this system")
	}
	return ship, maker
}

func TestRender(t *testing.T) {
	ship, maker := testFFmpeg(t)
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.mp4"), filepath.Join(dir, "in-AI.mp4")
	// Grey, so that a colour in it is a box; fragmented and with sound, as clips are.
	if b, err := exec.Command(maker, "-v", "error", "-f", "lavfi", "-i", "color=gray:s=1280x720:r=20:d=3", "-f", "lavfi", "-i", "sine=d=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "20", "-c:a", "aac", "-movflags", "frag_keyframe+empty_moov+default_base_moof", in).CombinedOutput(); err != nil {
		t.Skipf("cannot make a video: %s", b)
	}
	var samples []Sample
	for at := time.Duration(0); at < 3*time.Second; at += 200 * ms {
		samples = append(samples, Sample{at, one(1, float32(at.Seconds())*0.2)})
	}
	last := 0.0
	r := NewRenderer(ship)
	if err := r.Render(context.Background(), Job{In: in, Out: out, Length: 3 * time.Second, Look: Look{Vehicles: true}, Samples: samples, Progress: func(f float64) { last = f }}); err != nil {
		t.Fatal(err)
	}
	if last < 0.9 {
		t.Errorf("progress ended at %v", last)
	}
	if es, _ := os.ReadDir(dir); len(es) != 2 {
		t.Errorf("left behind: %v", es)
	}
	// At 1.5 s the left edge is at 0.3.
	raw, err := exec.Command(maker, "-v", "error", "-ss", "1.5", "-i", out, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1").Output()
	if err != nil || len(raw) != 1280*720*3 {
		t.Fatalf("copy: %v, %d bytes", err, len(raw))
	}
	edge := -1
	for x := range 1280 {
		i := (360*1280 + x) * 3
		if int(raw[i+1]) > int(raw[i])+60 {
			edge = x
			break
		}
	}
	if edge < 384-14 || edge > 384+14 {
		t.Errorf("box edge at %d, want about 384", edge)
	}
	if b, _ := exec.Command(maker, "-hide_banner", "-i", out).CombinedOutput(); !bytes.Contains(b, []byte("Audio: aac")) {
		t.Errorf("no sound in the copy: %s", b)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	gone := filepath.Join(dir, "gone.mp4")
	if r.Render(ctx, Job{In: in, Out: gone}) == nil {
		t.Error("a stopped copy succeeded")
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("a stopped copy left a file")
	}
}
