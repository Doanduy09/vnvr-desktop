package webcam

import (
	"context"
	"errors"

	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
)

// Driver is the vendor "webcam": one channel, one stream for main and sub,
// reached by Target.Attached.
type Driver struct{ S *Service }

// Vendor implements drivers.Driver.
func (Driver) Vendor() model.Vendor { return model.VendorWebcam }

// Probe reports the camera if it is connected. It does not open it, so its
// light does not go on for a status check; Test does.
func (d Driver) Probe(ctx context.Context, t drivers.Target) (*model.DeviceInfo, error) {
	c, err := d.S.Find(ctx, t.Attached)
	if err != nil {
		return nil, err
	}
	return &model.DeviceInfo{Vendor: model.VendorWebcam, Model: c.Name, Serial: c.ID, ChannelCount: 1}, nil
}

// Test implements drivers.Tester: the camera must give a picture.
func (d Driver) Test(ctx context.Context, t drivers.Target) error { return d.S.Test(ctx, t.Attached) }

// Channels implements drivers.Driver.
func (d Driver) Channels(ctx context.Context, t drivers.Target) ([]model.Channel, error) {
	c, err := d.S.Find(ctx, t.Attached)
	if err != nil && !errors.Is(err, ErrMissing) {
		return nil, err
	}
	s := model.StreamInfo{Codec: "h264"}
	if m, ok := d.S.Picture(t.Attached); ok {
		s.Width, s.Height = m.Width, m.Height
	}
	return []model.Channel{{Index: 1, Name: c.Name, Online: err == nil, Main: s, Sub: s}}, nil
}

// LiveSource implements drivers.Driver.
func (d Driver) LiveSource(t drivers.Target, channel int, _ model.StreamKind) (string, error) {
	if channel != 1 {
		return "", drivers.ErrNoChannel
	}
	return d.S.Address(t.Attached), nil
}

// Snapshot is taken from the live stream instead.
func (Driver) Snapshot(context.Context, drivers.Target, int) ([]byte, error) {
	return nil, drivers.ErrUnsupported
}
