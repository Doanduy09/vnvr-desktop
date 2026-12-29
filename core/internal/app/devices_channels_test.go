package app_test

import (
	"slices"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

func TestRecorderChannelsRemoveAndRestore(t *testing.T) {
	e := newEnv(t)
	c := e.connect()
	d := e.addHik(c)

	set := func(p rpc.DevicesChannelsSetParams) (rpc.DeviceResult, error) {
		p.DeviceID = d.ID
		var res rpc.DeviceResult
		err := call(c, rpc.MethodDevicesChannelsSet, p, &res)
		return res, err
	}
	numbers := func(res rpc.DeviceResult) []int {
		var out []int
		for _, ch := range res.Device.Channels {
			out = append(out, ch.Index)
		}
		return out
	}

	all := make([]int, 16)
	for i := range all {
		all[i] = i + 1
	}
	res, err := set(rpc.DevicesChannelsSetParams{Remove: []int{2, 16}})
	if err != nil {
		t.Fatal(err)
	}
	kept := slices.Concat([]int{1}, all[2:15])
	if !slices.Equal(numbers(res), kept) || !slices.Equal(res.Device.Info.Removed, []int{2, 16}) {
		t.Fatalf("removed: %v %v", numbers(res), res.Device.Info.Removed)
	}
	// A removed channel is gone for the rest of the app.
	wantCode(t, call(c, rpc.MethodLiveOpen, rpc.LiveOpenParams{DeviceID: d.ID, Channel: 2, Stream: model.StreamSub}, nil), rpc.CodeNotFound)

	// What the recorder still reports for a removed camera is dropped.
	now := time.Now().UTC()
	for _, ch := range []int{2, 3} {
		e.app.DeviceEvent(d.ID, model.Event{Channel: ch, Kind: model.EventKind("motion"), Start: now})
	}
	var events rpc.EventsListResult
	if err := call(c, rpc.MethodEventsList, rpc.EventsListParams{DeviceID: d.ID, From: now.Add(-time.Hour), To: now.Add(time.Hour)}, &events); err != nil {
		t.Fatal(err)
	}
	seen := map[int]bool{}
	for _, ev := range events.Events {
		seen[ev.Channel] = true
	}
	if seen[2] || !seen[3] {
		t.Fatalf("events kept for channels %v", seen)
	}

	// Reading the device again leaves them out.
	var again rpc.DeviceResult
	if err := call(c, rpc.MethodDevicesRefresh, rpc.DeviceIDParams{DeviceID: d.ID}, &again); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(numbers(again), kept) || !slices.Equal(again.Device.Info.Removed, []int{2, 16}) {
		t.Fatalf("after refresh: %v %v", numbers(again), again.Device.Info.Removed)
	}

	// Nothing to do, both at once, a channel that is not there, and a list
	// that would leave one camera are refused and change nothing.
	_, err = set(rpc.DevicesChannelsSetParams{})
	wantCode(t, err, rpc.CodeInvalid)
	_, err = set(rpc.DevicesChannelsSetParams{Remove: []int{3}, Restore: true})
	wantCode(t, err, rpc.CodeInvalid)
	_, err = set(rpc.DevicesChannelsSetParams{Remove: []int{3, 2}})
	wantCode(t, err, rpc.CodeNotFound)
	_, err = set(rpc.DevicesChannelsSetParams{Remove: kept[1:]})
	wantCode(t, err, rpc.CodeInvalid)

	res, err = set(rpc.DevicesChannelsSetParams{Restore: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(numbers(res), all) || res.Device.Info.Removed != nil {
		t.Fatalf("restored: %v %v", numbers(res), res.Device.Info.Removed)
	}
}
