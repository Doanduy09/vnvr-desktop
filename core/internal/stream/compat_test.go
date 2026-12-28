package stream

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCompatWithoutFFmpeg(t *testing.T) {
	_, err := NewTranscoder("", slog.Default()).OpenCompat(context.Background(), nil)
	if !errors.Is(err, ErrCompat) {
		t.Fatalf("err %v", err)
	}
}

// A source that fails gives its slot back.
func TestCompatSlotBack(t *testing.T) {
	tc := NewTranscoder("ffmpeg", slog.Default())
	gone := errors.New("camera gone")
	for range MaxCompat + 1 {
		_, err := tc.OpenCompat(context.Background(), func(context.Context, string) (MSEStream, error) { return nil, gone })
		if !errors.Is(err, gone) {
			t.Fatalf("err %v", err)
		}
	}
}

func TestCompatReal(t *testing.T) {
	ffmpeg := os.Getenv("VNVR_TEST_FFMPEG")
	if ffmpeg == "" {
		t.Skip("set VNVR_TEST_FFMPEG")
	}
	enc := "libx265"
	if runtime.GOOS == "windows" {
		enc = "hevc_mf"
	}
	path := filepath.Join(t.TempDir(), "h265.mp4")
	if out, err := exec.Command(ffmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=2592x1944:rate=20",
		"-t", "3", "-c:v", enc, "-pix_fmt", "yuv420p",
		"-movflags", "frag_every_frame+empty_moov+default_base_moof", path).CombinedOutput(); err != nil {
		t.Fatalf("test video: %v: %s", err, out)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The bundled ffmpeg decodes it, where it is there.
	if own := os.Getenv("VNVR_TEST_BUNDLED_FFMPEG"); own != "" {
		ffmpeg = own
	}
	tc := NewTranscoder(ffmpeg, slog.Default())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := tc.OpenCompat(ctx, func(context.Context, string) (MSEStream, error) {
		return &fileSource{mime: `video/mp4; codecs="hvc1.1.6.L153.B0"`, msgs: [][]byte{raw}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Mime() != CompatMime {
		t.Fatalf("mime %q", s.Mime())
	}
	b, err := s.Next(ctx)
	if err != nil || len(b) < 1000 || b[0] != 0xff || b[1] != 0xd8 {
		t.Fatalf("picture: %d bytes, %v", len(b), err)
	}
}

// goneSource gives its video, then fails like a camera that dropped.
type goneSource struct{ msgs [][]byte }

func (g *goneSource) Mime() string { return `video/mp4; codecs="hvc1.1.6.L153.B0"` }
func (g *goneSource) Close()       {}
func (g *goneSource) Next(context.Context) ([]byte, error) {
	if len(g.msgs) == 0 {
		time.Sleep(3 * time.Second)
		return nil, errors.New("camera gone")
	}
	b := g.msgs[0]
	g.msgs = g.msgs[1:]
	return b, nil
}

// A source that drops must not read as the converter failing: the UI counts
// the latter against showing the camera as video at all.
func TestTranscodeSourceGone(t *testing.T) {
	ffmpeg := os.Getenv("VNVR_TEST_FFMPEG")
	if ffmpeg == "" {
		t.Skip("set VNVR_TEST_FFMPEG")
	}
	path := filepath.Join(t.TempDir(), "h265.mp4")
	enc := "libx265"
	if runtime.GOOS == "windows" {
		enc = "hevc_mf"
	}
	if out, err := exec.Command(ffmpeg, "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=20",
		"-t", "2", "-c:v", enc, "-pix_fmt", "yuv420p", "-movflags", "frag_every_frame+empty_moov+default_base_moof", path).CombinedOutput(); err != nil {
		t.Fatalf("test video: %v: %s", err, out)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tc := NewTranscoder(ffmpeg, slog.Default())
	if !tc.Available() {
		t.Skip("no encoder on this system")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := tc.Open(ctx, 0, func(context.Context, string) (MSEStream, error) { return &goneSource{msgs: [][]byte{raw}}, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for {
		if _, err = s.Next(ctx); err != nil {
			break
		}
	}
	if !strings.Contains(err.Error(), "the source of the converted video stopped") {
		t.Fatalf("err %v", err)
	}
}
