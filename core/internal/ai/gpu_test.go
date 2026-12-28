package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

type detectFunc func(*vision.RGB) ([]vision.Detection, error)

func (f detectFunc) Detect(img *vision.RGB) ([]vision.Detection, error) { return f(img) }

// fakeGPU makes the fake sidecar one with DirectML, as VNVR_AI_FAKE_GPU says:
// "crash" ends the process on the third frame, "fallback" goes on on the CPU.
func fakeGPU(eng *pipeline.Engine, srv *server.Server) {
	mode := os.Getenv("VNVR_AI_FAKE_GPU")
	if mode == "" || slices.Contains(os.Args, "-accel=false") {
		return
	}
	var frames atomic.Int32
	eng.StatsEvery = time.Millisecond
	eng.NewDetector = func() pipeline.Detector {
		return detectFunc(func(img *vision.RGB) ([]vision.Detection, error) {
			if frames.Add(1) >= 3 && mode == "crash" {
				time.Sleep(200 * time.Millisecond) // the core has read "ready" by now
				os.Exit(3)
			}
			return aitest.Detector{}.Detect(img)
		})
	}
	srv.Current = func() (string, string) {
		if mode == "fallback" && frames.Load() >= 3 {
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
	old := unproven
	defer func() { unproven = old }()
	now := time.Now()
	run := func(p string) crashError { return crashError{err: errors.New("x"), provider: p, started: true} }

	var g gpuGuard
	if g.crashed(run("cpu"), now) || g.crashed(run("coreml"), now) || g.crashed(run("cpu"), now) {
		t.Fatal("blamed the GPU for others' crashes")
	}
	if g.crashed(run("directml"), now) || g.crashed(run("directml"), now.Add(time.Hour)) {
		t.Fatal("two crashes an hour apart turned it off")
	}
	if !g.crashed(run("directml"), now.Add(61*time.Minute)) || !g.off(now.Add(2*time.Hour)) || g.off(now.Add(26*time.Hour)) {
		t.Fatal("two crashes in a row must turn it off for a day")
	}

	unproven = false
	g = gpuGuard{}
	if g.crashed(crashError{err: errors.New("x")}, now) {
		t.Fatal("no DirectML on this system")
	}
	unproven = true
	if !g.crashed(crashError{err: errors.New("x")}, now) {
		t.Fatal("a sidecar that cannot start must be tried without the GPU at once")
	}
}
