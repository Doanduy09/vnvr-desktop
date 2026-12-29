package stats

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/proto"
)

// MaxRecent is the most Recent returns at once.
const MaxRecent = 50

// RecentQuery asks for what these cameras saw last.
type RecentQuery struct {
	Channels []Channel
	// Before continues a list: only objects older than this id (0: from the
	// newest).
	Before int64
	Limit  int // 1..MaxRecent; 0: MaxRecent

	// What is left out; zero values leave out nothing. From and To are about
	// when it came into view.
	From, To       time.Time
	Kinds, Classes []string
	Violations     bool // only what broke a rule
	Match          *Match
	Object         int64 // only this one
}

// Match keeps the objects that fit any of these.
type Match struct {
	Plate   string   // part of a normalised plate
	Plates  []string // whole normalised plates
	Objects []int64
}

// narrow is the SQL of what q leaves out.
func (q RecentQuery) narrow() (string, []any) {
	var sql strings.Builder
	var args []any
	in := func(col string, n int) string { return col + ` IN (?` + strings.Repeat(`, ?`, n-1) + `)` }
	if !q.From.IsZero() {
		sql.WriteString(` AND first >= ?`)
		args = append(args, q.From.UnixMilli())
	}
	if !q.To.IsZero() {
		sql.WriteString(` AND first < ?`)
		args = append(args, q.To.UnixMilli())
	}
	for _, f := range []struct {
		col  string
		want []string
	}{{"kind", q.Kinds}, {"class", q.Classes}} {
		if len(f.want) > 0 {
			sql.WriteString(` AND ` + in(f.col, len(f.want)))
			for _, w := range f.want {
				args = append(args, w)
			}
		}
	}
	if q.Object != 0 {
		sql.WriteString(` AND id = ?`)
		args = append(args, q.Object)
	}
	if q.Violations {
		sql.WriteString(` AND id IN (SELECT object_id FROM ai_violations WHERE object_id IS NOT NULL)`)
	}
	if m := q.Match; m != nil {
		any := []string{`0`}
		if m.Plate != "" {
			any = append(any, `id IN (SELECT object_id FROM ai_plates WHERE instr(text, ?) > 0)`)
			args = append(args, m.Plate)
		}
		if len(m.Plates) > 0 {
			any = append(any, `id IN (SELECT object_id FROM ai_plates WHERE `+in("text", len(m.Plates))+`)`)
			for _, p := range m.Plates {
				args = append(args, p)
			}
		}
		if len(m.Objects) > 0 {
			any = append(any, in("id", len(m.Objects)))
			for _, id := range m.Objects {
				args = append(args, id)
			}
		}
		sql.WriteString(` AND (` + strings.Join(any, ` OR `) + `)`)
	}
	return sql.String(), args
}

// RecentObject is a listed object with the counting lines it crossed.
type RecentObject struct {
	ListedObject
	Crossings []proto.Crossing `json:"crossings,omitempty"`
}

// Recent returns the people and vehicles recorded last by the live cameras,
// in the order they left the picture, newest first.
func (s *Store) Recent(ctx context.Context, q RecentQuery) ([]RecentObject, error) {
	if q.Limit == 0 {
		q.Limit = MaxRecent
	}
	if q.Limit < 0 || q.Limit > MaxRecent || q.Before < 0 || len(q.Channels) == 0 || len(q.Channels) > MaxChannels || len(q.Kinds) > 8 || len(q.Classes) > 32 {
		return nil, fmt.Errorf("%w: channels/limit/before/kinds/classes", ErrInvalid)
	}
	if q.Before == 0 {
		q.Before = math.MaxInt64
	}
	args := []any{q.Before}
	for _, c := range q.Channels {
		args = append(args, c.DeviceID, c.Channel)
	}
	narrow, more := q.narrow()
	args = append(append(args, more...), q.Limit)
	rows, err := s.DB.QueryContext(ctx, `SELECT id, device_id, channel, kind, class, first, last, dir, score, color, color2, confidence, thumb
		FROM ai_objects WHERE id < ? AND source = 'live' AND (device_id, channel) IN (VALUES (?, ?)`+
		strings.Repeat(`, (?, ?)`, len(q.Channels)-1)+`)`+narrow+` ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentObject{}
	at := map[int64]int{}
	for rows.Next() {
		var o RecentObject
		var first, last int64
		var thumb bool
		if err := rows.Scan(&o.ID, &o.DeviceID, &o.Channel, &o.Kind, &o.Class, &first, &last, &o.Dir, &o.Score,
			&o.Color, &o.Color2, &o.Confidence, &thumb); err != nil {
			return nil, err
		}
		o.First, o.Last = time.UnixMilli(first).UTC(), time.UnixMilli(last).UTC()
		if thumb {
			o.Thumb = s.readThumb(o.ID, o.First)
		}
		at[o.ID] = len(out)
		out = append(out, o)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	rows.Close()
	ids := make([]any, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	lines, err := s.DB.QueryContext(ctx, `SELECT object_id, line_id, dir, at FROM ai_crossings WHERE object_id IN (?`+
		strings.Repeat(`, ?`, len(ids)-1)+`) ORDER BY at`, ids...)
	if err != nil {
		return nil, err
	}
	defer lines.Close()
	for lines.Next() {
		var id, ms int64
		var c proto.Crossing
		if err := lines.Scan(&id, &c.Line, &c.Dir, &ms); err != nil {
			return nil, err
		}
		c.At = time.UnixMilli(ms).UTC()
		o := &out[at[id]]
		o.Crossings = append(o.Crossings, c)
	}
	return out, lines.Err()
}
