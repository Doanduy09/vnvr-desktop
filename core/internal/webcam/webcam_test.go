package webcam

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const avfList = `[AVFoundation indev @ 0x1] AVFoundation video devices:
[AVFoundation indev @ 0x1] [0] USB Camera [HD]  [uid:0x1420000046d0825] [serial:ABC123]
[AVFoundation indev @ 0x1] [1] FaceTime HD Camera  [uid:3F45E80A-0176-46F7-B185-BB9E2C0E82E3]
[AVFoundation indev @ 0x1] [2] Capture screen 0
[AVFoundation indev @ 0x1] AVFoundation audio devices:
[AVFoundation indev @ 0x1] [0] Mic  [uid:BuiltInMicrophoneDevice]
[in#0 @ 0x2] Error opening input: Input/output error`

const dshowList = `[dshow @ 000001] "HD Webcam C270" (video)
[dshow @ 000001]   Alternative name "@device_pnp_\\?\usb#vid_046d&pid_0825&mi_00#7&1&0&0000#{65e8773d-8f56-11d0-a3b9-00a0c9223196}\global"
[dshow @ 000001] "OBS Virtual Camera" (none)
[dshow @ 000001]   Alternative name "@device_sw_{860BB310-5D01-11D0-BD3B-00A0C911CE86}\{A3FCE0F5}"
[dshow @ 000001] "Microphone (HD Webcam C270)" (audio)
[dshow @ 000001]   Alternative name "@device_cm_{33D9A762}\wave_{1}"`

const dshowModes = `[dshow @ 000001] DirectShow video device options (from video devices)
[dshow @ 000001]  Pin "Capture" (alternative pin name "0")
[dshow @ 000001]   pixel_format=yuyv422  min s=640x480 fps=5 max s=640x480 fps=30
[dshow @ 000001]   pixel_format=yuyv422  min s=640x480 fps=5 max s=640x480 fps=30 (tv, bt470bg/bt709/unknown, topleft)
[dshow @ 000001]   pixel_format=yuyv422  min s=1280x720 fps=5 max s=1280x720 fps=10
[dshow @ 000001]   vcodec=mjpeg  min s=1280x720 fps=5 max s=1280x720 fps=30
[dshow @ 000001]   vcodec=h264  min s=1280x720 fps=5 max s=1280x720 fps=30
[dshow @ 000001]   vcodec=mjpeg  min s=1920x1080 fps=5 max s=1920x1080 fps=30`

func TestParse(t *testing.T) {
	l := parseAVFoundation(avfList)
	if len(l) != 2 || l[0] != (Device{"0x1420000046d0825", "USB Camera [HD]"}) || l[1].Name != "FaceTime HD Camera" {
		t.Fatalf("avfoundation: %+v", l)
	}
	l = parseDshow(dshowList)
	if len(l) != 1 || l[0].Name != "HD Webcam C270" || !strings.HasPrefix(l[0].ID, `@device_pnp_\\?\usb#vid_046d`) {
		t.Fatalf("dshow: %+v", l)
	}
	m := choose(parseDshowModes(dshowModes))
	if m == nil || m.Width != 1280 || m.FPS != 30 || strings.Join(m.input, " ") != "-vcodec mjpeg" {
		t.Fatalf("dshow mode: %+v", m)
	}
	m = choose(parseAVFoundationModes("[x]   640x480@[1.000000 30.000030]fps\n[x]   1920x1080@[1.000000 30.000030]fps\n[x]   1280x720@[1.000000 60.000240]fps\n[x]   1280x720@[1.000000 30.000030]fps\n"))
	if m == nil || m.Width != 1280 || m.fps != "30.000030" {
		t.Fatalf("avfoundation mode: %+v", m)
	}
	if m = choose([]Mode{{Width: 1920, Height: 1080, FPS: 30}, {Width: 3840, Height: 2160, FPS: 30}}); m.Width != 1920 {
		t.Fatalf("only big modes: %+v", m)
	}
	if choose(nil) != nil {
		t.Fatal("no modes")
	}
}

func TestExplain(t *testing.T) {
	for said, want := range map[string]error{
		"[avfoundation @ 0x1] Failed to create AV capture input device: Cannot use FaceTime HD Camera":       ErrDenied,
		"[dshow @ 1] Could not run graph (sometimes caused by a device already in use by other application)": ErrBusy,
		"[dshow @ 1] Could not find video device with name [x] among source devices of type video.":          ErrMissing,
		"something else": ErrFailed,
	} {
		if err := explain(said, errors.New("exit status 1")); !errors.Is(err, want) {
			t.Errorf("%q: %v", said, err)
		}
	}
}

// packet makes one TS packet.
func packet(pid int, key bool, n byte) []byte {
	p := bytes.Repeat([]byte{n}, tsPacket)
	p[0], p[1], p[2], p[3] = 0x47, byte(pid>>8), byte(pid), 0x10
	if key {
		p[3], p[4], p[5] = 0x30, 7, 0x50
	}
	return p
}

// picture is one picture as ffmpeg writes it: tables, then video.
func picture(key bool, n byte) []byte {
	return bytes.Join([][]byte{packet(0, false, n), packet(0x1000, false, n), packet(0x100, key, n), packet(0x100, false, n)}, nil)
}

type fake struct {
	devs   []Device
	fail   error
	silent bool
	opens  atomic.Int32
	open   atomic.Int32
}

func (f *fake) List(context.Context) ([]Device, error) { return f.devs, nil }
func (f *fake) Modes(context.Context, string) ([]Mode, error) {
	return []Mode{{Width: 640, Height: 480, FPS: 30}}, nil
}
func (f *fake) Run(ctx context.Context, _ string, _ *Mode, out func([]byte)) error {
	if f.fail != nil {
		return f.fail
	}
	f.opens.Add(1)
	if f.open.Add(1) > 1 {
		return ErrBusy
	}
	defer f.open.Add(-1)
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			time.Sleep(20 * time.Millisecond) // a camera takes a moment to close
			return ctx.Err()
		case <-time.After(2 * time.Millisecond):
		}
		if f.silent {
			continue
		}
		p := picture(i%10 == 0, byte(i))
		out(p[:300]) // pieces that end inside a packet
		out(p[300:])
	}
}

func start(t *testing.T, f *fake) *Service {
	t.Helper()
	if f.devs == nil {
		f.devs = []Device{{ID: "cam", Name: "Cam"}}
	}
	s, err := New("", Options{Source: f, Idle: 40 * time.Millisecond, Stall: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

func TestReadersShareOneCamera(t *testing.T) {
	f := &fake{}
	s := start(t, f)
	if err := s.Test(context.Background(), "cam"); err != nil {
		t.Fatal(err)
	}
	var bodies []io.ReadCloser
	for range 3 {
		res, err := http.Get(s.Address("cam"))
		if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Type") != "video/mp2t" {
			t.Fatalf("%v %v", res, err)
		}
		b := make([]byte, 40*tsPacket)
		if _, err := io.ReadFull(res.Body, b); err != nil {
			t.Fatal(err)
		}
		// Tables first, then a picture that needs no other.
		if pid(b) != 0 || pid(b[tsPacket:]) != 0x1000 || !randomAccess(b[2*tsPacket:]) {
			t.Fatal("does not start at a key picture")
		}
		for i := 0; i < len(b); i += tsPacket {
			if b[i] != 0x47 {
				t.Fatal("lost the packet boundary")
			}
		}
		bodies = append(bodies, res.Body)
	}
	if f.opens.Load() != 1 {
		t.Fatalf("opened %d times", f.opens.Load())
	}
	if m, ok := s.Picture("cam"); !ok || m.Width != 640 {
		t.Fatal("mode not kept")
	}
	for _, b := range bodies {
		b.Close()
	}
	eventually(t, "the camera stays on with nobody watching", func() bool { return f.open.Load() == 0 })
	// Opened again at once: never two programs on one camera.
	for range 5 {
		if err := s.Test(context.Background(), "cam"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(45 * time.Millisecond)
	}
}

func TestRefuses(t *testing.T) {
	f := &fake{}
	s := start(t, f)
	if err := s.Test(context.Background(), "video=other"); !errors.Is(err, ErrMissing) {
		t.Fatalf("unknown camera: %v", err)
	}
	base := s.Address("cam")
	for _, u := range []string{
		strings.Replace(base, s.token, strings.Repeat("0", len(s.token)), 1),
		strings.Replace(base, "/"+s.token, "", 1),
		strings.TrimSuffix(base, ".ts") + "zz.ts",
	} {
		res, err := http.Get(u)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", u, res.StatusCode)
		}
	}
	if f.opens.Load() != 0 {
		t.Fatal("the camera was opened")
	}
}

func TestFailures(t *testing.T) {
	for name, f := range map[string]*fake{"denied": {fail: ErrDenied}, "silent": {silent: true}} {
		t.Run(name, func(t *testing.T) {
			s := start(t, f)
			want := ErrFailed
			if f.fail != nil {
				want = f.fail
			}
			if err := s.Test(context.Background(), "cam"); !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
			res, err := http.Get(s.Address("cam"))
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != http.StatusServiceUnavailable {
				t.Fatalf("status %d", res.StatusCode)
			}
		})
	}
}

// TestRealFFmpeg encodes a file with the real ffmpeg in place of a camera:
// VNVR_FFMPEG=…/ffmpeg VNVR_WEBCAM_SAMPLE=video.mp4.
func TestRealFFmpeg(t *testing.T) {
	bin, sample := os.Getenv("VNVR_FFMPEG"), os.Getenv("VNVR_WEBCAM_SAMPLE")
	if bin == "" || sample == "" {
		t.Skip("needs VNVR_FFMPEG and VNVR_WEBCAM_SAMPLE")
	}
	s := start(t, &fake{})
	s.src, s.stall = fileSource{ffmpegSource{bin, "darwin"}, sample}, 5*time.Second
	begin := time.Now()
	res, err := http.Get(s.Address("cam"))
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("%v %v", res, err)
	}
	defer res.Body.Close()
	t.Logf("first picture after %v", time.Since(begin))
	b, _ := io.ReadAll(io.LimitReader(res.Body, 2_000_000))
	if !randomAccess(b[bytes.Index(b, []byte{0x47, 0x41, 0x00}):]) {
		t.Fatal("does not start at a key picture")
	}
	if out := os.Getenv("VNVR_WEBCAM_OUT"); out != "" {
		_ = os.WriteFile(out, b, 0o600)
	}
}

type fileSource struct {
	ffmpegSource
	file string
}

func (f fileSource) List(context.Context) ([]Device, error) { return []Device{{ID: "cam"}}, nil }
func (f fileSource) Modes(context.Context, string) ([]Mode, error) {
	return []Mode{{Width: 1280, Height: 720, FPS: 30}}, nil
}
func (f fileSource) Run(ctx context.Context, _ string, m *Mode, out func([]byte)) error {
	return f.pipe(ctx, append([]string{"-hide_banner", "-loglevel", "warning", "-re", "-i", f.file}, f.output(m)...), out)
}
