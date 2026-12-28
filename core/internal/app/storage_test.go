package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/audit"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/pictures"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// storage asks until nothing runs any more.
func (e *env) storage(c *rpc.Client, refresh bool) rpc.StorageInfo {
	e.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		var s rpc.StorageInfo
		if err := call(c, rpc.MethodStorageGet, rpc.StorageGetParams{Refresh: refresh}, &s); err != nil {
			e.t.Fatal(err)
		}
		refresh = false
		if !s.Measuring && s.Clearing == nil && !s.MeasuredAt.IsZero() {
			return s
		}
	}
	e.t.Fatal("still measuring")
	return rpc.StorageInfo{}
}

func TestStorage(t *testing.T) {
	e := newEnv(t)
	c := e.connect()
	wantCode(t, call(c, rpc.MethodStorageGet, nil, nil), rpc.CodeUnsupported)
	wantCode(t, call(c, rpc.MethodStoragePicturesClear, rpc.StoragePicturesClearParams{Kinds: []pictures.Kind{pictures.Events}, Before: time.Now()}, nil), rpc.CodeUnsupported)

	dir := e.cfg.DataDir
	st := e.store
	e.app.SetPictures(&pictures.Store{DB: st.DB(), EventDir: filepath.Join(dir, "events")})
	d := e.addHik(c)
	ev, err := e.store.PutEvent(context.Background(), model.Event{DeviceID: d.ID, Channel: 1, Kind: model.EventMotion, Start: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetEventSnapshot(context.Background(), ev.ID); err != nil {
		t.Fatal(err)
	}
	for p, n := range map[string]int{"events/1.jpg": 1000, "media/clip.mp4": 70, "media/a/b.jpg": 7, "media/notes.txt": 5, "media/Recordings/x.mp4": 900} {
		f := filepath.Join(dir, p)
		_ = os.MkdirAll(filepath.Dir(f), 0o700)
		if err := os.WriteFile(f, make([]byte, n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB().Exec(`INSERT INTO recordings (device_id, channel, stream, path, start_ms, end_ms, size, trigger_kind) VALUES
		('d', 1, 'main', 'a', 1, 2, 500, 'continuous'), ('d', 1, 'main', 'b', 1, 2, 30, 'event')`); err != nil {
		t.Fatal(err)
	}

	s := e.storage(c, false)
	if s.Pictures[0].Kind != pictures.Events || s.Pictures[0].Total != (pictures.Total{Count: 1, Bytes: 1000}) {
		t.Errorf("pictures %+v", s.Pictures)
	}
	if len(s.Recordings) != 2 || s.Recordings[0].Bytes != 500 || s.Recordings[1].Bytes != 30 {
		t.Errorf("recordings %+v", s.Recordings)
	}
	if s.Saved != (pictures.Total{Count: 2, Bytes: 77}) || s.Disk.Total == 0 || s.RecordingDisk != nil {
		t.Errorf("saved %+v disk %+v", s.Saved, s.Disk)
	}

	// Refused: nothing named, not a kind, a time to come.
	for _, p := range []rpc.StoragePicturesClearParams{{Before: time.Now()}, {Kinds: []pictures.Kind{"recordings"}, Before: time.Now()},
		{Kinds: []pictures.Kind{pictures.Events}}, {Kinds: []pictures.Kind{pictures.Events}, Before: time.Now().Add(time.Hour)}} {
		wantCode(t, call(c, rpc.MethodStoragePicturesClear, p, nil), rpc.CodeInvalid)
	}

	if err := call(c, rpc.MethodStoragePicturesClear, rpc.StoragePicturesClearParams{Kinds: []pictures.Kind{pictures.Events, pictures.Events}, Before: time.Now()}, nil); err != nil {
		t.Fatal(err)
	}
	s = e.storage(c, false)
	if s.Pictures[0].Count != 0 || s.Cleared == nil || s.Cleared.Count != 1 || s.Cleared.Bytes != 1000 || s.Cleared.Error != "" || len(s.Cleared.Kinds) != 1 {
		t.Errorf("after: %+v %+v", s.Pictures[0], s.Cleared)
	}
	if s.Saved.Count != 2 || s.Recordings[0].Bytes != 500 {
		t.Error("clearing pictures touched something else")
	}
	// The event stays, without a picture.
	got, err := e.store.GetEvent(context.Background(), ev.ID)
	if err != nil || got.Snapshot {
		t.Errorf("event %+v %v", got, err)
	}
	wantCode(t, call(c, rpc.MethodEventsSnapshot, rpc.EventsSnapshotParams{ID: ev.ID}, nil), rpc.CodeNotFound)

	var log audit.ListResult
	if err := call(c, audit.MethodList, audit.Query{Kinds: []string{audit.KindPicturesClear}}, &log); err != nil {
		t.Fatal(err)
	}
	if len(log.Entries) != 1 || log.Entries[0].Actor.Kind != rpc.ActorLocal || log.Entries[0].Detail["count"] != float64(1) || log.Entries[0].Detail["bytes"] != float64(1000) {
		t.Errorf("audit %+v", log.Entries)
	}
}
