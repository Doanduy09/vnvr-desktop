package dahua

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers"
	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers/httpauth"
	"github.com/vnvr-app/vnvr-desktop/core/internal/drivers/rtsp"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
)

var _ drivers.Playback = Driver{}

// Dahua APIs speak the device's wall clock without a zone. deviceClock finds
// the offset of that clock from UTC with global.cgi?action=getCurrentTime
// (rounded to 15 minutes, so a few seconds of drift do not matter).
func deviceClock(ctx context.Context, c *http.Client, t drivers.Target) (*time.Location, error) {
	kv, err := getKV(ctx, c, t, "/cgi-bin/global.cgi?action=getCurrentTime")
	if err != nil {
		return nil, err
	}
	loc, err := clockZone(kv["result"])
	if err != nil { // a web page instead of an answer: no CGI here
		return nil, fmt.Errorf("%w: %w", drivers.ErrUnsupported, err)
	}
	return loc, nil
}

// clockZone is the zone of a device whose wall clock now reads s.
func clockZone(s string) (*time.Location, error) {
	wall, err := time.Parse(wallLayout, s)
	if err != nil {
		return nil, fmt.Errorf("dahua: bad device time: %w", err)
	}
	off := wall.Sub(time.Now().UTC()).Round(15 * time.Minute)
	return time.FixedZone("device", int(off/time.Second)), nil
}

const wallLayout = "2006-01-02 15:04:05"

// Recordings asks CGI, and the device's own port when CGI is off or cannot
// search.
func (Driver) Recordings(ctx context.Context, t drivers.Target, channel int, from, to time.Time) ([]model.Recording, error) {
	if channel < 1 || channel > maxChannel {
		return nil, drivers.ErrNoChannel
	}
	if knownNoCGI(t) != nil {
		if out, _, err := ownPortRecordings(ctx, t, channel, from, to); err == nil || ctx.Err() != nil {
			return out, err
		}
	}
	c := httpauth.Client(t)
	loc, off := deviceClock(ctx, c, t)
	err := off
	if err == nil {
		var out []model.Recording
		if out, err = cgiRecordings(ctx, c, t, loc, channel, from, to); err == nil {
			return out, nil
		}
		// CGI works: only a search it does not have is asked elsewhere.
		if !errors.Is(err, drivers.ErrUnsupported) {
			return nil, err
		}
	} else if !cgiOff(err) {
		return nil, err
	}
	own, loc, oerr := ownPortRecordings(ctx, t, channel, from, to)
	if oerr != nil {
		slog.Info("dahua: recordings not listed", "cgi", err, "own port", oerr)
		return nil, err
	}
	if off != nil {
		learnNoCGI(t, loc)
	}
	return own, nil
}

// cgiRecordings uses mediaFileFind.cgi: factory.create, findFile, findNextFile
// until fewer than a page come back, then close and destroy.
func cgiRecordings(ctx context.Context, c *http.Client, t drivers.Target, loc *time.Location, channel int, from, to time.Time) ([]model.Recording, error) {
	const base = "/cgi-bin/mediaFileFind.cgi?"
	kv, err := getKV(ctx, c, t, base+"action=factory.create")
	if err != nil {
		return nil, err
	}
	obj := kv["result"]
	if obj == "" {
		return nil, fmt.Errorf("%w: no finder object", drivers.ErrUnsupported)
	}
	defer func() {
		// Best effort: the device frees the finder on its own after a while.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_, _ = getKV(cctx, c, t, base+"action=close&object="+obj)
		_, _ = getKV(cctx, c, t, base+"action=destroy&object="+obj)
	}()

	q := url.Values{
		"action":              {"findFile"},
		"object":              {obj},
		"condition.Channel":   {strconv.Itoa(channel)},
		"condition.StartTime": {from.In(loc).Format(wallLayout)},
		"condition.EndTime":   {to.In(loc).Format(wallLayout)},
		"condition.Types[0]":  {"dav"},
	}
	if _, err := getKV(ctx, c, t, base+q.Encode()); err != nil {
		return nil, err
	}

	const page = 100
	var out []model.Recording
	for i := 0; i < 50; i++ {
		kv, err := getKV(ctx, c, t, base+"action=findNextFile&object="+obj+"&count="+strconv.Itoa(page))
		if err != nil {
			return nil, err
		}
		n, _ := strconv.Atoi(kv["found"])
		out = append(out, parseFiles(kv, loc)...)
		if n < page {
			break
		}
	}
	return drivers.MergeRecordings(out, from, to), nil
}

func parseFiles(kv map[string]string, loc *time.Location) []model.Recording {
	type item struct {
		start, end string
		event      bool
	}
	items := map[int]*item{}
	for k, v := range kv {
		i, field, ok := indexed(k, "items[")
		if !ok {
			continue
		}
		it := items[i]
		if it == nil {
			it = &item{}
			items[i] = it
		}
		switch {
		case field == "StartTime":
			it.start = v
		case field == "EndTime":
			it.end = v
		case strings.HasPrefix(field, "Flags["):
			it.event = it.event || eventFlag(v)
		}
	}
	var out []model.Recording
	for _, it := range items {
		if r, ok := recording(it.start, it.end, it.event, loc); ok {
			out = append(out, r)
		}
	}
	return out
}

// PlaybackSource returns rtsp://user:pass@host:554/cam/playback?channel=N&subtype=S&starttime=Y_M_D_h_m_s&endtime=...
func (Driver) PlaybackSource(ctx context.Context, t drivers.Target, channel int, start time.Time, kind model.StreamKind) (string, error) {
	if channel < 1 || channel > maxChannel {
		return "", drivers.ErrNoChannel
	}
	sub := "0"
	if kind == model.StreamSub {
		sub = "1"
	}
	loc, err := playbackClock(ctx, t)
	if err != nil {
		return "", err
	}
	const layout = "2006_01_02_15_04_05"
	s := start.In(loc)
	e := s.Add(24 * time.Hour)
	if now := time.Now().In(loc); e.After(now) {
		e = now // recorders reject an end time in the future
	}
	if !e.After(s) {
		return "", fmt.Errorf("%w: start is in the future", drivers.ErrUnsupported)
	}
	// Dahua expects the underscores and the order of these keys as written.
	u := rtsp.URL(t.Host, rtspPortFor(t), "/cam/playback", nil)
	times := "&starttime=" + s.Format(layout) + "&endtime=" + e.Format(layout)
	// Ask first, so a refusal comes back as a clear error instead of a
	// stream that never starts. Older recorders only know the main stream
	// and answer 404 when subtype is given.
	for _, q := range []string{"channel=" + strconv.Itoa(channel) + "&subtype=" + sub + times, "channel=" + strconv.Itoa(channel) + times} {
		u.RawQuery = q
		if _, err = describeURL(ctx, t, u.String()); err == nil {
			return rtsp.WithCredentials(u, t.Creds), nil
		}
		if !errors.Is(err, drivers.ErrNoChannel) {
			return "", err
		}
	}
	return "", fmt.Errorf("%w: no recording at this time", drivers.ErrUnsupported)
}
