package ai

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
)

func TestChannelModels(t *testing.T) {
	area := func(id string) zone.Zone {
		return zone.Zone{ID: id, Points: []zone.Point{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}}}
	}
	line := zone.Zone{ID: "l", Type: zone.TypeLine, Points: []zone.Point{{X: 0, Y: 0}, {X: 1, Y: 1}}}
	zones := []zone.Zone{area("a"), area("b"), line}
	for _, bad := range [][]ModelUse{
		{{ID: "phone", Zones: []string{"gone"}}},
		{{ID: "phone", Zones: []string{"l"}}}, // a line is not an area
		{{ID: "phone"}, {ID: "phone"}},
		{{ID: "../x"}},
		{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}},
	} {
		cs := ChannelSettings{Zones: zones, Models: bad}
		if err := cs.Normalize(); !errors.Is(err, zone.ErrInvalid) {
			t.Errorf("%+v accepted: %v", bad, err)
		}
	}
	cs := ChannelSettings{Zones: zones, Models: []ModelUse{{ID: "builtin"}, {ID: "phone", Zones: []string{"a"}}, {ID: "cat", Zones: []string{"a", "b"}}}}
	if err := cs.Normalize(); err != nil {
		t.Fatal(err)
	}
	// Without area a, the phone model has nowhere to look: it goes, instead
	// of taking the whole picture.
	b, _ := json.Marshal(PruneModels(cs.Models, zones[1:]))
	if string(b) != `[{"id":"builtin","zones":[]},{"id":"cat","zones":["b"]}]` {
		t.Fatalf("pruned %s", b)
	}
	// A chosen model keeps its camera on when people and vehicles are off.
	off := []string{ModulePerson, ModuleVehicle, ModuleCount, ModuleVisits}
	if _, ok := cs.needed(off); !ok {
		t.Fatal("a camera with its own model must run")
	}
	if _, ok := (ChannelSettings{Models: []ModelUse{{ID: BuiltinModel}}}).needed(off); ok {
		t.Fatal("the built-in model has nothing to do")
	}
}

func TestResolveNeedsRuntime(t *testing.T) {
	m := New(Options{Models: func(context.Context, []ModelUse) ([]proto.ModelUse, bool) { return nil, false }})
	if m.resolve(context.Background(), ChannelSettings{}).runtime || !m.resolve(context.Background(), ChannelSettings{Plates: true}).runtime {
		t.Fatal("only plates need the runtime here")
	}
}

func TestCooldownPerClass(t *testing.T) {
	c := &channelEvents{cooldown: time.Minute, lastStart: map[model.EventKind]time.Time{}}
	now := time.Now()
	if !c.cooled(model.EventOther+" phone", now) || !c.cooled(model.EventOther+" cat", now) || c.cooled(model.EventOther+" cat", now) {
		t.Fatal("each class waits for itself")
	}
}
