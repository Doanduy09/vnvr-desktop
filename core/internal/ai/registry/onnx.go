package registry

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

// onnxInfo is what an ONNX file says about itself: enough to fill in most of
// a description. The weights are skipped, so a large file is read quickly.
type onnxInfo struct {
	Inputs, Outputs []onnxValue
	Meta            map[string]string
}

// onnxValue is a tensor going in or out; a side of -1 can be any size.
type onnxValue struct {
	Name string
	Type int64 // TensorProto.DataType; 1 is float32
	Dims []int64
}

const onnxFloat = 1

// Limits: the file is not trusted.
const (
	maxOnnxPart   = 4 << 20 // one description field; the weights are never read
	maxOnnxValues = 4096
	maxOnnxMeta   = 256
	maxOnnxDims   = 16
)

var errNotONNX = errors.New("not an ONNX file")

// protoPart is a stretch of a file read as a protobuf message.
type protoPart struct {
	r        io.ReaderAt
	pos, end int64
	buf      [binary.MaxVarintLen64]byte
}

func (p *protoPart) varint() (uint64, error) {
	n := min(int64(len(p.buf)), p.end-p.pos)
	if n <= 0 {
		return 0, errNotONNX
	}
	if _, err := p.r.ReadAt(p.buf[:n], p.pos); err != nil && !errors.Is(err, io.EOF) {
		return 0, err
	}
	v, k := binary.Uvarint(p.buf[:n])
	if k <= 0 {
		return 0, errNotONNX
	}
	p.pos += int64(k)
	return v, nil
}

// each calls f for every field: v holds a number, or part the bytes.
func (p *protoPart) each(f func(field int, v uint64, part *protoPart) error) error {
	for p.pos < p.end {
		tag, err := p.varint()
		if err != nil {
			return err
		}
		field := int(tag >> 3)
		if field == 0 {
			return errNotONNX
		}
		var v uint64
		var part *protoPart
		switch tag & 7 {
		case 0:
			if v, err = p.varint(); err != nil {
				return err
			}
		case 1:
			p.pos += 8
		case 2:
			n, err := p.varint()
			if err != nil {
				return err
			}
			if n > uint64(p.end-p.pos) {
				return errNotONNX
			}
			part = &protoPart{r: p.r, pos: p.pos, end: p.pos + int64(n)}
			p.pos += int64(n)
		case 5:
			p.pos += 4
		default:
			return errNotONNX
		}
		if p.pos > p.end {
			return errNotONNX
		}
		if err := f(field, v, part); err != nil {
			return err
		}
	}
	return nil
}

func (p *protoPart) text() (string, error) {
	n := p.end - p.pos
	if n > maxOnnxPart {
		return "", errNotONNX
	}
	b := make([]byte, n)
	if _, err := p.r.ReadAt(b, p.pos); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return string(b), nil
}

// readONNX reads the description part of an ONNX file.
func readONNX(path string) (onnxInfo, error) {
	info := onnxInfo{Meta: map[string]string{}}
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return info, err
	}
	graph := false
	err = (&protoPart{r: f, end: fi.Size()}).each(func(field int, _ uint64, part *protoPart) error {
		switch {
		case field == 7 && part != nil: // ModelProto.graph
			graph = true
			return part.each(func(field int, _ uint64, part *protoPart) error {
				if part == nil || (field != 11 && field != 12) {
					return nil
				}
				v, err := onnxTensor(part)
				if err != nil {
					return err
				}
				to := &info.Inputs
				if field == 12 {
					to = &info.Outputs
				}
				if len(*to) >= maxOnnxValues {
					return errNotONNX
				}
				*to = append(*to, v)
				return nil
			})
		case field == 14 && part != nil: // ModelProto.metadata_props
			var k, v string
			err := part.each(func(field int, _ uint64, part *protoPart) (err error) {
				switch {
				case part == nil:
				case field == 1:
					k, err = part.text()
				case field == 2:
					v, err = part.text()
				}
				return err
			})
			if err == nil && len(info.Meta) < maxOnnxMeta {
				info.Meta[k] = v
			}
			return err
		}
		return nil
	})
	if err == nil && (!graph || len(info.Inputs) == 0 || len(info.Outputs) == 0) {
		err = errNotONNX
	}
	return info, err
}

// onnxTensor reads a ValueInfoProto.
func onnxTensor(p *protoPart) (onnxValue, error) {
	var out onnxValue
	err := p.each(func(field int, _ uint64, part *protoPart) (err error) {
		switch {
		case part == nil:
			return nil
		case field == 1:
			out.Name, err = part.text()
			return err
		case field != 2:
			return nil
		}
		return part.each(func(field int, _ uint64, part *protoPart) error { // TypeProto
			if field != 1 || part == nil {
				return nil
			}
			return part.each(func(field int, v uint64, part *protoPart) error { // TypeProto.Tensor
				if field == 1 {
					out.Type = int64(v)
				}
				if field != 2 || part == nil {
					return nil
				}
				return part.each(func(field int, _ uint64, part *protoPart) error { // TensorShapeProto
					if field != 1 || part == nil {
						return nil
					}
					side := int64(-1)
					if err := part.each(func(field int, v uint64, part *protoPart) error {
						if field == 1 && part == nil && v > 0 && v < 1<<31 {
							side = int64(v)
						}
						return nil
					}); err != nil {
						return err
					}
					if len(out.Dims) >= maxOnnxDims {
						return errNotONNX
					}
					out.Dims = append(out.Dims, side)
					return nil
				})
			})
		})
	})
	return out, err
}

// pyNames reads the class names Ultralytics writes into a model: a Python
// dict or list, {0: 'person', 1: "driver's bag"}. nil when it is neither.
func pyNames(s string) []string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || len(s) > maxOnnxPart || !(s[0] == '{' && s[len(s)-1] == '}' || s[0] == '[' && s[len(s)-1] == ']') {
		return nil
	}
	dict := s[0] == '{'
	s = s[1 : len(s)-1]
	at := map[int]string{}
	for next := 0; ; next++ {
		s = strings.TrimLeft(s, " ,\t\r\n")
		if s == "" {
			break
		}
		key := next
		if dict {
			k, rest, ok := strings.Cut(s, ":")
			n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(k), `'"`))
			if !ok || err != nil || n < 0 || n >= maxLabels {
				return nil
			}
			key, s = n, strings.TrimLeft(rest, " \t")
		}
		if s == "" || (s[0] != '\'' && s[0] != '"') || len(at) >= maxLabels {
			return nil
		}
		q, i := s[0], 1
		var b strings.Builder
		for ; i < len(s) && s[i] != q; i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			b.WriteByte(s[i])
		}
		if i >= len(s) {
			return nil
		}
		at[key], s = b.String(), s[i+1:]
	}
	out := make([]string, len(at))
	for i := range out {
		n, ok := at[i]
		if !ok {
			return nil // a number is missing
		}
		out[i] = n
	}
	return out
}
