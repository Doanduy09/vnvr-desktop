package phonecam

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/webcam"
)

func start(t *testing.T) *Phones {
	t.Helper()
	p, err := New(webcam.Options{Idle: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

var (
	key   = append([]byte{0, 0, 0, 1, 0x67, 1, 0, 0, 0, 1, 0x68, 2, 0, 0, 0, 1, 0x65}, bytes.Repeat([]byte{7}, 5000)...)
	delta = append([]byte{0, 0, 0, 1, 0x41}, bytes.Repeat([]byte{9}, 700)...)
)

func TestInspect(t *testing.T) {
	for _, c := range []struct {
		b       []byte
		key, ok bool
	}{
		{key, true, true}, {delta, false, true},
		{[]byte{0, 0, 1, 0x65, 1, 2}, false, true}, // no parameter sets
		{[]byte{0, 0, 0, 1, 0x67, 1}, false, false}, {[]byte("GET / HTTP/1.1"), false, false}, {nil, false, false},
	} {
		if k, ok := inspect(c.b); k != c.key || ok != c.ok {
			t.Errorf("%x…: key %v ok %v", c.b[:min(len(c.b), 8)], k, ok)
		}
	}
}

func TestPictureFitsPackets(t *testing.T) {
	var m muxer
	for n := 1; n < 800; n++ { // every way the last packet can end
		b := append([]byte{0, 0, 0, 1, 0x41}, make([]byte, n)...)
		out := m.picture(b, int64(n), n%7 == 0)
		if len(out)%packet != 0 {
			t.Fatalf("%d bytes: %d", n, len(out))
		}
		size := 0
		for i := 0; i < len(out); i += packet {
			p := out[i : i+packet]
			if p[0] != 0x47 {
				t.Fatalf("%d bytes: packet %d", n, i/packet)
			}
			if int(p[1]&0x1f)<<8|int(p[2]) == videoPID {
				size += packet - 4
				if p[3]&0x20 != 0 {
					size -= 1 + int(p[4])
				}
			}
		}
		if size != 14+6+len(b) {
			t.Fatalf("%d bytes: carries %d", n, size)
		}
	}
}

func TestFeed(t *testing.T) {
	p := start(t)
	res, err := http.Get(p.Address("phone"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("no phone: status %d", res.StatusCode)
	}
	f := p.Open("phone", "My phone")
	if wanted, _, err := f.Push(nil); wanted || err != nil {
		t.Fatalf("asked for pictures nobody watches: %v", err)
	}
	time.Sleep(2100 * time.Millisecond) // the pause after a failure
	got := make(chan []byte, 1)
	go func() {
		res, err := http.Get(p.Address("phone"))
		if err != nil {
			got <- nil
			return
		}
		b := make([]byte, 10*packet)
		_, _ = io.ReadFull(res.Body, b)
		res.Body.Close()
		got <- b
	}()
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		wanted, k, err := f.Push(nil)
		if err != nil || time.Now().After(end) {
			t.Fatalf("not asked for pictures: %v", err)
		}
		if wanted {
			if !k {
				t.Fatal("not asked for a key picture")
			}
			break
		}
	}
	if _, k, _ := f.Push([]Frame{{1, delta}}); !k {
		t.Fatal("a picture that needs others was taken first")
	}
	if _, k, err := f.Push([]Frame{{33, key}, {66, delta}}); k || err != nil {
		t.Fatalf("still wants a key picture: %v", err)
	}
	b := <-got
	if b == nil || b[1]&0x1f != 0 || b[2] != 0 || !bytes.Contains(b, []byte{0, 0, 0, 1, 0x67}) {
		t.Fatal("the reader did not get the picture")
	}
	if _, _, err := f.Push([]Frame{{99, []byte("no video at all")}}); err != ErrBad {
		t.Fatalf("rubbish: %v", err)
	}
	// The phone connects again: the old feed is over, the new one is not.
	g := p.Open("phone", "My phone")
	if _, _, err := f.Push(nil); err != ErrClosed {
		t.Fatalf("old feed: %v", err)
	}
	if _, _, err := g.Push(nil); err != nil || !p.Sending("phone") {
		t.Fatalf("new feed: %v", err)
	}
	p.End("phone")
	if p.Sending("phone") {
		t.Fatal("still there")
	}
}

func TestQuietPhoneEnds(t *testing.T) {
	p := start(t)
	p.idle = 30 * time.Millisecond
	p.Open("phone", "")
	time.Sleep(100 * time.Millisecond)
	if p.Sending("phone") {
		t.Fatal("a phone that went away is still there")
	}
}

// TestRealDecoder: what the muxer writes, a real demuxer and decoder take.
// VNVR_FFMPEG (with a libx264 or videotoolbox encoder and a full decoder).
func TestRealDecoder(t *testing.T) {
	bin := os.Getenv("VNVR_FFMPEG_FULL")
	if bin == "" {
		t.Skip("needs VNVR_FFMPEG_FULL")
	}
	raw, err := exec.Command(bin, "-v", "error", "-f", "lavfi", "-i", "testsrc=size=640x360:rate=15", "-t", "4",
		"-c:v", "libx264", "-g", "15", "-bf", "0", "-x264-params", "slices=1:repeat-headers=1:aud=1", "-pix_fmt", "yuv420p", "-f", "h264", "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	var m muxer
	var ts []byte
	n := 0
	for _, au := range bytes.Split(raw, []byte{0, 0, 0, 1, 9})[1:] {
		au = au[bytes.Index(au, []byte{0, 0}):]
		k, ok := inspect(au)
		if !ok {
			t.Fatalf("picture %d", n)
		}
		ts = append(ts, m.picture(au, int64(n*1000/15), k)...)
		n++
	}
	cmd := exec.Command(bin, "-v", "warning", "-f", "mpegts", "-i", "-", "-f", "framemd5", "-")
	cmd.Stdin = bytes.NewReader(ts)
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil || said.Len() > 0 {
		t.Fatalf("%v %s", err, said.String())
	}
	if got := bytes.Count(out, []byte("\n0,")); got != n || n != 60 {
		t.Fatalf("%d of %d pictures decoded", got, n)
	}
}
