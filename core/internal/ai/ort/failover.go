package ort

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

// Limits on the GPU: past them it counts as stuck and the CPU takes over.
// Windows itself resets a GPU that hangs for about 2 s. The start includes
// compiling the model's shaders; vnvr-core waits 30 s for the sidecar, which
// opens two models on the GPU.
const (
	gpuStartLimit = 10 * time.Second
	gpuRunLimit   = 5 * time.Second
)

// errStuck marks a GPU call that did not return in time.
var errStuck = errors.New("the GPU did not answer in time")

type runner interface {
	Run(in ...Tensor) ([]Tensor, error)
	Close()
}

// ModelOptions configure Open.
type ModelOptions struct {
	Options
	// CPUModel is what runs when DirectML cannot (nil: the same model). It
	// must take the same input and give the same outputs.
	CPUModel []byte
	// Warm is the input's shape: the GPU must run it once before it is
	// trusted. Nil: the first Run is the trial.
	Warm []int64
	// OnFallback is told why the CPU took over.
	OnFallback func(error)
}

// Model is a session that keeps answering when the GPU does not. With
// DirectML, which allows one Run at a time per session, callers take turns;
// when the GPU cannot start, fails, gets stuck or returns garbage, the CPU
// takes over for good, starting with the very input that failed. Everywhere
// else it is a plain Session. Run may be called from several goroutines.
type Model struct {
	openCPU    func() (runner, error)
	onFallback func(error)
	startLimit time.Duration
	runLimit   time.Duration

	turn sync.Mutex // held during a GPU run

	mu       sync.Mutex // guards the fields below, never held during a run
	gpu      runner     // nil: the CPU (or CoreML) session answers
	cpu      runner
	provider string
	warmed   bool // only used under turn
}

// Open loads a model on the accelerator o asks for, or on the CPU.
func (r *Runtime) Open(model []byte, o ModelOptions) (*Model, error) {
	if !o.Accelerate || !r.HasDirectML() {
		s, err := r.NewSession(model, o.Options)
		if err != nil {
			return nil, err
		}
		return &Model{cpu: s, provider: s.Provider}, nil
	}
	cpuModel := o.CPUModel
	if cpuModel == nil {
		cpuModel = model
	}
	open := func(b []byte, so Options) func() (runner, error) {
		return func() (runner, error) {
			s, err := r.NewSession(b, so)
			if err != nil {
				return nil, err // not s: a nil *Session is not a nil runner
			}
			return s, nil
		}
	}
	m := &Model{
		openCPU:    open(cpuModel, Options{Threads: o.Threads}),
		onFallback: o.OnFallback,
		startLimit: gpuStartLimit,
		runLimit:   gpuRunLimit,
	}
	return m, m.start(open(model, o.Options), o.Warm)
}

// start tries the GPU and falls back to the CPU.
func (m *Model) start(openGPU func() (runner, error), warm []int64) error {
	gpu, err := limited(m.startLimit, openGPU, func(late runner) { late.Close() })
	if err == nil && warm != nil {
		n := int64(1)
		for _, d := range warm {
			n *= d
		}
		if _, err = m.runGPU(gpu, m.startLimit, []Tensor{{Shape: warm, Data: make([]float32, n)}}); err != nil && !errors.Is(err, errStuck) {
			gpu.Close()
		}
		m.warmed = err == nil
	}
	if err == nil {
		m.gpu, m.provider = gpu, "directml"
		return nil
	}
	cpu, cerr := m.openCPU()
	if cerr != nil {
		return cerr
	}
	m.cpu, m.provider = cpu, "cpu"
	m.report(err)
	return nil
}

// Provider is what runs the model now: "directml", "coreml" or "cpu".
func (m *Model) Provider() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.provider
}

func (m *Model) current() (gpu, cpu runner) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gpu, m.cpu
}

// Run is Session.Run.
func (m *Model) Run(in ...Tensor) ([]Tensor, error) {
	if gpu, cpu := m.current(); gpu == nil {
		return cpu.Run(in...)
	}
	m.turn.Lock()
	gpu, cpu := m.current()
	if gpu == nil { // it failed while we waited
		m.turn.Unlock()
		return cpu.Run(in...)
	}
	defer m.turn.Unlock()
	limit := m.runLimit
	if !m.warmed {
		limit = max(limit, m.startLimit)
	}
	out, err := m.runGPU(gpu, limit, in)
	if err == nil {
		m.warmed = true
		return out, nil
	}
	// The same input on the CPU: if that fails too, the input is at fault,
	// not the GPU (unless it is stuck, then it is out either way).
	stuck := errors.Is(err, errStuck)
	cpu, cerr := m.openCPU()
	if cerr != nil {
		return nil, errors.Join(err, cerr)
	}
	out, cerr = cpu.Run(in...)
	if cerr != nil && !stuck {
		cpu.Close()
		return nil, cerr
	}
	m.mu.Lock()
	m.gpu, m.cpu, m.provider = nil, cpu, "cpu"
	m.mu.Unlock()
	if !stuck {
		go gpu.Close() // a lost device may take its time; a stuck session is left alone
	}
	m.report(err)
	return out, cerr
}

func (m *Model) runGPU(gpu runner, limit time.Duration, in []Tensor) ([]Tensor, error) {
	out, err := limited(limit, func() ([]Tensor, error) { return gpu.Run(in...) }, nil)
	if err != nil {
		return nil, err
	}
	for _, t := range out {
		for _, v := range t.Data {
			if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, errors.New("the GPU returned values that are not numbers")
			}
		}
	}
	return out, nil
}

func (m *Model) report(err error) {
	if m.onFallback != nil {
		m.onFallback(fmt.Errorf("directml: %w", err))
	}
}

// Close releases the sessions; no Run may be in progress.
func (m *Model) Close() {
	gpu, cpu := m.current()
	if gpu != nil {
		gpu.Close()
	}
	if cpu != nil {
		cpu.Close()
	}
}

// limited runs f for at most d. A call into a driver cannot be cancelled: a
// late one is left behind, and its result goes to late.
func limited[T any](d time.Duration, f func() (T, error), late func(T)) (T, error) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		ch <- result{v, err}
	}()
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-t.C:
		if late != nil {
			go func() {
				if r := <-ch; r.err == nil {
					late(r.v)
				}
			}()
		}
		var zero T
		return zero, errStuck
	}
}
