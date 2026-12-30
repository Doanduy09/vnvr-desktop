package app_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

func TestMCP(t *testing.T) {
	type done struct {
		who  rpc.Actor
		kind string
	}
	var log []done
	e := newEnv(t, func(d *app.Deps) {
		d.Audit = func(_ context.Context, a rpc.Actor, kind, _ string, _ map[string]any) {
			log = append(log, done{a, kind})
		}
	})
	c := e.connect()
	d := e.addHik(c)
	e.hik.Picture = []byte("\xff\xd8\xff\xe0jpeg")
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "none"})()
	defer e.app.StartMCP(context.Background())()
	var told []store.Notice
	e.app.SetNotices(func(n store.Notice) { told = append(told, n) })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	host := "127.0.0.1:" + strconv.Itoa(port)
	var st rpc.MCPState
	if err := call(c, rpc.MethodMCPGet, nil, &st); err != nil || st.On || st.Open {
		t.Fatalf("%+v %v", st, err)
	}
	wantCode(t, call(c, rpc.MethodMCPSet, rpc.MCPSetParams{On: true, Port: port}, nil), rpc.CodeInvalid) // not accepted
	if err := call(c, rpc.MethodMCPSet, rpc.MCPSetParams{On: true, Port: port, Accept: true}, &st); err != nil || !st.Open {
		t.Fatalf("%+v %v", st, err)
	}
	wantCode(t, call(c, rpc.MethodMCPSet, rpc.MCPSetParams{On: true, Port: port, Lan: true}, nil), rpc.CodeInvalid)

	first := camOf(d.ID, 1)
	add := func(p rpc.MCPKeyAddParams) string {
		t.Helper()
		p.Accept = true
		var r rpc.MCPKeyAddResult
		if err := call(c, rpc.MethodMCPKeyAdd, p, &r); err != nil || !strings.HasPrefix(r.Key, "vnvr_") {
			t.Fatalf("%+v %v", r, err)
		}
		st = r.State
		return r.Key
	}
	wantCode(t, call(c, rpc.MethodMCPKeyAdd, rpc.MCPKeyAddParams{Name: "x"}, nil), rpc.CodeInvalid)
	wantCode(t, call(c, rpc.MethodMCPKeyAdd, rpc.MCPKeyAddParams{Name: "x", Cams: []string{"nope:1"}, Accept: true}, nil), rpc.CodeInvalid)
	reader := add(rpc.MCPKeyAddParams{Name: "Reader", Cams: []string{first}})
	full := add(rpc.MCPKeyAddParams{Name: "Home", Pictures: true, Plates: true, Control: true})
	b, _ := json.Marshal(st)
	if strings.Contains(string(b), "hash") || strings.Contains(string(b), full) {
		t.Errorf("tells the key: %s", b)
	}
	raw, _ := e.store.GetSetting(context.Background(), "mcp.config")
	if strings.Contains(raw, full) || strings.Contains(raw, reader) {
		t.Error("a key is stored")
	}
	wantCode(t, call(c, rpc.MethodSettingsGet, rpc.SettingsGetParams{Key: "mcp.config"}, nil), rpc.CodeInvalid)

	do := func(key, method, tool, body string) (int, string) {
		q, _ := http.NewRequest(method, "http://"+host+"/api/v1/"+tool, strings.NewReader(body))
		q.Header.Set("Authorization", "Bearer "+key)
		q.Header.Set("Content-Type", "application/json")
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		x, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(x)
	}

	// Two cameras' events; the reader sees one of them.
	now := time.Now()
	var ids []int64
	for ch := 1; ch <= 2; ch++ {
		ev, err := e.store.PutEvent(context.Background(), model.Event{DeviceID: d.ID, Channel: ch, Kind: model.EventMotion, Start: now.Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ev.ID)
	}
	n := func(key, tool, list string) int {
		t.Helper()
		code, s := do(key, "GET", tool, "")
		var m map[string][]map[string]any
		if err := json.Unmarshal([]byte(s), &m); code != 200 || err != nil {
			t.Fatalf("%s: %d %s", tool, code, s)
		}
		return len(m[list])
	}
	if a, b := n(reader, "list_events", "events"), n(full, "list_events", "events"); a != 1 || b != 2 {
		t.Errorf("events %d %d", a, b)
	}
	if a, b := n(reader, "list_cameras", "cameras"), n(full, "list_cameras", "cameras"); a != 1 || b < 2 {
		t.Errorf("cameras %d %d", a, b)
	}
	if _, s := do(full, "GET", "list_cameras", ""); strings.Contains(s, "127.0.0.1") || strings.Contains(s, "password") {
		t.Errorf("tells addresses: %s", s)
	}
	if code, s := do(full, "GET", "get_picture?camera="+first, ""); code != 200 || !strings.Contains(s, "jpeg") {
		t.Errorf("%d %q", code, s)
	}
	for _, x := range []struct {
		key, method, tool, body string
		code                    int
	}{
		{reader, "GET", "get_picture?camera=" + first, "", 404},
		{reader, "GET", "search_plates", "", 404},
		{reader, "POST", "notify", `{"text":"x"}`, 404},
		{reader, "GET", "list_events?camera=" + camOf(d.ID, 2), "", 422},
		{full, "GET", "get_picture?camera=nope:1", "", 422},
		{full, "GET", "get_event_picture?event=" + strconv.FormatInt(ids[0], 10), "", 422},
		{full, "GET", "list_events?from=yesterday", "", 422},
		{full, "POST", "speak", `{"text":"hello"}`, 422}, // no voice here
		{full, "POST", "notify", `{"text":"hello"}`, 200},
		{full + "x", "GET", "list_cameras", "", 401},
	} {
		if code, s := do(x.key, x.method, x.tool, x.body); code != x.code {
			t.Errorf("%s: %d %s", x.tool, code, s)
		}
	}
	if len(told) != 1 || told[0].Params["name"] != "Home" {
		t.Errorf("%+v", told)
	}

	// A scenario of a camera the reader does not see is not there for it.
	var hits atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer hook.Close()
	f := flows.Flow{Name: "Hook", Nodes: []flows.Node{{ID: "s", Type: flows.Start, Cfg: flows.Cfg{Cams: []flows.Cam{{Device: d.ID, Channel: 2}}}},
		{ID: "e", Type: flows.Device, Cfg: flows.Cfg{Kind: flows.DeviceLoss}}, {ID: "h", Type: flows.Hook, Cfg: flows.Cfg{URL: hook.URL, Text: "x"}}},
		Edges: []flows.Edge{{ID: "1", From: "s", Port: "out", To: "e"}, {ID: "2", From: "e", Port: "yes", To: "h"}}}
	var fs rpc.FlowState
	if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f}, &fs); err != nil {
		t.Fatal(err)
	}
	if a, b := n(reader, "list_scenarios", "scenarios"), n(full, "list_scenarios", "scenarios"); a != 0 || b != 1 {
		t.Errorf("scenarios %d %d", a, b)
	}
	if code, s := do(full, "POST", "run_scenario", `{"scenario":"`+fs.ID+`"}`); code != 200 {
		t.Errorf("%d %s", code, s)
	}
	eventually(t, "the hook", func() bool { return hits.Load() == 1 })
	if code, s := do(full, "POST", "run_scenario", `{"scenario":"`+fs.ID+`","camera":"`+first+`"}`); code != 422 {
		t.Errorf("%d %s", code, s)
	}
	if code, s := do(full, "POST", "turn_scenario", `{"scenario":"`+fs.ID+`","on":true}`); code != 200 {
		t.Errorf("%d %s", code, s)
	}
	var l rpc.FlowsListResult
	if err := call(c, rpc.MethodFlowsList, nil, &l); err != nil || !l.Flows[0].On {
		t.Error(l, err)
	}
	for _, kind := range []string{"mcp.control", "mcp.picture", "flows.change"} {
		if !slices.ContainsFunc(log, func(x done) bool { return x.kind == kind && x.who.Kind == rpc.ActorAgent && x.who.Name == "Home" }) {
			t.Errorf("%s is not in the log", kind)
		}
	}
	// A key taken back works no more; off, nobody listens.
	if err := call(c, rpc.MethodMCPKeyRemove, rpc.MCPKeyRemoveParams{ID: st.Keys[1].ID}, &st); err != nil || len(st.Keys) != 1 || st.Keys[0].UsedBy != "127.0.0.1" {
		t.Errorf("%+v %v", st, err)
	}
	if code, _ := do(full, "GET", "list_cameras", ""); code != 401 {
		t.Error(code)
	}
	if err := call(c, rpc.MethodMCPSet, rpc.MCPSetParams{Port: port}, &st); err != nil || st.Open {
		t.Error(st, err)
	}
	if x, err := net.DialTimeout("tcp", host, time.Second); err == nil {
		x.Close()
		t.Error("the port is still open")
	}
}

func camOf(device string, channel int) string { return device + ":" + strconv.Itoa(channel) }
