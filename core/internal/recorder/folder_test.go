package recorder

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

// put adds an indexed file of the given age to the folder dir.
func (e *env) put(t *testing.T, dir string, age time.Duration) store.Recording {
	t.Helper()
	p := filepath.Join(dir, "d1", "01", "2026-12-01", age.String()+".mp4")
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("data"), 0o640); err != nil {
		t.Fatal(err)
	}
	r := store.Recording{DeviceID: "d1", Channel: 1, Stream: "main", Path: p, Start: e.clock.now().Add(-age), End: e.clock.now().Add(-age + time.Minute), Size: 4}
	var err error
	if r.ID, err = e.st.AddRecording(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *env) indexed(id int64) bool {
	_, err := e.st.GetRecording(context.Background(), id)
	return err == nil
}

// nas moves recordings to a folder that disconnect takes away the way an
// unmounted drive does: its mount point stays, empty.
func (e *env) nas(t *testing.T, c Config) (dir string, disconnect, connect func()) {
	t.Helper()
	tmp := t.TempDir()
	dir = filepath.Join(tmp, "nas")
	c.Dir, c.Enabled = dir, true
	if err := e.m.SetConfig(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(tmp, "away")
	move := func(from, to string) {
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	return dir, func() {
			move(dir, away)
			if err := os.Mkdir(dir, 0o750); err != nil {
				t.Fatal(err)
			}
		}, func() {
			if err := os.Remove(dir); err != nil {
				t.Fatal("something was written to the empty mount point: ", err)
			}
			move(away, dir)
		}
}

func TestADisconnectedFolderLosesNoRecording(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dir, disconnect, connect := e.nas(t, Config{RetentionDays: 3})
	old := e.put(t, dir, 10*24*time.Hour)
	recent := e.put(t, dir, time.Hour)
	disconnect()
	// What runs at start, and then every minute.
	e.m.cleanMissing(ctx)
	e.m.janitor(ctx)
	if !e.indexed(old.ID) || !e.indexed(recent.ID) {
		t.Fatal("recordings were forgotten because their folder is not connected")
	}
	if d, _ := e.m.Disk(ctx); !d.Offline || d.Fallback != e.dir {
		t.Fatalf("disk %+v", d)
	}
	if e.m.Reachable(ctx, recent.Path) {
		t.Fatal("reachable")
	}
	connect()
	e.m.janitor(ctx)
	if e.indexed(old.ID) || !e.indexed(recent.ID) {
		t.Fatal("retention does not work once connected again")
	}
	if d, _ := e.m.Disk(ctx); d.Offline {
		t.Fatalf("disk %+v", d)
	}
	// Deleted by hand while connected: forgotten.
	_ = os.Remove(recent.Path)
	e.m.cleanMissing(ctx)
	if e.indexed(recent.ID) {
		t.Fatal("a deleted file is still listed")
	}
}

func TestRecordingGoesToTheDefaultFolderAndBack(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dir, disconnect, connect := e.nas(t, Config{})
	in := func(dir string) bool {
		recs, _ := e.st.ListRecordings(ctx, store.RecordingQuery{Under: dir + string(filepath.Separator)})
		return len(recs) > 0
	}
	disconnect()
	_ = e.m.SetChannel(ctx, "d1", 1, ChannelSettings{Enabled: true})
	if err := e.m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.m.Stop()
	waitFor(t, "a recording in the default folder", func() bool { return in(e.dir) })
	if d, _ := e.m.Disk(ctx); !d.Offline || d.Fallback != e.dir || d.Total == 0 {
		t.Fatalf("disk %+v", d)
	}
	if c, _ := e.m.GetConfig(ctx); c.Dir != dir {
		t.Fatalf("the user's choice was lost: %s", c.Dir)
	}
	connect()
	e.m.look()
	waitFor(t, "a recording in the chosen folder", func() bool { return in(dir) })
	if d, _ := e.m.Disk(ctx); d.Offline || d.Fallback != "" {
		t.Fatalf("disk %+v", d)
	}
	if !in(e.dir) {
		t.Fatal("what was recorded meanwhile was lost")
	}
}

func TestSettingsChangeWhileTheFolderIsAway(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dir, disconnect, _ := e.nas(t, Config{})
	disconnect()
	if err := e.m.SetConfig(ctx, Config{Enabled: false, Dir: dir, RetentionDays: 7}); err != nil {
		t.Fatal("recording cannot be turned off: ", err)
	}
	if _, err := os.Stat(filepath.Join(dir, markerName)); err == nil {
		t.Fatal("the empty mount point was taken for the folder")
	}
}

func TestSpaceIsFreedInTheFolderInUse(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	before := e.put(t, e.dir, 48*time.Hour)
	dir, _, _ := e.nas(t, Config{})
	here := e.put(t, dir, time.Hour)
	e.free = func() (uint64, uint64) {
		if e.indexed(here.ID) {
			return 120 << 30, 1000 << 30
		}
		return 500 << 30, 1000 << 30
	}
	e.m.janitor(ctx)
	if e.indexed(here.ID) {
		t.Fatal("no space was freed")
	}
	if !e.indexed(before.ID) {
		t.Fatal("a file on another disk was deleted, which frees nothing")
	}
}

func TestAHangingCallIsLeftBehind(t *testing.T) {
	hang := make(chan struct{})
	defer close(hang)
	t0 := time.Now()
	if err := limited(20*time.Millisecond, func() error { <-hang; return nil }); !errors.Is(err, ErrOffline) {
		t.Fatal(err)
	}
	if time.Since(t0) > 2*time.Second {
		t.Fatal("waited for the call")
	}
}

func TestCheckFolderLeavesNothing(t *testing.T) {
	e := newEnv(t)
	tmp := t.TempDir()
	c, err := e.m.CheckFolder(context.Background(), filepath.Join(tmp, "new", "folder"), nil)
	if err != nil || c.Speed <= 0 || c.Total == 0 || c.Network {
		t.Fatalf("%+v %v", c, err)
	}
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	if _, err := e.m.CheckFolder(context.Background(), "relative", nil); !errors.Is(err, ErrBadDir) {
		t.Fatal(err)
	}
}
