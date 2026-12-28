package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/aitest"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/pipeline"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
)

// A channel that names its models gets those, on a sidecar started without
// the built-in one, and hears about the model that does not load.
func TestChannelModels(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	closed := make(chan string, 4)
	s := &Server{Token: "secret", Engine: &pipeline.Engine{StatsEvery: time.Millisecond}, Source: func(u proto.ModelUse) pipeline.Source {
		return pipeline.Source{ID: u.ID, Zones: u.Zones, Open: func() (*pipeline.Opened, error) {
			if u.ID == "bad" {
				return nil, errors.New("no file")
			}
			return &pipeline.Opened{Det: aitest.Detector{}, Classes: vision.Reported(),
				Current: func() (string, string) { return "cpu", "mine" }, Close: func() { closed <- u.ID }}, nil
		}}
	}}
	done := make(chan struct{})
	go func() { defer close(done); _ = s.Serve(ctx, ln) }()
	t.Cleanup(func() { cancel(); <-done })

	ask := func(models ...proto.ModelUse) (out []proto.Message) {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(20 * time.Second))
		_ = json.NewEncoder(c).Encode(proto.Hello{V: 1, Token: "secret", Channel: "t", FPS: 5, Clock: "media", Start: time.Now(), Format: "ppm", Models: models, Scoped: true})
		go func() {
			w := bufio.NewWriter(c)
			for i := range 15 {
				x := float32(10 + i*15)
				_ = vision.WritePPM(w, aitest.Frame(320, 240, aitest.Object{Box: vision.Box{X1: x, Y1: 100, X2: x + 70, Y2: 140}, Level: 240}))
			}
			_ = w.Flush()
			_ = c.(*net.TCPConn).CloseWrite()
		}()
		sc := bufio.NewScanner(c)
		sc.Buffer(nil, proto.MaxLine)
		for sc.Scan() {
			var m proto.Message
			if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
				t.Fatal(err)
			}
			out = append(out, m)
		}
		return out
	}
	spec := json.RawMessage(`{"type":"pack"}`)
	var car bool
	var last []proto.ModelState
	for _, m := range ask(proto.ModelUse{ID: "mine", Spec: spec}, proto.ModelUse{ID: "bad", Spec: spec}) {
		car = car || m.Type == proto.TypeStart && m.Class == "car"
		if m.Type == proto.TypeStats {
			last = m.Models
			if m.Provider != "" {
				t.Fatalf("a channel without the built-in model names one: %+v", m)
			}
		}
	}
	if !car || len(last) != 2 || last[0].Model != "mine" || last[1].Error != "no file" {
		t.Fatalf("car %v, models %+v", car, last)
	}
	select {
	case id := <-closed:
		if id != "mine" {
			t.Fatal(id)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the model is still held")
	}
	// Without models a sidecar like this cannot serve a channel, and says so.
	if out := ask(); len(out) == 0 || out[len(out)-1].Type != proto.TypeError {
		t.Fatalf("no model: %+v", out)
	}
}
