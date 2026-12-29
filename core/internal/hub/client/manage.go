package client

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/session"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// Finding and adding devices on the Hub have methods of their own: they name
// no device, and a call meant for the Hub must never end up adding the device
// (and its login) to this computer. devices.update and devices.remove go to
// the Hub by the device's r- id.
const (
	MethodDevicesScan = "hub.remote.devices.scan"
	MethodDevicesAdd  = "hub.remote.devices.add"
)

// manageTimeout bounds a call the Hub answers only after asking the device,
// maybe through a vendor cloud. The shell waits 120 s.
const manageTimeout = 110 * time.Second

var (
	errManageRole    = rpc.NewError(rpc.CodeForbidden, "Only an owner of the Hub can manage its devices")
	errManageCameras = rpc.NewError(rpc.CodeForbidden, "This computer sees only some of the Hub's cameras, so it cannot manage its devices")
	errManageVersion = rpc.NewError(rpc.CodeUnsupported, "The Hub runs an older VNVR that cannot do this. Update VNVR on the Hub")
	errManageLate    = rpc.NewError(rpc.CodeUnreachable, "The Hub did not answer in time. Check its devices before trying again")
	errManageLost    = rpc.NewError(rpc.CodeUnreachable, "The connection to the Hub was lost. Check its devices before trying again")
	errManageGroup   = rpc.NewError(rpc.CodeInvalid, "Camera groups are not shared with the Hub")
)

// manageState says whether the Hub that answered h lets this computer manage
// its devices (rpc.RemoteHub.Manage).
func manageState(h proto.HelloResult) string {
	switch {
	case slices.Contains(h.Perms, proto.PermDevices):
		return rpc.ManageOK
	case h.Role != proto.RoleOwner:
		return rpc.ManageRole
	case slices.Contains(h.Caps, proto.CapPhoneCamera):
		// This capability came with PermDevices: the Hub knows the permission
		// and left it out, as it does when the access is limited to some cameras.
		return rpc.ManageCameras
	}
	return rpc.ManageVersion
}

// manager returns the session to manage the Hub's devices with, or why this
// computer may not. The Hub checks again.
func (c *Client) manager() (*session.Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess == nil {
		return nil, errOffline
	}
	switch manageState(c.hello) {
	case rpc.ManageOK:
		return c.sess, nil
	case rpc.ManageRole:
		return nil, errManageRole
	case rpc.ManageCameras:
		return nil, errManageCameras
	}
	return nil, errManageVersion
}

func (c *Client) manageCall(ctx context.Context, s *session.Session, method string, params, out any) error {
	cctx, cancel := context.WithTimeout(ctx, manageTimeout)
	defer cancel()
	err := s.RPC.Call(cctx, method, params, out)
	var re *rpc.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &re):
		return re
	case errors.Is(err, context.DeadlineExceeded):
		return errManageLate // the Hub may have done it all the same
	}
	return errManageLost
}

func (c *Client) devicesScan(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.DiscoveryScanParams
	if len(raw) > 0 {
		if err := rpc.DecodeParams(raw, &p); err != nil {
			return nil, err
		}
	}
	s, err := c.manager()
	if err != nil {
		return nil, err
	}
	var r rpc.DiscoveryScanResult
	if err := c.manageCall(ctx, s, rpc.MethodDiscoveryScan, p, &r); err != nil {
		return nil, err
	}
	if r.Found == nil {
		r.Found = []model.Found{}
	}
	return r, nil
}

func (c *Client) devicesAdd(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.DevicesAddParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.GroupID != "" {
		return nil, errManageGroup
	}
	s, err := c.manager()
	if err != nil {
		return nil, err
	}
	var r rpc.DeviceResult
	if err := c.manageCall(ctx, s, rpc.MethodDevicesAdd, p, &r); err != nil {
		return nil, err
	}
	return c.managed(ctx, x, s, "device.add", r), nil
}

// deviceUpdate and deviceRemove answer devices.update and devices.remove for
// an r- device. id is the device's id on the Hub.
func (c *Client) deviceUpdate(ctx context.Context, x *rpc.Session, id string, params map[string]any) (any, error) {
	if _, ok := params["groupId"]; ok {
		return nil, errManageGroup
	}
	s, err := c.manager()
	if err != nil {
		return nil, err
	}
	params["deviceId"] = id
	var r rpc.DeviceResult
	if err := c.manageCall(ctx, s, "devices.update", params, &r); err != nil {
		return nil, err
	}
	return c.managed(ctx, x, s, "device.edit", r), nil
}

func (c *Client) deviceRemove(ctx context.Context, x *rpc.Session, id string) (any, error) {
	s, err := c.manager()
	if err != nil {
		return nil, err
	}
	name := c.deviceName(Prefix + id)
	if err := c.manageCall(ctx, s, rpc.MethodDevicesRemove, rpc.DeviceIDParams{DeviceID: id}, nil); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.devices = slices.DeleteFunc(slices.Clone(c.devices), func(d model.Device) bool { return d.ID == Prefix+id })
	c.mu.Unlock()
	c.refreshDevices(ctx, s)
	c.audit(ctx, x, "device.remove", name, Prefix+id)
	return struct{}{}, nil
}

// managed finishes an addition or edit: the list is read again, so the UI
// that asks next sees it, and the device is answered with its local id.
func (c *Client) managed(ctx context.Context, x *rpc.Session, s *session.Session, kind string, r rpc.DeviceResult) rpc.DeviceResult {
	c.refreshDevices(ctx, s)
	c.mu.Lock()
	localDevice(&r.Device, c.hubRef(s))
	c.mu.Unlock()
	c.audit(ctx, x, kind, r.Device.Name, r.Device.ID)
	return r
}

func (c *Client) deviceName(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, d := range c.devices {
		if d.ID == id {
			return d.Name
		}
	}
	return id
}

// audit records on this computer what its user did on the Hub; the Hub keeps
// its own entry under this computer's name.
func (c *Client) audit(ctx context.Context, x *rpc.Session, kind, target, id string) {
	if c.o.Audit == nil {
		return
	}
	hub := ""
	if st := c.Status(); st != nil {
		hub = st.Name
	}
	c.o.Audit(ctx, x.Actor(), kind, target, map[string]any{"deviceId": id, "hub": hub})
}

// hubRef names the Hub of s on its devices. c.mu held.
func (c *Client) hubRef(s *session.Session) *model.RemoteRef {
	ref := &model.RemoteRef{HubID: s.Hello.HubID, HubName: s.Hello.HubName}
	if ref.HubName == "" && c.link != nil {
		ref.HubName = c.link.HubName
	}
	return ref
}

// localDevice rewrites a device of the Hub for this computer: the r- id, the
// Hub it is seen through, and no address or serial even if an older Hub sent it.
func localDevice(d *model.Device, ref *model.RemoteRef) {
	d.ID = Prefix + strings.TrimPrefix(d.ID, Prefix)
	d.Host, d.Port, d.RTSPURL = "", 0, ""
	d.CloudSerial, d.Info.Serial = "", ""
	d.Remote = ref
}

// accessChanged takes over the role and permissions the Hub's owner just gave
// this computer (proto.AccessNow).
func (c *Client) accessChanged(s *session.Session, params any) {
	var a proto.AccessNow
	if params == nil || recode(params, &a) != nil || !a.Role.Valid() {
		return // a plain devices.changed
	}
	c.mu.Lock()
	if c.sess != s {
		c.mu.Unlock()
		return
	}
	changed := c.hello.Role != a.Role || !slices.Equal(c.hello.Perms, a.Perms)
	c.hello.Role, c.hello.Perms = a.Role, a.Perms
	c.mu.Unlock()
	if changed {
		c.o.OnChange()
	}
}
