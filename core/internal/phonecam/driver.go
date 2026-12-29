package phonecam

import (
	"context"
	"errors"

	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
)

// ErrAway: the phone's camera is not open.
var ErrAway = errors.New("phonecam: the phone is not sending")

// Driver is the vendor "phone": one channel, one stream for main and sub.
type Driver struct{ P *Phones }

// Vendor implements drivers.Driver.
func (Driver) Vendor() model.Vendor { return model.VendorPhone }

// Probe implements drivers.Driver.
func (d Driver) Probe(_ context.Context, t drivers.Target) (*model.DeviceInfo, error) {
	f := d.P.feed(t.Attached)
	if f == nil {
		return nil, ErrAway
	}
	return &model.DeviceInfo{Vendor: model.VendorPhone, Model: f.name, Serial: f.id, ChannelCount: 1}, nil
}

// Channels implements drivers.Driver.
func (d Driver) Channels(_ context.Context, t drivers.Target) ([]model.Channel, error) {
	return []model.Channel{Channel("", d.P.Sending(t.Attached))}, nil
}

// Channel is a phone's only channel.
func Channel(name string, online bool) model.Channel {
	s := model.StreamInfo{Codec: "h264"}
	return model.Channel{Index: 1, Name: name, Online: online, Main: s, Sub: s}
}

// LiveSource implements drivers.Driver.
func (d Driver) LiveSource(t drivers.Target, channel int, _ model.StreamKind) (string, error) {
	if channel != 1 {
		return "", drivers.ErrNoChannel
	}
	return d.P.Address(t.Attached), nil
}

// Snapshot is taken from the live stream instead.
func (Driver) Snapshot(context.Context, drivers.Target, int) ([]byte, error) {
	return nil, drivers.ErrUnsupported
}
