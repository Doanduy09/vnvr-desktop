package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/phonecam"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

// A paired phone used as a camera: package phonecam holds the video, this file
// its place in the device list and which session may send.

var (
	errPhoneAway   = rpc.NewError(rpc.CodeUnreachable, "The phone is not sending. Open VNVR on the phone and turn on its camera there.")
	errPhoneOnly   = rpc.NewError(rpc.CodeForbidden, "Only a paired phone can send its camera")
	errPhoneGone   = rpc.NewError(rpc.CodeNotFound, "This camera was removed from the Hub")
	errPhoneClosed = rpc.NewError(rpc.CodeNotFound, "The camera was closed")
)

type phoneFeeds struct {
	mu   sync.Mutex
	byID map[string]phoneFeed
}

type phoneFeed struct {
	owner  uint64 // session
	f      *phonecam.Feed
	device string
}

func (a *App) phonecamOpen(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PhonecamOpenParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	who := x.Actor()
	if who.Kind != rpc.ActorRemote || who.ID == "" {
		return nil, errPhoneOnly
	}
	if a.d.Phones == nil {
		return nil, errUnsupported
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = who.Name
	}
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return nil, invalid("Invalid name")
	}
	d, isNew, err := a.phoneDevice(ctx, who.ID, name)
	if err != nil {
		return nil, err
	}
	f := a.d.Phones.Open(who.ID, name)
	var rnd [8]byte
	_, _ = rand.Read(rnd[:])
	id := "p" + hex.EncodeToString(rnd[:])
	a.phones.mu.Lock()
	if a.phones.byID == nil {
		a.phones.byID = map[string]phoneFeed{}
	}
	a.phones.byID[id] = phoneFeed{owner: x.ID, f: f, device: d.ID}
	a.phones.mu.Unlock()
	x.OnClose(func() { a.endPhone(id) })
	if isNew {
		a.log.Info("device added", "id", d.ID, "vendor", string(d.Info.Vendor), "channels", 1)
		a.audit(ctx, x, "device.add", d.Name, map[string]any{"deviceId": d.ID, "vendor": string(d.Info.Vendor)})
		a.notify(rpc.NotifyDevicesChanged, nil)
	}
	return rpc.PhonecamOpenResult{CamID: id, DeviceID: d.ID, Name: d.Name}, nil
}

// phoneDevice finds the phone in the device list, or adds it.
func (a *App) phoneDevice(ctx context.Context, client, name string) (*model.Device, bool, error) {
	a.addMu.Lock()
	defer a.addMu.Unlock()
	list, err := a.d.Store.ListDevices(ctx)
	if err != nil {
		return nil, false, err
	}
	for i := range list {
		if list[i].Info.Vendor == model.VendorPhone && list[i].Info.Serial == client {
			return &list[i], false, nil
		}
	}
	d := model.Device{Name: name, Channels: []model.Channel{phonecam.Channel(name, true)},
		Info: model.DeviceInfo{Vendor: model.VendorPhone, Model: name, Serial: client, ChannelCount: 1}}
	for {
		if d.ID, err = newID(); err != nil {
			return nil, false, err
		}
		if _, err := a.d.Store.GetDevice(ctx, d.ID); errors.Is(err, store.ErrNotFound) {
			break
		} else if err != nil {
			return nil, false, err
		}
	}
	if err := a.putCreds(d.ID, model.Credentials{}); err != nil {
		return nil, false, err
	}
	if err := a.d.Store.PutDevice(ctx, d); err != nil {
		_ = a.d.Vault.Delete(vaultKey(d.ID))
		return nil, false, err
	}
	return &d, true, nil
}

func (a *App) phonecamData(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PhonecamDataParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	a.phones.mu.Lock()
	pf, ok := a.phones.byID[p.CamID]
	a.phones.mu.Unlock()
	if !ok || pf.owner != x.ID {
		return nil, errPhoneClosed
	}
	frames := make([]phonecam.Frame, len(p.Frames))
	for i, f := range p.Frames {
		frames[i] = phonecam.Frame{MS: f.T, Data: f.Data}
	}
	wanted, key, err := pf.f.Push(frames)
	switch {
	case errors.Is(err, phonecam.ErrClosed):
		a.endPhone(p.CamID)
		// Removed by someone: the phone must not add itself again.
		if _, err := a.d.Store.GetDevice(ctx, pf.device); errors.Is(err, store.ErrNotFound) {
			return nil, errPhoneGone
		}
		return nil, errPhoneClosed
	case err != nil:
		return nil, invalid("Not H.264 video")
	}
	return rpc.PhonecamDataResult{Wanted: wanted, Key: key}, nil
}

func (a *App) phonecamClose(_ context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.PhonecamCloseParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	a.phones.mu.Lock()
	pf, ok := a.phones.byID[p.CamID]
	a.phones.mu.Unlock()
	if ok && pf.owner == x.ID {
		a.endPhone(p.CamID)
	}
	return struct{}{}, nil
}

func (a *App) endPhone(id string) {
	a.phones.mu.Lock()
	pf, ok := a.phones.byID[id]
	delete(a.phones.byID, id)
	a.phones.mu.Unlock()
	if ok {
		pf.f.Close()
	}
}
