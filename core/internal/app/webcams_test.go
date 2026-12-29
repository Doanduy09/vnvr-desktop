package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/webcam"
)

type cams struct{ test error }

func (cams) List(context.Context) ([]webcam.Device, error) {
	return []webcam.Device{{ID: "id-1", Name: "Front desk"}, {ID: "id-2", Name: "Spare"}}, nil
}
func (cams) Vendor() model.Vendor { return model.VendorWebcam }
func (c cams) Probe(_ context.Context, t drivers.Target) (*model.DeviceInfo, error) {
	if !strings.HasPrefix(t.Attached, "id-") {
		return nil, webcam.ErrMissing
	}
	return &model.DeviceInfo{Model: "Front desk", Serial: t.Attached, ChannelCount: 1}, nil
}
func (c cams) Test(context.Context, drivers.Target) error { return c.test }
func (cams) Channels(context.Context, drivers.Target) ([]model.Channel, error) {
	s := model.StreamInfo{Codec: "h264", Width: 1280, Height: 720}
	return []model.Channel{{Index: 1, Online: true, Main: s, Sub: s}}, nil
}
func (cams) LiveSource(t drivers.Target, _ int, _ model.StreamKind) (string, error) {
	return "http://127.0.0.1:1/token/" + t.Attached, nil
}
func (cams) Snapshot(context.Context, drivers.Target, int) ([]byte, error) {
	return nil, drivers.ErrUnsupported
}

type withCams struct {
	app.Registry
	c cams
}

func (r withCams) Get(v model.Vendor) (drivers.Driver, bool) {
	if v == model.VendorWebcam {
		return r.c, true
	}
	return r.Registry.Get(v)
}

func webcamEnv(t *testing.T, c cams) *env {
	return newEnv(t, func(d *app.Deps) { d.Webcams, d.Drivers = c, withCams{d.Drivers, c} })
}

func TestWebcam(t *testing.T) {
	e := webcamEnv(t, cams{})
	c := e.connect()
	add := rpc.DevicesAddParams{Vendor: model.VendorWebcam, Serial: "id-1"}
	var got rpc.DeviceResult
	if err := call(c, rpc.MethodDevicesAdd, add, &got); err != nil {
		t.Fatal(err)
	}
	d := got.Device
	if d.Name != "Front desk" || d.Host != "" || len(d.Channels) != 1 || d.Channels[0].Name != "Front desk" || d.Info.Vendor != model.VendorWebcam {
		t.Fatalf("%+v", d)
	}
	if err := call(c, rpc.MethodDevicesAdd, add, &got); err == nil || !strings.Contains(err.Error(), "already added") {
		t.Fatalf("added twice: %v", err)
	}
	var l rpc.WebcamsListResult
	if err := call(c, rpc.MethodWebcamsList, struct{}{}, &l); err != nil {
		t.Fatal(err)
	}
	if !l.Supported || len(l.Webcams) != 2 || l.Webcams[0].DeviceID != d.ID || l.Webcams[1].DeviceID != "" {
		t.Fatalf("%+v", l)
	}
	var live rpc.LiveOpenResult
	if err := call(c, rpc.MethodLiveOpen, rpc.LiveOpenParams{DeviceID: d.ID, Channel: 1, Stream: model.StreamMain}, &live); err != nil {
		t.Fatal(err)
	}
	if err := call(c, app.MethodDevicesUpdate, map[string]any{"deviceId": d.ID, "host": "10.0.0.1"}, nil); err == nil {
		t.Fatal("a webcam was given an address")
	}
	if err := call(c, app.MethodDevicesUpdate, map[string]any{"deviceId": d.ID, "name": "Counter"}, &got); err != nil || got.Device.Name != "Counter" {
		t.Fatalf("rename: %v %+v", err, got.Device)
	}
	if err := call(c, rpc.MethodDevicesAdd, rpc.DevicesAddParams{Vendor: model.VendorWebcam, Serial: "nothing"}, &got); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("unknown camera: %v", err)
	}
	// Other cameras can still be added next to it.
	if err := call(c, rpc.MethodDevicesAdd, rpc.DevicesAddParams{Host: "192.168.1.64", Username: "admin", Password: password}, &got); err != nil {
		t.Fatal(err)
	}
}

func TestWebcamRefused(t *testing.T) {
	e := webcamEnv(t, cams{test: webcam.ErrDenied})
	var got rpc.DeviceResult
	err := call(e.connect(), rpc.MethodDevicesAdd, rpc.DevicesAddParams{Vendor: model.VendorWebcam, Serial: "id-1"}, &got)
	if err == nil || !strings.Contains(err.Error(), "privacy settings") {
		t.Fatalf("%v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if l, _ := e.store.ListDevices(ctx); len(l) != 0 {
		t.Fatal("a camera without a picture was added")
	}
}

// Only the app on the computer itself may turn its cameras on.
func TestWebcamOnlyLocal(t *testing.T) {
	e := webcamEnv(t, cams{})
	for _, m := range []struct {
		method string
		params string
	}{{rpc.MethodDevicesAdd, `{"vendor":"webcam","serial":"id-1"}`}, {rpc.MethodWebcamsList, `{}`}} {
		_, err := e.srv.Handler(m.method)(context.Background(), nil, []byte(m.params))
		if err == nil || !strings.Contains(err.Error(), "on this computer") {
			t.Errorf("%s: %v", m.method, err)
		}
	}
}
