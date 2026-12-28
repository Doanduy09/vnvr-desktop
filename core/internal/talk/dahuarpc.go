package talk

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// dhJSON frames carry the JSON calls of Dahua's own clients. Unofficial; the
// layout is the one of https://github.com/mcw0/DahuaConsole: body length at 4
// and 16, request id at 8, session at 24.
const dhJSON = 0xF6

const dhMaxReply = 4 << 20

// ErrDahuaLogin: the device refused the login on its own port. Asking again
// with the same login may lock the account.
var ErrDahuaLogin = errLogin

// DahuaRPC makes JSON calls on Dahua's own port (37777), for devices that have
// their HTTP API turned off. Not safe for concurrent use.
type DahuaRPC struct {
	t  *dahuaTalk
	id uint32
}

// DahuaRPCError is a call the device refused.
type DahuaRPCError struct {
	Method string
	Code   int64
}

func (e *DahuaRPCError) Error() string {
	return fmt.Sprintf("dahua: %s refused, code %d", e.Method, e.Code)
}

// DialDahuaRPC connects and logs in, once. Only Addr, Creds and Timeout of d
// are used.
func DialDahuaRPC(ctx context.Context, d Dahua) (*DahuaRPC, error) {
	t := &dahuaTalk{d: d, at: func(string) {}}
	var err error
	if t.ctrl, err = t.dial(ctx); err != nil {
		return nil, fmt.Errorf("dahua: %w", err)
	}
	if err := t.login(); err != nil {
		t.hangUp()
		return nil, fmt.Errorf("dahua: %w", err)
	}
	return &DahuaRPC{t: t}, nil
}

// Close ends the connection; the device ends the login with it.
func (r *DahuaRPC) Close() { r.t.hangUp() }

// DahuaReply is the answer to a call.
type DahuaReply struct {
	ID     uint32          `json:"id"`
	Result json.RawMessage `json:"result"`
	Params json.RawMessage `json:"params"`
	Error  *struct {
		Code int64 `json:"code"`
	} `json:"error"`
}

// Call sends one method (object 0: none) and waits for its answer. An answer
// with result false is a *DahuaRPCError.
func (r *DahuaRPC) Call(ctx context.Context, method string, object int64, params any) (*DahuaReply, error) {
	r.id++
	req := map[string]any{"method": method, "params": params, "id": r.id, "session": r.t.session}
	if object != 0 {
		req["object"] = object
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	f := dhFrameOf(dhJSON, body)
	binary.LittleEndian.PutUint32(f[8:], r.id)
	binary.LittleEndian.PutUint32(f[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(f[24:], r.t.session)

	deadline := time.Now().Add(r.t.d.timeout())
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = r.t.ctrl.SetDeadline(deadline)
	if _, err := r.t.ctrl.Write(f); err != nil {
		return nil, fmt.Errorf("dahua: %s: %w", method, err)
	}
	var buf []byte
	for range 256 {
		h, part, err := readDahua(r.t.ctrl)
		if err != nil {
			return nil, fmt.Errorf("dahua: %s: %w", method, err)
		}
		if h[0] != dhJSON {
			continue // keepalive answers and the like
		}
		// A long answer comes in several frames, each with the whole length.
		buf = append(buf, part...)
		if len(buf) > dhMaxReply {
			return nil, errors.New("dahua: answer too long")
		}
		if total := int64(binary.LittleEndian.Uint32(h[16:])); int64(len(buf)) < total && !json.Valid(buf) {
			continue
		}
		var out DahuaReply
		err = json.Unmarshal(bytes.TrimRight(buf, "\x00\r\n"), &out)
		buf = nil
		if err != nil {
			return nil, fmt.Errorf("dahua: %s: %w", method, err)
		}
		if out.ID != r.id {
			continue // a notice, or a late answer
		}
		if s := string(out.Result); s == "false" || (s == "" || s == "null") && out.Error != nil {
			e := &DahuaRPCError{Method: method}
			if out.Error != nil {
				e.Code = out.Error.Code
			}
			return nil, e
		}
		return &out, nil
	}
	return nil, fmt.Errorf("dahua: %s: no answer", method)
}
