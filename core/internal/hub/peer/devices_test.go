package peer_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

func TestRemoteAddDevice(t *testing.T) {
	for _, c := range []struct {
		name string
		cl   store.HubClient
		may  bool
	}{
		{"owner", store.HubClient{Role: "owner"}, true},
		{"operator", store.HubClient{Role: "operator"}, false},
		{"viewer", store.HubClient{Role: "viewer"}, false},
		{"owner of one channel", store.HubClient{Role: "owner", Channels: []store.HubChan{{DeviceID: "d1", Channel: 1}}}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := setupWith(t, c.cl, nil)
			var added rpc.DevicesAddParams
			e.srv.Handle(rpc.MethodDevicesAdd, func(_ context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
				_ = json.Unmarshal(raw, &added)
				return rpc.DeviceResult{Device: model.Device{ID: "d9", Name: "Gate", Host: "192.0.2.20", Port: 80,
					RTSPURL: "rtsp://192.0.2.20/x", Info: model.DeviceInfo{Serial: "SN1"}}}, nil
			})
			e.srv.Handle(rpc.MethodDiscoveryScan, func(context.Context, *rpc.Session, json.RawMessage) (any, error) {
				return rpc.DiscoveryScanResult{Found: []model.Found{{Host: "192.0.2.20"}}}, nil
			})
			s, err := e.dial(t)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if got := slices.Contains(s.Hello.Perms, proto.PermDevices); got != c.may {
				t.Fatalf("perms %v", s.Hello.Perms)
			}
			ctx := context.Background()
			var scan rpc.DiscoveryScanResult
			var res rpc.DeviceResult
			scanErr := s.RPC.Call(ctx, rpc.MethodDiscoveryScan, struct{}{}, &scan)
			addErr := s.RPC.Call(ctx, rpc.MethodDevicesAdd, rpc.DevicesAddParams{Host: "192.0.2.20", Username: "admin", Password: "pw"}, &res)
			if !c.may {
				for _, err := range []error{scanErr, addErr} {
					var re *rpc.Error
					if !errors.As(err, &re) || re.Code != rpc.CodeForbidden {
						t.Fatalf("got %v", err)
					}
				}
				if added.Host != "" {
					t.Fatal("the handler ran")
				}
				return
			}
			if scanErr != nil || addErr != nil || len(scan.Found) != 1 {
				t.Fatalf("scan %v, add %v", scanErr, addErr)
			}
			if added.Password != "pw" || res.Device.ID != "d9" || res.Device.Host != "" || res.Device.RTSPURL != "" || res.Device.Info.Serial != "" {
				t.Fatalf("added %+v answered %+v", added, res.Device)
			}
		})
	}
}
