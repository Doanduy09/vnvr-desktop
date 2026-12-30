package app_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai"
	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
)

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestFlowCalls(t *testing.T) {
	e := newEnv(t)
	c := e.connect()
	d := e.addHik(c)
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "none"})()
	const key = "abcdefghijklmnopqrstuvwxyz012345"
	f := flows.Flow{Name: "door", On: true, Nodes: []flows.Node{{ID: "s", Type: flows.Start, Cfg: flows.Cfg{Cams: []flows.Cam{{Device: d.ID, Channel: 1}}, Busy: flows.BusyBoth}},
		{ID: "e", Type: flows.Call, Cfg: flows.Cfg{Key: key, Pick: "door.name"}}, {ID: "m", Type: flows.Mark, Cfg: flows.Cfg{Label: "door"}}},
		Edges: []flows.Edge{{ID: "1", From: "s", Port: "out", To: "e"}, {ID: "2", From: "e", Port: "yes", To: "m"}}}
	port := freePort(t)
	var st rpc.FlowsCallsResult
	if err := call(c, rpc.MethodFlowsCallsSet, rpc.FlowsCallsParams{Port: port}, &st); err != nil || st.Open || st.Wanted {
		t.Fatal(st, err)
	}
	wantCode(t, call(c, rpc.MethodFlowsCallsSet, rpc.FlowsCallsParams{Port: 80}, nil), rpc.CodeInvalid)
	wantCode(t, call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f}, nil), rpc.CodeInvalid) // the user has to agree
	var saved rpc.FlowState
	if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f, Accept: true}, &saved); err != nil {
		t.Fatal(err)
	}
	cl := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	host := "127.0.0.1:" + strconv.Itoa(port)
	do := func(method, url, typ, body string) (int, int) {
		t.Helper()
		q, _ := http.NewRequest(method, url, strings.NewReader(body))
		q.Header.Set("Content-Type", typ)
		r, err := cl.Do(q)
		if err != nil {
			t.Fatal(method, url, err)
		}
		defer r.Body.Close()
		var a struct{ Started int }
		_ = json.NewDecoder(r.Body).Decode(&a)
		return r.StatusCode, a.Started
	}
	const js, form = "application/json", "application/x-www-form-urlencoded"
	for i, x := range []struct{ method, url, typ, body, data string }{
		{"POST", "http://" + host + "/hook/" + key, js, `{"door":{"name":"back"}}`, "back"},
		{"POST", "https://" + host + "/hook/" + key, js, `{"door":{"name":"front"}}`, "front"},
		{"POST", "https://" + host + "/hook/" + key, form, `{"door":{"name":"curl"}}`, "curl"},
		{"GET", "http://" + host + "/hook/" + key + "?a=1", "", "", ""},
	} {
		if code, n := do(x.method, x.url, x.typ, x.body); code != 202 || n != 1 {
			t.Fatalf("%d: %d, started %d", i, code, n)
		}
		var runs rpc.FlowsRunsResult
		eventually(t, "a run", func() bool {
			runs = rpc.FlowsRunsResult{} // decoding adds to a map
			return call(c, rpc.MethodFlowsRuns, rpc.FlowID{ID: saved.ID}, &runs) == nil && len(runs.Runs) == i+1
		})
		if got := runs.Runs[0].Steps[1].Data["data"]; got != x.data {
			t.Errorf("%d: data %q, want %q", i, got, x.data)
		}
	}
	var got rpc.FlowsCallsResult
	if err := call(c, rpc.MethodFlowsCalls, rpc.FlowsCallsGet{Key: key}, &got); err != nil || got.Last == nil || got.Last.Body != `{"a":"1"}` {
		t.Error(got.Last, err)
	}
	for _, x := range []struct {
		method, path, body string
		code               int
	}{{"POST", "/hook/" + strings.ToUpper(key), "", 404}, {"POST", "/hook/", "", 404}, {"GET", "/", "", 404}, {"DELETE", "/hook/" + key, "", 405}, {"POST", "/hook/" + key, strings.Repeat("x", 300<<10), 413}} {
		if code, _ := do(x.method, "http://"+host+x.path, js, x.body); code != x.code {
			t.Errorf("%s %s: %d, want %d", x.method, x.path, code, x.code)
		}
	}
	if err := e.store.SetSetting(context.Background(), ai.PausedKey, "1"); err != nil {
		t.Fatal(err)
	}
	if code, _ := do("POST", "http://"+host+"/hook/"+key, js, ""); code != 503 {
		t.Errorf("paused: %d", code)
	}
	// A port another program has.
	taken, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	if err := call(c, rpc.MethodFlowsCallsSet, rpc.FlowsCallsParams{Port: taken.Addr().(*net.TCPAddr).Port}, &st); err != nil || st.Open || st.Error != "busy" {
		t.Error(st, err)
	}
	if err := call(c, rpc.MethodFlowsCallsSet, rpc.FlowsCallsParams{Port: port}, &st); err != nil || !st.Open {
		t.Error(st, err)
	}
	// Off: nobody listens.
	if err := call(c, rpc.MethodFlowsTurn, rpc.FlowsTurnParams{ID: saved.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if x, err := net.DialTimeout("tcp", host, time.Second); err == nil {
		x.Close()
		t.Error("the port is still open")
	}
}

// A device at home with a certificate of its own.
func TestFlowAPICertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	e := newEnv(t)
	c := e.connect()
	d := e.addHik(c)
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "none"})()
	for i, x := range []struct {
		url   string
		loose bool
		err   string
	}{{srv.URL, false, "not trusted"}, {srv.URL, true, ""}, {"https://192.0.2.1/", true, "only on your own network"}} {
		f := flows.Flow{Name: "api", Nodes: []flows.Node{{ID: "s", Type: flows.Start, Cfg: flows.Cfg{Cams: []flows.Cam{{Device: d.ID, Channel: 1}}}},
			{ID: "e", Type: flows.Clock, Cfg: flows.Cfg{Every: 60}}, {ID: "a", Type: flows.API, Cfg: flows.Cfg{URL: x.url, SelfSigned: x.loose}}},
			Edges: []flows.Edge{{ID: "1", From: "s", Port: "out", To: "e"}, {ID: "2", From: "e", Port: "yes", To: "a"}}}
		var st rpc.FlowState
		if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f}, &st); err != nil {
			t.Fatal(err)
		}
		f.ID = st.ID
		if err := call(c, rpc.MethodFlowsRun, rpc.FlowsRunParams{Flow: f, Accept: true}, nil); err != nil {
			t.Fatal(err)
		}
		var runs rpc.FlowsRunsResult
		eventually(t, "a run", func() bool {
			return call(c, rpc.MethodFlowsRuns, rpc.FlowID{ID: st.ID}, &runs) == nil && len(runs.Runs) == 1
		})
		if got := runs.Runs[0].Steps[1].Error; (x.err == "") != (got == "") || !strings.Contains(got, x.err) {
			t.Errorf("%d: %q", i, got)
		}
	}
}

// Sent once from the editor, to see what comes back.
func TestFlowSend(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, _ := io.ReadAll(q.Body)
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"got":` + string(b) + `}`))
	}))
	e := newEnv(t)
	c := e.connect()
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "none"})()
	p := rpc.FlowsSendParams{Cfg: flows.Cfg{Method: "POST", URL: srv.URL + "/{plate}", Body: flows.BodyJSON, Raw: `{"id":{reply.id}}`}, Values: map[string]string{"plate": "51F", "reply": `{"id":7}`}}
	wantCode(t, call(c, rpc.MethodFlowsSend, p, nil), rpc.CodeInvalid) // the user has to agree
	p.Accept = true
	var r rpc.FlowsSendResult
	if err := call(c, rpc.MethodFlowsSend, p, &r); err != nil || r.Status != 422 || r.Body != `{"got":{"id":7}}` || r.SentURL != srv.URL+"/51F" || r.SentBody != `{"id":7}` {
		t.Error(r, err)
	}
	srv.Close()
	if err := call(c, rpc.MethodFlowsSend, p, &r); err == nil || !strings.Contains(err.Error(), "could not be reached") {
		t.Error(err)
	}
}
