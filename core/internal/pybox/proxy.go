package pybox

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// proxy is the only way out of a box: HTTP and HTTPS to public addresses. The
// address really connected to is checked, so a name that leads home does not
// help. It lives as long as one run, and wants the run's own password.
type proxy struct {
	port int
	key  string
	srv  *http.Server
	tr   *http.Transport
	dial func(ctx context.Context, network, addr string) (net.Conn, error)

	mu    sync.Mutex
	conns map[net.Conn]bool // taken over from srv
	ended bool
}

var errInside = errors.New("not a public address")

// Blocks that IsPrivate and the like leave out.
var inside = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	// IPv6 that carries an IPv4 address.
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("::/96"),
}

// public reports whether address ("ip:port") is on the internet.
func public(_, address string) bool {
	a, err := netip.ParseAddrPort(address)
	if err != nil {
		return false
	}
	ip := a.Addr().Unmap()
	return ip.Zone() == "" && ip.IsGlobalUnicast() && !ip.IsPrivate() && !slices.ContainsFunc(inside, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// under: host is site or a part of it.
func under(host, site string) bool { return host == site || strings.HasSuffix(host, "."+site) }

func openProxy(hosts []string, allow func(network, a string) bool) (*proxy, error) {
	if allow == nil {
		allow = public
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	k := make([]byte, 24)
	_, _ = rand.Read(k)
	p := &proxy{port: l.Addr().(*net.TCPAddr).Port, key: hex.EncodeToString(k), conns: map[net.Conn]bool{}}
	d := net.Dialer{Timeout: 15 * time.Second, Control: func(network, address string, _ syscall.RawConn) error {
		if !allow(network, address) {
			return errInside
		}
		return nil
	}}
	p.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if h, _, err := net.SplitHostPort(addr); err != nil || hosts != nil && !slices.ContainsFunc(hosts, func(x string) bool { return under(strings.ToLower(h), x) }) {
			return nil, errInside
		}
		return d.DialContext(ctx, network, addr)
	}
	p.tr = &http.Transport{DialContext: p.dial, DisableKeepAlives: true, DisableCompression: true}
	p.srv = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.srv.Serve(l) }()
	return p, nil
}

func (p *proxy) url() string { return fmt.Sprintf("http://vnvr:%s@127.0.0.1:%d", p.key, p.port) }

func (p *proxy) close() {
	_ = p.srv.Close()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ended = true
	for c := range p.conns {
		_ = c.Close()
	}
}

func (p *proxy) hold(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ended {
		_ = c.Close()
		return false
	}
	p.conns[c] = true
	return true
}

func (p *proxy) drop(c net.Conn) {
	_ = c.Close()
	p.mu.Lock()
	delete(p.conns, c)
	p.mu.Unlock()
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, q *http.Request) {
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("vnvr:"+p.key))
	if subtle.ConstantTimeCompare([]byte(q.Header.Get("Proxy-Authorization")), []byte(want)) != 1 {
		w.Header().Set("Proxy-Authenticate", "Basic")
		http.Error(w, "VNVR: this proxy is for one Python block", http.StatusProxyAuthRequired)
		return
	}
	refuse := func(err error) {
		if errors.Is(err, errInside) {
			http.Error(w, "VNVR: this site is not allowed for this block", http.StatusForbidden)
			return
		}
		http.Error(w, "VNVR: no connection", http.StatusBadGateway)
	}
	if q.Method == http.MethodConnect {
		out, err := p.dial(q.Context(), "tcp", q.Host)
		if err != nil {
			refuse(err)
			return
		}
		if !p.hold(out) {
			return
		}
		defer p.drop(out)
		in, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		if !p.hold(in) {
			return
		}
		defer p.drop(in)
		if _, err := io.WriteString(in, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
			return
		}
		go func() { _, _ = io.Copy(out, buf); p.drop(out) }()
		_, _ = io.Copy(in, out)
		return
	}
	if q.URL.Scheme != "http" || q.URL.Host == "" {
		http.Error(w, "VNVR: only HTTP and HTTPS", http.StatusBadRequest)
		return
	}
	r := q.Clone(q.Context())
	r.RequestURI = ""
	for _, k := range []string{"Proxy-Authorization", "Proxy-Connection", "Connection"} {
		r.Header.Del(k)
	}
	resp, err := p.tr.RoundTrip(r)
	if err != nil {
		refuse(err)
		return
	}
	defer resp.Body.Close()
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
