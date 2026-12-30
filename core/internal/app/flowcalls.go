package app

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/web"
)

// Other systems start a scenario by calling /hook/<key> of this computer. The
// port is open only while a scenario that is on waits for that, answers only
// this computer and its private networks, and takes HTTP and HTTPS alike.
const (
	flowPortKey     = "flows.port"
	defaultFlowPort = 8485
	maxCallBody     = 256 << 10
	maxCalls        = 32 // at once
	maxCallsFrom    = 8  // of them from one other device
)

type callServer struct {
	h *flowHost

	mu   sync.Mutex
	srv  *http.Server
	port int                      // it listens on
	err  string                   // why it does not
	last map[string]rpc.FlowsCall // by key
}

func (h *flowHost) flowPort(ctx context.Context) int {
	if v, err := h.a.d.Store.GetSetting(ctx, flowPortKey); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return defaultFlowPort
}

// sync opens or closes the port as the scenarios need it.
func (s *callServer) sync(on bool, port int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil && (!on || s.port != port) {
		_ = s.srv.Close()
		s.srv, s.port = nil, 0
	}
	s.err = ""
	if !on || s.srv != nil {
		return
	}
	log0 := s.h.a.log
	cert, err := web.Certificate(s.h.a.d.CallDir)
	if err != nil {
		// Without HTTPS it is still of use at home.
		log0.Warn("flows: no certificate for incoming calls", "err", err)
	}
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		log0.Warn("flows: cannot listen for calls", "port", port, "err", err)
		s.err = "busy"
		return
	}
	s.port = port
	s.srv = &http.Server{Handler: http.HandlerFunc(s.serve), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
		MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	go func(srv *http.Server) { _ = srv.Serve(newEitherListener(ln, cert)) }(s.srv)
}

func (s *callServer) state(on bool, port int) rpc.FlowsCallsResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return rpc.FlowsCallsResult{Port: port, Open: s.srv != nil, Wanted: on, Error: s.err, Addresses: homeAddresses()}
}

// homeAddresses are the private IPv4 addresses of this computer.
func homeAddresses() []string {
	out := []string{}
	l, _ := net.InterfaceAddrs()
	for _, a := range l {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			out = append(out, n.IP.String())
		}
	}
	return out
}

func nearby(remote string) bool {
	a, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	ip := a.Addr().Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func (s *callServer) serve(w http.ResponseWriter, q *http.Request) {
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(status int, why string) { answer(status, map[string]any{"ok": false, "error": why}) }
	key, ok := strings.CutPrefix(q.URL.Path, "/hook/")
	if !ok {
		fail(http.StatusNotFound, "not found")
		return
	}
	if q.Method != http.MethodGet && q.Method != http.MethodPost && q.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, POST, PUT")
		fail(http.StatusMethodNotAllowed, "use GET, POST or PUT")
		return
	}
	body, err := callData(http.MaxBytesReader(w, q.Body, maxCallBody), q)
	if err != nil {
		if tooBig := (*http.MaxBytesError)(nil); errors.As(err, &tooBig) {
			fail(http.StatusRequestEntityTooLarge, "at most 256 KB")
		} else {
			fail(http.StatusBadRequest, "unreadable")
		}
		return
	}
	known, started, err := s.h.eng.Called(key, body)
	if known {
		s.mu.Lock()
		if s.last == nil || len(s.last) >= 200 {
			s.last = map[string]rpc.FlowsCall{}
		}
		s.last[key] = rpc.FlowsCall{At: time.Now().UTC(), Body: strings.ToValidUTF8(string(body), "")}
		s.mu.Unlock()
	}
	switch {
	case !known:
		fail(http.StatusNotFound, "not found")
	case errors.Is(err, flows.ErrPaused):
		fail(http.StatusServiceUnavailable, "scenarios are paused")
	default:
		answer(http.StatusAccepted, map[string]any{"ok": true, "started": started})
	}
}

// callData is the body; a form, or the address's parameters when there is no
// body, as a JSON object.
func callData(r io.Reader, q *http.Request) ([]byte, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	v := q.URL.Query()
	if len(b) > 0 {
		if t, _, _ := mime.ParseMediaType(q.Header.Get("Content-Type")); t != "application/x-www-form-urlencoded" || json.Valid(b) {
			return b, nil // curl -d calls JSON a form
		}
		if v, err = url.ParseQuery(string(b)); err != nil {
			return nil, err
		}
	}
	if len(v) == 0 {
		return nil, nil
	}
	m := map[string]string{}
	for k := range v {
		m[k] = v.Get(k)
	}
	return json.Marshal(m)
}

// eitherListener takes HTTP and HTTPS on one port: the first byte tells.
type eitherListener struct {
	net.Listener
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newEitherListener(ln net.Listener, cert tls.Certificate) *eitherListener {
	l := &eitherListener{Listener: ln, conns: make(chan net.Conn), done: make(chan struct{})}
	conf := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}, NextProtos: []string{"http/1.1"}}
	slots := make(chan struct{}, maxCalls)
	from := &perAddress{n: map[netip.Addr]int{}}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				select {
				case <-l.done:
					return
				case <-time.After(100 * time.Millisecond): // too many files open, and the like
					continue
				}
			}
			if !nearby(c.RemoteAddr().String()) {
				_ = c.Close()
				continue
			}
			leave, ok := from.enter(c.RemoteAddr().String())
			if !ok {
				_ = c.Close()
				continue
			}
			select {
			case slots <- struct{}{}:
			default:
				leave()
				_ = c.Close()
				continue
			}
			held := &slotConn{Conn: c, free: func() { <-slots; leave() }}
			go func() {
				p := &peekConn{Conn: held, r: bufio.NewReader(held)}
				_ = held.SetReadDeadline(time.Now().Add(5 * time.Second))
				first, err := p.r.Peek(1)
				_ = held.SetReadDeadline(time.Time{})
				secure := err == nil && first[0] == 0x16
				if err != nil || secure && len(cert.Certificate) == 0 {
					_ = held.Close()
					return
				}
				var out net.Conn = p
				if secure {
					out = tls.Server(p, conf)
				}
				select {
				case l.conns <- out:
				case <-l.done:
					_ = held.Close()
				}
			}()
		}
	}()
	return l
}

func (l *eitherListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *eitherListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Listener.Close()
}

// perAddress keeps one device from holding every connection. This computer is
// not limited: a reverse proxy here speaks for many.
type perAddress struct {
	mu sync.Mutex
	n  map[netip.Addr]int
}

func (p *perAddress) enter(remote string) (leave func(), ok bool) {
	a, err := netip.ParseAddrPort(remote)
	if err != nil {
		return nil, false
	}
	ip := a.Addr().Unmap()
	if ip.IsLoopback() {
		return func() {}, true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.n[ip] >= maxCallsFrom {
		return nil, false
	}
	p.n[ip]++
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.n[ip]--; p.n[ip] <= 0 {
			delete(p.n, ip)
		}
	}, true
}

type slotConn struct {
	net.Conn
	once sync.Once
	free func()
}

func (c *slotConn) Close() error { c.once.Do(c.free); return c.Conn.Close() }

type peekConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekConn) Read(b []byte) (int, error) { return c.r.Read(b) }

func (a *App) flowsCalls(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.FlowsCallsGet
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.listen(ctx) // tries again when the port was taken
	h.calls.mu.Lock()
	defer h.calls.mu.Unlock()
	if l, ok := h.calls.last[p.Key]; ok && p.Key != "" {
		out.Last = &l
	}
	return out, nil
}

func (a *App) flowsCallsSet(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.FlowsCallsParams
	h, err := a.needFlows(raw, &p)
	if err != nil {
		return nil, err
	}
	if p.Port < 1024 || p.Port > 65535 {
		return nil, invalid("Choose a port from 1024 to 65535.")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := a.d.Store.SetSetting(ctx, flowPortKey, strconv.Itoa(p.Port)); err != nil {
		return nil, err
	}
	a.audit(ctx, x, "flows.port", strconv.Itoa(p.Port), nil)
	return h.listen(ctx), nil
}

// listen needs h.mu.
func (h *flowHost) listen(ctx context.Context) rpc.FlowsCallsResult {
	on, port := flows.Listens(h.list), h.flowPort(ctx)
	h.calls.sync(on, port)
	return h.calls.state(on, port)
}
