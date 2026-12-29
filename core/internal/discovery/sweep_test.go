package discovery

import (
	"context"
	"crypto/ed25519"
	"net"
	"testing"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
)

func TestSweepHub(t *testing.T) {
	key := hubKey()
	id := proto.ID(key.Public().(ed25519.PublicKey))
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, src, err := c.ReadFromUDP(buf)
			if err != nil {
				return
			}
			nonce, err := proto.ParseDiscoverQuery(buf[:n])
			if err != nil {
				continue
			}
			ans, _ := proto.DiscoverAnswer(key, nonce, proto.DiscoverInfo{Name: "Shop", Port: 41234})
			_, _ = c.WriteToUDP(ans, src)
		}
	}()
	port := c.LocalAddr().(*net.UDPAddr).Port
	targets := []sweepNet{{from: net.IPv4(127, 0, 0, 1), hosts: []net.IP{net.IPv4(127, 0, 0, 1)}}}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	select {
	case a := <-sweepHub(ctx, id, targets, port):
		if a != "127.0.0.1:41234" {
			t.Fatalf("found %q", a)
		}
	case <-ctx.Done():
		t.Fatal("the Hub was not found")
	}

	// Another Hub's answer is not sent on, and the channel closes with ctx.
	other, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	if a, ok := <-sweepHub(other, "aaaaaaaaaaaaaaaa", targets, port); ok {
		t.Fatalf("found %q", a)
	}

	// No local network (mobile data only): closed at once.
	if _, ok := <-sweepHub(context.Background(), id, nil, port); ok {
		t.Fatal("something found without a network")
	}
}
