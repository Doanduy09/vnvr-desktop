package app_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
)

func TestSpeech(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch {
		case q.Header.Get("Ocp-Apim-Subscription-Key") != "secret-azure":
			w.WriteHeader(http.StatusUnauthorized)
		case strings.HasSuffix(q.URL.Path, "/list"):
			io.WriteString(w, `[{"ShortName":"en-US-AvaNeural","LocalName":"Ava","Locale":"en-US","Gender":"Female"}]`)
		default:
			io.WriteString(w, "RIFF....data\x00\x00\x00\x00")
		}
	}))
	defer srv.Close()
	e := newEnv(t)
	c := e.connect()
	d := e.addHik(c)
	ran := ""
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "darwin", Client: speech.Client{Base: map[string]string{speech.Azure: srv.URL}},
		Run: func(_ context.Context, _, name string, _ ...string) (string, error) {
			ran += name + " "
			return "Daniel en_GB # Hello\n", nil
		}})()

	f := flows.Flow{Name: "Say", Nodes: []flows.Node{{ID: "s", Type: flows.Start, Cfg: flows.Cfg{Cams: []flows.Cam{{Device: d.ID, Channel: 1}}}},
		{ID: "b", Type: flows.Behave, Cfg: flows.Cfg{Rule: "left_zone", Zone: "z1"}}, {ID: "k", Type: flows.Speak, Cfg: flows.Cfg{Text: "Hello"}}},
		Edges: []flows.Edge{{ID: "1", From: "s", Port: "out", To: "b"}, {ID: "2", From: "b", Port: "yes", To: "k"}}}
	var st rpc.FlowState
	if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f}, &st); err != nil || len(st.Sends) != 0 {
		t.Fatalf("%+v %v", st.Sends, err)
	}
	var s rpc.SpeechSettings
	if err := call(c, rpc.MethodSpeechGet, nil, &s); err != nil || s.Used != speech.Computer || s.Rate != 100 || s.HasAzure {
		t.Fatalf("%+v %v", s, err)
	}
	key := rpc.SpeechKeySetParams{Service: "azure", Key: "secret-azure", Region: "southeastasia"}
	wantCode(t, call(c, rpc.MethodSpeechKeySet, key, nil), rpc.CodeInvalid) // not accepted
	key.Accept = true
	bad := key
	bad.Key = "wrong"
	wantCode(t, call(c, rpc.MethodSpeechKeySet, bad, nil), rpc.CodeInvalid)
	if err := call(c, rpc.MethodSpeechKeySet, key, &s); err != nil || s.Used != "azure:en-US-AvaNeural" || !s.HasAzure {
		t.Fatalf("%+v %v", s, err)
	}
	var l rpc.SpeechVoicesResult
	if err := call(c, rpc.MethodSpeechVoices, rpc.SpeechVoicesParams{Service: "azure"}, &l); err != nil || len(l.Voices) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	// The words now go to Microsoft, unless the block says otherwise.
	var all rpc.FlowsListResult
	if err := call(c, rpc.MethodFlowsList, nil, &all); err != nil || len(all.Flows[0].Sends) != 1 || all.Flows[0].Sends[0] != flows.Speak {
		t.Fatalf("%+v %v", all, err)
	}
	st.Nodes[2].Cfg.Voice = speech.Computer
	if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: st.Flow}, &st); err != nil || len(st.Sends) != 0 {
		t.Fatalf("%+v %v", st.Sends, err)
	}
	var r rpc.FlowsSpeakResult
	ran = ""
	if err := call(c, rpc.MethodFlowsSpeak, rpc.FlowsSpeakParams{Text: "Hi", Volume: 50}, &r); err != nil || r.Instead != "" || ran != "afplay " {
		t.Fatalf("%+v %v %q", r, err, ran)
	}
	if err := call(c, rpc.MethodFlowsSpeak, rpc.FlowsSpeakParams{Text: "Hi", Volume: 50, Voice: "google:en-US-Chirp3-HD-Aoede"}, &r); err != nil || r.Instead != "nokey" {
		t.Fatalf("%+v %v", r, err)
	}
	if strings.Contains(e.logs.String(), "secret-azure") {
		t.Error("the key is in the log")
	}
	if err := call(c, rpc.MethodSpeechKeySet, rpc.SpeechKeySetParams{Service: "azure"}, &s); err != nil || s.HasAzure || s.Used != speech.Computer {
		t.Fatalf("%+v %v", s, err)
	}
}
