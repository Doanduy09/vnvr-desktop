package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/detector"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/ort"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/pipeline"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

// keepModel is how long a model no channel uses stays loaded: a channel
// whose settings change closes and opens again.
const keepModel = 30 * time.Second

// modelStore holds the detectors channels ask for (proto.Hello.Models). Each is
// loaded once, by the first channel that uses it, and shared.
type modelStore struct {
	rt      *ort.Runtime // nil: started without ONNX Runtime (-no-models)
	dir     string       // of the built-in models
	accel   bool
	threads int
	builtin *pipeline.Opened // Det unset; nil without the built-in model
	newDet  func() pipeline.Detector

	mu   sync.Mutex
	open map[string]*loaded
}

type loaded struct {
	once  sync.Once
	users int
	timer *time.Timer
	err   error

	o      pipeline.Opened
	newDet func() pipeline.Detector
	close  func()
}

// source implements server.Server.Source.
func (ms *modelStore) source(use proto.ModelUse) pipeline.Source {
	return pipeline.Source{ID: use.ID, Zones: use.Zones, Open: func() (*pipeline.Opened, error) {
		if len(use.Spec) == 0 {
			if ms.builtin == nil {
				return nil, errors.New("the built-in model is not on this computer yet")
			}
			o := *ms.builtin
			o.Det = ms.newDet()
			return &o, nil
		}
		return ms.acquire(use)
	}}
}

func (ms *modelStore) acquire(use proto.ModelUse) (*pipeline.Opened, error) {
	key := string(use.Spec)
	ms.mu.Lock()
	if ms.open == nil {
		ms.open = map[string]*loaded{}
	}
	l := ms.open[key]
	if l == nil {
		l = &loaded{}
		ms.open[key] = l
	}
	l.users++
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	ms.mu.Unlock()
	l.once.Do(func() {
		t0 := time.Now()
		if l.err = ms.load(l, use); l.err != nil {
			slog.Warn("model not loaded", "id", use.ID, "err", l.err)
			return
		}
		slog.Info("model loaded", "id", use.ID, "in", time.Since(t0).Round(time.Millisecond))
	})
	if l.err != nil {
		ms.mu.Lock()
		if ms.open[key] == l {
			delete(ms.open, key) // the next try loads again
		}
		ms.mu.Unlock()
		return nil, l.err
	}
	o := l.o
	o.Det = l.newDet()
	o.Close = sync.OnceFunc(func() { ms.release(key, use.ID, l) })
	return &o, nil
}

func (ms *modelStore) release(key, id string, l *loaded) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if l.users--; l.users > 0 {
		return
	}
	l.timer = time.AfterFunc(keepModel, func() {
		ms.mu.Lock()
		idle := l.users == 0 && ms.open[key] == l
		if idle {
			delete(ms.open, key)
		}
		ms.mu.Unlock()
		if idle {
			l.close()
			slog.Info("model unloaded", "id", id)
		}
	})
}

func (ms *modelStore) load(l *loaded, use proto.ModelUse) error {
	spec, err := detector.ParseSpec(use.Spec)
	if err != nil {
		return err
	}
	switch spec.Type {
	case detector.TypeBuiltin:
		if ms.rt == nil {
			return errors.New("the AI files are not on this computer yet")
		}
		if spec.Model != "yolox_nano" {
			return fmt.Errorf("unknown built-in model %q", spec.Model)
		}
		b, err := os.ReadFile(filepath.Join(ms.dir, modelNano))
		if err != nil {
			return err
		}
		sess, err := ms.rt.Open(b, ort.ModelOptions{Options: ort.Options{Threads: ms.threads, Accelerate: ms.accel && ms.rt.HasAccelerator()},
			Warm: []int64{1, 3, 416, 416}, OnFallback: gpuLost(modelNano)})
		if err != nil {
			return err
		}
		l.o.Classes = vision.Reported()
		l.o.Current = func() (string, string) { return sess.Provider(), spec.Model }
		l.newDet = func() pipeline.Detector { return vision.NewYOLOX(ortModel{sess}, 416) }
		l.close = func() { sess.Close() }
	case detector.TypePack:
		if ms.rt == nil {
			return errors.New("the AI files are not on this computer yet")
		}
		m, sess, err := openPackOn(ms.rt, spec.Dir, ms.accel, ms.threads)
		if err != nil {
			return err
		}
		if l.o.Classes, err = classesOf(m.ClassNames()); err != nil {
			sess.Close()
			return err
		}
		l.o.Current = func() (string, string) { return sess.Provider(), m.Name }
		l.newDet = func() pipeline.Detector { return detector.NewPack(m, ortModel{sess}) }
		l.close = func() { sess.Close() }
	case detector.TypeHTTP:
		cfg := spec.HTTPConfig
		ctx, cancel := context.WithTimeout(context.Background(), validateTimeout)
		defer cancel()
		if err := cfg.Validate(ctx); err != nil {
			return err
		}
		if l.o.Classes, err = classesOf(cfg.ClassNames()); err != nil {
			return err
		}
		pl := detector.NewPlugin(&cfg)
		l.o.Slow = true
		l.o.Current = func() (string, string) { return "http", cfg.Name }
		l.newDet = func() pipeline.Detector { return pl.NewDetector() }
		l.close = pl.Close
	default:
		return fmt.Errorf("model %s: type is required", use.ID)
	}
	return nil
}

// closeAll unloads every model (the program ends).
func (ms *modelStore) closeAll() {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	for k, l := range ms.open {
		if l.timer != nil {
			l.timer.Stop()
		}
		if l.users == 0 && l.close != nil {
			l.close()
		}
		delete(ms.open, k)
	}
}

func classesOf(names []string) ([]vision.Class, error) {
	var out []vision.Class
	for _, n := range names {
		c, err := vision.ClassNamed(n)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}
