package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/registry"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

var errAddBusy = errors.New("Another model is being added. Wait for it, or stop it.")

// addState is the model being added: one at a time, which can be stopped.
type addState struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	id     string
}

// adding runs f, telling clients how far its download is.
func (a *App) adding(ctx context.Context, r *registry.Registry, id string, f func(context.Context) (registry.Detector, error)) (registry.Detector, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.adds.mu.Lock()
	if a.adds.cancel != nil {
		a.adds.mu.Unlock()
		return registry.Detector{}, errAddBusy
	}
	a.adds.cancel, a.adds.id = cancel, id
	r.Progress = func(done, total int64) {
		a.notify(rpc.NotifyAIAdd, rpc.AIAddProgress{ID: id, Done: done, Total: total})
	}
	a.adds.mu.Unlock()
	defer func() {
		a.adds.mu.Lock()
		a.adds.cancel, a.adds.id = nil, ""
		a.adds.mu.Unlock()
	}()
	return f(ctx)
}

func (a *App) aiAddCancel(context.Context, *rpc.Session, json.RawMessage) (any, error) {
	a.adds.mu.Lock()
	defer a.adds.mu.Unlock()
	if a.adds.cancel != nil {
		a.adds.cancel()
	}
	return struct{}{}, nil
}

// modelReplaced makes cameras load the new file.
func (a *App) modelReplaced() {
	if a.ai != nil {
		a.ai.Changed()
	}
	a.NotifyAIStatus()
}

func hostOf(link string) string {
	if u, err := url.Parse(link); err == nil {
		return u.Hostname()
	}
	return ""
}

func (a *App) aiMarketList(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIMarketListParams
	if len(raw) > 0 {
		if err := rpc.DecodeParams(raw, &p); err != nil {
			return nil, err
		}
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	m, err := r.Market(ctx, p.Refresh)
	if err != nil {
		return nil, regErr(err)
	}
	out := rpc.AIMarket{Models: []rpc.AIMarketModel{}, At: m.At, Offline: m.Offline}
	for _, e := range m.Models {
		d := rpc.AIMarketModel{ID: e.Manifest.ID, Name: e.Manifest.Name, Version: e.Manifest.Version, License: e.Manifest.License, Author: e.Author,
			Homepage: cmp.Or(e.Homepage, e.Manifest.Source), Description: e.Description, Classes: e.Classes(), Bytes: e.Bytes, TooNew: r.TooNew(e)}
		if d.Description == nil {
			d.Description = map[string]string{}
		}
		if have, err := r.Get(ctx, d.ID); err == nil {
			v, sha := r.FromMarket(d.ID)
			d.Installed = have.Version
			switch {
			case v == "":
				d.State = "other"
			case v != d.Version || !strings.EqualFold(sha, e.Manifest.SHA256):
				d.State = "update"
			default:
				d.State = "installed"
			}
		}
		out.Models = append(out.Models, d)
	}
	return out, nil
}

func (a *App) aiMarketInstall(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIMarketInstallParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	if !p.Accept {
		return nil, errNotAccepted()
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	d, err := a.adding(ctx, r, p.ID, func(ctx context.Context) (registry.Detector, error) { return r.Install(ctx, p.ID, p.Version) })
	if err != nil {
		return nil, regErr(err)
	}
	a.audit(ctx, x, "ai.detector.add", d.ID, map[string]any{"kind": d.Kind, "name": d.Name, "version": d.Version, "license": d.License, "from": "market", "accepted": true})
	a.modelReplaced()
	return detectorRPC(d), nil
}
