package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/zone"
)

// MaxModels is the most detectors one channel may run side by side.
const MaxModels = 4

// ModelUse is a detector a channel uses: its id in the registry and the areas
// (ids of ChannelSettings.Zones) it works in; no areas: the whole picture.
type ModelUse struct {
	ID    string   `json:"id"`
	Zones []string `json:"zones"`
}

// BuiltinModel is the id of the model that ships with VNVR.
const BuiltinModel = "builtin"

var modelRE = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// normalizeModels checks uses against the channel's zones. nil means the
// computer's default detector.
func normalizeModels(uses []ModelUse, zones []zone.Zone) ([]ModelUse, error) {
	if len(uses) == 0 {
		return nil, nil
	}
	if len(uses) > MaxModels {
		return nil, fmt.Errorf("%w: at most %d models", zone.ErrInvalid, MaxModels)
	}
	areas := zone.Areas(zones)
	out := make([]ModelUse, 0, len(uses))
	for _, u := range uses {
		if !modelRE.MatchString(u.ID) || slices.ContainsFunc(out, func(x ModelUse) bool { return x.ID == u.ID }) {
			return nil, fmt.Errorf("%w: model %q", zone.ErrInvalid, u.ID)
		}
		ids := []string{}
		for _, id := range u.Zones {
			if !slices.ContainsFunc(areas, func(z zone.Zone) bool { return z.ID == id }) {
				return nil, fmt.Errorf("%w: model zone %q", zone.ErrInvalid, id)
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		out = append(out, ModelUse{ID: u.ID, Zones: ids})
	}
	return out, nil
}

// PruneModels forgets areas that are gone. A model that worked only in those
// is dropped: it must not start looking at the whole picture by itself.
func PruneModels(uses []ModelUse, zones []zone.Zone) []ModelUse {
	var out []ModelUse
	for _, u := range uses {
		kept := []string{}
		for _, id := range u.Zones {
			if slices.ContainsFunc(zone.Areas(zones), func(z zone.Zone) bool { return z.ID == id }) {
				kept = append(kept, id)
			}
		}
		if len(u.Zones) > 0 && len(kept) == 0 {
			continue
		}
		out = append(out, ModelUse{ID: u.ID, Zones: kept})
	}
	return out
}

// resolved is what a channel's session asks the sidecar for.
type resolved struct {
	uses    []proto.ModelUse
	runtime bool // needs ONNX Runtime and the AI files
}

func (m *Manager) resolve(ctx context.Context, cs ChannelSettings) resolved {
	r := resolved{runtime: true}
	if m.o.Models != nil {
		r.uses, r.runtime = m.o.Models(ctx, cs.Models)
	}
	r.runtime = r.runtime || cs.Plates || cs.People
	return r
}

func (r resolved) same(o resolved) bool {
	a, _ := json.Marshal(r.uses)
	b, _ := json.Marshal(o.uses)
	return string(a) == string(b) && r.runtime == o.runtime
}

// needsRuntime reports whether anything analysed now needs ONNX Runtime.
func (m *Manager) needsRuntime() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.scans > 0 || len(m.feeders) == 0 {
		return true
	}
	for _, f := range m.feeders {
		if f.res.runtime {
			return true
		}
	}
	return false
}

// runsOn notes where detection runs, from a ready or stats line. A channel
// without the built-in model only says it per model.
func (s *Status) runsOn(msg proto.Message) {
	if msg.Provider != "" {
		s.Provider, s.Model = msg.Provider, msg.Model
		return
	}
	for _, x := range msg.Models {
		if x.Provider != "" && (s.Provider == "" || s.Provider == "http" && x.Provider != "http") {
			s.Provider = x.Provider
		}
	}
}
