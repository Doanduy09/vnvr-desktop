package app

// Channels a recorder lists without a camera on them can be taken out of it,
// and brought back.

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// minChannels stay on a recorder: with one channel it would count as a single
// camera, which is named, grouped and talked to differently.
const minChannels = 2

// takeChannels gives d what was just read from it, without the channels the
// user removed.
func takeChannels(d *model.Device, info model.DeviceInfo, channels []model.Channel) {
	info.Removed = d.Info.Removed
	kept := without(channels, info.Removed)
	if len(kept) < min(minChannels, len(channels)) {
		// The device lists so few now that the removals no longer make sense.
		info.Removed, kept = nil, channels
	}
	d.Info, d.Channels = info, kept
}

func without(channels []model.Channel, removed []int) []model.Channel {
	if len(removed) == 0 {
		return channels
	}
	out := make([]model.Channel, 0, len(channels))
	for _, c := range channels {
		if !slices.Contains(removed, c.Index) {
			out = append(out, c)
		}
	}
	return out
}

func (a *App) devicesChannelsSet(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.DevicesChannelsSetParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.DeviceID == "" || p.Restore == (len(p.Remove) > 0) {
		return nil, invalid("Invalid parameters")
	}
	d, drv, t, err := a.loadDevice(ctx, p.DeviceID)
	if err != nil {
		return nil, err
	}
	if p.Restore {
		d.Info.Removed = nil
		if err := a.rereadDevice(ctx, d, drv, t); err != nil {
			return nil, err
		}
	} else {
		for _, n := range p.Remove {
			if _, err := findChannel(d, n); err != nil {
				return nil, err
			}
		}
		kept := without(d.Channels, p.Remove)
		if len(kept) < minChannels {
			return nil, invalid("A recorder keeps at least 2 cameras. Remove the device instead.")
		}
		for _, c := range d.Channels {
			if slices.Contains(p.Remove, c.Index) {
				d.Info.Removed = append(d.Info.Removed, c.Index)
			}
		}
		slices.Sort(d.Info.Removed)
		d.Channels = kept
		if err := a.d.Store.PutDevice(ctx, *d); err != nil {
			return nil, err
		}
		a.refreshAlertRules(ctx)
	}
	a.notify(rpc.NotifyDevicesChanged, nil)
	a.withCaps(d)
	return rpc.DeviceResult{Device: *d}, nil
}
