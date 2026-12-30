package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/mcp"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/web"
)

// Agents and smart homes come in through one port, closed unless the user
// turns it on, with a key each that says what it may do (mcp_tools.go).
const (
	mcpKey         = "mcp.config"
	defaultMCPPort = 8486
	maxMCPKeys     = 20
	// Per key and minute; pictures are taken by the camera, so fewer.
	mcpCalls    = 120
	mcpPictures = 30
	mcpDoes     = 30
	mcpWrong    = 20 // wrong keys per address
	mcpAtOnce   = 16
)

type mcpSaved struct {
	rpc.MCPKey
	Hash string `json:"hash"`
}

type mcpConfig struct {
	On   bool       `json:"on"`
	Port int        `json:"port"`
	Lan  bool       `json:"lan"`
	Keys []mcpSaved `json:"keys"`
}

type mcpHost struct {
	a *App

	mu  sync.Mutex
	cfg mcpConfig
	srv *http.Server
	at  string // it listens on
	err string

	useMu sync.Mutex
	used  map[string]mcpUse // by key id
	from  time.Time         // when counts began
	count map[string]int
	told  map[string]time.Time // pictures in the audit log
}

type mcpUse struct {
	at time.Time
	by string
}

// StartMCP opens the port when the user turned it on, until stop is called.
func (a *App) StartMCP(ctx context.Context) (stop func()) {
	h := &mcpHost{a: a, used: map[string]mcpUse{}, count: map[string]int{}, told: map[string]time.Time{}}
	h.cfg.Port = defaultMCPPort
	if v, err := a.d.Store.GetSetting(ctx, mcpKey); err == nil && v != "" {
		var c mcpConfig
		if err := json.Unmarshal([]byte(v), &c); err != nil {
			a.log.Warn("mcp: settings unreadable, stays off", "err", err)
		} else {
			h.cfg = c
		}
	}
	h.mu.Lock()
	h.listen()
	h.mu.Unlock()
	a.mcp.Store(h)
	return func() {
		a.mcp.Store(nil)
		h.mu.Lock()
		defer h.mu.Unlock()
		h.cfg.On = false
		h.listen()
	}
}

func (a *App) registerMCP(s *rpc.Server) {
	s.Handle(rpc.MethodMCPGet, a.mcpGet)
	s.Handle(rpc.MethodMCPSet, a.mcpSet)
	s.Handle(rpc.MethodMCPKeyAdd, a.mcpKeyAdd)
	s.Handle(rpc.MethodMCPKeyRemove, a.mcpKeyRemove)
}

// listen makes the port what cfg says; h.mu is held.
func (h *mcpHost) listen() {
	host := "127.0.0.1"
	if h.cfg.Lan {
		host = ""
	}
	at := net.JoinHostPort(host, strconv.Itoa(h.cfg.Port))
	if h.srv != nil && (!h.cfg.On || h.at != at) {
		_ = h.srv.Close()
		h.srv = nil
	}
	h.err = ""
	if !h.cfg.On || h.srv != nil {
		return
	}
	cert, err := web.Certificate(h.a.d.CallDir)
	if err != nil {
		h.a.log.Warn("mcp: no certificate", "err", err)
	}
	ln, err := net.Listen("tcp", at)
	if err != nil {
		h.a.log.Warn("mcp: cannot listen", "at", at, "err", err)
		h.err = "busy"
		return
	}
	h.at = at
	s := &mcp.Server{Who: h.who, Version: h.a.d.Version, Instructions: mcpInstructions}
	slots := make(chan struct{}, mcpAtOnce)
	h.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if !nearby(q.RemoteAddr) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			s.ServeHTTP(w, q)
		default:
			w.Header().Set("Retry-After", "5")
			http.Error(w, "busy", http.StatusServiceUnavailable)
		}
	}), ReadTimeout: 10 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	go func(srv *http.Server) { _ = srv.Serve(newEitherListener(ln, cert)) }(h.srv)
}

// allow counts one more of what in this minute, up to most.
func (h *mcpHost) allow(what string, most int) bool {
	h.useMu.Lock()
	defer h.useMu.Unlock()
	if now := time.Now(); now.Sub(h.from) >= time.Minute {
		h.from = now
		clear(h.count)
	}
	h.count[what]++
	return h.count[what] <= most
}

func mcpHash(key string) string {
	b := sha256.Sum256([]byte(key))
	return hex.EncodeToString(b[:])
}

// who finds the key; it is random and long, so its plain hash is enough.
func (h *mcpHost) who(key, remote string) (mcp.Caller, error) {
	ip := remote
	if a, err := netip.ParseAddrPort(remote); err == nil {
		ip = a.Addr().Unmap().String()
	}
	sum := []byte(mcpHash(key))
	var k *rpc.MCPKey
	h.mu.Lock()
	for i := range h.cfg.Keys {
		if subtle.ConstantTimeCompare([]byte(h.cfg.Keys[i].Hash), sum) == 1 {
			c := h.cfg.Keys[i].MCPKey
			k = &c
		}
	}
	h.mu.Unlock()
	if k == nil {
		if !h.allow("wrong "+ip, mcpWrong) {
			return nil, mcp.ErrBusy
		}
		return nil, mcp.ErrKey
	}
	if !h.allow("call "+k.ID, mcpCalls) {
		return nil, mcp.ErrBusy
	}
	h.useMu.Lock()
	h.used[k.ID] = mcpUse{time.Now().UTC(), ip}
	h.useMu.Unlock()
	return &mcpCaller{h: h, a: h.a, k: *k}, nil
}

// state needs h.mu.
func (h *mcpHost) state() rpc.MCPState {
	st := rpc.MCPState{On: h.cfg.On, Port: h.cfg.Port, Lan: h.cfg.Lan, Open: h.srv != nil, Error: h.err, Addresses: homeAddresses(), Keys: []rpc.MCPKey{}}
	h.useMu.Lock()
	defer h.useMu.Unlock()
	for _, k := range h.cfg.Keys {
		u := h.used[k.ID]
		k.UsedAt, k.UsedBy = u.at, u.by
		st.Keys = append(st.Keys, k.MCPKey)
	}
	return st
}

// put stores c and works by it; h.mu is held.
func (h *mcpHost) put(ctx context.Context, c mcpConfig) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := h.a.d.Store.SetSetting(ctx, mcpKey, string(b)); err != nil {
		return err
	}
	h.cfg = c
	h.listen()
	return nil
}

func (a *App) needMCP(raw json.RawMessage, p any) (*mcpHost, error) {
	h := a.mcp.Load()
	if h == nil {
		return nil, errUnsupported
	}
	if p == nil {
		return h, nil
	}
	return h, rpc.DecodeParams(raw, p)
}

func (a *App) mcpGet(context.Context, *rpc.Session, json.RawMessage) (any, error) {
	h, err := a.needMCP(nil, nil)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.listen() // tries again when the port was taken
	return h.state(), nil
}

func (a *App) mcpSet(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.MCPSetParams
	h, err := a.needMCP(raw, &p)
	if err != nil {
		return nil, err
	}
	if p.Port < 1024 || p.Port > 65535 {
		return nil, invalid("Choose a port from 1024 to 65535.")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if p.On && (!h.cfg.On || p.Lan && !h.cfg.Lan) && !p.Accept {
		return nil, invalid("Confirm that programs with a key may connect.")
	}
	c := h.cfg
	c.On, c.Port, c.Lan = p.On, p.Port, p.Lan
	if err := h.put(ctx, c); err != nil {
		return nil, err
	}
	a.audit(ctx, x, "mcp.set", "", map[string]any{"on": p.On, "port": p.Port, "lan": p.Lan})
	return h.state(), nil
}

func (a *App) mcpKeyAdd(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.MCPKeyAddParams
	h, err := a.needMCP(raw, &p)
	if err != nil {
		return nil, err
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len([]rune(p.Name)) > 60 || len(p.Cams) > 1000 {
		return nil, invalid("Give the program a name of up to 60 characters.")
	}
	if !p.Accept {
		return nil, invalid("Confirm what this key allows.")
	}
	devs, err := a.d.Store.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	for i, c := range p.Cams {
		if d, ch, ok := splitCam(c); !ok || slices.Contains(p.Cams[:i], c) || findCam(devs, d, ch) == nil {
			return nil, invalid("Invalid parameters")
		}
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	key := "vnvr_" + base64.RawURLEncoding.EncodeToString(b)
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.cfg.Keys) >= maxMCPKeys {
		return nil, invalid("Remove a key first: 20 is the most.")
	}
	c := h.cfg
	c.Keys = append(slices.Clone(c.Keys), mcpSaved{MCPKey: rpc.MCPKey{ID: id, Name: p.Name, Cams: p.Cams, Pictures: p.Pictures, Plates: p.Plates, Control: p.Control, Created: time.Now().UTC()}, Hash: mcpHash(key)})
	if err := h.put(ctx, c); err != nil {
		return nil, err
	}
	a.audit(ctx, x, "mcp.add", p.Name, map[string]any{"cameras": len(p.Cams), "pictures": p.Pictures, "plates": p.Plates, "control": p.Control})
	return rpc.MCPKeyAddResult{Key: key, State: h.state()}, nil
}

func (a *App) mcpKeyRemove(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.MCPKeyRemoveParams
	h, err := a.needMCP(raw, &p)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.cfg
	i := slices.IndexFunc(c.Keys, func(k mcpSaved) bool { return k.ID == p.ID })
	if i >= 0 {
		name := c.Keys[i].Name
		c.Keys = slices.Delete(slices.Clone(c.Keys), i, i+1)
		if err := h.put(ctx, c); err != nil {
			return nil, err
		}
		a.audit(ctx, x, "mcp.remove", name, nil)
	}
	return h.state(), nil
}

func camID(device string, channel int) string { return device + ":" + strconv.Itoa(channel) }

func splitCam(s string) (device string, channel int, ok bool) {
	i := strings.LastIndexByte(s, ':')
	if i < 1 {
		return "", 0, false
	}
	n, err := strconv.Atoi(s[i+1:])
	return s[:i], n, err == nil && n > 0
}

func findCam(l []model.Device, device string, channel int) *model.Channel {
	for i := range l {
		for j := range l[i].Channels {
			if l[i].ID == device && l[i].Channels[j].Index == channel {
				return &l[i].Channels[j]
			}
		}
	}
	return nil
}
