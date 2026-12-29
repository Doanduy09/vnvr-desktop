package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/gate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/people"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/plate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/stats"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/violations"
	"github.com/vnvr-app/vnvr-desktop/core/internal/app"
	"github.com/vnvr-app/vnvr-desktop/core/internal/fakes"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// Every finished track is announced and listed with its plate, the vehicle or
// person it is, the lines it crossed and the rules it broke.
func TestAISeenRecent(t *testing.T) {
	e := newEnv(t, func(d *app.Deps) {
		d.Drivers = fakes.NewRegistry(&fakes.Driver{VendorName: model.VendorDahua, Username: "admin", Password: password})
	})
	c := e.connect()
	wantCode(t, call(c, rpc.MethodAISeenRecent, rpc.AISeenRecentParams{}, nil), rpc.CodeUnsupported)
	db, ctx := e.store.DB(), context.Background()
	e.app.SetStats(&stats.Store{DB: db, ThumbDir: t.TempDir()})
	e.app.SetPlates(&plate.Store{DB: db, Dir: t.TempDir()})
	gates, vs, ps := &gate.Store{DB: db}, &violations.Store{DB: db}, &people.Store{DB: db, Vault: e.vault}
	e.app.SetGates(gates)
	e.app.SetViolations(vs)
	e.app.SetPeople(ps, nil)

	var dev rpc.DeviceResult
	if err := call(c, rpc.MethodDevicesAdd, rpc.DevicesAddParams{Host: "192.168.1.108", Vendor: model.VendorDahua, Username: "admin", Password: password}, &dev); err != nil {
		t.Fatal(err)
	}
	id := dev.Device.ID
	if _, _, err := gates.PutVehicles(ctx, []gate.Vehicle{{Plate: "30E23510", Name: "Van 1", Group: "Company"}}); err != nil {
		t.Fatal(err)
	}
	who, err := ps.Add(ctx, "An", true)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
	if _, err := vs.Record(ctx, violations.FromMessage(id, 1, proto.Message{Type: proto.TypeViolation, Rule: "r", RuleType: "wrong_way", Key: 7, Class: "car",
		Start: at, At: at.Add(time.Second)}), nil); err != nil {
		t.Fatal(err)
	}
	e.app.RecordObject(id, 1, proto.Message{Type: proto.TypeObject, Key: 7, Kind: "vehicle", Class: "car", Start: at, End: at.Add(3 * time.Second), Dir: proto.DirIn,
		Crossings: []proto.Crossing{{Line: "l1", Dir: proto.DirIn, At: at.Add(time.Second)}}, JPEG: []byte("thumb"), Scene: []byte("scene"), SceneBox: []float64{0.1, 0.2, 0.3, 0.4},
		Plate: "30E23510", PlateConfidence: "high", PlateScore: 0.9, PlateLooks: 4, PlateJPEG: []byte("plate")})
	e.app.RecordPerson(id, 1, proto.Message{Type: proto.TypePerson, Key: 8, Person: who.ID, Confidence: "sure", Score: 0.8, At: at})
	e.app.RecordObject(id, 1, proto.Message{Type: proto.TypeObject, Key: 8, Kind: "person", Class: "person", Start: at.Add(-time.Second), End: at, Dir: proto.DirPass})
	e.app.RecordObject(id, 2, proto.Message{Type: proto.TypeObject, Key: 9, Kind: "person", Class: "person", Start: at, End: at, Dir: proto.DirPass})

	list := func(p rpc.AISeenRecentParams) rpc.AISeenRecentResult {
		t.Helper()
		p.Channels = []rpc.AISearchChannel{{DeviceID: id, Channel: 1}}
		var r rpc.AISeenRecentResult
		if err := call(c, rpc.MethodAISeenRecent, p, &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := list(rpc.AISeenRecentParams{})
	if len(r.Seen) != 2 || r.More {
		t.Fatalf("want the 2 of camera 1, got %+v", r)
	}
	man, car := r.Seen[0], r.Seen[1] // by when they left
	if man.Person == nil || man.Person.Name != "An" || man.Plate != nil || man.Vehicle != nil {
		t.Errorf("person: %+v", man)
	}
	if car.Plate == nil || car.Plate.Display != "30E-235.10" || string(car.Plate.PlateJPEG) != "plate" || string(car.Thumb) != "thumb" ||
		car.Vehicle == nil || car.Vehicle.Name != "Van 1" || car.Person != nil {
		t.Errorf("car: %+v", car)
	}
	if len(car.Crossings) != 1 || car.Crossings[0].Line != "l1" || len(car.Violations) != 1 || car.Violations[0].RuleType != "wrong_way" {
		t.Errorf("car marks: %+v %+v", car.Crossings, car.Violations)
	}
	if r := list(rpc.AISeenRecentParams{Limit: 1}); len(r.Seen) != 1 || !r.More {
		t.Errorf("first page: %+v", r)
	}
	if r := list(rpc.AISeenRecentParams{Before: man.ID}); len(r.Seen) != 1 || r.Seen[0].ID != car.ID {
		t.Errorf("second page: %+v", r)
	}
	// Its own whole view, not that of whatever else was in the same event.
	var pic rpc.AISeenSceneResult
	if err := call(c, rpc.MethodAISeenScene, rpc.AISeenSceneParams{ID: car.ID}, &pic); err != nil || string(pic.Data) != "scene" || len(pic.Box) != 4 {
		t.Errorf("scene: %+v %v", pic, err)
	}
	wantCode(t, call(c, rpc.MethodAISeenScene, rpc.AISeenSceneParams{ID: man.ID}, nil), rpc.CodeNotFound)
	// Narrowed down, over everything stored.
	for name, f := range map[string]struct {
		p    rpc.AISeenRecentParams
		want []int64
	}{
		"part of a plate": {rpc.AISeenRecentParams{Text: "235.1"}, []int64{car.ID}},
		"vehicle's name":  {rpc.AISeenRecentParams{Text: "van"}, []int64{car.ID}},
		"person's name":   {rpc.AISeenRecentParams{Text: "an"}, []int64{man.ID, car.ID}}, // and "Van", "Company"
		"nothing":         {rpc.AISeenRecentParams{Text: "%"}, nil},
		"kind":            {rpc.AISeenRecentParams{Kinds: []string{"person"}}, []int64{man.ID}},
		"class":           {rpc.AISeenRecentParams{Classes: []string{"car", "bus"}}, []int64{car.ID}},
		"violations":      {rpc.AISeenRecentParams{Violations: true}, []int64{car.ID}},
		"object":          {rpc.AISeenRecentParams{Object: car.ID}, []int64{car.ID}},
		"from":            {rpc.AISeenRecentParams{From: at}, []int64{car.ID}},
		"to":              {rpc.AISeenRecentParams{To: at}, []int64{man.ID}},
	} {
		var got []int64
		for _, s := range list(f.p).Seen {
			got = append(got, s.ID)
		}
		if !slices.Equal(got, f.want) {
			t.Errorf("%s: %v, want %v", name, got, f.want)
		}
	}
	// Somebody forgotten is not named any more.
	if err := ps.Remove(ctx, who.ID); err != nil {
		t.Fatal(err)
	}
	if r := list(rpc.AISeenRecentParams{}); r.Seen[0].Person != nil {
		t.Error("a removed person is still named")
	}
	wantCode(t, call(c, rpc.MethodAISeenRecent, rpc.AISeenRecentParams{}, nil), rpc.CodeInvalid)

	told := 0
	for deadline := time.After(3 * time.Second); told < 3; {
		select {
		case n := <-c.Notifications:
			if n.Method == rpc.NotifyAISeen {
				told++
			}
		case <-deadline:
			t.Fatalf("%d of 3 notices", told)
		}
	}
}
