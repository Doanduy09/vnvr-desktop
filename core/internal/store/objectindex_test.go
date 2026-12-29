package store

import (
	"context"
	"strings"
	"testing"
)

// A database from schema 23 (0.7.1) with rows in it upgrades, keeps the rows,
// and looks plates and violations up by object through the new indexes.
func TestMigration24(t *testing.T) {
	ctx := context.Background()
	s := openAt(t, 23)
	seedDevices(t, s, "d1")
	if _, err := s.db.Exec(`
		INSERT INTO ai_objects (id, device_id, channel, kind, class, first, last) VALUES (1, 'd1', 1, 'vehicle', 'car', 0, 1), (2, 'd1', 1, 'vehicle', 'car', 2, 3);
		INSERT INTO ai_plates (object_id, device_id, channel, first, last, text, confidence) VALUES (1, 'd1', 1, 0, 1, '51A12345', 'sure'), (NULL, 'd1', 1, 0, 1, '', 'unreadable');
		INSERT INTO ai_violations (object_id, device_id, channel, rule_id, rule_type, start, at) VALUES (2, 'd1', 1, 'r', 'parking', 2, 3), (NULL, 'd1', 1, 'r', 'parking', 2, 3);`); err != nil {
		t.Fatal(err)
	}
	// The same WHERE and ORDER BY as OfObjects in ai/plate and ai/violations.
	lookups := []struct{ index, table, query string }{
		{"ai_plates_object", "ai_plates", `SELECT id, text FROM ai_plates WHERE object_id IN (?, ?)`},
		{"ai_violations_object", "ai_violations", `SELECT id, rule_id FROM ai_violations WHERE object_id IN (?, ?) ORDER BY at`},
	}
	for _, c := range lookups {
		if p := plan(t, s, c.query, 1, 2); strings.Contains(p, c.index) {
			t.Fatalf("schema 23 already has %s: %s", c.index, p)
		}
	}
	if err := s.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.SchemaVersion(ctx); v != len(migrations) {
		t.Fatalf("schema %d, want %d", v, len(migrations))
	}
	for _, c := range lookups {
		if p := plan(t, s, c.query, 1, 2); !strings.Contains(p, "SEARCH "+c.table+" USING INDEX "+c.index) {
			t.Errorf("%s not used: %s", c.index, p)
		}
		var all, found int
		if err := s.db.QueryRow(`SELECT count(*), count(object_id) FROM `+c.table+` WHERE object_id IN (1, 2) OR object_id IS NULL`).Scan(&all, &found); err != nil {
			t.Fatal(err)
		}
		if all != 2 || found != 1 {
			t.Errorf("%s: %d rows, %d with an object, want 2 and 1", c.table, all, found)
		}
	}
}

// plan returns SQLite's query plan, one step per line.
func plan(t *testing.T, s *SQLite, query string, args ...any) string {
	t.Helper()
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var steps []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		steps = append(steps, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(steps, "\n")
}
