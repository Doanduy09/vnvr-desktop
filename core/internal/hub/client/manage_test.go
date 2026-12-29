package client_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/client"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/identity"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

// managedHub is a Hub whose device list can be changed, and what reached it.
type managedHub struct {
	*hubSide
	mu    sync.Mutex
	devs  []model.Device
	calls []string
	add   rpc.DevicesAddParams
	upd   map[string]any
}

func (m *managedHub) called() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

// connectManaged connects a client of the given access to such a Hub.
func connectManaged(t *testing.T, role string, chans []store.HubChan) (*managedHub, *clientSide, string) {
	t.Helper()
	v := fakes.NewMemVault()
	ck, err := identity.Load(v, identity.ClientKey)
	if err != nil {
		t.Fatal(err)
	}
	pub := ck.Public().(ed25519.PublicKey)
	h := &managedHub{hubSide: newHub(t, pub), devs: []model.Device{{ID: "d1", Name: "NVR", Host: "192.0.2.10", Channels: []model.Channel{{Index: 1, Online: true}}}}}
	id := proto.ID(pub)
	if err := h.st.PutHubClient(t.Context(), store.HubClient{ID: id, Pub: pub, Name: "Laptop", Platform: "desktop", Role: role, Channels: chans, PairedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	handle := func(method string, f func(raw json.RawMessage) (any, error)) {
		h.srv.Handle(method, func(_ context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if method != "devices.list" {
				h.calls = append(h.calls, method)
			}
			return f(raw)
		})
	}
	handle("devices.list", func(json.RawMessage) (any, error) {
		return rpc.DevicesListResult{Devices: slices.Clone(h.devs)}, nil
	})
	handle(rpc.MethodDiscoveryScan, func(json.RawMessage) (any, error) {
		return rpc.DiscoveryScanResult{Found: []model.Found{{Host: "192.0.2.20"}}}, nil
	})
	handle(rpc.MethodDevicesAdd, func(raw json.RawMessage) (any, error) {
		_ = json.Unmarshal(raw, &h.add)
		if h.add.Password == "wrong" {
			return nil, rpc.NewError(rpc.CodeDeviceAuth, "Wrong user name or password")
		}
		d := model.Device{ID: "d2", Name: h.add.Name, Host: h.add.Host, Info: model.DeviceInfo{Serial: "SN"}, Channels: []model.Channel{{Index: 1, Online: true}}}
		h.devs = append(h.devs, d)
		return rpc.DeviceResult{Device: d}, nil
	})
	handle("devices.update", func(raw json.RawMessage) (any, error) {
		h.upd = nil
		_ = json.Unmarshal(raw, &h.upd)
		for i := range h.devs {
			if h.devs[i].ID == h.upd["deviceId"] {
				h.devs[i].Name, _ = h.upd["name"].(string)
				return rpc.DeviceResult{Device: h.devs[i]}, nil
			}
		}
		return nil, rpc.NewError(rpc.CodeNotFound, "Device not found")
	})
	handle(rpc.MethodDevicesRemove, func(raw json.RawMessage) (any, error) {
		var p rpc.DeviceIDParams
		_ = json.Unmarshal(raw, &p)
		h.devs = slices.DeleteFunc(h.devs, func(d model.Device) bool { return d.ID == p.DeviceID })
		return struct{}{}, nil
	})
	cs := newClient(t, h.hubSide, v)
	waitState(t, cs.c, "online", 10*time.Second)
	return h, cs, id
}

func names(t *testing.T, cs *clientSide) []string {
	t.Helper()
	var l rpc.DevicesListResult
	if err := cs.rpc.Call(t.Context(), "devices.list", struct{}{}, &l); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range l.Devices {
		if d.Remote != nil && (d.Host != "" || d.Info.Serial != "") {
			t.Fatalf("address or serial of a Hub device: %+v", d)
		}
		out = append(out, d.ID+" "+d.Name)
	}
	return out
}

func rpcCode(err error) int {
	var re *rpc.Error
	if errors.As(err, &re) {
		return re.Code
	}
	return 0
}

func TestManageHubDevices(t *testing.T) {
	h, cs, _ := connectManaged(t, "owner", nil)
	ctx := t.Context()
	if st := cs.c.Status(); st.Manage != rpc.ManageOK {
		t.Fatalf("status %+v", st)
	}

	var found rpc.DiscoveryScanResult
	if err := cs.rpc.Call(ctx, client.MethodDevicesScan, struct{}{}, &found); err != nil || len(found.Found) != 1 {
		t.Fatalf("scan %v %+v", err, found)
	}

	// The device's own refusal reaches the user as it is.
	bad := rpc.DevicesAddParams{Host: "192.0.2.20", Username: "admin", Password: "wrong"}
	if err := cs.rpc.Call(ctx, client.MethodDevicesAdd, bad, nil); rpcCode(err) != rpc.CodeDeviceAuth {
		t.Fatalf("wrong password: %v", err)
	}

	// Added on the Hub, answered with the local id, and listed at once.
	var r rpc.DeviceResult
	if err := cs.rpc.Call(ctx, client.MethodDevicesAdd, rpc.DevicesAddParams{Host: "192.0.2.20", Username: "admin", Password: "pw", Name: "Gate"}, &r); err != nil {
		t.Fatal(err)
	}
	if h.add.Password != "pw" || r.Device.ID != "r-d2" || r.Device.Remote == nil || r.Device.Remote.HubName != "Nhà" || r.Device.Host != "" || r.Device.Info.Serial != "" {
		t.Fatalf("added %+v, answered %+v", h.add, r.Device)
	}
	if got := names(t, cs); !slices.Equal(got, []string{"abc234 Local camera", "r-d1 NVR", "r-d2 Gate"}) {
		t.Fatalf("after add: %v", got)
	}

	// Edited by its r- id; the Hub sees its own id and only what changed.
	if err := cs.rpc.Call(ctx, "devices.update", map[string]any{"deviceId": "r-d2", "name": "Front gate"}, &r); err != nil || r.Device.ID != "r-d2" || r.Device.Name != "Front gate" {
		t.Fatalf("update %v %+v", err, r.Device)
	}
	if len(h.upd) != 2 || h.upd["deviceId"] != "d2" {
		t.Fatalf("the Hub got %v", h.upd)
	}
	// This computer's groups mean nothing on the Hub.
	if err := cs.rpc.Call(ctx, "devices.update", map[string]any{"deviceId": "r-d2", "groupId": "g1"}, nil); rpcCode(err) != rpc.CodeInvalid {
		t.Fatalf("group: %v", err)
	}

	if err := cs.rpc.Call(ctx, rpc.MethodDevicesRemove, rpc.DeviceIDParams{DeviceID: "r-d1"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := names(t, cs); !slices.Equal(got, []string{"abc234 Local camera", "r-d2 Front gate"}) {
		t.Fatalf("after remove: %v", got)
	}

	// The rest of device management stays local-only.
	if err := cs.rpc.Call(ctx, "ai.settings.set", map[string]any{"deviceId": "r-d2"}, nil); rpcCode(err) != rpc.CodeUnsupported {
		t.Fatalf("ai settings: %v", err)
	}
}

// TestLocalAddStaysLocal: the plain methods never reach the Hub, whatever
// this computer may do there.
func TestLocalAddStaysLocal(t *testing.T) {
	h, cs, _ := connectManaged(t, "owner", nil)
	for _, m := range []string{rpc.MethodDiscoveryScan, rpc.MethodDevicesAdd} {
		if err := cs.rpc.Call(t.Context(), m, struct{}{}, nil); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	for _, m := range []string{"devices.update", rpc.MethodDevicesRemove} {
		if err := cs.rpc.Call(t.Context(), m, rpc.DeviceIDParams{DeviceID: "abc234"}, nil); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	if got := h.called(); len(got) != 0 {
		t.Fatalf("the Hub got %v", got)
	}
}

func TestManageNeedsPermission(t *testing.T) {
	for _, c := range []struct {
		name, role string
		chans      []store.HubChan
		want       string
	}{
		{"viewer", "viewer", nil, rpc.ManageRole},
		{"operator", "operator", nil, rpc.ManageRole},
		{"owner of one camera", "owner", []store.HubChan{{DeviceID: "d1", Channel: 1}}, rpc.ManageCameras},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, cs, _ := connectManaged(t, c.role, c.chans)
			if st := cs.c.Status(); st.Manage != c.want {
				t.Fatalf("manage %q, want %q", st.Manage, c.want)
			}
			for m, p := range map[string]any{
				client.MethodDevicesScan: struct{}{},
				client.MethodDevicesAdd:  rpc.DevicesAddParams{Host: "192.0.2.20", Username: "admin", Password: "pw"},
				"devices.update":         map[string]any{"deviceId": "r-d1", "name": "x"},
				rpc.MethodDevicesRemove:  rpc.DeviceIDParams{DeviceID: "r-d1"},
			} {
				if err := cs.rpc.Call(t.Context(), m, p, nil); rpcCode(err) != rpc.CodeForbidden {
					t.Errorf("%s: %v", m, err)
				}
			}
			if got := h.called(); len(got) != 0 {
				t.Fatalf("the Hub got %v", got)
			}
		})
	}
}

// TestManageFollowsAccess: the owner's change of this computer's role counts
// at once, without connecting again.
func TestManageFollowsAccess(t *testing.T) {
	h, cs, id := connectManaged(t, "owner", nil)
	c, err := h.st.GetHubClient(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	c.Role = "viewer"
	if err := h.st.PutHubClient(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	h.mgr.UpdateClient(c)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		st := cs.c.Status()
		if st.Manage == rpc.ManageRole && st.Role == "viewer" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("status %+v", st)
		}
	}
	if err := cs.rpc.Call(t.Context(), rpc.MethodDevicesRemove, rpc.DeviceIDParams{DeviceID: "r-d1"}, nil); rpcCode(err) != rpc.CodeForbidden {
		t.Fatalf("remove: %v", err)
	}
}
