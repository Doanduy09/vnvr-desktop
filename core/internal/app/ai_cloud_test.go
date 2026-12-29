package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/ask"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/registry"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

func TestCloudAI(t *testing.T) {
	e := newEnv(t)
	c := e.connect()
	d := e.addHik(c)
	var pic bytes.Buffer
	jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 640, 360)), nil)
	e.hik.Picture = pic.Bytes()

	const key = "sk-cloud-secret-1"
	var answer atomic.Value
	answer.Store("yes")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":{"message":"bad key"}}`)
			return
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": `{"answer":"` + answer.Load().(string) + `","reason":"seen"}`}}}})
		w.Write(b)
	}))
	defer srv.Close()
	stop := e.app.StartCloudAI(context.Background(), &ask.Client{Base: map[string]string{ask.KindOpenAI: srv.URL}}, 20*time.Millisecond)
	defer stop()

	set := rpc.AICloudServiceSetParams{Kind: "openai", Name: "My AI", Model: "m", DailyMax: 100, Key: key}
	wantCode(t, call(c, rpc.MethodAICloudServiceSet, set, nil), rpc.CodeInvalid) // not accepted
	set.Accept, set.Key = true, "wrong"
	wantCode(t, call(c, rpc.MethodAICloudServiceSet, set, nil), rpc.CodeInvalid)
	set.Key = key
	var got rpc.AICloud
	if err := call(c, rpc.MethodAICloudServiceSet, set, &got); err != nil || len(got.Services) != 1 || !got.Services[0].HasKey {
		t.Fatalf("%+v %v", got, err)
	}
	check := rpc.AICloudCheck{ID: "c1", Service: got.Services[0].ID, Name: "Phone at work", Question: "Is someone on the phone?", Every: 10, Enabled: true}
	p := rpc.AICloudChecksSetParams{DeviceID: d.ID, Channel: 1, Checks: []rpc.AICloudCheck{check}}
	wantCode(t, call(c, rpc.MethodAICloudChecksSet, p, nil), rpc.CodeInvalid) // not accepted
	var ans rpc.AICloudAnswer
	if err := call(c, rpc.MethodAICloudChecksTest, rpc.AICloudChecksTestParams{DeviceID: d.ID, Channel: 1, Check: check, Accept: true}, &ans); err != nil || ans.Answer != "yes" {
		t.Fatalf("%+v %v", ans, err)
	}
	p.Accept, p.Channel = true, 99
	if err := call(c, rpc.MethodAICloudChecksSet, p, nil); err == nil {
		t.Fatal("accepted for a camera that does not exist")
	}
	p.Channel = 1
	if err := call(c, rpc.MethodAICloudChecksSet, p, &got); err != nil || len(got.Checks) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	// Not before AI is on for the camera.
	time.Sleep(200 * time.Millisecond)
	var early rpc.EventsListResult
	if err := call(c, rpc.MethodEventsList, rpc.EventsListParams{Source: "ai", From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Hour)}, &early); err != nil || len(early.Events) != 0 {
		t.Fatalf("asked with AI off: %+v %v", early, err)
	}
	if err := call(c, rpc.MethodAISettingsSet, map[string]any{"deviceId": d.ID, "channel": 1, "enabled": true}, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	var list rpc.EventsListResult
	// The event is stored first, then its picture.
	for i := 0; (len(list.Events) == 0 || !list.Events[0].Snapshot) && i < 200; i++ {
		time.Sleep(20 * time.Millisecond)
		if err := call(c, rpc.MethodEventsList, rpc.EventsListParams{Source: "ai", From: now.Add(-time.Hour), To: now.Add(time.Hour)}, &list); err != nil {
			t.Fatal(err)
		}
	}
	if len(list.Events) != 1 || list.Events[0].Raw != "Phone at work" || !list.Events[0].Snapshot {
		t.Fatalf("event: %+v", list)
	}
	wantCode(t, call(c, rpc.MethodAICloudServiceRemove, rpc.AICloudServiceID{ID: got.Services[0].ID}, nil), rpc.CodeInvalid)
	p.Checks = nil
	if err := call(c, rpc.MethodAICloudChecksSet, p, nil); err != nil {
		t.Fatal(err)
	}
	if err := call(c, rpc.MethodAICloudServiceRemove, rpc.AICloudServiceID{ID: got.Services[0].ID}, &got); err != nil || len(got.Services) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if strings.Contains(e.logs.String(), key) {
		t.Fatal("the key is in the log")
	}
}

func TestStopAddingModel(t *testing.T) {
	e := newEnv(t)
	c, c2 := e.connect(), e.connect()
	started := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(started)
		<-q.Context().Done()
	}))
	defer srv.Close()
	e.app.SetAIRegistry(&registry.Registry{Dir: filepath.Join(t.TempDir(), "ai"), Store: e.store, HTTP: srv.Client()})
	p := rpc.AIAddPackParams{URL: srv.URL + "/a.zip", Accept: true}
	done := make(chan error, 1)
	go func() { done <- call(c, rpc.MethodAIDetectorsAddPack, p, nil) }()
	<-started
	if err := call(c2, rpc.MethodAIDetectorsAddPack, p, nil); err == nil || !strings.Contains(err.Error(), "Another model is being added") {
		t.Fatal(err)
	}
	if err := call(c, rpc.MethodAIAddCancel, struct{}{}, nil); err != nil { // the same connection
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "Stopped. Nothing was added.") {
		t.Fatal(err)
	}
}
