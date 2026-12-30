package app

import (
	"net/netip"
	"testing"
)

func TestOneDeviceCannotHoldEveryConnection(t *testing.T) {
	p := &perAddress{n: map[netip.Addr]int{}}
	var leave []func()
	for range maxCallsFrom {
		f, ok := p.enter("192.168.1.9:1000")
		if !ok {
			t.Fatal("refused too early")
		}
		leave = append(leave, f)
	}
	if _, ok := p.enter("192.168.1.9:2000"); ok {
		t.Error("one device got more than its share")
	}
	if _, ok := p.enter("[::ffff:192.168.1.9]:2000"); ok {
		t.Error("the same device under another name")
	}
	for _, other := range []string{"192.168.1.10:1", "127.0.0.1:1"} {
		if _, ok := p.enter(other); !ok {
			t.Error("refused", other)
		}
	}
	leave[0]()
	if _, ok := p.enter("192.168.1.9:3000"); !ok {
		t.Error("a finished call still counts")
	}
}
