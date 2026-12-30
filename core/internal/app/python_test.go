package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/pybox"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
)

func TestPythonBlock(t *testing.T) {
	const key = "abcdefghijklmnop"
	box := &pybox.Box{}
	e := newEnv(t, func(d *app.Deps) { box.Dir = filepath.Join(d.CallDir, "..", "python"); d.Python = box })
	c := e.connect()
	dev := e.addHik(c)
	defer e.app.StartFlows(context.Background(), &speech.Speaker{OS: "none"})()
	var st rpc.PythonResult
	if err := call(c, rpc.MethodPythonGet, rpc.PythonParams{Cfg: flows.Cfg{Key: key}}, &st); err != nil || st.Installed || st.Ready || st.Supported != (runtime.GOOS == "darwin") {
		t.Fatal(st, err)
	}
	p := rpc.FlowsSendParams{Cfg: flows.Cfg{Key: key, Code: "def run(d):\n  print('log')\n  return {'n': d['n'] + 1}", Fields: []flows.Pair{{Name: "n", Value: "{reply.id}"}}}, Values: map[string]string{"reply": `{"id":7}`}}
	wantCode(t, call(c, rpc.MethodPythonTry, p, nil), rpc.CodeInvalid) // the user has to agree
	wantCode(t, call(c, rpc.MethodPythonInstall, rpc.PythonParams{Cfg: flows.Cfg{Key: key}}, nil), rpc.CodeInvalid)
	wantCode(t, call(c, rpc.MethodPythonInstall, rpc.PythonParams{Cfg: flows.Cfg{Key: key, Packages: []string{"-r x"}}, Accept: true}, nil), rpc.CodeInvalid)
	wantCode(t, call(c, rpc.MethodPythonAgree, rpc.PythonParams{Cfg: p.Cfg}, nil), rpc.CodeInvalid)
	agree := func(x flows.Cfg) {
		t.Helper()
		if err := call(c, rpc.MethodPythonAgree, rpc.PythonParams{Cfg: x, Accept: true}, &st); err != nil || !st.Agreed {
			t.Fatal(st, err)
		}
	}
	agree(p.Cfg)
	var r rpc.PythonTryResult
	if err := call(c, rpc.MethodPythonTry, p, &r); err != nil || r.Error == "" {
		t.Fatal(r, err)
	}
	// A scenario with it cannot be on without Python.
	f := flows.Flow{Name: "x", On: true, Nodes: []flows.Node{{ID: "s", Type: flows.Start, Cfg: flows.Cfg{Cams: []flows.Cam{{Device: dev.ID, Channel: 1}}}}, {ID: "t", Type: flows.Clock, Cfg: flows.Cfg{Every: 3600}},
		{ID: "p", Type: flows.Python, Cfg: p.Cfg}}, Edges: []flows.Edge{{ID: "a", From: "s", Port: "out", To: "t"}, {ID: "b", From: "t", Port: "yes", To: "p"}}}
	err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f, Accept: true}, nil)
	if err == nil || !strings.Contains(err.Error(), map[bool]string{true: "not installed", false: "on this system"}[st.Supported]) {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	l, _ := filepath.Glob(filepath.Join(home, ".local/share/uv/python/cpython-3.1[1-9].*-macos-*-none"))
	if !st.Supported || len(l) == 0 {
		t.Skip("no Python to test with")
	}
	if err := os.MkdirAll(filepath.Dir(box.Home()), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cp", "-cR", l[0], box.Home()).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	r = rpc.PythonTryResult{}
	if err := call(c, rpc.MethodPythonTry, p, &r); err != nil || r.Error != "" || r.Result != `{"n": 8}` || r.Log != "log\n" {
		t.Fatal(r, err)
	}
	// One letter more, and it is not what the user agreed to.
	other := p
	other.Cfg.Code += " "
	if err := call(c, rpc.MethodPythonTry, other, &r); err == nil || !strings.Contains(err.Error(), "confirmed") {
		t.Fatal(err)
	}
	changed := f
	changed.Nodes = append([]flows.Node{}, f.Nodes...)
	changed.Nodes[2].Cfg = other.Cfg
	if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: changed, Accept: true}, nil); err == nil || !strings.Contains(err.Error(), "confirmed") {
		t.Fatal(err)
	}
	wantCode(t, call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f}, nil), rpc.CodeInvalid) // code runs: agree first
	var s rpc.FlowState
	if err := call(c, rpc.MethodFlowsSave, rpc.FlowsSaveParams{Flow: f, Accept: true}, &s); err != nil || strings.Join(s.Sends, "") != "python" {
		t.Fatal(s.Sends, err)
	}
}
