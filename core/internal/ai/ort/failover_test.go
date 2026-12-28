package ort

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeRunner struct {
	run     func(n int32) ([]Tensor, error)
	runs    atomic.Int32
	inside  atomic.Int32
	overlap atomic.Bool
	closed  atomic.Bool
}

func (f *fakeRunner) Run(in ...Tensor) ([]Tensor, error) {
	if f.inside.Add(1) > 1 {
		f.overlap.Store(true)
	}
	defer f.inside.Add(-1)
	return f.run(f.runs.Add(1))
}
func (f *fakeRunner) Close() { f.closed.Store(true) }

func answer(v float32) func(int32) ([]Tensor, error) {
	return func(int32) ([]Tensor, error) { return []Tensor{{Shape: []int64{1}, Data: []float32{v}}}, nil }
}

// open starts a Model on fakes; the CPU answers 1.
func open(t *testing.T, gpu func() (runner, error), warm []int64) (m *Model, cpu *fakeRunner, falls *atomic.Int32) {
	t.Helper()
	cpu, falls = &fakeRunner{run: answer(1)}, &atomic.Int32{}
	m = &Model{openCPU: func() (runner, error) { return cpu, nil }, onFallback: func(error) { falls.Add(1) },
		startLimit: 100 * time.Millisecond, runLimit: 100 * time.Millisecond}
	if err := m.start(gpu, warm); err != nil {
		t.Fatal(err)
	}
	return m, cpu, falls
}

func use(f *fakeRunner) func() (runner, error) { return func() (runner, error) { return f, nil } }

func wantRun(t *testing.T, m *Model, want float32, provider string) {
	t.Helper()
	out, err := m.Run(Tensor{})
	if err != nil || len(out) != 1 || out[0].Data[0] != want || m.Provider() != provider {
		t.Fatalf("got %v %v on %s, want %v on %s", out, err, m.Provider(), want, provider)
	}
}

func TestGPUCannotStart(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	bad := func(run func(int32) ([]Tensor, error)) func() (runner, error) { return use(&fakeRunner{run: run}) }
	for name, gpu := range map[string]func() (runner, error){
		"no device":   func() (runner, error) { return nil, errors.New("no adapter") },
		"open hangs":  func() (runner, error) { <-hang; return nil, errors.New("late") },
		"trial fails": bad(func(int32) ([]Tensor, error) { return nil, errors.New("device removed") }),
		"trial hangs": bad(func(int32) ([]Tensor, error) { <-hang; return nil, nil }),
		"trial NaN":   bad(answer(float32(math.NaN()))),
	} {
		t.Run(name, func(t *testing.T) {
			m, _, falls := open(t, gpu, []int64{1, 3})
			wantRun(t, m, 1, "cpu")
			if falls.Load() != 1 {
				t.Fatalf("%d fallbacks reported", falls.Load())
			}
		})
	}
}

// The GPU works, then stops: the failing input itself is answered by the
// CPU, for every camera, and the GPU is not asked again.
func TestGPULostWhileRunning(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	for name, fail := range map[string]func() ([]Tensor, error){
		"error": func() ([]Tensor, error) { return nil, errors.New("device removed") },
		"hang":  func() ([]Tensor, error) { <-hang; return nil, nil },
		"inf":   func() ([]Tensor, error) { return answer(float32(math.Inf(1)))(0) },
	} {
		t.Run(name, func(t *testing.T) {
			gpu := &fakeRunner{run: func(n int32) ([]Tensor, error) {
				if n <= 3 {
					return answer(2)(n)
				}
				return fail()
			}}
			m, _, falls := open(t, use(gpu), []int64{1})
			wantRun(t, m, 2, "directml")
			wantRun(t, m, 2, "directml")
			var wg sync.WaitGroup
			for range 8 { // cameras
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range 5 {
						if out, err := m.Run(Tensor{}); err != nil || out[0].Data[0] != 1 {
							t.Errorf("a frame was lost: %v %v", out, err)
						}
					}
				}()
			}
			wg.Wait()
			if gpu.runs.Load() != 4 || falls.Load() != 1 || m.Provider() != "cpu" {
				t.Fatalf("gpu runs %d, fallbacks %d, provider %s", gpu.runs.Load(), falls.Load(), m.Provider())
			}
		})
	}
}

// DirectML forbids concurrent runs of one session.
func TestGPURunsOneAtATime(t *testing.T) {
	gpu := &fakeRunner{run: func(n int32) ([]Tensor, error) { time.Sleep(time.Millisecond); return answer(2)(n) }}
	m, _, _ := open(t, use(gpu), nil)
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 3 {
				if _, err := m.Run(Tensor{}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	if gpu.overlap.Load() || gpu.runs.Load() != 48 || m.Provider() != "directml" {
		t.Fatalf("overlap %v, runs %d, provider %s", gpu.overlap.Load(), gpu.runs.Load(), m.Provider())
	}
}

// An input both reject says nothing about the GPU.
func TestBadInputKeepsGPU(t *testing.T) {
	gpu := &fakeRunner{run: func(n int32) ([]Tensor, error) {
		if n == 1 {
			return nil, errors.New("bad shape")
		}
		return answer(2)(n)
	}}
	m, cpu, falls := open(t, use(gpu), nil)
	cpu.run = func(int32) ([]Tensor, error) { return nil, errors.New("bad shape") }
	if _, err := m.Run(Tensor{}); err == nil {
		t.Fatal("want the error")
	}
	wantRun(t, m, 2, "directml")
	if falls.Load() != 0 {
		t.Fatal("fell back on a bad input")
	}
}

// With the real library (VNVR_ORT_LIB). On Windows with a GPU this runs
// DirectML; elsewhere it checks that Open is a plain session.
func TestOpenRealModel(t *testing.T) {
	r := testRuntime(t)
	model, err := os.ReadFile(filepath.Join(os.Getenv("VNVR_AI_MODELS"), "yolox_nano.onnx"))
	if err != nil {
		t.Skip("model not fetched:", err)
	}
	shape := []int64{1, 3, 416, 416}
	in := Tensor{Shape: shape, Data: make([]float32, 3*416*416)}
	for i := range in.Data {
		in.Data[i] = float32(i % 255)
	}
	t.Logf("DirectML %v (%v), CoreML %v", r.HasDirectML(), r.DirectMLError(), r.HasCoreML())
	run := func(accel bool) []float32 {
		m, err := r.Open(model, ModelOptions{Options: Options{Threads: 1, Accelerate: accel}, Warm: shape,
			OnFallback: func(err error) { t.Log("fallback:", err) }})
		if err != nil {
			t.Fatal(err)
		}
		defer m.Close()
		out, err := m.Run(in)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("accelerate %v: provider %s", accel, m.Provider())
		return out[0].Data
	}
	cpu, acc := run(false), run(true)
	var worst float64
	for i := range cpu {
		worst = max(worst, math.Abs(float64(cpu[i]-acc[i])))
	}
	t.Logf("largest difference from the CPU: %g", worst)
	if len(cpu) != len(acc) || worst > 0.5 { // boxes are in grid cells, scores 0..1
		t.Fatalf("the accelerator disagrees with the CPU by %g", worst)
	}
}
