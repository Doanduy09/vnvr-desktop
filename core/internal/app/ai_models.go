package app

import (
	"context"
	"slices"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/registry"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// ResolveModels gives the AI manager what a channel's detectors are. One that
// is gone or broken is left out; with none left the default one is used.
func ResolveModels(reg *registry.Registry) func(context.Context, []ai.ModelUse) ([]proto.ModelUse, bool) {
	return func(ctx context.Context, chosen []ai.ModelUse) ([]proto.ModelUse, bool) {
		var out []proto.ModelUse
		runtime := false
		for _, c := range chosen {
			if u, err := reg.Use(ctx, c.ID); err == nil {
				out = append(out, proto.ModelUse{ID: u.ID, Spec: u.Spec, Zones: c.Zones})
				runtime = runtime || u.Runtime
			}
		}
		if len(out) == 0 {
			u, err := reg.Use(ctx, "")
			if err != nil {
				u = registry.Use{ID: registry.BuiltinID, Runtime: true}
			}
			return []proto.ModelUse{{ID: u.ID, Spec: u.Spec}}, u.Runtime
		}
		return out, runtime
	}
}

func modelUses(in []ai.ModelUse) []rpc.AIModelUse {
	out := []rpc.AIModelUse{}
	for _, u := range in {
		out = append(out, rpc.AIModelUse{ID: u.ID, Zones: append([]string{}, u.Zones...)})
	}
	return out
}

// channelDetectors are the detectors a channel uses, in its order.
func (a *App) channelDetectors(ctx context.Context, cs ai.ChannelSettings) []rpc.AIDetector {
	var out []rpc.AIDetector
	if a.aiReg != nil {
		for _, u := range cs.Models {
			d, err := a.aiReg.Get(ctx, u.ID)
			if err != nil {
				d = registry.Detector{ID: u.ID, Name: u.ID, Error: err.Error()}
			}
			out = append(out, detectorRPC(d))
		}
	}
	if len(out) == 0 {
		out = append(out, a.activeDetector(ctx))
	}
	return out
}

// channelClasses is everything a channel's detectors report.
func (a *App) channelClasses(ctx context.Context, cs ai.ChannelSettings) []string {
	out := []string{}
	for _, d := range a.channelDetectors(ctx, cs) {
		for _, c := range d.Classes {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func (a *App) modelStates(ctx context.Context, cs ai.ChannelSettings) []rpc.AIModelState {
	var out []rpc.AIModelState
	for _, d := range a.channelDetectors(ctx, cs) {
		out = append(out, rpc.AIModelState{ID: d.ID, Name: d.Name, Error: d.Error})
	}
	return out
}

// needsRuntime reports whether a channel needs the downloaded AI files: only
// one that just asks HTTP plugins does not.
func (a *App) needsRuntime(ctx context.Context, cs ai.ChannelSettings) bool {
	return cs.Plates || cs.People || slices.ContainsFunc(a.channelDetectors(ctx, cs), func(d rpc.AIDetector) bool { return d.Kind != registry.KindHTTP })
}

// anyNeedsRuntime is needsRuntime for the channels that are on; with none it
// answers for the default detector.
func (a *App) anyNeedsRuntime(ctx context.Context, chans []rpc.AIChannelState) bool {
	if len(chans) == 0 {
		return a.needsRuntime(ctx, ai.ChannelSettings{})
	}
	return slices.ContainsFunc(chans, func(c rpc.AIChannelState) bool {
		cs, err := ai.GetSettings(ctx, a.d.Store, c.DeviceID, c.Channel)
		return err != nil || a.needsRuntime(ctx, cs)
	})
}

func (a *App) channelsOn(ctx context.Context) []rpc.AIChannelState {
	chans, _ := a.enabledChannels(ctx)
	return chans
}

func (a *App) knownModel(ctx context.Context, id string) error {
	if a.aiReg == nil {
		if id == registry.BuiltinID {
			return nil
		}
		return regErr(registry.ErrNotFound)
	}
	_, err := a.aiReg.Get(ctx, id)
	return regErr(err)
}

// modelUsed reports whether a camera, also one with AI off, chose the detector.
func (a *App) modelUsed(ctx context.Context, id string) bool {
	devs, err := a.d.Store.ListDevices(ctx)
	if err != nil {
		return true // better to keep it
	}
	for _, d := range devs {
		for _, ch := range d.Channels {
			cs, err := ai.GetSettings(ctx, a.d.Store, d.ID, ch.Index)
			if err != nil || slices.ContainsFunc(cs.Models, func(u ai.ModelUse) bool { return u.ID == id }) {
				return true
			}
		}
	}
	return false
}
