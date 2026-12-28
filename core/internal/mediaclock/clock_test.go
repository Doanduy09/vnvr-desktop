package mediaclock

import (
	"encoding/binary"
	"slices"
	"testing"
	"time"
)

func box(typ string, parts ...[]byte) []byte {
	body := slices.Concat(parts...)
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(body))), typ...), body...)
}

func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

func trak(id, scale uint32, handler string) []byte {
	return box("trak", box("tkhd", make([]byte, 12), u32(id), make([]byte, 60)),
		box("mdia", box("mdhd", make([]byte, 12), u32(scale), make([]byte, 8)), box("hdlr", make([]byte, 8), []byte(handler), make([]byte, 12))))
}

func frag(id uint32, t uint64) []byte {
	tfdt := binary.BigEndian.AppendUint64([]byte{1, 0, 0, 0}, t)
	return append(box("moof", box("mfhd", make([]byte, 8)), box("traf", box("tfhd", make([]byte, 4), u32(id)), box("tfdt", tfdt))), box("mdat", []byte("moof picture data"))...)
}

func TestClock(t *testing.T) {
	init := append(box("ftyp", []byte("iso5")), box("moov", trak(1, 8000, "soun"), trak(2, 90000, "vide"))...)
	start := time.Unix(1000, 0)
	for _, chunk := range []int{1, 13, 100000} {
		var c Clock
		see := func(b []byte, now time.Time) {
			for p := range slices.Chunk(b, chunk) {
				c.See(p, now)
			}
		}
		if !c.At(1).IsZero() {
			t.Fatal("knows a time before any picture")
		}
		see(init, start)
		see(frag(1, 8000*500), start) // the sound says nothing
		for i := range 400 {          // 25 a second, each up to 90 ms late, some not at all
			due := start.Add(time.Duration(i) * 40 * time.Millisecond)
			see(frag(2, uint64(i)*3600), due.Add(time.Duration(i%4)*30*time.Millisecond))
		}
		if got := c.At(10); !got.Equal(start.Add(10 * time.Second)) {
			t.Errorf("chunks of %d: stream second 10 at %v", chunk, got.Sub(start))
		}
	}
}

func TestClockFollowsAndForgets(t *testing.T) {
	var c Clock
	c.See(box("moov", trak(1, 1000, "vide")), time.Unix(0, 0))
	now := time.Unix(1000, 0)
	for i := range 60 { // the stream comes 1 s later from second 30 on
		late := time.Duration(0)
		if i >= 30 {
			late = time.Second
		}
		c.See(frag(1, uint64(i)*1000), now.Add(time.Duration(i)*time.Second+late))
	}
	if got := c.At(60).Sub(now); got != 61*time.Second {
		t.Errorf("after the change: %v", got)
	}
	c.See([]byte("no video at all"), now)
	c.See(nil, now)
}
