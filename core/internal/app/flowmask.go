package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"

	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// A browser left signed in must not give away the keys of other systems: the
// web interface gets a stand-in for each, and hands it back when it saves.
// Sending or turning on a scenario asks for the password anyway, so a stand-in
// cannot be used to have the key sent somewhere else.
const maskMark = "••••••"

var (
	maskKey = func() []byte { b := make([]byte, 32); _, _ = rand.Read(b); return b }() // stand-ins last until VNVR stops

	privateName = regexp.MustCompile(`(?i)auth|key|token|secret|passw|pwd|cookie|sign|credential|session`)
)

func standIn(v string) string {
	m := hmac.New(sha256.New, maskKey)
	_, _ = m.Write([]byte(v))
	return maskMark + hex.EncodeToString(m.Sum(nil)[:12])
}

// eachSecret returns f with every secret replaced by what swap makes of it.
func eachSecret(f flows.Flow, swap func(string) string) flows.Flow {
	f.Nodes = slices.Clone(f.Nodes)
	for i := range f.Nodes {
		f.Nodes[i].Cfg = cfgSecrets(f.Nodes[i].Cfg, swap)
	}
	return f
}

func cfgSecrets(c flows.Cfg, swap func(string) string) flows.Cfg {
	if c.Secret != "" {
		c.Secret = swap(c.Secret)
	}
	for _, l := range []*[]flows.Pair{&c.Query, &c.Headers, &c.Fields} {
		*l = slices.Clone(*l)
		for i, p := range *l {
			switch {
			case p.Value != "" && privateName.MatchString(p.Name):
				(*l)[i].Value = swap(p.Value)
			case strings.HasPrefix(p.Value, maskMark):
				// Under this name the value would be shown: never put it here.
				(*l)[i].Value = swap(maskMark)
			}
		}
	}
	return c
}

// shown is f as x may see it.
func shown(x *rpc.Session, s rpc.FlowState) rpc.FlowState {
	if x.Web() {
		s.Flow = eachSecret(s.Flow, standIn)
	}
	return s
}

// unmask puts the stored secrets back in place of their stand-ins. It takes
// h.mu.
func (h *flowHost) unmask(x *rpc.Session) (swap func(string) string, bad func() error) {
	if !x.Web() {
		return func(v string) string { return v }, func() error { return nil }
	}
	known := map[string]string{}
	h.mu.Lock()
	for _, f := range h.list {
		eachSecret(f, func(v string) string { known[standIn(v)] = v; return v })
	}
	h.mu.Unlock()
	lost := false
	return func(v string) string {
			if !strings.HasPrefix(v, maskMark) {
				return v
			}
			r, ok := known[v]
			lost = lost || !ok
			return r
		}, func() error {
			if lost {
				return invalid("A saved password or key in this scenario is no longer known here. Type it again.")
			}
			return nil
		}
}
