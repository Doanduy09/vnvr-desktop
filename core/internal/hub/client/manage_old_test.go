package client

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/vnvr-app/vnvr-desktop/core/internal/hub"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/session"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// What an owner of a VNVR 0.7.1 Hub is told at hello: no "devices"
// permission, no "phone-camera" capability.
var hello071 = proto.HelloResult{Proto: proto.Version, HubID: "h", HubName: "Nhà", Version: "0.7.1", Role: proto.RoleOwner,
	Perms: []proto.Perm{proto.PermView, proto.PermPlayback, proto.PermPTZ, proto.PermTalk, proto.PermAdmin, proto.PermSearch},
	Caps:  []string{proto.CapMSE, proto.CapAISearch, proto.CapAIStats, proto.CapAIViolations, proto.CapAIObjects}}

func TestManageState(t *testing.T) {
	limited := hello071
	limited.Caps = append([]string{proto.CapPhoneCamera}, hello071.Caps...)
	owner := limited
	owner.Perms = proto.RoleOwner.Perms()
	operator := limited
	operator.Role, operator.Perms = proto.RoleOperator, proto.RoleOperator.Perms()
	for _, c := range []struct {
		name string
		h    proto.HelloResult
		want string
	}{
		{"0.7.1", hello071, rpc.ManageVersion},
		{"owner of some cameras", limited, rpc.ManageCameras},
		{"owner", owner, rpc.ManageOK},
		{"operator", operator, rpc.ManageRole},
	} {
		if got := manageState(c.h); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestOlderHub: nothing is sent to a Hub that does not know the methods, and
// the answer says to update it. The session here has no connection, so a call
// that went out would panic.
func TestOlderHub(t *testing.T) {
	srv := rpc.NewServer(rpc.ServerOptions{Token: "x"})
	defer srv.Close()
	local := func(context.Context, *rpc.Session, json.RawMessage) (any, error) {
		t.Error("ran on this computer")
		return struct{}{}, nil
	}
	for _, m := range []string{rpc.MethodDiscoveryScan, rpc.MethodDevicesAdd, "devices.update", rpc.MethodDevicesRemove} {
		srv.Handle(m, local)
	}
	c := New(Options{RPC: srv})
	c.link = &hub.RemoteLink{HubID: "h", HubName: "Nhà", Role: proto.RoleOwner}
	c.sess, c.hello, c.state = &session.Session{Hello: hello071}, hello071, "online"
	if st := c.Status(); st.Manage != rpc.ManageVersion {
		t.Fatalf("status %+v", st)
	}
	for m, p := range map[string]string{
		MethodDevicesScan:       `{}`,
		MethodDevicesAdd:        `{"host":"192.0.2.20","username":"admin","password":"pw"}`,
		"devices.update":        `{"deviceId":"r-d1","name":"Door"}`,
		rpc.MethodDevicesRemove: `{"deviceId":"r-d1"}`,
	} {
		_, err := srv.Handler(m)(t.Context(), nil, json.RawMessage(p))
		var re *rpc.Error
		if !errors.As(err, &re) || re.Code != rpc.CodeUnsupported || re.Message != errManageVersion.Message {
			t.Errorf("%s: %v", m, err)
		}
	}
	// Not connected: neither supported nor refused, just not now.
	c.sess = nil
	if st := c.Status(); st.Manage != "" {
		t.Fatalf("offline status %+v", st)
	}
	if _, err := srv.Handler(MethodDevicesScan)(t.Context(), nil, nil); !errors.Is(err, errOffline) {
		t.Fatalf("offline: %v", err)
	}
}
