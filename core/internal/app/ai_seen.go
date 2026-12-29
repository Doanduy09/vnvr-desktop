package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/gate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/plate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/stats"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// What the cameras saw last (ai.seen.recent): each finished track with its
// plate, the vehicle or person it is, and the rules it broke.

// maxSeenPeople bounds the recognised people remembered.
const maxSeenPeople = 500

type seenTrack struct {
	device  string
	channel int
	key     uint64
}

// seenPeople ties the people recognised to their tracks, and then to the
// objects those become. In memory only; the zero value is ready.
type seenPeople struct {
	tracks  map[seenTrack]model.PersonRef
	order   []seenTrack // of tracks, oldest first
	objects map[int64]model.PersonRef
	ids     []int64 // of objects, oldest first
}

// recognised remembers who a track still in view is.
func (h *peopleHost) recognised(deviceID string, channel int, key uint64, p model.PersonRef) {
	if key == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	s := &h.seen
	if s.tracks == nil {
		s.tracks, s.objects = map[seenTrack]model.PersonRef{}, map[int64]model.PersonRef{}
	}
	k := seenTrack{deviceID, channel, key}
	if _, ok := s.tracks[k]; !ok {
		s.order = append(s.order, k)
	}
	s.tracks[k] = p
	if len(s.order) > maxSeenPeople {
		delete(s.tracks, s.order[0])
		s.order = s.order[1:]
	}
}

// ended moves a finished track's person to its object.
func (h *peopleHost) ended(k seenTrack, objectID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := &h.seen
	p, ok := s.tracks[k]
	if !ok {
		return
	}
	delete(s.tracks, k) // its place in order goes with the oldest
	s.objects[objectID] = p
	s.ids = append(s.ids, objectID)
	if len(s.ids) > maxSeenPeople {
		delete(s.objects, s.ids[0])
		s.ids = s.ids[1:]
	}
}

// peopleOf returns who these objects are, with the names they have now;
// somebody no longer enrolled is left out.
func (h *peopleHost) peopleOf(ctx context.Context, ids []int64) map[int64]model.PersonRef {
	out := map[int64]model.PersonRef{}
	h.mu.Lock()
	for _, id := range ids {
		if p, ok := h.seen.objects[id]; ok {
			out[id] = p
		}
	}
	h.mu.Unlock()
	if len(out) == 0 {
		return out
	}
	names, err := h.store.Names(ctx)
	for id, p := range out {
		if n, ok := names[p.ID]; ok && err == nil {
			p.Name = n
			out[id] = p
		} else {
			delete(out, id)
		}
	}
	return out
}

// seenObject announces a stored object.
func (a *App) seenObject(deviceID string, channel int, key uint64, id int64) {
	if h := a.people.Load(); h != nil {
		h.ended(seenTrack{deviceID, channel, key}, id)
	}
	a.notify(rpc.NotifyAISeen, rpc.AISeenNotice{DeviceID: deviceID, Channel: channel})
}

// maxSeenText bounds the text looked for; maxSeenPlates the plates a known
// vehicle's name stands for.
const (
	maxSeenText   = 40
	maxSeenPlates = 500
)

// seenMatch is what a text typed in the list's search box may mean.
func (a *App) seenMatch(ctx context.Context, text string) *stats.Match {
	m := &stats.Match{Plate: plate.Normalize(text)}
	low := strings.ToLower(text)
	if gs := a.gates.Load(); gs != nil {
		vs, err := gs.Vehicles(ctx, "")
		if err != nil {
			a.log.Warn("ai: vehicles not read", "err", err)
		}
		for _, v := range vs {
			if len(m.Plates) < maxSeenPlates && strings.Contains(strings.ToLower(v.Name+" "+v.Group), low) {
				m.Plates = append(m.Plates, v.Plate)
			}
		}
	}
	if h := a.people.Load(); h != nil {
		h.mu.Lock()
		ids := append([]int64(nil), h.seen.ids...)
		h.mu.Unlock()
		for id, p := range h.peopleOf(ctx, ids) {
			if strings.Contains(strings.ToLower(p.Name), low) {
				m.Objects = append(m.Objects, id)
			}
		}
	}
	return m
}

// maxScenes bounds the whole views remembered, about 100 kB each.
const maxScenes = 200

type scene struct {
	device  string
	channel int
	jpeg    []byte
	box     []float64
}

// seenScenes are the whole views of the camera the last objects were seen best
// in. In memory only: kept for every object they would fill the disk. The zero
// value is ready.
type seenScenes struct {
	mu  sync.Mutex
	all map[int64]scene
	ids []int64 // oldest first
}

func (s *seenScenes) put(id int64, deviceID string, channel int, msg proto.Message) {
	if len(msg.Scene) == 0 || len(msg.SceneBox) != 4 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.all == nil {
		s.all = map[int64]scene{}
	}
	s.all[id] = scene{deviceID, channel, msg.Scene, msg.SceneBox}
	if s.ids = append(s.ids, id); len(s.ids) > maxScenes {
		delete(s.all, s.ids[0])
		s.ids = s.ids[1:]
	}
}

// forget drops them all: the user deleted pictures.
func (s *seenScenes) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all, s.ids = nil, nil
}

func (a *App) aiSeenScene(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AISeenSceneParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	a.scenes.mu.Lock()
	s, ok := a.scenes.all[p.ID]
	a.scenes.mu.Unlock()
	if !ok {
		return nil, rpc.NewError(rpc.CodeNotFound, "Picture not found")
	}
	// Not of a camera removed since.
	if err := a.checkChannels(ctx, []stats.Channel{{DeviceID: s.device, Channel: s.channel}}); err != nil {
		return nil, err
	}
	return rpc.AISeenSceneResult{Mime: "image/jpeg", Data: s.jpeg, Box: s.box}, nil
}

func (a *App) aiSeenRecent(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	st := a.stats.Load()
	if st == nil {
		return nil, errNoStats
	}
	var p rpc.AISeenRecentParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	q := stats.RecentQuery{Before: p.Before, Limit: p.Limit}
	for _, c := range p.Channels {
		q.Channels = append(q.Channels, stats.Channel{DeviceID: c.DeviceID, Channel: c.Channel})
	}
	q.From, q.To, q.Kinds, q.Classes, q.Violations, q.Object = p.From, p.To, p.Kinds, p.Classes, p.Violations, p.Object
	if p.Text = strings.TrimSpace(p.Text); utf8.RuneCountInString(p.Text) > maxSeenText {
		return nil, invalid("Invalid parameters")
	} else if p.Text != "" {
		q.Match = a.seenMatch(ctx, p.Text)
	}
	list, err := st.Recent(ctx, q)
	if errors.Is(err, stats.ErrInvalid) {
		return nil, invalid("Invalid parameters")
	}
	if err != nil {
		return nil, mapErr(err)
	}
	if q.Limit == 0 {
		q.Limit = stats.MaxRecent
	}
	res := rpc.AISeenRecentResult{Seen: make([]rpc.AISeenItem, len(list)), More: len(list) == q.Limit}
	ids := make([]int64, len(list))
	for i, o := range list {
		res.Seen[i].RecentObject, ids[i] = o, o.ID
	}
	// What is missing below (a module is off, a table cannot be read) only
	// leaves its part out: the list itself stands.
	if ps := a.plates.Load(); ps != nil {
		hits, err := ps.OfObjects(ctx, ids, a.plateClasses(ctx))
		if err != nil {
			a.log.Warn("ai: plates of objects not read", "err", err)
		}
		var known []gate.Vehicle
		if gs := a.gates.Load(); gs != nil && len(hits) > 0 {
			if known, err = gs.Vehicles(ctx, ""); err != nil {
				a.log.Warn("ai: vehicles not read", "err", err)
			}
		}
		for i, id := range ids {
			h, ok := hits[id]
			if !ok {
				continue
			}
			res.Seen[i].Plate = &h
			if h.Plate == "" {
				continue
			}
			if v := gate.Find(known, h.Plate); v != nil {
				res.Seen[i].Vehicle = &rpc.AISeenVehicle{ID: v.ID, Name: v.Name, Group: v.Group, Note: v.Note}
			}
		}
	}
	if vs := a.violations.Load(); vs != nil {
		by, err := vs.OfObjects(ctx, ids)
		if err != nil {
			a.log.Warn("ai: violations of objects not read", "err", err)
		}
		for i, id := range ids {
			res.Seen[i].Violations = by[id]
		}
	}
	if h := a.people.Load(); h != nil {
		who := h.peopleOf(ctx, ids)
		for i, id := range ids {
			if w, ok := who[id]; ok {
				res.Seen[i].Person = &w
			}
		}
	}
	return res, nil
}
