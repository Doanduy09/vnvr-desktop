package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/aitest"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/pipeline"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/server"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

// windowsCrash is how Go reports an access violation inside a DLL.
const windowsCrash = "Exception 0xc0000005 0x0 0x10 0x7ffa1234\nPC=0x7ffa1234\n\nruntime.cgocall(0x1, 0x2)\n\nrax     0x0\nfs      0x53\ngs      0x2b\n"

type detectFunc func(*vision.RGB) ([]vision.Detection, error)

func (f detectFunc) Detect(img *vision.RGB) ([]vision.Detection, error) { return f(img) }

// fakeGPU makes the fake sidecar one with DirectML, as VNVR_AI_FAKE_GPU says:
// "crash" ends the process on the third frame, "fallback" goes on on the CPU,
// "aftermath" does that and then crashes all the same.
func fakeGPU(eng *pipeline.Engine, srv *server.Server) {
	mode := os.Getenv("VNVR_AI_FAKE_GPU")
	if mode == "" || slices.Contains(os.Args, "-accel=false") {
		return
	}
	var frames atomic.Int32
	eng.StatsEvery = time.Millisecond
	eng.NewDetector = func() pipeline.Detector {
		return detectFunc(func(img *vision.RGB) ([]vision.Detection, error) {
			if frames.Add(1) >= 3 && mode != "fallback" {
				time.Sleep(200 * time.Millisecond) // the core has read "ready" by now
				fmt.Fprint(os.Stderr, windowsCrash)
				os.Exit(2)
			}
			return aitest.Detector{}.Detect(img)
		})
	}
	srv.Current = func() (string, string) {
		if mode == "aftermath" || mode == "fallback" && frames.Load() >= 3 {
			return "cpu", "nano"
		}
		return "directml", "tiny"
	}
}

// startFake runs a manager with one camera on the fake sidecar and returns
// it with the events it announces.
func startFake(t *testing.T, gpu string) (*Manager, chan model.Event) {
	t.Helper()
	ctx, dir := context.Background(), t.TempDir()
	st, err := store.OpenSQLite(ctx, filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dev := model.Device{ID: "abc234", Host: "10.0.0.1", Info: model.DeviceInfo{Vendor: model.VendorDahua}, Channels: []model.Channel{{Index: 1}}}
	if err := st.PutDevice(ctx, dev); err != nil {
		t.Fatal(err)
	}
	if err := PutSettings(ctx, st, dev.ID, 1, ChannelSettings{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VNVR_AI_FAKE_SIDECAR", "1")
	t.Setenv("VNVR_AI_FAKE_GPU", gpu)
	events := make(chan model.Event, 16)
	m := New(Options{Binary: os.Args[0], Store: st, Streams: &fakeStreams{recEnded: make(chan struct{}, 1)},
		EventDir: filepath.Join(dir, "events"), Notify: func(e model.Event) {
			select {
			case events <- e:
			default:
			}
		}, Format: "ppm", Clock: "media", Backoff: 20 * time.Millisecond})
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	return m, events
}

func waitProvider(t *testing.T, m *Manager, want string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if s := m.Status(); s.Running && s.Provider == want {
			return
		}
	}
	t.Fatalf("status %+v, want provider %s", m.Status(), want)
}

// A graphics driver that takes the sidecar down again and again: detection
// goes on without the GPU.
func TestCrashingGPUIsTurnedOff(t *testing.T) {
	m, events := startFake(t, "crash")
	waitProvider(t, m, "directml")
	waitProvider(t, m, "cpu")
	select {
	case <-events:
	case <-time.After(20 * time.Second):
		t.Fatal("no event after the GPU was turned off")
	}
}

// One that moved to the CPU by itself and is taken down later must not start
// on the GPU again, also not after "Try again" (Restart).
func TestCrashAfterFallbackTurnsGPUOff(t *testing.T) {
	old := mayUseDirectML
	mayUseDirectML = true
	t.Cleanup(func() { mayUseDirectML = old }) // after startFake's Stop
	m, events := startFake(t, "aftermath")
	waitModel := func() {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if s := m.Status(); s.Running && s.Model == "fake" { // started with -accel=false
				return
			}
		}
		t.Fatalf("status %+v, still tries the GPU", m.Status())
	}
	waitModel()
	m.Restart()
	waitModel()
	select {
	case <-events:
	case <-time.After(20 * time.Second):
		t.Fatal("no event")
	}
}

func TestSidecarLogKeepsTheCause(t *testing.T) {
	var out bytes.Buffer
	l := &sidecarLog{log: slog.New(slog.NewTextHandler(&out, nil))}
	for _, b := range []byte("level=INFO msg=ready\r\nlevel=WARN msg=\"GPU not used\"\n" + windowsCrash) {
		_, _ = l.Write([]byte{b})
	}
	if got := l.end(); got != "vnvr-ai crashed: Exception 0xc0000005 0x0 0x10 0x7ffa1234" {
		t.Fatalf("cause %q", got)
	}
	for _, want := range []string{"GPU not used", "PC=0x7ffa1234", "0x2b"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("log lacks %q: %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "msg=ready") {
		t.Error("info lines belong to the debug level")
	}

	l = &sidecarLog{log: slog.New(slog.DiscardHandler)}
	_, _ = l.Write([]byte("level=ERROR msg=\"cannot start\""))
	if got := l.end(); got != `level=ERROR msg="cannot start"` {
		t.Fatalf("cause %q", got)
	}
}

// When the sidecar moves to the CPU by itself, the status says so and no
// channel is interrupted.
func TestStatusFollowsFallback(t *testing.T) {
	m, events := startFake(t, "fallback")
	waitProvider(t, m, "cpu")
	if s := m.Status(); s.Model != "nano" {
		t.Fatalf("status %+v", s)
	}
	select {
	case <-events:
	case <-time.After(20 * time.Second):
		t.Fatal("no event")
	}
}

func TestGPUGuard(t *testing.T) {
	old := mayUseDirectML
	defer func() { mayUseDirectML = old }()
	now := time.Now()
	run := func(p string) crashError {
		return crashError{err: errors.New("x"), provider: p, started: true, ran: time.Hour}
	}

	mayUseDirectML = false
	var g gpuGuard
	if g.crashed(run("cpu"), now) || g.crashed(run("coreml"), now) || g.crashed(crashError{err: errors.New("x")}, now) {
		t.Fatal("blamed DirectML where there is none")
	}
	if g.crashed(run("directml"), now) || g.crashed(run("directml"), now.Add(time.Hour)) {
		t.Fatal("two crashes an hour apart turned it off")
	}
	if !g.crashed(run("directml"), now.Add(61*time.Minute)) || !g.off(now.Add(2*time.Hour)) || g.off(now.Add(26*time.Hour)) {
		t.Fatal("two crashes in a row must turn it off for a day")
	}

	mayUseDirectML = true
	g = gpuGuard{}
	if g.crashed(run("cpu"), now) || !g.crashed(run("cpu"), now.Add(time.Minute)) {
		t.Fatal("crashes after moving to the CPU count too")
	}
	early := run("directml")
	early.ran = 5 * time.Second
	for _, e := range []crashError{early, {err: errors.New("x")}} {
		g = gpuGuard{}
		if !g.crashed(e, now) {
			t.Fatal("one that dies at the start must be tried without the GPU at once")
		}
	}
}
