package pictures_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/pictures"
	"github.com/vnvr-app/vnvr-desktop/core/internal/store"
)

type env struct {
	t   *testing.T
	db  *sql.DB
	s   *pictures.Store
	now time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.OpenSQLite(context.Background(), filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	e := &env{t: t, db: st.DB(), now: time.Now().Truncate(time.Second)}
	e.s = &pictures.Store{DB: e.db, EventDir: filepath.Join(dir, "events"), ObjectDir: filepath.Join(dir, "ai-objects"),
		PlateDir: filepath.Join(dir, "ai-plates"), ViolationDir: filepath.Join(dir, "violations"), ScanDir: filepath.Join(dir, "ai-scan")}
	e.exec(`INSERT INTO devices (id, name, host, port, vendor, info, channels, created_at) VALUES ('d', 'D', 'h', 80, 'hikvision', '{}', '[]', 0)`)
	e.exec(`INSERT INTO ai_people (id, name, consent_by, created_at) VALUES ('p', 'A', 'u', 1)`)
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) num(q string) (n int) {
	e.t.Helper()
	if err := e.db.QueryRow(q).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// put writes a picture of size bytes, days old.
func (e *env) put(path string, size, days int) {
	e.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		e.t.Fatal(err)
	}
	at := e.now.Add(-time.Duration(days)*24*time.Hour - time.Minute)
	if err := os.Chtimes(path, at, at); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) ms(days int) int64 {
	return e.now.Add(-time.Duration(days)*24*time.Hour - time.Minute).UnixMilli()
}

// fill stores one new and one ten days old record of each kind.
func (e *env) fill() {
	for i, days := range []int{0, 10} {
		id := i + 1
		day := e.now.Add(-time.Duration(days) * 24 * time.Hour).UTC()
		e.exec(`INSERT INTO events (id, device_id, channel, kind, start_ms, snapshot) VALUES (?, 'd', 1, 'motion', ?, 1)`, id, e.ms(days))
		e.put(filepath.Join(e.s.EventDir, fmt.Sprintf("%d.jpg", id)), 100, days)
		e.exec(`INSERT INTO ai_objects (id, device_id, channel, kind, class, first, last, thumb) VALUES (?, 'd', 1, 'vehicle', 'car', ?, ?, 1)`, id, e.ms(days), e.ms(days))
		e.put(filepath.Join(e.s.ObjectDir, day.Format("20060102"), fmt.Sprintf("%d.jpg", id)), 200, days)
		e.exec(`INSERT INTO ai_plates (id, device_id, channel, class, first, last, text, alts, score, confidence, looks, images) VALUES (?, 'd', 1, 'car', ?, ?, '30E23510', '[]', 1, 'high', 3, 3)`, id, e.ms(days), e.ms(days))
		e.put(filepath.Join(e.s.PlateDir, day.Format("2006-01-02"), fmt.Sprintf("%d-p.jpg", id)), 10, days)
		e.put(filepath.Join(e.s.PlateDir, day.Format("2006-01-02"), fmt.Sprintf("%d-v.jpg", id)), 90, days)
		e.exec(`INSERT INTO ai_appearances (id, device_id, channel, kind, start, end, picture) VALUES (?, 'd', 1, 'person', ?, ?, 1)`, id, e.ms(days), e.ms(days))
		e.put(filepath.Join(e.s.ScanDir, fmt.Sprintf("%d.jpg", id)), 50, days)
		for j, status := range []string{"new", "confirmed"} {
			vid := id*10 + j
			e.exec(`INSERT INTO ai_violations (id, device_id, channel, rule_id, rule_type, start, at, status, pictures) VALUES (?, 'd', 1, 'r', 'parking', ?, ?, ?, 1)`, vid, e.ms(days), e.ms(days), status)
			e.put(filepath.Join(e.s.ViolationDir, fmt.Sprintf("%d.jpg", vid)), 300, days)
		}
		for _, status := range []string{"sure", "review"} {
			e.exec(`INSERT INTO ai_person_seen (person_id, device_id, channel, at, last, status, picture) VALUES ('p', 'd', 1, ?, ?, ?, ?)`, e.ms(days), e.ms(days), status, make([]byte, 40))
		}
	}
	e.exec(`INSERT INTO ai_faces (person_id, model, vector, picture, created_at) VALUES ('p', 'm', x'00', x'0102', 1)`)
}

func (e *env) measure() map[pictures.Kind]pictures.Usage {
	e.t.Helper()
	l, err := e.s.Measure(context.Background(), e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[pictures.Kind]pictures.Usage{}
	for _, u := range l {
		out[u.Kind] = u
	}
	return out
}

func TestMeasure(t *testing.T) {
	e := setup(t)
	if l := e.measure(); len(l) != len(pictures.Kinds) || l[pictures.Events].Count != 0 {
		t.Fatalf("no folders yet: %+v", l)
	}
	e.fill()
	// Not pictures of ours: left out of the numbers.
	e.put(filepath.Join(e.s.EventDir, "7.jpg.tmp"), 999, 0)
	e.put(filepath.Join(e.s.EventDir, "holiday.jpg"), 999, 20)
	got := e.measure()
	for k, want := range map[pictures.Kind][3]pictures.Total{ // all, kept, older than 7 days
		pictures.Events:     {{Count: 2, Bytes: 200}, {}, {Count: 1, Bytes: 100}},
		pictures.Objects:    {{Count: 2, Bytes: 400}, {}, {Count: 1, Bytes: 200}},
		pictures.Plates:     {{Count: 4, Bytes: 200}, {}, {Count: 2, Bytes: 100}},
		pictures.Violations: {{Count: 4, Bytes: 1200}, {Count: 2, Bytes: 600}, {Count: 1, Bytes: 300}},
		pictures.Scan:       {{Count: 2, Bytes: 100}, {}, {Count: 1, Bytes: 50}},
		pictures.People:     {{Count: 4, Bytes: 160}, {Count: 2, Bytes: 80}, {Count: 1, Bytes: 40}},
	} {
		u := got[k]
		if u.Total != want[0] || u.Kept != want[1] || u.Ages[3].Days != 7 || u.Ages[3].Total != want[2] {
			t.Errorf("%s: %+v, want %+v", k, u, want)
		}
		if all := u.Ages[0].Total; all.Count != u.Count-u.Kept.Count || all.Bytes != u.Bytes-u.Kept.Bytes {
			t.Errorf("%s: every age %+v of %+v", k, all, u)
		}
	}
}

// What the modal promised (Measure's ages) is what Clear deletes; records
// stay, without a picture.
func TestClearOlder(t *testing.T) {
	e := setup(t)
	e.fill()
	var want pictures.Total
	for _, u := range e.measure() {
		want.Count += u.Ages[3].Count
		want.Bytes += u.Ages[3].Bytes
	}
	told := 0
	res, err := e.s.Clear(context.Background(), pictures.Kinds, pictures.Before(e.now, 7), func(pictures.Result) { told++ })
	if err != nil || res.Total != want || res.Failed != 0 || told == 0 {
		t.Fatalf("%+v %v, want %+v (told %d)", res, err, want, told)
	}
	for q, n := range map[string]int{
		`SELECT COUNT(*) FROM events`:                                                   2,
		`SELECT id FROM events WHERE snapshot = 1`:                                      1,
		`SELECT COUNT(*) FROM ai_objects`:                                               2,
		`SELECT id FROM ai_objects WHERE thumb = 1`:                                     1,
		`SELECT COUNT(*) FROM ai_plates WHERE text = '30E23510'`:                        2,
		`SELECT images FROM ai_plates WHERE id = 1`:                                     3,
		`SELECT images FROM ai_plates WHERE id = 2`:                                     0,
		`SELECT picture FROM ai_appearances WHERE id = 2`:                               0,
		`SELECT pictures FROM ai_violations WHERE id = 20`:                              0,
		`SELECT pictures FROM ai_violations WHERE id = 21`:                              1, // confirmed
		`SELECT COUNT(*) FROM ai_person_seen`:                                           4,
		`SELECT COUNT(*) FROM ai_person_seen WHERE picture IS NULL AND status = 'sure'`: 1,
		`SELECT COUNT(*) FROM ai_person_seen WHERE picture IS NULL AND status='review'`: 0,
		`SELECT COUNT(*) FROM ai_faces WHERE picture = x'0102'`:                         1,
	} {
		if got := e.num(q); got != n {
			t.Errorf("%s: %d, want %d", q, got, n)
		}
	}
	if _, err := os.Stat(filepath.Join(e.s.ViolationDir, "21.jpg")); err != nil {
		t.Error("the picture of a confirmed violation is gone")
	}
	for _, p := range []string{filepath.Join(e.s.EventDir, "2.jpg"), filepath.Join(e.s.PlateDir, e.now.Add(-240*time.Hour).UTC().Format("2006-01-02"))} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there", p)
		}
	}
	for k, u := range e.measure() {
		if u.Ages[3].Count != 0 {
			t.Errorf("%s: %+v left", k, u.Ages[3])
		}
	}
}

func TestClearOneKind(t *testing.T) {
	e := setup(t)
	e.fill()
	// A picture whose record is long gone goes too; what is not ours stays.
	e.put(filepath.Join(e.s.EventDir, "999.jpg"), 5, 3)
	mine := filepath.Join(e.s.EventDir, "holiday.jpg")
	e.put(mine, 5, 3)
	res, err := e.s.Clear(context.Background(), []pictures.Kind{pictures.Events}, e.now, nil)
	if err != nil || res.Count != 3 || res.Bytes != 205 {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error(err)
	}
	got := e.measure()
	if got[pictures.Events].Count != 0 || got[pictures.Plates].Count != 4 || got[pictures.Objects].Count != 2 {
		t.Errorf("%+v", got)
	}
	if e.num(`SELECT COUNT(*) FROM events WHERE snapshot = 1`) != 0 || e.num(`SELECT COUNT(*) FROM ai_objects WHERE thumb = 1`) != 2 {
		t.Error("records do not match the pictures")
	}
}

func TestClearManyInBatches(t *testing.T) {
	e := setup(t)
	for i := 1; i <= 450; i++ {
		e.put(filepath.Join(e.s.EventDir, fmt.Sprintf("%d.jpg", i)), 1, 1)
		e.exec(`INSERT INTO ai_person_seen (person_id, device_id, channel, at, last, status, picture) VALUES ('p', 'd', 1, ?, 0, 'sure', x'01')`, e.ms(1))
	}
	res, err := e.s.Clear(context.Background(), []pictures.Kind{pictures.Events, pictures.People}, e.now, nil)
	if err != nil || res.Count != 900 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestClearRefuses(t *testing.T) {
	e := setup(t)
	e.fill()
	for _, c := range []struct {
		kinds  []pictures.Kind
		before time.Time
	}{{nil, e.now}, {[]pictures.Kind{"recordings"}, e.now}, {[]pictures.Kind{pictures.Events, "faces"}, e.now}, {pictures.Kinds, time.Time{}}} {
		if res, err := e.s.Clear(context.Background(), c.kinds, c.before, nil); err == nil || res.Count != 0 {
			t.Errorf("%+v: %+v %v", c, res, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.s.Clear(ctx, pictures.Kinds, e.now, nil); err == nil {
		t.Error("stopped, but no error")
	}
	if e.measure()[pictures.Events].Count != 2 {
		t.Error("pictures went although it was refused")
	}
}
