package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/acl"
	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/phonecam"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/webcam"
)

type withPhones struct {
	app.Registry
	d phonecam.Driver
}

func (r withPhones) Get(v model.Vendor) (drivers.Driver, bool) {
	if v == model.VendorPhone {
		return r.d, true
	}
	return r.Registry.Get(v)
}

// phone is a paired phone's session with this Hub, guarded as the real one.
func (e *env) phone(id string, role proto.Role) (*rpc.Client, net.Conn) {
	a, b := net.Pipe()
	g := acl.Grant{Role: role}
	go e.srv.ServeConn(a, rpc.ConnOptions{
		Hello: func(json.RawMessage) (any, error) { return struct{}{}, nil },
		Guard: func(m string, p json.RawMessage) error {
			if g.Check(m, p) != nil {
				return rpc.NewError(rpc.CodeForbidden, "Forbidden")
			}
			return nil
		},
	}, func(x *rpc.Session) { x.SetActor(rpc.Actor{Kind: rpc.ActorRemote, ID: id, Name: "Phone " + id}) })
	c := rpc.NewClient(b, e.wire)
	e.t.Cleanup(func() { c.Close() })
	if err := call(c, rpc.MethodHello, struct{}{}, nil); err != nil {
		e.t.Fatal(err)
	}
	return c, b
}

var keyPicture = append([]byte{0, 0, 0, 1, 0x67, 1, 0, 0, 0, 1, 0x68, 2, 0, 0, 0, 1, 0x65}, bytes.Repeat([]byte{7}, 60_000)...)

func TestPhoneCamera(t *testing.T) {
	phones, err := phonecam.New(webcam.Options{Idle: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(phones.Close)
	e := newEnv(t, func(d *app.Deps) {
		d.Phones, d.Drivers = phones, withPhones{d.Drivers, phonecam.Driver{P: phones}}
	})
	hub := e.connect()

	// Who may not: the computer itself, and a phone that only watches.
	if err := call(hub, rpc.MethodPhonecamOpen, rpc.PhonecamOpenParams{Name: "x"}, nil); err == nil {
		t.Fatal("the computer opened a phone's camera")
	}
	viewer, _ := e.phone("viewer", proto.RoleViewer)
	if err := call(viewer, rpc.MethodPhonecamOpen, rpc.PhonecamOpenParams{Name: "x"}, nil); err == nil {
		t.Fatal("a viewer added a camera")
	}

	ph, _ := e.phone("p1", proto.RoleOwner)
	var cam rpc.PhonecamOpenResult
	if err := call(ph, rpc.MethodPhonecamOpen, rpc.PhonecamOpenParams{Name: "Baby room"}, &cam); err != nil {
		t.Fatal(err)
	}
	var l rpc.DevicesListResult
	if err := call(hub, rpc.MethodDevicesList, struct{}{}, &l); err != nil || len(l.Devices) != 1 {
		t.Fatalf("%v %+v", err, l)
	}
	d := l.Devices[0]
	if d.ID != cam.DeviceID || d.Name != "Baby room" || d.Info.Vendor != model.VendorPhone || len(d.Channels) != 1 {
		t.Fatalf("%+v", d)
	}
	var res rpc.PhonecamDataResult
	if err := call(ph, rpc.MethodPhonecamData, rpc.PhonecamDataParams{CamID: cam.CamID}, &res); err != nil || res.Wanted {
		t.Fatalf("%v %+v", err, res)
	}

	// Someone watches: the phone is asked for pictures and they arrive.
	src, err := phonecam.Driver{P: phones}.LiveSource(drivers.Target{Attached: "p1"}, 1, model.StreamMain)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 1)
	go func() {
		r, err := http.Get(src)
		if err != nil {
			got <- nil
			return
		}
		defer r.Body.Close()
		b := make([]byte, 188*300)
		_, _ = io.ReadFull(r.Body, b)
		got <- b
	}()
	for i := 0; ; i++ {
		p := rpc.PhonecamDataParams{CamID: cam.CamID}
		if res.Wanted {
			p.Frames = []rpc.PhonecamFrame{{T: int64(i * 33), Data: keyPicture}}
		}
		if err := call(ph, rpc.MethodPhonecamData, p, &res); err != nil {
			t.Fatal(err)
		}
		select {
		case b := <-got:
			if !bytes.Contains(b, []byte{0, 0, 0, 1, 0x67}) {
				t.Fatal("no picture")
			}
		default:
			if i > 1000 {
				t.Fatal("the watcher got nothing")
			}
			time.Sleep(5 * time.Millisecond)
			continue
		}
		break
	}

	// Another phone cannot send in its place.
	other, _ := e.phone("p2", proto.RoleOwner)
	if err := call(other, rpc.MethodPhonecamData, rpc.PhonecamDataParams{CamID: cam.CamID}, nil); err == nil {
		t.Fatal("another phone sent into this camera")
	}
	// The same phone again is the same camera.
	ph2, conn := e.phone("p1", proto.RoleOwner)
	var again rpc.PhonecamOpenResult
	if err := call(ph2, rpc.MethodPhonecamOpen, rpc.PhonecamOpenParams{Name: "Other name"}, &again); err != nil || again.DeviceID != cam.DeviceID || again.Name != "Baby room" {
		t.Fatalf("%v %+v", err, again)
	}
	if err := call(ph, rpc.MethodPhonecamData, rpc.PhonecamDataParams{CamID: cam.CamID}, nil); err == nil {
		t.Fatal("the old session still sends")
	}
	conn.Close()
	for end := time.Now().Add(3 * time.Second); phones.Sending("p1"); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the phone left and its camera is still open")
		}
	}
	err = call(hub, rpc.MethodDevicesRefresh, rpc.DeviceIDParams{DeviceID: d.ID}, nil)
	if err == nil || !strings.Contains(err.Error(), "phone is not sending") {
		t.Fatalf("refresh: %v", err)
	}
	if err := call(hub, rpc.MethodDevicesAdd, rpc.DevicesAddParams{Vendor: model.VendorPhone, Serial: "p9"}, nil); err == nil {
		t.Fatal("a phone was added by hand")
	}
	// Removed on the Hub while it sends: the phone is told.
	ph3, _ := e.phone("p1", proto.RoleOwner)
	if err := call(ph3, rpc.MethodPhonecamOpen, rpc.PhonecamOpenParams{}, &again); err != nil {
		t.Fatal(err)
	}
	if err := call(hub, rpc.MethodDevicesRemove, rpc.DeviceIDParams{DeviceID: d.ID}, nil); err != nil {
		t.Fatal(err)
	}
	if err := call(ph3, rpc.MethodPhonecamData, rpc.PhonecamDataParams{CamID: again.CamID}, nil); err == nil || !strings.Contains(err.Error(), "removed") {
		t.Fatalf("a removed phone still sends: %v", err)
	}
	if l, _ := e.store.ListDevices(context.Background()); len(l) != 0 {
		t.Fatal("still listed")
	}
}
