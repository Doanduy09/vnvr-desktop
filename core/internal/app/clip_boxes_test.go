package app_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/pipeline"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// boxesEnd waits for the last clip.boxes notice.
func boxesEnd(t *testing.T, c *rpc.Client) rpc.ClipBoxesState {
	t.Helper()
	late := time.After(30 * time.Second)
	for {
		select {
		case n := <-c.Notifications:
			if n.Method != rpc.NotifyClipBoxes {
				continue
			}
			st := boxesState(t, n)
			if st.State != rpc.ClipBoxesRunning {
				return st
			}
		case <-late:
			t.Fatal("no end of the copy")
		}
	}
}

func TestClipWithBoxes(t *testing.T) {
	ffmpeg := testFFmpeg(t)
	e := newEnv(t, func(d *app.Deps) { d.Streams = clipStreams{d.Streams.(*fakes.Manager)} })
	e.app.SetFFmpeg(ffmpeg)
	if !e.app.CanDrawBoxes() {
		t.Skip("no encoder on this system")
	}
	c := e.connect()
	d := e.addHik(c)
	var lo rpc.LiveOpenResult
	if err := call(c, rpc.MethodLiveOpen, rpc.LiveOpenParams{DeviceID: d.ID, Channel: 1, Stream: model.StreamMain}, &lo); err != nil {
		t.Fatal(err)
	}
	var word bytes.Buffer
	if err := png.Encode(&word, image.NewNRGBA(image.Rect(0, 0, 60, 48))); err != nil {
		t.Fatal(err)
	}
	ask := &rpc.ClipBoxes{Vehicles: true, Labels: map[string][]byte{"car": word.Bytes()}}
	record := func(during func(id string)) rpc.ClipStopResult {
		var cs rpc.ClipStartResult
		if err := call(c, rpc.MethodClipStart, rpc.ClipStartParams{TrackID: lo.TrackID, Boxes: ask}, &cs); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
		during(cs.ClipID)
		var st rpc.ClipStopResult
		if err := call(c, rpc.MethodClipStop, rpc.ClipStopParams{ClipID: cs.ClipID}, &st); err != nil {
			t.Fatal(err)
		}
		if !st.Boxes {
			t.Fatal("no copy announced")
		}
		return st
	}
	see := func(class string, channel int) {
		e.app.LiveTracks(d.ID, channel, proto.Message{At: time.Now(), Boxes: []proto.TrackBox{{ID: 1, Class: class, Box: [4]float32{.2, .2, .6, .6}}}})
	}

	st := record(func(string) { see("car", 1) })
	end := boxesEnd(t, c)
	if end.State != rpc.ClipBoxesDone || end.Path != strings.TrimSuffix(st.Path, ".mp4")+"-AI.mp4" {
		t.Fatalf("%+v\n%s", end, e.logs.String())
	}
	if fi, err := os.Stat(end.Path); err != nil || fi.Size() != end.Bytes || end.Bytes == 0 {
		t.Fatalf("copy: %v", err)
	}
	if fi, err := os.Stat(st.Path); err != nil || fi.Size() != st.Bytes {
		t.Fatalf("the clip itself changed: %v", err)
	}

	// Another camera, and a kind not shown, draw nothing.
	record(func(string) { see("car", 2); see("person", 1) })
	if end := boxesEnd(t, c); end.State != rpc.ClipBoxesEmpty {
		t.Fatalf("%+v", end)
	}

	st = record(func(string) { see("car", 1) })
	var id string
	for id == "" {
		n := <-c.Notifications
		if n.Method == rpc.NotifyClipBoxes {
			id = boxesState(t, n).ClipID
		}
	}
	wantCode(t, call(e.connect(), rpc.MethodClipBoxesCancel, rpc.ClipStopParams{ClipID: id}, nil), rpc.CodeNotFound)
	if err := call(c, rpc.MethodClipBoxesCancel, rpc.ClipStopParams{ClipID: id}, nil); err != nil {
		t.Fatal(err)
	}
	if end := boxesEnd(t, c); end.State != rpc.ClipBoxesCancelled {
		t.Fatalf("%+v", end)
	}
	if _, err := os.Stat(strings.TrimSuffix(st.Path, ".mp4") + "-AI.mp4"); err == nil {
		t.Fatal("a stopped copy left a file")
	}

	ask.Labels["car"] = []byte("no picture")
	wantCode(t, call(c, rpc.MethodClipStart, rpc.ClipStartParams{TrackID: lo.TrackID, Boxes: ask}, nil), rpc.CodeInvalid)
}

func testFFmpeg(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("VNVR_TEST_FFMPEG"); p != "" {
		return p
	}
	return findFFmpeg(t)
}

func findFFmpeg(t *testing.T) string {
	t.Helper()
	p, err := pipeline.FindFFmpeg()
	if err != nil {
		t.Skip("no ffmpeg")
	}
	return p
}

func boxesState(t *testing.T, n rpc.Notification) (st rpc.ClipBoxesState) {
	t.Helper()
	b, err := json.Marshal(n.Params)
	if err == nil {
		err = json.Unmarshal(b, &st)
	}
	if err != nil {
		t.Fatal(err)
	}
	return st
}
