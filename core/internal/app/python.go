package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/pybox"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

func pythonJob(c flows.Cfg, data map[string]any, jpg []byte) pybox.Job {
	return pybox.Job{Key: c.Key, Code: c.Code, Packages: c.Packages, Data: data, Picture: jpg, Internet: c.Internet, Hosts: c.Hosts, Repo: c.Repo}
}

const pythonKey = "flows.python" // the codes agreed to

const maxAgreed = 500

// Translated in the UI (ai-message-keys.ts).
var errNotAgreed = errors.New("Nobody has confirmed this Python code yet. Open the block, read the code and confirm it.")

func (h *flowHost) agreedList(ctx context.Context) []string {
	var l []string
	if v, err := h.a.d.Store.GetSetting(ctx, pythonKey); err == nil {
		_ = json.Unmarshal([]byte(v), &l)
	}
	return l
}

// agreed is asked before every run, whoever starts it: a scenario from a file
// or a backup, or one an agent turns on, does not bring its own yes.
func (h *flowHost) agreed(ctx context.Context, c flows.Cfg) bool {
	return slices.Contains(h.agreedList(ctx), c.CodeID())
}

func (d flowDeps) Python(ctx context.Context, c flows.Cfg, data map[string]any, jpg []byte) ([]byte, string, error) {
	if !d.h.agreed(ctx, c) {
		return nil, "", errNotAgreed
	}
	r, err := d.h.py.Run(ctx, pythonJob(c, data, jpg))
	return r.JSON, r.Log, err
}

func (h *flowHost) python(ctx context.Context, c flows.Cfg) rpc.PythonResult {
	p := h.py.Progress()
	r := rpc.PythonResult{Supported: h.py.Supported(), Version: pybox.Version(), Agreed: h.agreed(ctx, c), State: p.State, Received: p.Received, Total: p.Total}
	if r.Supported {
		r.Installed, r.Ready, r.Size = h.py.Installed(), h.py.Ready(c.Key, c.Packages, c.Repo), h.py.Size()
		r.NoProject = !h.py.Has(c.Key, c.Repo)
	}
	if p.Err != nil {
		r.Error = p.Err.Error()
		// The UI translates the sentence; what pip said stays as it is.
		for _, known := range []error{pybox.ErrPackages, pybox.ErrBox} {
			if d, ok := strings.CutPrefix(r.Error, known.Error()); ok {
				r.Error, r.Detail = known.Error(), strings.TrimSpace(d)
			}
		}
	}
	return r
}

func (a *App) pythonGet(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PythonParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	return h.python(ctx, p.Cfg), nil
}

func (a *App) pythonAgree(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PythonParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	if p.Cfg.CheckPython() != nil {
		return nil, invalid("Invalid parameters")
	}
	if !p.Accept {
		return nil, invalid("Confirm that this code runs on this computer.")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if id, l := p.Cfg.CodeID(), h.agreedList(ctx); !slices.Contains(l, id) {
		l = append(l, id)
		b, _ := json.Marshal(l[max(0, len(l)-maxAgreed):])
		if err := a.d.Store.SetSetting(ctx, pythonKey, string(b)); err != nil {
			return nil, err
		}
		a.audit(ctx, x, "python.agree", id[:12], map[string]any{"packages": p.Cfg.Packages, "internet": p.Cfg.Internet, "sites": p.Cfg.Hosts, "project": projectName(p.Cfg.Repo)})
	}
	return h.python(ctx, p.Cfg), nil
}

func (a *App) pythonInstall(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PythonParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	c := p.Cfg
	if c.CheckPython() != nil {
		return nil, invalid("Invalid parameters")
	}
	if !p.Accept {
		return nil, invalid("Confirm what is downloaded to this computer.")
	}
	if !h.py.Install(h.life, c.Key, c.Packages, c.Repo, func(err error) {
		if err != nil {
			a.log.Warn("python: not installed", "err", err)
		}
	}) {
		return nil, invalid("Another installation is under way. Try again in a moment.")
	}
	a.audit(ctx, x, "python.install", pybox.Version(), map[string]any{"packages": c.Packages})
	return h.python(ctx, c), nil
}

// pythonTry runs the code of a block once, now, in the sandbox.
func (a *App) pythonTry(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.FlowsSendParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	swap, bad := h.unmask(x)
	c := cfgSecrets(p.Cfg, swap)
	if err := bad(); err != nil {
		return nil, err
	}
	if c.CheckPython() != nil {
		return nil, invalid("Invalid parameters")
	}
	if !h.agreed(ctx, c) {
		return nil, invalid(errNotAgreed.Error())
	}
	if c.Limit > 0 {
		var end context.CancelFunc
		ctx, end = context.WithTimeout(ctx, time.Duration(c.Limit)*time.Second)
		defer end()
	}
	var jpg []byte
	if c.Picture && p.Cam != nil {
		if jpg, err = (flowDeps{h}).Picture(ctx, *p.Cam); err != nil {
			return nil, invalid(err.Error())
		}
	}
	at := time.Now()
	r, err := h.py.Run(ctx, pythonJob(c, c.Sample(p.Values), jpg))
	out := rpc.PythonTryResult{Result: string(r.JSON), Log: r.Log, Ms: time.Since(at).Milliseconds()}
	if errors.Is(err, context.DeadlineExceeded) {
		err = flows.ErrSlow
	}
	if err != nil {
		out.Error = err.Error()
	}
	a.audit(ctx, x, "python.try", "", map[string]any{"internet": c.Internet, "ok": err == nil})
	return out, nil
}

func projectName(r *pybox.Repo) string {
	if r == nil {
		return ""
	}
	return r.Name + "@" + r.Commit[:12]
}

// pythonRepo downloads a project from GitHub to look at. Nothing of it runs.
func (a *App) pythonRepo(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PythonRepoParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	r, err := h.py.Fetch(ctx, p.Key, p.URL)
	if err != nil {
		return nil, invalid(err.Error())
	}
	a.audit(ctx, x, "python.repo", projectName(&r.Repo), nil)
	return r, nil
}

// pythonFiles gives the files of the project a block uses.
func (a *App) pythonFiles(_ context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PythonParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	if p.Cfg.Repo == nil || p.Cfg.CheckPython() != nil {
		return nil, invalid("Invalid parameters")
	}
	r, err := h.py.Project(p.Cfg.Key, p.Cfg.Repo)
	if err != nil {
		return nil, invalid(err.Error())
	}
	return r, nil
}
