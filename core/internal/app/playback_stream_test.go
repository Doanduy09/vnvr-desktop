package app_test

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/scan"
	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers"
	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// asked keeps what the recorder was asked for.
type asked struct {
	recorder
	target  *drivers.Target
	channel *int
}

func (a asked) Recordings(_ context.Context, t drivers.Target, ch int, from, _ time.Time) ([]model.Recording, error) {
	*a.target, *a.channel = t, ch
	return []model.Recording{{Start: from, End: from.Add(time.Hour)}}, nil
}

// An analog input added by its stream address plays back from its recorder.
func TestPlaybackOfDahuaStreamAddress(t *testing.T) {
	var target drivers.Target
	var channel int
	e := newEnv(t, func(d *app.Deps) {
		d.Drivers = fakes.NewRegistry(
			asked{recorder{&fakes.Driver{VendorName: model.VendorDahua, Username: "admin", Password: password}}, &target, &channel},
			&fakes.Driver{VendorName: model.VendorRTSP, Username: "admin", Password: password},
		)
	})
	c := e.connect()
	add := func(p rpc.DevicesAddParams) model.Device {
		t.Helper()
		p.Username, p.Password = "admin", password
		var res rpc.DeviceResult
		if err := call(c, rpc.MethodDevicesAdd, p, &res); err != nil {
			t.Fatal(err)
		}
		return res.Device
	}
	add(rpc.DevicesAddParams{Host: "192.168.1.108", Port: 8080, Vendor: model.VendorDahua})
	cam := add(rpc.DevicesAddParams{RTSPURL: "rtsp://192.168.1.108:554/cam/realmonitor?channel=5&subtype=0"})
	if !slices.Contains(cam.Capabilities, model.CapPlayback) {
		t.Fatalf("capabilities %v", cam.Capabilities)
	}
	from := time.Now().Add(-2 * time.Hour)
	var found rpc.RecordingsSearchResult
	if err := call(c, rpc.MethodRecordingsFind, rpc.RecordingsSearchParams{DeviceID: cam.ID, Channel: 1, From: from, To: from.Add(time.Hour)}, &found); err != nil {
		t.Fatal(err)
	}
	if len(found.Recordings) != 1 || channel != 5 || target.Host != "192.168.1.108" || target.Port != 8080 || target.RTSPPort != 554 || target.Creds.Password != password {
		t.Fatalf("channel %d, host %s, port %d, rtsp %d, %d recordings", channel, target.Host, target.Port, target.RTSPPort, len(found.Recordings))
	}
	if err := call(c, rpc.MethodPlaybackOpen, rpc.PlaybackOpenParams{DeviceID: cam.ID, Channel: 1, Start: from}, nil); err != nil {
		t.Fatal(err)
	}

	other := add(rpc.DevicesAddParams{RTSPURL: "rtsp://192.168.1.30/live/ch1"})
	if slices.Contains(other.Capabilities, model.CapPlayback) {
		t.Fatalf("capabilities %v", other.Capabilities)
	}
	wantCode(t, call(c, rpc.MethodRecordingsFind, rpc.RecordingsSearchParams{DeviceID: other.ID, Channel: 1, From: from, To: from.Add(time.Hour)}, nil), rpc.CodeUnsupported)
}

// refusing is a recorder that takes the login for live video only.
type refusing struct {
	recorder
	tries *atomic.Int32
}

func (r refusing) Recordings(context.Context, drivers.Target, int, time.Time, time.Time) ([]model.Recording, error) {
	r.tries.Add(1)
	return nil, drivers.ErrAuth
}

// A login good for the stream only is not tried until the account is locked.
func TestStreamLoginRefusedOnce(t *testing.T) {
	var tries atomic.Int32
	e := newEnv(t, func(d *app.Deps) {
		d.Drivers = fakes.NewRegistry(
			refusing{recorder{&fakes.Driver{VendorName: model.VendorDahua, Username: "admin", Password: password}}, &tries},
			&fakes.Driver{VendorName: model.VendorRTSP, Username: "admin", Password: password},
		)
	})
	c := e.connect()
	from := time.Now().Add(-2 * time.Hour)
	var last string
	for ch := range 8 {
		var res rpc.DeviceResult
		url := fmt.Sprintf("rtsp://192.168.1.109:554/cam/realmonitor?channel=%d&subtype=0", ch+1)
		if err := call(c, rpc.MethodDevicesAdd, rpc.DevicesAddParams{RTSPURL: url, Username: "admin", Password: password}, &res); err != nil {
			t.Fatal(err)
		}
		last = res.Device.ID
		wantCode(t, call(c, rpc.MethodRecordingsFind, rpc.RecordingsSearchParams{DeviceID: res.Device.ID, Channel: 1, From: from, To: from.Add(time.Hour)}, nil), rpc.CodeDeviceAuth)
	}
	// The AI scan goes on with what this computer recorded.
	if _, err := e.app.Footage().Pieces(context.Background(), scan.Channel{DeviceID: last, Channel: 1}, from, from.Add(time.Hour), false); err != nil {
		t.Fatalf("AI scan: %v", err)
	}
	if n := tries.Load(); n != 1 {
		t.Fatalf("the login was tried %d times", n)
	}
}
