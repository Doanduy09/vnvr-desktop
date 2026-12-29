package phonecam

// H.264 to MPEG-TS, one program with one video stream, laid out as package
// webcam expects it from ffmpeg: the tables before every picture that stands
// on its own, which carries the random access flag.

const (
	pmtPID   = 0x1000
	videoPID = 0x100
	packet   = 188
)

// inspect walks the NAL units of an Annex B picture: ok if there is picture
// data in it, key if the picture stands on its own with its parameter sets.
func inspect(b []byte) (key, ok bool) {
	var sps, pps, idr bool
	for i := 0; i+3 < len(b); {
		if b[i] != 0 || b[i+1] != 0 || b[i+2] != 1 {
			if i == 0 && (b[0] != 0 || b[1] != 0 || (b[2] != 0 && b[2] != 1)) {
				return false, false // no start code first
			}
			i++
			continue
		}
		switch b[i+3] & 0x1f {
		case 1:
			ok = true
		case 5:
			idr, ok = true, true
		case 7:
			sps = true
		case 8:
			pps = true
		}
		i += 4
	}
	return idr && sps && pps, ok
}

type muxer struct {
	first   int64 // the phone's clock at the first picture
	started bool
	last    int64
	cc      map[int]byte
}

// picture wraps one picture.
func (m *muxer) picture(data []byte, ms int64, key bool) []byte {
	if m.cc == nil {
		m.cc = map[int]byte{}
	}
	if !m.started {
		m.started, m.first, m.last = true, ms, ms-1
	}
	if ms <= m.last { // the clock must go forward
		ms = m.last + 1
	}
	m.last = ms
	// Half a second in, so the clock reference can run ahead of the picture.
	pts := uint64((ms-m.first)*90+45000) & (1<<33 - 1)

	var out []byte
	if key {
		out = append(m.table(out, 0, pat), m.table(nil, pmtPID, pmt)...)
	}
	pes := []byte{0, 0, 1, 0xe0, 0, 0, 0x84, 0x80, 5,
		0x21 | byte(pts>>29)&0x0e, byte(pts >> 22), 0x01 | byte(pts>>14)&0xfe, byte(pts >> 7), 0x01 | byte(pts<<1)}
	pes = append(pes, 0, 0, 0, 1, 9, 0xf0) // where a picture starts
	pes = append(pes, data...)
	for first := true; len(pes) > 0; first = false {
		var af []byte // adaptation field without its length byte
		if first {
			pcr := pts - 9000
			af = []byte{0x10, byte(pcr >> 25), byte(pcr >> 17), byte(pcr >> 9), byte(pcr >> 1), byte(pcr<<7) | 0x7e, 0}
			if key {
				af[0] |= 0x40
			}
		}
		room := packet - 4
		if first {
			room -= 1 + len(af)
		}
		n := min(room, len(pes))
		pad := room - n
		head := byte(0x10)
		if first || pad > 0 {
			head = 0x30
		}
		flag := byte(0)
		if first {
			flag = 0x40
		}
		out = append(out, 0x47, flag|videoPID>>8, videoPID&0xff, head|m.next(videoPID))
		if head == 0x30 {
			if !first {
				pad-- // the length byte
				if pad > 0 {
					af = []byte{0}
					pad--
				}
			}
			out = append(out, byte(len(af)+pad))
			out = append(out, af...)
			for range pad {
				out = append(out, 0xff)
			}
		}
		out = append(out, pes[:n]...)
		pes = pes[n:]
	}
	return out
}

func (m *muxer) next(pid int) byte {
	c := m.cc[pid]
	m.cc[pid] = (c + 1) & 15
	return c
}

var (
	pat = []byte{0x00, 0xb0, 0x0d, 0x00, 0x01, 0xc1, 0x00, 0x00, 0x00, 0x01, 0xe0 | pmtPID>>8, pmtPID & 0xff}
	pmt = []byte{0x02, 0xb0, 0x12, 0x00, 0x01, 0xc1, 0x00, 0x00, 0xe0 | videoPID>>8, videoPID & 0xff, 0xf0, 0x00,
		0x1b, 0xe0 | videoPID>>8, videoPID & 0xff, 0xf0, 0x00} // 0x1b: H.264
)

func (m *muxer) table(out []byte, pid int, section []byte) []byte {
	out = append(out, 0x47, 0x40|byte(pid>>8), byte(pid), 0x10|m.next(pid), 0)
	out = append(out, section...)
	c := crc(section)
	out = append(out, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))
	for len(out)%packet != 0 {
		out = append(out, 0xff)
	}
	return out
}

// crc is MPEG-2's CRC-32.
func crc(b []byte) uint32 {
	c := uint32(0xffffffff)
	for _, x := range b {
		c ^= uint32(x) << 24
		for range 8 {
			if c&0x80000000 != 0 {
				c = c<<1 ^ 0x04c11db7
			} else {
				c <<= 1
			}
		}
	}
	return c
}
