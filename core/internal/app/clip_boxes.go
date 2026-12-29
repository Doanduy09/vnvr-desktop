package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/clipboxes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// boxCopies are the copies of clips with the AI's boxes drawn on them. While
// a clip is recorded its copy collects what the AI sees; once the clip is
// stopped the copy is made, one at a time.
type boxCopies struct {
	render *clipboxes.Renderer

	mu     sync.Mutex
	all    map[string]*boxCopy // by clip
	turn   chan struct{}       // held by the copy being made
	wg     sync.WaitGroup
	closed bool
}

type boxCopy struct {
	clip    string
	session uint64
	device  string
	channel int
	look    clipboxes.Look
	line    *clipboxes.Timeline
	began   time.Time
	ctx     context.Context
	cancel  context.CancelFunc
	ended   chan struct{} // closed once nothing more is collected
	tell    func(rpc.ClipBoxesState)
}

// boxesLate is how long after the clip the AI's last finds still come in.
const boxesLate = 1500 * time.Millisecond

// CanDrawBoxes says whether copies can be made on this computer.
func (a *App) CanDrawBoxes() bool { return a.boxes.render.Available() }

func (a *App) boxLook(p *rpc.ClipBoxes) (*clipboxes.Look, error) {
	if p == nil {
		return nil, nil
	}
	if !a.CanDrawBoxes() {
		return nil, errUnsupported
	}
	l := clipboxes.Look{People: p.People, Vehicles: p.Vehicles, Others: p.Others,
		Trim: time.Duration(p.TrimMs) * time.Millisecond, Labels: p.Labels, Glyphs: p.Glyphs,
		Plates: p.Plates, Icons: p.Icons, Badge: p.Badge, Brand: p.Brand}
	for _, z := range p.Zones {
		l.Zones = append(l.Zones, clipboxes.Zone{Line: z.Line, Points: z.Points})
	}
	if err := l.Check(); err != nil {
		return nil, invalid("Invalid parameters")
	}
	return &l, nil
}

// watchAI asks the AI for what is in view, as a viewer does.
func (a *App) watchAI(device string, channel int) {
	if w, ok := a.ai.(interface{ Watch(string, int, bool) }); ok {
		w.Watch(device, channel, true)
	}
}

func (b *boxCopies) start(c *boxCopy, watch func(string, int)) {
	c.line, c.began, c.ended = &clipboxes.Timeline{}, time.Now(), make(chan struct{})
	c.ctx, c.cancel = context.WithCancel(context.Background())
	b.mu.Lock()
	if b.all == nil {
		b.all, b.turn = map[string]*boxCopy{}, make(chan struct{}, 1)
	}
	b.all[c.clip] = c
	b.mu.Unlock()
	// A viewer that stops looking turns the finds off for everyone: ask often.
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			watch(c.device, c.channel)
			select {
			case <-c.ended:
				return
			case <-c.ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// see hands what is in view on a camera to its clips.
func (b *boxCopies) see(device string, channel int, msg proto.Message) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var boxes []clipboxes.Box
	for _, c := range b.all {
		if c.device != device || c.channel != channel {
			continue
		}
		if boxes == nil {
			boxes = make([]clipboxes.Box, 0, len(msg.Boxes))
			for _, x := range msg.Boxes {
				boxes = append(boxes, clipboxes.Box{ID: x.ID, Class: x.Class, Rect: x.Box, Plate: x.Plate})
			}
		}
		at := msg.At
		if at.IsZero() {
			at = time.Now()
		}
		c.line.Add(at, boxes)
	}
}

// finish makes the copy of the clip at path, in the background.
func (b *boxCopies) finish(c *boxCopy, path string, saved bool, log *slog.Logger) {
	length := time.Since(c.began)
	b.mu.Lock()
	if b.closed || !saved {
		delete(b.all, c.clip)
		b.mu.Unlock()
		c.cancel()
		return
	}
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		st := rpc.ClipBoxesState{ClipID: c.clip, State: rpc.ClipBoxesRunning}
		c.tell(st)
		select {
		case <-time.After(boxesLate):
		case <-c.ctx.Done():
		}
		close(c.ended)
		select {
		case b.turn <- struct{}{}:
			st = b.make(c, st, path, length, log)
			<-b.turn
		case <-c.ctx.Done():
			st.State = rpc.ClipBoxesCancelled
		}
		b.mu.Lock()
		delete(b.all, c.clip)
		b.mu.Unlock()
		c.cancel()
		c.tell(st)
	}()
}

func (b *boxCopies) make(c *boxCopy, st rpc.ClipBoxesState, path string, length time.Duration, log *slog.Logger) rpc.ClipBoxesState {
	if c.ctx.Err() != nil {
		st.State = rpc.ClipBoxesCancelled
		return st
	}
	samples := c.line.Samples()
	if !clipboxes.Anything(c.look, samples) {
		st.State = rpc.ClipBoxesEmpty
		return st
	}
	out := uniquePath(filepath.Dir(path), strings.TrimSuffix(filepath.Base(path), ".mp4")+"-AI", ".mp4")
	var told time.Time
	err := b.render.Render(c.ctx, clipboxes.Job{In: path, Out: out, Length: length, Look: c.look, Samples: samples,
		Progress: func(f float64) {
			if time.Since(told) > 500*time.Millisecond {
				told = time.Now()
				c.tell(rpc.ClipBoxesState{ClipID: c.clip, State: rpc.ClipBoxesRunning, Progress: f})
			}
		}})
	switch {
	case err == nil:
		st.State, st.Progress, st.Path = rpc.ClipBoxesDone, 1, out
		if fi, err := os.Stat(out); err == nil {
			st.Bytes = fi.Size()
		}
		log.Info("clip copy with boxes saved", "clip", c.clip, "bytes", st.Bytes)
	case c.ctx.Err() != nil:
		st.State = rpc.ClipBoxesCancelled
	default:
		st.State = rpc.ClipBoxesFailed
		log.Warn("clip copy with boxes failed", "clip", c.clip, "err", rpc.Redact(err.Error()))
	}
	return st
}

// close stops every copy and waits for the unfinished files to be removed.
func (b *boxCopies) close() {
	b.mu.Lock()
	b.closed = true
	for _, c := range b.all {
		c.cancel()
	}
	b.mu.Unlock()
	b.wg.Wait()
}

func (a *App) clipBoxesCancel(_ context.Context, s *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.ClipStopParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	a.boxes.mu.Lock()
	defer a.boxes.mu.Unlock()
	c := a.boxes.all[p.ClipID]
	if c == nil || c.session != s.ID {
		return nil, rpc.NewError(rpc.CodeNotFound, "Not found")
	}
	c.cancel()
	return struct{}{}, nil
}
