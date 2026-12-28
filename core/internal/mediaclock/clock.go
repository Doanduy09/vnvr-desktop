// Package mediaclock tells when a picture of a live stream reached this
// computer, from the times inside the stream.
//
// Every reader of a camera (the AI, a player) gets the same pictures at the
// same moment, but each counts stream time from its own start and then holds
// a picture back for as long as it needs. "The picture that arrived at 10:15:02.340"
// is the one name for it they all share: what the AI found on a picture is
// drawn on that very picture, however late either of them is.
package mediaclock

import (
	"encoding/binary"
	"sync"
	"time"
)

// window: the least delayed picture of the last one to two windows sets the
// clock, so a burst or a hiccup on the way moves nothing, and a camera whose
// clock drifts is followed.
const window = 5 * time.Second

// maxHead bounds the boxes that are read whole; the pictures are not.
const maxHead = 1 << 20

// Clock learns from fragmented MP4 as it passes. Safe for concurrent use.
type Clock struct {
	mu    sync.Mutex
	track uint32
	scale uint32

	head []byte // of the box being read
	need int    // its size, 0: not known yet
	skip int    // bytes of a box nobody needs
	off  bool   // not MP4

	cur, prev time.Time // arrival of stream time 0
	since     time.Time
}

// See reads the next bytes of the stream, which came in at now.
func (c *Clock) See(p []byte, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(p) > 0 && !c.off {
		if c.skip > 0 {
			n := min(c.skip, len(p))
			c.skip -= n
			p = p[n:]
			continue
		}
		want := 8
		if c.need > 0 {
			want = c.need
		}
		n := min(want-len(c.head), len(p))
		c.head = append(c.head, p[:n]...)
		p = p[n:]
		if len(c.head) < want {
			return
		}
		if c.need == 0 {
			size := int(binary.BigEndian.Uint32(c.head))
			if size < 8 {
				c.off = true
				return
			}
			if typ := string(c.head[4:8]); (typ == "moov" || typ == "moof") && size > 8 && size <= maxHead {
				c.need = size
				continue
			}
			c.skip = size - 8
		} else {
			c.box(string(c.head[4:8]), c.head[8:], now)
		}
		c.head, c.need = c.head[:0], 0
	}
}

func (c *Clock) box(typ string, body []byte, now time.Time) {
	if typ == "moov" {
		c.track, c.scale = videoTrack(body)
		return
	}
	each(body, func(typ string, traf []byte) {
		if typ != "traf" || c.scale == 0 {
			return
		}
		tfhd, tfdt := child(traf, "tfhd"), child(traf, "tfdt")
		if len(tfhd) < 8 || binary.BigEndian.Uint32(tfhd[4:]) != c.track || len(tfdt) < 8 {
			return
		}
		t := uint64(binary.BigEndian.Uint32(tfdt[4:]))
		if tfdt[0] == 1 && len(tfdt) >= 12 {
			t = binary.BigEndian.Uint64(tfdt[4:])
		}
		c.add(seconds(float64(t)/float64(c.scale)), now)
	})
}

func (c *Clock) add(media time.Duration, now time.Time) {
	zero := now.Add(-media)
	if c.since.IsZero() || now.Sub(c.since) > 2*window || now.Before(c.since) {
		c.cur, c.prev, c.since = zero, zero, now
		return
	}
	if now.Sub(c.since) > window {
		c.prev, c.cur, c.since = c.cur, zero, now
	} else if zero.Before(c.cur) {
		c.cur = zero
	}
}

// Zero is when stream time 0 reached this computer, or would have; false
// before the first picture.
func (c *Clock) Zero() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.since.IsZero() {
		return time.Time{}, false
	}
	if c.prev.Before(c.cur) {
		return c.prev, true
	}
	return c.cur, true
}

// At is when the picture of stream time t (in seconds) reached this computer;
// the zero time when that is not known.
func (c *Clock) At(t float64) time.Time {
	z, ok := c.Zero()
	if !ok {
		return time.Time{}
	}
	return z.Add(seconds(t))
}

func seconds(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func each(b []byte, f func(typ string, body []byte)) {
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			return
		}
		f(string(b[4:8]), b[8:n])
		b = b[n:]
	}
}

func child(b []byte, typ string) (out []byte) {
	each(b, func(t string, body []byte) {
		if t == typ && out == nil {
			out = body
		}
	})
	return out
}

func videoTrack(moov []byte) (track, scale uint32) {
	each(moov, func(typ string, trak []byte) {
		if typ != "trak" || track != 0 {
			return
		}
		mdia := child(trak, "mdia")
		tkhd, hdlr, mdhd := child(trak, "tkhd"), child(mdia, "hdlr"), child(mdia, "mdhd")
		if len(hdlr) < 12 || string(hdlr[8:12]) != "vide" {
			return
		}
		// Past the version, the flags and two times, which version 1 has longer.
		field := func(b []byte) uint32 {
			at := 12
			if len(b) > 0 && b[0] == 1 {
				at = 20
			}
			if len(b) < at+4 {
				return 0
			}
			return binary.BigEndian.Uint32(b[at:])
		}
		if id, s := field(tkhd), field(mdhd); id != 0 && s != 0 {
			track, scale = id, s
		}
	})
	return track, scale
}
