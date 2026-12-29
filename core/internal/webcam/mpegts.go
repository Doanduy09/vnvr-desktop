package webcam

const tsPacket = 188

// splitter cuts an MPEG-TS stream into chunks that each start at a program
// table (PAT) or run on from the chunk before, and says which ones start a
// picture that needs no other (ffmpeg writes the tables before every one).
type splitter struct {
	rest []byte // an unfinished packet
	head []byte // tables held back until the picture after them is known
	keys int
}

// push takes the next bytes. emit gets chunks it may keep.
func (s *splitter) push(b []byte, emit func(chunk []byte, key bool)) {
	s.rest = append(s.rest, b...)
	var out []byte
	i := 0
	for ; len(s.rest)-i >= tsPacket; i += tsPacket {
		p := s.rest[i : i+tsPacket]
		if p[0] != 0x47 {
			// Lost the packet boundary: look for the next one.
			i -= tsPacket - 1
			continue
		}
		switch {
		case pid(p) == 0:
			if len(s.head) > 0 {
				out = append(out, s.head...)
			}
			s.head = append(s.head[:0:0], p...)
		case len(s.head) > 0 && !video(p):
			s.head = append(s.head, p...)
		case len(s.head) > 0:
			key := randomAccess(p)
			if key {
				if len(out) > 0 {
					emit(out, false)
					out = nil
				}
				s.keys++
				emit(append(s.head, p...), true)
			} else {
				out = append(append(out, s.head...), p...)
			}
			s.head = nil
		default:
			out = append(out, p...)
		}
	}
	s.rest = append(s.rest[:0], s.rest[i:]...)
	if len(out) > 0 {
		emit(out, false)
	}
}

func pid(p []byte) int { return int(p[1]&0x1f)<<8 | int(p[2]) }

// video: ffmpeg numbers elementary streams from 0x100; its tables sit below,
// but for the first program's map at 0x1000.
func video(p []byte) bool { return pid(p) >= 0x100 && pid(p) < 0x1000 }

// randomAccess reports the adaptation field's random access flag.
func randomAccess(p []byte) bool { return p[3]&0x20 != 0 && p[4] > 0 && p[5]&0x40 != 0 }
