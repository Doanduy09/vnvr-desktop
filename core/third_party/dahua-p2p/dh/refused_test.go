package dh

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestChannelError(t *testing.T) {
	for _, c := range []struct{ answer, reason string }{
		{"HTTP/1.1 403 Forbidden\r\nCSeq: 5\r\n\r\n<body><ErrCode>4</ErrCode><Error>DevPwd_InvalidSalt</Error><Policy>p2p,udprelay</Policy></body>", "DevPwd_InvalidSalt"},
		{"HTTP/1.1 403 Forbidden\r\nCSeq: 5\r\n\r\n<body><Error>serial 192.168.1.2</Error></body>", ""}, // not a plain word
		{"HTTP/1.1 403 Forbidden\r\nCSeq: 5\r\n\r\n", ""},
	} {
		resp, err := ParseResponse(c.answer)
		if err != nil {
			t.Fatal(err)
		}
		var steps []string
		err = channelError(resp, true, func(f string, v ...any) { steps = append(steps, fmt.Sprintf(f, v...)) })
		var r *RefusedError
		if !errors.As(err, &r) || r.Reason != c.reason || !r.LoginSent || !errors.Is(err, ErrAuthenticationFailed) {
			t.Fatalf("%q: %v", c.answer, err)
		}
		if all := strings.Join(steps, " "); !strings.Contains(all, "403") || strings.Contains(all, "192.168") {
			t.Fatalf("steps: %s", all)
		}
	}
	if err := channelError(&Response{Code: 404, Status: "Not Found"}, false, func(string, ...any) {}); !errors.Is(err, ErrChannelRefused) {
		t.Fatal(err)
	}
	if err := channelError(&Response{Code: 200}, false, nil); err != nil {
		t.Fatal(err)
	}
}
