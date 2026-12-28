package discovery

import (
	"context"
	"crypto/rand"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/hub/proto"
)

// cellularPrefixes are a phone's mobile-data interfaces: they can carry
// private addresses, and no Hub is there.
var cellularPrefixes = []string{"pdp_ip", "rmnet", "ccmni"}

// sweepAgain is when the queries are sent once more: the first ones to an
// address not in the neighbour table yet are often dropped.
const sweepAgain = 400 * time.Millisecond

// SweepHub is FindHub for phones: it sends the signed discovery query to
// every address of the Wi-Fi's own /24, one by one. iOS lets an app send
// broadcast and multicast only with an entitlement; unicast needs just the
// Local Network permission. Only answers signed by the Hub hubID are sent on,
// as "ip:port" of its direct signaling port. The channel is closed when ctx
// ends, or at once when there is no local network.
func SweepHub(ctx context.Context, hubID string) <-chan string {
	return sweepHub(ctx, hubID, sweepTargets(), proto.DiscoverPort)
}

// sweepNet is one interface's own address and the addresses to ask from it.
type sweepNet struct {
	from  net.IP
	hosts []net.IP
}

func sweepTargets() []sweepNet {
	all, err := ListInterfaces()
	if err != nil {
		return nil
	}
	cands := make([]ifaceInfo, 0, len(all))
	for _, ifi := range all {
		if slices.ContainsFunc(cellularPrefixes, func(p string) bool { return strings.HasPrefix(ifi.Name, p) }) {
			continue
		}
		addrs, _ := InterfaceAddrs(ifi)
		cands = append(cands, ifaceInfo{Iface: ifi, Addrs: addrs})
	}
	var out []sweepNet
	for _, ii := range selectInterfaces(cands, nil) {
		if hosts := subnetHosts(ii.Net); len(hosts) > 0 {
			out = append(out, sweepNet{from: ii.Net.IP, hosts: hosts})
		}
	}
	return out
}

func sweepHub(ctx context.Context, hubID string, targets []sweepNet, port int) <-chan string {
	out := make(chan string, 16)
	nonce := make([]byte, proto.DiscoverNonceSize)
	_, err := rand.Read(nonce)
	query, qerr := proto.DiscoverQuery(nonce)
	if err != nil || qerr != nil {
		close(out)
		return out
	}
	var wg sync.WaitGroup
	for _, t := range targets {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: t.from})
		if err != nil {
			continue
		}
		stop := context.AfterFunc(ctx, func() { c.Close() })
		send := func() {
			for _, ip := range t.hosts {
				if ctx.Err() != nil {
					return
				}
				// An address nobody has fails to send; the others go on.
				_, _ = c.WriteToUDP(query, &net.UDPAddr{IP: ip, Port: port})
			}
		}
		wg.Add(2)
		go func() {
			defer wg.Done()
			send()
			select {
			case <-time.After(sweepAgain):
				send()
			case <-ctx.Done():
			}
		}()
		go func() {
			defer wg.Done()
			defer stop()
			buf := make([]byte, 2048)
			for {
				n, src, err := c.ReadFromUDP(buf)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					continue // e.g. ICMP unreachable reported on the socket
				}
				f, ok := parseHubAnswer(buf[:n], nonce, src)
				if !ok || f.Hub.ID != hubID || f.Port == 0 {
					continue
				}
				select {
				case out <- net.JoinHostPort(f.Host, strconv.Itoa(f.Port)):
				default:
				}
			}
		}()
	}
	go func() { wg.Wait(); close(out) }()
	return out
}
